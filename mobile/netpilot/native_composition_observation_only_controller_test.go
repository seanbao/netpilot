//go:build netpilot_native_composition

package netpilot

import (
	"bytes"
	"context"
	"crypto/sha256"
	"crypto/x509"
	"encoding/json"
	"fmt"
	"net"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/metacubex/mihomo/tunnel"
	"github.com/seanbao/netpilot/internal/appservice"
	contractv1 "github.com/seanbao/netpilot/internal/contract/gen/netpilot/v1"
	"github.com/seanbao/netpilot/internal/model"
	"github.com/seanbao/netpilot/internal/routing"
	native "github.com/seanbao/netpilot/mobile/mihomo"
)

// This joins existing production ports with real TLS/native observations.
// The explicit tag supplies only the existing host TUN/platform fixture;
// neither Android routing nor user-device resource absence is asserted here.
func TestNativeCompositionObservationOnlyHistoryKeepsProductionScopedRank(t *testing.T) {
	initialized := executeMobileRead(t, "ordinary-scoped-initialize", &contractv1.ExecuteRequest{
		Operation: &contractv1.ExecuteRequest_InitializeCore{InitializeCore: &contractv1.InitializeCoreRequest{DataDir: t.TempDir()}},
	})
	if initialized.GetError() != nil || initialized.GetExecute().GetInitializeCore().GetState() != contractv1.CoreLifecycleState_CORE_LIFECYCLE_STATE_INITIALIZED {
		t.Fatal("public DefaultService initialization", initialized.GetError())
	}
	svc := appservice.DefaultService()
	t.Cleanup(func() {
		closed := executeMobileRead(t, "ordinary-scoped-close", &contractv1.ExecuteRequest{
			Operation: &contractv1.ExecuteRequest_CloseCore{CloseCore: &contractv1.CloseCoreRequest{}},
		})
		if closed.GetError() != nil || closed.GetExecute().GetCloseCore().GetState() != contractv1.CoreLifecycleState_CORE_LIFECYCLE_STATE_CLOSED {
			t.Error("public DefaultService close", closed.GetError())
		}
	})
	f := &compositionChainFixture{service: svc, controller: &productionScopedEnhancements,
		body:    bytes.Repeat([]byte("verified observation-only production TLS body\n"), 4096),
		network: &model.RuntimeNetworkContextObservation{AndroidNetworkGeneration: 7, Revision: 3, Transport: "wifi", IPv4Available: true, DNSEpoch: 2, RouteEpoch: 1}}
	origin := func(interval time.Duration) *httptest.Server {
		server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if r.Method != "GET" || r.URL.Path != "/fixture" {
				http.Error(w, "undeclared business", http.StatusBadRequest)
				return
			}
			w.Header().Set("Content-Length", fmt.Sprint(len(f.body)))
			chunk := (len(f.body) + 2) / 3
			for offset := 0; offset < len(f.body); offset += chunk {
				timer := time.NewTimer(interval)
				select {
				case <-timer.C:
				case <-r.Context().Done():
					timer.Stop()
					return
				}
				if _, err := w.Write(f.body[offset:min(offset+chunk, len(f.body))]); err != nil {
					return
				}
				w.(http.Flusher).Flush()
			}
		}))
		t.Cleanup(server.Close)
		return server
	}
	slow, fast := origin(2*time.Second), origin(1050*time.Millisecond)
	f.roots = x509.NewCertPool()
	f.roots.AddCert(slow.Certificate())
	f.roots.AddCert(fast.Certificate())
	f.host = slow.Certificate().DNSNames[0]
	f.target = routing.TargetIdentity{Kind: routing.TargetDomain, Value: f.host, Port: 443, Protocol: routing.TargetTCP, Family: routing.TargetFamilyAny}
	domain := net.JoinHostPort(f.host, "443")
	a := compositionChainProxy(t, slow.Listener.Addr().String(), domain, &f.slow)
	b := compositionChainProxy(t, fast.Listener.Addr().String(), domain, &f.fast)
	pa, pb := netip.MustParseAddrPort(a.Listener.Addr().String()), netip.MustParseAddrPort(b.Listener.Addr().String())
	yaml := fmt.Sprintf("mode: rule\nproxies:\n  - {name: original, type: http, server: '%s', port: %d}\n  - {name: alternate, type: http, server: '%s', port: %d}\nproxy-groups:\n  - {name: Inner, type: select, proxies: [original]}\n  - {name: Review, type: fallback, url: https://%s/fixture, interval: 0, lazy: true, proxies: [Inner, alternate]}\nrules:\n  - DOMAIN,%s,Review\n  - MATCH,REJECT\n", pa.Addr(), pa.Port(), pb.Addr(), pb.Port(), f.host, f.host)
	profile, err := svc.SaveProfile(t.Context(), model.ImportProfileRequest{SourceName: "observation-only-native-controller.yaml", Content: yaml})
	if err != nil {
		t.Fatal(err)
	}
	f.profile = profile.ID
	policy := []byte(fmt.Sprintf(`{"policy":{"bandwidth_bytes":524288,"cache_ttl_seconds":3600,"candidate_paths":[{"type":"PATH_TYPE_DIRECT"},{"name":"Review","type":"PATH_TYPE_PROXY_GROUP"}],"enabled":true,"log_level":"RUNTIME_LOG_LEVEL_INFO","probe_expected":"auto","probe_timeout_ms":5000,"strategy":"RUNTIME_STRATEGY_BALANCED","suspect_threshold":2},"profile_id":%q}`, f.profile))
	compositionMutation(t, svc, appservice.CoreMutationUpsertRuntimePolicy, policy, 995001)
	config, err := svc.RuntimeConfig(t.Context(), model.ListRuntimeConfigRequest{ProfileID: f.profile})
	if err != nil {
		t.Fatal(err)
	}
	yes, no := true, false
	artifact, err := svc.PrepareTunnelArtifact(t.Context(), model.PrepareTunnelArtifactRequest{ProfileID: f.profile,
		MinimumStateVersion: config.StateVersion, Target: model.TunnelArtifactTargetMihomo, SmartRouting: &yes,
		HostExecutionCapability: tunnelArtifactHostCapabilityForControllerTest()})
	if err != nil {
		t.Fatal(err)
	}
	f.owner, f.artifact = "rm1:"+strings.Repeat("8", 32)+":1", "sha256:"+artifact.ConfigHash
	cleanup, err := native.BeginNativeCompositionLabWithIsolatedOrdinaryQueue(artifact.ConfigYAML, f.owner, f.roots)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := cleanup(); err != nil {
			t.Error("restore original queue without discarding fixture custody", err)
		}
	})
	t.Cleanup(func() {
		// Settle through the original consumer while Core is still live. A
		// failed cleanup keeps pending rows visible instead of clearing them.
		c := f.controller
		ctx, cancel := context.WithTimeout(context.Background(), scopedEnhancementControllerBudget)
		defer cancel()
		// Use the existing one-wait admission before the one original flush.
		// The worker may be finishing its own empty maintenance read. Neither
		// this wait nor the flush rebases a retained row's original deadline.
		if err := lockScopedLeaseRenewal(ctx, &c.mu); err != nil {
			t.Error("final original scoped consumer admission", err)
			return
		}
		defer c.mu.Unlock()
		if err := c.flushLocked(ctx, svc); err != nil {
			t.Error("final original scoped consumer flush", err)
			return
		}
		if len(c.pending) != 0 {
			t.Error("cleanup retained unsettled original scoped rows", len(c.pending))
			return
		}
		// Retire only after the actual consumer settled the original rows, while
		// the same lock prevents another worker from adopting this old holder.
		native.StopTun()
		native.ClearOrdinaryRouteObservation(f.owner)
		if c.service == svc {
			c.owned, c.ownedCore, c.learner, c.service, c.renewalRequest = nil, nil, nil, nil, nil
			c.clearPending() // The asserted empty holder owns no pending facts.
		}
	})
	// Production catalog capture supplies the actual rule occurrences before
	// ordinary traffic. It neither grants enhancement nor installs a plan.
	if _, err := svc.AdmitRuntimeRouteCatalog(t.Context(), appservice.RuntimeCatalogAdmissionRequest{ProfileID: f.profile,
		ExpectedStateVersion: config.StateVersion, ExpectedConfigurationRevision: config.ConfigurationRevision,
		ExpectedOwnerEpoch: f.owner, ExpectedArtifactSHA256: f.artifact, NowUnixMS: time.Now().UnixMilli()}, newNativeRuntimeCatalogReader()); err != nil {
		t.Fatal("current original catalog before ordinary business", err)
	}
	bind, _ := json.Marshal(map[string]any{"profile": routing.ProfileIdentity{ID: f.profile, ContentSHA256: profile.ContentSHA256},
		"configuration_revision": config.ConfigurationRevision, "artifact_sha256": f.artifact, "owner_epoch": f.owner,
		"minimum_state_version": config.StateVersion, "network": f.network})
	if _, err := native.BindOrdinaryRouteObservationJSON(string(bind)); err != nil {
		t.Fatal("bind genuine original owner/DNS to the same DefaultService before traffic", err)
	}
	root := tunnel.Proxies()["Review"].Adapter().(interface{ Now() string })
	if root.Now() != "Inner" {
		t.Fatal("original selector differs before business")
	}
	body, metadata, err := f.exchange(t)
	if err != nil || !bytes.Equal(body, f.body) || metadata.RouteScopedExecution != nil || f.slow.Load() != 1 || f.fast.Load() != 0 {
		t.Fatal("genuine original pre-consent TLS business", err, f.slow.Load(), f.fast.Load())
	}
	observationOnlyPersistActual(t, f, true)
	before, err := svc.ReadRuntimeTargetEvidence(t.Context(), appservice.RuntimeTargetReadRequest{ProfileID: f.profile,
		NetworkContext: f.network, NowUnixMS: time.Now().UnixMilli()})
	if err != nil || !before.ObservationOnly || before.Learning != nil || before.ScopeEpoch != 0 || len(before.RecentEvents) == 0 {
		t.Fatal("actual persisted ordinary traffic did not retain inert observation-only history", err)
	}
	for _, event := range before.RecentEvents {
		if event.OrdinaryObservation == nil || event.OrdinaryObservation.Source.Publication.OwnerEpoch != f.owner || event.OrdinaryObservation.Source.Profile.ID != f.profile {
			t.Fatal("ordinary history did not retain this actual original owner/profile")
		}
	}
	// Exercise the production binary OP133 before consent, including the
	// current-source wrapper and its real scoped refresh (which must be empty).
	baseline := observationOnlyProductionSnapshot(t, f, "ordinary-baseline")
	if baseline.GetSchemaVersion() != 5 || f.controller.owned != nil {
		t.Fatal("ordinary history manufactured a scoped publisher")
	}
	// This is the M2 boundary: installing a non-authorizing current baseline
	// must not divert a subsequent real original request into legacy learning.
	body, metadata, err = f.exchange(t)
	if err != nil || !bytes.Equal(body, f.body) || metadata.RouteScopedExecution != nil || f.slow.Load() != 2 || f.fast.Load() != 0 || root.Now() != "Inner" {
		t.Fatal("ungranted post-baseline original TLS business", err, f.slow.Load(), f.fast.Load())
	}
	observationOnlyPersistActual(t, f, true)
	postBaseline, err := svc.ReadRuntimeTargetEvidence(t.Context(), appservice.RuntimeTargetReadRequest{ProfileID: f.profile,
		NetworkContext: f.network, NowUnixMS: time.Now().UnixMilli()})
	if err != nil || !postBaseline.ObservationOnly || postBaseline.Learning != nil || postBaseline.ScopeEpoch != 0 || len(postBaseline.RecentEvents) <= len(before.RecentEvents) {
		t.Fatal("non-authorizing baseline hid actual ordinary business or created legacy learning", err)
	}
	for _, original := range before.RecentEvents {
		found := false
		for _, retained := range postBaseline.RecentEvents {
			if original.AttemptID == retained.AttemptID && original.Stage == retained.Stage {
				found = reflect.DeepEqual(original, retained)
				break
			}
		}
		if !found {
			t.Fatal("post-baseline persistence changed an original ordinary row")
		}
	}
	rawPage, err := svc.ListRuntimeTargetEvidencePage(t.Context(), appservice.RuntimeTargetPageRequest{
		First: &appservice.RuntimeTargetPageFirst{ProfileID: f.profile, Target: &f.target},
	}, time.Now())
	if err != nil || !rawPage.ObservationOnly || !rawPage.TargetFound || len(rawPage.Items) == 0 {
		t.Fatal("actual ungranted post-baseline ordinary match is unavailable to public raw-page review", err)
	}
	// Detail pages deliberately retain their two-row bound. Follow the actual
	// frozen continuation rather than raising limits or assuming one page.
	rawItems := append([]appservice.RuntimeTargetPageItem(nil), rawPage.Items...)
	for !rawPage.Complete {
		if rawPage.NextPageToken == "" || len(rawItems) >= len(postBaseline.RecentEvents) {
			t.Fatal("ordinary raw detail did not finish within its exact persisted row bound")
		}
		next, err := svc.ListRuntimeTargetEvidencePage(t.Context(), appservice.RuntimeTargetPageRequest{PageToken: rawPage.NextPageToken}, time.Now())
		if err != nil || next.SnapshotID != rawPage.SnapshotID || next.SourceStateVersion != rawPage.SourceStateVersion ||
			next.ConfigurationRevision != rawPage.ConfigurationRevision || next.Offset != uint32(len(rawItems)) || len(next.Items) == 0 {
			t.Fatal("ordinary raw detail continuation changed its exact frozen source", err)
		}
		rawItems = append(rawItems, next.Items...)
		rawPage = next
	}
	if len(rawItems) != len(postBaseline.RecentEvents) {
		t.Fatal("ordinary raw detail did not retain every exact current row")
	}
	newRawRows := 0
	for _, item := range rawItems {
		if !item.ObservationOnly || item.Lease.Epoch != 0 || item.Record != nil || item.Observation != nil || item.RawEvent == nil || item.RawEvent.OrdinaryObservation == nil ||
			item.RawEvent.OrdinaryObservation.Source.Publication.OwnerEpoch != f.owner || item.RawEvent.OrdinaryObservation.Source.Profile.ID != f.profile {
			t.Fatal("public raw page lost actual owner/profile custody or promoted a learning row")
		}
		wasRetained := false
		for _, original := range before.RecentEvents {
			if original.AttemptID == item.RawEvent.AttemptID && original.Stage == item.RawEvent.Stage {
				wasRetained = true
				break
			}
		}
		if !wasRetained {
			matched := false
			for _, current := range postBaseline.RecentEvents {
				if reflect.DeepEqual(current, *item.RawEvent) {
					matched = true
					break
				}
			}
			if !matched {
				t.Fatal("public raw detail fabricated a new row outside the exact persisted ordinary history")
			}
			newRawRows++
		}
	}
	if newRawRows == 0 {
		t.Fatal("public raw detail showed only old pre-baseline traffic, not the new actual request")
	}
	before = postBaseline
	config, err = svc.RuntimeConfig(t.Context(), model.ListRuntimeConfigRequest{ProfileID: f.profile})
	if err != nil {
		t.Fatal(err)
	}
	catalog, err := svc.AdmitRuntimeRouteCatalog(t.Context(), appservice.RuntimeCatalogAdmissionRequest{ProfileID: f.profile,
		ExpectedStateVersion: config.StateVersion, ExpectedConfigurationRevision: config.ConfigurationRevision,
		ExpectedOwnerEpoch: f.owner, ExpectedArtifactSHA256: f.artifact, NowUnixMS: time.Now().UnixMilli()}, newNativeRuntimeCatalogReader())
	if err != nil {
		t.Fatal(err)
	}
	review, err := svc.PreviewEnhancementRuleGrant(t.Context(), appservice.EnhancementRuleGrantReviewRequest{ProfileID: f.profile,
		ExpectedStateVersion: config.StateVersion, ExpectedConfigurationRevision: config.ConfigurationRevision,
		CatalogIdentitySHA256: catalog.Catalog.IdentitySHA256, BindingOrdinal: 0,
		Permissions: appservice.EnhancementGrantPermissionIntent{WithinOriginalGroup: &yes, OtherGroupNames: []string{}, DirectToProxy: &no,
			ProxyToDirect: &no, ActiveProbe: &no, Hedge: &no}})
	if err != nil {
		t.Fatal("public exact rule review", err)
	}
	payload, _ := json.Marshal(map[string]any{"expected_collection_revision": review.CollectionRevision, "expected_slot_revision": review.SlotRevision,
		"profile_id": f.profile, "review_id": review.ReviewID, "review_sha256": review.ReviewSHA256})
	confirmed := compositionMutation(t, svc, appservice.CoreMutationConfirmEnhancementGrant, payload, 995002).EnhancementGrant
	observationOnlyProductionSnapshot(t, f, "ordinary-after-confirm")
	if f.controller.owned == nil || !f.controller.owned.Installed() || !f.controller.owned.Current() || f.controller.learner == nil || !f.controller.learner.Current() {
		t.Fatal("production OP133 did not join the independently authorized current scoped publisher/learner")
	}
	for i := 0; i < 3; i++ {
		f.download(t) // Real TLS/full body and original production outcome flush.
	}
	trial := f.transfer(t)
	if trial.State != "trial_issued" || trial.Trial == nil || f.slow.Load() != 5 || f.fast.Load() != 0 {
		t.Fatal("real post-consent baseline did not issue its finite trial", trial.State, f.slow.Load(), f.fast.Load())
	}
	observationOnlyProductionSnapshot(t, f, "ordinary-trial-refresh")
	for i := 0; i < 3; i++ {
		f.download(t)
	}
	comparison := f.transfer(t)
	if comparison.State != "comparison_ready" || comparison.ComparisonIdentitySHA256 == "" || f.slow.Load() != 5 || f.fast.Load() != 3 {
		t.Fatal("real complete TLS business did not establish an actual alternate comparison", comparison.State, f.slow.Load(), f.fast.Load())
	}
	observationOnlyProductionSnapshot(t, f, "ordinary-ranked-refresh")
	oldSlow, oldFast := f.slow.Load(), f.fast.Load()
	f.download(t)
	if f.slow.Load() != oldSlow || f.fast.Load() != oldFast+1 || root.Now() != "Inner" {
		t.Fatal("normal production Rank did not improve the actual outlet independently of the unchanged original selector", f.slow.Load(), f.fast.Load())
	}
	after, err := svc.ReadRuntimeTargetEvidence(t.Context(), appservice.RuntimeTargetReadRequest{ProfileID: f.profile,
		NetworkContext: f.network, NowUnixMS: time.Now().UnixMilli()})
	if err != nil || !after.ObservationOnly || after.Learning != nil || after.ScopeEpoch != 0 || !reflect.DeepEqual(before.RecentEvents, after.RecentEvents) {
		t.Fatal("real scoped learning/Rank promoted or rewrote ordinary history", err)
	}
	grants, err := svc.ReadEnhancementGrants(t.Context(), f.profile)
	if err != nil || len(grants.Slots) != 1 || grants.Slots[0].Record == nil || confirmed == nil {
		t.Fatal("current public grant receipt", err)
	}
	slot, record := grants.Slots[0], grants.Slots[0].Record
	slotRevision := grants.SlotRevisions[slot.ScopeSHA256]
	if slotRevision == "" {
		t.Fatal("current public grant read omitted the slot revision fence")
	}
	oldCollection, oldLearner := f.controller.owned, f.controller.learner
	payload, _ = json.Marshal(map[string]any{"profile_id": f.profile, "record_id": record.ID,
		"expected_record_revision": record.Revision, "expected_record_sha256": record.IdentitySHA256,
		"expected_collection_revision": grants.CollectionRevision, "expected_slot_revision": slotRevision})
	compositionMutation(t, svc, appservice.CoreMutationRevokeEnhancementGrant, payload, 995003)
	observationOnlyProductionSnapshot(t, f, "ordinary-revoked-refresh")
	if oldCollection.Current() || oldLearner.Current() || f.controller.owned != nil {
		t.Fatal("cached baseline revived a publicly revoked scoped capability")
	}
	oldSlow, oldFast = f.slow.Load(), f.fast.Load()
	body, metadata, err = f.exchange(t)
	if err != nil || !bytes.Equal(body, f.body) || metadata.RouteScopedExecution != nil || f.slow.Load() != oldSlow+1 || f.fast.Load() != oldFast || root.Now() != "Inner" {
		t.Fatal("post-revoke new TLS business did not retain the original outlet", err, f.slow.Load(), f.fast.Load())
	}
	observationOnlyPersistActual(t, f, true)
	retained, err := svc.ReadRuntimeTargetEvidence(t.Context(), appservice.RuntimeTargetReadRequest{ProfileID: f.profile,
		NetworkContext: f.network, NowUnixMS: time.Now().UnixMilli()})
	if err != nil || !retained.ObservationOnly || retained.Learning != nil || retained.ScopeEpoch != 0 || len(retained.RecentEvents) <= len(before.RecentEvents) {
		t.Fatal("post-revoke original ordinary business was not persisted or created legacy learning", err)
	}
	for _, original := range before.RecentEvents {
		found := false
		for _, current := range retained.RecentEvents {
			if original.AttemptID == current.AttemptID && original.Stage == current.Stage {
				found = reflect.DeepEqual(original, current)
				break
			}
		}
		if !found {
			t.Fatal("post-revoke persistence changed an original ordinary row")
		}
	}
	status, err := native.RouteAttemptObservationStatusJSON()
	if err != nil {
		t.Fatal(err)
	}
	var empty struct {
		Retained int  `json:"retained"`
		Pending  bool `json:"pending_batch"`
	}
	if err := json.Unmarshal([]byte(status), &empty); err != nil || empty.Retained != 0 || empty.Pending {
		t.Fatal("fixture pending rows remain after real persistence/ACK", err, empty.Retained)
	}
	t.Logf("actual DefaultService OP100 -> bound ordinary TLS/persist/exact ACK -> observation-only -> public rule grant -> production OP133/current scoped collection/learner -> 3 original+3 trial full TLS bodies -> normal Rank alternate -> public revoke/original new body; bodySHA=%x; host composition only", sha256.Sum256(f.body))
}

