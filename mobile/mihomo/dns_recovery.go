package mihomo

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"regexp"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/metacubex/mihomo/component/resolver"
	"github.com/metacubex/mihomo/dns"
	D "github.com/miekg/dns"
	"github.com/seanbao/netpilot/internal/routing"
)

const configuredDNSRecoveryCandidate = "configured_default"

type dnsCaptureInstall struct {
	ExpectedSystemDNSPublicationToken string                        `json:"expected_system_dns_publication_token"`
	ExpectedRuntimeToken              string                        `json:"expected_runtime_token"`
	Source                            resolver.DNSObservationSource `json:"source"`
}
type dnsCaptureStatus struct {
	SystemDNSPublicationToken   string                        `json:"system_dns_publication_token"`
	RuntimeToken                string                        `json:"runtime_token"`
	LoadedArtifactSHA256        string                        `json:"loaded_artifact_sha256"`
	Source                      resolver.DNSObservationSource `json:"source"`
	ConfiguredResolverAvailable bool                          `json:"configured_resolver_available"`
	SupportedTransportScope     string                        `json:"supported_transport_scope"`
}
type dnsRecoveryRequest struct {
	Source             resolver.DNSObservationSource `json:"source"`
	RecoveryID         string                        `json:"recovery_id"`
	TriggerOperationID string                        `json:"trigger_operation_id"`
	CandidateID        string                        `json:"candidate_id"`
	Host               string                        `json:"host"`
	QueryType          uint16                        `json:"query_type"`
	DeadlineUnixMS     int64                         `json:"deadline_unix_ms"`
	MaxExchanges       uint32                        `json:"max_exchanges"`
}
type dnsRecoveryReceipt struct {
	RecoveryID         string `json:"recovery_id"`
	TriggerOperationID string `json:"trigger_operation_id"`
	CaptureID          string `json:"capture_id"`
	CandidateID        string `json:"candidate_id"`
	Disposition        string `json:"disposition"`
	Reason             string `json:"reason"`
	StartedUnixNS      int64  `json:"started_unix_ns"`
	EndedUnixNS        int64  `json:"ended_unix_ns,omitempty"`
	ExchangeAttempts   uint32 `json:"exchange_attempts"`
	CacheApplied       bool   `json:"cache_applied"`
}
type dnsRecoveryRecord struct {
	source        resolver.DNSObservationSource
	requestSHA256 string
	retainUntil   int64
	cancel        context.CancelFunc
	receipt       dnsRecoveryReceipt
}
type dnsCaptureState struct {
	source   resolver.DNSObservationSource
	resolver *dns.Resolver
	direct   *dns.Resolver
	// Readers retain this immutable capture without taking operations. Teardown
	// and successful replacement revoke it before publishing its successor.
	revoked atomic.Bool
}

// Receipts and admission budgets outlive capture replacement. A new owner
// revokes execution authority, never an uncertain caller's historical receipt.
type dnsRecoveryLedgerState struct {
	records    map[string]*dnsRecoveryRecord
	lastRun    map[string]time.Time
	window     time.Time
	windowRuns int
	running    bool
}

// All fields except the independent nonblocking trigger index use operations.
// No resolver network call is made while holding the runtime lifecycle mutex.
var dnsCapture *dnsCaptureState
var dnsRecoveryLedger = newDNSRecoveryLedger()

func newDNSRecoveryLedger() *dnsRecoveryLedgerState {
	return &dnsRecoveryLedgerState{records: make(map[string]*dnsRecoveryRecord), lastRun: make(map[string]time.Time)}
}

var dnsRuntimeToken = freshDNSRuntimeToken()
var dnsLoadedArtifactSHA256 string
var dnsSystemDNSPublicationToken string
var dnsPublicationTokenPattern = regexp.MustCompile(`^[0-9a-f]{32}$`)
var dnsRecoveryIDPattern = regexp.MustCompile(`^[A-Za-z0-9._:-]{1,64}$`)

