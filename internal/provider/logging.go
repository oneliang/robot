package provider

import (
	"context"
	"log/slog"
	"time"
)

// LoggingClient wraps a Client to log all interactions.
type LoggingClient struct {
	client   Client
	provider string
	model    string
}

// NewLoggingClient creates a LoggingClient.
func NewLoggingClient(client Client, provider, model string) *LoggingClient {
	return &LoggingClient{client: client, provider: provider, model: model}
}

func (lc *LoggingClient) Complete(ctx context.Context, req *Request) (*Response, error) {
	start := time.Now()
	resp, err := lc.client.Complete(ctx, req)
	slog.Info("llm.complete",
		"provider", lc.provider,
		"model", firstNonEmpty(req.Model, lc.model),
		"duration_ms", time.Since(start).Milliseconds(),
		"error", errStr(err),
	)
	return resp, err
}

func (lc *LoggingClient) Stream(ctx context.Context, req *Request) (<-chan Chunk, error) {
	start := time.Now()
	ch, err := lc.client.Stream(ctx, req)
	if err != nil {
		slog.Info("llm.stream",
			"provider", lc.provider,
			"model", firstNonEmpty(req.Model, lc.model),
			"duration_ms", time.Since(start).Milliseconds(),
			"error", err.Error(),
		)
		return ch, err
	}

	wrapped := make(chan Chunk, 100)
	go func() {
		defer close(wrapped)
		var fullContent string
		for chunk := range ch {
			wrapped <- chunk
			fullContent += chunk.Content
			if chunk.Done {
				break
			}
		}
		slog.Info("llm.stream",
			"provider", lc.provider,
			"model", firstNonEmpty(req.Model, lc.model),
			"duration_ms", time.Since(start).Milliseconds(),
			"content_len", len(fullContent),
		)
	}()
	return wrapped, nil
}

func firstNonEmpty(a, b string) string {
	if a != "" {
		return a
	}
	return b
}

func errStr(err error) string {
	if err == nil {
		return ""
	}
	return err.Error()
}
