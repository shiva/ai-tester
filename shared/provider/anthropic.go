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

// Anthropic calls the Anthropic Messages API with streaming.
//
// SSE event sequence used for metrics:
//   message_start       → input token count
//   content_block_delta → token text (TTFT measured at first non-empty delta)
//   message_delta       → output token count, stop reason
//
// TPS is wall-clock based. Anthropic does not expose generation-only duration.
// Latency includes network RTT to api.anthropic.com — not comparable to local TPS.
type Anthropic struct {
	apiKey string
	client *http.Client
}

func NewAnthropic(apiKey string) Provider {
	return &Anthropic{
		apiKey: apiKey,
		client: &http.Client{Timeout: 0},
	}
}

func (a *Anthropic) Name() string { return "anthropic" }

type anthropicReq struct {
	Model     string       `json:"model"`
	MaxTokens int          `json:"max_tokens"`
	System    string       `json:"system,omitempty"`
	Messages  []anthropicMsg `json:"messages"`
	Stream    bool         `json:"stream"`
}

type anthropicMsg struct {
	Role    string `json:"role"`
	Content string `json:"content"`
}

func (a *Anthropic) Complete(ctx context.Context, req Request) (Response, error) {
	maxTok := req.MaxTokens
	if maxTok == 0 {
		maxTok = 4096
	}

	body := anthropicReq{
		Model:     req.Model,
		MaxTokens: maxTok,
		System:    req.System,
		Messages:  []anthropicMsg{{Role: "user", Content: req.Prompt}},
		Stream:    true,
	}

	data, err := json.Marshal(body)
	if err != nil {
		return Response{}, err
	}

	httpReq, err := http.NewRequestWithContext(ctx, http.MethodPost,
		"https://api.anthropic.com/v1/messages", bytes.NewReader(data))
	if err != nil {
		return Response{}, err
	}
	httpReq.Header.Set("Content-Type", "application/json")
	httpReq.Header.Set("x-api-key", a.apiKey)
	httpReq.Header.Set("anthropic-version", "2023-06-01")

	start := time.Now()
	resp, err := a.client.Do(httpReq)
	if err != nil {
		return Response{}, fmt.Errorf("anthropic: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return Response{}, fmt.Errorf("anthropic: HTTP %d", resp.StatusCode)
	}

	var (
		sb         strings.Builder
		ttft       time.Duration
		firstToken bool
		inputTok   int
		outputTok  int
		eventType  string
	)

	scanner := bufio.NewScanner(resp.Body)
	scanner.Buffer(make([]byte, 1024*1024), 1024*1024)
	for scanner.Scan() {
		line := scanner.Text()
		switch {
		case strings.HasPrefix(line, "event: "):
			eventType = line[7:]
		case strings.HasPrefix(line, "data: "):
			payload := line[6:]
			switch eventType {
			case "message_start":
				var ev struct {
					Message struct {
						Usage struct {
							InputTokens int `json:"input_tokens"`
						} `json:"usage"`
					} `json:"message"`
				}
				if err := json.Unmarshal([]byte(payload), &ev); err == nil {
					inputTok = ev.Message.Usage.InputTokens
				}
			case "content_block_delta":
				var ev struct {
					Delta struct {
						Text string `json:"text"`
					} `json:"delta"`
				}
				if err := json.Unmarshal([]byte(payload), &ev); err == nil && ev.Delta.Text != "" {
					if !firstToken {
						ttft = time.Since(start)
						firstToken = true
					}
					sb.WriteString(ev.Delta.Text)
				}
			case "message_delta":
				var ev struct {
					Usage struct {
						OutputTokens int `json:"output_tokens"`
					} `json:"usage"`
				}
				if err := json.Unmarshal([]byte(payload), &ev); err == nil {
					outputTok = ev.Usage.OutputTokens
				}
			}
		}
	}
	if err := scanner.Err(); err != nil {
		return Response{}, fmt.Errorf("anthropic: stream: %w", err)
	}

	total := time.Since(start)
	tps := 0.0
	if total.Seconds() > 0 && outputTok > 0 {
		tps = float64(outputTok) / total.Seconds()
	}

	return Response{
		Content:      sb.String(),
		InputTokens:  inputTok,
		OutputTokens: outputTok,
		TTFT:         ttft,
		TotalLatency: total,
		TokensPerSec: tps,
	}, nil
}