func freshDNSRuntimeToken() string {
	var entropy [16]byte
	if _, err := rand.Read(entropy[:]); err != nil {
		return ""
	}
	return hex.EncodeToString(entropy[:])
}
func invalidateDNSCaptureLocked() {
	revokeDNSObservationCaptureLocked()
	// Runtime lifecycle/configuration retirement also withdraws the native
	// parent used by route catalog consent. DNS publication changes do not.
	dnsRuntimeToken = freshDNSRuntimeToken()
}

func revokeDNSObservationCaptureLocked() {
	resolver.ClearDNSObservationSource()
	if dnsCapture != nil {
		dnsCapture.revoked.Store(true)
		for _, record := range dnsRecoveryLedger.records {
			if record.cancel != nil {
				record.cancel()
			}
		}
	}
	dnsCapture = nil
}
func noteDNSLoadedArtifact(yaml string) {
	sum := sha256.Sum256([]byte(yaml))
	dnsLoadedArtifactSHA256 = "sha256:" + hex.EncodeToString(sum[:])
}
func dnsCaptureStatusLocked() dnsCaptureStatus {
	status := dnsCaptureStatus{SystemDNSPublicationToken: dnsSystemDNSPublicationToken, RuntimeToken: dnsRuntimeToken, LoadedArtifactSHA256: dnsLoadedArtifactSHA256, SupportedTransportScope: "configured_ip_direct_udp_tcp_only"}
	if dnsCapture != nil {
		status.Source = dnsCapture.source
		status.ConfiguredResolverAvailable = dnsCapture.resolver != nil
	}
	return status
}

// DNSCaptureStatusJSON supplies a native publication token. The Host must read
// it after publishing actual Android system DNS, then install using exact CAS.
func DNSCaptureStatusJSON() (string, error) {
	operations.Lock()
	defer operations.Unlock()
	return encodeDNSRecovery(dnsCaptureStatusLocked())
}

// InvalidateDNSCaptureForPublication revokes only the applied DNS publication
// which the Host is about to replace. A stale underlay owner cannot revoke a
// successor publication. It changes no DNS configuration or response policy.
func InvalidateDNSCaptureForPublication(publicationToken string) error {
	if len(publicationToken) != 32 || !dnsPublicationTokenPattern.MatchString(publicationToken) {
		return errors.New("invalid DNS publication token")
	}
	operations.Lock()
	defer operations.Unlock()
	if dnsSystemDNSPublicationToken == publicationToken {
		revokeDNSObservationCaptureLocked()
		dnsSystemDNSPublicationToken = ""
	}
	return nil
}

// InstallDNSCaptureContextJSON enables provenance independently of target plans.
// The caller is the current monitor owner; source fields are physical underlay
// facts, not profile UI values. This never authorizes or schedules recovery.
func InstallDNSCaptureContextJSON(encoded string) (string, error) {
	var request dnsCaptureInstall
	if err := decodeDNSRecovery(encoded, &request); err != nil {
		return "", err
	}
	operations.Lock()
	defer operations.Unlock()
	return installDNSCaptureContextLocked(request)
}

func installDNSCaptureContextLocked(request dnsCaptureInstall) (string, error) {
	state.mu.RLock()
	active := state.initialized && state.configLoaded
	state.mu.RUnlock()
	if !active || dnsLoadedArtifactSHA256 == "" || request.Source.ArtifactSHA256 != dnsLoadedArtifactSHA256 || dnsRuntimeToken == "" || request.ExpectedRuntimeToken != dnsRuntimeToken || request.ExpectedSystemDNSPublicationToken == "" || request.ExpectedSystemDNSPublicationToken != dnsSystemDNSPublicationToken || request.Source.CaptureID != "" {
		return "", errors.New("DNS capture runtime fence differs")
	}
	source := request.Source
	if dnsCapture != nil {
		source.CaptureID = dnsCapture.source.CaptureID
	} else {
		source.CaptureID = freshDNSRuntimeToken()
	}
	if !resolver.ValidDNSObservationSource(source) {
		return "", errors.New("DNS capture source invalid")
	}
	if dnsCapture != nil && dnsCapture.source == source {
		return encodeDNSRecovery(dnsCaptureStatusLocked())
	}
	// Owner changes cancel old work even when the effective artifact is identical.
	if dnsCapture != nil {
		for _, record := range dnsRecoveryLedger.records {
			if record.cancel != nil {
				record.cancel()
			}
		}
	}
	source.CaptureID = freshDNSRuntimeToken()
	if err := resolver.SetDNSObservationSource(source); err != nil {
		return "", err
	}
	configured := currentConfiguredDNSResolver()
	if dnsCapture != nil {
		dnsCapture.revoked.Store(true)
	}
	direct, _ := resolver.DirectHostResolver.(*dns.Resolver)
	dnsCapture = &dnsCaptureState{source: source, resolver: configured, direct: direct}
	return encodeDNSRecovery(dnsCaptureStatusLocked())
}