func observationOnlyProductionSnapshot(t *testing.T, f *compositionChainFixture, id string) *contractv1.BuildRoutePlanSnapshotResponse {
	t.Helper()
	// One original read deadline covers the complete caller burst. A busy
	// response never authorizes an old CAS or a new 30-second request window.
	deadline := time.Now().Add(30 * time.Second)
	deadlineUnixMS := deadline.UnixMilli()
	ctx, cancel := context.WithDeadline(t.Context(), deadline)
	defer cancel()
	protocol, fingerprint := contractv1.ProtocolVersion, contractv1.SchemaFingerprint
	configuration, lineage := "", ""
	for attempt := 0; ; attempt++ {
		if ctx.Err() != nil {
			t.Fatal("production OP133 original caller deadline exhausted", ctx.Err())
		}
		config, err := f.service.RuntimeConfig(ctx, model.ListRuntimeConfigRequest{ProfileID: f.profile})
		if err != nil {
			t.Fatal(err)
		}
		if attempt == 0 {
			configuration, lineage = config.ConfigurationRevision, config.StateVersion.Lineage
		} else if config.ConfigurationRevision != configuration || config.StateVersion.Lineage != lineage {
			t.Fatal("busy OP133 retry crossed the original configuration or lineage")
		}
		requestID := fmt.Sprintf("%s-%d", id, attempt)
		response := executeMobileControlV1(t, &contractv1.RequestEnvelope{
			ProtocolVersion: &protocol, SchemaFingerprint: &fingerprint, RequestId: &requestID, DeadlineUnixMs: &deadlineUnixMS,
			Request: &contractv1.RequestEnvelope_Execute{Execute: &contractv1.ExecuteRequest{
				Operation: &contractv1.ExecuteRequest_BuildRoutePlanSnapshot{BuildRoutePlanSnapshot: &contractv1.BuildRoutePlanSnapshotRequest{
					ArtifactSha256: f.artifact,
					Context: &contractv1.RuntimePathPlanningContext{ProfileId: f.profile,
						ExpectedStateVersion: &contractv1.StateVersion{Lineage: config.StateVersion.Lineage, Generation: config.StateVersion.Generation},
						NetworkContext: &contractv1.RuntimeNetworkContextSnapshot{AndroidNetworkGeneration: 7, Revision: 3,
							Transport: contractv1.RuntimeNetworkTransport_RUNTIME_NETWORK_TRANSPORT_WIFI, Ipv4Available: true, DnsEpoch: 2, RouteEpoch: 1}},
				}},
			}},
		})
		if failure := response.GetError(); failure != nil {
			// This exact wire classification is emitted only for the typed
			// trusted ControlBusy error. Source/internal/deadline errors fail now.
			busy := failure.GetCode() == contractv1.ErrorCode_ERROR_CODE_UNAVAILABLE && failure.GetOrigin() == contractv1.ErrorOrigin_ERROR_ORIGIN_CORE &&
				failure.GetRetryable() && failure.GetMessage() == "Enhancement control lane is busy; read current state before retrying" && response.GetExecute() == nil
			if !busy || attempt == 6 {
				t.Fatal("actual production binary OP133/current scoped refresh", failure)
			}
			// Match the existing monitor's six finite backoffs (15.75s total),
			// constrained by this original 30s deadline and fresh CAS each time.
			timer := time.NewTimer(250 * time.Millisecond << uint(attempt))
			select {
			case <-ctx.Done():
				timer.Stop()
				t.Fatal("production OP133 original caller deadline exhausted", ctx.Err())
			case <-timer.C:
			}
			continue
		}
		built := response.GetExecute().GetBuildRoutePlanSnapshot()
		if built == nil || built.GetSchemaVersion() != 5 || built.GetProfileId() != f.profile || built.GetSourceStateVersion().GetGeneration() == 0 {
			t.Fatal("production OP133 returned no exact current snapshot")
		}
		if _, err := native.InstallRoutePlanSnapshotForOwnerJSON(string(built.GetCanonicalSnapshotJson()), f.owner); err != nil {
			t.Fatal("actual returned Core snapshot Native installation", err)
		}
		return built
	}
}

