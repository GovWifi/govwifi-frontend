package loggingapi

import (
	"context"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"

	"github.com/govwifi/frontend/log2session/internal/mapper"
)

func TestPublishSuccessWorkers(t *testing.T) {
	var hits atomic.Int64
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/logging/post-auth" {
			t.Errorf("path=%s", r.URL.Path)
		}
		if r.Method != http.MethodPost {
			t.Errorf("method=%s", r.Method)
		}
		hits.Add(1)
		w.WriteHeader(http.StatusNoContent)
	}))
	defer srv.Close()

	bodies := make([]mapper.PostAuthBody, 10)
	for i := range bodies {
		bodies[i] = mapper.PostAuthBody{"username": "u", "i": i}
	}

	c := &Client{BaseURL: srv.URL, Workers: 4}
	stats, err := c.Publish(context.Background(), bodies)
	if err != nil {
		t.Fatal(err)
	}
	if stats.Sent != 10 || stats.Failed != 0 {
		t.Fatalf("stats=%+v", stats)
	}
	if hits.Load() != 10 {
		t.Fatalf("hits=%d", hits.Load())
	}
}

func TestPublishSequentialWorkersOne(t *testing.T) {
	var concurrent atomic.Int64
	var maxConcurrent atomic.Int64
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		cur := concurrent.Add(1)
		for {
			old := maxConcurrent.Load()
			if cur <= old || maxConcurrent.CompareAndSwap(old, cur) {
				break
			}
		}
		concurrent.Add(-1)
		w.WriteHeader(http.StatusNoContent)
	}))
	defer srv.Close()

	bodies := make([]mapper.PostAuthBody, 5)
	for i := range bodies {
		bodies[i] = mapper.PostAuthBody{"i": i}
	}

	c := &Client{BaseURL: srv.URL, Workers: 1}
	if _, err := c.Publish(context.Background(), bodies); err != nil {
		t.Fatal(err)
	}
	if maxConcurrent.Load() != 1 {
		t.Fatalf("max concurrent=%d want 1", maxConcurrent.Load())
	}
}

func TestPublishContinuesOnHTTPError(t *testing.T) {
	var hits atomic.Int64
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		n := hits.Add(1)
		if n%2 == 0 {
			w.WriteHeader(http.StatusInternalServerError)
			return
		}
		w.WriteHeader(http.StatusNoContent)
	}))
	defer srv.Close()

	bodies := make([]mapper.PostAuthBody, 4)
	for i := range bodies {
		bodies[i] = mapper.PostAuthBody{"i": i}
	}

	c := &Client{BaseURL: srv.URL, Workers: 2}
	stats, err := c.Publish(context.Background(), bodies)
	if err == nil {
		t.Fatal("expected error")
	}
	if stats.Sent+stats.Failed != 4 {
		t.Fatalf("stats=%+v", stats)
	}
	if stats.Failed == 0 || stats.Sent == 0 {
		t.Fatalf("expected mixed results, got %+v", stats)
	}
}

func TestPublishEmpty(t *testing.T) {
	c := &Client{BaseURL: "http://example", Workers: 1}
	stats, err := c.Publish(context.Background(), nil)
	if err != nil {
		t.Fatal(err)
	}
	if stats.Sent != 0 {
		t.Fatalf("stats=%+v", stats)
	}
}
