package mapper

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/govwifi/frontend/log2session/internal/parser"
)

func TestMapPostAuthSkipsOtherEvents(t *testing.T) {
	body, ok, err := MapPostAuth(parser.Entry{Event: "authorize"}, "task")
	if err != nil {
		t.Fatal(err)
	}

	if ok {
		t.Fatal("expected skip")
	}

	if body != nil {
		t.Fatalf("expected nil body, got %#v", body)
	}
}

func TestMapPostAuthSuccess(t *testing.T) {
	entry, ok, err := parser.ParseLine(`1 post-auth: {
		"result": "Authentication Successful",
		"mac": "02-00-00-00-00-01",
		"called_station_id": "aa-bb",
		"site_ip_address": "172.23.0.13",
		"request": {
			"User-Name": "user@valid.org",
			"EAP-Type": "TLS",
			"Calling-Station-Id": "should-not-win",
			"TLS-Client-Cert-Common-Name": "GovWifi Leaf 1",
			"TLS-Client-Cert-Serial": "abc",
			"TLS-Client-Cert-Subject": "/CN=Leaf",
			"TLS-Client-Cert-Issuer": "/CN=Intermediate",
			"TLS-Client-Cert-Valid-Since": "2020-10-21T22:59:59Z",
			"TLS-Client-Cert-Expiration": "2027-10-21T22:59:59Z",
			"NAS-IP-Address": "127.0.0.1"
		},
		"session": {
			"Framed-MTU": 994,
			"TLS-Session-Cipher-Suite": "ECDHE-RSA-AES256-GCM-SHA384"
		}
	}`)
	if err != nil {
		t.Fatal(err)
	}

	if !ok {
		t.Fatal("expected parse ok")
	}

	body, mapped, err := MapPostAuth(entry, "arn:task")
	if err != nil {
		t.Fatal(err)
	}

	if !mapped {
		t.Fatal("expected ok")
	}

	assertEq(t, body["username"], "user@valid.org")
	assertEq(t, body["mac"], "02-00-00-00-00-01")
	assertEq(t, body["called_station_id"], "aa-bb")
	assertEq(t, body["site_ip_address"], "172.23.0.13")
	assertEq(t, body["cert_name"], "GovWifi Leaf 1")
	assertEq(t, body["cert_serial"], "abc")
	assertEq(t, body["cert_subject"], "/CN=Leaf")
	assertEq(t, body["cert_issuer"], "/CN=Intermediate")
	assertEq(t, body["cert_valid_since"], "2020-10-21T22:59:59Z")
	assertEq(t, body["cert_expiration"], "2027-10-21T22:59:59Z")
	assertEq(t, body["eap_type"], "TLS")
	assertEq(t, body["authentication_result"], "Access-Accept")
	assertEq(t, body["authentication_reply"], "")
	assertEq(t, body["task_id"], "arn:task")

	// Flattened RADIUS / session keys must be present.
	assertEq(t, body["User-Name"], "user@valid.org")
	assertEq(t, body["NAS-IP-Address"], "127.0.0.1")
	assertEq(t, body["TLS-Session-Cipher-Suite"], "ECDHE-RSA-AES256-GCM-SHA384")

	if _, has := body["Framed-MTU"]; !has {
		t.Fatal("expected Framed-MTU from session")
	}

	if _, has := body["request"]; has {
		t.Fatal("request must not be nested in body")
	}

	if _, has := body["session"]; has {
		t.Fatal("session must not be nested in body")
	}
}

func TestMapPostAuthFailureResult(t *testing.T) {
	entry, ok, err := parser.ParseLine(`1 post-auth: {
		"result": "Authentication Failed",
		"mac": "02-00-00-00-00-01",
		"called_station_id": "",
		"site_ip_address": "1.2.3.4",
		"request": {"User-Name": "anonymous", "EAP-Type": "PEAP"},
		"session": {}
	}`)
	if err != nil {
		t.Fatal(err)
	}

	if !ok {
		t.Fatal("expected parse ok")
	}

	body, mapped, err := MapPostAuth(entry, "")
	if err != nil {
		t.Fatal(err)
	}

	if !mapped {
		t.Fatal("expected ok")
	}

	assertEq(t, body["authentication_result"], "Access-Reject")
	assertEq(t, body["eap_type"], "PEAP")
}

