package mihomo

import (
	"container/heap"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"reflect"
	"sort"
	"sync"
	"time"

	"github.com/metacubex/mihomo/common/ruleauthority"
	"github.com/metacubex/mihomo/tunnel"
	"github.com/seanbao/netpilot/internal/appservice"
	"github.com/seanbao/netpilot/internal/routing"
)

const maxNativeObservedTargetMatches = 256

type nativeObservedTargetMatch struct {
	reference      string
	orderIndex     [2]int
	native         *tunnel.RouteObservedTargetMatch
	owner          *routeAuthorityOwner
	dns            *dnsCaptureState
	target         routing.TargetDescriptor
	seen, deadline time.Time
	// Parent-bound captures are minted once. Neither an ordinary read nor a
	// parent recapture can change the original observed lifetime or DNS lease.
	captures map[string]*appservice.RuntimeEnhancementTargetCapture
}

var nativeTargetMatchRetention = newNativeTargetMatchTable()

const (
	nativeTargetBySeen = iota
	nativeTargetByDeadline
)

type nativeTargetMatchHeap struct {
	order int
	rows  []*nativeObservedTargetMatch
}

func (h nativeTargetMatchHeap) Len() int { return len(h.rows) }
func (h nativeTargetMatchHeap) Less(i, j int) bool {
	a, b := h.rows[i], h.rows[j]
	left, right := a.seen, b.seen
	if h.order == nativeTargetByDeadline {
		left, right = a.deadline, b.deadline
	}
	if left.Equal(right) {
		return a.reference < b.reference
	}
	return left.Before(right)
}
func (h nativeTargetMatchHeap) Swap(i, j int) {
	h.rows[i], h.rows[j] = h.rows[j], h.rows[i]
	h.rows[i].orderIndex[h.order], h.rows[j].orderIndex[h.order] = i, j
}
func (h *nativeTargetMatchHeap) Push(value any) {
	row := value.(*nativeObservedTargetMatch)
	row.orderIndex[h.order] = len(h.rows)
	h.rows = append(h.rows, row)
}
func (h *nativeTargetMatchHeap) Pop() any {
	i := len(h.rows) - 1
	row := h.rows[i]
	h.rows[i] = nil
	h.rows = h.rows[:i]
	return row
}

// Admission uses two bounded orders because DNS can shorten a newer match's
// deadline independently of its original observation order. Each heap walks
// at most eight levels, and every expired row is removed once.
type nativeTargetMatchTable struct {
	// Only the bounded indexes and lazy captures. Never call out to Core,
	// Native, state or operations while holding this lock. An ingress hook
	// must not queue behind control work or exclude concurrent route checks.
	mu          sync.RWMutex
	byReference map[string]*nativeObservedTargetMatch
	seen        nativeTargetMatchHeap
	deadline    nativeTargetMatchHeap
	owner       *routeAuthorityOwner
	dns         *dnsCaptureState
}

func (table *nativeTargetMatchTable) lookup(ref, key string) (*nativeObservedTargetMatch, *appservice.RuntimeEnhancementTargetCapture) {
	table.mu.RLock()
	defer table.mu.RUnlock()
	row := table.byReference[ref]
	if row == nil {
		return nil, nil
	}
	return row, row.captures[key]
}

func (table *nativeTargetMatchTable) publish(row *nativeObservedTargetMatch, key string, capture appservice.RuntimeEnhancementTargetCapture) (appservice.RuntimeEnhancementTargetCapture, error) {
	table.mu.Lock()
	defer table.mu.Unlock()
	if table.byReference[row.reference] != row || time.Now().UnixMilli() >= capture.ValidUntilUnixMS {
		return appservice.RuntimeEnhancementTargetCapture{}, errRouteAuthorityReadStale
	}
	// Concurrent requests for one parent must see exactly the first issuance.
	if old := row.captures[key]; old != nil {
		return *old, nil
	}
	if len(row.captures) >= 16 {
		return appservice.RuntimeEnhancementTargetCapture{}, errRouteAuthorityReadCapacity
	}
	if row.captures == nil {
		row.captures = make(map[string]*appservice.RuntimeEnhancementTargetCapture)
	}
	row.captures[key] = &capture
	return capture, nil
}

func newNativeTargetMatchTable() nativeTargetMatchTable {
	return nativeTargetMatchTable{
		byReference: make(map[string]*nativeObservedTargetMatch, maxNativeObservedTargetMatches),
		seen:        nativeTargetMatchHeap{order: nativeTargetBySeen, rows: make([]*nativeObservedTargetMatch, 0, maxNativeObservedTargetMatches)},
		deadline:    nativeTargetMatchHeap{order: nativeTargetByDeadline, rows: make([]*nativeObservedTargetMatch, 0, maxNativeObservedTargetMatches)},
	}
}

