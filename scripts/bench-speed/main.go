// bench-speed — inference performance benchmark for local harnesses.
//
// PURPOSE: Compare harness performance (ollama vs omlx) for the same model.
// Remote providers are excluded; network RTT makes latency incomparable.
//
// METRICS:
//
//	ttft_ms          Time to first token (milliseconds).
//	                 Measures prompt processing + model warmup latency.
//	                 Key harness differentiator: same model, faster TTFT = faster prompt eval.
//
//	tps              Tokens per second.
//	                 For Ollama: uses provider-reported eval_duration (excludes prompt processing).
//	                 For oMLX:  wall-clock based (total_latency - not TTFT), noisier.
//
//	total_latency_ms Full wall-clock request duration (ms).
//
//	input_tokens     Prompt token count (provider-reported).
//	output_tokens    Generated token count (provider-reported).
//
//	ttft_stddev      Std deviation of TTFT across runs. High = harness is unstable.
//	tps_stddev       Std deviation of TPS across runs.
//
// PROMPTS: Three built-in prompt lengths to surface how TPS degrades with context:
//   - short:  single arithmetic question (~8 tokens)
//   - medium: technical explanation request (~30 tokens)
//   - long:   system design scenario with full context (~200 tokens)
//
// OUTPUT: results/YYYY-MM-DD/bench-speed.jsonl (one JSON object per run)
//
// USAGE:
//
//	bench-speed -model llama3.2:3b
//	bench-speed -provider omlx -model mlx-community/Llama-3.2-3B-4bit -runs 5
//	bench-speed -provider ollama -ollama-url http://localhost:11434 -model llama3.2:3b -runs 3
package main

import (
	"context"
	"flag"
	"fmt"
	"log"
	"math"
	"os"
	"strings"
	"time"

	"github.com/shiva/ai-tester/shared/hardware"
	"github.com/shiva/ai-tester/shared/output"
	"github.com/shiva/ai-tester/shared/provider"
)

type promptCase struct {
	name   string
	prompt string
}

var builtinPrompts = []promptCase{
	{
		name:   "short",
		prompt: "What is 17 multiplied by 43?",
	},
	{
		name:   "medium",
		prompt: "Explain the difference between a mutex and a semaphore. Include a brief code example for each.",
	},
	{
		name:   "long",
		prompt: `You are reviewing a distributed system with the following properties:
12 microservices communicate over gRPC. A sidecar proxy (Envoy) handles load balancing and mTLS.
PostgreSQL with read replicas serves as the primary data store. Redis sits in front of the database
for hot data. The system processes 50,000 requests per second at peak. The latency SLA is p99 < 100ms.

The team observes intermittent p99 spikes to 500ms during peak load. Spikes correlate with cache miss
storms when hot keys expire. Describe: (1) root cause analysis approach, (2) three distinct solutions
with different tradeoff profiles, (3) which solution you would implement first and why.`,
	},
}

