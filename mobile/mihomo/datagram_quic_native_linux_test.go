//go:build linux && netpilot_datagram_lab && netpilot_historical_datagram_lab

package mihomo

import (
	"bytes"
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/sha256"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/json"
	"fmt"
	"io"
	"math/big"
	"net"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	http "github.com/metacubex/http"
	quic "github.com/metacubex/quic-go"
	"github.com/metacubex/quic-go/http3"
	tls "github.com/metacubex/tls"
	contractv1 "github.com/seanbao/netpilot/internal/contract/gen/netpilot/v1"
)

func runDatagramQUICProof(t *testing.T, l *datagramNativeLab) {
	t.Helper()
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	template := &x509.Certificate{SerialNumber: big.NewInt(1), Subject: pkix.Name{CommonName: "quic.example"}, DNSNames: []string{"quic.example"}, NotBefore: time.Now().Add(-time.Minute), NotAfter: time.Now().Add(time.Hour), KeyUsage: x509.KeyUsageDigitalSignature, ExtKeyUsage: []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth}, BasicConstraintsValid: true}
	der, err := x509.CreateCertificate(rand.Reader, template, template, &key.PublicKey, key)
	if err != nil {
		t.Fatal(err)
	}
	cert, err := x509.ParseCertificate(der)
	if err != nil {
		t.Fatal(err)
	}
	roots := x509.NewCertPool()
	roots.AddCert(cert)
	packet, err := net.ListenPacket("udp4", "198.51.100.10:0")
	if err != nil {
		t.Fatal(err)
	}
	body := bytes.Repeat([]byte("complete HTTP/3 content through the actual native UDP path\n"), 8192)
	var requests atomic.Int32
	serverIDs := make(chan string, 2)
	server := &http3.Server{TLSConfig: &tls.Config{Certificates: []tls.Certificate{{Certificate: [][]byte{der}, PrivateKey: key}}, MinVersion: tls.VersionTLS13}, Handler: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		requests.Add(1)
		if r.ProtoMajor != 3 || r.TLS == nil || r.TLS.ServerName != "quic.example" || r.URL.Path != "/complete" || r.Method != http.MethodGet || r.Header.Get("Cookie") != "" || r.Header.Get("Authorization") != "" {
			t.Error("unexpected HTTP/3 request identity")
		}
		id := r.Header.Get("X-Lab-Request")
		serverIDs <- id
		w.Header().Set("X-Lab-Request", id)
		_, _ = w.Write(body)
	})}
	done := make(chan error, 1)
	go func() { done <- server.Serve(packet) }()
	t.Cleanup(func() { _ = server.Close(); _ = packet.Close(); <-done })
	front := datagramIngress(t, "quic.example", packet.LocalAddr().(*net.UDPAddr).AddrPort())
	transport := &http3.Transport{TLSClientConfig: &tls.Config{RootCAs: roots, MinVersion: tls.VersionTLS13}, Dial: func(ctx context.Context, _ string, cfg *tls.Config, qcfg *quic.Config) (*quic.Conn, error) {
		return quic.DialAddr(ctx, front.LocalAddr().String(), cfg, qcfg)
	}}
	t.Cleanup(func() { _ = transport.Close() })
	client := &http.Client{Transport: transport, Timeout: 5 * time.Second}
	var receipts []map[string]any
	for i, id := range []string{"quic-cold-complete", "quic-held-complete"} {
		req, err := http.NewRequest(http.MethodGet, "https://quic.example/complete", nil)
		if err != nil {
			t.Fatal(err)
		}
		req.Header.Set("X-Lab-Request", id)
		response, err := client.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		got, err := io.ReadAll(io.LimitReader(response.Body, int64(len(body)+1)))
		_ = response.Body.Close()
		if err != nil || response.StatusCode != http.StatusOK || response.ProtoMajor != 3 || response.TLS == nil || !response.TLS.HandshakeComplete || len(response.TLS.VerifiedChains) == 0 || !bytes.Equal(got, body) || response.Header.Get("X-Lab-Request") != id || <-serverIDs != id {
			t.Fatalf("complete authenticated HTTP/3 response missing: %v", err)
		}
		receipts = append(receipts, map[string]any{"id": id, "protocol": response.Proto, "bytes": len(got), "sha256": fmt.Sprintf("%x", sha256.Sum256(got)), "certificate_sha256": fmt.Sprintf("%x", sha256.Sum256(response.TLS.PeerCertificates[0].Raw)), "verified_tls": true})
		if i == 0 {
			result := l.pump(t)
			if result.AcceptedCount != 1 {
				t.Fatalf("QUIC association did not yield exactly one UDP sample: %v", result)
			}
			l.build(t) // Re-publish a hot plan while the QUIC connection remains open.
		} else {
			raw, err := ReadRouteAttemptObservationsJSON(128)
			if err != nil {
				t.Fatal(err)
			}
			var batch routeAttemptBatch
			if err := json.Unmarshal([]byte(raw), &batch); err != nil {
				t.Fatal(err)
			}
			if len(batch.Entries) != 0 {
				t.Fatalf("held QUIC connection created another association/sample: %s", raw)
			}
		}
	}
	if requests.Load() != 2 {
		t.Fatal("HTTP/3 business requests were duplicated", requests.Load())
	}
	// Same reachable server and trusted root, but a different requested name.
	// Its successful UDP exchange must not become a TLS or HTTP success.
	badFront := datagramIngress(t, "quic-invalid.example", packet.LocalAddr().(*net.UDPAddr).AddrPort())
	badTransport := &http3.Transport{TLSClientConfig: &tls.Config{RootCAs: roots, MinVersion: tls.VersionTLS13}, Dial: func(ctx context.Context, _ string, cfg *tls.Config, qcfg *quic.Config) (*quic.Conn, error) {
		return quic.DialAddr(ctx, badFront.LocalAddr().String(), cfg, qcfg)
	}}
	t.Cleanup(func() { _ = badTransport.Close() })
	badClient := &http.Client{Transport: badTransport, Timeout: 5 * time.Second}
	response, err := badClient.Get("https://quic-invalid.example/complete")
	if response != nil {
		_ = response.Body.Close()
	}
	if err == nil || !strings.Contains(err.Error(), "certificate") || !strings.Contains(err.Error(), "quic-invalid.example") || requests.Load() != 2 {
		t.Fatalf("certificate negative control did not fail before HTTP: response=%v error=%v requests=%d", response, err, requests.Load())
	}
	negativeError := err.Error()
	result := l.pump(t)
	if result.AcceptedCount != 1 {
		t.Fatalf("TLS failure must still retain its actual lower-layer exchange: %v", result)
	}
	for _, host := range []string{"quic.example", "quic-invalid.example"} {
		target := &contractv1.RuntimeTargetIdentity{Kind: "domain", Value: host, Port: uint32(packet.LocalAddr().(*net.UDPAddr).Port), Protocol: "udp", Family: "any"}
		page := l.execute(t, "quic-detail", &contractv1.ExecuteRequest{Operation: &contractv1.ExecuteRequest_ReadRuntimeTargetEvidence{ReadRuntimeTargetEvidence: &contractv1.ReadRuntimeTargetEvidenceRequest{Selector: &contractv1.ReadRuntimeTargetEvidenceRequest_FirstPage{FirstPage: &contractv1.RuntimeTargetEvidenceFirstPage{ProfileId: l.profile, Target: target, PageSize: 2}}}}}).GetReadRuntimeTargetEvidence()
		if len(page.Items) != 1 || page.Items[0].Detail == nil || page.Items[0].Detail.Level != "bidirectional" || page.Items[0].Detail.Observation.Outcome != "success" {
			t.Fatalf("native UDP evidence was mislabeled as QUIC/HTTP: %v", page)
		}
	}
	if dir := os.Getenv("NETPILOT_DATAGRAM_LAB_DIR"); dir != "" {
		proof, err := json.MarshalIndent(map[string]any{"complete_resources": receipts, "server_request_count": requests.Load(), "negative_tls_error": negativeError, "business_requests_replayed": false, "held_connection_survived_plan_publication": true, "core_passive_layer": "bidirectional", "scope": "isolated Linux native Core/catalog/UDP/QUIC/HTTP3; simulated ingress and TUN lifecycle, not Android VPN"}, "", "  ")
		if err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dir, "quic-proof.json"), proof, 0644); err != nil {
			t.Fatal(err)
		}
	}
	t.Log("actual HTTP/3 complete content and certificate identity verified; held QUIC association preserved; reachable certificate-mismatch negative remains UDP evidence only")
}