// ClearDNSCaptureContext is exact-owner teardown; a late stop cannot revoke the
// successor's source or recovery. It never discards queued native observations.
func ClearDNSCaptureContext(ownerEpoch string) error {
	if !validRouteObservationOwnerEpoch(ownerEpoch) {
		return errors.New("invalid DNS capture owner")
	}
	operations.Lock()
	defer operations.Unlock()
	if dnsCapture != nil && dnsCapture.source.OwnerEpoch == ownerEpoch {
		// The monitor calls this on physical network changes as well as Stop.
		// DNS ownership teardown must not retire an unchanged native runtime;
		// actual Stop/configuration paths independently withdraw that parent.
		revokeDNSObservationCaptureLocked()
	}
	return nil
}

// CancelDNSRecovery closes only the exact admitted ticket's context. The
// original invocation retains its terminal receipt for an exact retry.
func CancelDNSRecovery(ownerEpoch, captureID, recoveryID string) error {
	if !validRouteObservationOwnerEpoch(ownerEpoch) || !dnsPublicationTokenPattern.MatchString(captureID) || !dnsRecoveryIDPattern.MatchString(recoveryID) {
		return errors.New("invalid DNS recovery cancellation")
	}
	operations.Lock()
	defer operations.Unlock()
	if record := dnsRecoveryLedger.records[recoveryID]; record != nil && record.source.OwnerEpoch == ownerEpoch && record.source.CaptureID == captureID && record.cancel != nil {
		record.cancel()
	} else if record == nil && dnsCapture != nil && dnsCapture.source.OwnerEpoch == ownerEpoch && dnsCapture.source.CaptureID == captureID {
		// Host cancellation can win before its queued worker enters this API.
		// Retain an exact-source tombstone so that late admission cannot race it.
		now := time.Now()
		for id, previous := range dnsRecoveryLedger.records {
			if previous.cancel == nil && previous.retainUntil < now.UnixMilli() {
				delete(dnsRecoveryLedger.records, id)
			}
		}
		if len(dnsRecoveryLedger.records) >= 32 {
			return errors.New("DNS recovery receipt capacity exhausted")
		}
		dnsRecoveryLedger.records[recoveryID] = &dnsRecoveryRecord{source: dnsCapture.source, retainUntil: now.UnixMilli() + 125_000,
			receipt: dnsRecoveryReceipt{RecoveryID: recoveryID, CaptureID: captureID, CandidateID: configuredDNSRecoveryCandidate,
				Disposition: "cancelled", Reason: "cancelled_before_admission", StartedUnixNS: now.UnixNano(), EndedUnixNS: now.UnixNano()}}
	}
	return nil
}

