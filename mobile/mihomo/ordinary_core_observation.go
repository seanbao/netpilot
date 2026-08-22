package mihomo

import (
	"encoding/json"
	"errors"
	"reflect"
	"sync/atomic"
	"time"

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
	return b != nil && b.self == b && currentOrdinaryCoreObservationBinding.Load() == b && observationOwnerCurrent(b.owner, b.dns)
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
	if w == nil || w.self != w || w.batch == nil || !w.binding.current() || !w.batch.rowNativeCurrent(w.index) {
		return false
	}
	rows := w.batch.Rows()
	source, ok := w.batch.rowSourceFacts(w.index)
	return ok && w.index >= 0 && w.index < len(rows) && rows[w.index] == w.row && reflect.DeepEqual(source, w.original) && w.row.NativeCurrent()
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

func prepareOrdinaryCoreObservation(batch *RouteAttemptObservationBatchWitness, index int, binding *ordinaryCoreObservationBinding) (*ordinaryCoreObservationWitness, error) {
	if batch == nil || !binding.current() || !batch.rowNativeCurrent(index) {
		return nil, appservice.ErrRuntimeOrdinaryTargetObservation
	}
	rows := batch.Rows()
	if index < 0 || index >= len(rows) {
		return nil, appservice.ErrRuntimeOrdinaryTargetObservation
	}
	original, ok := batch.rowSourceFacts(index)
	if !ok {
		return nil, appservice.ErrRuntimeOrdinaryTargetObservation
	}
	row := rows[index]
	match := original.Match
	retained := batch.facts.Entries[index]
	if retained.owner != binding.owner || retained.dns != binding.dns || row.Facts().StartedUnixNS < binding.createdUnixNS {
		return nil, appservice.ErrRuntimeOrdinaryTargetObservation
	}
	source := appservice.RuntimeOrdinaryTargetObservationSource{Profile: binding.profile, ConfigurationRevision: binding.configurationRevision,
		NetworkContext: binding.network, DNSContextID: original.DNSContextID, IssuedAtUnixMS: match.ObservedAtUnixMS, ValidUntilUnixMS: match.ValidUntilUnixMS,
		Publication: appservice.RuntimeCatalogPublication{OwnerEpoch: original.OwnerEpoch, ArtifactSHA256: original.ArtifactSHA256,
			NativeEpoch: match.Authority.NativeEpoch, RuleRevision: match.Authority.RuleRevision, ProxyRevision: match.Authority.ProxyRevision}}
	if source.Publication.OwnerEpoch != original.OwnerEpoch || source.Publication.ArtifactSHA256 != original.ArtifactSHA256 ||
		source.Publication.NativeEpoch != match.Authority.NativeEpoch || source.Publication.RuleRevision != match.Authority.RuleRevision || source.Publication.ProxyRevision != match.Authority.ProxyRevision ||
		source.DNSContextID != original.DNSContextID || source.NetworkContext.AndroidNetworkGeneration != original.AndroidNetworkGeneration ||
		source.NetworkContext.Revision != original.NetworkGeneration || source.NetworkContext.DNSEpoch != original.DNSEpoch ||
		source.IssuedAtUnixMS != match.ObservedAtUnixMS || source.ValidUntilUnixMS != match.ValidUntilUnixMS {
		return nil, appservice.ErrRuntimeOrdinaryTargetObservation
	}
	// Public DTO conversion is only a detached copy of this retained row.
	// Admission still calls Current on the same private batch and row.
	raw, err := json.Marshal(row.Facts())
	if err != nil {
		return nil, err
	}
	var event appservice.RuntimeTargetEvent
	if err := json.Unmarshal(raw, &event); err != nil {
		return nil, err
	}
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
	if !w.Current() {
		return nil, appservice.ErrRuntimeOrdinaryTargetObservation
	}
	return w, nil
}
