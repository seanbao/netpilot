package rulerepair

import (
	"strings"
	"time"

	"github.com/seanbao/netpilot/internal/routing"
)

type Signal string

const (
	AdapterFailure      Signal = "adapter_failure"
	TLSFailure          Signal = "tls_failure"
	HTTPContractFailure Signal = "http_contract_failure"
	TransferInterrupted Signal = "transfer_interrupted"
	NoProgressObserved  Signal = "no_progress_observed"
	UserReportedStall   Signal = "user_reported_stall"
)

// ApplicationIdentity is populated only from a native UID lookup belonging to
// this exact connection. A system download UID identifies that component, not
// the initiating app. Empty Source means unknown, never inferred by timing.
type ApplicationIdentity struct {
	Source  string `json:"source,omitempty"` // native_uid_lookup
	UID     uint32 `json:"uid,omitempty"`
	Package string `json:"package,omitempty"`
}

type FailureInput struct {
	ReceiptID       string                   `json:"receipt_id"`
	Context         Context                  `json:"context"`
	Target          Target                   `json:"target"`
	HostSource      routing.TargetSource     `json:"host_source"`
	HostConfidence  routing.TargetConfidence `json:"host_confidence"`
	RuleIndex       int                      `json:"rule_index"`
	RuleFingerprint string                   `json:"rule_fingerprint"`
	OriginalPath    string                   `json:"original_path"`
	FinalNode       string                   `json:"final_node,omitempty"`
	Inbound         string                   `json:"inbound"`
	Application     ApplicationIdentity      `json:"application"`
	ObservedUnixMS  int64                    `json:"observed_unix_ms"`
	Signal          Signal                   `json:"signal"`
	ReadBytes       uint64                   `json:"read_bytes"`
	WrittenBytes    uint64                   `json:"written_bytes"`
}

type Failure struct {
	input    FailureInput
	identity string
}

func FreezeFailure(s *Snapshot, input FailureInput, nowMS int64) (*Failure, error) {
	if s == nil || input.Context.SnapshotIdentity != s.identity || !input.Context.valid() {
		return nil, ErrFence
	}
	if !token(input.ReceiptID, 256) || !input.Target.valid() || input.RuleIndex < 0 || input.RuleIndex >= len(s.input.Rules) || !token(input.Inbound, 64) || input.FinalNode != "" && !token(input.FinalNode, 512) {
		return nil, ErrInput
	}
	if nowMS <= 0 || input.ObservedUnixMS <= 0 || input.ObservedUnixMS > nowMS || nowMS-input.ObservedUnixMS > EvidenceLifetimeMS {
		return nil, ErrExpired
	}
	r := s.input.Rules[input.RuleIndex]
	if r.Fingerprint != input.RuleFingerprint || r.Path != input.OriginalPath || s.evaluate(r.Predicate, input.Target) == DoesNotMatch {
		return nil, ErrFence
	}
	if !validProvenance(input.Target, input.HostSource, input.HostConfidence) {
		return nil, ErrInput
	}
	app := input.Application
	if app.Source == "" {
		if app.UID != 0 || app.Package != "" {
			return nil, ErrInput
		}
	} else if app.Source != "native_uid_lookup" || app.UID == 0 || !validPackage(app.Package) {
		return nil, ErrInput
	}
	switch input.Signal {
	case AdapterFailure, TLSFailure, HTTPContractFailure, TransferInterrupted, NoProgressObserved, UserReportedStall:
	default:
		return nil, ErrInput
	}
	return &Failure{input: input, identity: contentHash(struct {
		Domain   string
		Evidence FailureInput
	}{"netpilot-concrete-rule-failure-v1", input})}, nil
}

func validProvenance(t Target, source routing.TargetSource, confidence routing.TargetConfidence) bool {
	if t.Identity.Kind != routing.TargetDomain {
		return source == routing.TargetSourceIP && confidence == routing.TargetConfidenceObserved
	}
	switch source {
	case routing.TargetSourceExplicit, routing.TargetSourceDNS, routing.TargetSourceSniffed:
		return confidence == routing.TargetConfidenceObserved || confidence == routing.TargetConfidenceCorroborated
	case routing.TargetSourceFakeIP, routing.TargetSourceHosts:
		return confidence == routing.TargetConfidenceCurrentMapping
	default:
		return false
	}
}

func validPackage(value string) bool {
	if !token(value, 256) || !strings.Contains(value, ".") {
		return false
	}
	for _, c := range value {
		if !(c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c >= '0' && c <= '9' || c == '_' || c == '.') {
			return false
		}
	}
	for _, p := range strings.Split(value, ".") {
		if p == "" {
			return false
		}
	}
	return true
}

func (f *Failure) Identity() string {
	if f == nil {
		return ""
	}
	return f.identity
}
func (f *Failure) Input() FailureInput {
	if f == nil {
		return FailureInput{}
	}
	return f.input
}
func (f *Failure) ProvenFailure() bool {
	return f != nil && f.input.Signal != NoProgressObserved && f.input.Signal != UserReportedStall
}

