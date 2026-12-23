package mihomo

import (
	"errors"
	"sync/atomic"
	"time"
	"unicode/utf8"

	"github.com/metacubex/mihomo/tunnel"
	"github.com/seanbao/netpilot/internal/appservice"
	"github.com/seanbao/netpilot/internal/model"
	"github.com/seanbao/netpilot/internal/routing"
)

// A trusted in-process Host apply/network fence installs this before traffic.
// It retains the original complete context, rather than accepting today's
// profile/network DTO when an older pending row is finally reported. This is
// observation custody only: it creates no grant, plan, lease or native actor.
type ordinaryCoreObservationBinding struct {
	self                  *ordinaryCoreObservationBinding
	owner                 *routeAuthorityOwner
	dns                   *dnsCaptureState
	profile               routing.ProfileIdentity
	configurationRevision string
	network               model.RuntimeNetworkContextObservation
	createdUnixNS         int64
	service               *appservice.Service
}

var currentOrdinaryCoreObservationBinding atomic.Pointer[ordinaryCoreObservationBinding]

func bindOrdinaryCoreObservation(profile routing.ProfileIdentity, configurationRevision string, network model.RuntimeNetworkContextObservation) (*ordinaryCoreObservationBinding, error) {
	return bindOrdinaryCoreObservationForService(profile, configurationRevision, network, nil)
}

func bindOrdinaryCoreObservationForService(profile routing.ProfileIdentity, configurationRevision string, network model.RuntimeNetworkContextObservation, service *appservice.Service) (*ordinaryCoreObservationBinding, error) {
	if profile.ID == "" || profile.ContentSHA256 == "" || configurationRevision == "" ||
		network.AndroidNetworkGeneration == 0 || network.Revision == 0 || network.DNSEpoch == 0 || network.RouteEpoch == 0 ||
		!network.IPv4Available && !network.IPv6Available || network.Transport != "wifi" && network.Transport != "cellular" && network.Transport != "ethernet" && network.Transport != "other" ||
		!operations.TryLock() {
		return nil, appservice.ErrRuntimeOrdinaryTargetObservation
	}
	defer operations.Unlock()
	return bindOrdinaryCoreObservationLocked(profile, configurationRevision, network, service)
}

func bindOrdinaryCoreObservationLocked(profile routing.ProfileIdentity, configurationRevision string, network model.RuntimeNetworkContextObservation, service *appservice.Service) (*ordinaryCoreObservationBinding, error) {
	if profile.ID == "" || profile.ContentSHA256 == "" || configurationRevision == "" || network.AndroidNetworkGeneration == 0 || network.Revision == 0 || network.DNSEpoch == 0 || network.RouteEpoch == 0 ||
		!network.IPv4Available && !network.IPv6Available || network.Transport != "wifi" && network.Transport != "cellular" && network.Transport != "ethernet" && network.Transport != "other" {
		return nil, appservice.ErrRuntimeOrdinaryTargetObservation
	}
	owner, dns := currentRouteAuthorityOwner.Load(), dnsCapture
	if owner == nil || dns == nil || dns.revoked.Load() || !owner.currentLocked() ||
		dns.source.OwnerEpoch != owner.OwnerEpoch || dns.source.ArtifactSHA256 != owner.ArtifactSHA256 ||
		dns.source.AndroidNetworkGeneration != network.AndroidNetworkGeneration || dns.source.NetworkGeneration != network.Revision || dns.source.DNSEpoch != network.DNSEpoch {
		return nil, appservice.ErrRuntimeOrdinaryTargetObservation
	}
	if prior := currentOrdinaryCoreObservationBinding.Load(); prior != nil && prior.self == prior && prior.owner == owner && prior.dns == dns &&
		prior.profile == profile && prior.configurationRevision == configurationRevision && prior.network == network && prior.service == service {
		return prior, nil // Identical publication never rebases the capture time.
	}
	b := &ordinaryCoreObservationBinding{owner: owner, dns: dns, profile: profile, configurationRevision: configurationRevision, network: network, createdUnixNS: time.Now().UnixNano(), service: service}
	b.self = b
	currentOrdinaryCoreObservationBinding.Store(b)
	return b, nil
}

