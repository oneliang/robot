package provider

import (
	"context"
	"errors"
	"net/http"
	"testing"
	"time"

	"github.com/oneliang/AgentProjects/robot/internal/provider/internal"
)

// mockClient is a test double for provider.Client.
type mockClient struct {
	completeFn func(ctx context.Context, req *Request) (*Response, error)
	streamFn   func(ctx context.Context, req *Request) (<-chan Chunk, error)
}

func (m *mockClient) Complete(ctx context.Context, req *Request) (*Response, error) {
	return m.completeFn(ctx, req)
}

func (m *mockClient) Stream(ctx context.Context, req *Request) (<-chan Chunk, error) {
	return m.streamFn(ctx, req)
}

func TestIsRetryable_StatusCodes(t *testing.T) {
	r := &RetryClient{cfg: DefaultRetryConfig()}

	retryable := []int{
		http.StatusTooManyRequests,     // 429
		http.StatusInternalServerError, // 500
		http.StatusBadGateway,          // 502
		http.StatusServiceUnavailable,  // 503
		http.StatusGatewayTimeout,      // 504
	}
	for _, code := range retryable {
		err := &internal.HTTPError{StatusCode: code, Message: "test"}
		if !r.isRetryable(err) {
			t.Errorf("expected status %d to be retryable", code)
		}
	}

	nonRetryable := []int{
		http.StatusBadRequest,                  // 400
		http.StatusUnauthorized,                // 401
		http.StatusForbidden,                   // 403
		http.StatusNotFound,                    // 404
		http.StatusMethodNotAllowed,            // 405
		http.StatusUnprocessableEntity,         // 422
	}
	for _, code := range nonRetryable {
		err := &internal.HTTPError{StatusCode: code, Message: "test"}
		if r.isRetryable(err) {
			t.Errorf("expected status %d to NOT be retryable", code)
		}
	}
}

func TestIsRetryable_ContextCancel(t *testing.T) {
	r := &RetryClient{cfg: DefaultRetryConfig()}

	if r.isRetryable(context.Canceled) {
		t.Error("context.Canceled should not be retryable")
	}
	if r.isRetryable(context.DeadlineExceeded) {
		t.Error("context.DeadlineExceeded should not be retryable")
	}
}

func TestIsRetryable_Nil(t *testing.T) {
	r := &RetryClient{cfg: DefaultRetryConfig()}
	if r.isRetryable(nil) {
		t.Error("nil should not be retryable")
	}
}

func TestIsRetryable_NetworkError(t *testing.T) {
	r := &RetryClient{cfg: DefaultRetryConfig()}

	networkErrors := []string{
		"connection refused",
		"connection reset",
		"unexpected EOF",
	}
	for _, msg := range networkErrors {
		err := errors.New(msg)
		if !r.isRetryable(err) {
			t.Errorf("expected %q to be retryable", msg)
		}
	}
}

func TestComputeDelay_Exponential(t *testing.T) {
	r := &RetryClient{cfg: RetryConfig{
		MaxRetries:   5,
		InitialDelay: 1 * time.Second,
		MaxDelay:     30 * time.Second,
	}}

	// Without jitter (half=0 when delay < 2ns, but for larger delays there's jitter)
	// We test that delays are in a reasonable range
	for attempt := 0; attempt < 4; attempt++ {
		delay := r.computeDelay(attempt, errors.New("generic"))
		expected := r.cfg.InitialDelay * time.Duration(1<<uint(attempt))
		if expected > r.cfg.MaxDelay {
			expected = r.cfg.MaxDelay
		}
		// Allow 25% jitter tolerance
		lower := expected * 3 / 4
		upper := expected * 5 / 4
		if delay < lower || delay > upper {
			t.Errorf("attempt %d: delay %v not in range [%v, %v]", attempt, delay, lower, upper)
		}
	}
}

