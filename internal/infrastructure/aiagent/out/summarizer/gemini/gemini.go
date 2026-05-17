package gemini

import (
	"context"
	"errors"
	"fmt"

	"google.golang.org/genai"
)

type Client struct {
	client      *genai.Client
	model       string
	prompt      string
	temperature float64
}

func New(ctx context.Context, baseURL, model, prompt, token string, temperature float64) (*Client, error) {
	cc := &genai.ClientConfig{
		APIKey:  token,
		Backend: genai.BackendGeminiAPI,
	}
	if baseURL != "" {
		cc.HTTPOptions = genai.HTTPOptions{BaseURL: baseURL}
	}

	client, err := genai.NewClient(ctx, cc)
	if err != nil {
		return nil, fmt.Errorf("gemini summarizer: create client: %w", err)
	}

	return &Client{
		client:      client,
		model:       model,
		prompt:      prompt,
		temperature: temperature,
	}, nil
}

func (c *Client) Summarize(ctx context.Context, text string, threshold int) (string, error) {
	temp := float32(c.temperature)
	cfg := &genai.GenerateContentConfig{
		SystemInstruction: &genai.Content{Parts: []*genai.Part{{Text: c.prompt}}},
		Temperature:       &temp,
		MaxOutputTokens:   int32(threshold),
	}

	res, err := c.client.Models.GenerateContent(ctx, c.model, genai.Text(text), cfg)
	if err != nil {
		return "", fmt.Errorf("gemini summarizer: generate content: %w", err)
	}

	out := res.Text()
	if out == "" {
		return "", errors.New("gemini summarizer: empty response")
	}

	return out, nil
}
