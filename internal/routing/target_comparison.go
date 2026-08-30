package routing

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"net/url"
	"strings"
	"time"
)

const (
	TargetVerificationMaxReadBytes  = 128 << 10
	TargetVerificationMaxWriteBytes = 32 << 10
	TargetVerificationMaxBodyBytes  = 64 << 10
	TargetVerificationMaxPaths      = 8
	TargetVerificationMaxDuration   = 15 * time.Second
	TargetVerificationQUICHandshake = "quic_handshake"
	TargetVerificationHTTP3         = "http3"
)

var ErrInvalidTargetComparison = errors.New("invalid fixed-address comparison evidence")

// TargetVerificationRequest is a bounded value contract, without an execution
// engine. Rule repair and the explicit verifier share the same validation.
type TargetVerificationRequest struct {
	Target  TargetIdentity
	Paths   []string
	Timeout time.Duration
	HTTP    *TargetVerificationHTTPContract
	Mode    string
}

func ValidateTargetVerificationRequest(req TargetVerificationRequest) error {
	return ValidateTargetVerificationSelection(req, false)
}

// ValidateTargetVerificationSelection validates consent before any rule DNS or
// dial. Rule selection carries no caller paths; execution must later materialize
// and authorize the original path plus at most one issued alternative.
func ValidateTargetVerificationSelection(req TargetVerificationRequest, useRulePaths bool) error {
	if ValidateTargetIdentity(req.Target) != nil || req.Timeout < 100*time.Millisecond || req.Timeout > TargetVerificationMaxDuration {
		return ErrInvalidTargetComparison
	}
	switch req.Mode {
	case "":
		if req.Target.Protocol != TargetTCP {
			return ErrInvalidTargetComparison
		}
	case TargetVerificationQUICHandshake, TargetVerificationHTTP3:
		if req.Target.Protocol != TargetUDP || (req.HTTP != nil) != (req.Mode == TargetVerificationHTTP3) {
			return ErrInvalidTargetComparison
		}
	default:
		return ErrInvalidTargetComparison
	}
	if useRulePaths && len(req.Paths) != 0 || !useRulePaths && (len(req.Paths) < 1 || len(req.Paths) > TargetVerificationMaxPaths) {
		return ErrInvalidTargetComparison
	}
	seen := make(map[string]bool, len(req.Paths))
	for _, path := range req.Paths {
		if !validTargetComparisonPath(path) || seen[path] {
			return ErrInvalidTargetComparison
		}
		seen[path] = true
	}
	if req.HTTP != nil && ValidateTargetVerificationContract(req.Target, *req.HTTP) != nil {
		return ErrInvalidTargetComparison
	}
	return nil
}

// These immutable fields describe a completed check. There is no dial,
// verification engine, network lookup, persistence or grant of authority here.
type TargetVerificationHTTPContract struct {
	ID         string `json:"id"`
	Path       string `json:"path"`
	StatusCode int    `json:"status_code"`
	BodySHA256 string `json:"body_sha256"`
	BodyLimit  int64  `json:"body_limit"`
}

type TargetVerificationLayer struct {
	Name    string `json:"name"`
	Outcome string `json:"outcome"`
	Failure string `json:"failure,omitempty"`
}

type TargetVerificationResult struct {
	Path              string                    `json:"path"`
	Target            TargetIdentity            `json:"target"`
	Layers            []TargetVerificationLayer `json:"layers"`
	ContextValid      bool                      `json:"context_valid"`
	ElapsedMS         int64                     `json:"elapsed_ms"`
	ReadBytes         int64                     `json:"read_bytes"`
	WrittenBytes      int64                     `json:"written_bytes"`
	CertificateSHA256 string                    `json:"certificate_sha256,omitempty"`
	HTTPContractID    string                    `json:"http_contract_id,omitempty"`
	HTTPStatus        int                       `json:"http_status,omitempty"`
	BodyBytes         int64                     `json:"body_bytes,omitempty"`
	BodyComplete      bool                      `json:"body_complete"`
	BodySHA256        string                    `json:"body_sha256,omitempty"`
	NegotiatedALPN    string                    `json:"negotiated_alpn,omitempty"`
	QUICHandshakeMS   uint32                    `json:"quic_handshake_ms,omitempty"`
}

// The same physical capture tuple as native DNS evidence, kept as values so the
// routing model has no dependency on DNS observation or probing services.
type TargetComparisonDNSCapture struct {
	CaptureID                string `json:"capture_id,omitempty"`
	OwnerEpoch               string `json:"owner_epoch,omitempty"`
	ArtifactSHA256           string `json:"artifact_sha256,omitempty"`
	AndroidNetworkGeneration uint64 `json:"android_network_generation,omitempty"`
	NetworkGeneration        uint64 `json:"network_generation,omitempty"`
	DNSEpoch                 uint64 `json:"dns_epoch,omitempty"`
	NetworkContextID         string `json:"network_context_id,omitempty"`
	DNSContextID             string `json:"dns_context_id,omitempty"`
}

