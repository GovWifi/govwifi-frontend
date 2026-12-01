// Package mapper turns parsed govlogger entries into flat JSON bodies for the
// logging API POST /logging/post-auth endpoint.
package mapper

import (
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"github.com/govwifi/frontend/log2session/internal/parser"
)

const postAuthEvent = "post-auth"

// authSuccessResult is the govlogger success string for Authentication Successful.
const authSuccessResult = "Authentication Successful"

// PostAuthBody is one flat JSON object sent to the logging API.
// It contains rest-module compatible aliases plus every key from the nested
// request and session objects in the govlogger payload.
type PostAuthBody map[string]any

// MapPostAuth converts a post-auth parser.Entry into a flat logging-api body.
// Non-post-auth events return ok=false with a nil body and nil error (skip).
func MapPostAuth(entry parser.Entry, taskID string) (PostAuthBody, bool, error) {
	if entry.Event != postAuthEvent {
		return nil, false, nil
	}

	payload := entry.Payload

	// Reuse Payload.MarshalJSON flattening (request → session → top-level).
	raw, err := json.Marshal(payload)
	if err != nil {
		return nil, false, fmt.Errorf("flatten payload: %w", err)
	}

	body := PostAuthBody{}
	if err := json.Unmarshal(raw, &body); err != nil {
		return nil, false, fmt.Errorf("flatten payload: %w", err)
	}

	// Rest-compatible / derived fields last so aliases win over RADIUS names.
	result := firstString(
		payload.Result,
		payload.Request.GovWifiAuthResult,
	)

	body["username"] = payload.Request.UserName
	body["mac"] = firstString(
		payload.Mac,
		payload.Request.CallingStationID,
	)
	body["called_station_id"] = payload.CalledStationID
	body["site_ip_address"] = payload.SiteIPAddress
	// Prefer client-cert attrs; on early TLS failures FreeRADIUS often only
	// exposes the presented CA chain (TLS-Cert-*), so fall back to those.
	body["cert_name"] = cleanRADIUSString(firstString(
		payload.Request.TLSClientCertCommonName,
		payload.Request.TLSCertCommonName,
	))
	body["cert_serial"] = cleanRADIUSString(firstString(
		payload.Request.TLSClientCertSerial,
		payload.Request.TLSCertSerial,
	))
	body["cert_subject"] = cleanRADIUSString(firstString(
		payload.Request.TLSClientCertSubject,
		payload.Request.TLSCertSubject,
	))
	body["cert_issuer"] = cleanRADIUSString(firstString(
		payload.Request.TLSClientCertIssuer,
		payload.Request.TLSCertIssuer,
	))
	body["cert_valid_since"] = firstTime(
		payload.Request.TLSClientCertValidSince,
		payload.Request.TLSCertValidSince,
	)
	body["cert_expiration"] = firstTime(
		payload.Request.TLSClientCertExpiration,
		payload.Request.TLSCertExpiration,
	)
	body["eap_type"] = payload.Request.EAPType
	body["authentication_result"] = mapAuthResult(result)
	body["authentication_reply"] = firstString(
		payload.AuthenticationReply,
		payload.Request.ReplyMessage,
		joinStrings(payload.Request.ModuleFailureMessage),
	)
	body["task_id"] = taskID

	return body, true, nil
}

// mapAuthResult mirrors FreeRADIUS reply:Packet-Type values expected by logging-api.
func mapAuthResult(result string) string {
	if strings.EqualFold(strings.TrimSpace(result), authSuccessResult) {
		return "Access-Accept"
	}

	return "Access-Reject"
}

func firstString(values ...string) string {
	for _, v := range values {
		if v != "" {
			return v
		}
	}

	return ""
}

func joinStrings(values []string) string {
	parts := make([]string, 0, len(values))
	for _, v := range values {
		if s := strings.TrimSpace(cleanRADIUSString(v)); s != "" {
			parts = append(parts, s)
		}
	}
	return strings.Join(parts, "; ")
}

// cleanRADIUSString unescapes JSON-style \/ sequences emitted by FreeRADIUS/govlogger.
func cleanRADIUSString(value string) string {
	return strings.ReplaceAll(value, `\/`, `/`)
}

func firstTime(values ...parser.ASN1Time) string {
	for _, v := range values {
		if !v.IsZero() {
			return v.Time().UTC().Format(time.RFC3339)
		}
	}

	return ""
}