// DNSRecoveryStatusJSON is a read-only historical receipt lookup. It cannot
// admit, retry, renew or authorize network work, even after owner replacement.
func DNSRecoveryStatusJSON(ownerEpoch, captureID, recoveryID string) (string, error) {
	if !validRouteObservationOwnerEpoch(ownerEpoch) || !dnsPublicationTokenPattern.MatchString(captureID) || !dnsRecoveryIDPattern.MatchString(recoveryID) {
		return "", errors.New("invalid DNS recovery receipt identity")
	}
	operations.Lock()
	defer operations.Unlock()
	if record := dnsRecoveryLedger.records[recoveryID]; record != nil && record.source.OwnerEpoch == ownerEpoch && record.source.CaptureID == captureID && (record.cancel != nil || record.retainUntil >= time.Now().UnixMilli()) {
		return encodeDNSRecovery(record.receipt)
	}
	return encodeDNSRecovery(dnsRecoveryReceipt{RecoveryID: recoveryID, CaptureID: captureID, Disposition: "not_found", Reason: "receipt_unavailable"})
}

// RunDNSRecoveryJSON is one explicitly authorized, idempotent recovery. It can
// only retry a retained native failure using the loaded configured resolver.
// Only a user-initiated Host action may invoke it. The recovery ID binds one
// immutable action ticket, independently of read-only capture publication.
// This API is not yet connected to a public Host operation.
func RunDNSRecoveryJSON(encoded string) (string, error) {
	var request dnsRecoveryRequest
	if err := decodeDNSRecovery(encoded, &request); err != nil {
		return "", err
	}
	if !resolver.ValidDNSObservationSource(request.Source) || request.Source.CaptureID == "" || !dnsRecoveryIDPattern.MatchString(request.RecoveryID) || !dnsRecoveryIDPattern.MatchString(request.TriggerOperationID) || request.CandidateID != configuredDNSRecoveryCandidate || request.MaxExchanges < 1 || request.MaxExchanges > 4 || (request.QueryType != D.TypeA && request.QueryType != D.TypeAAAA) {
		return "", errors.New("invalid DNS recovery request")
	}
	now := time.Now()
	target, err := routing.NormalizeTarget(routing.TargetInput{Hostname: request.Host, Port: 53, Protocol: routing.TargetUDP, Source: routing.TargetSourceExplicit, Confidence: routing.TargetConfidenceObserved, NowUnixMS: now.UnixMilli()})
	if err != nil || target.Identity.Kind != routing.TargetDomain || target.Identity.Value != request.Host {
		return "", errors.New("invalid DNS recovery hostname")
	}
	canonical, _ := json.Marshal(request)
	sum := sha256.Sum256(canonical)
	digest := hex.EncodeToString(sum[:])
	operations.Lock()
	ledger := dnsRecoveryLedger
	for id, record := range ledger.records {
		if record.cancel == nil && record.retainUntil < now.UnixMilli() {
			delete(ledger.records, id)
		}
	}
	if previous := ledger.records[request.RecoveryID]; previous != nil {
		if previous.requestSHA256 == "" && previous.source == request.Source && previous.receipt.Reason == "cancelled_before_admission" {
			previous.requestSHA256 = digest
			previous.receipt.TriggerOperationID = request.TriggerOperationID
		}
		if previous.requestSHA256 != digest {
			operations.Unlock()
			return "", errors.New("DNS recovery identity conflict")
		}
		encoded, err := encodeDNSRecovery(previous.receipt)
		operations.Unlock()
		return encoded, err
	}
	capture := dnsCapture
	if capture == nil || capture.source != request.Source {
		operations.Unlock()
		return "", errors.New("DNS recovery source revoked")
	}
	if capture.resolver == nil || currentConfiguredDNSResolver() != capture.resolver {
		operations.Unlock()
		return "", errors.New("configured DNS recovery not authorized or unsupported")
	}
	if request.DeadlineUnixMS <= now.UnixMilli() || request.DeadlineUnixMS > now.Add(5*time.Second).UnixMilli() {
		operations.Unlock()
		return "", errors.New("DNS recovery deadline invalid")
	}
	if !matchesDNSRecoveryTrigger(request, now) {
		operations.Unlock()
		return "", errors.New("DNS recovery triggering fact unavailable")
	}
	for id, record := range ledger.records {
		if record.cancel == nil && record.retainUntil < now.UnixMilli() {
			delete(ledger.records, id)
		}
	}
	for key, at := range ledger.lastRun {
		if now.Sub(at) >= 30*time.Second {
			delete(ledger.lastRun, key)
		}
	}
	key := request.Host + ":" + D.TypeToString[request.QueryType]
	if ledger.running || len(ledger.records) >= 32 || len(ledger.lastRun) >= 64 || !ledger.lastRun[key].IsZero() {
		operations.Unlock()
		return "", errors.New("DNS recovery capacity or cooldown active")
	}
	if now.Sub(ledger.window) >= time.Minute {
		ledger.window = now
		ledger.windowRuns = 0
	}
	if ledger.windowRuns >= 4 {
		operations.Unlock()
		return "", errors.New("DNS recovery window budget exhausted")
	}
	ctx, cancel := context.WithDeadline(context.Background(), time.UnixMilli(request.DeadlineUnixMS))
	ctx = resolver.WithDNSRecoveryLineage(ctx, resolver.DNSRecoveryLineage{RecoveryID: request.RecoveryID, RecoveryTriggerOperationID: request.TriggerOperationID, RecoveryCandidateID: request.CandidateID})
	// Begin while the exact capture still owns operations; descendants inherit it.
	recorder, ctx := resolver.BeginDNSObservation(ctx, resolver.DNSObservation{Phase: "dns_recovery", ResolverKind: configuredDNSRecoveryCandidate, QueryType: request.QueryType, QueryClass: D.ClassINET, DNSObservationTarget: resolver.DNSObservationTarget{Host: request.Host, HostSource: "dns_question", HostConfidence: "observed"}})
	record := &dnsRecoveryRecord{source: request.Source, requestSHA256: digest, retainUntil: request.DeadlineUnixMS + 120_000, cancel: cancel, receipt: dnsRecoveryReceipt{RecoveryID: request.RecoveryID, TriggerOperationID: request.TriggerOperationID, CaptureID: request.Source.CaptureID, CandidateID: request.CandidateID, Disposition: "running", Reason: "admitted", StartedUnixNS: now.UnixNano()}}
	ledger.records[request.RecoveryID] = record
	ledger.running = true
	ledger.lastRun[key] = now
	ledger.windowRuns++
	operations.Unlock()
	query := new(D.Msg)
	query.SetQuestion(D.Fqdn(request.Host), request.QueryType)
	answer, queryErr := capture.resolver.ExchangeContextBounded(ctx, query, request.MaxExchanges)
	operations.Lock()
	disposition, reason := "rejected", "source_revoked"
	if dnsCapture == capture && dnsCapture.source == request.Source && dnsLoadedArtifactSHA256 == request.Source.ArtifactSHA256 && currentConfiguredDNSResolver() == capture.resolver && ctx.Err() == nil {
		if queryErr != nil {
			disposition, reason = "not_applied", dnsRecoveryErrorKind(queryErr)
		} else if applyErr := capture.resolver.ApplyBoundedRecovery(answer); applyErr != nil {
			disposition, reason = "not_applied", dnsRecoveryErrorKind(applyErr)
		} else {
			disposition, reason = "applied", "native_cache_cas"
			record.receipt.CacheApplied = true
		}
	} else if ctx.Err() != nil {
		disposition, reason = "cancelled", resolver.DNSFailureKind(ctx.Err())
	}
	if answer != nil {
		record.receipt.ExchangeAttempts = answer.ExchangeAttempts
	}
	record.receipt.Disposition, record.receipt.Reason, record.receipt.EndedUnixNS = disposition, reason, time.Now().UnixNano()
	ledger.running = false
	record.cancel = nil
	// A denied/budgeted/cancelled recovery remains a recovery fact, not a DNS
	// resolution or node failure. Nested native query observations carry errors.
	if recorder != nil {
		recorder.Complete(ctx, resolver.DNSObservationResult{Outcome: disposition, FailureKind: reason, ResponseCode: -1})
	}
	cancel()
	response, responseErr := encodeDNSRecovery(record.receipt)
	operations.Unlock()
	return response, responseErr
}