func validTargetComparisonDNSCapture(v TargetComparisonDNSCapture) bool {
	return v.CaptureID != "" && len(v.CaptureID) <= 128 && v.OwnerEpoch != "" && len(v.OwnerEpoch) <= 128 &&
		validSHA256(v.ArtifactSHA256) && v.AndroidNetworkGeneration > 0 && v.NetworkGeneration > 0 && v.DNSEpoch > 0 &&
		v.NetworkContextID != "" && len(v.NetworkContextID) <= 128 && v.DNSContextID != "" && len(v.DNSContextID) <= 128
}
func validTargetComparisonPath(path string) bool {
	return path != "" && len(path) <= 512 && path == strings.TrimSpace(path) && !strings.ContainsAny(path, "\r\n\x00")
}

func ValidateTargetVerificationContract(target TargetIdentity, c TargetVerificationHTTPContract) error {
	parsed, err := url.ParseRequestURI(c.Path)
	if err != nil || len(c.Path) > 1024 || !strings.HasPrefix(c.Path, "/") || strings.HasPrefix(c.Path, "//") || parsed.Path != c.Path || parsed.RawQuery != "" || parsed.Fragment != "" || parsed.Host != "" || parsed.User != nil || c.StatusCode < 200 || c.StatusCode > 299 || c.BodyLimit < 0 || c.BodyLimit > TargetVerificationMaxBodyBytes || !validTargetVerificationHash(c.ID) || !validTargetVerificationHash(c.BodySHA256) || c.ID != TargetVerificationContractID(target, c) {
		return ErrInvalidTargetComparison
	}
	return nil
}
func TargetVerificationContractID(target TargetIdentity, contract TargetVerificationHTTPContract) string {
	contract.ID = ""
	encoded, _ := json.Marshal(struct {
		Target   TargetIdentity
		Method   string
		Contract TargetVerificationHTTPContract
	}{target, "GET", contract})
	return targetVerificationHash(encoded)
}
func targetVerificationHash(value []byte) string {
	sum := sha256.Sum256(value)
	return hex.EncodeToString(sum[:])
}
func validTargetVerificationHash(value string) bool {
	decoded, err := hex.DecodeString(value)
	return err == nil && len(decoded) == sha256.Size && value == strings.ToLower(value)
}

const MaxComparisonBytes = 16 << 10

// FixedAddressComparison is a projection of one completed native ledger job.
// Its digest identifies content, not authority. Core must read it through the
// in-process native port and independently join the retained original attempt.
// It is never a passive observation, learned preference or DNS lease.
type FixedAddressComparison struct {
	IdentitySHA256         string                          `json:"identity_sha256"`
	VerificationID         string                          `json:"verification_id"`
	Source                 RouteCatalogSource              `json:"source"`
	CatalogIdentitySHA256  string                          `json:"catalog_identity_sha256"`
	SnapshotIdentitySHA256 string                          `json:"snapshot_identity_sha256"`
	SnapshotGeneration     uint64                          `json:"snapshot_generation"`
	DNSCapture             TargetComparisonDNSCapture      `json:"dns_capture"`
	Rule                   TemporaryTargetRuleBinding      `json:"rule"`
	Target                 TargetIdentity                  `json:"target"`
	DestinationIP          string                          `json:"destination_ip"`
	SelectedPath           BoundPathRef                    `json:"selected_path"`
	Original               TargetVerificationResult        `json:"original"`
	Selected               TargetVerificationResult        `json:"selected"`
	HTTP                   *TargetVerificationHTTPContract `json:"http_contract,omitempty"`
	StartedAtUnixMS        int64                           `json:"started_at_unix_ms"`
	VerifiedAtUnixMS       int64                           `json:"verified_at_unix_ms"`
	ValidUntilUnixMS       int64                           `json:"valid_until_unix_ms"`
}

func FixedAddressComparisonIdentity(value FixedAddressComparison) (string, error) {
	value.IdentitySHA256 = ""
	encoded, err := json.Marshal(value)
	if err != nil || len(encoded) > MaxComparisonBytes {
		return "", ErrInvalidTargetComparison
	}
	return "sha256:" + targetVerificationHash(append([]byte("netpilot/fixed-address-comparison/v1\x00"), encoded...)), nil
}

