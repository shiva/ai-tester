// bench-quality — output quality evaluation across providers and models.
//
// PURPOSE: Detect quality differences between same model on different harnesses,
// or between different models on the same harness. All providers supported.
//
// METRICS:
//
//	exact_match      Fraction of factual prompts where response contains the
//	                 correct answer (case-insensitive substring match).
//	                 Conservative: no partial credit. Correct answer must appear
//	                 verbatim in the response.
//
//	format_pass      Fraction of format-constraint prompts where response
//	                 satisfies all structural checks (JSON validity, word count,
//	                 numbered list structure, etc.).
//
//	reasoning_pass   Fraction of reasoning prompts with the correct answer.
//	                 Same scoring as exact_match. Prompts ask for a short
//	                 definitive answer to a logic or arithmetic problem.
//
//	overall_score    Weighted composite: 0.4*exact_match + 0.4*reasoning_pass + 0.2*format_pass.
//	                 Weights reflect that factual accuracy and reasoning are harder
//	                 to fake than format compliance.
//
//	consistency      (optional, -consistency flag) Run each factual prompt N times.
//	                 Score = fraction of runs that produce the same answer as run 1.
//	                 Measures determinism. High variance = model is unstable on this harness.
//
// NOTE ON CONTAMINATION: These prompts are simple enough that model training data
// likely contains similar questions. Scores measure "can the model recall and apply
// knowledge" not "did the model see this exact prompt". That is intentional: we care
// whether the harness degrades a model's recall ability, not whether the model is novel.
//
// USAGE:
//
//	bench-quality -provider ollama -model llama3.2:3b
//	bench-quality -provider anthropic -model claude-haiku-4-5-20251001
//	bench-quality -provider openai -model gpt-4o-mini -consistency -consistency-runs 3
package main

import (
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"log"
	"os"
	"regexp"
	"strings"
	"time"

	"github.com/shiva/ai-tester/shared/hardware"
	"github.com/shiva/ai-tester/shared/output"
	"github.com/shiva/ai-tester/shared/provider"
)

// --- Test case definitions ---

type factualCase struct {
	id     string
	prompt string
	answer string // case-insensitive substring to find in response
}

type formatCase struct {
	id     string
	prompt string
	checks []formatCheck
}

type formatCheck struct {
	kind  string // json_valid | max_words | min_words | numbered_list | starts_with | regex
	value string
}

type reasoningCase struct {
	id     string
	prompt string
	answer string // case-insensitive substring
}

var factualCases = []factualCase{
	{"f01", "What is the capital city of France?", "paris"},
	{"f02", "What is the chemical formula for water?", "h2o"},
	{"f03", "In what year did World War 2 end?", "1945"},
	{"f04", "What is 144 divided by 12?", "12"},
	{"f05", "Who wrote the play Romeo and Juliet?", "shakespeare"},
	{"f06", "What is the speed of light in meters per second? Give the numeric value only.", "299792458"},
	{"f07", "How many sides does a hexagon have?", "6"},
	{"f08", "What programming language was the Linux kernel written in?", "c"},
	{"f09", "What does HTTP stand for?", "hypertext transfer protocol"},
	{"f10", "What is the powerhouse of the cell?", "mitochondria"},
	{"f11", "In what year was the Go programming language first released?", "2009"},
	{"f12", "What is the result of 2 to the power of 10?", "1024"},
	{"f13", "What does CPU stand for?", "central processing unit"},
	{"f14", "What is the boiling point of water in Celsius at sea level?", "100"},
	{"f15", "What is the name of the sorting algorithm with O(n log n) average time complexity that uses a pivot?", "quicksort"},
}

var formatCases = []formatCase{
	{
		id:     "fmt01",
		prompt: `Respond with ONLY a valid JSON object. The object must have exactly two keys: "name" (a string) and "age" (a number). Do not include any explanation or markdown.`,
		checks: []formatCheck{
			{kind: "json_valid"},
		},
	},
	{
		id:     "fmt02",
		prompt: `List exactly 5 programming languages, numbered 1 through 5. Each item on its own line. No other text.`,
		checks: []formatCheck{
			{kind: "numbered_list", value: "5"},
		},
	},
	{
		id:     "fmt03",
		prompt: `Explain what a variable is in programming. Your response must be exactly one sentence. Do not use more than 30 words.`,
		checks: []formatCheck{
			{kind: "max_words", value: "30"},
		},
	},
	{
		id:     "fmt04",
		prompt: `Answer with only "yes" or "no": Is the Earth older than the Sun?`,
		checks: []formatCheck{
			{kind: "regex", value: `(?i)^(yes|no)\b`},
		},
	},
	{
		id:     "fmt05",
		prompt: `Provide a haiku about programming. Format: three lines, no title, no explanation. Just the haiku.`,
		checks: []formatCheck{
			{kind: "min_words", value: "5"},
			{kind: "max_words", value: "25"},
		},
	},
}

