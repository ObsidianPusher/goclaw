package cmd

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	"math/rand"
	"net/http"
	"os"
	"time"

	"github.com/nextlevelbuilder/goclaw/internal/config"
	"github.com/nextlevelbuilder/goclaw/internal/providers"
)

// gatewayHTTPError represents a structured error from the gateway HTTP API.
type gatewayHTTPError struct {
	StatusCode int
	Message    string
}

func (e *gatewayHTTPError) Error() string {
	return fmt.Sprintf("gateway error (%d): %s", e.StatusCode, e.Message)
}

var httpClient = &http.Client{Timeout: 10 * time.Second}

// healthClient has a shorter timeout for quick health checks.
var healthClient = &http.Client{Timeout: 3 * time.Second}

var gatewayHTTPRetryConfig = providers.RetryConfig{
	Attempts: 3,
	MinDelay: 200 * time.Millisecond,
	MaxDelay: 1200 * time.Millisecond,
	Jitter:   0.1,
}

var gatewayBaseURLResolver = resolveGatewayBaseURL
var gatewayTokenResolver = resolveGatewayToken

// resolveGatewayBaseURL reads host/port from config and returns http://host:port.
func resolveGatewayBaseURL() string {
	cfg, err := config.Load(resolveConfigPath())
	if err != nil {
		return "http://127.0.0.1:18790"
	}
	host := cfg.Gateway.Host
	if host == "" || host == "0.0.0.0" {
		host = "127.0.0.1"
	}
	port := cfg.Gateway.Port
	if port == 0 {
		port = 18790
	}
	return fmt.Sprintf("http://%s:%d", host, port)
}

// resolveGatewayToken returns the gateway auth token from config.
func resolveGatewayToken() string {
	cfg, _ := config.Load(resolveConfigPath())
	if cfg != nil {
		return cfg.Gateway.Token
	}
	return ""
}

// gatewayHTTPDo sends an HTTP request to the gateway with auth and returns the parsed JSON response.
func gatewayHTTPDo(method, path string, body any) (map[string]any, error) {
	raw, status, err := gatewayHTTPDoRaw(method, path, body)
	if err != nil {
		return nil, err
	}

	// DELETE with 204 No Content
	if status == http.StatusNoContent {
		return nil, nil
	}

	if status >= 400 {
		return nil, parseHTTPError(raw, status)
	}

	var result map[string]any
	if err := json.Unmarshal(raw, &result); err != nil {
		return nil, fmt.Errorf("invalid JSON response from gateway: %s", string(raw))
	}

	return result, nil
}

// Convenience wrappers

func gatewayHTTPGet(path string) (map[string]any, error) {
	return gatewayHTTPDo(http.MethodGet, path, nil)
}

func gatewayHTTPPost(path string, body any) (map[string]any, error) {
	return gatewayHTTPDo(http.MethodPost, path, body)
}

func gatewayHTTPPut(path string, body any) (map[string]any, error) {
	return gatewayHTTPDo(http.MethodPut, path, body)
}

func gatewayHTTPDelete(path string) error {
	_, err := gatewayHTTPDo(http.MethodDelete, path, nil)
	return err
}

// gatewayHTTPDoRaw executes an HTTP request and returns the raw response bytes.
// Shared by both map-based and typed response functions.
func gatewayHTTPDoRaw(method, path string, body any) ([]byte, int, error) {
	base := gatewayBaseURLResolver()

	var bodyReader io.Reader
	if body != nil {
		data, err := json.Marshal(body)
		if err != nil {
			return nil, 0, fmt.Errorf("marshal request body: %w", err)
		}
		bodyReader = bytes.NewReader(data)
	}

	req, err := http.NewRequest(method, base+path, bodyReader)
	if err != nil {
		return nil, 0, err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("X-GoClaw-User-Id", "system")
	if token := gatewayTokenResolver(); token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}

	resp, err := doGatewayRequest(httpClient, req, shouldRetryGatewayRequest(method))
	if err != nil {
		return nil, 0, fmt.Errorf("cannot reach gateway at %s: %w", base, err)
	}
	defer resp.Body.Close()

	raw, _ := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	return raw, resp.StatusCode, nil
}

// parseHTTPError extracts an error message from a gateway error response.
func parseHTTPError(raw []byte, statusCode int) error {
	var errBody map[string]any
	if json.Unmarshal(raw, &errBody) == nil {
		if errVal, ok := errBody["error"]; ok {
			switch v := errVal.(type) {
			case string:
				return &gatewayHTTPError{StatusCode: statusCode, Message: v}
			case map[string]any:
				if m, ok := v["message"].(string); ok {
					return &gatewayHTTPError{StatusCode: statusCode, Message: m}
				}
			}
		}
	}
	return &gatewayHTTPError{StatusCode: statusCode, Message: string(raw)}
}