func dnsRecoveryErrorKind(err error) string {
	switch {
	case errors.Is(err, dns.ErrDNSRecoveryUnsupported):
		return "unsupported_configuration"
	case errors.Is(err, dns.ErrDNSRecoveryBudget):
		return "budget_exhausted"
	case errors.Is(err, dns.ErrDNSRecoveryCacheChanged):
		return "cache_changed"
	case errors.Is(err, dns.ErrDNSRecoveryAnswer):
		return "answer_not_applicable"
	default:
		return resolver.DNSFailureKind(err)
	}
}

func currentConfiguredDNSResolver() *dns.Resolver {
	switch configured := resolver.DefaultResolver.(type) {
	case dns.Resolvers:
		return configured.Resolver
	case *dns.Resolver:
		return configured
	default:
		return nil
	}
}

var dnsRecoveryTriggers = struct {
	sync.Mutex
	items [64]resolver.DNSObservation
	next  uint64
}{}

func noteDNSRecoveryTrigger(o resolver.DNSObservation) {
	if o.CaptureID == "" || o.RecoveryID != "" || o.Stage != "completed" || o.Host == "" || (o.Phase != "dns_exchange" && o.Phase != "pre_match_resolve") || (o.Outcome != "failed" && o.Outcome != "no_address") || o.ContextState != "" || o.IdentityOmitted {
		return
	}
	if !dnsRecoveryTriggers.TryLock() {
		return
	}
	defer dnsRecoveryTriggers.Unlock()
	o.Addresses = nil
	dnsRecoveryTriggers.items[dnsRecoveryTriggers.next%64] = o
	dnsRecoveryTriggers.next++
}
func matchesDNSRecoveryTrigger(request dnsRecoveryRequest, now time.Time) bool {
	dnsRecoveryTriggers.Lock()
	defer dnsRecoveryTriggers.Unlock()
	for _, o := range dnsRecoveryTriggers.items {
		if o.OperationID == request.TriggerOperationID && o.DNSObservationSource == request.Source && o.Host == request.Host && (o.QueryType == request.QueryType || o.QueryType == 0) && o.EndedUnixNS > 0 && now.UnixNano() >= o.EndedUnixNS && now.UnixNano()-o.EndedUnixNS <= int64(30*time.Second) {
			return true
		}
	}
	return false
}

