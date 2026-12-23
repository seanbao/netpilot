package mihomo

import (
	"context"
	"crypto/sha256"
	"crypto/x509"
	"encoding/hex"
	"errors"
	"net"
	"net/netip"
	"reflect"
	"sync"
	"sync/atomic"
	"time"

	"github.com/metacubex/mihomo/component/resolver"
	C "github.com/metacubex/mihomo/constant"
	"github.com/metacubex/mihomo/tunnel"
	D "github.com/miekg/dns"
	"github.com/seanbao/netpilot/internal/routing"
	"github.com/seanbao/netpilot/internal/targetverify"
)

const manualTargetVerificationScope = "manual_target_no_app_identity"

type targetVerificationTicket struct {
	VerificationID          string                        `json:"verification_id"`
	Source                  resolver.DNSObservationSource `json:"source"`
	RouteSnapshotSHA256     string                        `json:"route_snapshot_sha256"`
	RouteSnapshotGeneration uint64                        `json:"route_snapshot_generation"`
}
type targetVerificationBegin struct {
	Ticket                           targetVerificationTicket   `json:"ticket"`
	ProfileID                        string                     `json:"profile_id"`
	Target                           routing.TargetIdentity     `json:"target"`
	CandidateTags                    []string                   `json:"candidate_tags"`
	TimeoutMS                        int64                      `json:"timeout_ms"`
	DeadlineUnixMS                   int64                      `json:"deadline_unix_ms"`
	HTTP                             *targetverify.HTTPContract `json:"http_contract,omitempty"`
	FixedDestinationIP               string                     `json:"fixed_destination_ip,omitempty"`
	UseRulePaths                     bool                       `json:"use_rule_paths,omitempty"`
	ScopedCaptureReference           string                     `json:"scoped_capture_reference,omitempty"`
	ScopedSelectedCandidateReference string                     `json:"scoped_selected_candidate_reference,omitempty"`
	VerificationMode                 *string                    `json:"verification_mode,omitempty"`
}
type targetVerificationResult struct {
	targetverify.Result
	ActualAdapter string   `json:"actual_adapter"`
	ActualChain   []string `json:"actual_chain"`
}
type targetVerificationReceipt struct {
	Ticket                   targetVerificationTicket   `json:"ticket"`
	ProfileID                string                     `json:"profile_id"`
	Target                   routing.TargetIdentity     `json:"target"`
	Disposition              string                     `json:"disposition"`
	ReasonCode               string                     `json:"reason_code"`
	StartedUnixNS            int64                      `json:"started_unix_ns"`
	EndedUnixNS              int64                      `json:"ended_unix_ns"`
	ManualScope              string                     `json:"manual_scope"`
	RuleFingerprint          string                     `json:"rule_fingerprint"`
	OriginalAdapter          string                     `json:"original_adapter"`
	ConstraintClass          string                     `json:"constraint_class"`
	PlanIdentitySHA256       string                     `json:"plan_identity_sha256"`
	LearningScopeIdentity    string                     `json:"learning_scope_identity"`
	LearningScopeEpoch       uint64                     `json:"learning_scope_epoch"`
	TargetEpoch              uint64                     `json:"target_epoch"`
	DNSExchanges             uint32                     `json:"dns_exchanges"`
	NativeCallsPending       bool                       `json:"native_calls_pending"`
	Results                  []targetVerificationResult `json:"results"`
	FixedDestinationIP       string                     `json:"fixed_destination_ip,omitempty"`
	ComparisonIdentitySHA256 string                     `json:"comparison_identity_sha256,omitempty"`
	RuleExplanation          *targetRuleExplanation     `json:"rule_explanation,omitempty"`
	VerificationMode         string                     `json:"verification_mode,omitempty"`
}
type targetVerificationJob struct {
	request             targetVerificationBegin
	digest              string
	capture             *dnsCaptureState
	mapper              resolver.Enhancer
	installed           *installedRoutePlanSnapshotState
	ctx                 context.Context
	cancel              context.CancelFunc
	retainUntil         int64
	receipt             targetVerificationReceipt
	comparison          *routing.FixedAddressComparison
	comparisonAuthority temporaryTargetAuthorityWire
	comparisonRule      routing.TemporaryTargetRuleBinding
	ruleProjection      *ruleRepairProjection
	scopedManual        *nativeScopedTargetManualAuthorization
	scopedComparison    *nativeTemporaryScopedComparison
}
type targetVerificationLedger struct {
	engine     *targetverify.Engine
	jobs       map[string]*targetVerificationJob
	active     *targetVerificationJob
	window     time.Time
	windowJobs int
}

