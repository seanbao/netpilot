package mihomo

import (
	"context"
	"encoding/json"
	"testing"
	"time"

	"github.com/metacubex/mihomo/tunnel"
	"github.com/seanbao/netpilot/internal/appservice"
)

func scopedCurrentDiagnosticFixture(t *testing.T) (enhancementGrantNativeFixture, *ScopedEnhancementExecution) {
	t.Helper()
	f := newEnhancementGrantNativeFixture(t)
	planning := scopedEnhancementDNSPlanning(t, f)
	lease := scopedEnhancementIssue(t, f, enhancementGrantNativePreview(t, f), 50971)
	s, err := PrepareScopedEnhancementExecution(context.Background(), lease, planning)
	if err != nil || s == nil || !s.Current() {
		t.Fatal("normal Confirm/Prepare did not retain a current opaque actor", err)
	}
	return f, s
}

func assertScopedCurrentDiagnosticDecline(t *testing.T, s *ScopedEnhancementExecution, want string) {
	t.Helper()
	selected := s.SelectContext(context.Background(), tunnel.RouteResolution{Network: "tcp"})
	if selected.ScopedExecution != nil || selected.Enforce || selected.Adapter != "" || selected.SecondaryAdapter != "" ||
		selected.DiagnosticReason != "scoped_source_check_declined" || selected.DiagnosticStage != want {
		t.Fatal("local predicate diagnostic changed failclosed selection", selected, want)
	}
}

func TestScopedCurrentDiagnosticEarlyNegativeModelsDoNotMintAuthority(t *testing.T) {
	// These incomplete private objects are negative models only. They do not
	// substitute metadata or an injected flag for public positive authority.
	var retired, dnsRevoked, installationInactive ScopedEnhancementExecution
	retired.retired.Store(true)
	dnsRevoked.lease = &appservice.RuntimeEnhancementExecutionLease{}
	dnsRevoked.dns = &dnsCaptureState{}
	dnsRevoked.dns.revoked.Store(true)
	installationInactive.lease = &appservice.RuntimeEnhancementExecutionLease{}
	installationInactive.dns = &dnsCaptureState{}
	installationInactive.installation = &scopedEnhancementExecutionCollection{}
	installationInactive.installation.retired.Store(true)
	for _, tc := range []struct {
		name string
		s    *ScopedEnhancementExecution
		want string
	}{
		{"nil", nil, "scoped_current_nil"},
		{"retired", &retired, "scoped_current_retired"},
		{"lease_missing", &ScopedEnhancementExecution{}, "scoped_current_lease_missing"},
		{"dns_missing", &ScopedEnhancementExecution{lease: &appservice.RuntimeEnhancementExecutionLease{}}, "scoped_current_dns_missing"},
		{"dns_revoked", &dnsRevoked, "scoped_current_dns_revoked"},
		{"installation_inactive", &installationInactive, "scoped_current_installation_inactive"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			plain := tc.s.Current()
			reason := ""
			if tc.s.currentWithReason(&reason) != plain || plain || reason != tc.want {
				t.Fatal("diagnostic changed the original negative Current", plain, reason, tc.want)
			}
			assertScopedCurrentDiagnosticDecline(t, tc.s, tc.want)
		})
	}
}