func (b *ordinaryCoreObservationBinding) current() bool {
	return b.checkCurrent() == nil
}

func (b *ordinaryCoreObservationBinding) checkCurrent() error {
	if b == nil || b.self != b || currentOrdinaryCoreObservationBinding.Load() != b {
		return appservice.ErrRuntimeOrdinaryTargetObservation
	}
	return checkObservationOwner(b.owner, b.dns)
}

// This adapter can only retain an existing private pending Native row. The
// Core source's profile/configuration still needs its independent artifact
// issuance join; copying source facts is not that join or route permission.
type ordinaryCoreObservationWitness struct {
	self     *ordinaryCoreObservationWitness
	batch    *RouteAttemptObservationBatchWitness
	row      *tunnel.RouteAttemptObservationWitness
	index    int
	original RouteAttemptObservationRowSourceFacts
	binding  *ordinaryCoreObservationBinding
	source   appservice.RuntimeOrdinaryTargetObservationSource
	facts    appservice.RuntimeOrdinaryTargetObservationFacts
}

func (*ordinaryCoreObservationWitness) MarshalJSON() ([]byte, error) {
	return nil, errors.New("ordinary Core observation is private custody")
}
func (*ordinaryCoreObservationWitness) UnmarshalJSON([]byte) error {
	return errors.New("ordinary Core observation cannot be restored")
}
func (w *ordinaryCoreObservationWitness) Current() bool {
	return w.CheckCurrent() == nil
}

func (w *ordinaryCoreObservationWitness) CheckCurrent() error {
	if w == nil || w.self != w || w.binding == nil || w.binding.self != w.binding || currentOrdinaryCoreObservationBinding.Load() != w.binding ||
		w.batch == nil || w.index < 0 || w.index >= len(w.batch.facts.Entries) {
		return appservice.ErrRuntimeOrdinaryTargetObservation
	}
	entry := &w.batch.facts.Entries[w.index]
	// The binding and the original pending row must name the very same
	// owner/DNS objects. Once joined, one live check covers both references.
	if entry.witness != w.row || entry.owner != w.binding.owner || entry.dns != w.binding.dns {
		return appservice.ErrRuntimeOrdinaryTargetObservation
	}
	if err := w.batch.checkRowNativeCurrent(w.index); err != nil {
		return err
	}
	if entry.sourceFacts() != w.original || currentOrdinaryCoreObservationBinding.Load() != w.binding {
		return appservice.ErrRuntimeOrdinaryTargetObservation
	}
	return nil
}
func (w *ordinaryCoreObservationWitness) Source() appservice.RuntimeOrdinaryTargetObservationSource {
	if w == nil || w.self != w {
		return appservice.RuntimeOrdinaryTargetObservationSource{}
	}
	return w.source
}
func (w *ordinaryCoreObservationWitness) Facts() appservice.RuntimeOrdinaryTargetObservationFacts {
	if w == nil || w.self != w {
		return appservice.RuntimeOrdinaryTargetObservationFacts{}
	}
	facts := w.facts
	facts.Event.AdapterChain = append([]string(nil), facts.Event.AdapterChain...)
	if facts.UID != nil {
		uid := *facts.UID
		facts.UID = &uid
	}
	return facts
}