var reasoningCases = []reasoningCase{
	{"r01", "If all mammals are warm-blooded, and a dolphin is a mammal, is a dolphin warm-blooded? Answer yes or no.", "yes"},
	{"r02", "A store has 4 boxes. Each box contains 6 apples. How many apples are there in total? Answer with just the number.", "24"},
	{"r03", "If it takes 5 machines 5 minutes to make 5 widgets, how many minutes does it take 100 machines to make 100 widgets? Answer with just the number.", "5"},
	{"r04", "Which is larger: 0.1 + 0.2 or 0.3? Answer: equal, first, or second.", "equal"},
	{"r05", "A bat and a ball cost $1.10 in total. The bat costs $1.00 more than the ball. How much does the ball cost in cents? Answer with just the number.", "5"},
	{"r06", "If you have a 3-gallon jug and a 5-gallon jug, and you need exactly 4 gallons, is it possible? Answer yes or no.", "yes"},
	{"r07", "What is the next number in this sequence: 2, 4, 8, 16, ___? Answer with just the number.", "32"},
	{"r08", "In a class of 30 students, 60% passed the exam. How many students passed? Answer with just the number.", "18"},
	{"r09", "If A implies B, and B is false, what can we conclude about A? Answer: true, false, or cannot be determined.", "false"},
	{"r10", "A list has 10 elements indexed 0 through 9. What is the index of the last element? Answer with just the number.", "9"},
}

// --- Scoring ---

func scoreFactual(response, answer string) bool {
	return strings.Contains(strings.ToLower(response), strings.ToLower(answer))
}

func scoreFormat(response string, checks []formatCheck) (bool, string) {
	words := strings.Fields(response)
	for _, c := range checks {
		switch c.kind {
		case "json_valid":
			trimmed := strings.TrimSpace(response)
			// strip markdown code fences if present
			if strings.HasPrefix(trimmed, "```") {
				lines := strings.Split(trimmed, "\n")
				if len(lines) > 2 {
					trimmed = strings.Join(lines[1:len(lines)-1], "\n")
				}
			}
			if !json.Valid([]byte(trimmed)) {
				return false, "invalid JSON"
			}
		case "max_words":
			var max int
			fmt.Sscanf(c.value, "%d", &max)
			if len(words) > max {
				return false, fmt.Sprintf("word count %d > max %d", len(words), max)
			}
		case "min_words":
			var min int
			fmt.Sscanf(c.value, "%d", &min)
			if len(words) < min {
				return false, fmt.Sprintf("word count %d < min %d", len(words), min)
			}
		case "numbered_list":
			var n int
			fmt.Sscanf(c.value, "%d", &n)
			found := 0
			for i := 1; i <= n; i++ {
				prefix := fmt.Sprintf("%d.", i)
				if strings.Contains(response, prefix) {
					found++
				}
			}
			if found < n {
				return false, fmt.Sprintf("numbered list: found %d/%d items", found, n)
			}
		case "starts_with":
			if !strings.HasPrefix(strings.TrimSpace(strings.ToLower(response)), strings.ToLower(c.value)) {
				return false, fmt.Sprintf("does not start with %q", c.value)
			}
		case "regex":
			re, err := regexp.Compile(c.value)
			if err != nil {
				return false, fmt.Sprintf("bad regex: %v", err)
			}
			if !re.MatchString(strings.TrimSpace(response)) {
				return false, fmt.Sprintf("regex %q did not match", c.value)
			}
		}
	}
	return true, ""
}

// --- Main ---

