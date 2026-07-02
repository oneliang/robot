package internal

import (
	"context"
	"io"
	"net/http"
	"strings"
	"testing"
	"time"
)

func TestStreamSSE_BasicFlow(t *testing.T) {
	body := "data: {\"content\":\"hello\"}\n\ndata: {\"content\":\" world\"}\n\ndata: [DONE]\n\n"
	resp := &http.Response{
		StatusCode: 200,
		Body:       io.NopCloser(strings.NewReader(body)),
	}

	var collected []string
	err := StreamSSE(context.Background(), resp, 5*time.Second, func(data []byte) error {
		collected = append(collected, string(data))
		return nil
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(collected) != 2 {
		t.Fatalf("expected 2 data events, got %d: %v", len(collected), collected)
	}
	if collected[0] != `{"content":"hello"}` {
		t.Errorf("unexpected first event: %q", collected[0])
	}
	if collected[1] != `{"content":" world"}` {
		t.Errorf("unexpected second event: %q", collected[1])
	}
}

func TestStreamSSE_DoneSentinel(t *testing.T) {
	body := "data: {\"content\":\"first\"}\n\ndata: [DONE]\n\ndata: {\"content\":\"should not appear\"}\n\n"
	resp := &http.Response{
		StatusCode: 200,
		Body:       io.NopCloser(strings.NewReader(body)),
	}

	var collected []string
	err := StreamSSE(context.Background(), resp, 5*time.Second, func(data []byte) error {
		collected = append(collected, string(data))
		return nil
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(collected) != 1 {
		t.Fatalf("expected 1 event before [DONE], got %d", len(collected))
	}
}

func TestStreamSSE_ContextCancel(t *testing.T) {
	// Create a body that blocks forever
	pr, pw := io.Pipe()
	resp := &http.Response{
		StatusCode: 200,
		Body:       io.NopCloser(pr),
	}

	ctx, cancel := context.WithCancel(context.Background())

	done := make(chan error, 1)
	go func() {
		done <- StreamSSE(ctx, resp, 10*time.Second, func(data []byte) error {
			return nil
		})
	}()

	// Cancel after a short delay
	time.Sleep(50 * time.Millisecond)
	cancel()
	pw.Close()

	err := <-done
	if err == nil {
		t.Fatal("expected error from context cancellation")
	}
}

func TestStreamSSE_IdleTimeout(t *testing.T) {
	// Send one event, then pause
	pr, pw := io.Pipe()
	resp := &http.Response{
		StatusCode: 200,
		Body:       io.NopCloser(pr),
	}

	go func() {
		pw.Write([]byte("data: first\n\n"))
		time.Sleep(500 * time.Millisecond)
		pw.Close()
	}()

	err := StreamSSE(context.Background(), resp, 100*time.Millisecond, func(data []byte) error {
		return nil
	})
	if err == nil {
		t.Fatal("expected idle timeout error")
	}
	if !strings.Contains(err.Error(), "idle timeout") {
		t.Errorf("expected 'idle timeout' in error, got %q", err.Error())
	}
}

func TestStreamSSE_SkipNonDataLines(t *testing.T) {
	body := "event: message\n\ndata: {\"a\":1}\n\n: comment\n\nid: 123\ndata: {\"b\":2}\n\n"
	resp := &http.Response{
		StatusCode: 200,
		Body:       io.NopCloser(strings.NewReader(body)),
	}

	var collected []string
	err := StreamSSE(context.Background(), resp, 5*time.Second, func(data []byte) error {
		collected = append(collected, string(data))
		return nil
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(collected) != 2 {
		t.Fatalf("expected 2 data events, got %d: %v", len(collected), collected)
	}
}

func TestStreamSSE_EmptyBody(t *testing.T) {
	resp := &http.Response{
		StatusCode: 200,
		Body:       io.NopCloser(strings.NewReader("")),
	}

	var collected []string
	err := StreamSSE(context.Background(), resp, 5*time.Second, func(data []byte) error {
		collected = append(collected, string(data))
		return nil
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(collected) != 0 {
		t.Errorf("expected 0 events for empty body, got %d", len(collected))
	}
}

func TestStreamSSE_NoIdleTimeout(t *testing.T) {
	body := "data: {\"ok\":true}\n\ndata: [DONE]\n\n"
	resp := &http.Response{
		StatusCode: 200,
		Body:       io.NopCloser(strings.NewReader(body)),
	}

	var collected []string
	err := StreamSSE(context.Background(), resp, 0, func(data []byte) error {
		collected = append(collected, string(data))
		return nil
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(collected) != 1 {
		t.Errorf("expected 1 event, got %d", len(collected))
	}
}

func TestCheckStatusCode_OK(t *testing.T) {
	resp := &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(""))}
	err := CheckStatusCode(resp, 200)
	if err != nil {
		t.Errorf("expected nil for matching status, got %v", err)
	}
}

func TestCheckStatusCode_Error(t *testing.T) {
	resp := &http.Response{
		StatusCode: 400,
		Header:     http.Header{},
		Body:       io.NopCloser(strings.NewReader("bad request")),
	}
	err := CheckStatusCode(resp, 200)
	if err == nil {
		t.Fatal("expected error for mismatched status")
	}
	httpErr, ok := err.(*HTTPError)
	if !ok {
		t.Fatalf("expected *HTTPError, got %T", err)
	}
	if httpErr.StatusCode != 400 {
		t.Errorf("expected status 400, got %d", httpErr.StatusCode)
	}
	if !strings.Contains(httpErr.Message, "bad request") {
		t.Errorf("expected body in message, got %q", httpErr.Message)
	}
}

func TestBuildHTTPRequest_Basic(t *testing.T) {
	req, err := BuildHTTPRequest(context.Background(), "POST", "https://example.com/api", "application/json", []byte(`{"key":"value"}`), nil)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if req.Method != "POST" {
		t.Errorf("expected POST, got %s", req.Method)
	}
	if req.URL.String() != "https://example.com/api" {
		t.Errorf("unexpected URL: %s", req.URL)
	}
	if req.Header.Get("Content-Type") != "application/json" {
		t.Errorf("expected content-type application/json, got %q", req.Header.Get("Content-Type"))
	}
}

func TestBuildHTTPRequest_Headers(t *testing.T) {
	headers := map[string]string{
		"Authorization": "Bearer token123",
		"X-Custom":      "value",
	}
	req, err := BuildHTTPRequest(context.Background(), "GET", "https://example.com", "", nil, headers)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if req.Header.Get("Authorization") != "Bearer token123" {
		t.Errorf("expected Authorization header, got %q", req.Header.Get("Authorization"))
	}
	if req.Header.Get("X-Custom") != "value" {
		t.Errorf("expected X-Custom header, got %q", req.Header.Get("X-Custom"))
	}
}

func TestBuildHTTPRequest_NoBody(t *testing.T) {
	req, err := BuildHTTPRequest(context.Background(), "GET", "https://example.com", "", nil, nil)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if req.Body != nil {
		t.Error("expected nil body for GET with no body bytes")
	}
}

func TestMarshalJSON(t *testing.T) {
	v := map[string]string{"key": "value"}
	data, err := MarshalJSON(v)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	expected := `{"key":"value"}`
	if string(data) != expected {
		t.Errorf("expected %q, got %q", expected, string(data))
	}
}

func TestUnmarshalJSON(t *testing.T) {
	data := []byte(`{"key":"value"}`)
	var v map[string]string
	err := UnmarshalJSON(data, &v)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if v["key"] != "value" {
		t.Errorf("expected 'value', got %q", v["key"])
	}
}

func TestUnmarshalJSON_Invalid(t *testing.T) {
	data := []byte(`{invalid json}`)
	var v map[string]string
	err := UnmarshalJSON(data, &v)
	if err == nil {
		t.Fatal("expected error for invalid JSON")
	}
}

func TestHTTPError_Error(t *testing.T) {
	err := &HTTPError{StatusCode: 404, Message: "not found"}
	if err.Error() != "not found" {
		t.Errorf("expected 'not found', got %q", err.Error())
	}
}

func TestDefaultHTTPClient(t *testing.T) {
	client := DefaultHTTPClient()
	if client == nil {
		t.Fatal("expected non-nil client")
	}
	if client.Transport == nil {
		t.Fatal("expected non-nil transport")
	}
}