func TestScopedCurrentDiagnosticOriginalBusyFencesDoNotRetire(t *testing.T) {
	_, s := scopedCurrentDiagnosticFixture(t)
	reason := ""
	if !s.currentWithReason(&reason) || reason != "" || !s.Current() {
		t.Fatal("diagnostic altered the genuine current positive fixture", reason)
	}
	for _, tc := range []struct {
		name   string
		lock   func()
		unlock func()
		want   string
	}{
		{"operations", operations.Lock, operations.Unlock, "scoped_current_operations_busy"},
		{"state", state.mu.Lock, state.mu.Unlock, "scoped_current_state_busy"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			tc.lock()
			before := s.lastUnixMS.Load()
			// Ordinary Current and its diagnostic facet stay immediate. Only the
			// explicit pre-business selector may await busy within the caller budget.
			ordinaryStarted := time.Now()
			plain := s.Current()
			reason := ""
			diagnostic := s.currentWithReason(&reason)
			ordinaryElapsed := time.Since(ordinaryStarted)
			ordinaryRetired, ordinaryAfter := s.retired.Load(), s.lastUnixMS.Load()
			validation, finish := context.WithTimeout(context.Background(), tunnel.MaxRouteScopedValidationDuration)
			defer finish()
			deadline, _ := validation.Deadline()
			selected := s.SelectContext(validation, tunnel.RouteResolution{Network: "tcp"})
			deadlineError, completed := validation.Err(), time.Now()
			retired, after := s.retired.Load(), s.lastUnixMS.Load()
			tc.unlock()
			if plain || diagnostic || reason != tc.want || ordinaryRetired || before != ordinaryAfter || ordinaryElapsed >= tunnel.MaxRouteScopedValidationDuration {
				t.Fatal("ordinary busy Current blocked, retired or advanced", plain, diagnostic, reason, ordinaryElapsed, ordinaryRetired, before, ordinaryAfter)
			}
			// Done retains the last busy predicate; expiry seen at the next loop
			// entry truthfully reports context_done. Both must exhaust this same ctx.
			if selected.DiagnosticReason != "scoped_budget_exhausted" || (selected.DiagnosticStage != tc.want && selected.DiagnosticStage != "scoped_current_context_done") ||
				selected.ScopedExecution != nil || selected.Enforce || selected.Adapter != "" || selected.SecondaryAdapter != "" ||
				deadlineError != context.DeadlineExceeded || completed.Before(deadline) || retired || before != after || !s.Current() {
				t.Fatal("bounded held-busy selection changed deadline/authority/retirement/clock", selected, deadlineError, retired, before, after)
			}
			t.Logf("ordinary Current=%s; held-busy selection expired original deadline with stage=%s", ordinaryElapsed, selected.DiagnosticStage)
		})
	}
}

func TestScopedCurrentDiagnosticFirstPredicatePrecedesBusyAndLaterModels(t *testing.T) {
	_, s := scopedCurrentDiagnosticFixture(t)
	// The genuine fixture is deliberately damaged only for negative precedence
	// proof. Neither absent lease nor poisoned later pointer is positive custody.
	lease := s.lease
	s.lease, s.native = nil, nil
	operations.Lock()
	before := s.lastUnixMS.Load()
	selected := s.SelectContext(context.Background(), tunnel.RouteResolution{Network: "tcp"})
	retired, after := s.retired.Load(), s.lastUnixMS.Load()
	operations.Unlock()
	s.lease = lease
	if selected.DiagnosticReason != "scoped_source_check_declined" || selected.DiagnosticStage != "scoped_current_lease_missing" ||
		selected.ScopedExecution != nil || retired || before != after {
		t.Fatal("later busy/source predicates replaced the original first failure", selected, retired, before, after)
	}
}

