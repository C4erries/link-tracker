//go:build integration
// +build integration

package testcontainers_test

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
	"github.com/testcontainers/testcontainers-go"
	"github.com/testcontainers/testcontainers-go/wait"
)

const (
	botImageName      = "link-tracker-bot:tc"
	scrapperImageName = "link-tracker-scrapper:tc"
	testLinkURL       = "https://github.com/golang/go"
)

var buildImagesOnce sync.Once
var buildImagesErr error
var networkSeq atomic.Uint64

type stack struct {
	metadataContainer testcontainers.Container
	botContainer      testcontainers.Container
	scrapperContainer testcontainers.Container
	network           testcontainers.Network
	botBaseURL        string
	scrapperBaseURL   string
}

func TestBotUpdatesContractInContainers(t *testing.T) {
	t.Parallel()

	ctx := context.Background()
	s := newStack(t, ctx)
	t.Cleanup(func() { s.close(t, ctx) })

	client := &http.Client{Timeout: 10 * time.Second}

	t.Run("valid request returns 200", func(t *testing.T) {
		status, _ := doRequest(
			t,
			client,
			http.MethodPost,
			s.botBaseURL+"/updates",
			map[string]string{"Content-Type": "application/json"},
			`{"linkId":1,"linkUrl":"https://github.com/user/repo","message":"updated","tgChatIds":[1,2]}`,
		)
		require.Equal(t, http.StatusOK, status)
	})

	t.Run("invalid request returns non-200", func(t *testing.T) {
		status, _ := doRequest(
			t,
			client,
			http.MethodPost,
			s.botBaseURL+"/updates",
			map[string]string{"Content-Type": "application/json"},
			`{"linkId":1,"message":"updated","tgChatIds":[1,2]}`,
		)
		require.NotEqual(t, http.StatusOK, status)
	})
}