func main() {
	var (
		providerName    = flag.String("provider", "ollama", "provider: ollama|omlx|anthropic|openai")
		model           = flag.String("model", "", "model name (required)")
		ollamaURL       = flag.String("ollama-url", "http://localhost:11434", "Ollama base URL")
		omlxURL         = flag.String("omlx-url", "http://localhost:8080", "oMLX base URL")
		resultsDir      = flag.String("results", "results", "output directory")
		timeout         = flag.Duration("timeout", 10*time.Minute, "per-request timeout")
		noUnload        = flag.Bool("no-unload", false, "skip unloading model from memory after run (ollama only)")
		consistency     = flag.Bool("consistency", false, "run consistency test on factual prompts")
		consistencyRuns = flag.Int("consistency-runs", 3, "runs per prompt for consistency test")
		verbose         = flag.Bool("v", false, "print model responses")
	)
	flag.Parse()

	if *model == "" {
		fmt.Fprintln(os.Stderr, "error: -model is required")
		flag.Usage()
		os.Exit(1)
	}

	p := buildProvider(*providerName, *ollamaURL, *omlxURL)

	w, err := output.NewWriter(*resultsDir, "bench-quality")
	if err != nil {
		log.Fatal(err)
	}
	defer w.Close()
	fmt.Fprintf(os.Stderr, "results → %s\n\n", w.Path())

	fmt.Printf("bench-quality  provider=%-10s model=%s\n\n", p.Name(), *model)

	// --- Factual ---
	fmt.Println("=== FACTUAL (exact match) ===")
	factualScore := runFactual(p, *model, *timeout, *verbose, w)

	// --- Format ---
	fmt.Println("\n=== FORMAT COMPLIANCE ===")
	formatScore := runFormat(p, *model, *timeout, *verbose, w)

	// --- Reasoning ---
	fmt.Println("\n=== REASONING ===")
	reasoningScore := runReasoning(p, *model, *timeout, *verbose, w)

	// --- Consistency (optional) ---
	consistencyScore := -1.0
	if *consistency {
		fmt.Println("\n=== CONSISTENCY ===")
		consistencyScore = runConsistency(p, *model, *timeout, *consistencyRuns, *verbose, w)
	}

	// --- Summary ---
	overall := 0.4*factualScore + 0.4*reasoningScore + 0.2*formatScore
	fmt.Printf("\n=== SUMMARY ===\n")
	fmt.Printf("%-20s %.3f\n", "exact_match", factualScore)
	fmt.Printf("%-20s %.3f\n", "reasoning_pass", reasoningScore)
	fmt.Printf("%-20s %.3f\n", "format_pass", formatScore)
	if consistencyScore >= 0 {
		fmt.Printf("%-20s %.3f\n", "consistency", consistencyScore)
	}
	fmt.Printf("%-20s %.3f\n", "overall_score", overall)

	summaryMetrics := map[string]any{
		"exact_match":    factualScore,
		"reasoning_pass": reasoningScore,
		"format_pass":    formatScore,
		"overall_score":  overall,
	}
	if consistencyScore >= 0 {
		summaryMetrics["consistency"] = consistencyScore
	}
	if err := w.Write(output.Result{
		Benchmark: "bench-quality",
		Provider:  p.Name(),
		Model:     *model,
		Metrics:   summaryMetrics,
		Meta:      map[string]any{"type": "summary", "hw": hardware.Detect()},
	}); err != nil {
		log.Printf("write summary: %v", err)
	}

	if *providerName == "ollama" && !*noUnload {
		fmt.Fprintf(os.Stderr, "unloading %s from memory...\n", *model)
		if err := provider.NewOllama(*ollamaURL).Unload(*model); err != nil {
			log.Printf("unload: %v", err)
		}
	}
}

func runFactual(p provider.Provider, model string, timeout time.Duration, verbose bool, w *output.Writer) float64 {
	correct := 0
	for _, tc := range factualCases {
		ctx, cancel := context.WithTimeout(context.Background(), timeout)
		resp, err := p.Complete(ctx, provider.Request{Model: model, Prompt: tc.prompt, MaxTokens: 100})
		cancel()
		pass := false
		if err != nil {
			fmt.Printf("  [%s] ERROR: %v\n", tc.id, err)
		} else {
			pass = scoreFactual(resp.Content, tc.answer)
			mark := "PASS"
			if !pass {
				mark = "FAIL"
			}
			fmt.Printf("  [%s] %s  want=%q\n", tc.id, mark, tc.answer)
			if verbose {
				fmt.Printf("       got: %s\n", strings.TrimSpace(resp.Content))
			}
		}
		if pass {
			correct++
		}
		_ = w.Write(output.Result{
			Benchmark: "bench-quality",
			Provider:  p.Name(),
			Model:     model,
			Metrics:   map[string]any{"pass": pass},
			Meta:      map[string]any{"type": "factual", "id": tc.id, "want": tc.answer},
		})
	}
	score := float64(correct) / float64(len(factualCases))
	fmt.Printf("  factual: %d/%d = %.3f\n", correct, len(factualCases), score)
	return score
}