func TestScopedCurrentDiagnosticOrderedNegativePredicatesRetireAfterUnlock(t *testing.T) {
	// Start each case with the actual parser/owner/catalog/public Confirm and
	// opaque Core lease. Private edits below model only a failed equality or
	// lifecycle flag; none is used as evidence of positive authority.
	for _, tc := range []struct {
		name   string
		mutate func(*ScopedEnhancementExecution) func()
		want   string
	}{
		{"clock", func(s *ScopedEnhancementExecution) func() { s.created = time.Now().Add(time.Hour); return func() {} }, "scoped_current_clock_invalid"},
		{"native_identity", func(s *ScopedEnhancementExecution) func() {
			prior := currentRouteNativeInspection
			currentRouteNativeInspection = nil
			return func() { currentRouteNativeInspection = prior }
		}, "scoped_current_native_identity"},
		{"dns_identity", func(s *ScopedEnhancementExecution) func() {
			prior := dnsCapture
			dnsCapture = &dnsCaptureState{source: prior.source}
			return func() { dnsCapture = prior }
		}, "scoped_current_dns_identity"},
		{"owner_identity", func(s *ScopedEnhancementExecution) func() {
			prior := currentRouteAuthorityOwner.Load()
			currentRouteAuthorityOwner.Store(nil)
			return func() { currentRouteAuthorityOwner.Store(prior) }
		}, "scoped_current_owner_identity"},
		{"native_missing", func(s *ScopedEnhancementExecution) func() {
			prior := currentRouteNativeInspection
			currentRouteNativeInspection, s.native = nil, nil
			return func() { currentRouteNativeInspection = prior }
		}, "scoped_current_native_missing"},
		{"native_revoked", func(s *ScopedEnhancementExecution) func() {
			prior := s.native.revoked.Load()
			s.native.revoked.Store(true)
			return func() { s.native.revoked.Store(prior) }
		}, "scoped_current_native_revoked"},
		{"catalog_identity", func(s *ScopedEnhancementExecution) func() {
			prior := currentRouteAuthorityRead
			currentRouteAuthorityRead = nil
			return func() { currentRouteAuthorityRead = prior }
		}, "scoped_current_catalog_identity"},
		{"native_owner_identity", func(s *ScopedEnhancementExecution) func() {
			prior := s.native.owner
			s.native.owner = nil
			return func() { s.native.owner = prior }
		}, "scoped_current_native_owner_identity"},
		{"capture_id", func(s *ScopedEnhancementExecution) func() { s.binding.CaptureID = "negative-capture"; return func() {} }, "scoped_current_capture_id"},
		{"catalog_capture_id", func(s *ScopedEnhancementExecution) func() {
			s.binding.CatalogCaptureID = "negative-catalog"
			return func() {}
		}, "scoped_current_catalog_capture_id"},
		{"header_source", func(s *ScopedEnhancementExecution) func() {
			s.facts.Source.NativeEpoch++
			return func() {}
		}, "scoped_current_header_source"},
		{"issued_at", func(s *ScopedEnhancementExecution) func() { s.binding.IssuedAtUnixMS--; return func() {} }, "scoped_current_issued_at"},
		{"native_deadline", func(s *ScopedEnhancementExecution) func() {
			prior := s.native.header.ValidUntilUnixMS
			s.native.header.ValidUntilUnixMS = s.binding.ValidUntilUnixMS - 1
			return func() { s.native.header.ValidUntilUnixMS = prior }
		}, "scoped_current_native_deadline"},
		{"owner_epoch", func(s *ScopedEnhancementExecution) func() { s.facts.OwnerEpoch = "negative-owner"; return func() {} }, "scoped_current_owner_epoch"},
		{"artifact", func(s *ScopedEnhancementExecution) func() {
			s.facts.ArtifactSHA256 = "negative-artifact"
			return func() {}
		}, "scoped_current_artifact"},
		{"native_token", func(s *ScopedEnhancementExecution) func() {
			prior := s.native.header.NativeRuntimeToken
			s.native.header.NativeRuntimeToken = "negative-native-token"
			return func() { s.native.header.NativeRuntimeToken = prior }
		}, "scoped_current_native_token"},
		{"dns_artifact", func(s *ScopedEnhancementExecution) func() {
			prior := dnsLoadedArtifactSHA256
			dnsLoadedArtifactSHA256 = "negative-dns-artifact"
			return func() { dnsLoadedArtifactSHA256 = prior }
		}, "scoped_current_dns_artifact"},
		{"dns_token", func(s *ScopedEnhancementExecution) func() {
			prior := dnsRuntimeToken
			dnsRuntimeToken = "negative-dns-token"
			return func() { dnsRuntimeToken = prior }
		}, "scoped_current_dns_token"},
		{"state_uninitialized", func(s *ScopedEnhancementExecution) func() {
			state.mu.Lock()
			prior := state.initialized
			state.initialized = false
			state.mu.Unlock()
			return func() { state.mu.Lock(); state.initialized = prior; state.mu.Unlock() }
		}, "scoped_current_state_uninitialized"},
		{"state_config_unloaded", func(s *ScopedEnhancementExecution) func() {
			state.mu.Lock()
			prior := state.configLoaded
			state.configLoaded = false
			state.mu.Unlock()
			return func() { state.mu.Lock(); state.configLoaded = prior; state.mu.Unlock() }
		}, "scoped_current_state_config_unloaded"},
		{"tun_identity", func(s *ScopedEnhancementExecution) func() {
			state.mu.Lock()
			prior := state.tun
			state.tun = nil
			state.mu.Unlock()
			return func() { state.mu.Lock(); state.tun = prior; state.mu.Unlock() }
		}, "scoped_current_tun_identity"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			_, s := scopedCurrentDiagnosticFixture(t)
			operations.Lock()
			restore := tc.mutate(s)
			operations.Unlock()
			before := s.lastUnixMS.Load()
			reason := ""
			got := s.currentWithReason(&reason)
			if !operations.TryLock() {
				t.Fatal("decline retained operations lock")
			}
			restore()
			operations.Unlock()
			if got || reason != tc.want || !s.retired.Load() || s.lastUnixMS.Load() != before || s.Current() {
				t.Fatal("negative predicate ordering/retirement/clock side effect changed", got, reason, tc.want, s.retired.Load())
			}
		})
	}
}

