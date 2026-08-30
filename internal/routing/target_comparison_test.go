package routing

import (
	"encoding/json"
	"strings"
	"testing"
	"time"
)

func TestTargetVerificationTransportModeValidation(t *testing.T) {
	for _, tc := range []struct {
		name           string
		protocol       TargetProtocol
		mode           string
		http, accepted bool
	}{
		{"legacy TLS", TargetTCP, "", false, true},
		{"legacy HTTP", TargetTCP, "", true, true},
		{"UDP without explicit mode", TargetUDP, "", false, false},
		{"TCP with QUIC", TargetTCP, TargetVerificationQUICHandshake, false, false},
		{"QUIC handshake", TargetUDP, TargetVerificationQUICHandshake, false, true},
		{"handshake with HTTP contract", TargetUDP, TargetVerificationQUICHandshake, true, false},
		{"HTTP3 missing contract", TargetUDP, TargetVerificationHTTP3, false, false},
		{"HTTP3", TargetUDP, TargetVerificationHTTP3, true, true},
		{"unrecognized mode", TargetUDP, "tls", false, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			req := TargetVerificationRequest{Target: comparisonFixture().Target, Paths: []string{"DIRECT"}, Timeout: time.Second, Mode: tc.mode}
			req.Target.Protocol = tc.protocol
			if tc.http {
				req.HTTP = &TargetVerificationHTTPContract{Path: "/verify", StatusCode: 200, BodySHA256: strings.Repeat("a", 64), BodyLimit: 32}
				req.HTTP.ID = TargetVerificationContractID(req.Target, *req.HTTP)
			}
			if err := ValidateTargetVerificationRequest(req); (err == nil) != tc.accepted {
				t.Fatalf("transport validation returned %v, accepted=%t", err, tc.accepted)
			}
		})
	}
}

func comparisonFixture() FixedAddressComparison {
	target := TargetIdentity{Kind: TargetDomain, Value: "example.com", Port: 443, Protocol: TargetTCP, Family: TargetFamilyAny}
	return FixedAddressComparison{VerificationID: "verify:one", SnapshotIdentitySHA256: "sha256:" + strings.Repeat("2", 64), SnapshotGeneration: 1,
		DNSCapture: TargetComparisonDNSCapture{CaptureID: strings.Repeat("3", 32), OwnerEpoch: "rm1:" + strings.Repeat("4", 32) + ":1", ArtifactSHA256: "sha256:" + strings.Repeat("5", 64),
			AndroidNetworkGeneration: 1, NetworkGeneration: 2, DNSEpoch: 3, NetworkContextID: "dns-network-v1:1:2", DNSContextID: "dns-network-v1:1:2:dns:3"},
		Rule:   TemporaryTargetRuleBinding{RuleIndexKnown: true, OriginalPath: BoundPathRef{Type: PathTypeProxyGroup, Name: "AUTO"}},
		Target: target, DestinationIP: "8.8.8.8", SelectedPath: BoundPathRef{Type: PathTypeDirect},
		Original:        TargetVerificationResult{Path: "AUTO", Target: target, ContextValid: true, Layers: []TargetVerificationLayer{{Name: "adapter", Outcome: "failed", Failure: "transport_failed"}}},
		Selected:        TargetVerificationResult{Path: "DIRECT", Target: target, ContextValid: true, Layers: []TargetVerificationLayer{comparisonSuccessfulLayer(0), comparisonSuccessfulLayer(1)}, CertificateSHA256: strings.Repeat("6", 64)},
		StartedAtUnixMS: 1000, VerifiedAtUnixMS: 1001, ValidUntilUnixMS: 11000}
}

func TestFixedComparisonRequiresOriginalFailureAndCompletedRequestedLayer(t *testing.T) {
	for _, mode := range []string{"tls", "http"} {
		t.Run(mode, func(t *testing.T) {
			v := comparisonFixture()
			if mode == "http" {
				v.HTTP = &TargetVerificationHTTPContract{Path: "/check", StatusCode: 200, BodySHA256: targetVerificationHash([]byte("body")), BodyLimit: 4}
				v.HTTP.ID = TargetVerificationContractID(v.Target, *v.HTTP)
				v.Selected.Layers = append(v.Selected.Layers, comparisonSuccessfulLayer(2))
				v.Selected.HTTPContractID = v.HTTP.ID
				v.Selected.HTTPStatus = 200
				v.Selected.BodyComplete = true
				v.Selected.BodyBytes = 4
				v.Selected.BodySHA256 = v.HTTP.BodySHA256
			}
			v.IdentitySHA256, _ = FixedAddressComparisonIdentity(v)
			if err := ValidateFixedAddressComparison(v); err != nil {
				t.Fatal(err)
			}
			for _, name := range []string{"ip", "target", "same_path", "context", "clock", "expiry", "too_long", "counter", "unknown", "false_failure", "missing_tls", "false_tls", "certificate", "hash", "http_partial", "http_changed"} {
				t.Run(name, func(t *testing.T) {
					raw, _ := json.Marshal(v)
					var bad FixedAddressComparison
					_ = json.Unmarshal(raw, &bad)
					switch name {
					case "ip":
						bad.DestinationIP = "198.18.0.1"
					case "target":
						bad.Selected.Target.Value = "shared-ip.example"
					case "same_path":
						bad.SelectedPath = bad.Rule.OriginalPath
						bad.Selected.Path = bad.Original.Path
					case "context":
						bad.Selected.ContextValid = false
					case "clock":
						bad.StartedAtUnixMS = bad.VerifiedAtUnixMS + 1
					case "expiry":
						bad.ValidUntilUnixMS = bad.VerifiedAtUnixMS
					case "too_long":
						bad.ValidUntilUnixMS = bad.VerifiedAtUnixMS + 120_001
					case "counter":
						bad.Selected.ReadBytes = TargetVerificationMaxReadBytes + 1
					case "unknown":
						bad.Original.Layers[0] = TargetVerificationLayer{"check", "unknown", "timeout"}
					case "false_failure":
						bad.Original.Layers[0] = TargetVerificationLayer{"adapter", "failed", "canceled"}
					case "missing_tls":
						bad.Selected.Layers = bad.Selected.Layers[:1]
					case "false_tls":
						bad.Selected.Layers[1].Failure = "certificate_invalid"
					case "certificate":
						bad.Selected.CertificateSHA256 = ""
					case "http_partial":
						if mode == "tls" {
							bad.Selected.HTTPStatus = 200
						} else {
							bad.Selected.BodyComplete = false
						}
					case "http_changed":
						if mode == "tls" {
							bad.Selected.BodyBytes = 1
						} else {
							bad.HTTP.Path = "/different"
						}
					}
					bad.IdentitySHA256, _ = FixedAddressComparisonIdentity(bad)
					if name == "hash" {
						bad.IdentitySHA256 = "sha256:" + strings.Repeat("7", 64)
					}
					if ValidateFixedAddressComparison(bad) == nil {
						t.Fatal("incomplete comparison accepted")
					}
				})
			}
		})
	}
}
