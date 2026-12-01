package parser

import (
	"bytes"
	"encoding/json"
	"fmt"
)

// StringList is a JSON string or array of strings (FreeRADIUS may emit either).
type StringList []string

// MarshalJSON encodes the list as a JSON array.
func (s StringList) MarshalJSON() ([]byte, error) {
	if s == nil {
		return []byte("[]"), nil
	}

	return json.Marshal([]string(s))
}

// UnmarshalJSON accepts a JSON string or a JSON array of strings.
func (s *StringList) UnmarshalJSON(data []byte) error {
	data = bytes.TrimSpace(data)
	if len(data) == 0 || string(data) == "null" {
		*s = nil
		return nil
	}

	switch data[0] {
	case '"':
		var one string
		if err := json.Unmarshal(data, &one); err != nil {
			return fmt.Errorf("StringList: %w", err)
		}

		*s = StringList{one}

		return nil
	case '[':
		var many []string
		if err := json.Unmarshal(data, &many); err != nil {
			return fmt.Errorf("StringList: %w", err)
		}

		*s = StringList(many)

		return nil
	default:
		return fmt.Errorf("StringList: expected string or array, got %s", truncate(string(data), 40))
	}
}
