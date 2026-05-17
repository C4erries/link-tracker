package summarizer

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strconv"
	"strings"
)

var ErrUnauthorized = errors.New("yandex summarizer: unauthorized")

type YandexClient struct {
	httpClient  *http.Client
	baseURL     string
	modelURI    string
	prompt      string
	token       string
	temperature float64
}

func New(httpClient *http.Client, baseURL, modelURI, prompt, token string, temperature float64) *YandexClient {
	return &YandexClient{
		httpClient:  httpClient,
		baseURL:     strings.TrimRight(baseURL, "/"),
		modelURI:    modelURI,
		prompt:      prompt,
		token:       token,
		temperature: temperature,
	}
}

func (c *YandexClient) Summarize(ctx context.Context, text string, threshold int) (string, error) {
	reqBody := completionRequest{
		ModelURI: c.modelURI,
		CompletionOptions: completionOptions{
			Stream:      false,
			Temperature: c.temperature,
			MaxTokens:   strconv.Itoa(threshold),
		},
		Messages: []completionMessage{
			{Role: "user", Text: c.prompt + "\n\n" + text},
		},
	}

	bodyBytes, err := json.Marshal(reqBody)
	if err != nil {
		return "", fmt.Errorf("yandex summarizer: marshal request: %w", err)
	}

	url := c.baseURL + "/foundationModels/v1/completion"
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, url, bytes.NewReader(bodyBytes))
	if err != nil {
		return "", fmt.Errorf("yandex summarizer: build request: %w", err)
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Api-Key "+c.token)

	resp, err := c.httpClient.Do(req)
	if err != nil {
		return "", fmt.Errorf("yandex summarizer: do request: %w", err)
	}
	defer func() { _, _ = io.Copy(io.Discard, resp.Body); _ = resp.Body.Close() }()

	if resp.StatusCode == http.StatusUnauthorized || resp.StatusCode == http.StatusForbidden {
		return "", fmt.Errorf("%w: status %d", ErrUnauthorized, resp.StatusCode)
	}
	if resp.StatusCode != http.StatusOK {
		return "", fmt.Errorf("yandex summarizer: unexpected status %d", resp.StatusCode)
	}

	var result completionResponse
	if err = json.NewDecoder(resp.Body).Decode(&result); err != nil {
		return "", fmt.Errorf("yandex summarizer: decode response: %w", err)
	}

	if len(result.Result.Alternatives) == 0 {
		return "", errors.New("yandex summarizer: no alternatives in response")
	}

	return result.Result.Alternatives[0].Message.Text, nil
}

type completionRequest struct {
	ModelURI          string              `json:"modelUri"`
	CompletionOptions completionOptions   `json:"completionOptions"`
	Messages          []completionMessage `json:"messages"`
}

type completionOptions struct {
	Stream      bool    `json:"stream"`
	Temperature float64 `json:"temperature,omitempty"`
	MaxTokens   string  `json:"maxTokens,omitempty"`
}

type completionMessage struct {
	Role string `json:"role"`
	Text string `json:"text"`
}

type completionResponse struct {
	Result completionResult `json:"result"`
}

type completionResult struct {
	Alternatives []completionAlternative `json:"alternatives"`
	ModelVersion string                  `json:"modelVersion"`
}

type completionAlternative struct {
	Message completionMessage `json:"message"`
	Status  string            `json:"status"`
}