func TestScrapperContractScenariosInContainers(t *testing.T) {
	t.Parallel()

	ctx := context.Background()
	s := newStack(t, ctx)
	t.Cleanup(func() { s.close(t, ctx) })

	client := &http.Client{Timeout: 10 * time.Second}

	t.Run("3.1 add and get link", func(t *testing.T) {
		status, _ := doRequest(t, client, http.MethodPost, s.scrapperBaseURL+"/tg-chat/101", nil, "")
		require.Equal(t, http.StatusOK, status)

		status, _ = doRequest(
			t,
			client,
			http.MethodPost,
			s.scrapperBaseURL+"/links",
			map[string]string{"Tg-Chat-Id": "101", "Content-Type": "application/json"},
			`{"link":"`+testLinkURL+`","tags":["work"]}`,
		)
		require.Equal(t, http.StatusOK, status)

		status, body := doRequest(
			t,
			client,
			http.MethodGet,
			s.scrapperBaseURL+"/links",
			map[string]string{"Tg-Chat-Id": "101"},
			"",
		)
		require.Equal(t, http.StatusOK, status)

		response := parseListLinksResponse(t, body)
		require.Equal(t, int32(1), response.Size)
		require.Len(t, response.Links, 1)
		require.Equal(t, testLinkURL, response.Links[0].URL)
	})

	t.Run("3.2 add and remove link", func(t *testing.T) {
		status, _ := doRequest(t, client, http.MethodPost, s.scrapperBaseURL+"/tg-chat/102", nil, "")
		require.Equal(t, http.StatusOK, status)

		status, _ = doRequest(
			t,
			client,
			http.MethodPost,
			s.scrapperBaseURL+"/links",
			map[string]string{"Tg-Chat-Id": "102", "Content-Type": "application/json"},
			`{"link":"`+testLinkURL+`"}`,
		)
		require.Equal(t, http.StatusOK, status)

		status, _ = doRequest(
			t,
			client,
			http.MethodDelete,
			s.scrapperBaseURL+"/links",
			map[string]string{"Tg-Chat-Id": "102", "Content-Type": "application/json"},
			`{"link":"`+testLinkURL+`"}`,
		)
		require.Equal(t, http.StatusOK, status)

		status, body := doRequest(
			t,
			client,
			http.MethodGet,
			s.scrapperBaseURL+"/links",
			map[string]string{"Tg-Chat-Id": "102"},
			"",
		)
		require.Equal(t, http.StatusOK, status)

		response := parseListLinksResponse(t, body)
		require.Equal(t, int32(0), response.Size)
		require.Len(t, response.Links, 0)
	})

	t.Run("3.3 remove from non-existent chat", func(t *testing.T) {
		status, _ := doRequest(t, client, http.MethodPost, s.scrapperBaseURL+"/tg-chat/103", nil, "")
		require.Equal(t, http.StatusOK, status)

		status, _ = doRequest(
			t,
			client,
			http.MethodPost,
			s.scrapperBaseURL+"/links",
			map[string]string{"Tg-Chat-Id": "103", "Content-Type": "application/json"},
			`{"link":"`+testLinkURL+`"}`,
		)
		require.Equal(t, http.StatusOK, status)

		status, _ = doRequest(
			t,
			client,
			http.MethodDelete,
			s.scrapperBaseURL+"/links",
			map[string]string{"Tg-Chat-Id": "999", "Content-Type": "application/json"},
			`{"link":"`+testLinkURL+`"}`,
		)
		require.NotEqual(t, http.StatusOK, status)

		status, body := doRequest(
			t,
			client,
			http.MethodGet,
			s.scrapperBaseURL+"/links",
			map[string]string{"Tg-Chat-Id": "103"},
			"",
		)
		require.Equal(t, http.StatusOK, status)

		response := parseListLinksResponse(t, body)
		require.Equal(t, int32(1), response.Size)
		require.Len(t, response.Links, 1)
		require.Equal(t, testLinkURL, response.Links[0].URL)
	})

	t.Run("3.4 add link to non-existent chat", func(t *testing.T) {
		status, _ := doRequest(t, client, http.MethodPost, s.scrapperBaseURL+"/tg-chat/104", nil, "")
		require.Equal(t, http.StatusOK, status)

		status, _ = doRequest(
			t,
			client,
			http.MethodPost,
			s.scrapperBaseURL+"/links",
			map[string]string{"Tg-Chat-Id": "204", "Content-Type": "application/json"},
			`{"link":"`+testLinkURL+`"}`,
		)
		require.NotEqual(t, http.StatusOK, status)
	})

	t.Run("3.5 add link after chat deletion", func(t *testing.T) {
		status, _ := doRequest(t, client, http.MethodPost, s.scrapperBaseURL+"/tg-chat/105", nil, "")
		require.Equal(t, http.StatusOK, status)

		status, _ = doRequest(t, client, http.MethodDelete, s.scrapperBaseURL+"/tg-chat/105", nil, "")
		require.Equal(t, http.StatusOK, status)

		status, _ = doRequest(
			t,
			client,
			http.MethodPost,
			s.scrapperBaseURL+"/links",
			map[string]string{"Tg-Chat-Id": "105", "Content-Type": "application/json"},
			`{"link":"`+testLinkURL+`"}`,
		)
		require.NotEqual(t, http.StatusOK, status)
	})

	t.Run("3.6 delete non-existent chat", func(t *testing.T) {
		status, _ := doRequest(t, client, http.MethodDelete, s.scrapperBaseURL+"/tg-chat/106", nil, "")
		require.Equal(t, http.StatusNotFound, status)
	})
}