// Build the detached candidate from the original frozen occurrence. Reject
// a conclusively replaced owner or expired source here so it cannot block
// unrelated rows. This grants no authority: Core performs the live check
// when taking the candidate, then on both sides of the actual transaction.
// In particular a transient read collision cannot be a rejection receipt.
func prepareOrdinaryCoreObservation(batch *RouteAttemptObservationBatchWitness, index int, binding *ordinaryCoreObservationBinding) (*ordinaryCoreObservationWitness, error) {
	if binding == nil || binding.self != binding || currentOrdinaryCoreObservationBinding.Load() != binding || !batch.pendingCurrent() || index < 0 || index >= len(batch.facts.Entries) {
		return nil, appservice.ErrRuntimeOrdinaryTargetObservation
	}
	retained := &batch.facts.Entries[index]
	row := retained.witness
	if retained.owner == nil || retained.dns == nil || !row.Authentic() ||
		retained.owner != binding.owner || retained.dns != binding.dns || retained.dns.revoked.Load() ||
		currentRouteAuthorityOwner.Load() != retained.owner {
		return nil, appservice.ErrRuntimeOrdinaryTargetObservation
	}
	original := retained.sourceFacts()
	match := original.Match
	if time.Now().UnixMilli() >= match.ValidUntilUnixMS || ordinaryObservationSourceReplaced(match.Authority) {
		return nil, appservice.ErrRuntimeOrdinaryTargetObservation
	}
	observation := row.Facts()
	if observation.StartedUnixNS < binding.createdUnixNS {
		return nil, appservice.ErrRuntimeOrdinaryTargetObservation
	}
	source := appservice.RuntimeOrdinaryTargetObservationSource{Profile: binding.profile, ConfigurationRevision: binding.configurationRevision,
		NetworkContext: binding.network, DNSContextID: original.DNSContextID, IssuedAtUnixMS: match.ObservedAtUnixMS, ValidUntilUnixMS: match.ValidUntilUnixMS,
		Publication: appservice.RuntimeCatalogPublication{OwnerEpoch: original.OwnerEpoch, ArtifactSHA256: original.ArtifactSHA256,
			NativeEpoch: match.Authority.NativeEpoch, RuleRevision: match.Authority.RuleRevision, ProxyRevision: match.Authority.ProxyRevision}}
	if binding.network.AndroidNetworkGeneration != original.AndroidNetworkGeneration ||
		binding.network.Revision != original.NetworkGeneration || binding.network.DNSEpoch != original.DNSEpoch {
		return nil, appservice.ErrRuntimeOrdinaryTargetObservation
	}
	// Public DTO conversion is only a detached copy of this retained row.
	// Admission still calls Current on the same private batch and row.
	event := runtimeTargetEventFromDetachedAttempt(observation)
	event.OwnerEpoch, event.NativeEpoch = original.OwnerEpoch, match.Authority.NativeEpoch
	event.RuleSpace, event.RuleIndex, event.RuleIndexKnown = match.RuleSpace, match.RuleIndex, true
	event.RuleFingerprint, event.RuleRevision, event.ProxyRevision = match.RuleFingerprint, match.Authority.RuleRevision, match.Authority.ProxyRevision
	event.OriginalAdapter = match.OriginalAdapter
	event.RuleType, event.RuleProviderName = match.RuleType, match.RuleProviderName
	// The original match does not bind a provider-content revision.
	event.RuleProviderRevision = ""
	facts := appservice.RuntimeOrdinaryTargetObservationFacts{Event: event, InboundID: match.ContextIdentitySHA256}
	// UID presence is not supplied by the current Native source fact. Do not
	// label an ambiguous zero/default UID as an identified application.
	if matched, ok := row.MatchedDatagram(); ok {
		facts.MatchedDatagram, facts.PeerIP, facts.PeerPort = true, matched.PeerIP, matched.PeerPort
		facts.SentBytes, facts.ReceivedBytes = matched.SentBytes, matched.ReceivedBytes
	}
	w := &ordinaryCoreObservationWitness{batch: batch, row: row, index: index, original: original, binding: binding, source: source, facts: facts}
	w.self = w
	return w, nil
}

