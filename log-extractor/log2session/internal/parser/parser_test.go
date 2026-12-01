package parser

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestParseLine(t *testing.T) {
	line := `1792588083.105064 post-auth: { "result": "Authentication Successful", "mac": "02-00-00-00-00-01", "called_station_id": "", "site_ip_address": "172.23.0.13", "request" : {"User-Name":"user@valid.org","NAS-IP-Address":"127.0.0.1","Calling-Station-Id":"02-00-00-00-00-01","Framed-MTU":1400,"NAS-Port-Type":"Wireless-802.11","Service-Type":"Framed-User","Connect-Info":"CONNECT 11Mbps 802.11b","State":"0xac5c278fab652a7d2fcf8042a5be3877","EAP-Type":"TLS","TLS-Cert-Serial":"6f3e33e6194a4cdf5f0d4f0ccdbda480","TLS-Cert-Expiration":"311021225959Z","TLS-Cert-Valid-Since":"201021225959Z","TLS-Cert-Subject":"\\\/C=GB\\\/O=GovWifi\\\/CN=GovWifi Intermediate CA","TLS-Cert-Issuer":"\\\/C=GB\\\/O=GovWifi\\\/CN=GovWifi Root CA","TLS-Cert-Common-Name":"GovWifi Intermediate CA","TLS-Client-Cert-Serial":"97650c28b3e0db181d99cb4c0529b310","TLS-Client-Cert-Expiration":"271021225959Z","TLS-Client-Cert-Valid-Since":"201021225959Z","TLS-Client-Cert-Subject":"\\\/C=GB\\\/O=GovWifi\\\/CN=GovWifi Leaf 1","TLS-Client-Cert-Issuer":"\\\/C=GB\\\/O=GovWifi\\\/CN=GovWifi Intermediate CA","TLS-Client-Cert-Common-Name":"GovWifi Leaf 1","TLS-Client-Cert-X509v3-Extended-Key-Usage":"TLS Web Client Authentication","TLS-Client-Cert-X509v3-Basic-Constraints":"CA:FALSE","TLS-Client-Cert-X509v3-Authority-Key-Identifier":"71:D4:6B:AF:72:E4:B7:AF:E8:D2:EE:76:A7:D8:06:BC:59:49:11:91","TLS-Client-Cert-X509v3-Extended-Key-Usage-OID":"1.3.6.1.5.5.7.3.2","GovWifi-Auth-Result":"Authentication Successful"}, "session" : {"Framed-MTU":994,"TLS-Session-Information":["(TLS) recv TLS 1.3 Handshake, ClientHello","(TLS) send TLS 1.2 Handshake, ServerHello","(TLS) send TLS 1.2 Handshake, Certificate","(TLS) send TLS 1.2 Handshake, ServerKeyExchange","(TLS) send TLS 1.2 Handshake, CertificateRequest","(TLS) send TLS 1.2 Handshake, ServerHelloDone","(TLS) recv TLS 1.2 Handshake, Certificate","(TLS) recv TLS 1.2 Handshake, ClientKeyExchange","(TLS) recv TLS 1.2 Handshake, CertificateVerify","(TLS) recv TLS 1.2 Handshake, Finished","(TLS) send TLS 1.2 ChangeCipherSpec","(TLS) send TLS 1.2 Handshake, Finished"],"TLS-Session-Cipher-Suite":"ECDHE-RSA-AES256-GCM-SHA384","TLS-Session-Version":"TLS 1.2"} }`
	entry, ok, err := ParseLine(line)
	if err != nil {
		t.Fatalf("ParseLine: %v", err)
	}

	if !ok {
		t.Fatal("expected ok")
	}

	wantTS := time.Unix(1792588083, 105064000).UTC()
	if !entry.Timestamp.Equal(wantTS) {
		t.Fatalf("timestamp: got %s want %s", entry.Timestamp, wantTS)
	}

	if entry.Event != "post-auth" {
		t.Fatalf("event: got %q", entry.Event)
	}

	if entry.Payload.Result != "Authentication Successful" {
		t.Fatalf("result: got %#v", entry.Payload.Result)
	}

	if entry.Payload.Mac != "02-00-00-00-00-01" {
		t.Fatalf("mac: got %#v", entry.Payload.Mac)
	}

	if entry.Payload.Request.UserName != "u" {
		t.Fatalf("User-Name: got %#v", entry.Payload.Request.UserName)
	}
}

func TestParseLineSkipMarkers(t *testing.T) {
	cases := []string{
		"",
		"   ",
		"GovLogger closing, use_count: 0",
		"GovLogger closing rotated file, use_count: 1",
	}
	for _, c := range cases {
		_, ok, err := ParseLine(c)
		if err != nil {
			t.Fatalf("ParseLine(%q): %v", c, err)
		}

		if ok {
			t.Fatalf("ParseLine(%q): expected skip", c)
		}
	}
}

func TestParseLineInvalid(t *testing.T) {
	_, _, err := ParseLine("not-a-govlogger-line")
	if err == nil {
		t.Fatal("expected error")
	}
}

func TestParseReaderFixture(t *testing.T) {
	candidates := []string{
		filepath.Join("testdata", "sample.log"),
		filepath.Join("..", "..", "..", "..", "govwifi.log"),
	}
	var path string
	for _, c := range candidates {
		if _, err := os.Stat(c); err == nil {
			path = c
			break
		}
	}

	if path == "" {
		t.Skip("no sample log available")
	}

	f, err := os.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()

	entries, err := ParseReader(f, false)
	if err != nil {
		t.Fatalf("ParseReader: %v", err)
	}

	if len(entries) == 0 {
		t.Fatal("expected entries")
	}

	for i, e := range entries {
		if e.Event == "" || e.Timestamp.IsZero() {
			t.Fatalf("entry %d missing fields: %+v", i, e)
		}

		if e.Payload.Request.UserName == "" && e.Payload.Request.EAPType == "" {
			// Some reject paths still have User-Name; at least one identifying field should exist.
			t.Fatalf("entry %d empty request: %+v", i, e.Payload.Request)
		}

		if !e.Payload.Request.TLSClientCertExpiration.IsZero() {
			if e.Payload.Request.TLSClientCertExpiration.Time().Year() < 2000 {
				t.Fatalf("entry %d bad TLS-Client-Cert-Expiration: %s", i, e.Payload.Request.TLSClientCertExpiration.Time())
			}
		}

		body, err := e.MarshalMessage()
		if err != nil {
			t.Fatalf("MarshalMessage: %v", err)
		}

		if !json.Valid(body) {
			t.Fatalf("message body invalid: %s", body)
		}

		if strings.Contains(string(body), "\n") {
			t.Fatalf("message body should be single line")
		}
	}
}

func TestParseReaderSkipInvalid(t *testing.T) {
	r := strings.NewReader("bad line\n1792588083.105064 post-auth: {\"result\":\"ok\",\"request\":{},\"session\":{}}\n")
	entries, err := ParseReader(r, true)
	if err != nil {
		t.Fatal(err)
	}

	if len(entries) != 1 {
		t.Fatalf("got %d entries", len(entries))
	}
}