func newStack(t *testing.T, ctx context.Context) *stack {
	t.Helper()

	buildImagesOnce.Do(func() {
		buildImagesErr = buildImagesForIntegrationTests()
	})
	require.NoError(t, buildImagesErr)

	networkName := fmt.Sprintf("link-tracker-it-%d-%d", time.Now().UnixNano(), networkSeq.Add(1))

	network, err := testcontainers.GenericNetwork(ctx, testcontainers.GenericNetworkRequest{
		NetworkRequest: testcontainers.NetworkRequest{
			Name:           networkName,
			CheckDuplicate: true,
		},
	})
	require.NoError(t, err)

	metadataReq := testcontainers.ContainerRequest{
		Image: "hashicorp/http-echo:1.0.0",
		Cmd: []string{
			"-listen", ":5678",
			"-text", `{"updated_at":"2026-01-01T00:00:00Z"}`,
		},
		Networks: []string{networkName},
		NetworkAliases: map[string][]string{
			networkName: {"metadata"},
		},
		WaitingFor: wait.ForListeningPort("5678/tcp"),
	}

	metadataContainer, err := testcontainers.GenericContainer(ctx, testcontainers.GenericContainerRequest{
		ContainerRequest: metadataReq,
		Started:          true,
	})
	require.NoError(t, err)

	scrapperReq := testcontainers.ContainerRequest{
		Image:        scrapperImageName,
		ExposedPorts: []string{"8081/tcp"},
		Env: map[string]string{
			"APP_SCRAPPER_CONFIG_PATH":                     "/app/configs/scrapper.yaml",
			"APP_SCRAPPER_API_TRANSPORT":                   "http",
			"APP_SCRAPPER_HTTP_ADDR":                       ":8081",
			"APP_SCRAPPER_BOT_NOTIFICATIONS_TRANSPORT":     "http",
			"APP_SCRAPPER_BOT_NOTIFICATIONS_HTTP_BASE_URL": "http://bot:8080",
			"APP_SCRAPPER_BOT_NOTIFICATIONS_TIMEOUT_SEC":   "5",
			"APP_SCRAPPER_METADATA_TIMEOUT_SEC":            "5",
			"APP_SCRAPPER_SCHEDULER_CHECK_INTERVAL_SEC":    "60",
			"APP_SCRAPPER_METADATA_GITHUB_BASE_URL":        "http://metadata:5678",
		},
		Networks: []string{networkName},
		NetworkAliases: map[string][]string{
			networkName: {"scrapper"},
		},
		WaitingFor: wait.ForHTTP("/health").WithPort("8081/tcp"),
	}

	scrapperContainer, err := testcontainers.GenericContainer(ctx, testcontainers.GenericContainerRequest{
		ContainerRequest: scrapperReq,
		Started:          true,
	})
	require.NoError(t, err)

	botReq := testcontainers.ContainerRequest{
		Image:        botImageName,
		ExposedPorts: []string{"8080/tcp"},
		Env: map[string]string{
			"APP_BOT_CONFIG_PATH":               "/app/configs/bot.yaml",
			"APP_BOT_TELEGRAM_ENABLED":          "false",
			"APP_BOT_TELEGRAM_TOKEN":            "",
			"APP_BOT_HTTP_ADDR":                 ":8080",
			"APP_BOT_NOTIFICATIONS_TRANSPORT":   "http",
			"APP_BOT_SCRAPPER_TRANSPORT":        "http",
			"APP_BOT_SCRAPPER_HTTP_BASE_URL":    "http://scrapper:8081",
			"APP_BOT_SCRAPPER_TIMEOUT_SEC":      "5",
			"APP_BOT_TELEGRAM_POLL_TIMEOUT_SEC": "60",
		},
		Networks: []string{networkName},
		NetworkAliases: map[string][]string{
			networkName: {"bot"},
		},
		WaitingFor: wait.ForListeningPort("8080/tcp"),
	}

	botContainer, err := testcontainers.GenericContainer(ctx, testcontainers.GenericContainerRequest{
		ContainerRequest: botReq,
		Started:          true,
	})
	require.NoError(t, err)

	botHost, err := botContainer.Host(ctx)
	require.NoError(t, err)

	botPort, err := botContainer.MappedPort(ctx, "8080/tcp")
	require.NoError(t, err)

	scrapperHost, err := scrapperContainer.Host(ctx)
	require.NoError(t, err)

	scrapperPort, err := scrapperContainer.MappedPort(ctx, "8081/tcp")
	require.NoError(t, err)

	return &stack{
		metadataContainer: metadataContainer,
		botContainer:      botContainer,
		scrapperContainer: scrapperContainer,
		network:           network,
		botBaseURL:        fmt.Sprintf("http://%s:%s", botHost, botPort.Port()),
		scrapperBaseURL:   fmt.Sprintf("http://%s:%s", scrapperHost, scrapperPort.Port()),
	}
}

