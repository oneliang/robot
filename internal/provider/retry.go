package provider

import (
	"context"
	"errors"
	"math/rand/v2"
	"net"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/oneliang/AgentProjects/robot/internal/provider/internal"
)

// RetryConfig configures retry behavior.
type RetryConfig struct {
	MaxRetries   int
	InitialDelay time.Duration
	MaxDelay     time.Duration
}

// DefaultRetryConfig returns the default retry configuration.
func DefaultRetryConfig() RetryConfig {
	return RetryConfig{
		MaxRetries:   3,
		InitialDelay: 1 * time.Second,
		MaxDelay:     30 * time.Second,
	}
}

// RetryClient wraps a Client with retry on transient errors.
type RetryClient struct {
	client Client
	cfg    RetryConfig
}

// NewRetryClient creates a RetryClient. If MaxRetries <= 0, returns the original client.
func NewRetryClient(client Client, cfg RetryConfig) Client {
	if cfg.MaxRetries <= 0 {
		return client
	}
	return &RetryClient{client: client, cfg: cfg}
}

func (r *RetryClient) Complete(ctx context.Context, req *Request) (*Response, error) {
	var lastErr error
	for attempt := 0; attempt <= r.cfg.MaxRetries; attempt++ {
		resp, err := r.client.Complete(ctx, req)
		if err == nil {
			return resp, nil
		}
		lastErr = err
		if !r.isRetryable(err) {
			return nil, err
		}
		delay := r.computeDelay(attempt, err)
		if !r.wait(ctx, delay) {
			return nil, ctx.Err()
		}
	}
	return nil, lastErr
}

func (r *RetryClient) Stream(ctx context.Context, req *Request) (<-chan Chunk, error) {
	var lastErr error
	for attempt := 0; attempt <= r.cfg.MaxRetries; attempt++ {
		ch, err := r.client.Stream(ctx, req)
		if err == nil {
			return ch, nil
		}
		lastErr = err
		if !r.isRetryable(err) {
			return nil, err
		}
		delay := r.computeDelay(attempt, err)
		if !r.wait(ctx, delay) {
			return nil, ctx.Err()
		}
	}
	return nil, lastErr
}

func (r *RetryClient) isRetryable(err error) bool {
	if err == nil || errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded) {
		return false
	}
	var httpErr *internal.HTTPError
	if errors.As(err, &httpErr) {
		switch httpErr.StatusCode {
		case http.StatusTooManyRequests,
			http.StatusInternalServerError,
			http.StatusBadGateway,
			http.StatusServiceUnavailable,
			http.StatusGatewayTimeout:
			return true
		}
		return false
	}
	var netErr net.Error
	if errors.As(err, &netErr) {
		return true
	}
	msg := err.Error()
	return strings.Contains(msg, "connection refused") ||
		strings.Contains(msg, "connection reset") ||
		strings.Contains(msg, "EOF")
}

func (r *RetryClient) computeDelay(attempt int, err error) time.Duration {
	var httpErr *internal.HTTPError
	if errors.As(err, &httpErr) && httpErr.StatusCode == http.StatusTooManyRequests {
		if retryAfter := parseRetryAfter(httpErr.Header); retryAfter > 0 {
			return min(retryAfter, r.cfg.MaxDelay)
		}
	}
	delay := r.cfg.InitialDelay * time.Duration(1<<uint(attempt))
	if delay > r.cfg.MaxDelay {
		delay = r.cfg.MaxDelay
	}
	half := delay / 2
	if half > 0 {
		delay += time.Duration(rand.Int64N(int64(half))) - half/2
	}
	return delay
}

func parseRetryAfter(header http.Header) time.Duration {
	val := header.Get("Retry-After")
	if val == "" {
		return 0
	}
	if seconds, err := strconv.Atoi(val); err == nil && seconds > 0 {
		return time.Duration(seconds) * time.Second
	}
	if t, err := http.ParseTime(val); err == nil {
		d := time.Until(t)
		if d > 0 {
			return d
		}
	}
	return 0
}

func (r *RetryClient) wait(ctx context.Context, d time.Duration) bool {
	timer := time.NewTimer(d)
	defer timer.Stop()
	select {
	case <-ctx.Done():
		return false
	case <-timer.C:
		return true
	}
}
