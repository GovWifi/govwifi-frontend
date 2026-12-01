package parser

import (
	"bufio"
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"strings"
	"time"
)

// Entry is one govlogger line ready to process (map and/or publish).
type Entry struct {
	Timestamp time.Time `json:"timestamp"`
	Event     string    `json:"event"`
	Payload   Payload   `json:"payload"`
}

// ParseLine parses a single govlogger line:
//
//	<epoch> <event>: { ... json ... }
//
// Returns ok=false for blank lines and known non-entry lines (e.g. shutdown markers).
func ParseLine(line string) (Entry, bool, error) {
	line = strings.TrimSpace(line)
	if line == "" {
		return Entry{}, false, nil
	}

	if strings.HasPrefix(line, "GovLogger closing") {
		return Entry{}, false, nil
	}

	tsEnd := strings.IndexByte(line, ' ')
	if tsEnd <= 0 {
		return Entry{}, false, fmt.Errorf("missing timestamp: %q", truncate(line, 80))
	}

	timestamp, err := parseGovloggerTimestamp(line[:tsEnd])
	if err != nil {
		return Entry{}, false, err
	}

	rest := strings.TrimSpace(line[tsEnd+1:])

	colon := strings.IndexByte(rest, ':')
	if colon <= 0 {
		return Entry{}, false, fmt.Errorf("missing event: %q", truncate(line, 80))
	}

	event := strings.TrimSpace(rest[:colon])
	payloadStr := strings.TrimSpace(rest[colon+1:])
	if payloadStr == "" || payloadStr[0] != '{' {
		return Entry{}, false, fmt.Errorf("missing JSON payload: %q", truncate(line, 80))
	}

	// Decode via Payload.UnmarshalJSON so request/session are validated as objects
	// and cert date attributes are converted to time.Time.
	var payload Payload
	if err := json.Unmarshal([]byte(payloadStr), &payload); err != nil {
		return Entry{}, false, fmt.Errorf("invalid JSON payload: %w", err)
	}

	return Entry{
		Timestamp: timestamp,
		Event:     event,
		Payload:   payload,
	}, true, nil
}

// ParseReader streams entries from r. Invalid lines return an error unless skipInvalid is set.
func ParseReader(r io.Reader, skipInvalid bool) ([]Entry, error) {
	scanner := bufio.NewScanner(r)
	// govlogger lines can be a few KB; allow larger than the default 64KB token.
	scanner.Buffer(make([]byte, 0, 64*1024), 1024*1024)

	var entries []Entry
	lineNo := 0

	for scanner.Scan() {
		lineNo++
		entry, ok, err := ParseLine(scanner.Text())
		if err != nil {
			if skipInvalid {
				continue
			}

			return nil, fmt.Errorf("line %d: %w", lineNo, err)
		}

		if ok {
			entries = append(entries, entry)
		}
	}

	if err := scanner.Err(); err != nil {
		return nil, fmt.Errorf("reading log: %w", err)
	}

	return entries, nil
}

// MarshalMessage encodes the entry as a single-line JSON message body.
func (e Entry) MarshalMessage() ([]byte, error) {
	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	enc.SetEscapeHTML(false)

	if err := enc.Encode(e); err != nil {
		return nil, err
	}

	// Encode adds a trailing newline; strip it for a single-line body.
	return bytes.TrimRight(buf.Bytes(), "\n"), nil
}

func truncate(s string, n int) string {
	if len(s) <= n {
		return s
	}

	return s[:n] + "..."
}
