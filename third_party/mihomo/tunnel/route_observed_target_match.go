package tunnel

import (
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"sync/atomic"
	"time"

	"github.com/metacubex/mihomo/common/ruleauthority"
	C "github.com/metacubex/mihomo/constant"
)

// This observation is minted only immediately after an ordinary native match.
// Its private metadata includes the real UID/inbound/subrule context; a public
// target, diagnostic JSON or caller-supplied ordinal cannot manufacture it.
// It authorizes neither a new predicate match nor any outbound allocation.
type RouteObservedTargetMatch struct {
	metadata     *C.Metadata
	rule         C.Rule
	root         C.Proxy
	resolution   RouteResolution
	binding      RouteAuthorityRuleFacts
	reference    string
	observed     time.Time
	retired      atomic.Bool
	settledTCP   atomic.Pointer[RouteObservedTCPAttempt]
	completedTCP atomic.Pointer[RouteObservedTCPAttempt]
}

type RouteObservedTargetMatchFacts struct {
	Reference                          string
	ObservedAtUnixMS, ValidUntilUnixMS int64
	Resolution                         RouteResolution
	Binding                            RouteAuthorityRuleFacts
}

// Clones and Pure dialing metadata retain these actual match-time facts. A
// same-target actor cannot borrow another UID, inbound or subrule occurrence.
func (m *RouteObservedTargetMatch) matchesOriginalOccurrence(metadata *C.Metadata) bool {
	if m == nil || m.metadata == nil || metadata == nil {
		return false
	}
	original := m.metadata
	return metadata.RouteTargetIdentity() == original.RouteTargetIdentity() && metadata.NetWork == original.NetWork &&
		metadata.DstPort == original.DstPort && metadata.Type == original.Type && metadata.Uid == original.Uid &&
		metadata.InName == original.InName && metadata.InUser == original.InUser && metadata.InIP == original.InIP && metadata.InPort == original.InPort &&
		metadata.SpecialRules == original.SpecialRules && metadata.SpecialProxy == original.SpecialProxy &&
		metadata.SrcIP == original.SrcIP && metadata.SrcPort == original.SrcPort && metadata.Process == original.Process && metadata.ProcessPath == original.ProcessPath
}

func (*RouteObservedTargetMatch) MarshalJSON() ([]byte, error) { return nil, errRouteNativeBindingJSON }
func (*RouteObservedTargetMatch) UnmarshalJSON([]byte) error   { return errRouteNativeBindingJSON }

func (m *RouteObservedTargetMatch) Facts() RouteObservedTargetMatchFacts {
	if m == nil {
		return RouteObservedTargetMatchFacts{}
	}
	return RouteObservedTargetMatchFacts{Reference: m.reference, ObservedAtUnixMS: m.observed.UnixMilli(),
		ValidUntilUnixMS: m.observed.Add(30 * time.Second).UnixMilli(), Resolution: m.resolution, Binding: m.binding}
}

func (m *RouteObservedTargetMatch) Current() (ok bool) {
	defer func() {
		if recover() != nil {
			ok = false
		}
	}()
	if m == nil || m.retired.Load() || m.metadata == nil || m.rule == nil || m.root == nil || m.reference == "" {
		return false
	}
	now := time.Now()
	if now.Before(m.observed) || !now.Before(m.observed.Add(30*time.Second)) || !ruleauthority.IsCurrent(m.resolution.AuthoritySource) || Mode() != Rule {
		m.retired.Store(true)
		return false
	}
	if !configMux.TryRLock() {
		return false
	}
	actualRules := rules
	if sub, exists := subRules[m.metadata.SpecialRules]; exists {
		actualRules = sub
	}
	valid := int(m.resolution.RuleIndex) < len(actualRules) && actualRules[m.resolution.RuleIndex] == m.rule
	configMux.RUnlock()
	if !valid {
		m.retired.Store(true)
		return false
	}
	actual, valid := LookupRouteAuthorityBinding(m.resolution)
	if !valid || actual != m.binding {
		m.retired.Store(true)
		return false
	}
	return ruleauthority.IsCurrent(m.resolution.AuthoritySource) && !m.retired.Load()
}

type routeObservedTargetMatchObserverHolder struct {
	observe func(*RouteObservedTargetMatch)
}

var installedObservedTargetMatchObserver atomic.Pointer[routeObservedTargetMatchObserverHolder]
var observedTargetMatchSequence atomic.Uint64
var observedTargetMatchProcess = func() string {
	var nonce [16]byte
	if _, err := rand.Read(nonce[:]); err != nil {
		return ""
	}
	return hex.EncodeToString(nonce[:])
}()

// An independent optional trusted observation lane. It does not replace the
// ordinary diagnostic observer or selector. The callback must be bounded and
// nonblocking, and cannot run Core writes, DNS/process lookup, probes or I/O.
func SetRouteObservedTargetMatchObserver(observer func(*RouteObservedTargetMatch)) {
	if observer == nil {
		installedObservedTargetMatchObserver.Store(nil)
		return
	}
	installedObservedTargetMatchObserver.Store(&routeObservedTargetMatchObserverHolder{observe: observer})
}

func observeActualTargetMatch(metadata *C.Metadata, root C.Proxy, rule C.Rule, resolution RouteResolution) (observed *RouteObservedTargetMatch) {
	defer func() { _ = recover() }()
	holder := installedObservedTargetMatchObserver.Load()
	if holder == nil || holder.observe == nil || metadata == nil || root == nil || rule == nil || observedTargetMatchProcess == "" ||
		resolution.Mode != Rule.String() || !resolution.RuleIndexKnown || resolution.AuthoritySource.NativeEpoch == 0 {
		return
	}
	binding, ok := LookupRouteAuthorityBinding(resolution)
	if !ok {
		return
	}
	sequence := observedTargetMatchSequence.Add(1)
	if sequence == 0 {
		return
	}
	m := &RouteObservedTargetMatch{metadata: metadata.Clone(), rule: rule, root: root, resolution: resolution, binding: binding,
		reference: fmt.Sprintf("native-target-match-v1:%s:%d", observedTargetMatchProcess, sequence), observed: time.Now()}
	if m.Current() {
		holder.observe(m)
		return m
	}
	return nil
}
