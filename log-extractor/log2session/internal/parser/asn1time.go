package parser

import (
	"bytes"
	"encoding/json"
	"fmt"
	"strings"
	"time"
)

// ASN1Time is a FreeRADIUS TLS certificate time attribute.
// On input it accepts ASN.1 UTCTime / GeneralizedTime (…Z) or RFC3339.
// On output it marshals as RFC3339 UTC.
type ASN1Time time.Time

// Time returns the underlying time.Time.
func (t ASN1Time) Time() time.Time {
	return time.Time(t)
}

// IsZero reports whether t is the zero time. Used by encoding/json omitempty.
func (t ASN1Time) IsZero() bool {
	return time.Time(t).IsZero()
}

// MarshalJSON encodes t as an RFC3339 UTC string.
func (t ASN1Time) MarshalJSON() ([]byte, error) {
	if t.IsZero() {
		return []byte("null"), nil
	}

	return json.Marshal(time.Time(t).UTC().Format(time.RFC3339))
}

// UnmarshalJSON decodes an ASN.1 or RFC3339 time string into t.
func (t *ASN1Time) UnmarshalJSON(data []byte) error {
	data = bytes.TrimSpace(data)
	if len(data) == 0 || string(data) == "null" {
		*t = ASN1Time{}
		return nil
	}

	var s string
	if err := json.Unmarshal(data, &s); err != nil {
		return fmt.Errorf("ASN1Time: %w", err)
	}

	s = strings.TrimSpace(s)
	if s == "" {
		*t = ASN1Time{}
		return nil
	}

	parsed, err := parseASN1Time(s)
	if err != nil {
		parsed, err = time.Parse(time.RFC3339, s)
		if err != nil {
			return fmt.Errorf("ASN1Time: %w", err)
		}
	}

	*t = ASN1Time(parsed.UTC())

	return nil
}