func TestComputeDelay_MaxCap(t *testing.T) {
	r := &RetryClient{cfg: RetryConfig{
		MaxRetries:   10,
		InitialDelay: 1 * time.Second,
		MaxDelay:     5 * time.Second,
	}}

	for attempt := 5; attempt < 10; attempt++ {
		delay := r.computeDelay(attempt, errors.New("generic"))
		// With jitter, max should be around MaxDelay * 1.25
		if delay > r.cfg.MaxDelay*5/4 {
			t.Errorf("attempt %d: delay %v exceeds max %v", attempt, delay, r.cfg.MaxDelay)
		}
	}
}

func TestComputeDelay_RetryAfter(t *testing.T) {
	r := &RetryClient{cfg: RetryConfig{
		MaxRetries:   3,
		InitialDelay: 1 * time.Second,
		MaxDelay:     30 * time.Second,
	}}

	httpErr := &internal.HTTPError{
		StatusCode: http.StatusTooManyRequests,
		Header:     http.Header{"Retry-After": []string{"5"}},
		Message:    "rate limited",
	}

	delay := r.computeDelay(0, httpErr)
	if delay != 5*time.Second {
		t.Errorf("expected 5s from Retry-After, got %v", delay)
	}
}

func TestComputeDelay_RetryAfterCapped(t *testing.T) {
	r := &RetryClient{cfg: RetryConfig{
		MaxRetries:   3,
		InitialDelay: 1 * time.Second,
		MaxDelay:     3 * time.Second,
	}}

	httpErr := &internal.HTTPError{
		StatusCode: http.StatusTooManyRequests,
		Header:     http.Header{"Retry-After": []string{"60"}},
		Message:    "rate limited",
	}

	delay := r.computeDelay(0, httpErr)
	if delay != 3*time.Second {
		t.Errorf("expected 3s (capped), got %v", delay)
	}
}

func TestParseRetryAfter_Seconds(t *testing.T) {
	h := http.Header{"Retry-After": []string{"5"}}
	d := parseRetryAfter(h)
	if d != 5*time.Second {
		t.Errorf("expected 5s, got %v", d)
	}
}

func TestParseRetryAfter_Zero(t *testing.T) {
	h := http.Header{"Retry-After": []string{"0"}}
	d := parseRetryAfter(h)
	if d != 0 {
		t.Errorf("expected 0 for '0', got %v", d)
	}
}

func TestParseRetryAfter_Empty(t *testing.T) {
	h := http.Header{}
	d := parseRetryAfter(h)
	if d != 0 {
		t.Errorf("expected 0 for empty, got %v", d)
	}
}

func TestParseRetryAfter_Invalid(t *testing.T) {
	h := http.Header{"Retry-After": []string{"not-a-number"}}
	d := parseRetryAfter(h)
	if d != 0 {
		t.Errorf("expected 0 for invalid, got %v", d)
	}
}

func TestRetryClient_Success(t *testing.T) {
	calls := 0
	mock := &mockClient{
		completeFn: func(ctx context.Context, req *Request) (*Response, error) {
			calls++
			return &Response{Blocks: []ContentBlock{TextBlock{Content: "ok"}}}, nil
		},
		streamFn: func(ctx context.Context, req *Request) (<-chan Chunk, error) {
			return nil, nil
		},
	}

	rc := NewRetryClient(mock, RetryConfig{MaxRetries: 3})
	resp, err := rc.Complete(context.Background(), &Request{})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if calls != 1 {
		t.Errorf("expected 1 call, got %d", calls)
	}
	if len(resp.Blocks) != 1 {
		t.Errorf("expected 1 block, got %d", len(resp.Blocks))
	}
}

