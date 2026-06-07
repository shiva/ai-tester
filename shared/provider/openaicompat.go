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

// openAICompat implements the OpenAI-compatible chat completions streaming API.
// Used by oMLX (local Apple Silicon inference) and OpenAI (remote).
//
// TPS is wall-clock based (output_tokens / total_latency) because the
// OpenAI-compat spec does not expose eval_duration. For remote providers
// (OpenAI) this includes network RTT — do not compare with local TPS.
//
// Token counts come from the usage chunk sent after [DONE] when
// stream_options.include_usage is true (supported by OpenAI; oMLX may vary).
type openAICompat struct {
	name    string
	baseURL string
	apiKey  string
	client  *http.Client
}

// NewOMLX returns a provider targeting oMLX on Apple Silicon.
// Default base URL: http://localhost:8080 (mlx-lm server default).
func NewOMLX(baseURL string) Provider {
	if baseURL == "" {
		baseURL = "http://localhost:8080"
	}
	return &openAICompat{
		name:    "omlx",
		baseURL: strings.TrimRight(baseURL, "/"),
		client:  &http.Client{Timeout: 0},
	}
}

// NewOpenAI returns a provider targeting the OpenAI API.
func NewOpenAI(apiKey string) Provider {
	return &openAICompat{
		name:    "openai",
		baseURL: "https://api.openai.com",
		apiKey:  apiKey,
		client:  &http.Client{Timeout: 0},
	}
}

func (p *openAICompat) Name() string { return p.name }

type oaiReq struct {
	Model         string            `json:"model"`
	Messages      []oaiMsg          `json:"messages"`
	MaxTokens     int               `json:"max_tokens,omitempty"`
	Temperature   float64           `json:"temperature,omitempty"`
	Stream        bool              `json:"stream"`
	StreamOptions *oaiStreamOptions `json:"stream_options,omitempty"`
}

type oaiMsg struct {
	Role    string `json:"role"`
	Content string `json:"content"`
}

type oaiStreamOptions struct {
	IncludeUsage bool `json:"include_usage"`
}

type oaiChunk struct {
	Choices []struct {
		Delta struct {
			Content string `json:"content"`
		} `json:"delta"`
	} `json:"choices"`
	Usage *struct {
		PromptTokens     int `json:"prompt_tokens"`
		CompletionTokens int `json:"completion_tokens"`
	} `json:"usage"`
}

func (p *openAICompat) Complete(ctx context.Context, req Request) (Response, error) {
	msgs := make([]oaiMsg, 0, 2)
	if req.System != "" {
		msgs = append(msgs, oaiMsg{Role: "system", Content: req.System})
	}
	msgs = append(msgs, oaiMsg{Role: "user", Content: req.Prompt})

	body := oaiReq{
		Model:         req.Model,
		Messages:      msgs,
		Stream:        true,
		StreamOptions: &oaiStreamOptions{IncludeUsage: true},
	}
	if req.MaxTokens > 0 {
		body.MaxTokens = req.MaxTokens
	}
	if req.Temperature > 0 {
		body.Temperature = req.Temperature
	}

	data, err := json.Marshal(body)
	if err != nil {
		return Response{}, err
	}

	httpReq, err := http.NewRequestWithContext(ctx, http.MethodPost,
		p.baseURL+"/v1/chat/completions", bytes.NewReader(data))
	if err != nil {
		return Response{}, err
	}
	httpReq.Header.Set("Content-Type", "application/json")
	if p.apiKey != "" {
		httpReq.Header.Set("Authorization", "Bearer "+p.apiKey)
	}

	start := time.Now()
	resp, err := p.client.Do(httpReq)
	if err != nil {
		return Response{}, fmt.Errorf("%s: %w", p.name, err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return Response{}, fmt.Errorf("%s: HTTP %d", p.name, resp.StatusCode)
	}

	var (
		sb         strings.Builder
		ttft       time.Duration
		firstToken bool
		inputTok   int
		outputTok  int
	)

	scanner := bufio.NewScanner(resp.Body)
	scanner.Buffer(make([]byte, 1024*1024), 1024*1024)
	for scanner.Scan() {
		line := scanner.Text()
		if !strings.HasPrefix(line, "data: ") {
			continue
		}
		payload := line[6:]
		if payload == "[DONE]" {
			break
		}
		var chunk oaiChunk
		if err := json.Unmarshal([]byte(payload), &chunk); err != nil {
			continue
		}
		if chunk.Usage != nil {
			inputTok = chunk.Usage.PromptTokens
			outputTok = chunk.Usage.CompletionTokens
		}
		for _, c := range chunk.Choices {
			if c.Delta.Content != "" {
				if !firstToken {
					ttft = time.Since(start)
					firstToken = true
				}
				sb.WriteString(c.Delta.Content)
			}
		}
	}
	if err := scanner.Err(); err != nil {
		return Response{}, fmt.Errorf("%s: stream: %w", p.name, err)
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