func main() {
	var (
		providerName = flag.String("provider", "ollama", "provider: ollama|omlx")
		model        = flag.String("model", "", "model name (required)")
		runs         = flag.Int("runs", 3, "number of runs per prompt (for variance)")
		ollamaURL    = flag.String("ollama-url", "http://localhost:11434", "Ollama base URL")
		omlxURL      = flag.String("omlx-url", "http://localhost:8080", "oMLX base URL")
		resultsDir   = flag.String("results", "results", "output directory")
		timeout      = flag.Duration("timeout", 10*time.Minute, "per-request timeout")
		noUnload     = flag.Bool("no-unload", false, "skip unloading model from memory after run (ollama only)")
	)
	flag.Parse()

	if *model == "" {
		fmt.Fprintln(os.Stderr, "error: -model is required")
		flag.Usage()
		os.Exit(1)
	}

	hw := hardware.Detect()

	var (
		p      provider.Provider
		ollama *provider.Ollama
	)
	switch *providerName {
	case "ollama":
		ollama = provider.NewOllama(*ollamaURL)
		p = ollama
	case "omlx":
		p = provider.NewOMLX(*omlxURL)
	default:
		log.Fatalf("unknown provider %q — use ollama|omlx", *providerName)
	}

	w, err := output.NewWriter(*resultsDir, "bench-speed")
	if err != nil {
		log.Fatal(err)
	}
	defer w.Close()
	fmt.Fprintf(os.Stderr, "results → %s\n\n", w.Path())

	fmt.Printf("bench-speed  provider=%-8s model=%s  runs=%d\n\n", p.Name(), *model, *runs)
	fmt.Printf("%-8s  %-6s  %10s  %8s  %14s  %8s\n",
		"prompt", "run", "ttft_ms", "tps", "latency_ms", "out_tok")
	fmt.Println(strings.Repeat("-", 62))

	for _, pt := range builtinPrompts {
		var ttfts, tpss, latencies []float64

		for i := range *runs {
			ctx, cancel := context.WithTimeout(context.Background(), *timeout)
			resp, err := p.Complete(ctx, provider.Request{
				Model:  *model,
				Prompt: pt.prompt,
			})
			cancel()

			if err != nil {
				fmt.Printf("%-8s  %-6d  ERROR: %v\n", pt.name, i+1, err)
				continue
			}

			ttftMs := float64(resp.TTFT.Milliseconds())
			latMs := float64(resp.TotalLatency.Milliseconds())
			ttfts = append(ttfts, ttftMs)
			tpss = append(tpss, resp.TokensPerSec)
			latencies = append(latencies, latMs)

			fmt.Printf("%-8s  %-6d  %10.1f  %8.1f  %14.1f  %8d\n",
				pt.name, i+1, ttftMs, resp.TokensPerSec, latMs, resp.OutputTokens)

			if err := w.Write(output.Result{
				Benchmark: "bench-speed",
				Provider:  p.Name(),
				Model:     *model,
				Metrics: map[string]any{
					"ttft_ms":          ttftMs,
					"tps":              resp.TokensPerSec,
					"total_latency_ms": latMs,
					"input_tokens":     resp.InputTokens,
					"output_tokens":    resp.OutputTokens,
				},
				Meta: map[string]any{
					"prompt_name": pt.name,
					"run":         i + 1,
				},
			}); err != nil {
				log.Printf("write result: %v", err)
			}
		}

		if len(ttfts) >= 2 {
			fmt.Printf("%-8s  %-6s  %10.1f  %8.1f  %14.1f  (mean)\n",
				pt.name, "mean", mean(ttfts), mean(tpss), mean(latencies))
			fmt.Printf("%-8s  %-6s  %10.1f  %8.1f  %14.1f  (stddev)\n",
				pt.name, "σ", stddev(ttfts), stddev(tpss), stddev(latencies))
		}
		fmt.Println()
	}

	if err := w.Write(output.Result{
		Benchmark: "bench-speed",
		Provider:  p.Name(),
		Model:     *model,
		Metrics:   map[string]any{},
		Meta:      map[string]any{"type": "summary", "hw": hw},
	}); err != nil {
		log.Printf("write summary: %v", err)
	}

	if ollama != nil && !*noUnload {
		fmt.Fprintf(os.Stderr, "unloading %s from memory...\n", *model)
		if err := ollama.Unload(*model); err != nil {
			log.Printf("unload: %v", err)
		}
	}
}

func mean(xs []float64) float64 {
	if len(xs) == 0 {
		return 0
	}
	s := 0.0
	for _, x := range xs {
		s += x
	}
	return s / float64(len(xs))
}

func stddev(xs []float64) float64 {
	if len(xs) < 2 {
		return 0
	}
	m := mean(xs)
	s := 0.0
	for _, x := range xs {
		d := x - m
		s += d * d
	}
	return math.Sqrt(s / float64(len(xs)))
}