// One process budget and retained ledger survive owner/configuration changes.
// Only this private constructor can supply test trust roots through an Engine.
var targetVerifications = &targetVerificationLedger{engine: targetverify.New(nil), jobs: make(map[string]*targetVerificationJob)}

func targetVerificationBase(request targetVerificationBegin, disposition, reason string) targetVerificationReceipt {
	return targetVerificationReceipt{Ticket: request.Ticket, ProfileID: request.ProfileID, Target: request.Target,
		Disposition: disposition, ReasonCode: reason, ManualScope: manualTargetVerificationScope, Results: []targetVerificationResult{}, FixedDestinationIP: request.FixedDestinationIP}
}

func (r targetVerificationBegin) mode() string {
	if r.VerificationMode != nil {
		return *r.VerificationMode
	}
	return ""
}

// BeginTargetVerificationJSON authorizes one bounded manual diagnostic after
// exact native admission. Rules/DNS execute asynchronously. No target learning
// observer, connection tracker, arbitrary CA or adapter-by-UI bypass is used.
func BeginTargetVerificationJSON(encoded string) (string, error) {
	var request targetVerificationBegin
	if err := decodeTargetVerification(encoded, &request); err != nil {
		return "", err
	}
	if !validTargetVerificationTicket(request.Ticket) || !dnsRecoveryIDPattern.MatchString(request.ProfileID) || request.TimeoutMS < 100 || request.TimeoutMS > 15_000 ||
		request.VerificationMode != nil && request.mode() == "" {
		return "", targetverify.ErrInput
	}
	scoped := request.ScopedCaptureReference != "" || request.ScopedSelectedCandidateReference != ""
	if scoped && !validScopedTargetVerificationRequest(request) || !scoped && (request.Ticket.RouteSnapshotSHA256 == "" || request.Ticket.RouteSnapshotGeneration == 0) {
		return "", targetverify.ErrInput
	}
	if request.HTTP != nil {
		if request.HTTP.ID != "" {
			return "", targetverify.ErrInput
		}
		request.HTTP.ID = targetverify.ContractID(request.Target, *request.HTTP)
	}
	verify := targetverify.Request{Target: request.Target, Paths: request.CandidateTags, Timeout: time.Duration(request.TimeoutMS) * time.Millisecond, HTTP: request.HTTP, Mode: request.mode()}
	// Private branch references replace YAML names only after scoped admission.
	// The public request still passes target/contract/time validation here.
	if scoped {
		verify.Paths = []string{request.ScopedSelectedCandidateReference}
	}
	if err := routing.ValidateTargetVerificationSelection(verify, request.UseRulePaths); err != nil {
		return "", err
	}
	if request.FixedDestinationIP != "" {
		address, ok := routing.PublicTargetAddress(request.FixedDestinationIP)
		if !ok || request.Target.Kind != routing.TargetDomain ||
			request.Target.Family == routing.TargetFamilyIPv4 && !address.Is4() || request.Target.Family == routing.TargetFamilyIPv6 && !address.Is6() {
			return "", targetverify.ErrInput
		}
	}
	canonical, _ := encodeDNSRecovery(request)
	sum := sha256.Sum256([]byte(canonical))
	digest := hex.EncodeToString(sum[:])
	var preparation *nativeTemporaryScopedPreparation
	if scoped {
		operations.Lock()
		if old := targetVerifications.jobs[request.Ticket.VerificationID]; old != nil && (old == targetVerifications.active || old.retainUntil >= time.Now().UnixMilli()) {
			if old.digest == "" && old.request.Ticket == request.Ticket && old.receipt.ReasonCode == "cancelled_before_admission" {
				old.digest, old.request = digest, request
			}
			if old.digest != digest {
				operations.Unlock()
				return "", errors.New("target verification ticket conflicts")
			}
			encoded, err := encodeTargetVerificationReceiptLocked(old)
			operations.Unlock()
			return encoded, err
		}
		preparation = lookupNativeTemporaryScopedPreparation(request.ScopedCaptureReference)
		operations.Unlock()
		if preparation == nil || !preparation.NativeCurrent() || !preparation.grantCurrent() {
			return encodeDNSRecovery(targetVerificationBase(request, "rejected", "source_revoked"))
		}
	}
	operations.Lock()
	defer operations.Unlock()
	now := time.Now()
	ledger := targetVerifications
	for id, job := range ledger.jobs {
		if job != ledger.active && job.retainUntil < now.UnixMilli() {
			delete(ledger.jobs, id)
		}
	}
	if old := ledger.jobs[request.Ticket.VerificationID]; old != nil {
		if old.digest == "" && old.request.Ticket == request.Ticket && old.receipt.ReasonCode == "cancelled_before_admission" {
			old.digest, old.request = digest, request
		}
		if old.digest != digest {
			return "", errors.New("target verification ticket conflicts")
		}
		return encodeTargetVerificationReceiptLocked(old)
	}
	reject := func(reason string) (string, error) {
		return encodeDNSRecovery(targetVerificationBase(request, "rejected", reason))
	}
	if request.DeadlineUnixMS <= now.UnixMilli() || request.DeadlineUnixMS > now.UnixMilli()+request.TimeoutMS {
		return reject("deadline_elapsed")
	}
	installed := installedRoutePlanSnapshot.Load()
	if scoped {
		if !scopedTargetVerificationAdmissionCurrentLocked(request, preparation, now.UnixMilli()) {
			return reject("source_revoked")
		}
	} else if dnsCapture == nil || dnsCapture.source != request.Ticket.Source || dnsLoadedArtifactSHA256 != request.Ticket.Source.ArtifactSHA256 ||
		installed == nil || installed.ownerEpoch != request.Ticket.Source.OwnerEpoch || installed.snapshot.ContentSHA256 != request.Ticket.RouteSnapshotSHA256 ||
		installed.snapshot.Generation != request.Ticket.RouteSnapshotGeneration || installed.snapshot.ProfileIdentity.ID != request.ProfileID ||
		installed.snapshot.AndroidNetworkGeneration != request.Ticket.Source.AndroidNetworkGeneration || installed.snapshot.NetworkGeneration != request.Ticket.Source.NetworkGeneration ||
		installed.snapshot.DNSEpoch != request.Ticket.Source.DNSEpoch || routePlanSnapshotValidUntil(installed.snapshot) <= now.UnixMilli() || !manualCatalogSourceCurrentLocked(installed) {
		return reject("source_revoked")
	}
	if len(ledger.jobs) >= 32 || ledger.active != nil {
		return reject("capacity_exhausted")
	}
	if ledger.window.IsZero() || now.Sub(ledger.window) >= time.Minute {
		ledger.window, ledger.windowJobs = now, 0
	}
	if ledger.windowJobs >= targetverify.MaxJobsPerMinute {
		return reject("rate_limited")
	}
	ctx, cancel := context.WithDeadline(context.Background(), time.UnixMilli(request.DeadlineUnixMS))
	job := &targetVerificationJob{request: request, digest: digest, capture: dnsCapture, mapper: resolver.DefaultHostMapper, installed: installed, ctx: ctx, cancel: cancel,
		retainUntil: request.DeadlineUnixMS + 120_000, receipt: targetVerificationBase(request, "running", "admitted")}
	job.receipt.StartedUnixNS = now.UnixNano()
	job.receipt.VerificationMode = request.mode()
	if scoped {
		job.scopedManual = newNativeScopedTargetManualAuthorization(job, preparation)
		job.receipt.ManualScope = "manual_target_observed_native_context"
		job.receipt.FixedDestinationIP = preparation.facts.Observation.DestinationIP
	}
	ledger.jobs[request.Ticket.VerificationID], ledger.active = job, job
	ledger.windowJobs++
	go ledger.run(job)
	return encodeTargetVerificationReceiptLocked(job)
}