// Validation proves internal consistency only; it performs no lookup or dial.
func ValidateFixedAddressComparison(v FixedAddressComparison) error {
	identity, err := FixedAddressComparisonIdentity(v)
	if err != nil || identity != v.IdentitySHA256 || v.VerificationID == "" || len(v.VerificationID) > 128 ||
		v.Target.Kind != TargetDomain || v.Target.Protocol != TargetTCP ||
		v.StartedAtUnixMS <= 0 || v.VerifiedAtUnixMS < v.StartedAtUnixMS || v.VerifiedAtUnixMS-v.StartedAtUnixMS > 15000 ||
		v.ValidUntilUnixMS <= v.VerifiedAtUnixMS || v.ValidUntilUnixMS-v.VerifiedAtUnixMS > 120_000 ||
		!validTargetComparisonDNSCapture(v.DNSCapture) || v.SnapshotGeneration == 0 ||
		!strings.HasPrefix(v.SnapshotIdentitySHA256, "sha256:") || !validTargetVerificationHash(strings.TrimPrefix(v.SnapshotIdentitySHA256, "sha256:")) ||
		!v.Rule.RuleIndexKnown || v.Original.Path != comparisonPathName(v.Rule.OriginalPath) || v.Selected.Path != comparisonPathName(v.SelectedPath) ||
		v.Original.Path == v.Selected.Path || !v.Original.ContextValid || !v.Selected.ContextValid || v.Original.Target != v.Target || v.Selected.Target != v.Target {
		return ErrInvalidTargetComparison
	}
	address, ok := PublicTargetAddress(v.DestinationIP)
	if !ok || v.Target.Family == TargetFamilyIPv4 && !address.Is4() || v.Target.Family == TargetFamilyIPv6 && !address.Is6() ||
		ValidateTargetIdentity(v.Target) != nil || !validTargetComparisonPath(v.Original.Path) || !validTargetComparisonPath(v.Selected.Path) {
		return ErrInvalidTargetComparison
	}
	for _, row := range []TargetVerificationResult{v.Original, v.Selected} {
		if row.ElapsedMS < 0 || row.ElapsedMS > 15000 || row.ReadBytes < 0 || row.ReadBytes > TargetVerificationMaxReadBytes ||
			row.WrittenBytes < 0 || row.WrittenBytes > TargetVerificationMaxWriteBytes || row.BodyBytes < 0 || row.BodyBytes > TargetVerificationMaxBodyBytes+1 ||
			row.NegotiatedALPN != "" || row.QUICHandshakeMS != 0 {
			return ErrInvalidTargetComparison
		}
	}
	// Unknown, timeout, cancellation and exhausted budgets do not establish a
	// failed path. A usable alternate must finish the explicitly chosen layer.
	failed := v.Original.Layers
	if len(failed) < 1 || len(failed) > 3 || failed[len(failed)-1].Outcome != "failed" || failed[len(failed)-1].Failure == "" {
		return ErrInvalidTargetComparison
	}
	for i, layer := range failed {
		if layer.Name != []string{"adapter", "tls", "http"}[i] || i < len(failed)-1 && layer != comparisonSuccessfulLayer(i) ||
			layer.Outcome == "unknown" || len(layer.Failure) > 64 {
			return ErrInvalidTargetComparison
		}
	}
	last := failed[len(failed)-1]
	if last.Failure != "transport_failed" && !(last.Name == "tls" && last.Failure == "certificate_invalid") && !(last.Name == "http" && last.Failure == "contract_mismatch") {
		return ErrInvalidTargetComparison
	}
	count := 2
	if v.HTTP != nil {
		count = 3
		if ValidateTargetVerificationContract(v.Target, *v.HTTP) != nil || v.HTTP.ID != TargetVerificationContractID(v.Target, *v.HTTP) || v.Selected.HTTPContractID != v.HTTP.ID ||
			!v.Selected.BodyComplete || v.Selected.BodySHA256 != v.HTTP.BodySHA256 || v.Selected.HTTPStatus != v.HTTP.StatusCode ||
			v.Selected.BodyBytes > v.HTTP.BodyLimit {
			return ErrInvalidTargetComparison
		}
	} else if len(failed) > 2 || v.Selected.BodyComplete || v.Selected.HTTPContractID != "" || v.Selected.HTTPStatus != 0 || v.Selected.BodyBytes != 0 || v.Selected.BodySHA256 != "" {
		return ErrInvalidTargetComparison
	}
	if !validTargetVerificationHash(v.Selected.CertificateSHA256) || len(v.Selected.Layers) != count {
		return ErrInvalidTargetComparison
	}
	for i, layer := range v.Selected.Layers {
		if layer != comparisonSuccessfulLayer(i) {
			return ErrInvalidTargetComparison
		}
	}
	return nil
}

func comparisonPathName(path BoundPathRef) string {
	if path.Type == PathTypeDirect {
		return "DIRECT"
	}
	return path.Name
}

func comparisonSuccessfulLayer(index int) TargetVerificationLayer {
	if index == 0 {
		return TargetVerificationLayer{Name: "adapter", Outcome: "returned_connection"}
	}
	return TargetVerificationLayer{Name: []string{"adapter", "tls", "http"}[index], Outcome: "verified"}
}
