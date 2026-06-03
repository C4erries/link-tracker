package avro

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"

	"github.com/linkedin/goavro/v2"
)

const (
	defaultSchemaRegistryTimeout = 5 * time.Second
)

var (
	ErrSchemaRegistryURLRequired    = errors.New("schema registry url is required")
	ErrSchemaRegistrySubjectNil     = errors.New("schema registry subject is required")
	ErrSchemaRegistrySchemaRequired = errors.New("schema definition is required")
	ErrSchemaRegistrySchemaIDBad    = errors.New("schema registry returned invalid schema id")
	ErrSchemaRegistrySchemaMissing  = errors.New("schema registry returned empty schema")
)

type SchemaRegistryClient struct {
	baseURL    string
	httpClient *http.Client

	cacheMu           sync.RWMutex
	schemaIDBySubject map[string]uint32
	codecByID         map[uint32]*goavro.Codec

	compatibilityMu  sync.RWMutex
	compatibilitySet map[string]struct{}
}

func NewSchemaRegistryClient(rawURL string, timeout time.Duration) (*SchemaRegistryClient, error) {
	if timeout <= 0 {
		timeout = defaultSchemaRegistryTimeout
	}

	return NewSchemaRegistryClientWithHTTPClient(rawURL, &http.Client{Timeout: timeout})
}

// NewSchemaRegistryClientWithHTTPClient builds the client with a caller-provided
// *http.Client. This allows wrapping the transport with reliability primitives
// (timeout, retry, circuit breaker).
func NewSchemaRegistryClientWithHTTPClient(rawURL string, httpClient *http.Client) (*SchemaRegistryClient, error) {
	baseURL := strings.TrimSpace(rawURL)
	if baseURL == "" {
		return nil, ErrSchemaRegistryURLRequired
	}

	parsedURL, err := url.Parse(baseURL)
	if err != nil || parsedURL.Scheme == "" || parsedURL.Host == "" {
		return nil, fmt.Errorf("invalid schema registry url %q", baseURL)
	}

	if httpClient == nil {
		httpClient = &http.Client{Timeout: defaultSchemaRegistryTimeout}
	}

	return &SchemaRegistryClient{
		baseURL:           strings.TrimRight(baseURL, "/"),
		httpClient:        httpClient,
		schemaIDBySubject: make(map[string]uint32),
		codecByID:         make(map[uint32]*goavro.Codec),
		compatibilitySet:  make(map[string]struct{}),
	}, nil
}

func (c *SchemaRegistryClient) RegisterSchema(ctx context.Context, subject, schema string) (uint32, error) {
	subject = strings.TrimSpace(subject)
	if subject == "" {
		return 0, ErrSchemaRegistrySubjectNil
	}

	schema = strings.TrimSpace(schema)
	if schema == "" {
		return 0, ErrSchemaRegistrySchemaRequired
	}

	if cachedID, ok := c.cachedSchemaID(subject); ok {
		return cachedID, nil
	}

	requestBody, err := json.Marshal(struct {
		Schema     string `json:"schema"`
		SchemaType string `json:"schemaType"`
	}{
		Schema:     schema,
		SchemaType: "AVRO",
	})
	if err != nil {
		return 0, fmt.Errorf("marshal schema register request: %w", err)
	}

	endpoint := fmt.Sprintf("%s/subjects/%s/versions", c.baseURL, url.PathEscape(subject))

	responseBody, err := c.doJSONRequest(ctx, http.MethodPost, endpoint, requestBody)
	if err != nil {
		return 0, fmt.Errorf("register schema subject=%s: %w", subject, err)
	}

	var registerResponse struct {
		ID uint32 `json:"id"`
	}

	if err = json.Unmarshal(responseBody, &registerResponse); err != nil {
		return 0, fmt.Errorf("decode schema register response: %w", err)
	}

	if registerResponse.ID == 0 {
		return 0, ErrSchemaRegistrySchemaIDBad
	}

	c.cacheMu.Lock()
	c.schemaIDBySubject[subject] = registerResponse.ID
	c.cacheMu.Unlock()

	return registerResponse.ID, nil
}

func (c *SchemaRegistryClient) CodecByID(ctx context.Context, schemaID uint32) (*goavro.Codec, error) {
	if schemaID == 0 {
		return nil, ErrSchemaRegistrySchemaIDBad
	}

	if cachedCodec, ok := c.cachedCodec(schemaID); ok {
		return cachedCodec, nil
	}

	endpoint := fmt.Sprintf("%s/schemas/ids/%d", c.baseURL, schemaID)

	responseBody, err := c.doJSONRequest(ctx, http.MethodGet, endpoint, nil)
	if err != nil {
		return nil, fmt.Errorf("fetch schema by id=%d: %w", schemaID, err)
	}

	var fetchResponse struct {
		Schema string `json:"schema"`
	}

	if err = json.Unmarshal(responseBody, &fetchResponse); err != nil {
		return nil, fmt.Errorf("decode schema by id response: %w", err)
	}

	schema := strings.TrimSpace(fetchResponse.Schema)
	if schema == "" {
		return nil, ErrSchemaRegistrySchemaMissing
	}

	codec, err := goavro.NewCodec(schema)
	if err != nil {
		return nil, fmt.Errorf("build avro codec from schema id=%d: %w", schemaID, err)
	}

	c.cacheMu.Lock()
	c.codecByID[schemaID] = codec
	c.cacheMu.Unlock()

	return codec, nil
}

