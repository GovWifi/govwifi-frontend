// Package loggingapi POSTs flat post-auth JSON bodies to the GovWifi logging API.
package loggingapi

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/govwifi/frontend/log2session/internal/mapper"
)

// logMu serialises stderr lines from concurrent POST workers.
var logMu sync.Mutex

func logf(format string, args ...any) {
	logMu.Lock()
	defer logMu.Unlock()
	fmt.Fprintf(os.Stderr, format, args...)
}

// HTTPDoer is the subset of *http.Client used by Client.
type HTTPDoer interface {
	Do(req *http.Request) (*http.Response, error)
}

// Client talks to the logging API post-auth endpoint.
type Client struct {
	// BaseURL is LOGGING_API_BASE_URL without a trailing slash requirement.
	BaseURL string
	// HTTP is the underlying transport; defaults to a timeout client if nil.
	HTTP HTTPDoer
	// Workers is the number of concurrent POST workers. Values < 1 become 1.
	// Use Workers=1 for strictly sequential sends.
	Workers int
	// Timeout applies when constructing a default HTTP client.
	Timeout time.Duration
}

// Stats summarises a Publish run.
type Stats struct {
	Sent   int64
	Failed int64
}

// Publish POSTs each body to /logging/post-auth.
// It continues after individual failures, returns counts, and an error if Failed > 0
// or if the context is cancelled before all bodies are queued.
func (c *Client) Publish(ctx context.Context, bodies []mapper.PostAuthBody) (Stats, error) {
	if len(bodies) == 0 {
		return Stats{}, nil
	}

	base := strings.TrimRight(c.BaseURL, "/")
	if base == "" {
		return Stats{}, fmt.Errorf("logging API base URL is empty")
	}
	endpoint := base + "/logging/post-auth"

	httpClient := c.HTTP
	if httpClient == nil {
		timeout := c.Timeout
		if timeout <= 0 {
			timeout = 5 * time.Second
		}
		httpClient = &http.Client{Timeout: timeout}
	}

	workers := c.Workers
	if workers < 1 {
		workers = 1
	}

	jobs := make(chan mapper.PostAuthBody, workers*2)
	var stats Stats
	var wg sync.WaitGroup
	var firstErr atomic.Value // stores error

	worker := func() {
		defer wg.Done()
		for body := range jobs {
			if err := ctx.Err(); err != nil {
				atomic.AddInt64(&stats.Failed, 1)
				firstErr.CompareAndSwap(nil, err)
				continue
			}
			if err := postOne(ctx, httpClient, endpoint, body); err != nil {
				atomic.AddInt64(&stats.Failed, 1)
				firstErr.CompareAndSwap(nil, err)
				continue
			}
			atomic.AddInt64(&stats.Sent, 1)
		}
	}

	wg.Add(workers)
	for i := 0; i < workers; i++ {
		go worker()
	}

	cancelled := false
	for _, body := range bodies {
		if cancelled {
			atomic.AddInt64(&stats.Failed, 1)
			continue
		}
		select {
		case <-ctx.Done():
			cancelled = true
			atomic.AddInt64(&stats.Failed, 1)
			firstErr.CompareAndSwap(nil, ctx.Err())
		case jobs <- body:
		}
	}
	close(jobs)
	wg.Wait()

	if v := firstErr.Load(); v != nil {
		return stats, fmt.Errorf("logging API publish: %w (sent=%d failed=%d)", v.(error), stats.Sent, stats.Failed)
	}
	if stats.Failed > 0 {
		return stats, fmt.Errorf("logging API publish: %d failed of %d", stats.Failed, len(bodies))
	}
	return stats, nil
}

func postOne(ctx context.Context, httpClient HTTPDoer, endpoint string, body mapper.PostAuthBody) error {
	raw, err := json.Marshal(body)
	if err != nil {
		return fmt.Errorf("marshal body: %w", err)
	}

	logf("log2session: sending POST %s body=%s\n", endpoint, raw)

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, bytes.NewReader(raw))
	if err != nil {
		return fmt.Errorf("new request: %w", err)
	}
	req.Header.Set("Content-Type", "application/json")

	resp, err := httpClient.Do(req)
	if err != nil {
		logf("log2session: POST %s failed: %v\n", endpoint, err)
		return fmt.Errorf("POST %s: %w", endpoint, err)
	}
	defer resp.Body.Close()

	// Drain body so the connection can be reused; keep a short snippet for error logs.
	respBody, _ := io.ReadAll(io.LimitReader(resp.Body, 512))
	_, _ = io.Copy(io.Discard, resp.Body)

	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		logf("log2session: POST %s status=%d response=%q body=%s\n", endpoint, resp.StatusCode, bytes.TrimSpace(respBody), raw)
		return fmt.Errorf("POST %s: unexpected status %d", endpoint, resp.StatusCode)
	}

	logf("log2session: POST %s status=%d ok\n", endpoint, resp.StatusCode)
	return nil
}