func shouldRetryGatewayRequest(method string) bool {
	return method == http.MethodGet || method == http.MethodHead
}

func isRetryableGatewayStatus(status int) bool {
	switch status {
	case http.StatusRequestTimeout, http.StatusTooManyRequests, http.StatusBadGateway, http.StatusServiceUnavailable, http.StatusGatewayTimeout:
		return true
	default:
		return false
	}
}

func doGatewayRequest(client *http.Client, req *http.Request, enableRetry bool) (*http.Response, error) {
	if !enableRetry {
		return client.Do(req)
	}

	attempts := gatewayHTTPRetryConfig.Attempts
	if attempts <= 0 {
		attempts = 1
	}

	for attempt := 1; attempt <= attempts; attempt++ {
		currentReq := req
		if attempt > 1 {
			currentReq = req.Clone(req.Context())
		}

		resp, err := client.Do(currentReq)
		if err == nil {
			if !isRetryableGatewayStatus(resp.StatusCode) || attempt == attempts {
				return resp, nil
			}
			err = buildGatewayRetryError(resp)
		}

		if !providers.IsRetryableError(err) || attempt == attempts {
			return nil, err
		}
		if err := waitBeforeGatewayRetry(req.Context(), attempt, err); err != nil {
			return nil, err
		}
	}

	return nil, fmt.Errorf("gateway request exhausted retries")
}

func buildGatewayRetryError(resp *http.Response) error {
	body, _ := io.ReadAll(io.LimitReader(resp.Body, 1024))
	_ = resp.Body.Close()
	return &providers.HTTPError{
		Status:     resp.StatusCode,
		Body:       string(body),
		RetryAfter: providers.ParseRetryAfter(resp.Header.Get("Retry-After")),
	}
}

func waitBeforeGatewayRetry(ctx context.Context, attempt int, err error) error {
	delay := gatewayRetryDelay(gatewayHTTPRetryConfig, attempt, err)
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-time.After(delay):
		return nil
	}
}

func gatewayRetryDelay(cfg providers.RetryConfig, attempt int, err error) time.Duration {
	var httpErr *providers.HTTPError
	if errors.As(err, &httpErr) && httpErr.RetryAfter > 0 {
		return httpErr.RetryAfter
	}

	delay := float64(cfg.MinDelay) * math.Pow(2, float64(attempt-1))
	if cfg.MaxDelay > 0 && time.Duration(delay) > cfg.MaxDelay {
		delay = float64(cfg.MaxDelay)
	}
	if cfg.Jitter > 0 {
		jitterRange := delay * cfg.Jitter
		delay += (rand.Float64()*2 - 1) * jitterRange
	}
	if delay < 0 {
		delay = float64(cfg.MinDelay)
	}
	return time.Duration(delay)
}

// gatewayHTTPGetTyped sends a GET request and unmarshals the response into the typed struct.
func gatewayHTTPGetTyped[T any](path string) (T, error) {
	var zero T
	raw, status, err := gatewayHTTPDoRaw(http.MethodGet, path, nil)
	if err != nil {
		return zero, err
	}
	if status >= 400 {
		return zero, parseHTTPError(raw, status)
	}
	var result T
	if err := json.Unmarshal(raw, &result); err != nil {
		return zero, fmt.Errorf("unmarshal response: %w", err)
	}
	return result, nil
}

// gatewayHTTPPostTyped sends a POST request and unmarshals the response into the typed struct.
func gatewayHTTPPostTyped[T any](path string, body any) (T, error) {
	var zero T
	raw, status, err := gatewayHTTPDoRaw(http.MethodPost, path, body)
	if err != nil {
		return zero, err
	}
	if status >= 400 {
		return zero, parseHTTPError(raw, status)
	}
	var result T
	if err := json.Unmarshal(raw, &result); err != nil {
		return zero, fmt.Errorf("unmarshal response: %w", err)
	}
	return result, nil
}

// requireRunningGatewayHTTP checks /health endpoint, exits with message if gateway is down.
func requireRunningGatewayHTTP() {
	base := gatewayBaseURLResolver()
	if err := gatewayHealthCheck(base); err != nil {
		fmt.Fprintln(os.Stderr, err.Error())
		os.Exit(1)
	}
}

func gatewayHealthCheck(base string) error {
	req, err := http.NewRequest(http.MethodGet, base+"/health", nil)
	if err != nil {
		return fmt.Errorf("Error: cannot build health check request.")
	}

	resp, err := doGatewayRequest(healthClient, req, true)
	if err != nil {
		return fmt.Errorf("Error: the gateway is not running.\nStart it first:  goclaw\n  (tried %s/health)", base)
	}
	resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("Error: gateway health check returned %d.", resp.StatusCode)
	}

	return nil
}
