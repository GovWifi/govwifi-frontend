// Command log2session watches for rotated govlogger files and POSTs each
// post-auth entry to the logging API session DB endpoint.
//
// FreeRADIUS (rlm_govlogger) writes /tmp/govwifi.log and, on rotate, renames it
// to /tmp/govwifi.rotated.<unix_seconds>. This process runs continuously in the
// same container (sidecar), picks up those files from /tmp, publishes post-auth
// bodies, then deletes them. Log line content remains the same JSON produced by
// govlogger.
package main

import (
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"os/signal"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"syscall"
	"time"

	"github.com/govwifi/frontend/log2session/internal/loggingapi"
	"github.com/govwifi/frontend/log2session/internal/mapper"
	"github.com/govwifi/frontend/log2session/internal/parser"
)

// rotatedNamePattern matches govwifi.rotated.<unix_timestamp_seconds>.
var rotatedNamePattern = regexp.MustCompile(`^govwifi\.rotated\.\d+$`)

func main() {
	os.Exit(run(os.Args[1:]))
}

func run(args []string) int {
	fmt.Fprintf(os.Stderr, "log2session: invoked as %q with args %q\n", os.Args[0], args)

	fs := flag.NewFlagSet("log2session", flag.ContinueOnError)
	fs.SetOutput(os.Stderr)

	dirPath := fs.String("dir", "/tmp", "directory to watch for govwifi.rotated.<unix> files")
	pollInterval := fs.Duration("poll", 2*time.Second, "how often to scan -dir for new rotated files")
	apiURL := fs.String("api-url", os.Getenv("LOGGING_API_BASE_URL"), "logging API base URL (or LOGGING_API_BASE_URL)")
	taskID := fs.String("task-id", os.Getenv("TASK_ID"), "task_id sent with each post-auth body (or TASK_ID)")
	workers := fs.Int("workers", 8, "concurrent POST workers (1 = sequential)")
	dryRun := fs.Bool("dry-run", false, "parse and map only; do not POST or delete files")
	keepFile := fs.Bool("keep-file", false, "do not delete rotated files after a successful send")
	skipInvalid := fs.Bool("skip-invalid", false, "skip invalid parse lines instead of failing")
	discardIfNoURL := fs.Bool("discard-if-no-url", false, "if no API URL is set, delete matching files and keep watching (local/dev)")

	if err := fs.Parse(args); err != nil {
		return 2
	}

	fmt.Fprintf(os.Stderr,
		"log2session: config dir=%q poll=%s api-url=%q task-id=%q workers=%d dry-run=%v keep-file=%v skip-invalid=%v discard-if-no-url=%v LOGGING_API_BASE_URL=%q TASK_ID=%q\n",
		*dirPath, *pollInterval, *apiURL, *taskID, *workers, *dryRun, *keepFile, *skipInvalid, *discardIfNoURL,
		os.Getenv("LOGGING_API_BASE_URL"), os.Getenv("TASK_ID"),
	)

	if *dirPath == "" {
		fmt.Fprintln(os.Stderr, "error: -dir is required")
		fs.Usage()
		return 2
	}
	if !*dryRun && *apiURL == "" && !*discardIfNoURL {
		fmt.Fprintln(os.Stderr, "error: -api-url or LOGGING_API_BASE_URL is required")
		return 2
	}
	if *pollInterval <= 0 {
		fmt.Fprintln(os.Stderr, "error: -poll must be greater than 0")
		return 2
	}

	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	cfg := processConfig{
		apiURL:         *apiURL,
		taskID:         *taskID,
		workers:        *workers,
		dryRun:         *dryRun,
		keepFile:       *keepFile,
		skipInvalid:    *skipInvalid,
		discardIfNoURL: *discardIfNoURL,
	}

	fmt.Fprintf(os.Stderr, "log2session: watching %s for govwifi.rotated.<unix> (poll=%s)\n", *dirPath, *pollInterval)

	ticker := time.NewTicker(*pollInterval)
	defer ticker.Stop()

	// Process any files already present, then keep scanning until stopped.
	processDir(ctx, *dirPath, cfg)

	for {
		select {
		case <-ctx.Done():
			fmt.Fprintln(os.Stderr, "log2session: shutting down")
			return 0
		case <-ticker.C:
			processDir(ctx, *dirPath, cfg)
		}
	}
}

type processConfig struct {
	apiURL         string
	taskID         string
	workers        int
	dryRun         bool
	keepFile       bool
	skipInvalid    bool
	discardIfNoURL bool
}