func encodeDNSRecovery(value any) (string, error) {
	payload, err := json.Marshal(value)
	return string(payload), err
}
func decodeDNSRecovery(encoded string, out any) error {
	if len(encoded) == 0 || len(encoded) > 8192 {
		return errors.New("DNS recovery boundary size invalid")
	}
	// Reject duplicate object keys before typed decoding; last-key wins would
	// make a supposedly exact source fence ambiguous across JSON readers.
	tokens := json.NewDecoder(strings.NewReader(encoded))
	var walk func(int) error
	walk = func(depth int) error {
		if depth > 8 {
			return errors.New("DNS recovery JSON depth invalid")
		}
		token, err := tokens.Token()
		if err != nil {
			return err
		}
		if delimiter, ok := token.(json.Delim); ok {
			if delimiter != '{' {
				return errors.New("DNS recovery JSON shape invalid")
			}
			seen := map[string]bool{}
			for tokens.More() {
				key, err := tokens.Token()
				if err != nil {
					return err
				}
				name, ok := key.(string)
				if !ok || seen[name] {
					return errors.New("DNS recovery duplicate JSON key")
				}
				seen[name] = true
				if err = walk(depth + 1); err != nil {
					return err
				}
			}
			_, err = tokens.Token()
			return err
		}
		return nil
	}
	if err := walk(0); err != nil {
		return errors.New("DNS recovery JSON invalid")
	}
	if _, err := tokens.Token(); err != io.EOF {
		return errors.New("DNS recovery JSON trailing content")
	}
	decoder := json.NewDecoder(strings.NewReader(encoded))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(out); err != nil {
		return errors.New("DNS recovery JSON fields invalid")
	}
	return nil
}
