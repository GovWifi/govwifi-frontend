package parser

import (
	"encoding/json"
	"testing"
	"time"
)

func TestPayloadUnmarshalJSON(t *testing.T) {
	raw := []byte(`{
		"result": "Authentication Successful",
		"mac": "02-00-00-00-00-01",
		"called_station_id": "ap-1",
		"site_ip_address": "172.23.0.13",
		"request": {
			"User-Name": "user@valid.org",
			"EAP-Type": "TLS",
			"Framed-MTU": 1400
		},
		"session": {
			"Framed-MTU": 994,
			"TLS-Session-Cipher-Suite": "ECDHE-RSA-AES256-GCM-SHA384"
		}
	}`)

	var p Payload
	if err := json.Unmarshal(raw, &p); err != nil {
		t.Fatalf("Unmarshal: %v", err)
	}

	if p.Result != "Authentication Successful" {
		t.Fatalf("result=%q", p.Result)
	}

	if p.Mac != "02-00-00-00-00-01" {
		t.Fatalf("mac=%q", p.Mac)
	}

	if p.CalledStationID != "ap-1" {
		t.Fatalf("called_station_id=%q", p.CalledStationID)
	}

	if p.SiteIPAddress != "172.23.0.13" {
		t.Fatalf("site_ip_address=%q", p.SiteIPAddress)
	}

	if p.Request.UserName != "user@valid.org" {
		t.Fatalf("User-Name=%q", p.Request.UserName)
	}

	if p.Request.EAPType != "TLS" {
		t.Fatalf("EAP-Type=%q", p.Request.EAPType)
	}

	if p.Request.FramedMTU != 1400 {
		t.Fatalf("request Framed-MTU=%d", p.Request.FramedMTU)
	}

	if p.Session.TLSSessionCipherSuite != "ECDHE-RSA-AES256-GCM-SHA384" {
		t.Fatalf("cipher=%q", p.Session.TLSSessionCipherSuite)
	}

	if p.Session.FramedMTU != 994 {
		t.Fatalf("session Framed-MTU=%d", p.Session.FramedMTU)
	}
}

func TestPayloadUnmarshalJSONRejectsNonObjectRequest(t *testing.T) {
	raw := []byte(`{"result":"ok","request":[],"session":{}}`)

	var p Payload
	if err := json.Unmarshal(raw, &p); err == nil {
		t.Fatal("expected error for array request")
	}
}

func TestPayloadUnmarshalJSONMissingRequestSession(t *testing.T) {
	raw := []byte(`{"result":"Authentication Failed","mac":"aa"}`)

	var p Payload
	if err := json.Unmarshal(raw, &p); err != nil {
		t.Fatalf("Unmarshal: %v", err)
	}

	if p.Request.UserName != "" || p.Session.FramedMTU != 0 {
		t.Fatalf("expected zero request/session, got %+v %+v", p.Request, p.Session)
	}
}

func TestPayloadMarshalJSONFlattensRequestAndSession(t *testing.T) {
	original := Payload{
		Result:          "Authentication Successful",
		Mac:             "02-00-00-00-00-01",
		CalledStationID: "ap-1",
		SiteIPAddress:   "172.23.0.13",
		Request: Request{
			UserName:  "user@valid.org",
			EAPType:   "TLS",
			FramedMTU: 1400,
		},
		Session: Session{
			FramedMTU:             994,
			TLSSessionCipherSuite: "ECDHE-RSA-AES256-GCM-SHA384",
		},
	}

	encoded, err := json.Marshal(original)
	if err != nil {
		t.Fatalf("Marshal: %v", err)
	}

	var flat map[string]any
	if err := json.Unmarshal(encoded, &flat); err != nil {
		t.Fatalf("Unmarshal flat: %v", err)
	}

	if _, has := flat["request"]; has {
		t.Fatal("request must not be nested")
	}

	if _, has := flat["session"]; has {
		t.Fatal("session must not be nested")
	}

	if flat["result"] != "Authentication Successful" {
		t.Fatalf("result=%#v", flat["result"])
	}

	if flat["mac"] != "02-00-00-00-00-01" {
		t.Fatalf("mac=%#v", flat["mac"])
	}

	if flat["User-Name"] != "user@valid.org" {
		t.Fatalf("User-Name=%#v", flat["User-Name"])
	}

	if flat["TLS-Session-Cipher-Suite"] != "ECDHE-RSA-AES256-GCM-SHA384" {
		t.Fatalf("cipher=%#v", flat["TLS-Session-Cipher-Suite"])
	}

	switch v := flat["Framed-MTU"].(type) {
	case float64:
		if v != 994 {
			t.Fatalf("Framed-MTU=%v want 994", v)
		}
	default:
		t.Fatalf("Framed-MTU type=%T value=%#v", flat["Framed-MTU"], flat["Framed-MTU"])
	}
}

