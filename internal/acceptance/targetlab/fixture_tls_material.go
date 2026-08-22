package targetlab

import (
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/tls"
	"crypto/x509"
	"encoding/pem"
	"errors"
	"sort"
	"strings"
)

// Both fixture contracts retain the original Stable validator's complete
// material/host checks. Address, port and namespace policy stays with each plan.
type fixtureTLSMaterial struct {
	PairID, CAPEM, CertificatePEM, PrivateKeyPEM, CASHA256, LeafSHA256 string
}

func validateFixtureTLSMaterial(material fixtureTLSMaterial, physicalDownloadHosts ...string) (tls.Certificate, error) {
	fail := func() (tls.Certificate, error) {
		return tls.Certificate{}, errors.New("fixture TLS material or exact host identity changed")
	}
	cert, err := tls.X509KeyPair([]byte(material.CertificatePEM), []byte(material.PrivateKeyPEM))
	if err != nil || len(cert.Certificate) != 1 {
		return fail()
	}
	leaf, err := x509.ParseCertificate(cert.Certificate[0])
	if err != nil {
		return fail()
	}
	block, rest := pem.Decode([]byte(material.CAPEM))
	if block == nil || block.Type != "CERTIFICATE" || len(strings.TrimSpace(string(rest))) != 0 {
		return fail()
	}
	ca, err := x509.ParseCertificate(block.Bytes)
	if err != nil || !ca.IsCA {
		return fail()
	}
	key, keyOK := cert.PrivateKey.(*ecdsa.PrivateKey)
	caKey, caKeyOK := ca.PublicKey.(*ecdsa.PublicKey)
	if !keyOK || key.Curve != elliptic.P256() || !caKeyOK || caKey.Curve != elliptic.P256() ||
		ca.CheckSignatureFrom(ca) != nil || leaf.IsCA || len(leaf.IPAddresses) != 0 || len(leaf.EmailAddresses) != 0 || len(leaf.URIs) != 0 {
		return fail()
	}
	roots := x509.NewCertPool()
	roots.AddCert(ca)
	wanted, actual := append(stablePairHosts(material.PairID), physicalDownloadHosts...), append([]string(nil), leaf.DNSNames...)
	sort.Strings(wanted)
	sort.Strings(actual)
	if len(wanted) != len(actual) {
		return fail()
	}
	for i, hostname := range wanted {
		if hostname != actual[i] {
			return fail()
		}
		if _, err := leaf.Verify(x509.VerifyOptions{Roots: roots, DNSName: hostname}); err != nil {
			return fail()
		}
	}
	if hash(ca.Raw) != material.CASHA256 || hash(leaf.Raw) != material.LeafSHA256 {
		return fail()
	}
	// Native/client listeners all present this same exact leaf/CA chain.
	cert.Certificate = append(cert.Certificate, ca.Raw)
	return cert, nil
}
