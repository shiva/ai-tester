// bench-domain — custom domain-specific prompt evaluation.
//
// PURPOSE: Test whether a model/harness is useful for YOUR specific tasks.
// Define prompts and pass/fail checks in a JSON config file.
// All providers supported.
//
// METRICS (per prompt):
//
//	pass             1 if all checks pass, 0 if any fail.
//
//	checks_passed    Number of individual checks that passed.
//	checks_total     Total number of checks for this prompt.
//
//	ttft_ms          Time to first token (milliseconds).
//	total_latency_ms Full request duration (milliseconds).
//
// METRICS (summary):
//
//	suite_score      Fraction of prompts where all checks passed.
//	                 This is the primary "is this model useful for me" signal.
//
// CONFIG FILE FORMAT (JSON):
//
//	{
//	  "name": "My coding assistant",
//	  "system": "You are a helpful coding assistant.",   // optional global system prompt
//	  "prompts": [
//	    {
//	      "id": "go-errors",
//	      "prompt": "Write a Go function that opens a file and returns its contents.",
//	      "system": "...",   // optional per-prompt override
//	      "max_tokens": 500, // optional
//	      "checks": [
//	        { "type": "contains",     "value": "error" },
//	        { "type": "contains",     "value": "os.Open" },
//	        { "type": "not_contains", "value": "panic(" },
//	        { "type": "max_words",    "value": "300" },
//	        { "type": "min_words",    "value": "20" },
//	        { "type": "json_valid"                    },
//	        { "type": "regex",        "value": "func \\w+" }
//	      ]
//	    }
//	  ]
//	}
//
// CHECK TYPES:
//
//	contains      Response contains value (case-insensitive)
//	not_contains  Response does not contain value (case-insensitive)
//	max_words     Word count <= value
//	min_words     Word count >= value
//	json_valid    Response is valid JSON (strips ``` fences first)
//	starts_with   Response starts with value (case-insensitive, trimmed)
//	regex         Response matches Go regex pattern
//
// USAGE:
//
//	bench-domain -config prompts/domain.json -provider ollama -model llama3.2:3b
//	bench-domain -config prompts/domain.json -provider anthropic -model claude-haiku-4-5-20251001 -v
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

// --- Config schema ---

type Suite struct {
	Name    string         `json:"name"`
	System  string         `json:"system"`
	Prompts []PromptConfig `json:"prompts"`
}

type PromptConfig struct {
	ID        string  `json:"id"`
	Prompt    string  `json:"prompt"`
	System    string  `json:"system"`    // overrides suite-level system if set
	MaxTokens int     `json:"max_tokens"` // 0 = provider default
	Checks    []Check `json:"checks"`
}

type Check struct {
	Type  string `json:"type"`
	Value string `json:"value"`
}

// --- Scoring ---

func runChecks(response string, checks []Check) (passed int, failures []string) {
	words := strings.Fields(response)
	for _, c := range checks {
		ok, reason := evalCheck(response, words, c)
		if ok {
			passed++
		} else {
			failures = append(failures, fmt.Sprintf("%s: %s", c.Type, reason))
		}
	}
	return passed, failures
}

func evalCheck(response string, words []string, c Check) (bool, string) {
	lower := strings.ToLower(response)
	val := strings.ToLower(c.Value)

	switch c.Type {
	case "contains":
		if !strings.Contains(lower, val) {
			return false, fmt.Sprintf("missing %q", c.Value)
		}
	case "not_contains":
		if strings.Contains(lower, val) {
			return false, fmt.Sprintf("found forbidden %q", c.Value)
		}
	case "max_words":
		var max int
		fmt.Sscanf(c.Value, "%d", &max)
		if len(words) > max {
			return false, fmt.Sprintf("%d words > max %d", len(words), max)
		}
	case "min_words":
		var min int
		fmt.Sscanf(c.Value, "%d", &min)
		if len(words) < min {
			return false, fmt.Sprintf("%d words < min %d", len(words), min)
		}
	case "json_valid":
		trimmed := strings.TrimSpace(response)
		if strings.HasPrefix(trimmed, "```") {
			lines := strings.Split(trimmed, "\n")
			if len(lines) > 2 {
				trimmed = strings.Join(lines[1:len(lines)-1], "\n")
			}
		}
		if !json.Valid([]byte(trimmed)) {
			return false, "not valid JSON"
		}
	case "starts_with":
		trimmed := strings.TrimSpace(strings.ToLower(response))
		if !strings.HasPrefix(trimmed, val) {
			return false, fmt.Sprintf("does not start with %q", c.Value)
		}
	case "regex":
		re, err := regexp.Compile(c.Value)
		if err != nil {
			return false, fmt.Sprintf("bad regex: %v", err)
		}
		if !re.MatchString(response) {
			return false, fmt.Sprintf("pattern %q did not match", c.Value)
		}
	default:
		return false, fmt.Sprintf("unknown check type %q", c.Type)
	}
	return true, ""
}