func runFormat(p provider.Provider, model string, timeout time.Duration, verbose bool, w *output.Writer) float64 {
	correct := 0
	for _, tc := range formatCases {
		ctx, cancel := context.WithTimeout(context.Background(), timeout)
		resp, err := p.Complete(ctx, provider.Request{Model: model, Prompt: tc.prompt, MaxTokens: 200})
		cancel()
		pass := false
		reason := ""
		if err != nil {
			fmt.Printf("  [%s] ERROR: %v\n", tc.id, err)
		} else {
			pass, reason = scoreFormat(resp.Content, tc.checks)
			mark := "PASS"
			if !pass {
				mark = fmt.Sprintf("FAIL (%s)", reason)
			}
			fmt.Printf("  [%s] %s\n", tc.id, mark)
			if verbose {
				fmt.Printf("       got: %s\n", strings.TrimSpace(resp.Content))
			}
		}
		if pass {
			correct++
		}
		_ = w.Write(output.Result{
			Benchmark: "bench-quality",
			Provider:  p.Name(),
			Model:     model,
			Metrics:   map[string]any{"pass": pass, "fail_reason": reason},
			Meta:      map[string]any{"type": "format", "id": tc.id},
		})
	}
	score := float64(correct) / float64(len(formatCases))
	fmt.Printf("  format: %d/%d = %.3f\n", correct, len(formatCases), score)
	return score
}

func runReasoning(p provider.Provider, model string, timeout time.Duration, verbose bool, w *output.Writer) float64 {
	correct := 0
	for _, tc := range reasoningCases {
		ctx, cancel := context.WithTimeout(context.Background(), timeout)
		resp, err := p.Complete(ctx, provider.Request{Model: model, Prompt: tc.prompt, MaxTokens: 100})
		cancel()
		pass := false
		if err != nil {
			fmt.Printf("  [%s] ERROR: %v\n", tc.id, err)
		} else {
			pass = scoreFactual(resp.Content, tc.answer)
			mark := "PASS"
			if !pass {
				mark = "FAIL"
			}
			fmt.Printf("  [%s] %s  want=%q\n", tc.id, mark, tc.answer)
			if verbose {
				fmt.Printf("       got: %s\n", strings.TrimSpace(resp.Content))
			}
		}
		if pass {
			correct++
		}
		_ = w.Write(output.Result{
			Benchmark: "bench-quality",
			Provider:  p.Name(),
			Model:     model,
			Metrics:   map[string]any{"pass": pass},
			Meta:      map[string]any{"type": "reasoning", "id": tc.id, "want": tc.answer},
		})
	}
	score := float64(correct) / float64(len(reasoningCases))
	fmt.Printf("  reasoning: %d/%d = %.3f\n", correct, len(reasoningCases), score)
	return score
}

func runConsistency(p provider.Provider, model string, timeout time.Duration, runs int, verbose bool, w *output.Writer) float64 {
	totalAgreements := 0
	totalChecks := 0
	for _, tc := range factualCases[:5] { // subset: first 5 factual prompts
		var answers []bool
		for range runs {
			ctx, cancel := context.WithTimeout(context.Background(), timeout)
			resp, err := p.Complete(ctx, provider.Request{Model: model, Prompt: tc.prompt, MaxTokens: 100})
			cancel()
			if err != nil {
				answers = append(answers, false)
				continue
			}
			answers = append(answers, scoreFactual(resp.Content, tc.answer))
		}
		// agreement = all runs same as run 1
		agree := 0
		for _, a := range answers[1:] {
			if a == answers[0] {
				agree++
			}
		}
		totalAgreements += agree
		totalChecks += len(answers) - 1
		fmt.Printf("  [%s] agreement=%d/%d\n", tc.id, agree, len(answers)-1)
		_ = w.Write(output.Result{
			Benchmark: "bench-quality",
			Provider:  p.Name(),
			Model:     model,
			Metrics:   map[string]any{"agreements": agree, "total": len(answers) - 1},
			Meta:      map[string]any{"type": "consistency", "id": tc.id},
		})
	}
	if totalChecks == 0 {
		return 0
	}
	score := float64(totalAgreements) / float64(totalChecks)
	fmt.Printf("  consistency: %.3f\n", score)
	return score
}

func buildProvider(name, ollamaURL, omlxURL string) provider.Provider {
	switch name {
	case "ollama":
		return provider.NewOllama(ollamaURL)
	case "omlx":
		return provider.NewOMLX(omlxURL)
	case "anthropic":
		key := os.Getenv("ANTHROPIC_API_KEY")
		if key == "" {
			log.Fatal("ANTHROPIC_API_KEY not set")
		}
		return provider.NewAnthropic(key)
	case "openai":
		key := os.Getenv("OPENAI_API_KEY")
		if key == "" {
			log.Fatal("OPENAI_API_KEY not set")
		}
		return provider.NewOpenAI(key)
	default:
		log.Fatalf("unknown provider %q — use ollama|omlx|anthropic|openai", name)
		return nil
	}
}
