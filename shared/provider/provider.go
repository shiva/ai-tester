// Package provider defines the inference provider interface and common types.
//
// Metrics captured per response:
//
//	TTFT         - Time To First Token. Wall-clock from request send to first
//	               non-empty token received. Measures prompt processing latency
//	               and model warmup. Key differentiator between harnesses.
//
//	TotalLatency - Wall-clock from request send to stream close. Includes TTFT
//	               plus all generation time.
//
//	TokensPerSec - Generation throughput. Where the provider reports eval_duration
//	               (Ollama native API), that duration is used instead of wall-clock
//	               to exclude prompt processing time and give a clean TPS number.
//	               For OpenAI-compat providers, wall-clock is used (noisier).
//
//	InputTokens  - Prompt token count as reported by the provider.
//	               0 if provider does not report it in the stream.
//
//	OutputTokens - Generated token count as reported by the provider.
//	               0 if provider does not report it.
//
// Remote providers (Anthropic, OpenAI) include network RTT in all latency metrics.
// Do not compare raw latency/TPS between local and remote providers.
package provider

import (
	"context"
	"time"
)

// Provider is the common interface for all inference backends.
type Provider interface {
	// Name returns a short identifier: "ollama", "omlx", "openai", "anthropic".
	Name() string
	// Complete sends a prompt, collects the full streamed response, and returns metrics.
	Complete(ctx context.Context, req Request) (Response, error)
}

// Request is the normalized prompt input sent to any provider.
type Request struct {
	Model       string
	Prompt      string  // user message
	System      string  // system prompt; empty = omit
	MaxTokens   int     // 0 = provider default
	Temperature float64 // 0.0 = provider default (field omitted from request)
}

// Response is the normalized output from any provider.
type Response struct {
	Content      string
	InputTokens  int
	OutputTokens int
	TTFT         time.Duration
	TotalLatency time.Duration
	TokensPerSec float64
}