// --- Main ---

func main() {
	var (
		configPath   = flag.String("config", "", "path to domain JSON config (required)")
		providerName = flag.String("provider", "ollama", "provider: ollama|omlx|anthropic|openai")
		model        = flag.String("model", "", "model name (required)")
		ollamaURL    = flag.String("ollama-url", "http://localhost:11434", "Ollama base URL")
		omlxURL      = flag.String("omlx-url", "http://localhost:8080", "oMLX base URL")
		resultsDir   = flag.String("results", "results", "output directory")
		timeout      = flag.Duration("timeout", 10*time.Minute, "per-request timeout")
		noUnload     = flag.Bool("no-unload", false, "skip unloading model from memory after run (ollama only)")
		verbose      = flag.Bool("v", false, "print model responses and check failures")
	)
	flag.Parse()

	if *configPath == "" || *model == "" {
		fmt.Fprintln(os.Stderr, "error: -config and -model are required")
		flag.Usage()
		os.Exit(1)
	}

	suite := loadSuite(*configPath)
	p := buildProvider(*providerName, *ollamaURL, *omlxURL)

	w, err := output.NewWriter(*resultsDir, "bench-domain")
	if err != nil {
		log.Fatal(err)
	}
	defer w.Close()
	fmt.Fprintf(os.Stderr, "results → %s\n\n", w.Path())

	fmt.Printf("bench-domain  suite=%q  provider=%-10s model=%s\n\n",
		suite.Name, p.Name(), *model)
	fmt.Printf("%-12s  %-8s  %8s  %10s  %s\n",
		"id", "result", "ttft_ms", "latency_ms", "checks")
	fmt.Println(strings.Repeat("-", 64))

	totalPass := 0
	for _, pc := range suite.Prompts {
		system := pc.System
		if system == "" {
			system = suite.System
		}

		ctx, cancel := context.WithTimeout(context.Background(), *timeout)
		resp, err := p.Complete(ctx, provider.Request{
			Model:     *model,
			Prompt:    pc.Prompt,
			System:    system,
			MaxTokens: pc.MaxTokens,
		})
		cancel()

		if err != nil {
			fmt.Printf("%-12s  ERROR: %v\n", pc.ID, err)
			continue
		}

		passed, failures := runChecks(resp.Content, pc.Checks)
		allPass := passed == len(pc.Checks)
		if allPass {
			totalPass++
		}

		result := "PASS"
		if !allPass {
			result = fmt.Sprintf("FAIL %d/%d", passed, len(pc.Checks))
		}

		ttftMs := float64(resp.TTFT.Milliseconds())
		latMs := float64(resp.TotalLatency.Milliseconds())

		fmt.Printf("%-12s  %-8s  %8.1f  %10.1f  checks=%d/%d\n",
			pc.ID, result, ttftMs, latMs, passed, len(pc.Checks))

		if *verbose {
			if len(failures) > 0 {
				for _, f := range failures {
					fmt.Printf("             ! %s\n", f)
				}
			}
			fmt.Printf("  response: %s\n", strings.TrimSpace(resp.Content))
		}

		_ = w.Write(output.Result{
			Benchmark: "bench-domain",
			Provider:  p.Name(),
			Model:     *model,
			Metrics: map[string]any{
				"pass":             allPass,
				"checks_passed":    passed,
				"checks_total":     len(pc.Checks),
				"ttft_ms":          ttftMs,
				"total_latency_ms": latMs,
				"failures":         failures,
			},
			Meta: map[string]any{
				"suite":     suite.Name,
				"prompt_id": pc.ID,
			},
		})
	}

	suiteScore := 0.0
	if len(suite.Prompts) > 0 {
		suiteScore = float64(totalPass) / float64(len(suite.Prompts))
	}

	fmt.Printf("\nsuite_score: %d/%d = %.3f\n", totalPass, len(suite.Prompts), suiteScore)

	_ = w.Write(output.Result{
		Benchmark: "bench-domain",
		Provider:  p.Name(),
		Model:     *model,
		Metrics: map[string]any{
			"suite_score":    suiteScore,
			"prompts_passed": totalPass,
			"prompts_total":  len(suite.Prompts),
		},
		Meta: map[string]any{"type": "summary", "suite": suite.Name, "hw": hardware.Detect()},
	})

	if *providerName == "ollama" && !*noUnload {
		fmt.Fprintf(os.Stderr, "unloading %s from memory...\n", *model)
		if err := provider.NewOllama(*ollamaURL).Unload(*model); err != nil {
			log.Printf("unload: %v", err)
		}
	}
}

func loadSuite(path string) Suite {
	data, err := os.ReadFile(path)
	if err != nil {
		log.Fatalf("load config: %v", err)
	}
	var s Suite
	if err := json.Unmarshal(data, &s); err != nil {
		log.Fatalf("parse config: %v", err)
	}
	if len(s.Prompts) == 0 {
		log.Fatal("config has no prompts")
	}
	return s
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
