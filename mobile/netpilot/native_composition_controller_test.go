//go:build netpilot_native_composition

package netpilot

import (
	"bufio"
	"context"
	"crypto/sha256"
	"crypto/tls"
	"crypto/x509"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"reflect"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	C "github.com/metacubex/mihomo/constant"
	"github.com/metacubex/mihomo/tunnel"
	"github.com/seanbao/netpilot/internal/appservice"
	"github.com/seanbao/netpilot/internal/model"
	"github.com/seanbao/netpilot/internal/routing"
	native "github.com/seanbao/netpilot/mobile/mihomo"
)

func compositionMutation(t *testing.T, svc *appservice.Service, op appservice.CoreMutationOperation, payload []byte, nonce uint64) *appservice.CoreMutationOutcome {
	t.Helper()
	now := time.Now()
	created, expires := now.Add(-time.Minute).UnixMilli(), now.Add(time.Hour).UnixMilli()
	sum := sha256.Sum256(payload)
	out, err := svc.ExecuteCoreMutation(t.Context(), appservice.CoreMutationExecuteRequest{LogicalID: fmt.Sprintf("m1:%d:%d:%032x", created, expires, nonce), Operation: op, PayloadFingerprint: fmt.Sprintf("sha256:%x", sum), PayloadSHA256: fmt.Sprintf("%x", sum), CreatedUnixMS: created, ExpiresUnixMS: expires, Payload: payload})
	if err != nil || out.State != appservice.MutationStateCommitted {
		t.Fatal("production public mutation", err, out)
	}
	return out
}

func compositionProxy(t *testing.T, origin string, count *atomic.Int64) *httptest.Server {
	t.Helper()
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != "CONNECT" || (r.Host != "scope.example:80" && r.Host != "8.8.8.8:80") {
			http.Error(w, "undeclared destination", 502)
			return
		}
		count.Add(1)
		upstream, err := net.DialTimeout("tcp", origin, time.Second)
		if err != nil {
			http.Error(w, "origin", 502)
			return
		}
		defer upstream.Close()
		client, rw, err := w.(http.Hijacker).Hijack()
		if err != nil {
			t.Error(err)
			return
		}
		defer client.Close()
		_ = client.SetDeadline(time.Now().Add(4 * time.Second))
		_ = upstream.SetDeadline(time.Now().Add(4 * time.Second))
		_, _ = rw.WriteString("HTTP/1.1 200 Connection Established\r\n\r\n")
		_ = rw.Flush()
		done := make(chan struct{})
		go func() { _, _ = io.Copy(upstream, rw); _ = upstream.Close(); close(done) }()
		_, _ = io.Copy(client, upstream)
		_ = client.Close()
		<-done
	}))
	t.Cleanup(server.Close)
	return server
}
func compositionExchange(t *testing.T) ([]byte, *C.Metadata, error) {
	t.Helper()
	client, ingress := net.Pipe()
	m := &C.Metadata{Type: C.INNER, NetWork: C.TCP, DNSMode: C.DNSMapping, Host: "scope.example", DstIP: netip.MustParseAddr("8.8.8.8"), DstPort: 80, SrcIP: netip.MustParseAddr("127.0.0.1"), SrcPort: 32111}
	done := make(chan struct{})
	go func() { tunnel.Tunnel.HandleTCPConn(ingress, m); close(done) }()
	_ = client.SetDeadline(time.Now().Add(4 * time.Second))
	_, err := io.WriteString(client, "GET /fixture HTTP/1.1\r\nHost: scope.example\r\nConnection: close\r\n\r\n")
	var body []byte
	if err == nil {
		response, e := http.ReadResponse(bufio.NewReader(client), nil)
		err = e
		if err == nil {
			body, err = io.ReadAll(response.Body)
			_ = response.Body.Close()
			if response.StatusCode != 200 {
				err = fmt.Errorf("status %d", response.StatusCode)
			}
		}
	}
	_ = client.Close()
	select {
	case <-done:
	case <-time.After(5 * time.Second):
		t.Fatal("business did not settle")
	}
	return body, m, err
}

// Check the first actual installed witness, independently of ongoing usage
// settlement. Only the explicit store-busy status can be retried and only
// within the existing execution-read budget. Never retry a missing lease.
func firstRepairInstallation[T any](t *testing.T, profile string, read func(context.Context, string) (T, error)) (T, error) {
	t.Helper()
	ctx, cancel := context.WithTimeout(t.Context(), 25*time.Millisecond)
	defer cancel()
	for {
		w, err := read(ctx, profile)
		if err != appservice.ErrRuntimeEnhancementControlBusy || ctx.Err() != nil {
			return w, err
		}
		time.Sleep(time.Millisecond)
	}
}

func TestNativeCompositionProductionTemporaryControllerThirtySecondEventRefreshAndStop(t *testing.T) {
	for _, scenario := range []struct {
		name            string
		holdMaintenance bool
	}{
		{name: "maintenance_available"},
		{name: "maintenance_busy_through_expiry", holdMaintenance: true},
	} {
		t.Run(scenario.name, func(t *testing.T) {
			testNativeCompositionTemporaryNaturalExpiry(t, scenario.holdMaintenance)
		})
	}
}