// The caller owns the detached facts returned by row.Facts(). An empty
// adapter chain is omitted in the Native JSON representation.
func runtimeTargetEventFromDetachedAttempt(o tunnel.RouteAttemptObservation) appservice.RuntimeTargetEvent {
	chain := o.AdapterChain
	if len(chain) == 0 {
		chain = nil
	}
	for i, adapter := range chain {
		chain[i] = runtimeTargetEventText(adapter)
	}
	return appservice.RuntimeTargetEvent{
		TransferTrialIdentitySHA256:       runtimeTargetEventText(o.TransferTrialIdentitySHA256),
		PersistentRecordID:                runtimeTargetEventText(o.PersistentRecordID),
		PersistentRecordRevision:          o.PersistentRecordRevision,
		PersistentExecutionIdentitySHA256: runtimeTargetEventText(o.PersistentExecutionIdentitySHA256),
		PersistentRoutesEpoch:             o.PersistentRoutesEpoch,
		RouteSelectionKind:                runtimeTargetEventText(o.RouteSelectionKind),
		TemporaryRecordID:                 runtimeTargetEventText(o.TemporaryRecordID),
		TemporaryRecordRevision:           o.TemporaryRecordRevision,
		TemporaryExecutionIdentitySHA256:  runtimeTargetEventText(o.TemporaryExecutionIdentitySHA256),
		TemporaryRoutesEpoch:              o.TemporaryRoutesEpoch,
		CatalogIdentitySHA256:             runtimeTargetEventText(o.CatalogIdentitySHA256),
		TemplateIdentitySHA256:            runtimeTargetEventText(o.TemplateIdentitySHA256),
		RuleSpace:                         runtimeTargetEventText(o.RuleSpace),
		RuleIndex:                         o.RuleIndex,
		RuleIndexKnown:                    o.RuleIndexKnown,
		NativeEpoch:                       o.NativeEpoch,
		RuleRevision:                      runtimeTargetEventText(o.RuleRevision),
		ProxyRevision:                     runtimeTargetEventText(o.ProxyRevision),
		OwnerEpoch:                        runtimeTargetEventText(o.OwnerEpoch),
		SchemaVersion:                     o.SchemaVersion,
		AttemptID:                         runtimeTargetEventText(o.AttemptID),
		Stage:                             runtimeTargetEventText(o.Stage),
		Host:                              runtimeTargetEventText(o.Host),
		HostSource:                        runtimeTargetEventText(o.HostSource),
		HostConfidence:                    runtimeTargetEventText(o.HostConfidence),
		DNSValidUntilUnixMS:               o.DNSValidUntilUnixMS,
		OriginalIP:                        runtimeTargetEventText(o.OriginalIP),
		DestinationIsFakeIP:               o.DestinationIsFakeIP,
		DestinationIP:                     runtimeTargetEventText(o.DestinationIP),
		DestinationPort:                   o.DestinationPort,
		Transport:                         runtimeTargetEventText(o.Transport),
		InboundType:                       runtimeTargetEventText(o.InboundType),
		ResolutionKind:                    runtimeTargetEventText(o.ResolutionKind),
		ResolutionMode:                    runtimeTargetEventText(o.ResolutionMode),
		RuleFingerprint:                   runtimeTargetEventText(o.RuleFingerprint),
		OriginalAdapter:                   runtimeTargetEventText(o.OriginalAdapter),
		PlanIdentity:                      runtimeTargetEventText(o.PlanIdentity),
		PlanGeneration:                    o.PlanGeneration,
		TargetScopeIdentity:               runtimeTargetEventText(o.TargetScopeIdentity),
		TargetScopeEpoch:                  o.TargetScopeEpoch,
		TargetEpoch:                       o.TargetEpoch,
		CandidateAdapter:                  runtimeTargetEventText(o.CandidateAdapter),
		ActualAdapter:                     runtimeTargetEventText(o.ActualAdapter),
		AdapterChain:                      chain,
		StartedUnixNS:                     o.StartedUnixNS,
		ObservedUnixNS:                    o.ObservedUnixNS,
		EndedUnixNS:                       o.EndedUnixNS,
		ElapsedNS:                         o.ElapsedNS,
		DialOutcome:                       runtimeTargetEventText(o.DialOutcome),
		FailureKind:                       runtimeTargetEventText(o.FailureKind),
		ContextState:                      runtimeTargetEventText(o.ContextState),
		Disposition:                       runtimeTargetEventText(o.Disposition),
		CancellationReason:                runtimeTargetEventText(o.CancellationReason),
		ConnectionCloseRequested:          o.ConnectionCloseRequested,
		CloseFailureKind:                  runtimeTargetEventText(o.CloseFailureKind),
		IdentityOmitted:                   o.IdentityOmitted,
	}
}

// Match the wire representation for malformed UTF-8, replacing each
// invalid byte while reusing valid strings directly.
func runtimeTargetEventText(value string) string {
	if utf8.ValidString(value) {
		return value
	}
	return string([]rune(value))
}
