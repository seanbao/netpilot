package mihomo

import (
	"context"
	"encoding/json"
	"reflect"
	"testing"
	"time"
)

// The accepted parser/Core/native fixture opens no listener or business socket.
// Capture metadata must not require a target match, settled receipt or learner.
func captureMetadataFixture(t *testing.T, nonce uint64) *ScopedEnhancementExecutionCollection {
	t.Helper()
	f := newEnhancementGrantNativeFixture(t)
	planning := scopedEnhancementDNSPlanning(t, f)
	_ = scopedEnhancementIssue(t, f, enhancementGrantNativePreview(t, f), nonce)
	collection := scopedCollectionPrepare(t, scopedCollectionCore(t, f, planning))
	if err := InstallScopedEnhancementExecutionCollection(context.Background(), collection, nil); err != nil {
		t.Fatal("accepted collection installation", err)
	}
	return collection
}

type captureMetadataReadState struct {
	set            *installedScopedEnhancementSet
	collection     *scopedEnhancementExecutionCollection
	native         *routeNativeInspectionSession
	retained       *routeNativeInspectionSession
	catalog        *routeAuthorityReadSession
	owner          *routeAuthorityOwner
	dns            *dnsCaptureState
	installed      bool
	retired        bool
	expired        bool
	nativeRevoked  bool
	dnsRevoked     bool
	nativeHeader   string
	parentHeader   string
	issued         time.Time
	deadline       time.Time
	sharedUntil    int64
	sessions       []*ScopedEnhancementExecution
	sessionClock   []int64
	sessionRetired []bool
}

// No Current call is allowed in the before/after oracle: those calls themselves
// advance clock floors or retire a stale native/session frame.
func captureMetadataState(t *testing.T, collection *ScopedEnhancementExecutionCollection) captureMetadataReadState {
	t.Helper()
	operations.Lock()
	defer operations.Unlock()
	p := collection.private
	first := p.set.sessions[0]
	s := captureMetadataReadState{
		set: installedScopedEnhancements.Load(), collection: p, native: currentRouteNativeInspection, retained: first.native,
		catalog: currentRouteAuthorityRead, owner: currentRouteAuthorityOwner.Load(), dns: dnsCapture,
		installed: p.installed.Load(), retired: p.retired.Load(), expired: p.expired.Load(), nativeRevoked: first.native.revoked.Load(),
		dnsRevoked: first.dns.revoked.Load(), nativeHeader: first.native.encoded, parentHeader: first.native.catalog.encoded,
		issued: first.native.created, deadline: first.native.deadline, sharedUntil: p.deadline,
		sessions: append([]*ScopedEnhancementExecution(nil), p.set.sessions...),
	}
	for _, session := range s.sessions {
		s.sessionClock = append(s.sessionClock, session.lastUnixMS.Load())
		s.sessionRetired = append(s.sessionRetired, session.retired.Load())
	}
	return s
}

func requireCaptureMetadataUnchanged(t *testing.T, collection *ScopedEnhancementExecutionCollection, before captureMetadataReadState) {
	t.Helper()
	if !reflect.DeepEqual(before, captureMetadataState(t, collection)) {
		t.Fatal("metadata read changed source, clocks, flags or installed registry")
	}
}

func requireCaptureMetadataUnavailable(t *testing.T) {
	t.Helper()
	encoded, err := ScopedEnhancementCaptureMetadataJSON()
	if err == nil || encoded != "" {
		t.Fatal("unavailable source produced capture metadata")
	}
}