func validTargetVerificationTicket(ticket targetVerificationTicket) bool {
	return dnsRecoveryIDPattern.MatchString(ticket.VerificationID) && resolver.ValidDNSObservationSource(ticket.Source) &&
		ticket.Source.CaptureID != "" && (validTargetVerificationHash(ticket.RouteSnapshotSHA256) && ticket.RouteSnapshotGeneration > 0 ||
		ticket.RouteSnapshotSHA256 == "" && ticket.RouteSnapshotGeneration == 0)
}

// TargetVerificationStatusJSON reads the original receipt; it never begins,
// refreshes, resolves or adopts work after an owner change.
func TargetVerificationStatusJSON(encoded string) (string, error) {
	var ticket targetVerificationTicket
	if err := decodeTargetVerification(encoded, &ticket); err != nil {
		return "", err
	}
	if !validTargetVerificationTicket(ticket) {
		return "", targetverify.ErrInput
	}
	// Status polling, including the UI's progress updates, is a pure read.
	// It must not revoke an in-flight diagnostic or an unrelated new socket.
	operations.RLock()
	defer operations.RUnlock()
	job := targetVerifications.jobs[ticket.VerificationID]
	if job == nil || job != targetVerifications.active && job.retainUntil < time.Now().UnixMilli() {
		return encodeDNSRecovery(targetVerificationReceipt{Ticket: ticket, Disposition: "not_found", ReasonCode: "receipt_unavailable", ManualScope: manualTargetVerificationScope, Results: []targetVerificationResult{}})
	}
	if job.request.Ticket != ticket {
		return "", errors.New("target verification source differs")
	}
	return encodeTargetVerificationReceiptLocked(job)
}