// processDir finds matching rotated files (oldest first) and processes each.
func processDir(ctx context.Context, dir string, cfg processConfig) {
	paths, err := listRotatedFiles(dir)
	if err != nil {
		fmt.Fprintf(os.Stderr, "log2session: list %s: %v\n", dir, err)
		return
	}

	for _, path := range paths {
		if ctx.Err() != nil {
			return
		}

		if err := processFile(ctx, path, cfg); err != nil {
			fmt.Fprintf(os.Stderr, "log2session: process %s: %v\n", path, err)
		}
	}
}

// listRotatedFiles returns absolute paths matching govwifi.rotated.<unix>, sorted by name.
func listRotatedFiles(dir string) ([]string, error) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil, err
	}

	var paths []string
	for _, entry := range entries {
		if entry.IsDir() {
			continue
		}
		name := entry.Name()
		if !rotatedNamePattern.MatchString(name) {
			continue
		}
		paths = append(paths, filepath.Join(dir, name))
	}

	sort.Strings(paths)
	return paths, nil
}

func processFile(ctx context.Context, filePath string, cfg processConfig) error {
	fmt.Fprintf(os.Stderr, "log2session: processing %s\n", filePath)

	if !cfg.dryRun && cfg.apiURL == "" {
		if cfg.discardIfNoURL {
			fmt.Fprintln(os.Stderr, "log2session: no API URL; discarding rotated file")
			if err := os.Remove(filePath); err != nil && !os.IsNotExist(err) {
				return fmt.Errorf("delete %s: %w", filePath, err)
			}
			return nil
		}
		return fmt.Errorf("no API URL configured")
	}

	f, err := os.Open(filePath)
	if err != nil {
		// File may have been removed by a concurrent rotate/rename; treat as skip.
		if os.IsNotExist(err) {
			return nil
		}
		return fmt.Errorf("open: %w", err)
	}

	entries, err := parser.ParseReader(f, cfg.skipInvalid)
	_ = f.Close()
	if err != nil {
		return fmt.Errorf("parse: %w", err)
	}
	fmt.Fprintf(os.Stderr, "log2session: parsed %d entries from %s\n", len(entries), filePath)

	var bodies []mapper.PostAuthBody
	skipped := 0
	mapFailed := 0
	for i, entry := range entries {
		body, ok, mapErr := mapper.MapPostAuth(entry, cfg.taskID)
		if mapErr != nil {
			mapFailed++
			fmt.Fprintf(os.Stderr, "log2session: map entry %d: %v\n", i, mapErr)
			continue
		}
		if !ok {
			skipped++
			continue
		}
		bodies = append(bodies, body)
	}
	fmt.Fprintf(os.Stderr, "log2session: mapped %d post-auth bodies (skipped=%d map_failed=%d)\n", len(bodies), skipped, mapFailed)

	if cfg.dryRun {
		logPostAuthBodies(bodies)
		fmt.Fprintln(os.Stderr, "log2session: dry-run complete (no POST, file kept)")
		if mapFailed > 0 {
			return fmt.Errorf("mapping failed for %d entries", mapFailed)
		}
		return nil
	}

	client := &loggingapi.Client{
		BaseURL: cfg.apiURL,
		Workers: cfg.workers,
	}

	fmt.Fprintf(os.Stderr, "log2session: publishing %d bodies to %s/logging/post-auth (workers=%d)\n",
		len(bodies), strings.TrimRight(cfg.apiURL, "/"), cfg.workers)

	start := time.Now()
	stats, pubErr := client.Publish(ctx, bodies)

	totalFailed := stats.Failed + int64(mapFailed)
	totalSent := stats.Sent

	if pubErr != nil {
		return fmt.Errorf("publish: %w (sent=%d failed=%d map_failed=%d)", pubErr, totalSent, stats.Failed, mapFailed)
	}

	fmt.Fprintf(os.Stderr, "log2session: sent %d messages to logging API in %s\n", totalSent, time.Since(start).Round(time.Millisecond))

	if totalFailed > 0 {
		return fmt.Errorf("send incomplete: sent=%d failed=%d map_failed=%d", totalSent, stats.Failed, mapFailed)
	}

	if !cfg.keepFile {
		if err := os.Remove(filePath); err != nil && !os.IsNotExist(err) {
			return fmt.Errorf("delete: %w", err)
		}
		fmt.Fprintf(os.Stderr, "log2session: deleted %s\n", filePath)
	}
	return nil
}

func logPostAuthBodies(bodies []mapper.PostAuthBody) {
	for i, body := range bodies {
		raw, err := json.Marshal(body)
		if err != nil {
			fmt.Fprintf(os.Stderr, "log2session: body %d/%d: <marshal error: %v>\n", i+1, len(bodies), err)
			continue
		}
		fmt.Fprintf(os.Stderr, "log2session: body %d/%d: %s\n", i+1, len(bodies), raw)
	}
}