func TestPayloadMarshalJSONNilMapsOmitNestedObjects(t *testing.T) {
	encoded, err := json.Marshal(Payload{Result: "ok"})
	if err != nil {
		t.Fatal(err)
	}

	var asMap map[string]any
	if err := json.Unmarshal(encoded, &asMap); err != nil {
		t.Fatal(err)
	}

	if _, has := asMap["request"]; has {
		t.Fatalf("request should be omitted when flattened empty, got %#v", asMap["request"])
	}

	if _, has := asMap["session"]; has {
		t.Fatalf("session should be omitted when flattened empty, got %#v", asMap["session"])
	}

	if asMap["result"] != "ok" {
		t.Fatalf("result=%#v", asMap["result"])
	}
}

func TestPayloadConvertsCertDates(t *testing.T) {
	raw := []byte(`{
		"result": "Authentication Successful",
		"mac": "02-00-00-00-00-01",
		"called_station_id": "",
		"site_ip_address": "172.23.0.13",
		"request": {
			"User-Name": "user@valid.org",
			"TLS-Cert-Expiration": "311021225959Z",
			"TLS-Cert-Valid-Since": "201021225959Z",
			"TLS-Client-Cert-Expiration": "271021225959Z",
			"TLS-Client-Cert-Valid-Since": "201021225959Z"
		},
		"session": {}
	}`)

	var p Payload
	if err := json.Unmarshal(raw, &p); err != nil {
		t.Fatalf("Unmarshal: %v", err)
	}

	cases := []struct {
		got  ASN1Time
		want time.Time
		name string
	}{
		{p.Request.TLSCertExpiration, time.Date(2031, 10, 21, 22, 59, 59, 0, time.UTC), "TLS-Cert-Expiration"},
		{p.Request.TLSCertValidSince, time.Date(2020, 10, 21, 22, 59, 59, 0, time.UTC), "TLS-Cert-Valid-Since"},
		{p.Request.TLSClientCertExpiration, time.Date(2027, 10, 21, 22, 59, 59, 0, time.UTC), "TLS-Client-Cert-Expiration"},
		{p.Request.TLSClientCertValidSince, time.Date(2020, 10, 21, 22, 59, 59, 0, time.UTC), "TLS-Client-Cert-Valid-Since"},
	}

	for _, c := range cases {
		if !c.got.Time().Equal(c.want) {
			t.Fatalf("%s: got %s want %s", c.name, c.got.Time(), c.want)
		}
	}

	encoded, err := json.Marshal(p)
	if err != nil {
		t.Fatal(err)
	}

	var flat map[string]any
	if err := json.Unmarshal(encoded, &flat); err != nil {
		t.Fatal(err)
	}

	if flat["TLS-Client-Cert-Expiration"] != "2027-10-21T22:59:59Z" {
		t.Fatalf("marshaled expiration=%#v", flat["TLS-Client-Cert-Expiration"])
	}
}

func TestStringListUnmarshal(t *testing.T) {
	var fromArray StringList
	if err := json.Unmarshal([]byte(`["a","b"]`), &fromArray); err != nil {
		t.Fatal(err)
	}

	if len(fromArray) != 2 || fromArray[0] != "a" {
		t.Fatalf("got %#v", fromArray)
	}

	var fromString StringList
	if err := json.Unmarshal([]byte(`"only"`), &fromString); err != nil {
		t.Fatal(err)
	}

	if len(fromString) != 1 || fromString[0] != "only" {
		t.Fatalf("got %#v", fromString)
	}
}