func (c *SchemaRegistryClient) SetCompatibility(ctx context.Context, subject, mode string) error {
	subject = strings.TrimSpace(subject)
	if subject == "" {
		return ErrSchemaRegistrySubjectNil
	}

	mode = strings.TrimSpace(mode)
	if mode == "" {
		return errors.New("compatibility mode is required")
	}

	requestBody, err := json.Marshal(struct {
		Compatibility string `json:"compatibility"`
	}{Compatibility: mode})
	if err != nil {
		return fmt.Errorf("marshal set compatibility request: %w", err)
	}

	endpoint := fmt.Sprintf("%s/config/%s", c.baseURL, url.PathEscape(subject))

	if _, err = c.doJSONRequest(ctx, http.MethodPut, endpoint, requestBody); err != nil {
		return fmt.Errorf("set compatibility subject=%s mode=%s: %w", subject, mode, err)
	}

	return nil
}

// EnsureCompatibility calls SetCmpatibility for the given subject onlyy once per client lifetime
func (c *SchemaRegistryClient) EnsureCompatibility(ctx context.Context, subject, mode string) error {
	subject = strings.TrimSpace(subject)
	if subject == "" {
		return ErrSchemaRegistrySubjectNil
	}

	c.compatibilityMu.RLock()
	_, done := c.compatibilitySet[subject]
	c.compatibilityMu.RUnlock()

	if done {
		return nil
	}

	if err := c.SetCompatibility(ctx, subject, mode); err != nil {
		return err
	}

	c.compatibilityMu.Lock()
	c.compatibilitySet[subject] = struct{}{}
	c.compatibilityMu.Unlock()

	return nil
}

func (c *SchemaRegistryClient) CheckAvailable(ctx context.Context) error {
	endpoint := fmt.Sprintf("%s/subjects", c.baseURL)

	if _, err := c.doJSONRequest(ctx, http.MethodGet, endpoint, nil); err != nil {
		return fmt.Errorf("check schema registry availability: %w", err)
	}

	return nil
}

func (c *SchemaRegistryClient) cachedSchemaID(subject string) (uint32, bool) {
	c.cacheMu.RLock()
	defer c.cacheMu.RUnlock()

	schemaID, ok := c.schemaIDBySubject[subject]

	return schemaID, ok
}

func (c *SchemaRegistryClient) cachedCodec(schemaID uint32) (*goavro.Codec, bool) {
	c.cacheMu.RLock()
	defer c.cacheMu.RUnlock()

	codec, ok := c.codecByID[schemaID]

	return codec, ok
}

func (c *SchemaRegistryClient) doJSONRequest(
	ctx context.Context,
	method string,
	endpoint string,
	body []byte,
) ([]byte, error) {
	if body == nil {
		body = []byte{}
	}

	buildReq := func() (*http.Request, error) {
		req, err := http.NewRequestWithContext(ctx, method, endpoint, bytes.NewReader(body))
		if err != nil {
			return nil, fmt.Errorf("build schema registry request: %w", err)
		}
		req.Header.Set("Accept", "application/vnd.schemaregistry.v1+json")
		req.Header.Set("Content-Type", "application/vnd.schemaregistry.v1+json")
		return req, nil
	}

	req, err := buildReq()
	if err != nil {
		return nil, fmt.Errorf("schema registry: build request: %w", err)
	}

	// #nosec G704 -- request URL is built from validated Schema Registry base URL and fixed API paths.
	resp, err := c.httpClient.Do(req)
	if err != nil && errors.Is(err, io.EOF) {
		// Stale keep-alive connection. retry once with a fresh request.
		req, err = buildReq()
		if err != nil {
			return nil, fmt.Errorf("schema registry: build request: %w", err)
		}
		resp, err = c.httpClient.Do(req)
	}
	if err != nil {
		return nil, fmt.Errorf("schema registry: do request: %w", err)
	}
	defer func() { _ = resp.Body.Close() }()

	responseBody, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, fmt.Errorf("read schema registry response: %w", err)
	}

	if resp.StatusCode < http.StatusOK || resp.StatusCode >= http.StatusMultipleChoices {
		return nil, fmt.Errorf("schema registry status=%d body=%s", resp.StatusCode, string(responseBody))
	}

	return responseBody, nil
}