func (s *stack) close(t *testing.T, ctx context.Context) {
	t.Helper()

	if s.metadataContainer != nil {
		require.NoError(t, s.metadataContainer.Terminate(ctx))
	}

	if s.botContainer != nil {
		require.NoError(t, s.botContainer.Terminate(ctx))
	}

	if s.scrapperContainer != nil {
		require.NoError(t, s.scrapperContainer.Terminate(ctx))
	}

	if s.network != nil {
		require.NoError(t, s.network.Remove(ctx))
	}
}

func buildImagesForIntegrationTests() error {
	rootDir, err := filepath.Abs(filepath.Join("..", "..", ".."))
	if err != nil {
		return fmt.Errorf("resolve project root: %w", err)
	}

	integrationDir := filepath.Join(rootDir, ".integration")
	binDir := filepath.Join(integrationDir, "bin")
	defer os.RemoveAll(integrationDir)

	if err := os.MkdirAll(binDir, 0o755); err != nil {
		return fmt.Errorf("create integration binary directory: %w", err)
	}

	if err := buildIntegrationBinary(rootDir, "bot", filepath.Join(binDir, "bot")); err != nil {
		return err
	}

	if err := buildIntegrationBinary(rootDir, "scrapper", filepath.Join(binDir, "scrapper")); err != nil {
		return err
	}

	if err := buildImage(rootDir, "bot-prebuilt", botImageName); err != nil {
		return err
	}

	if err := buildImage(rootDir, "scrapper-prebuilt", scrapperImageName); err != nil {
		return err
	}

	return nil
}

func buildIntegrationBinary(rootDir string, name string, outputPath string) error {
	cmd := exec.Command(
		"go",
		"build",
		"-trimpath",
		"-ldflags=-s -w",
		"-o", outputPath,
		"./cmd/"+name,
	)
	cmd.Dir = rootDir
	cmd.Env = append(os.Environ(),
		"CGO_ENABLED=0",
		"GOOS=linux",
		"GOARCH=amd64",
	)

	output, err := cmd.CombinedOutput()
	if err != nil {
		return fmt.Errorf("build integration binary %q failed: %w\n%s", name, err, string(output))
	}

	return nil
}

func buildImage(rootDir string, target string, image string) error {
	cmd := exec.Command(
		"docker",
		"build",
		"--target", target,
		"-t", image,
		"-f", "Dockerfile",
		".",
	)
	cmd.Dir = rootDir

	output, err := cmd.CombinedOutput()
	if err != nil {
		return fmt.Errorf("docker build target %q as %q failed: %w\n%s", target, image, err, string(output))
	}

	return nil
}

func doRequest(
	t *testing.T,
	client *http.Client,
	method string,
	url string,
	headers map[string]string,
	body string,
) (int, []byte) {
	t.Helper()

	var requestBody io.Reader = http.NoBody
	if strings.TrimSpace(body) != "" {
		requestBody = bytes.NewBufferString(body)
	}

	request, err := http.NewRequest(method, url, requestBody)
	require.NoError(t, err)

	for key, value := range headers {
		request.Header.Set(key, value)
	}

	response, err := client.Do(request)
	require.NoError(t, err)
	defer response.Body.Close()

	responseBody, err := io.ReadAll(response.Body)
	require.NoError(t, err)

	return response.StatusCode, responseBody
}

type listLinksResponse struct {
	Links []linkResponse `json:"links"`
	Size  int32          `json:"size"`
}

type linkResponse struct {
	ID   int64    `json:"id"`
	URL  string   `json:"url"`
	Tags []string `json:"tags"`
}

func parseListLinksResponse(t *testing.T, body []byte) listLinksResponse {
	t.Helper()

	var response listLinksResponse
	require.NoError(t, json.Unmarshal(body, &response), fmt.Sprintf("body=%s", strconv.Quote(string(body))))

	return response
}