func CancelTargetVerificationJSON(encoded string) (string, error) {
	var ticket targetVerificationTicket
	if err := decodeTargetVerification(encoded, &ticket); err != nil {
		return "", err
	}
	if !validTargetVerificationTicket(ticket) {
		return "", targetverify.ErrInput
	}
	operations.Lock()
	job := targetVerifications.jobs[ticket.VerificationID]
	if job != nil {
		if job.request.Ticket != ticket {
			operations.Unlock()
			return "", errors.New("target verification source differs")
		}
		if job == targetVerifications.active {
			job.cancel()
		}
	} else if targetVerificationCancellationSourceCurrent(ticket) {
		// A queued Host worker may not have reached Begin yet. Retain an exact
		// native-source cancellation so it cannot begin after Cancel returns.
		now := time.Now()
		for id, previous := range targetVerifications.jobs {
			if previous != targetVerifications.active && previous.retainUntil < now.UnixMilli() {
				delete(targetVerifications.jobs, id)
			}
		}
		if len(targetVerifications.jobs) >= 32 {
			operations.Unlock()
			return "", errors.New("target verification cancellation capacity exhausted")
		}
		request := targetVerificationBegin{Ticket: ticket}
		receipt := targetVerificationBase(request, "cancelled", "cancelled_before_admission")
		receipt.StartedUnixNS, receipt.EndedUnixNS = now.UnixNano(), now.UnixNano()
		targetVerifications.jobs[ticket.VerificationID] = &targetVerificationJob{request: request,
			retainUntil: now.Add(targetverify.MaxDuration + 120*time.Second).UnixMilli(), receipt: receipt}
	}
	operations.Unlock()
	return TargetVerificationStatusJSON(encoded)
}

func targetVerificationCancellationSourceCurrent(ticket targetVerificationTicket) bool {
	if ticket.RouteSnapshotSHA256 == "" && ticket.RouteSnapshotGeneration == 0 {
		owner := currentRouteAuthorityOwner.Load()
		return owner != nil && owner.currentLocked() && dnsCapture != nil && !dnsCapture.revoked.Load() && dnsCapture.source == ticket.Source &&
			dnsLoadedArtifactSHA256 == ticket.Source.ArtifactSHA256 && owner.OwnerEpoch == ticket.Source.OwnerEpoch
	}
	installed := installedRoutePlanSnapshot.Load()
	return dnsCapture != nil && dnsCapture.source == ticket.Source && dnsLoadedArtifactSHA256 == ticket.Source.ArtifactSHA256 &&
		installed != nil && installed.ownerEpoch == ticket.Source.OwnerEpoch && installed.snapshot.ContentSHA256 == ticket.RouteSnapshotSHA256 &&
		installed.snapshot.Generation == ticket.RouteSnapshotGeneration && installed.snapshot.AndroidNetworkGeneration == ticket.Source.AndroidNetworkGeneration &&
		installed.snapshot.NetworkGeneration == ticket.Source.NetworkGeneration && installed.snapshot.DNSEpoch == ticket.Source.DNSEpoch &&
		routePlanSnapshotValidUntil(installed.snapshot) > time.Now().UnixMilli() && manualCatalogSourceCurrentLocked(installed)
}

