package mailer

import (
	"bytes"
	"crypto/x509"
	"encoding/pem"
	"errors"
)

// MailpitTrust accepts just the configured leaf certificate. Client connections
// still perform hostname and validity checks, with no system root fallback.
func MailpitTrust(certificate, host string) (*x509.CertPool, error) {
	block, rest := pem.Decode([]byte(certificate))
	if block == nil || block.Type != "CERTIFICATE" || len(bytes.TrimSpace(rest)) != 0 {
		return nil, errors.New("expected one Mailpit server certificate")
	}
	cert, err := x509.ParseCertificate(block.Bytes)
	if err != nil || cert.IsCA || cert.VerifyHostname(host) != nil {
		return nil, errors.New("Mailpit certificate must match the configured IP")
	}
	roots := x509.NewCertPool()
	roots.AddCert(cert)

	return roots, nil
}