func TestMapPostAuthModuleFailureMessage(t *testing.T) {
	entry, ok, err := parser.ParseLine(`1 post-auth: {
		"result": "Authentication Failed",
		"mac": "02-00-00-00-00-01",
		"called_station_id": "",
		"site_ip_address": "1.2.3.4",
		"request": {
			"User-Name": "user@expired.org",
			"EAP-Type": "TLS",
			"TLS-Client-Cert-Common-Name": "GovWifi Leaf 1",
			"TLS-Client-Cert-Serial": "abc123",
			"TLS-Client-Cert-Subject": "\\/CN=Leaf",
			"TLS-Client-Cert-Issuer": "\\/CN=Intermediate",
			"Module-Failure-Message": [
				"eap_tls: (TLS) OpenSSL says error 10 : certificate has expired",
				"eap: Failed continuing EAP TLS (13) session.  EAP sub-module failed"
			]
		},
		"session": {}
	}`)
	if err != nil {
		t.Fatal(err)
	}
	if !ok {
		t.Fatal("expected parse ok")
	}

	body, mapped, err := MapPostAuth(entry, "task")
	if err != nil {
		t.Fatal(err)
	}
	if !mapped {
		t.Fatal("expected ok")
	}

	assertEq(t, body["authentication_result"], "Access-Reject")
	assertEq(t, body["cert_name"], "GovWifi Leaf 1")
	assertEq(t, body["cert_serial"], "abc123")
	assertEq(t, body["cert_subject"], "/CN=Leaf")
	assertEq(t, body["cert_issuer"], "/CN=Intermediate")
	assertEq(t, body["authentication_reply"],
		"eap_tls: (TLS) OpenSSL says error 10 : certificate has expired; eap: Failed continuing EAP TLS (13) session.  EAP sub-module failed")
}

func TestMapPostAuthFallsBackToTLSCert(t *testing.T) {
	entry, ok, err := parser.ParseLine(`1 post-auth: {
		"result": "Authentication Failed",
		"mac": "02-00-00-00-00-01",
		"called_station_id": "",
		"site_ip_address": "1.2.3.4",
		"request": {
			"User-Name": "user@expired.org",
			"EAP-Type": "TLS",
			"TLS-Cert-Common-Name": "GovWifi Intermediate Expired CA",
			"TLS-Cert-Serial": "ca-serial",
			"TLS-Cert-Subject": "\\/CN=Intermediate Expired",
			"TLS-Cert-Issuer": "\\/CN=Root",
			"TLS-Cert-Valid-Since": "2021-01-01T23:59:59Z",
			"TLS-Cert-Expiration": "2025-11-02T23:59:59Z",
			"Module-Failure-Message": ["eap_tls: certificate has expired"]
		},
		"session": {}
	}`)
	if err != nil {
		t.Fatal(err)
	}
	if !ok {
		t.Fatal("expected parse ok")
	}

	body, mapped, err := MapPostAuth(entry, "")
	if err != nil {
		t.Fatal(err)
	}
	if !mapped {
		t.Fatal("expected ok")
	}

	assertEq(t, body["cert_name"], "GovWifi Intermediate Expired CA")
	assertEq(t, body["cert_serial"], "ca-serial")
	assertEq(t, body["cert_subject"], "/CN=Intermediate Expired")
	assertEq(t, body["cert_issuer"], "/CN=Root")
	assertEq(t, body["cert_valid_since"], "2021-01-01T23:59:59Z")
	assertEq(t, body["cert_expiration"], "2025-11-02T23:59:59Z")
	assertEq(t, body["authentication_reply"], "eap_tls: certificate has expired")
}

func TestMapPostAuthSampleLog(t *testing.T) {
	path := filepath.Join("..", "parser", "testdata", "sample.log")
	f, err := os.Open(path)
	if err != nil {
		t.Skip(err)
	}
	defer f.Close()

	entries, err := parser.ParseReader(f, false)
	if err != nil {
		t.Fatal(err)
	}

	if len(entries) == 0 {
		t.Fatal("no entries")
	}

	mapped := 0
	for _, e := range entries {
		body, ok, err := MapPostAuth(e, "sample-task")
		if err != nil {
			t.Fatalf("MapPostAuth: %v", err)
		}

		if !ok {
			continue
		}

		mapped++
		if body["authentication_result"] != "Access-Accept" && body["authentication_result"] != "Access-Reject" {
			t.Fatalf("bad authentication_result: %#v", body["authentication_result"])
		}

		if _, has := body["request"]; has {
			t.Fatal("nested request in body")
		}

		if _, has := body["session"]; has {
			t.Fatal("nested session in body")
		}

		if body["task_id"] != "sample-task" {
			t.Fatalf("task_id: %#v", body["task_id"])
		}
	}

	if mapped == 0 {
		t.Fatal("expected mapped post-auth entries")
	}
}

func assertEq(t *testing.T, got, want any) {
	t.Helper()

	if got != want {
		t.Fatalf("got %#v want %#v", got, want)
	}
}
