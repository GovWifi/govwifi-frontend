package parser

// Request is the nested "request" object in a govlogger post-auth payload.
// Field names match FreeRADIUS attribute names in the JSON.
type Request struct {
	UserName          string `json:"User-Name,omitempty"`
	CallingStationID  string `json:"Calling-Station-Id,omitempty"`
	CalledStationID   string `json:"Called-Station-Id,omitempty"`
	NASIPAddress      string `json:"NAS-IP-Address,omitempty"`
	NASPortType       string `json:"NAS-Port-Type,omitempty"`
	ServiceType       string `json:"Service-Type,omitempty"`
	ConnectInfo       string `json:"Connect-Info,omitempty"`
	State             string `json:"State,omitempty"`
	EAPType           string `json:"EAP-Type,omitempty"`
	FramedMTU         int    `json:"Framed-MTU,omitempty"`
	GovWifiAuthResult string `json:"GovWifi-Auth-Result,omitempty"`
	ReplyMessage      string `json:"Reply-Message,omitempty"`

	ModuleFailureMessage StringList `json:"Module-Failure-Message,omitempty"`

	TLSCertSerial     string   `json:"TLS-Cert-Serial,omitempty"`
	TLSCertExpiration ASN1Time `json:"TLS-Cert-Expiration,omitempty"`
	TLSCertValidSince ASN1Time `json:"TLS-Cert-Valid-Since,omitempty"`
	TLSCertSubject    string   `json:"TLS-Cert-Subject,omitempty"`
	TLSCertIssuer     string   `json:"TLS-Cert-Issuer,omitempty"`
	TLSCertCommonName string   `json:"TLS-Cert-Common-Name,omitempty"`

	TLSClientCertSerial                    string   `json:"TLS-Client-Cert-Serial,omitempty"`
	TLSClientCertExpiration                ASN1Time `json:"TLS-Client-Cert-Expiration,omitempty"`
	TLSClientCertValidSince                ASN1Time `json:"TLS-Client-Cert-Valid-Since,omitempty"`
	TLSClientCertSubject                   string   `json:"TLS-Client-Cert-Subject,omitempty"`
	TLSClientCertIssuer                    string   `json:"TLS-Client-Cert-Issuer,omitempty"`
	TLSClientCertCommonName                string   `json:"TLS-Client-Cert-Common-Name,omitempty"`
	TLSClientCertX509v3ExtendedKeyUsage    string   `json:"TLS-Client-Cert-X509v3-Extended-Key-Usage,omitempty"`
	TLSClientCertX509v3BasicConstraints    string   `json:"TLS-Client-Cert-X509v3-Basic-Constraints,omitempty"`
	TLSClientCertX509v3AuthorityKeyID      string   `json:"TLS-Client-Cert-X509v3-Authority-Key-Identifier,omitempty"`
	TLSClientCertX509v3ExtendedKeyUsageOID string   `json:"TLS-Client-Cert-X509v3-Extended-Key-Usage-OID,omitempty"`
}

// Session is the nested "session" object in a govlogger post-auth payload.
type Session struct {
	FramedMTU             int        `json:"Framed-MTU,omitempty"`
	TLSSessionCipherSuite string     `json:"TLS-Session-Cipher-Suite,omitempty"`
	TLSSessionVersion     string     `json:"TLS-Session-Version,omitempty"`
	TLSSessionInformation StringList `json:"TLS-Session-Information,omitempty"`
}