// DiagnosticGrant must be issued by the application permission owner after a
// single-use user confirmation. The caller must atomically consume its ID at
// verifier admission. This pure object cannot make a UI boolean authoritative.
// It never authorizes ordinary data-plane routing or persistent rule changes.
type DiagnosticGrant struct {
	ID                      string  `json:"id"`
	Purpose                 string  `json:"purpose"` // diagnostic_only
	Context                 Context `json:"context"`
	Target                  Target  `json:"target"`
	OriginalRuleFingerprint string  `json:"original_rule_fingerprint"`
	OriginalPath            string  `json:"original_path"`
	AlternativePath         string  `json:"alternative_path"`
	IssuedUnixMS            int64   `json:"issued_unix_ms"`
	ExpiresUnixMS           int64   `json:"expires_unix_ms"`
	MaxDurationMS           int64   `json:"max_duration_ms"`
	MaxReadBytes            int64   `json:"max_read_bytes"`
	MaxWrittenBytes         int64   `json:"max_written_bytes"`
}

// VerificationInput wraps a verifier receipt with facts that the current F11
// result alone does not establish: exact executed address, name, DNS semantics,
// source owner and one-time grant. Pinned comparisons are separate from normal
// resolver checks; changing both address and path is never single-variable proof.
type VerificationInput struct {
	ReceiptID      string                           `json:"receipt_id"`
	GrantID        string                           `json:"grant_id"`
	Context        Context                          `json:"context"`
	Target         Target                           `json:"target"`
	Name           string                           `json:"name"`       // actual SNI/Host identity supplied to the verifier
	Resolution     string                           `json:"resolution"` // pinned_address or normal_resolver
	StartedUnixMS  int64                            `json:"started_unix_ms"`
	FinishedUnixMS int64                            `json:"finished_unix_ms"`
	Result         routing.TargetVerificationResult `json:"result"`
}

type ComparisonInput struct {
	Grant        DiagnosticGrant                         `json:"grant"`
	Original     VerificationInput                       `json:"original"`
	Alternative  VerificationInput                       `json:"alternative"`
	HTTPContract *routing.TargetVerificationHTTPContract `json:"http_contract,omitempty"`
}

type Comparison struct {
	input           ComparisonInput
	failureIdentity string
	identity        string
	verifiedLayer   string
}

func FreezeComparison(s *Snapshot, failure *Failure, input ComparisonInput, nowMS int64) (*Comparison, error) {
	if s == nil || failure == nil || failure.input.Context.SnapshotIdentity != s.identity {
		return nil, ErrFence
	}
	f, g := failure.input, input.Grant
	if r := s.input.Rules[f.RuleIndex]; r.Disposition != "route" || strings.EqualFold(r.Path, "REJECT") || strings.EqualFold(r.Path, "REJECT-DROP") {
		return nil, ErrDenied
	}
	if !token(g.ID, 256) || g.Purpose != "diagnostic_only" || g.Context != f.Context || g.Target != f.Target || g.OriginalRuleFingerprint != f.RuleFingerprint || g.OriginalPath != f.OriginalPath || !safePath(g.AlternativePath) || g.AlternativePath == g.OriginalPath {
		return nil, ErrDenied
	}
	if g.IssuedUnixMS < f.ObservedUnixMS || g.IssuedUnixMS > nowMS || g.ExpiresUnixMS <= g.IssuedUnixMS || g.ExpiresUnixMS-g.IssuedUnixMS > EvidenceLifetimeMS || nowMS >= g.ExpiresUnixMS || nowMS-f.ObservedUnixMS > EvidenceLifetimeMS {
		return nil, ErrExpired
	}
	if g.MaxDurationMS < 100 || g.MaxDurationMS > routing.TargetVerificationMaxDuration.Milliseconds() || g.MaxReadBytes <= 0 || g.MaxReadBytes > routing.TargetVerificationMaxReadBytes || g.MaxWrittenBytes <= 0 || g.MaxWrittenBytes > routing.TargetVerificationMaxWriteBytes {
		return nil, ErrInput
	}
	req := routing.TargetVerificationRequest{Target: f.Target.Identity, Paths: []string{g.OriginalPath, g.AlternativePath}, Timeout: time.Duration(g.MaxDurationMS) * time.Millisecond, HTTP: input.HTTPContract}
	if routing.ValidateTargetVerificationRequest(req) != nil {
		return nil, ErrInput
	}
	if input.Original.ReceiptID == input.Alternative.ReceiptID {
		return nil, ErrInput
	}
	for i, v := range []VerificationInput{input.Original, input.Alternative} {
		path := g.OriginalPath
		if i == 1 {
			path = g.AlternativePath
		}
		if !token(v.ReceiptID, 256) || v.GrantID != g.ID || v.Context != g.Context || v.Target != g.Target || v.Name != g.Target.Identity.Value || v.Result.Target != g.Target.Identity || v.Result.Path != path {
			return nil, ErrFence
		}
		if v.Resolution != "pinned_address" || !v.Result.ContextValid {
			return nil, ErrEvidence
		}
		if v.StartedUnixMS < g.IssuedUnixMS || v.FinishedUnixMS < v.StartedUnixMS || v.FinishedUnixMS >= g.ExpiresUnixMS || v.FinishedUnixMS > nowMS || v.FinishedUnixMS-v.StartedUnixMS > g.MaxDurationMS {
			return nil, ErrExpired
		}
		if v.Result.ReadBytes < 0 || v.Result.WrittenBytes < 0 || v.Result.ReadBytes > g.MaxReadBytes || v.Result.WrittenBytes > g.MaxWrittenBytes || v.Result.ElapsedMS < 0 || v.Result.ElapsedMS > g.MaxDurationMS {
			return nil, ErrInput
		}
		if err := validateLayers(v.Result, input.HTTPContract); err != nil {
			return nil, err
		}
	}
	// Both attempts belong to one bounded job, not unrelated checks taken far
	// apart and spliced together because they shared a grant identifier.
	start := min(input.Original.StartedUnixMS, input.Alternative.StartedUnixMS)
	end := max(input.Original.FinishedUnixMS, input.Alternative.FinishedUnixMS)
	if end-start > g.MaxDurationMS {
		return nil, ErrExpired
	}
	original, alternative := input.Original.Result, input.Alternative.Result
	failureLayer := ""
	for _, l := range original.Layers {
		if l.Outcome == "failed" {
			failureLayer = l.Name
		}
	}
	verified := ""
	for _, l := range alternative.Layers {
		if l.Outcome == "verified" {
			verified = l.Name
		}
	}
	if failureLayer == "" || verified == "" || failureLayer == "http" && verified != "http" {
		return nil, ErrEvidence
	}
	// A failure later in the alternative check cannot be hidden by its earlier
	// verified TLS layer. Unknown/cancelled/budget results are equally unusable.
	for _, l := range alternative.Layers {
		if l.Outcome == "failed" || l.Outcome == "unknown" {
			return nil, ErrEvidence
		}
	}
	input = clone(input)
	c := &Comparison{input: input, failureIdentity: failure.identity, verifiedLayer: verified}
	c.identity = contentHash(struct {
		Domain, Failure string
		Input           ComparisonInput
	}{"netpilot-rule-repair-comparison-v1", failure.identity, input})
	return c, nil
}