func testNativeCompositionTemporaryNaturalExpiry(t *testing.T, holdMaintenance bool) {
	body := []byte("production private controller full body\n")
	var originCount, originalCount, alternateCount atomic.Int64
	origin := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { originCount.Add(1); _, _ = w.Write(body) }))
	t.Cleanup(origin.Close)
	original := compositionProxy(t, origin.Listener.Addr().String(), &originalCount)
	alternate := compositionProxy(t, origin.Listener.Addr().String(), &alternateCount)
	a, b := netip.MustParseAddrPort(original.Listener.Addr().String()), netip.MustParseAddrPort(alternate.Listener.Addr().String())
	yaml := fmt.Sprintf(`mode: rule
proxies:
  - {name: original, type: http, server: '%s', port: %d}
  - {name: alternate, type: http, server: '%s', port: %d}
proxy-groups:
  - {name: Inner, type: select, proxies: [original]}
  - {name: Review, type: select, proxies: [Inner, alternate]}
rules:
  - MATCH,Review
`, a.Addr(), a.Port(), b.Addr(), b.Port())
	svc := appservice.New()
	t.Cleanup(func() { _ = svc.Close() })
	profile, err := svc.SaveProfile(t.Context(), model.ImportProfileRequest{SourceName: "native-composition.yaml", Content: yaml})
	if err != nil {
		t.Fatal(err)
	}
	config, err := svc.RuntimeConfig(t.Context(), model.ListRuntimeConfigRequest{ProfileID: profile.ID})
	if err != nil {
		t.Fatal(err)
	}
	yes, no := true, false
	artifact, err := svc.PrepareTunnelArtifact(t.Context(), model.PrepareTunnelArtifactRequest{ProfileID: profile.ID, MinimumStateVersion: config.StateVersion, Target: model.TunnelArtifactTargetMihomo, SmartRouting: &yes, HostExecutionCapability: &model.TunnelArtifactHostExecutionCapability{CapabilityID: "netpilot.android.mihomo", Revision: 1, Platform: model.HostPlatformAndroid, IngressMode: model.TunnelArtifactIngressModeTun, Tun: &model.TunnelArtifactTunExecutionCapability{Addresses: []string{"172.19.0.1/30"}, MTU: 9000, DNSCaptureMode: model.TunnelArtifactDNSCaptureModeHijack, DNSAddresses: []string{"172.19.0.2"}, AutoRoute: &yes, StrictRoute: &yes, Stack: "system"}, RouteAutoDetectInterface: &yes, RuleSetPolicy: model.TunnelArtifactRuleSetPolicyEngineManagedRemote, OwnerRuleResolution: model.TunnelArtifactOwnerRuleResolutionUnavailable}})
	if err != nil {
		t.Fatal(err)
	}
	owner := "rm1:" + strings.Repeat("d", 32) + ":1"
	cleanup, err := native.BeginNativeCompositionLab(artifact.ConfigYAML, owner)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(cleanup)
	// Preserve the exact original terminal retirement deadline, including Fatal paths.
	ownReceiptDeadlines := map[string]int64{}
	rememberOwnedUses := func() {
		for _, row := range native.DrainRuntimeTemporaryTargetScopedUses(128) {
			if row == nil || row.Execution() == nil {
				continue
			}
			record := row.Execution().Record()
			if record == nil || record.ProfileID != profile.ID {
				continue
			}
			facts := row.Facts()
			until := facts.SettledAtUnixMS + 500
			if facts.AttemptReference == "" || facts.SettledAtUnixMS <= 0 || until > time.Now().UnixMilli()+500 {
				t.Error("owned terminal cleanup lacks its actual original EOF+500ms", facts)
				continue
			}
			if prior, ok := ownReceiptDeadlines[facts.AttemptReference]; ok && prior != until {
				t.Error("owned original receipt deadline changed")
			}
			ownReceiptDeadlines[facts.AttemptReference] = until
		}
	}
	t.Cleanup(func() {
		productionScopedEnhancements.mu.Lock()
		defer productionScopedEnhancements.mu.Unlock()
		c := &productionTemporaryTargets
		c.mu.Lock()
		defer c.mu.Unlock()
		if c.service != svc || c.profile != profile.ID {
			return
		} // Never reset a foreign fixture.
		defer func() {
			c.service = nil
			c.profile = ""
			c.owned = nil
			c.observationSequence = 0
			c.observationRetryUntil = time.Time{}
		}()
		raw, err := native.RouteAuthorityOwnerJSON()
		var current struct {
			OwnerEpoch     string `json:"owner_epoch"`
			ArtifactSHA256 string `json:"artifact_sha256"`
		}
		ownSource := err == nil && json.Unmarshal([]byte(raw), &current) == nil && current.OwnerEpoch == owner && current.ArtifactSHA256 == "sha256:"+artifact.ConfigHash
		if ownSource {
			native.StopTun()
		} else if !native.TemporaryTargetScopedExecutionRegistryEmpty() {
			t.Error("foreign/unknown native source: refuse fixture Stop")
		}
		rememberOwnedUses() // Original raw facts only; no ACK, new authority or business.
		until := int64(0)
		for _, deadline := range ownReceiptDeadlines {
			until = max(until, deadline)
		}
		if wait := time.Until(time.UnixMilli(until)); wait > 0 {
			time.Sleep(wait)
		}
		for _, row := range native.DrainRuntimeTemporaryTargetScopedUses(128) {
			if row != nil && row.Execution() != nil {
				if record := row.Execution().Record(); record != nil && record.ProfileID == profile.ID {
					t.Error("owned original terminal survived its natural retirement", row.Facts())
				}
			}
		}
	})
	catalog, err := svc.AdmitRuntimeRouteCatalog(t.Context(), appservice.RuntimeCatalogAdmissionRequest{ProfileID: profile.ID, ExpectedStateVersion: config.StateVersion, ExpectedConfigurationRevision: config.ConfigurationRevision, ExpectedOwnerEpoch: owner, ExpectedArtifactSHA256: "sha256:" + artifact.ConfigHash, NowUnixMS: time.Now().UnixMilli()}, newNativeRuntimeCatalogReader())
	if err != nil {
		t.Fatal(err)
	}
	exchange := func() ([]byte, *C.Metadata, error) {
		got, metadata, err := compositionExchange(t)
		if metadata != nil && metadata.RouteScopedExecution != nil {
			rememberOwnedUses()
		}
		return got, metadata, err
	}
	if bodyGot, m, err := exchange(); err != nil || !reflect.DeepEqual(bodyGot, body) || m.RouteScopedExecution != nil {
		t.Fatal("real initial original", err, m)
	}
	review, err := svc.PreviewEnhancementGroupGrant(t.Context(), appservice.EnhancementGroupGrantReviewRequest{ProfileID: profile.ID, ExpectedStateVersion: config.StateVersion, ExpectedConfigurationRevision: config.ConfigurationRevision, CatalogIdentitySHA256: catalog.Catalog.IdentitySHA256, GroupName: "Review", Permissions: appservice.EnhancementGrantPermissionIntent{WithinOriginalGroup: &yes, OtherGroupNames: []string{}, DirectToProxy: &no, ProxyToDirect: &no, ActiveProbe: &no, Hedge: &no}})
	if err != nil {
		t.Fatal(err)
	}
	payload, _ := json.Marshal(map[string]any{"expected_collection_revision": review.CollectionRevision, "expected_slot_revision": review.SlotRevision, "profile_id": profile.ID, "review_id": review.ReviewID, "review_sha256": review.ReviewSHA256})
	confirmed := compositionMutation(t, svc, appservice.CoreMutationConfirmEnhancementGrant, payload, 93101).EnhancementGrant
	config, err = svc.RuntimeConfig(t.Context(), model.ListRuntimeConfigRequest{ProfileID: profile.ID})
	if err != nil {
		t.Fatal(err)
	}
	target := routing.TargetIdentity{Kind: routing.TargetDomain, Value: "scope.example", Port: 80, Protocol: routing.TargetTCP, Family: routing.TargetFamilyAny}
	choices, err := svc.ReadEnhancementTargetChoices(t.Context(), appservice.EnhancementTargetChoicesRequest{ProfileID: profile.ID, ExpectedStateVersion: config.StateVersion, ExpectedConfigurationRevision: config.ConfigurationRevision, CatalogIdentitySHA256: catalog.Catalog.IdentitySHA256, Limit: 128, Target: &target})
	if err != nil || len(choices.Choices) != 1 {
		t.Fatal("actual original observation choices", err, choices)
	}
	read, err := svc.ReadRuntimeTemporaryTargetRoute(t.Context(), appservice.RuntimeTemporaryTargetRouteReadRequest{ProfileID: profile.ID, Target: &target})
	if err != nil {
		t.Fatal(err)
	}
	request := appservice.RuntimeTemporaryTargetRoutePreviewRequest{Context: appservice.RuntimeTemporaryTargetRouteContextRequest{ProfileID: profile.ID, ExpectedConfigurationRevision: config.ConfigurationRevision, Scoped: &appservice.RuntimeTemporaryTargetScopedContextReference{ExpectedStateVersion: config.StateVersion, CatalogIdentitySHA256: catalog.Catalog.IdentitySHA256, ObservationReference: choices.Choices[0].ObservationReference, Target: target, GrantRecordID: confirmed.RecordID, GrantRecordRevision: confirmed.Revision, GrantRecordSHA256: confirmed.RecordSHA256, GrantSlotRevision: confirmed.SlotRevision}}, ExpectedSlotRevision: read.SlotRevision, DurationSeconds: 300}
	prepared, err := svc.PreviewRuntimeScopedTemporaryTargetRoute(t.Context(), request, newNativeTemporaryTargetReader().(appservice.RuntimeTemporaryTargetScopedPrepareReader))
	if err != nil || prepared.Scoped == nil {
		t.Fatal("real production scoped choices", err)
	}
	for _, candidate := range prepared.Scoped.Source.Candidates {
		if candidate.LeafName == "alternate" {
			request.SelectedCandidateReference = candidate.CandidateReference
		}
	}
	preview, err := svc.PreviewRuntimeScopedTemporaryTargetRoute(t.Context(), request, newNativeTemporaryTargetReader().(appservice.RuntimeTemporaryTargetScopedPrepareReader))
	if err != nil {
		t.Fatal(err)
	}
	payload, _ = json.Marshal(map[string]any{"expected_slot_revision": preview.SlotRevision, "preview_id": preview.PreviewID, "preview_sha256": preview.PreviewSHA256, "profile_id": profile.ID})
	_ = compositionMutation(t, svc, appservice.CoreMutationApplyRuntimeTemporaryTargetRoute, payload, 93102)
	if err := productionTemporaryTargets.refresh(t.Context(), svc, profile.ID); err != nil {
		t.Fatal("actual private production refresh", err)
	}
	if got, m, err := exchange(); err != nil || !reflect.DeepEqual(got, body) || m.RouteScopedExecution == nil || alternateCount.Load() != 1 {
		t.Fatal("private controller actual future selected body", err, m)
	}
	productionTemporaryTargets.mu.Lock()
	first := productionTemporaryTargets.owned
	productionTemporaryTargets.mu.Unlock()
	if first == nil || !first.Installed() {
		t.Fatal("actual holder missing")
	}
	firstState, err := svc.ReadRuntimeTemporaryTargetRoute(t.Context(), appservice.RuntimeTemporaryTargetRouteReadRequest{ProfileID: profile.ID})
	if err != nil || len(firstState.Records) != 1 {
		t.Fatal("original desired temporary record", err)
	}
	firstWitness, err := firstRepairInstallation(t, profile.ID, native.ReadRuntimeTemporaryTargetScopedExecution)
	if err != nil || firstWitness == nil || len(firstWitness.Installed()) != 1 || !first.Installed() {
		t.Fatal("actual original temporary lease", err)
	}
	firstFacts := firstWitness.Facts()
	firstLease := firstWitness.Installed()[0]
	if firstLease.Grant() == nil {
		t.Fatal("original temporary lease has no original grant custody")
	}
	firstRecord, firstGrant := firstLease.Record(), firstLease.Grant().Binding()
	if firstRecord == nil || len(firstRecord.Source.VerifiedAddresses) != 0 {
		t.Fatal("this fixture must retain ordinary-observation authority, not completed-comparison saved-address authority")
	}
	observationDeadline := firstRecord.Source.Source.ObservationValidUntilUnixMS
	if observationDeadline <= firstRecord.Source.Source.OriginalObservedAtUnixMS || observationDeadline-firstRecord.Source.Source.OriginalObservedAtUnixMS > 30_000 {
		t.Fatal("original ordinary observation has no genuine bounded lifetime")
	}
	deadline := firstLease.ValidUntilUnixMS()
	if deadline <= time.Now().UnixMilli() || deadline-time.Now().UnixMilli() > 30_000 {
		t.Fatal("original short temporary deadline", deadline)
	}
	grantsBefore, err := svc.ReadEnhancementGrants(t.Context(), profile.ID)
	if err != nil {
		t.Fatal(err)
	}
	dnsBeforeJSON, err := native.DNSCaptureStatusJSON()
	var dnsBefore map[string]any
	if err != nil || json.Unmarshal([]byte(dnsBeforeJSON), &dnsBefore) != nil || dnsBefore["source"] == nil {
		t.Fatal("original DNS source", err)
	}
	if originalCount.Load() != 1 || alternateCount.Load() != 1 || originCount.Load() != 2 {
		t.Fatal("original two business counts")
	}
	checkOriginalAuthority := func(originals, alternates, total int64) {
		grantsAfter, err := svc.ReadEnhancementGrants(t.Context(), profile.ID)
		dnsAfterJSON, dnsErr := native.DNSCaptureStatusJSON()
		var dnsAfter map[string]any
		if err != nil || dnsErr != nil || json.Unmarshal([]byte(dnsAfterJSON), &dnsAfter) != nil || !reflect.DeepEqual(dnsBefore["source"], dnsAfter["source"]) ||
			grantsAfter.CollectionRevision != grantsBefore.CollectionRevision || grantsAfter.ConfigurationRevision != grantsBefore.ConfigurationRevision ||
			!reflect.DeepEqual(grantsAfter.Slots, grantsBefore.Slots) || !reflect.DeepEqual(grantsAfter.SlotRevisions, grantsBefore.SlotRevisions) ||
			originalCount.Load() != originals || alternateCount.Load() != alternates || originCount.Load() != total {
			t.Fatal("ordinary temporary maintenance changed original grant/DNS or replayed business", err, dnsErr)
		}
	}
	// No completed comparison authorized an address for this record. Its raw
	// observation cannot be renewed by metadata or a read after the original 30s.
	var firstStillInstalled, firstRecordUnchanged, firstWitnessCurrent bool
	var firstCurrentStatus appservice.RuntimeScopedCurrentStatus
	var firstDeadlineAfter int64
	func() {
		if holdMaintenance {
			// Keep only this owned controller's metadata lane unavailable. Core,
			// Native and the real sockets remain free to enforce natural expiry.
			productionTemporaryTargets.mu.Lock()
			defer productionTemporaryTargets.mu.Unlock()
		}
		time.Sleep(time.Until(time.UnixMilli(max(deadline, observationDeadline)).Add(20 * time.Millisecond)))
		firstStillInstalled = first.Installed()
		firstCurrentStatus = firstLease.CurrentReadStatus()
		// Busy is unknown, not expiry. Resolve only that read classification
		// inside the existing 25ms execution-check budget; never renew custody.
		busyReadUntil := time.Now().Add(25 * time.Millisecond)
		for firstCurrentStatus == appservice.RuntimeScopedCurrentStoreBusy && time.Now().Before(busyReadUntil) {
			time.Sleep(time.Millisecond)
			firstCurrentStatus = firstLease.CurrentReadStatus()
		}
		firstDeadlineAfter = firstLease.ValidUntilUnixMS()
		firstRecordUnchanged = reflect.DeepEqual(firstLease.Record(), firstRecord)
		firstWitnessCurrent = firstWitness.NativeCurrent()
	}() // Release metadata custody before the next actual ordinary request.
	// Installed names the published CAS holder, which can remain as an inert
	// pending slot. Natural expiry must revoke execution even when metadata
	// maintenance cannot replace that holder. Physical retirement is checked
	// at the actual successor publication and Stop boundaries below.
	if firstCurrentStatus != appservice.RuntimeScopedCurrentUnavailable || firstWitnessCurrent || firstDeadlineAfter != deadline || !firstRecordUnchanged {
		t.Fatalf("expired original temporary allocation was renewed: installed=%t current_status=%v original_deadline=%d deadline_after=%d observation_deadline=%d now=%d record_unchanged=%t witness_current=%t",
			firstStillInstalled, firstCurrentStatus, deadline, firstDeadlineAfter, observationDeadline, time.Now().UnixMilli(), firstRecordUnchanged, firstWitnessCurrent)
	}
	if holdMaintenance && !firstStillInstalled {
		t.Fatal("maintenance-busy fixture lost its original published CAS holder before checking expiry")
	}
	t.Logf("natural temporary expiry: maintenance_busy=%t original_holder_published=%t lease_unavailable=true witness_current=false original_deadline=%d observation_deadline=%d record_unchanged=true",
		holdMaintenance, firstStillInstalled, deadline, observationDeadline)
	checkOriginalAuthority(1, 1, 2)
	pending, pendingErr := native.ReadRuntimeTemporaryTargetScopedExecution(t.Context(), profile.ID)
	if pendingErr == nil && (pending == nil || len(pending.Installed()) != 0) {
		t.Fatal("ordinary-only record acquired a fresh actor without a new ordinary observation")
	}
	retained, err := svc.ReadRuntimeTemporaryTargetRoute(t.Context(), appservice.RuntimeTemporaryTargetRouteReadRequest{ProfileID: profile.ID})
	if err != nil || len(retained.Records) != 1 || !reflect.DeepEqual(firstState.Records[0].Scoped, retained.Records[0].Scoped) {
		t.Fatal("short observation expiry renewed/deleted the original five-minute desired record", err)
	}
	// One NEW independent ordinary request follows the native original rule.
	// Its real settlement, not a clock edit or probe, permits new preparation.
	ordinaryStarted := time.Now().UnixMilli()
	if got, m, err := exchange(); err != nil || !reflect.DeepEqual(got, body) || m.RouteScopedExecution != nil ||
		originalCount.Load() != 2 || alternateCount.Load() != 1 || originCount.Load() != 3 {
		t.Fatal("expired ordinary preparation did not preserve the original rule/new observation", err, m)
	}
	ordinaryEnded := time.Now().UnixMilli()
	var second *native.TemporaryTargetScopedExecutionCollection
	var nextWitness appservice.RuntimeTemporaryTargetScopedInstallationWitness
	var nextLease *appservice.RuntimeTemporaryTargetScopedExecutionLease
	var lastWitnessErr error
	func() {
		// Readiness observes the same controller lane as worker publication and
		// lease-renewal metadata. A snapshot followed by unlocked Native reads
		// would contend with the very preparation this case is waiting for.
		until := time.Now().Add(2 * time.Second)
		for time.Now().Before(until) {
			ready := func() bool {
				if !productionTemporaryTargets.mu.TryLock() {
					return false
				}
				keepLocked := false
				defer func() {
					if !keepLocked {
						productionTemporaryTargets.mu.Unlock()
					}
				}()
				candidate := productionTemporaryTargets.owned
				if candidate != nil && candidate != first && candidate.Installed() {
					witness, readErr := native.ReadRuntimeTemporaryTargetScopedExecution(t.Context(), profile.ID)
					lastWitnessErr = readErr
					if readErr == nil && witness != nil && len(witness.Installed()) == 1 {
						lease := witness.Installed()[0]
						if lease != nil && lease.NativePreparation() != nil {
							facts := lease.NativePreparation().Facts()
							if facts.ObservationReference != firstRecord.Source.Source.ObservationReference &&
								facts.Observation.AttemptReference != firstRecord.Source.Source.Observation.AttemptReference &&
								facts.Observation.StartedAtUnixMS >= ordinaryStarted && facts.Observation.SettledAtUnixMS <= ordinaryEnded &&
								facts.Observation.SettledAtUnixMS >= facts.Observation.StartedAtUnixMS && candidate.Installed() && witness.NativeCurrent() && time.Now().Before(until) {
								second, nextWitness, nextLease = candidate, witness, lease
								keepLocked = true
								return true // Retain the exact witness/lease and its read barrier.
							}
						}
					}
				}
				return false
			}()
			if ready {
				break
			}
			time.Sleep(time.Millisecond)
		}
		if second != nil {
			defer productionTemporaryTargets.mu.Unlock()
		}
		if second == nil || second == first || !second.Installed() || first.Installed() || nextWitness == nil || nextLease == nil {
			t.Fatal("new ordinary settlement did not publish a ready actual temporary lease", lastWitnessErr)
		}
		nextFacts := nextWitness.Facts()
		if nextLease.Grant() == nil {
			t.Fatal("renewed temporary lease has no actual grant custody")
		}
		nextGrant := nextLease.Grant().Binding()
		preparedAfterOrdinary := nextLease.NativePreparation()
		if preparedAfterOrdinary == nil {
			t.Fatal("fresh temporary lease lacks original native preparation custody")
		}
		freshObservation := preparedAfterOrdinary.Facts()
		if freshObservation.ObservationReference == firstRecord.Source.Source.ObservationReference ||
			freshObservation.Observation.AttemptReference == firstRecord.Source.Source.Observation.AttemptReference ||
			freshObservation.Observation.StartedAtUnixMS < ordinaryStarted || freshObservation.Observation.SettledAtUnixMS > ordinaryEnded ||
			freshObservation.Observation.SettledAtUnixMS < freshObservation.Observation.StartedAtUnixMS {
			t.Fatal("fresh temporary actor was not bound to the one real new ordinary request", freshObservation)
		}
		if nextLease == firstLease || !nextLease.Current() || nextLease.ValidUntilUnixMS() <= deadline || nextLease.ValidUntilUnixMS() <= time.Now().UnixMilli()+10_000 ||
			!reflect.DeepEqual(nextLease.Record(), firstRecord) || nextFacts.Publication != firstFacts.Publication || nextFacts.ConfigurationRevision != firstFacts.ConfigurationRevision ||
			nextFacts.CatalogIdentitySHA256 != firstFacts.CatalogIdentitySHA256 || nextFacts.InstallationReference == firstFacts.InstallationReference || nextFacts.CollectionEpoch < firstFacts.CollectionEpoch ||
			nextGrant.RecordID != firstGrant.RecordID || nextGrant.RecordRevision != firstGrant.RecordRevision || nextGrant.RecordSHA256 != firstGrant.RecordSHA256 ||
			nextGrant.CollectionRevision != firstGrant.CollectionRevision || nextGrant.SlotRevision != firstGrant.SlotRevision || nextGrant.Publication != firstGrant.Publication {
			t.Fatal("fresh temporary lease changed original desired permission/source or reused the old lease")
		}
		checkOriginalAuthority(2, 1, 3) // Worker preparation itself made no request.
		t.Logf("actual ordinary-triggered temporary renewal old_lease=%d old_observation=%d new=%d original_record_unchanged=true", deadline, observationDeadline, nextLease.ValidUntilUnixMS())
	}() // Release the read barrier before the fourth real business request.
	// The fourth original business role uses the actor from that new observation.
	if got, m, err := exchange(); err != nil || !reflect.DeepEqual(got, body) || m.RouteScopedExecution == nil ||
		alternateCount.Load() != 2 || originalCount.Load() != 2 || originCount.Load() != 4 {
		t.Fatal("ordinary-triggered actor did not serve the next selected full body exactly once", err, m, alternateCount.Load(), originalCount.Load(), originCount.Load())
	}
	after, err := svc.ReadRuntimeTemporaryTargetRoute(t.Context(), appservice.RuntimeTemporaryTargetRouteReadRequest{ProfileID: profile.ID})
	if err != nil || len(after.Records) != 1 || !reflect.DeepEqual(firstState.Records[0].Scoped, after.Records[0].Scoped) {
		t.Fatal("metadata worker renewed the original desired temporary record", err)
	}
	time.Sleep(80 * time.Millisecond)
	productionTemporaryTargets.mu.Lock()
	idle := productionTemporaryTargets.owned
	productionTemporaryTargets.mu.Unlock()
	if idle != second || alternateCount.Load() != 2 || originalCount.Load() != 2 || originCount.Load() != 4 {
		t.Fatal("idle maintained holder changed or performed another business")
	}
	cancelled, cancel := context.WithCancel(t.Context())
	cancel()
	if productionTemporaryTargets.refresh(cancelled, svc, profile.ID) == nil {
		t.Fatal("cancelled composition refresh accepted")
	}
	// A distinct final failure journey; the original four-business graph, unchanged
	// desired record, ordinary-triggered preparation, idle and cancellation assertions remain.
	var pendingUseRetiresAt int64
	t.Run("actual_terminal_use_closed_core_no_ack", func(t *testing.T) {
		pendingUseRetiresAt = compositionTemporaryClosedCoreUse(t, svc, profile.ID, body, func() ([]byte, *C.Metadata, error) {
			return exchange()
		})
		if alternateCount.Load() != 3 || originalCount.Load() != 2 || originCount.Load() != 5 {
			t.Fatal("independent queued-use case replayed original or business", alternateCount.Load(), originalCount.Load(), originCount.Load())
		}
	})
	native.StopTun()
	if !native.TemporaryTargetScopedExecutionRegistryEmpty() {
		t.Fatal("Stop retained native scope")
	}
	compositionRetireClosedCoreUse(t, pendingUseRetiresAt, func() int {
		return len(native.DrainRuntimeTemporaryTargetScopedUses(128))
	})
	productionTemporaryTargets.mu.Lock()
	productionTemporaryTargets.service = nil
	productionTemporaryTargets.profile = ""
	productionTemporaryTargets.owned = nil
	productionTemporaryTargets.mu.Unlock()
}