func TestRetryClient_EventualSuccess(t *testing.T) {
	calls := 0
	mock := &mockClient{
		completeFn: func(ctx context.Context, req *Request) (*Response, error) {
			calls++
			if calls < 3 {
				return nil, &internal.HTTPError{StatusCode: 500, Message: "server error"}
			}
			return &Response{}, nil
		},
		streamFn: func(ctx context.Context, req *Request) (<-chan Chunk, error) {
			return nil, nil
		},
	}

	rc := NewRetryClient(mock, RetryConfig{
		MaxRetries:   3,
		InitialDelay: 1 * time.Millisecond, // fast for test
		MaxDelay:     10 * time.Millisecond,
	})
	_, err := rc.Complete(context.Background(), &Request{})
	if err != nil {
		t.Fatalf("expected eventual success, got error: %v", err)
	}
	if calls != 3 {
		t.Errorf("expected 3 calls, got %d", calls)
	}
}

func TestRetryClient_AllFail(t *testing.T) {
	calls := 0
	mock := &mockClient{
		completeFn: func(ctx context.Context, req *Request) (*Response, error) {
			calls++
			return nil, &internal.HTTPError{StatusCode: 500, Message: "server error"}
		},
		streamFn: func(ctx context.Context, req *Request) (<-chan Chunk, error) {
			return nil, nil
		},
	}

	rc := NewRetryClient(mock, RetryConfig{
		MaxRetries:   2,
		InitialDelay: 1 * time.Millisecond,
		MaxDelay:     10 * time.Millisecond,
	})
	_, err := rc.Complete(context.Background(), &Request{})
	if err == nil {
		t.Fatal("expected error after all retries fail")
	}
	// 1 initial + 2 retries = 3 total
	if calls != 3 {
		t.Errorf("expected 3 calls, got %d", calls)
	}
}

func TestRetryClient_NonRetryableError(t *testing.T) {
	calls := 0
	mock := &mockClient{
		completeFn: func(ctx context.Context, req *Request) (*Response, error) {
			calls++
			return nil, &internal.HTTPError{StatusCode: 400, Message: "bad request"}
		},
		streamFn: func(ctx context.Context, req *Request) (<-chan Chunk, error) {
			return nil, nil
		},
	}

	rc := NewRetryClient(mock, RetryConfig{
		MaxRetries:   3,
		InitialDelay: 1 * time.Millisecond,
		MaxDelay:     10 * time.Millisecond,
	})
	_, err := rc.Complete(context.Background(), &Request{})
	if err == nil {
		t.Fatal("expected error for non-retryable status")
	}
	if calls != 1 {
		t.Errorf("expected 1 call (no retries for 400), got %d", calls)
	}
}

func TestRetryClient_ContextCancel(t *testing.T) {
	calls := 0
	mock := &mockClient{
		completeFn: func(ctx context.Context, req *Request) (*Response, error) {
			calls++
			return nil, context.Canceled
		},
		streamFn: func(ctx context.Context, req *Request) (<-chan Chunk, error) {
			return nil, nil
		},
	}

	rc := NewRetryClient(mock, RetryConfig{
		MaxRetries:   3,
		InitialDelay: 1 * time.Millisecond,
	})
	_, err := rc.Complete(context.Background(), &Request{})
	if !errors.Is(err, context.Canceled) {
		t.Errorf("expected context.Canceled, got %v", err)
	}
	if calls != 1 {
		t.Errorf("expected 1 call (no retry on context cancel), got %d", calls)
	}
}

func TestNewRetryClient_ZeroRetries(t *testing.T) {
	mock := &mockClient{
		completeFn: func(ctx context.Context, req *Request) (*Response, error) {
			return &Response{}, nil
		},
		streamFn: func(ctx context.Context, req *Request) (<-chan Chunk, error) {
			return nil, nil
		},
	}

	rc := NewRetryClient(mock, RetryConfig{MaxRetries: 0})
	// Should return the original client, not wrapped
	if rc == mock {
		// This is expected — MaxRetries <= 0 returns original
	} else {
		t.Error("expected original client when MaxRetries <= 0")
	}
}
