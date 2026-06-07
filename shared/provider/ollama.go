package provider

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"time"
)

// Ollama calls the Ollama native streaming API at /api/generate.
//
// Uses the native API (not /v1/chat/completions) because the done message
// includes eval_count and eval_duration, which give accurate TPS excluding
// prompt processing time. OpenAI-compat endpoint does not expose these.
//
// Default base URL: http://localhost:11434
// Env: OLLAMA_URL overrides base URL if set.
type Ollama struct {
	BaseURL string
	client  *http.Client
}

func NewOllama(baseURL string) *Ollama {
	if baseURL == "" {
		baseURL = "http://localhost:11434"
	}
	return &Ollama{
		BaseURL: strings.TrimRight(baseURL, "/"),
		client:  &http.Client{Timeout: 0}, // no timeout; caller uses context
	}
}

func (o *Ollama) Name() string { return "ollama" }

type ollamaReq struct {
	Model   string         `json:"model"`
	Prompt  string         `json:"prompt"`
	System  string         `json:"system,omitempty"`
	Stream  bool           `json:"stream"`
	Options map[string]any `json:"options,omitempty"`
}

type ollamaChunk struct {
	Response        string `json:"response"`
	Done            bool   `json:"done"`
	PromptEvalCount int    `json:"prompt_eval_count"`
	EvalCount       int    `json:"eval_count"`
	EvalDuration    int64  `json:"eval_duration"` // nanoseconds
}

func (o *Ollama) Complete(ctx context.Context, req Request) (Response, error) {
	body := ollamaReq{
		Model:  req.Model,
		Prompt: req.Prompt,
		System: req.System,
		Stream: true,
	}
	if req.MaxTokens > 0 || req.Temperature > 0 {
		body.Options = make(map[string]any)
		if req.MaxTokens > 0 {
			body.Options["num_predict"] = req.MaxTokens
		}
		if req.Temperature > 0 {
			body.Options["temperature"] = req.Temperature
		}
	}

	data, err := json.Marshal(body)
	if err != nil {
		return Response{}, err
	}

	httpReq, err := http.NewRequestWithContext(ctx, http.MethodPost,
		o.BaseURL+"/api/generate", bytes.NewReader(data))
	if err != nil {
		return Response{}, err
	}
	httpReq.Header.Set("Content-Type", "application/json")

	start := time.Now()
	resp, err := o.client.Do(httpReq)
	if err != nil {
		return Response{}, fmt.Errorf("ollama: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return Response{}, fmt.Errorf("ollama: HTTP %d", resp.StatusCode)
	}

	var (
		sb         strings.Builder
		ttft       time.Duration
		firstToken bool
		last       ollamaChunk
	)

	scanner := bufio.NewScanner(resp.Body)
	scanner.Buffer(make([]byte, 1024*1024), 1024*1024)
	for scanner.Scan() {
		line := scanner.Bytes()
		if len(line) == 0 {
			continue
		}
		var chunk ollamaChunk
		if err := json.Unmarshal(line, &chunk); err != nil {
			continue
		}
		if !firstToken && chunk.Response != "" {
			ttft = time.Since(start)
			firstToken = true
		}
		sb.WriteString(chunk.Response)
		if chunk.Done {
			last = chunk
			break
		}
	}
	if err := scanner.Err(); err != nil {
		return Response{}, fmt.Errorf("ollama: stream: %w", err)
	}

	total := time.Since(start)
	tps := 0.0
	if last.EvalDuration > 0 {
		tps = float64(last.EvalCount) / (float64(last.EvalDuration) / 1e9)
	} else if total.Seconds() > 0 && last.EvalCount > 0 {
		tps = float64(last.EvalCount) / total.Seconds()
	}

	return Response{
		Content:      sb.String(),
		InputTokens:  last.PromptEvalCount,
		OutputTokens: last.EvalCount,
		TTFT:         ttft,
		TotalLatency: total,
		TokensPerSec: tps,
	}, nil
}

// Unload evicts the model from memory by sending keep_alive=0.
// Call after a benchmark run to free RAM before loading the next model.
func (o *Ollama) Unload(model string) error {
	body := map[string]any{"model": model, "keep_alive": 0}
	data, _ := json.Marshal(body)
	resp, err := o.client.Post(o.BaseURL+"/api/generate", "application/json", bytes.NewReader(data))
	if err != nil {
		return fmt.Errorf("ollama unload: %w", err)
	}
	resp.Body.Close()
	return nil
}