func (table *nativeTargetMatchTable) remove(row *nativeObservedTargetMatch) {
	delete(table.byReference, row.reference)
	heap.Remove(&table.seen, row.orderIndex[nativeTargetBySeen])
	heap.Remove(&table.deadline, row.orderIndex[nativeTargetByDeadline])
}

func (table *nativeTargetMatchTable) retain(row *nativeObservedTargetMatch, now time.Time) {
	if table.owner != row.owner || table.dns != row.dns {
		clear(table.byReference)
		clear(table.seen.rows)
		clear(table.deadline.rows)
		table.seen.rows, table.deadline.rows = table.seen.rows[:0], table.deadline.rows[:0]
		table.owner, table.dns = row.owner, row.dns
	}
	for table.deadline.Len() != 0 && !now.Before(table.deadline.rows[0].deadline) {
		table.remove(table.deadline.rows[0])
	}
	// Preserve capacity eviction before replacement, including a repeated ref.
	if len(table.byReference) >= maxNativeObservedTargetMatches {
		table.remove(table.seen.rows[0])
	}
	if previous := table.byReference[row.reference]; previous != nil {
		table.remove(previous)
	}
	table.byReference[row.reference] = row
	heap.Push(&table.seen, row)
	heap.Push(&table.deadline, row)
}

// Control-lane custody join, called only with operations held. This reads the
// original native atomically settled adapter attempt and never re-matches a
// public target, replaces original UID/subrule metadata, or renews seen+30s.
// It is not yet a temporary preparation/install or complete-chain authority.
func nativeObservedTargetSettlementLocked(observed *nativeObservedTargetMatch) (*tunnel.RouteObservedTCPAttempt, bool) {
	if observed == nil || observed.native == nil || observed.owner == nil || observed.owner != currentRouteAuthorityOwner.Load() ||
		observed.dns == nil || observed.dns != dnsCapture || observed.dns.revoked.Load() || !time.Now().Before(observed.deadline) ||
		!observed.owner.currentLocked() || !observed.native.NativeCurrent() {
		return nil, false
	}
	attempt := observed.native.SettledTCPAttempt()
	if !observed.native.SettledTCPChainCurrent(attempt) || attempt.Facts().ObservationReference != observed.native.Facts().Reference {
		return nil, false
	}
	return attempt, true
}

func recordNativeObservedTargetMatch(native *tunnel.RouteObservedTargetMatch) {
	if native == nil {
		return
	}
	facts := native.Facts()
	target, err := routeResolutionTarget(facts.Resolution, facts.ObservedAtUnixMS)
	if err != nil || !native.Current() || !operations.TryRLock() {
		return
	}
	defer operations.RUnlock()
	owner, dns := currentRouteAuthorityOwner.Load(), dnsCapture
	if checkObservationOwnerLocked(owner, dns) != nil ||
		facts.Resolution.AuthoritySource != currentRouteNativeSource() || dns.source.OwnerEpoch != owner.OwnerEpoch || dns.source.ArtifactSHA256 != owner.ArtifactSHA256 {
		return
	}
	deadline := time.UnixMilli(facts.ValidUntilUnixMS)
	if target.DNSValidUntilUnixMS != 0 && target.DNSValidUntilUnixMS < deadline.UnixMilli() {
		deadline = time.UnixMilli(target.DNSValidUntilUnixMS)
	}
	row := &nativeObservedTargetMatch{reference: facts.Reference, native: native, owner: owner, dns: dns, target: target,
		seen: time.UnixMilli(facts.ObservedAtUnixMS), deadline: deadline}
	if !nativeTargetMatchRetention.mu.TryLock() {
		return
	}
	defer nativeTargetMatchRetention.mu.Unlock()
	if now := time.Now(); now.Before(deadline) && !now.Before(row.seen) {
		nativeTargetMatchRetention.retain(row, now)
	}
}

func currentRouteNativeSource() (source ruleauthority.Source) { return ruleauthority.Read().Source() }

func targetCaptureParentCurrent(ctx context.Context, catalogID, enhancementID string, publication appservice.RuntimeCatalogPublication) (*routeNativeInspectionSession, bool) {
	return targetCaptureParentCurrentForSession(ctx, currentRouteNativeInspection, catalogID, enhancementID, publication)
}