func TestNativeCompositionProductionPersistentControllerActualManualLedgerBodyAndUse(t *testing.T) {
	body := []byte("production persistent controller verified full body\n")
	var originCount, goodCount, badCount atomic.Int64
	origin := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { originCount.Add(1); _, _ = w.Write(body) }))
	t.Cleanup(origin.Close)
	roots := x509.NewCertPool()
	roots.AddCert(origin.Certificate())
	host := origin.Certificate().DNSNames[0]
	bad := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		badCount.Add(1)
		client, rw, err := w.(http.Hijacker).Hijack()
		if err != nil {
			t.Error(err)
			return
		}
		defer client.Close()
		_ = client.SetDeadline(time.Now().Add(3 * time.Second))
		_, _ = rw.WriteString("HTTP/1.1 200 Connection Established\r\n\r\n")
		_ = rw.Flush()
		first := make([]byte, 5)
		_, _ = io.ReadFull(rw, first)
	}))
	t.Cleanup(bad.Close)
	good := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != "CONNECT" || r.Host != "8.8.8.8:443" {
			http.Error(w, "only current matched destination", 502)
			return
		}
		goodCount.Add(1)
		upstream, err := net.DialTimeout("tcp", origin.Listener.Addr().String(), time.Second)
		if err != nil {
			http.Error(w, "origin", 502)
			return
		}
		defer upstream.Close()
		client, rw, err := w.(http.Hijacker).Hijack()
		if err != nil {
			t.Error(err)
			return
		}
		defer client.Close()
		_ = client.SetDeadline(time.Now().Add(4 * time.Second))
		_ = upstream.SetDeadline(time.Now().Add(4 * time.Second))
		_, _ = rw.WriteString("HTTP/1.1 200 Connection Established\r\n\r\n")
		_ = rw.Flush()
		done := make(chan struct{})
		go func() { _, _ = io.Copy(upstream, rw); _ = upstream.Close(); close(done) }()
		_, _ = io.Copy(client, upstream)
		_ = client.Close()
		<-done
	}))
	t.Cleanup(good.Close)
	a, b := netip.MustParseAddrPort(bad.Listener.Addr().String()), netip.MustParseAddrPort(good.Listener.Addr().String())
	yaml := fmt.Sprintf(`mode: rule
proxies:
  - {name: original, type: http, server: '%s', port: %d}
  - {name: alternate, type: http, server: '%s', port: %d}
proxy-groups:
  - {name: Inner, type: select, proxies: [original]}
  - {name: Review, type: select, proxies: [Inner, alternate]}
rules:
  - MATCH,Review
`, a.Addr(), a.Port(), b.Addr(), b.Port())
	svc := appservice.New()
	t.Cleanup(func() { _ = svc.Close() })
	profile, err := svc.SaveProfile(t.Context(), model.ImportProfileRequest{SourceName: "persistent-composition.yaml", Content: yaml})
	if err != nil {
		t.Fatal(err)
	}
	config, err := svc.RuntimeConfig(t.Context(), model.ListRuntimeConfigRequest{ProfileID: profile.ID})
	if err != nil {
		t.Fatal(err)
	}
	yes, no := true, false
	artifact, err := svc.PrepareTunnelArtifact(t.Context(), model.PrepareTunnelArtifactRequest{ProfileID: profile.ID, MinimumStateVersion: config.StateVersion, Target: model.TunnelArtifactTargetMihomo, SmartRouting: &yes, HostExecutionCapability: &model.TunnelArtifactHostExecutionCapability{CapabilityID: "netpilot.android.mihomo", Revision: 1, Platform: model.HostPlatformAndroid, IngressMode: model.TunnelArtifactIngressModeTun, Tun: &model.TunnelArtifactTunExecutionCapability{Addresses: []string{"172.19.0.1/30"}, MTU: 9000, DNSCaptureMode: model.TunnelArtifactDNSCaptureModeHijack, DNSAddresses: []string{"172.19.0.2"}, AutoRoute: &yes, StrictRoute: &yes, Stack: "system"}, RouteAutoDetectInterface: &yes, RuleSetPolicy: model.TunnelArtifactRuleSetPolicyEngineManagedRemote, OwnerRuleResolution: model.TunnelArtifactOwnerRuleResolutionUnavailable}})
	if err != nil {
		t.Fatal(err)
	}
	owner := "rm1:" + strings.Repeat("c", 32) + ":1"
	cleanup, err := native.BeginNativeCompositionLab(artifact.ConfigYAML, owner, roots)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(cleanup)
	// Preserve the exact original terminal retirement deadline, including Fatal paths.
	ownReceiptDeadlines := map[string]int64{}
	rememberOwnedUses := func() {
		for _, row := range native.DrainRuntimePersistentRepairScopedUses(128) {
			if row == nil || row.Execution() == nil {
				continue
			}
			record := row.Execution().Record()
			if record == nil || record.Reviewed.ProfileID != profile.ID {
				continue
			}
			facts := row.Facts()
			until := facts.EndedAtUnixMS + 500
			if facts.AttemptReference == "" || facts.EndedAtUnixMS <= 0 || until > time.Now().UnixMilli()+500 {
				t.Error("owned terminal cleanup lacks its actual original EOF+500ms", facts)
				continue
			}
			if prior, ok := ownReceiptDeadlines[facts.AttemptReference]; ok && prior != until {
				t.Error("owned original receipt deadline changed")
			}
			ownReceiptDeadlines[facts.AttemptReference] = until
		}
	}
	t.Cleanup(func() {
		productionScopedEnhancements.mu.Lock()
		defer productionScopedEnhancements.mu.Unlock()
		c := &productionPersistentRepairs
		c.mu.Lock()
		defer c.mu.Unlock()
		if c.service != svc || c.profile != profile.ID {
			return
		} // Never reset a foreign fixture.
		defer func() {
			c.service = nil
			c.profile = ""
			c.owned = nil
			c.observationSequence = 0
			c.observationRetryUntil = time.Time{}
		}()
		raw, err := native.RouteAuthorityOwnerJSON()
		var current struct {
			OwnerEpoch     string `json:"owner_epoch"`
			ArtifactSHA256 string `json:"artifact_sha256"`
		}
		ownSource := err == nil && json.Unmarshal([]byte(raw), &current) == nil && current.OwnerEpoch == owner && current.ArtifactSHA256 == "sha256:"+artifact.ConfigHash
		if ownSource {
			native.StopTun()
		} else if !native.PersistentRepairScopedExecutionRegistryEmpty() {
			t.Error("foreign/unknown native source: refuse fixture Stop")
		}
		rememberOwnedUses() // Original raw facts only; no ACK, new authority or business.
		until := int64(0)
		for _, deadline := range ownReceiptDeadlines {
			until = max(until, deadline)
		}
		if wait := time.Until(time.UnixMilli(until)); wait > 0 {
			time.Sleep(wait)
		}
		for _, row := range native.DrainRuntimePersistentRepairScopedUses(128) {
			if row != nil && row.Execution() != nil {
				if record := row.Execution().Record(); record != nil && record.Reviewed.ProfileID == profile.ID {
					t.Error("owned original terminal survived its natural retirement", row.Facts())
				}
			}
		}
	})
	catalog, err := svc.AdmitRuntimeRouteCatalog(t.Context(), appservice.RuntimeCatalogAdmissionRequest{ProfileID: profile.ID, ExpectedStateVersion: config.StateVersion, ExpectedConfigurationRevision: config.ConfigurationRevision, ExpectedOwnerEpoch: owner, ExpectedArtifactSHA256: "sha256:" + artifact.ConfigHash, NowUnixMS: time.Now().UnixMilli()}, newNativeRuntimeCatalogReader())
	if err != nil {
		t.Fatal(err)
	}
	exchange := func() ([]byte, *C.Metadata, error) {
		client, ingress := net.Pipe()
		m := &C.Metadata{Type: C.INNER, NetWork: C.TCP, DNSMode: C.DNSMapping, Host: host, DstIP: netip.MustParseAddr("8.8.8.8"), DstPort: 443, SrcIP: netip.MustParseAddr("127.0.0.1"), SrcPort: 32112}
		done := make(chan struct{})
		go func() { tunnel.Tunnel.HandleTCPConn(ingress, m); close(done) }()
		connection := tls.Client(client, &tls.Config{RootCAs: roots, ServerName: host, MinVersion: tls.VersionTLS12})
		_ = connection.SetDeadline(time.Now().Add(3 * time.Second))
		err := connection.Handshake()
		var result []byte
		if err == nil {
			_, err = fmt.Fprintf(connection, "GET / HTTP/1.1\r\nHost: %s:443\r\nConnection: close\r\n\r\n", host)
			if err == nil {
				r, e := http.ReadResponse(bufio.NewReader(connection), nil)
				err = e
				if err == nil {
					result, err = io.ReadAll(r.Body)
					_ = r.Body.Close()
				}
			}
		}
		_ = connection.Close()
		select {
		case <-done:
		case <-time.After(4 * time.Second):
			t.Fatal("TLS business did not settle")
		}
		if m.RouteScopedExecution != nil {
			rememberOwnedUses()
		}
		return result, m, err
	}
	if _, m, err := exchange(); err == nil || m.RouteScopedExecution != nil || badCount.Load() != 1 {
		t.Fatal("actual baseline failure", err, m)
	}
	review, err := svc.PreviewEnhancementGroupGrant(t.Context(), appservice.EnhancementGroupGrantReviewRequest{ProfileID: profile.ID, ExpectedStateVersion: config.StateVersion, ExpectedConfigurationRevision: config.ConfigurationRevision, CatalogIdentitySHA256: catalog.Catalog.IdentitySHA256, GroupName: "Review", Permissions: appservice.EnhancementGrantPermissionIntent{WithinOriginalGroup: &yes, OtherGroupNames: []string{}, DirectToProxy: &no, ProxyToDirect: &no, ActiveProbe: &no, Hedge: &no}})
	if err != nil {
		t.Fatal(err)
	}
	payload, _ := json.Marshal(map[string]any{"expected_collection_revision": review.CollectionRevision, "expected_slot_revision": review.SlotRevision, "profile_id": profile.ID, "review_id": review.ReviewID, "review_sha256": review.ReviewSHA256})
	confirmed := compositionMutation(t, svc, appservice.CoreMutationConfirmEnhancementGrant, payload, 93201).EnhancementGrant
	config, err = svc.RuntimeConfig(t.Context(), model.ListRuntimeConfigRequest{ProfileID: profile.ID})
	if err != nil {
		t.Fatal(err)
	}
	target := routing.TargetIdentity{Kind: routing.TargetDomain, Value: host, Port: 443, Protocol: routing.TargetTCP, Family: routing.TargetFamilyAny}
	choices, err := svc.ReadEnhancementTargetChoices(t.Context(), appservice.EnhancementTargetChoicesRequest{ProfileID: profile.ID, ExpectedStateVersion: config.StateVersion, ExpectedConfigurationRevision: config.ConfigurationRevision, CatalogIdentitySHA256: catalog.Catalog.IdentitySHA256, Limit: 128, Target: &target})
	if err != nil || len(choices.Choices) != 1 {
		t.Fatal("actual observed original", err, choices)
	}
	temporaryRead, err := svc.ReadRuntimeTemporaryTargetRoute(t.Context(), appservice.RuntimeTemporaryTargetRouteReadRequest{ProfileID: profile.ID, Target: &target})
	if err != nil {
		t.Fatal(err)
	}
	contextRequest := appservice.RuntimeTemporaryTargetRouteContextRequest{ProfileID: profile.ID, ExpectedConfigurationRevision: config.ConfigurationRevision, Scoped: &appservice.RuntimeTemporaryTargetScopedContextReference{ExpectedStateVersion: config.StateVersion, CatalogIdentitySHA256: catalog.Catalog.IdentitySHA256, ObservationReference: choices.Choices[0].ObservationReference, Target: target, GrantRecordID: confirmed.RecordID, GrantRecordRevision: confirmed.Revision, GrantRecordSHA256: confirmed.RecordSHA256, GrantSlotRevision: confirmed.SlotRevision}}
	prepared, err := svc.PreviewRuntimeScopedTemporaryTargetRoute(t.Context(), appservice.RuntimeTemporaryTargetRoutePreviewRequest{Context: contextRequest, ExpectedSlotRevision: temporaryRead.SlotRevision, DurationSeconds: 300}, newNativeTemporaryTargetReader().(appservice.RuntimeTemporaryTargetScopedPrepareReader))
	if err != nil {
		t.Fatal(err)
	}
	selected := ""
	for _, candidate := range prepared.Scoped.Source.Candidates {
		if candidate.LeafName == "alternate" {
			selected = candidate.CandidateReference
		}
	}
	statusJSON, err := native.DNSCaptureStatusJSON()
	if err != nil {
		t.Fatal(err)
	}
	var status map[string]any
	if json.Unmarshal([]byte(statusJSON), &status) != nil {
		t.Fatal("native DNS status")
	}
	verificationID := "verify:production-persistent"
	ticket := map[string]any{"verification_id": verificationID, "source": status["source"], "route_snapshot_sha256": "", "route_snapshot_generation": 0}
	ticketJSON, _ := json.Marshal(ticket)
	beginJSON, _ := json.Marshal(map[string]any{"ticket": ticket, "profile_id": profile.ID, "target": target, "candidate_tags": []string{}, "timeout_ms": 3000, "deadline_unix_ms": time.Now().Add(3 * time.Second).UnixMilli(), "scoped_capture_reference": prepared.Scoped.Source.CaptureReference, "scoped_selected_candidate_reference": selected, "http_contract": map[string]any{"path": "/", "status_code": 200, "body_limit": 1024, "body_sha256": fmt.Sprintf("%x", sha256.Sum256(body))}})
	if _, err := native.BeginTargetVerificationJSON(string(beginJSON)); err != nil {
		t.Fatal("independent actual manual Begin", err)
	}
	completed := false
	until := time.Now().Add(4 * time.Second)
	for time.Now().Before(until) {
		raw, err := native.TargetVerificationStatusJSON(string(ticketJSON))
		if err != nil {
			t.Fatal(err)
		}
		var result map[string]any
		_ = json.Unmarshal([]byte(raw), &result)
		if result["disposition"] == "completed" {
			completed = true
			break
		}
		if result["disposition"] != "running" {
			t.Fatal("actual manual verification failed", result)
		}
		time.Sleep(time.Millisecond)
	}
	if !completed {
		t.Fatal("manual ledger did not complete")
	}
	persistentRead, err := svc.ReadRuntimePersistentRepairs(t.Context(), profile.ID)
	if err != nil {
		t.Fatal(err)
	}
	preview, err := svc.PreviewRuntimePersistentRepair(t.Context(), appservice.RuntimePersistentRepairPreviewRequest{Context: contextRequest, ExpectedCollectionRevision: persistentRead.CollectionRevision, ComparisonReference: verificationID, SelectedCandidateReference: selected, PersistentPermissions: &appservice.RuntimePersistentRepairScopedPermissionIntent{WithinOriginalGroup: &yes, AllowSelectedOtherRoot: &no, DirectToProxy: &no, ProxyToDirect: &no}}, newNativeTemporaryTargetReader())
	if err != nil {
		t.Fatal("independent actual persistent preview", err)
	}
	payload, _ = json.Marshal(map[string]any{"acknowledge_expanded_scope": false, "acknowledge_persistent": true, "acknowledge_priority": false, "expected_collection_revision": preview.CollectionRevision, "preview_id": preview.PreviewID, "preview_sha256": preview.PreviewSHA256, "profile_id": profile.ID})
	_ = compositionMutation(t, svc, appservice.CoreMutationApplyRuntimePersistentRepair, payload, 93202)
	if err := productionPersistentRepairs.refresh(t.Context(), svc, profile.ID); err != nil {
		t.Fatal("actual private persistent controller", err)
	}
	if got, m, err := exchange(); err != nil || !reflect.DeepEqual(got, body) || m.RouteScopedExecution == nil || goodCount.Load() != 2 || originCount.Load() != 2 || badCount.Load() != 2 {
		t.Fatal("actual persistent selected full body/no replay", err, m, goodCount.Load(), originCount.Load(), badCount.Load())
	}
	until = time.Now().Add(500 * time.Millisecond)
	for time.Now().Before(until) {
		read, err := svc.ReadRuntimePersistentRepairs(t.Context(), profile.ID)
		if err == nil && len(read.Records) == 1 && len(read.Records[0].ScopedRecentUses) == 1 {
			break
		}
		time.Sleep(time.Millisecond)
	}
	used, err := svc.ReadRuntimePersistentRepairsWithScopedExecution(t.Context(), profile.ID, newNativeTemporaryTargetReader().(appservice.RuntimePersistentRepairScopedExecutionReader))
	if err != nil || len(used.Records[0].ScopedRecentUses) != 1 || used.ExecutionStatuses[used.Records[0].RecordID()].State != "confirmed_active" {
		t.Fatal("production worker did not persist actual use and installation", err, used)
	}
	productionPersistentRepairs.mu.Lock()
	first := productionPersistentRepairs.owned
	productionPersistentRepairs.mu.Unlock()
	if first == nil || !first.Installed() {
		t.Fatal("actual first persistent holder missing")
	}
	firstWitness, err := firstRepairInstallation(t, profile.ID, native.ReadRuntimePersistentRepairScopedExecution)
	if err != nil || firstWitness == nil || len(firstWitness.Installed()) != 1 {
		t.Fatal("actual original persistent lease", err)
	}
	firstFacts, firstLease := firstWitness.Facts(), firstWitness.Installed()[0]
	firstRecord := firstLease.Record()
	deadline, activation, publication := firstLease.ValidUntilUnixMS(), firstLease.ActivationRevision(), firstLease.Publication()
	if deadline <= time.Now().UnixMilli() || deadline-time.Now().UnixMilli() > 30_000 {
		t.Fatal("original short persistent deadline", deadline)
	}
	grantsBefore, err := svc.ReadEnhancementGrants(t.Context(), profile.ID)
	if err != nil {
		t.Fatal(err)
	}
	// The existing DNS source used by the original comparison must not change.
	dnsBeforeJSON, err := native.DNSCaptureStatusJSON()
	var dnsBefore map[string]any
	if err != nil || json.Unmarshal([]byte(dnsBeforeJSON), &dnsBefore) != nil || dnsBefore["source"] == nil {
		t.Fatal("original DNS source", err)
	}
	time.Sleep(time.Until(time.UnixMilli(deadline).Add(20 * time.Millisecond)))
	if first.Installed() || firstLease.Current() || firstLease.ValidUntilUnixMS() != deadline || !reflect.DeepEqual(firstLease.Record(), firstRecord) {
		t.Fatal("expired original persistent allocation was renewed")
	}
	until = time.Now().Add(2 * time.Second)
	var second *native.PersistentRepairScopedExecutionCollection
	for time.Now().Before(until) {
		productionPersistentRepairs.mu.Lock()
		second = productionPersistentRepairs.owned
		productionPersistentRepairs.mu.Unlock()
		if second != nil && second != first && second.Installed() {
			break
		}
		time.Sleep(time.Millisecond)
	}
	nextWitness, err := native.ReadRuntimePersistentRepairScopedExecution(t.Context(), profile.ID)
	if second == nil || second == first || !second.Installed() || err != nil || nextWitness == nil || len(nextWitness.Installed()) != 1 {
		t.Fatal("automatic persistent metadata maintenance did not publish a fresh actual holder", err)
	}
	nextFacts, nextLease := nextWitness.Facts(), nextWitness.Installed()[0]
	if nextLease == firstLease || !nextLease.Current() || nextLease.ValidUntilUnixMS() <= deadline || nextLease.ValidUntilUnixMS() <= time.Now().UnixMilli()+10_000 ||
		!reflect.DeepEqual(nextLease.Record(), firstRecord) || nextLease.ActivationRevision() != activation || nextLease.Publication() != publication ||
		nextFacts.Publication != firstFacts.Publication || nextFacts.CollectionRevision != firstFacts.CollectionRevision || nextFacts.CatalogIdentitySHA256 != firstFacts.CatalogIdentitySHA256 ||
		!reflect.DeepEqual(nextFacts.RecordIDs, firstFacts.RecordIDs) || nextFacts.Epoch < firstFacts.Epoch {
		t.Fatal("fresh persistent lease changed original desired permission/source or reused the old lease")
	}
	grantsAfter, err := svc.ReadEnhancementGrants(t.Context(), profile.ID)
	dnsAfterJSON, dnsErr := native.DNSCaptureStatusJSON()
	var dnsAfter map[string]any
	if err != nil || dnsErr != nil || json.Unmarshal([]byte(dnsAfterJSON), &dnsAfter) != nil || !reflect.DeepEqual(dnsBefore["source"], dnsAfter["source"]) ||
		grantsAfter.CollectionRevision != grantsBefore.CollectionRevision || grantsAfter.ConfigurationRevision != grantsBefore.ConfigurationRevision ||
		!reflect.DeepEqual(grantsAfter.Slots, grantsBefore.Slots) || !reflect.DeepEqual(grantsAfter.SlotRevisions, grantsBefore.SlotRevisions) ||
		goodCount.Load() != 2 || originCount.Load() != 2 || badCount.Load() != 2 {
		t.Fatal("metadata renewal changed original grant/DNS or performed business", err, dnsErr)
	}
	t.Logf("actual persistent automatic renewal old=%d new=%d original_record_unchanged=true no_IO=true", deadline, nextLease.ValidUntilUnixMS())
	// Reuse the original post-deadline request as the third complete TLS body.
	if got, m, err := exchange(); err != nil || !reflect.DeepEqual(got, body) || m.RouteScopedExecution == nil || goodCount.Load() != 3 || originCount.Load() != 3 || badCount.Load() != 2 {
		t.Fatal("automatically renewed persistent holder did not serve the one next full body", err, m, goodCount.Load(), originCount.Load(), badCount.Load())
	}
	final, err := svc.ReadRuntimePersistentRepairs(t.Context(), profile.ID)
	if err != nil || len(final.Records) != 1 || !reflect.DeepEqual(final.Records[0].Scoped, used.Records[0].Scoped) {
		t.Fatal("metadata renewal changed independent persistent review", err)
	}
	time.Sleep(80 * time.Millisecond)
	productionPersistentRepairs.mu.Lock()
	idle := productionPersistentRepairs.owned
	productionPersistentRepairs.mu.Unlock()
	if idle != second || goodCount.Load() != 3 || badCount.Load() != 2 || originCount.Load() != 3 {
		t.Fatal("idle maintained persistent holder changed or performed business")
	}
	// This final case deliberately closes this fixture's Core only after its
	// independent original three-success/TLS/manual-review journey passed.
	var pendingUseRetiresAt int64
	t.Run("actual_terminal_use_closed_core_no_ack", func(t *testing.T) {
		pendingUseRetiresAt = compositionPersistentClosedCoreUse(t, svc, profile.ID, body, exchange)
		if goodCount.Load() != 4 || badCount.Load() != 2 || originCount.Load() != 4 {
			t.Fatal("independent persistent queued-use case replayed failed origin", goodCount.Load(), badCount.Load(), originCount.Load())
		}
	})
	native.StopTun()
	if !native.PersistentRepairScopedExecutionRegistryEmpty() {
		t.Fatal("Stop retained persistent actor")
	}
	compositionRetireClosedCoreUse(t, pendingUseRetiresAt, func() int {
		return len(native.DrainRuntimePersistentRepairScopedUses(128))
	})
	productionPersistentRepairs.mu.Lock()
	productionPersistentRepairs.service = nil
	productionPersistentRepairs.profile = ""
	productionPersistentRepairs.owned = nil
	productionPersistentRepairs.mu.Unlock()
}