func observationOnlyPersistActual(t *testing.T, f *compositionChainFixture, requireAccepted bool) {
	t.Helper()
	encoded, err := native.ReadRouteAttemptObservationsJSON(128)
	if err != nil {
		t.Fatal(err)
	}
	var batch struct {
		BufferEpoch  string `json:"buffer_epoch"`
		BatchToken   string `json:"batch_token"`
		LastSequence uint64 `json:"last_sequence"`
		Entries      []struct {
			Sequence    uint64                         `json:"sequence"`
			Observation tunnel.RouteAttemptObservation `json:"observation"`
		} `json:"entries"`
	}
	if err := json.Unmarshal([]byte(encoded), &batch); err != nil || len(batch.Entries) == 0 {
		t.Fatal("actual ordinary native batch unavailable", err)
	}
	witness, err := native.ReadRouteAttemptObservationWitness(128)
	if err != nil || witness == nil {
		t.Fatal("actual ordinary batch has no private pending identity", err)
	}
	facts, rows := witness.Facts(), witness.Rows()
	if facts.BufferEpoch != batch.BufferEpoch || facts.BatchToken != batch.BatchToken || facts.LastSequence != batch.LastSequence || len(rows) != len(batch.Entries) {
		t.Fatal("ordinary JSON peek differs from the same private pending batch")
	}
	currentAttempts := map[string]bool{}
	for i, entry := range batch.Entries {
		ordinary := entry.Observation.PlanIdentity == "" && entry.Observation.TargetScopeEpoch == 0
		baseline := !requireAccepted && entry.Observation.PlanIdentity != "" && entry.Observation.PlanGeneration != 0 &&
			entry.Observation.TargetScopeEpoch != 0 && entry.Observation.TargetEpoch == 0 && entry.Observation.OwnerEpoch == f.owner &&
			entry.Observation.TransferTrialIdentitySHA256 == "" && entry.Observation.OriginalAdapter == "Review"
		if rows[i] == nil || !reflect.DeepEqual(rows[i].Facts(), entry.Observation) || entry.Observation.RouteSelectionKind != "" || (!ordinary && !baseline) {
			t.Fatalf("pending batch includes other-owner/scoped rows; do not discard or ACK them: stage=%s plan_present=%t selection_kind=%s scoped_epoch=%d target_epoch=%d trial_present=%t authentic=%t current=%t",
				entry.Observation.Stage, entry.Observation.PlanIdentity != "", entry.Observation.RouteSelectionKind, entry.Observation.TargetScopeEpoch,
				entry.Observation.TargetEpoch, entry.Observation.TransferTrialIdentitySHA256 != "", rows[i] != nil && rows[i].Authentic(), rows[i] != nil && rows[i].NativeCurrent())
		}
		if rows[i].Authentic() && rows[i].NativeCurrent() {
			currentAttempts[entry.Observation.AttemptID] = true
		}
	}
	for _, entry := range batch.Entries {
		if entry.Observation.AttemptID == "" || !currentAttempts[entry.Observation.AttemptID] {
			t.Fatal("ordinary batch includes an attempt without its original current private witness")
		}
	}
	type ordinaryReceipt struct {
		Retry        bool   `json:"retry"`
		BufferEpoch  string `json:"buffer_epoch"`
		BatchToken   string `json:"batch_token"`
		LastSequence uint64 `json:"last_sequence"`
		Rows         []struct {
			Sequence    uint64 `json:"sequence"`
			Disposition string `json:"disposition"`
			ReasonCode  string `json:"reason_code"`
		} `json:"rows"`
	}
	var receipt ordinaryReceipt
	retried := false
	for {
		persisted, err := native.PersistOrdinaryRouteObservationsJSON(batch.BufferEpoch, batch.BatchToken, int64(batch.LastSequence))
		if err != nil {
			t.Fatal("actual ordinary persistence", err)
		}
		receipt = ordinaryReceipt{}
		if err := json.Unmarshal([]byte(persisted), &receipt); err != nil || receipt.BufferEpoch != batch.BufferEpoch ||
			receipt.BatchToken != batch.BatchToken || receipt.LastSequence != batch.LastSequence {
			t.Fatal("exact ordinary persistence receipt", err)
		}
		if !receipt.Retry {
			break
		}
		// Exercise the Host's next drain only on an explicit no-receipt
		// response. No replay of the TLS exchange or refresh of its owner.
		if retried || receipt.Rows != nil {
			t.Fatal("unsettled retry or synthetic receipts")
		}
		frozen, err := native.ReadRouteAttemptObservationWitness(128)
		if err != nil || frozen == nil || !reflect.DeepEqual(frozen.Facts(), facts) || !reflect.DeepEqual(frozen.SourceFacts(), witness.SourceFacts()) {
			t.Fatal("ordinary retry changed the original pending batch", err)
		}
		t.Log("retrying exact pending ordinary batch")
		retried = true
	}
	if len(receipt.Rows) != len(batch.Entries) {
		t.Fatal("ordinary persistence did not settle all entries")
	}
	accepted, confirmed := 0, 0
	var baselineEvents []appservice.RuntimeTargetEvent
	for i, row := range receipt.Rows {
		if row.Sequence != batch.Entries[i].Sequence {
			t.Fatal("ordinary receipt sequence differs; do not ACK")
		}
		admitted := row.Disposition == "accepted" || row.Disposition == "duplicate"
		// TCP started rows precede capture of the original private match.
		// Production rejects those rows, not the authenticated settlement.
		started := row.Disposition == "rejected" && row.ReasonCode == "ordinary_source_unavailable" &&
			batch.Entries[i].Observation.Stage == "started" && !rows[i].Authentic()
		baseline := !requireAccepted && batch.Entries[i].Observation.PlanIdentity != "" && row.Disposition == "other" && row.ReasonCode == "separate_reporter"
		if !admitted && !started && !baseline {
			t.Fatal("ordinary source was not actually retained; do not ACK", row.Disposition)
		}
		if baseline {
			// Mirror the existing Host pump's separate Core-report lane. Keep
			// all original fields; a cold baseline is never scoped consent.
			raw, err := json.Marshal(batch.Entries[i].Observation)
			if err != nil {
				t.Fatal(err)
			}
			var event appservice.RuntimeTargetEvent
			if err := json.Unmarshal(raw, &event); err != nil {
				t.Fatal(err)
			}
			baselineEvents = append(baselineEvents, event)
		}
		if row.Disposition == "accepted" {
			accepted++
		} else if row.Disposition == "duplicate" && row.ReasonCode == "ordinary_already_recorded" {
			confirmed++
		}
	}
	if requireAccepted && accepted == 0 && (!retried || confirmed == 0) {
		t.Fatal("no actual ordinary row accepted")
	}
	if len(baselineEvents) != 0 {
		report, err := f.service.ReportRuntimeTargetEvidence(t.Context(), appservice.RuntimeTargetReportRequest{
			ExpectedOwnerEpoch: f.owner, ProfileID: f.profile, NetworkContext: f.network,
			ArtifactSHA256: f.artifact, NowUnixMS: time.Now().UnixMilli(), Events: baselineEvents})
		if err != nil || report.AcceptedCount != 0 || report.RejectedCount != uint32(len(baselineEvents)) || len(report.Receipts) != len(baselineEvents) {
			t.Fatal("separate baseline reporter did not settle the exact original rows; do not ACK", err)
		}
		for i, item := range report.Receipts {
			if item.AttemptID != baselineEvents[i].AttemptID || item.Stage != baselineEvents[i].Stage || item.Disposition != "rejected" || item.ReasonCode != "stale_learning_scope" {
				t.Fatal("baseline reporter changed the original identity or revived legacy learning; do not ACK", item.ReasonCode)
			}
		}
	}
	ack, _ := json.Marshal(map[string]any{"buffer_epoch": batch.BufferEpoch, "batch_token": batch.BatchToken, "last_sequence": batch.LastSequence})
	if _, err := native.AckRouteAttemptObservationsJSON(string(ack)); err != nil {
		t.Fatal("exact ACK only after confirmed ordinary persistence", err)
	}
}