func targetCaptureParentCurrentForSession(ctx context.Context, parent *routeNativeInspectionSession, catalogID, enhancementID string, publication appservice.RuntimeCatalogPublication) (*routeNativeInspectionSession, bool) {
	if ctx == nil || ctx.Err() != nil {
		return nil, false
	}
	if parent == nil || parent.header.CatalogCaptureID != catalogID || parent.header.CaptureID != enhancementID || parent.owner == nil ||
		parent.header.OwnerEpoch != publication.OwnerEpoch || parent.header.LoadedArtifactSHA256 != publication.ArtifactSHA256 ||
		parent.header.Source.NativeEpoch != publication.NativeEpoch || parent.header.Source.RuleRevision != publication.RuleRevision || parent.header.Source.ProxyRevision != publication.ProxyRevision ||
		!parent.currentLocked() {
		return nil, false
	}
	return parent, true
}

func nativeTargetMatchCurrentLocked(observed *nativeObservedTargetMatch, parent *routeNativeInspectionSession) bool {
	return observed != nil && observed.native != nil && observed.owner == parent.owner && observed.owner == currentRouteAuthorityOwner.Load() &&
		observed.dns != nil && observed.dns == dnsCapture && !observed.dns.revoked.Load() && time.Now().Before(observed.deadline) &&
		observed.native.Current() && observed.native.Facts().Resolution.AuthoritySource == parent.header.Source && observed.owner.currentLocked()
}

func nativeTargetCaptureLocked(ctx context.Context, req appservice.RuntimeEnhancementTargetCaptureRequest) (appservice.RuntimeEnhancementTargetCapture, error) {
	return nativeTargetCaptureForSessionLocked(ctx, currentRouteNativeInspection, req)
}

func nativeTargetCaptureForSessionLocked(ctx context.Context, session *routeNativeInspectionSession, req appservice.RuntimeEnhancementTargetCaptureRequest) (appservice.RuntimeEnhancementTargetCapture, error) {
	var zero appservice.RuntimeEnhancementTargetCapture
	parent, ok := targetCaptureParentCurrentForSession(ctx, session, req.CatalogCaptureID, req.EnhancementCaptureID, req.Publication)
	key := req.CatalogCaptureID + "\x00" + req.EnhancementCaptureID
	observed, old := nativeTargetMatchRetention.lookup(req.ObservationReference, key)
	if !ok || !nativeTargetMatchCurrentLocked(observed, parent) || observed.target.Identity != req.Target {
		return zero, errRouteAuthorityReadStale
	}
	if old != nil {
		if time.Now().UnixMilli() >= old.ValidUntilUnixMS {
			return zero, errRouteAuthorityReadStale
		}
		return *old, nil
	}
	facts := observed.native.Facts()
	rows, err := parent.catalog.catalog.Page(int(facts.Binding.BindingOrdinal), 1)
	if err != nil || len(rows) != 1 || rows[0].RouteAuthorityRuleFacts != facts.Binding {
		return zero, errRouteAuthorityReadStale
	}
	row := rows[0]
	now := time.Now()
	until := min(observed.deadline.UnixMilli(), parent.header.ValidUntilUnixMS)
	if now.UnixMilli() < parent.header.IssuedAtUnixMS || now.UnixMilli() >= until {
		return zero, errRouteAuthorityReadStale
	}
	sum := sha256.Sum256([]byte("netpilot/native-target-capture/v1\x00" + req.ObservationReference + "\x00" + key))
	capture := appservice.RuntimeEnhancementTargetCapture{SchemaVersion: 1, CaptureID: "native-target-capture-v1:" + hex.EncodeToString(sum[:]),
		CatalogCaptureID: req.CatalogCaptureID, EnhancementCaptureID: req.EnhancementCaptureID, Publication: req.Publication, ObservationReference: req.ObservationReference,
		IssuedAtUnixMS: now.UnixMilli(), ValidUntilUnixMS: until, Complete: true, Target: observed.target, DNSContextID: observed.dns.source.DNSContextID,
		Rule: appservice.RuntimeCatalogNativeRule{BindingOrdinal: row.BindingOrdinal, RuleKind: row.RuleKind, RuleValue: row.RuleValue, RuleDescriptorKnown: row.RuleDescriptorKnown, RuleProviderSemanticSHA256: row.RuleProviderSemanticSHA256,
			RuleSpace: row.RuleSpace, RuleIndex: row.RuleIndex, RuleFingerprint: row.RuleFingerprint, ResolutionKind: routing.RuleResolutionKind(row.ResolutionKind),
			OriginalAdapter: row.OriginalAdapter, AdapterKind: row.AdapterKind, AdapterIsGroup: row.AdapterIsGroup, Disposition: routing.RouteCatalogDisposition(row.Disposition), Disabled: row.Disabled,
			Dependencies: make([]routing.RouteCatalogDependency, 0, len(row.Dependencies))}}
	for _, d := range row.Dependencies {
		capture.Rule.Dependencies = append(capture.Rule.Dependencies, routing.RouteCatalogDependency{Kind: routing.RouteCatalogDependencyKind(d.Kind), Name: d.Name, Revision: d.Revision, Available: d.Available})
	}
	if ctx.Err() != nil || !nativeTargetMatchCurrentLocked(observed, parent) {
		return zero, errRouteAuthorityReadStale
	}
	return nativeTargetMatchRetention.publish(observed, key, capture)
}

