// Package internal provides HTTP utilities for LLM provider clients.
package internal

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"
)

// HTTPError wraps an HTTP error with status code and response headers.
type HTTPError struct {
	StatusCode int
	Header     http.Header
	Message    string
}

func (e *HTTPError) Error() string {
	return e.Message
}

// DefaultHTTPClient returns an HTTP client suitable for LLM API calls.
// Uses a transport with extended timeout for streaming responses.
func DefaultHTTPClient() *http.Client {
	return &http.Client{
		Transport: &http.Transport{
			ResponseHeaderTimeout: 5 * time.Minute,
		},
	}
}

// BuildHTTPRequest builds an HTTP request with headers.
func BuildHTTPRequest(ctx context.Context, method, url, contentType string, body []byte, headers map[string]string) (*http.Request, error) {
	var bodyReader io.Reader
	if len(body) > 0 {
		bodyReader = bytes.NewReader(body)
	}

	req, err := http.NewRequestWithContext(ctx, method, url, bodyReader)
	if err != nil {
		return nil, fmt.Errorf("create request: %w", err)
	}

	if contentType != "" {
		req.Header.Set("Content-Type", contentType)
	}
	for k, v := range headers {
		req.Header.Set(k, v)
	}

	return req, nil
}

// SendRequest sends an HTTP request.
func SendRequest(client *http.Client, req *http.Request) (*http.Response, error) {
	resp, err := client.Do(req)
	if err != nil {
		return nil, fmt.Errorf("send request: %w", err)
	}
	return resp, nil
}

// CheckStatusCode checks if status matches expected.
func CheckStatusCode(resp *http.Response, expected int) error {
	if resp.StatusCode == expected {
		return nil
	}
	body, _ := io.ReadAll(resp.Body)
	return &HTTPError{
		StatusCode: resp.StatusCode,
		Header:     resp.Header,
		Message:    fmt.Sprintf("unexpected status %d: %s", resp.StatusCode, string(body)),
	}
}

// ReadResponseBody reads the full response body.
func ReadResponseBody(resp *http.Response) ([]byte, error) {
	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, fmt.Errorf("read response: %w", err)
	}
	return body, nil
}

// MarshalJSON marshals to JSON.
func MarshalJSON(v any) ([]byte, error) {
	data, err := json.Marshal(v)
	if err != nil {
		return nil, fmt.Errorf("marshal: %w", err)
	}
	return data, nil
}

// UnmarshalJSON unmarshals JSON.
func UnmarshalJSON(data []byte, v any) error {
	if err := json.Unmarshal(data, v); err != nil {
		return fmt.Errorf("unmarshal: %w", err)
	}
	return nil
}

// DecodeJSON decodes JSON from response body.
func DecodeJSON(resp *http.Response, v any) error {
	defer resp.Body.Close()
	if err := json.NewDecoder(resp.Body).Decode(v); err != nil {
		return fmt.Errorf("decode: %w", err)
	}
	return nil
}

// StreamSSE reads SSE stream with context-awareness and idle timeout.
func StreamSSE(ctx context.Context, resp *http.Response, idleTimeout time.Duration, handler func(data []byte) error) error {
	defer resp.Body.Close()

	lineCh := make(chan string, 100)
	errCh := make(chan error, 1)

	go func() {
		defer close(lineCh)
		scanner := bufio.NewScanner(resp.Body)
		for scanner.Scan() {
			select {
			case lineCh <- scanner.Text():
			case <-ctx.Done():
				errCh <- ctx.Err()
				return
			}
		}
		if scanner.Err() != nil {
			select {
			case errCh <- scanner.Err():
			default:
			}
		}
	}()

	var idleTimer *time.Timer
	var idleCh <-chan time.Time
	if idleTimeout > 0 {
		idleTimer = time.NewTimer(idleTimeout)
		defer idleTimer.Stop()
		idleCh = idleTimer.C
	}

	for {
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-idleCh:
			return fmt.Errorf("stream idle timeout after %v", idleTimeout)
		case err, ok := <-errCh:
			if ok && err != nil {
				return err
			}
			return nil
		case line, ok := <-lineCh:
			if !ok {
				return nil
			}
			if idleTimer != nil {
				if !idleTimer.Stop() {
					select {
					case <-idleTimer.C:
					default:
					}
				}
				idleTimer.Reset(idleTimeout)
			}
			if line == "" || !strings.HasPrefix(line, "data: ") {
				continue
			}
			data := strings.TrimPrefix(line, "data: ")
			data = strings.TrimSpace(data)
			if data == "[DONE]" {
				return nil
			}
			if err := handler([]byte(data)); err != nil {
				return err
			}
		}
	}
}
