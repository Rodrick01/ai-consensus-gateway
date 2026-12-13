package ai

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"time"
)

const (
	// DefaultGPTModel is used when no model is configured.
	DefaultGPTModel      = "gpt-6-luna"
	defaultOpenAIBaseURL = "https://api.openai.com"
)

// GPTProvider calls the OpenAI Chat Completions API over REST.
type GPTProvider struct {
	apiKey     string
	model      string
	baseURL    string
	httpClient *http.Client
}

// NewGPTProvider returns a provider for the given key. An empty model means
// DefaultGPTModel.
func NewGPTProvider(apiKey, model string) *GPTProvider {
	if model == "" {
		model = DefaultGPTModel
	}
	return &GPTProvider{
		apiKey:     apiKey,
		model:      model,
		baseURL:    defaultOpenAIBaseURL,
		httpClient: &http.Client{Timeout: 120 * time.Second},
	}
}

// Name implements LLMProvider.
func (p *GPTProvider) Name() string { return "gpt" }

type gptMessage struct {
	Role    string `json:"role"`
	Content string `json:"content"`
}

type gptRequest struct {
	Model    string       `json:"model"`
	Messages []gptMessage `json:"messages"`
}

type gptResponse struct {
	Choices []struct {
		Message struct {
			Content string `json:"content"`
			Refusal string `json:"refusal"`
		} `json:"message"`
		FinishReason string `json:"finish_reason"`
	} `json:"choices"`
}

// Ask implements LLMProvider.
func (p *GPTProvider) Ask(ctx context.Context, prompt string) (string, error) {
	if p.apiKey == "" {
		return "", errors.New("gpt: OPENAI_API_KEY is not set")
	}

	url := p.baseURL + "/v1/chat/completions"
	header := http.Header{"Authorization": []string{"Bearer " + p.apiKey}}
	request := gptRequest{Model: p.model, Messages: []gptMessage{{Role: "user", Content: prompt}}}

	var response gptResponse
	if err := postJSON(ctx, p.httpClient, p.Name(), url, header, request, &response); err != nil {
		return "", err
	}

	if len(response.Choices) == 0 {
		return "", errors.New("gpt returned no choices")
	}
	choice := response.Choices[0]
	if choice.Message.Refusal != "" {
		return "", fmt.Errorf("gpt declined the request: %s", choice.Message.Refusal)
	}
	if choice.Message.Content == "" {
		return "", fmt.Errorf("gpt returned no text (finish reason %q)", choice.FinishReason)
	}
	return choice.Message.Content, nil
}