func TestScopedEnhancementCaptureMetadataAcceptedReadsArePure(t *testing.T) {
	collection := captureMetadataFixture(t, 46501)
	before := captureMetadataState(t, collection)
	first, err := ScopedEnhancementCaptureMetadataJSON()
	if err != nil {
		t.Fatal("accepted capture metadata unavailable", err)
	}
	second, err := ScopedEnhancementCaptureMetadataJSON()
	if err != nil || second != first {
		t.Fatal("same accepted source did not retain identical metadata", err)
	}
	requireCaptureMetadataUnchanged(t, collection, before)
	var metadata scopedEnhancementCaptureMetadata
	if err := json.Unmarshal([]byte(first), &metadata); err != nil {
		t.Fatal(err)
	}
	p, session := collection.private, collection.private.set.sessions[0]
	if metadata.SchemaVersion != 1 || metadata.ScopeCount != len(p.set.sessions) || metadata.CatalogCaptureID != p.binding.CatalogCaptureID ||
		metadata.CaptureID != p.binding.CaptureID || metadata.CatalogCaptureID != session.native.catalog.header.CaptureID ||
		metadata.CaptureID != session.native.header.CaptureID || metadata.IssuedAtUnixMS != p.binding.IssuedAtUnixMS || metadata.ValidUntilUnixMS != p.deadline ||
		metadata.CollectionRevision != p.binding.CollectionRevision || metadata.CatalogIdentitySHA256 != p.binding.CatalogIdentitySHA256 ||
		metadata.OwnerEpoch != session.owner.OwnerEpoch || metadata.ArtifactSHA256 != session.owner.ArtifactSHA256 ||
		metadata.NativeEpoch != session.facts.Source.NativeEpoch || metadata.RuleRevision != session.facts.Source.RuleRevision || metadata.ProxyRevision != session.facts.Source.ProxyRevision ||
		metadata.NetworkContextID != session.context.Network.OpaqueID || metadata.AndroidNetworkGeneration != session.context.Network.AndroidNetworkGeneration ||
		metadata.NetworkGeneration != session.context.Network.Generation || metadata.DNSEpoch != session.context.Network.DNSEpoch || metadata.RouteEpoch != session.context.Network.RouteEpoch ||
		metadata.DNSNetworkContextID != session.dns.source.NetworkContextID || metadata.DNSContextID != session.dns.source.DNSContextID {
		t.Fatal("metadata was not copied from the exact accepted cohort and native frame")
	}
	var fields map[string]json.RawMessage
	if err := json.Unmarshal([]byte(first), &fields); err != nil {
		t.Fatal(err)
	}
	allowed := []string{"schema_version", "scope_count", "catalog_capture_id", "capture_id", "issued_at_unix_ms", "valid_until_unix_ms",
		"collection_revision", "catalog_identity_sha256", "owner_epoch", "artifact_sha256", "native_epoch", "rule_revision", "proxy_revision",
		"network_context_id", "android_network_generation", "network_generation", "dns_epoch", "route_epoch", "dns_network_context_id", "dns_context_id"}
	if len(fields) != len(allowed) || len(first) > 4096 {
		t.Fatal("capture metadata exceeded its closed scalar boundary")
	}
	for _, key := range allowed {
		if _, ok := fields[key]; !ok {
			t.Fatal("capture metadata scalar missing")
		}
	}
}

func TestScopedEnhancementCaptureMetadataBusyLocksArePure(t *testing.T) {
	collection := captureMetadataFixture(t, 46502)
	locks := []struct {
		name   string
		lock   func()
		unlock func()
	}{
		{"install", scopedEnhancementInstallMu.Lock, scopedEnhancementInstallMu.Unlock},
		{"operations", operations.Lock, operations.Unlock},
		{"state", state.mu.Lock, state.mu.Unlock},
	}
	for _, lock := range locks {
		t.Run(lock.name, func(t *testing.T) {
			before := captureMetadataState(t, collection)
			lock.lock()
			started := time.Now()
			encoded, err := ScopedEnhancementCaptureMetadataJSON()
			elapsed := time.Since(started)
			lock.unlock()
			if err == nil || encoded != "" || elapsed > time.Second {
				t.Fatal("contended metadata read did not fail closed promptly")
			}
			requireCaptureMetadataUnchanged(t, collection, before)
		})
	}
}

func TestScopedEnhancementCaptureMetadataRejectsReplacedChildWithoutRetiring(t *testing.T) {
	collection := captureMetadataFixture(t, 46503)
	if _, err := BeginRouteNativeInspectionReadJSON(collection.private.binding.CatalogCaptureID); err != nil {
		t.Fatal("real child replacement", err)
	}
	before := captureMetadataState(t, collection)
	requireCaptureMetadataUnavailable(t)
	requireCaptureMetadataUnchanged(t, collection, before)
	if installedScopedEnhancements.Load() != collection.private.set || collection.private.retired.Load() {
		t.Fatal("stale source read surrendered exact collection ownership")
	}
}

func TestScopedEnhancementCaptureMetadataNaturalExpiryDoesNotRetire(t *testing.T) {
	collection := captureMetadataFixture(t, 46504)
	before := captureMetadataState(t, collection)
	if _, err := ScopedEnhancementCaptureMetadataJSON(); err != nil {
		t.Fatal("original accepted source unavailable before natural deadline", err)
	}
	requireCaptureMetadataUnchanged(t, collection, before)
	wait := time.Until(before.deadline.Add(20 * time.Millisecond))
	if wait <= 0 || wait > 31*time.Second {
		t.Fatal("original native deadline wait is not bounded")
	}
	// Original real deadline only; no injected clock, edited header or changed TTL.
	timer := time.NewTimer(wait)
	defer timer.Stop()
	<-timer.C
	requireCaptureMetadataUnavailable(t)
	requireCaptureMetadataUnavailable(t)
	requireCaptureMetadataUnchanged(t, collection, before)
}