func TestScopedCurrentDiagnosticActualNativePublicationDeclinesAndCannotRevive(t *testing.T) {
	_, s := scopedCurrentDiagnosticFixture(t)
	tunnel.UpdateRules(tunnel.Rules(), nil, tunnel.RuleProviders())
	assertScopedCurrentDiagnosticDecline(t, s, "scoped_current_native_inspection")
	if !s.retired.Load() || s.Current() {
		t.Fatal("actual native table publication revived old diagnostic actor")
	}
}

func TestScopedCurrentDiagnosticPublicRevokeRetainsLeaseFence(t *testing.T) {
	f, s := scopedCurrentDiagnosticFixture(t)
	b := s.lease.Binding()
	payload, err := json.Marshal(map[string]any{"profile_id": b.ProfileID, "record_id": b.RecordID, "expected_record_revision": b.RecordRevision,
		"expected_record_sha256": b.RecordSHA256, "expected_collection_revision": b.CollectionRevision, "expected_slot_revision": b.SlotRevision})
	if err != nil {
		t.Fatal(err)
	}
	out, err := f.service.ExecuteCoreMutation(context.Background(), enhancementGrantNativeMutation(t, appservice.CoreMutationRevokeEnhancementGrant, payload, 50972))
	if err != nil || out == nil || out.State != appservice.MutationStateCommitted {
		t.Fatal("normal public revoke did not commit", err, out)
	}
	assertScopedCurrentDiagnosticDecline(t, s, "scoped_current_lease_declined")
	if s.retired.Load() || s.Current() {
		t.Fatal("Core lease decline changed independent native retirement semantics")
	}
}

func TestScopedCurrentDiagnosticPublicCollectionRevokeRetainsCohortFence(t *testing.T) {
	f := newEnhancementGrantNativeFixture(t)
	planning := scopedEnhancementDNSPlanning(t, f)
	_ = scopedEnhancementIssue(t, f, enhancementGrantNativePreview(t, f), 50973)
	core := scopedCollectionCore(t, f, planning)
	collection := scopedCollectionPrepare(t, core)
	if err := InstallScopedEnhancementExecutionCollection(context.Background(), collection, nil); err != nil {
		t.Fatal(err)
	}
	s := collection.private.set.sessions[0]
	reason := ""
	if !collection.Current() || !s.currentWithReason(&reason) || reason != "" || !s.Current() {
		t.Fatal("exact checked cohort altered the genuine current actor", reason)
	}
	b := s.lease.Binding()
	payload, err := json.Marshal(map[string]any{"profile_id": b.ProfileID, "record_id": b.RecordID, "expected_record_revision": b.RecordRevision,
		"expected_record_sha256": b.RecordSHA256, "expected_collection_revision": b.CollectionRevision, "expected_slot_revision": b.SlotRevision})
	if err != nil {
		t.Fatal(err)
	}
	out, err := f.service.ExecuteCoreMutation(context.Background(), enhancementGrantNativeMutation(t, appservice.CoreMutationRevokeEnhancementGrant, payload, 50974))
	if err != nil || out == nil || out.State != appservice.MutationStateCommitted {
		t.Fatal("normal public collection revoke did not commit", err, out)
	}
	assertScopedCurrentDiagnosticDecline(t, s, "scoped_cohort_current_collection_epoch")
	if s.retired.Load() || s.Current() {
		t.Fatal("Core cohort decline changed independent native retirement semantics")
	}
}

func TestScopedCurrentDiagnosticUnknownInputsRemainInert(t *testing.T) {
	for _, session := range []*ScopedEnhancementExecution{nil, {}} {
		for _, network := range []string{"", "unsupported", "udp"} {
			selected := session.SelectContext(context.Background(), tunnel.RouteResolution{Network: network})
			if selected.ScopedExecution != nil || selected.Enforce || selected.Adapter != "" || selected.DiagnosticStage != "" ||
				selected.DiagnosticReason != "scoped_input_declined" && selected.DiagnosticReason != "scoped_udp_lane_unavailable" {
				t.Fatal("unsupported input entered predicate diagnostics or minted authority", selected)
			}
		}
	}
}