func ReadRuntimeEnhancementTargetCapture(ctx context.Context, req appservice.RuntimeEnhancementTargetCaptureRequest) (appservice.RuntimeEnhancementTargetCapture, error) {
	if ctx == nil || ctx.Err() != nil || !operations.TryRLock() {
		return appservice.RuntimeEnhancementTargetCapture{}, errRouteAuthorityReadStale
	}
	defer operations.RUnlock()
	capture, err := nativeTargetCaptureLocked(ctx, req)
	capture.Rule.Dependencies = append([]routing.RouteCatalogDependency{}, capture.Rule.Dependencies...)
	return capture, err
}

func ValidateRuntimeEnhancementTargetCapture(ctx context.Context, capture appservice.RuntimeEnhancementTargetCapture) error {
	if ctx == nil || ctx.Err() != nil || !operations.TryRLock() {
		return errRouteAuthorityReadStale
	}
	defer operations.RUnlock()
	return validateNativeTargetCaptureForSessionLocked(ctx, currentRouteNativeInspection, capture)
}

func validateNativeTargetCaptureForSessionLocked(ctx context.Context, session *routeNativeInspectionSession, capture appservice.RuntimeEnhancementTargetCapture) error {
	parent, ok := targetCaptureParentCurrentForSession(ctx, session, capture.CatalogCaptureID, capture.EnhancementCaptureID, capture.Publication)
	observed, actual := nativeTargetMatchRetention.lookup(capture.ObservationReference, capture.CatalogCaptureID+"\x00"+capture.EnhancementCaptureID)
	if !ok || !nativeTargetMatchCurrentLocked(observed, parent) {
		return errRouteAuthorityReadStale
	}
	if actual == nil || time.Now().UnixMilli() >= actual.ValidUntilUnixMS || !reflect.DeepEqual(*actual, capture) {
		return errRouteAuthorityReadStale
	}
	return nil
}

func ReadRuntimeEnhancementTargetChoices(ctx context.Context, req appservice.RuntimeEnhancementTargetChoicesCaptureRequest) ([]appservice.RuntimeEnhancementTargetCapture, error) {
	if ctx == nil || ctx.Err() != nil || !operations.TryRLock() {
		return nil, errRouteAuthorityReadStale
	}
	defer operations.RUnlock()
	parent, ok := targetCaptureParentCurrent(ctx, req.CatalogCaptureID, req.EnhancementCaptureID, req.Publication)
	if !ok {
		return nil, errRouteAuthorityReadStale
	}
	var rows [maxNativeObservedTargetMatches]*nativeObservedTargetMatch
	nativeTargetMatchRetention.mu.RLock()
	n := copy(rows[:], nativeTargetMatchRetention.seen.rows)
	nativeTargetMatchRetention.mu.RUnlock()
	sort.Slice(rows[:n], func(i, j int) bool { return rows[i].reference < rows[j].reference })
	result := make([]appservice.RuntimeEnhancementTargetCapture, 0, n)
	for _, observed := range rows[:n] {
		if req.Target != nil && observed.target.Identity != *req.Target || !nativeTargetMatchCurrentLocked(observed, parent) {
			continue
		}
		capture, err := nativeTargetCaptureLocked(ctx, appservice.RuntimeEnhancementTargetCaptureRequest{CatalogCaptureID: req.CatalogCaptureID, EnhancementCaptureID: req.EnhancementCaptureID,
			Publication: req.Publication, ObservationReference: observed.reference, Target: observed.target.Identity})
		if err != nil {
			return nil, fmt.Errorf("target observed choice unavailable: %w", err)
		}
		capture.Rule.Dependencies = append([]routing.RouteCatalogDependency{}, capture.Rule.Dependencies...)
		result = append(result, capture)
	}
	return result, nil
}
