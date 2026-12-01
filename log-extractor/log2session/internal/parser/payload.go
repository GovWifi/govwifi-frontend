package parser

import (
	"bytes"
	"encoding/json"
	"fmt"
)

// Payload is the JSON object that follows "<epoch> <event>:" in a govlogger line.
//
// Example shape:
//
//	{
//	  "result": "Authentication Successful",
//	  "mac": "02-00-00-00-00-01",
//	  "called_station_id": "",
//	  "site_ip_address": "172.23.0.13",
//	  "request": { "User-Name": "...", "EAP-Type": "TLS", ... },
//	  "session": { "Framed-MTU": 994, ... }
//	}
type Payload struct {
	Result              string  `json:"result"`
	Mac                 string  `json:"mac"`
	CalledStationID     string  `json:"called_station_id"`
	SiteIPAddress       string  `json:"site_ip_address"`
	AuthenticationReply string  `json:"authentication_reply,omitempty"`
	Request             Request `json:"request"`
	Session             Session `json:"session"`
}

// UnmarshalJSON decodes raw JSON bytes into Payload.
//
// request / session must be JSON objects when present; null or omitted becomes
// an empty struct. Arrays or scalars are rejected.
func (p *Payload) UnmarshalJSON(data []byte) error {
	data = bytes.TrimSpace(data)
	if len(data) == 0 || data[0] != '{' {
		return fmt.Errorf("payload: expected JSON object")
	}

	// Alias avoids calling Payload.UnmarshalJSON recursively.
	type payloadJSON struct {
		Result              string          `json:"result"`
		Mac                 string          `json:"mac"`
		CalledStationID     string          `json:"called_station_id"`
		SiteIPAddress       string          `json:"site_ip_address"`
		AuthenticationReply string          `json:"authentication_reply"`
		Request             json.RawMessage `json:"request"`
		Session             json.RawMessage `json:"session"`
	}

	var raw payloadJSON
	if err := json.Unmarshal(data, &raw); err != nil {
		return fmt.Errorf("payload: %w", err)
	}

	request, err := decodeJSONObject[Request](raw.Request, "request")
	if err != nil {
		return err
	}

	session, err := decodeJSONObject[Session](raw.Session, "session")
	if err != nil {
		return err
	}

	p.Result = raw.Result
	p.Mac = raw.Mac
	p.CalledStationID = raw.CalledStationID
	p.SiteIPAddress = raw.SiteIPAddress
	p.AuthenticationReply = raw.AuthenticationReply
	p.Request = request
	p.Session = session

	return nil
}

// MarshalJSON encodes Payload as a single flat JSON object.
//
// Merge order:
//  1. all keys from request
//  2. all keys from session (session wins on collision)
//  3. top-level payload fields last (result, mac, …) so they win
//
// Nested "request" / "session" objects are never emitted.
func (p Payload) MarshalJSON() ([]byte, error) {
	flat := make(map[string]any)

	reqMap, err := structToMap(p.Request)
	if err != nil {
		return nil, fmt.Errorf("flatten request: %w", err)
	}

	for k, v := range reqMap {
		flat[k] = v
	}

	sessMap, err := structToMap(p.Session)
	if err != nil {
		return nil, fmt.Errorf("flatten session: %w", err)
	}

	for k, v := range sessMap {
		flat[k] = v
	}

	flat["result"] = p.Result
	flat["mac"] = p.Mac
	flat["called_station_id"] = p.CalledStationID
	flat["site_ip_address"] = p.SiteIPAddress

	if p.AuthenticationReply != "" {
		flat["authentication_reply"] = p.AuthenticationReply
	}

	return json.Marshal(flat)
}

// decodeJSONObject unmarshals a JSON object into T.
// Missing/null becomes the zero value. Non-objects are errors.
func decodeJSONObject[T any](data json.RawMessage, name string) (T, error) {
	var zero T

	if len(data) == 0 || string(data) == "null" {
		return zero, nil
	}

	trimmed := bytes.TrimSpace(data)
	if len(trimmed) == 0 || trimmed[0] != '{' {
		return zero, fmt.Errorf("%s: expected JSON object, got %s", name, truncate(string(trimmed), 40))
	}

	var out T
	if err := json.Unmarshal(trimmed, &out); err != nil {
		return zero, fmt.Errorf("%s: %w", name, err)
	}

	return out, nil
}

// structToMap converts a JSON-tagged struct into a flat map using json tags.
// Zero/omitempty fields are omitted. Nested request/session are never present.
func structToMap(v any) (map[string]any, error) {
	raw, err := json.Marshal(v)
	if err != nil {
		return nil, err
	}

	var out map[string]any
	if err := json.Unmarshal(raw, &out); err != nil {
		return nil, err
	}

	if out == nil {
		return map[string]any{}, nil
	}

	return out, nil
}