func (job *targetVerificationJob) sourceCurrent() bool {
	if job.scopedManual != nil {
		return job.scopedManual.current()
	}
	operations.Lock()
	defer operations.Unlock()
	return dnsCapture == job.capture && dnsCapture != nil && dnsCapture.source == job.request.Ticket.Source &&
		dnsLoadedArtifactSHA256 == job.request.Ticket.Source.ArtifactSHA256 &&
		installedRoutePlanSnapshot.Load() == job.installed && routePlanSnapshotValidUntil(job.installed.snapshot) > time.Now().UnixMilli() &&
		(job.mapper == nil && resolver.DefaultHostMapper == nil || job.mapper != nil && reflect.TypeOf(job.mapper).Comparable() && resolver.DefaultHostMapper == job.mapper) &&
		manualCatalogSourceCurrentLocked(job.installed)
}

// The enhancer is captured under operations at admission. Never read a moving
// global mapper from the asynchronous dial/verification workers.
func (job *targetVerificationJob) isFakeIP(address netip.Addr) bool {
	return job.mapper != nil && job.mapper.IsFakeIP(address)
}

func (ledger *targetVerificationLedger) run(job *targetVerificationJob) {
	if job.scopedManual != nil {
		ledger.runScoped(job)
		return
	}
	defer job.cancel()
	var revoked atomic.Bool
	type currentCheck struct{ check func() bool }
	var matchedCurrent atomic.Pointer[currentCheck]
	done := make(chan struct{})
	defer close(done)
	go func() {
		ticker := time.NewTicker(25 * time.Millisecond)
		defer ticker.Stop()
		for {
			select {
			case <-done:
				return
			case <-ticker.C:
				check := matchedCurrent.Load()
				if !job.sourceCurrent() || check != nil && !check.check() {
					revoked.Store(true)
					job.cancel()
					return
				}
			}
		}
	}()
	finish := func(disposition, reason string) {
		operations.Lock()
		defer operations.Unlock()
		if revoked.Load() {
			disposition, reason = "cancelled", "context_changed"
		} else if job.ctx.Err() != nil {
			disposition, reason = "cancelled", resolver.DNSFailureKind(job.ctx.Err())
		}
		job.receipt.Disposition, job.receipt.ReasonCode, job.receipt.EndedUnixNS = disposition, reason, time.Now().UnixNano()
		job.receipt.NativeCallsPending = false
		if disposition == "completed" && reason == "checks_finished" {
			if job.request.Target.Protocol == routing.TargetTCP {
				retainFixedAddressComparisonLocked(job)
				retainTargetRuleExplanationLocked(job)
			}
		}
		if ledger.active == job {
			ledger.active = nil
		}
	}
	if !job.sourceCurrent() {
		finish("rejected", "source_revoked")
		return
	}
	fixed := netip.Addr{}
	if job.request.FixedDestinationIP != "" {
		var ok bool
		fixed, ok = routing.PublicTargetAddress(job.request.FixedDestinationIP)
		if !ok || job.isFakeIP(fixed) {
			finish("rejected", "synthetic_destination")
			return
		}
	}
	metadata := &C.Metadata{Type: C.INNER, NetWork: C.TCP, DstPort: job.request.Target.Port}
	if job.request.Target.Protocol == routing.TargetUDP {
		metadata.NetWork = C.UDP
	}
	if job.request.Target.Kind == routing.TargetDomain {
		metadata.Host = job.request.Target.Value
		metadata.DstIP = fixed
	} else {
		ip, err := netip.ParseAddr(job.request.Target.Value)
		if err != nil || job.isFakeIP(ip) {
			finish("rejected", "synthetic_destination")
			return
		}
		metadata.DstIP = ip
	}
	var expiry time.Time
	var dnsCount uint32
	family := job.request.Target.Family
	resolve := func() error {
		if metadata.Host == "" || metadata.Resolved() {
			return nil
		}
		if node, ok := resolver.DefaultHosts.Search(metadata.Host, false); ok {
			addresses := node.IPs
			if family == routing.TargetFamilyAny && len(addresses) > 0 {
				ip, _ := node.RandIP()
				addresses = []netip.Addr{ip}
			}
			for _, ip := range addresses {
				if targetVerificationMatchesFamily(ip, family) && !job.isFakeIP(ip) {
					metadata.DstIP = ip
					return nil
				}
			}
			return tunnel.ErrManualTargetUnsupported
		}
		if job.capture.resolver == nil {
			return tunnel.ErrManualTargetUnsupported
		}
		ctx, cancel := context.WithTimeout(job.ctx, 5*time.Second)
		defer cancel()
		kinds := []uint16{D.TypeA, D.TypeAAAA}
		switch family {
		case routing.TargetFamilyIPv4:
			kinds = kinds[:1]
		case routing.TargetFamilyIPv6:
			kinds = kinds[1:]
		}
		var last error
		for _, kind := range kinds {
			if dnsCount >= 4 {
				return tunnel.ErrManualTargetUnsupported
			}
			q := new(D.Msg)
			q.SetQuestion(D.Fqdn(metadata.Host), kind)
			answer, err := job.capture.resolver.ExchangeContextBounded(ctx, q, 4-dnsCount)
			if answer != nil {
				dnsCount += answer.ExchangeAttempts
			}
			if err != nil {
				last = err
				continue
			}
			ips, until, err := answer.VerificationAddresses()
			if err != nil {
				last = err
				continue
			}
			if family == routing.TargetFamilyAny {
				ips = ips[:1]
			}
			for _, ip := range ips {
				if targetVerificationMatchesFamily(ip, family) && !job.isFakeIP(ip) {
					metadata.DstIP, expiry = ip, until
					return nil
				}
			}
			return tunnel.ErrManualTargetUnsupported
		}
		return last
	}
	matched, err := tunnel.MatchManualTarget(job.ctx, metadata, resolve)
	operations.Lock()
	job.receipt.DNSExchanges = dnsCount
	operations.Unlock()
	if err != nil {
		finish("rejected", manualTargetError(err))
		return
	}
	paths := job.request.CandidateTags
	if job.request.UseRulePaths {
		paths = selectManualRulePaths(job.installed, matched.Resolution, job.request.Target)
	}
	if len(paths) == 0 {
		finish("rejected", "candidate_not_authorized")
		return
	}
	var alternate tunnel.RouteResolutionSelection
	authorizedPaths := paths
	if metadata.NetWork == C.UDP && (job.request.UseRulePaths || len(paths) == 2) {
		alternate = job.fixedQUICAlternate(matched)
		if alternate.Adapter != "" {
			if job.request.UseRulePaths {
				paths = append(paths, alternate.Adapter)
			}
			if len(paths) == 2 && paths[0] == matched.Resolution.OriginalAdapter && paths[1] == alternate.Adapter {
				authorizedPaths = paths[:1]
			} else {
				alternate = tunnel.RouteResolutionSelection{}
			}
		}
	}
	entry, ok := authorizeManualTargetCandidates(job.installed, matched.Resolution, job.request.Target, authorizedPaths)
	if !ok {
		finish("rejected", "candidate_not_authorized")
		return
	}
	if alternate.Adapter != "" {
		entry.PlanIdentitySHA256 = alternate.PlanIdentitySHA256
	}
	adapters := make(map[string]C.Proxy, len(paths))
	for _, name := range paths {
		proxy, ok := matched.Adapter(name)
		if !ok {
			finish("rejected", "adapter_unavailable")
			return
		}
		adapters[name] = proxy
	}
	// A domain-only match can require a family-specific address for the dial.
	// Resolve it after rule evaluation and candidate authorization.
	dialAddress := fixed
	if metadata.Host != "" && family != routing.TargetFamilyAny && !fixed.IsValid() {
		err = resolve()
		operations.Lock()
		job.receipt.DNSExchanges = dnsCount
		operations.Unlock()
		if err != nil {
			finish("rejected", manualTargetError(err))
			return
		}
		dialAddress = metadata.DstIP
	}
	current := func() bool {
		if !job.sourceCurrent() || !matched.Current() || dialAddress.IsValid() && job.isFakeIP(dialAddress) || !expiry.IsZero() && !time.Now().Before(expiry) {
			return false
		}
		if alternate.Adapter != "" && !job.installed.fixed.current(time.Now()) {
			return false
		}
		for name, old := range adapters {
			proxy, ok := matched.Adapter(name)
			if !ok || !reflect.TypeOf(old).Comparable() || proxy != old {
				return false
			}
		}
		return true
	}
	matchedCurrent.Store(&currentCheck{check: current})
	operations.Lock()
	job.receipt.RuleFingerprint, job.receipt.OriginalAdapter, job.receipt.ConstraintClass = matched.Resolution.RuleFingerprint, matched.Resolution.OriginalAdapter, string(entry.ConstraintClass)
	job.receipt.PlanIdentitySHA256 = entry.PlanIdentitySHA256
	if scope := job.installed.snapshot.LearningScope; scope != nil {
		job.receipt.LearningScopeIdentity, job.receipt.LearningScopeEpoch = scope.IdentitySHA256, scope.Epoch
	}
	job.receipt.TargetEpoch = entry.TargetEpoch
	if job.installed.catalog != nil {
		if row, found := tunnel.LookupRouteAuthorityBinding(matched.Resolution); found {
			if template, found := job.installed.catalog.templates[row.OriginalAdapter]; found &&
				!job.installed.catalog.excluded[catalogExecutionRowKey(row.RuleSpace, row.RuleIndex, row.RuleFingerprint, row.OriginalAdapter)] {
				job.comparisonRule = routing.TemporaryTargetRuleBinding{RuleSpace: row.RuleSpace, RuleIndex: row.RuleIndex, RuleIndexKnown: true,
					RuleFingerprint: row.RuleFingerprint, ResolutionKind: routing.RuleResolutionKind(row.ResolutionKind), OriginalPath: template.OriginalPath}
			}
		}
	}
	operations.Unlock()
	var chainsMu sync.Mutex
	chains := map[string][]string{}
	recordChain := func(path string, chain C.Chain) {
		chain = append([]string(nil), chain[:min(len(chain), 16)]...)
		chainsMu.Lock()
		chains[path] = chain
		chainsMu.Unlock()
	}
	destinationForDial := func() *C.Metadata {
		destination := matched.Metadata()
		if dialAddress.IsValid() {
			destination = destination.WithFixedDialAddress(dialAddress)
		}
		return destination
	}
	dial := func(ctx context.Context, path string, _ routing.TargetIdentity) (net.Conn, error) {
		if !current() {
			return nil, context.Canceled
		}
		proxy, ok := adapters[path]
		if !ok {
			return nil, errors.New("candidate unavailable")
		}
		// Normal checks preserve configured destination DNS. Fixed checks retain
		// rule matching and group selection by the original domain, but pass an
		// IP destination to leaf adapters. Engine still verifies domain TLS/Host.
		// The stream byte budget begins only after this adapter returns.
		conn, err := proxy.DialContext(ctx, destinationForDial())
		if conn != nil {
			recordChain(path, conn.Chains())
		}
		return conn, err
	}
	remaining := time.Until(time.UnixMilli(job.request.DeadlineUnixMS))
	if remaining < 100*time.Millisecond {
		finish("rejected", "deadline_elapsed")
		return
	}
	request := targetverify.Request{Target: job.request.Target, Paths: paths, Timeout: remaining, HTTP: job.request.HTTP, Mode: job.request.mode()}
	var results []targetverify.Result
	if metadata.NetWork == C.UDP {
		results, err = ledger.engine.VerifyQUIC(job.ctx, request, func(ctx context.Context, req targetverify.Request, base targetverify.Result,
			roots *x509.CertPool, packetReady func()) targetverify.Result {
			if ctx.Err() != nil || !current() {
				return base
			}
			validAddress := func(address netip.Addr) bool {
				return targetVerificationMatchesFamily(address, req.Target.Family) && !job.isFakeIP(address) &&
					(!dialAddress.IsValid() || address == dialAddress)
			}
			return verifyTargetQUIC(ctx, req, base, adapters[base.Path], destinationForDial(), roots, packetReady, validAddress, func(chain C.Chain) {
				recordChain(base.Path, chain)
			})
		}, current)
	} else {
		results, err = ledger.engine.Verify(job.ctx, request, dial, current)
	}
	operations.Lock()
	for _, result := range results {
		chainsMu.Lock()
		chain := append([]string{}, chains[result.Path]...)
		chainsMu.Unlock()
		if metadata.NetWork == C.UDP && (len(result.Layers) == 0 || result.Layers[0].Outcome != "returned_packet_connection") {
			chain = []string{}
		}
		job.receipt.Results = append(job.receipt.Results, targetVerificationResult{Result: result, ActualAdapter: result.Path, ActualChain: chain})
	}
	operations.Unlock()
	for ledger.engine.InFlightCalls() > 0 {
		operations.Lock()
		job.receipt.ReasonCode = "cleanup_pending"
		job.receipt.NativeCallsPending = true
		operations.Unlock()
		time.Sleep(25 * time.Millisecond)
	}
	if !current() {
		revoked.Store(true)
	}
	if err != nil {
		finish("rejected", manualTargetError(err))
		return
	}
	finish("completed", "checks_finished")
}