func safePath(path string) bool {
	if !token(path, 512) || strings.ContainsAny(path, ",()") {
		return false
	}
	switch strings.ToUpper(path) {
	case "REJECT", "REJECT-DROP", "PASS", "COMPATIBLE":
		return false
	}
	return true
}

func validateLayers(r routing.TargetVerificationResult, contract *routing.TargetVerificationHTTPContract) error {
	if len(r.Layers) < 1 || len(r.Layers) > 4 {
		return ErrInput
	}
	last, terminal, tlsVerified := 0, false, false
	for _, l := range r.Layers {
		order := map[string]int{"adapter": 1, "tls": 2, "http": 3}[l.Name]
		if order == 0 || order <= last || terminal || (order > 1 && last != order-1) {
			return ErrEvidence
		}
		last = order
		switch l.Outcome {
		case "returned_connection":
			if l.Name != "adapter" || l.Failure != "" {
				return ErrInput
			}
		case "verified":
			if l.Name == "adapter" || l.Failure != "" {
				return ErrInput
			}
			if l.Name == "tls" && !rawHash(r.CertificateSHA256) {
				return ErrEvidence
			}
			if l.Name == "tls" {
				tlsVerified = true
			}
			if l.Name == "http" && (contract == nil || r.HTTPContractID != contract.ID || r.HTTPStatus != contract.StatusCode || !r.BodyComplete || r.BodyBytes < 0 || r.BodyBytes > contract.BodyLimit || r.BodySHA256 != contract.BodySHA256) {
				return ErrEvidence
			}
		case "failed":
			if !token(l.Failure, 128) {
				return ErrInput
			}
			switch l.Failure {
			case "timeout", "canceled", "context_changed", "byte_budget_exhausted", "capacity_unavailable":
				return ErrEvidence
			}
			terminal = true
		default:
			return ErrEvidence
		}
	}
	if !tlsVerified && r.CertificateSHA256 != "" {
		return ErrEvidence
	}
	if r.BodyBytes < 0 || r.BodyBytes > r.ReadBytes {
		return ErrEvidence
	}
	if contract != nil && !terminal && last != 3 {
		return ErrEvidence
	}
	if contract == nil && (r.HTTPContractID != "" || r.HTTPStatus != 0 || r.BodyBytes != 0 || r.BodyComplete || r.BodySHA256 != "") {
		return ErrInput
	}
	if contract != nil && last == 3 && r.HTTPContractID != contract.ID {
		return ErrEvidence
	}
	return nil
}

func rawHash(v string) bool { return validHash("sha256:" + v) }
func (c *Comparison) Identity() string {
	if c == nil {
		return ""
	}
	return c.identity
}
func (c *Comparison) Input() ComparisonInput {
	if c == nil {
		return ComparisonInput{}
	}
	return clone(c.input)
}
func (c *Comparison) VerifiedLayer() string {
	if c == nil {
		return ""
	}
	return c.verifiedLayer
}
