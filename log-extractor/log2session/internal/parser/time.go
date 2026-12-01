package parser

import (
	"fmt"
	"strconv"
	"strings"
	"time"
)

// parseGovloggerTimestamp parses the leading epoch from a govlogger line.
// Accepts whole seconds ("1792588083") or fractional ("1792588083.105064").
// Fractional digits are interpreted as a decimal fraction of a second and
// converted to nanoseconds without using float64 (avoids precision loss).
func parseGovloggerTimestamp(s string) (time.Time, error) {
	s = strings.TrimSpace(s)
	if s == "" {
		return time.Time{}, fmt.Errorf("empty timestamp")
	}

	secStr, fracStr, hasFrac := strings.Cut(s, ".")

	sec, err := strconv.ParseInt(secStr, 10, 64)
	if err != nil {
		return time.Time{}, fmt.Errorf("parse epoch timestamp %q: %w", s, err)
	}

	var nsec int64
	if hasFrac {
		if fracStr == "" {
			return time.Time{}, fmt.Errorf("parse epoch timestamp %q: empty fractional part", s)
		}

		for _, r := range fracStr {
			if r < '0' || r > '9' {
				return time.Time{}, fmt.Errorf("parse epoch timestamp %q: invalid fractional part", s)
			}
		}

		switch {
		case len(fracStr) == 9:
		case len(fracStr) < 9:
			fracStr = fracStr + strings.Repeat("0", 9-len(fracStr))
		default:
			fracStr = fracStr[:9]
		}

		nsec, err = strconv.ParseInt(fracStr, 10, 64)
		if err != nil {
			return time.Time{}, fmt.Errorf("parse epoch timestamp %q: %w", s, err)
		}
	}

	return time.Unix(sec, nsec).UTC(), nil
}

// parseASN1Time parses FreeRADIUS TLS certificate time attributes.
// Supports UTCTime (YYMMDDHHMMSSZ) and GeneralizedTime (YYYYMMDDHHMMSSZ).
func parseASN1Time(s string) (time.Time, error) {
	s = strings.TrimSpace(s)
	if s == "" {
		return time.Time{}, fmt.Errorf("empty ASN.1 time")
	}

	s = strings.TrimSuffix(s, "Z")

	layouts := []string{
		"060102150405",   // UTCTime YYMMDDHHMMSS
		"20060102150405", // GeneralizedTime YYYYMMDDHHMMSS
	}

	var lastErr error
	for _, layout := range layouts {
		t, err := time.ParseInLocation(layout, s, time.UTC)
		if err == nil {
			return t.UTC(), nil
		}

		lastErr = err
	}

	return time.Time{}, fmt.Errorf("parse ASN.1 time %q: %w", s, lastErr)
}