func targetVerificationMatchesFamily(ip netip.Addr, family routing.TargetAddressFamily) bool {
	return ip.IsValid() && (family != routing.TargetFamilyIPv4 || ip.Is4()) &&
		(family != routing.TargetFamilyIPv6 || ip.Is6() && !ip.Is4In6())
}

func authorizeManualTargetCandidates(installed *installedRoutePlanSnapshotState, resolution tunnel.RouteResolution, target routing.TargetIdentity, names []string) (manualTargetCandidateAuthority, bool) {
	// Plain checks carry no scoped comparison grant. A planning template's
	// candidates cannot authorize leaving the actual original rule outlet.
	// Scoped comparison admission uses its separately retained native actors.
	if installed == nil || len(names) != 1 || !sameRoutePlanAdapter(names[0], resolution.OriginalAdapter) {
		return manualTargetCandidateAuthority{}, false
	}
	if installed.catalog != nil {
		return authorizeManualCatalogCandidates(installed, resolution, target, names)
	}
	return authorizeManualLegacyCandidates(installed, resolution, target, names)
}

func authorizeManualLegacyCandidates(installed *installedRoutePlanSnapshotState, resolution tunnel.RouteResolution, target routing.TargetIdentity, names []string) (manualTargetCandidateAuthority, bool) {
	entry, found := installed.entriesByFingerprint[resolution.RuleFingerprint]
	if !found && !installed.snapshot.DefaultEntryAbsent && resolution.Kind == tunnel.RouteResolutionProfileFallback {
		entry, found = installed.defaultEntry, true
	}
	if !found || !sameRoutePlanAdapter(routePlanPathTag(entry.Constraint.OriginalPath), resolution.OriginalAdapter) || entry.Plan.ValidUntilUnixMS <= time.Now().UnixMilli() {
		return manualTargetCandidateAuthority{}, false
	}
	if key, err := routing.RoutePlanTargetLookupKey(resolution.RuleFingerprint, target); err == nil {
		if targeted, ok := installed.targetEntries[key]; ok {
			entry = targeted
		}
	}
	if entry.Plan.ValidUntilUnixMS <= time.Now().UnixMilli() || !sameRoutePlanAdapter(routePlanPathTag(entry.Constraint.OriginalPath), resolution.OriginalAdapter) {
		return manualTargetCandidateAuthority{}, false
	}
	allowed := map[string]bool{}
	for _, path := range entry.Scope.Candidates {
		allowed[routePlanPathTag(path)] = true
	}
	for _, name := range names {
		if !allowed[name] || entry.Constraint.Class == routing.RuleConstraintFixed && !sameRoutePlanAdapter(name, resolution.OriginalAdapter) {
			return manualTargetCandidateAuthority{}, false
		}
	}
	authority := manualTargetCandidateAuthority{ConstraintClass: entry.Constraint.Class, PlanIdentitySHA256: entry.PlanIdentitySHA256}
	if entry.Target != nil {
		authority.TargetEpoch = entry.Target.Epoch
	}
	return authority, true
}

func manualTargetError(err error) string {
	switch {
	case errors.Is(err, tunnel.ErrManualTargetRejected):
		return "rule_rejected"
	case errors.Is(err, tunnel.ErrManualTargetUnmatched):
		return "rule_unmatched"
	case errors.Is(err, tunnel.ErrManualTargetUnsupported):
		return "rule_context_unsupported"
	case errors.Is(err, targetverify.ErrBusy):
		return "capacity_exhausted"
	case errors.Is(err, targetverify.ErrRate):
		return "rate_limited"
	case errors.Is(err, targetverify.ErrInput):
		return "invalid_request"
	default:
		return "dns_" + resolver.DNSFailureKind(err)
	}
}
