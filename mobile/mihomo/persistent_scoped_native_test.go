package mihomo

import (
	"bufio"
	"context"
	"crypto/sha256"
	"crypto/tls"
	"encoding/json"
	"fmt"
	C "github.com/metacubex/mihomo/constant"
	"github.com/metacubex/mihomo/tunnel"
	"io"
	"net"
	"net/http"
	"net/netip"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/seanbao/netpilot/internal/appservice"
	"github.com/seanbao/netpilot/internal/model"
	"github.com/seanbao/netpilot/internal/runtimecatalog"
)

func persistentScopedActualReader() appservice.RuntimeTemporaryTargetRouteAuthorityReader {
	base := runtimecatalog.NewTemporaryTargetReader(runtimecatalog.TemporaryTargetNativePort{PrepareScoped: PrepareRuntimeTemporaryTargetScoped, PrepareComparison: PrepareRuntimeTemporaryTargetScopedComparison, PrepareRecord: PrepareRuntimeTemporaryTargetScopedRecord, ReadScopedComparison: ReadRuntimeTemporaryTargetScopedComparison, ReadScopedExecution: ReadRuntimeTemporaryTargetScopedExecution})
	return runtimecatalog.NewScopedPersistentRepairReader(base, runtimecatalog.ScopedPersistentRepairNativePort{ReadSource: ReadRuntimePersistentRepairScopedSource, PrepareBinding: PrepareRuntimePersistentRepairScopedBinding, ReadExecution: ReadRuntimePersistentRepairScopedExecution})
}
func persistentScopedActualFixture(t *testing.T, ruleSuffix ...string) (nativeScopedComparisonFixture, appservice.RuntimePersistentRepairPreview) {
	t.Helper()
	f := scopedComparisonNativeFixture(t, "tls", nil, netip.MustParseAddr("8.8.8.8"), ruleSuffix...)
	return persistentScopedActualReview(t, f)
}
func completePersistentScopedComparison(t *testing.T, f nativeScopedComparisonFixture) {
	t.Helper()
	old := installedPersistentScopedHolder.Swap(nil)
	t.Cleanup(func() {
		clearInstalledPersistentTargetScopedHolder()
		installedPersistentScopedHolder.Store(old)
		persistentScopedUses.clearForTest()
	})
	if begin := beginManualVerification(t, f.r); begin.Disposition != "running" {
		t.Fatal(begin)
	}
	result := awaitManualVerification(t, f.r.Ticket, func(r targetVerificationReceipt) bool { return r.Disposition != "running" })
	if result.Disposition != "completed" || result.ComparisonIdentitySHA256 == "" {
		// Failure-only copies of the original returned receipt/preparation and
		// actual local peer counters. No new Current/source read, lock, retry or
		// renewed timeout can turn an unknown native admission into a comparison.
		binding := f.p.grant.Binding()
		t.Logf("actual diagnostic failure facts: receipt_started_ns=%d receipt_ended_ns=%d request_deadline_ms=%d preparation_issued_ms=%d preparation_until_ms=%d grant_until_ms=%d original_candidate=%s selected_candidate=%s actual_bad_calls=%d actual_good_calls=%d actual_origin_calls=%d internal_decline_stage=not_exported",
			result.StartedUnixNS, result.EndedUnixNS, f.r.DeadlineUnixMS, f.p.facts.IssuedAtUnixMS, f.p.facts.ValidUntilUnixMS,
			binding.ValidUntilUnixMS, f.p.facts.OriginalCandidateReference, f.r.ScopedSelectedCandidateReference,
			f.bad.Load(), f.good.Load(), f.originCalls.Load())
		t.Fatal("actual completed diagnostic", result)
	}
}

func persistentScopedActualReview(t *testing.T, f nativeScopedComparisonFixture) (nativeScopedComparisonFixture, appservice.RuntimePersistentRepairPreview) {
	t.Helper()
	completePersistentScopedComparison(t, f)
	b := f.p.grant.Binding()
	config := enhancementGrantNativeConfig(t, f.f.service, f.f.profile.ID)
	read, err := f.f.service.ReadRuntimePersistentRepairs(t.Context(), f.f.profile.ID)
	if err != nil {
		t.Fatal(err)
	}
	yes, no := true, false
	within, other := &yes, &no
	refs := f.p.branches[f.r.ScopedSelectedCandidateReference].RecipeObjectReferences()
	if refs.CandidateRootObjectID != "" && refs.CandidateRootObjectID != refs.RootObjectID {
		within, other = &no, &yes
	}
	preview, err := f.f.service.PreviewRuntimePersistentRepair(t.Context(), appservice.RuntimePersistentRepairPreviewRequest{Context: appservice.RuntimeTemporaryTargetRouteContextRequest{ProfileID: f.f.profile.ID, ExpectedConfigurationRevision: config.ConfigurationRevision, Scoped: &appservice.RuntimeTemporaryTargetScopedContextReference{ExpectedStateVersion: config.StateVersion, CatalogIdentitySHA256: b.CatalogIdentitySHA256, ObservationReference: f.p.facts.ObservationReference, Target: f.r.Target, GrantRecordID: b.RecordID, GrantRecordRevision: b.RecordRevision, GrantRecordSHA256: b.RecordSHA256, GrantSlotRevision: b.SlotRevision}}, ExpectedCollectionRevision: read.CollectionRevision, ComparisonReference: f.r.Ticket.VerificationID, SelectedCandidateReference: f.r.ScopedSelectedCandidateReference, PersistentPermissions: &appservice.RuntimePersistentRepairScopedPermissionIntent{WithinOriginalGroup: within, AllowSelectedOtherRoot: other, DirectToProxy: &no, ProxyToDirect: &no}}, persistentScopedActualReader())
	if err != nil || preview.Scoped == nil {
		t.Fatal("actual scoped persistent preview", err, preview)
	}
	return f, preview
}
func persistentScopedActualApply(t *testing.T, f nativeScopedComparisonFixture, p appservice.RuntimePersistentRepairPreview, nonce uint64) appservice.RuntimePersistentRepairReadResult {
	t.Helper()
	payload, err := json.Marshal(map[string]any{"acknowledge_expanded_scope": false, "acknowledge_persistent": true, "acknowledge_priority": false, "expected_collection_revision": p.CollectionRevision, "preview_id": p.PreviewID, "preview_sha256": p.PreviewSHA256, "profile_id": p.ProfileID})
	if err != nil {
		t.Fatal(err)
	}
	out, err := f.f.service.ExecuteCoreMutation(t.Context(), enhancementGrantNativeMutation(t, appservice.CoreMutationApplyRuntimePersistentRepair, payload, nonce))
	if err != nil || out == nil || out.State != appservice.MutationStateCommitted || out.PersistentRepair == nil {
		t.Fatal("actual independent persistent Apply", err, out)
	}
	read, err := f.f.service.ReadRuntimePersistentRepairs(t.Context(), f.f.profile.ID)
	if err != nil || len(read.Records) != 1 || read.Records[0].Scoped == nil {
		t.Fatal(err, read)
	}
	return read
}
func persistentScopedActualInstall(t *testing.T, f nativeScopedComparisonFixture, read appservice.RuntimePersistentRepairReadResult, previous *PersistentRepairScopedExecutionCollection) *PersistentRepairScopedExecutionCollection {
	t.Helper()
	leases := make([]*appservice.RuntimePersistentRepairScopedExecutionLease, 0, len(read.Records))
	for _, r := range read.Records {
		if r.Scoped == nil || r.State != appservice.RuntimePersistentRepairEnabled {
			continue
		}
		lease, err := f.f.service.PrepareRuntimePersistentRepairScopedExecution(t.Context(), appservice.RuntimePersistentRepairScopedExecutionRequest{ProfileID: read.ProfileID, RecordID: r.RecordID(), ExpectedRecordRevision: r.Revision, ExpectedRecordSHA256: r.RecordSHA256(), ExpectedCollectionRevision: read.CollectionRevision, ExpectedConfigurationRevision: read.ConfigurationRevision, ExpectedStateVersion: read.SourceStateVersion, CatalogIdentitySHA256: f.f.catalog.Catalog.IdentitySHA256}, persistentScopedActualReader().(appservice.RuntimePersistentRepairScopedBindingReader))
		if err != nil {
			t.Fatal("fresh independent actual native binding", err)
		}
		leases = append(leases, lease)
	}
	core, err := f.f.service.PrepareRuntimePersistentRepairScopedCollection(t.Context(), appservice.RuntimePersistentRepairScopedExecutionCollectionRequest{ProfileID: read.ProfileID, ExpectedStateVersion: read.SourceStateVersion, ExpectedConfigurationRevision: read.ConfigurationRevision, CatalogIdentitySHA256: f.f.catalog.Catalog.IdentitySHA256, ExpectedCollectionRevision: read.CollectionRevision, PreparedLeases: leases})
	if err != nil {
		t.Fatal(err)
	}
	next, err := PreparePersistentRepairScopedExecutionCollection(t.Context(), core)
	if err != nil {
		t.Fatal("opaque native holder", err)
	}
	if err := InstallPersistentRepairScopedExecutionCollection(t.Context(), next, previous); err != nil {
		t.Fatal("actual holder install", err)
	}
	return next
}
func TestPersistentScopedActualManualLedgerIndependentApplyFutureTLSBodyAndUse(t *testing.T) {
	f, p := persistentScopedActualFixture(t)
	if p.Scoped.Recipe.Kind != "original_group_member" || p.Scoped.Recipe.FirstMember == nil || p.Scoped.Recipe.FirstMember.Name != "healthy-alt" || p.Scoped.Recipe.OriginalRoot.Name != "Review" || p.Scoped.Recipe.SelectedRoot.Name != "Review" {
		t.Fatal("recipe flattened original root", p.Scoped.Recipe)
	}
	read := persistentScopedActualApply(t, f, p, 91881)
	holder := persistentScopedActualInstall(t, f, read, nil)
	if !holder.Installed() || (&PersistentRepairScopedExecutionCollection{}).Installed() {
		t.Fatal("installation identity")
	}
	status, err := f.f.service.ReadRuntimePersistentRepairsWithScopedExecution(t.Context(), f.f.profile.ID, persistentScopedActualReader().(appservice.RuntimePersistentRepairScopedExecutionReader))
	if err != nil || status.ExecutionStatuses[read.Records[0].RecordID()].State != "confirmed_active" {
		t.Fatal("actual installed status", err, status.ExecutionStatuses)
	}
	body, metadata, err := scopedComparisonFutureTLS(t, f, netip.MustParseAddr("8.8.8.8"))
	if err != nil || metadata.RouteScopedExecution == nil || fmt.Sprintf("%x", sha256.Sum256(body)) != f.r.HTTP.BodySHA256 || f.good.Load() != 2 || f.originCalls.Load() != 2 {
		t.Fatal("actual future persistent body", err, metadata, f.good.Load(), f.originCalls.Load())
	}
	rows := DrainRuntimePersistentRepairScopedUses(128)
	if len(rows) != 1 || !rows[0].NativeCurrent() || strings.Join(rows[0].Facts().AdapterChain, "/") != "healthy-alt/Review" || rows[0].Facts().UploadBytes == 0 || rows[0].Facts().DownloadBytes == 0 {
		t.Fatal("actual persistent use", rows)
	}
	uses, err := f.f.service.ReportRuntimeScopedPersistentRepairUses(t.Context(), f.f.profile.ID, rows)
	if err != nil || uses.AcceptedCount != 1 || len(uses.AcceptedAttemptReferences) != 1 {
		t.Fatal("actual durable persistent use", err, uses)
	}
	duplicate, err := f.f.service.ReportRuntimeScopedPersistentRepairUses(t.Context(), f.f.profile.ID, rows)
	if err != nil || duplicate.DuplicateCount != 1 || duplicate.AcceptedCount != 0 {
		t.Fatal("same actual terminal replay", err, duplicate)
	}
	AcknowledgeRuntimePersistentRepairScopedUses(rows, uses)
	if RuntimePersistentRepairScopedUsesPending(rows) {
		t.Fatal("real per-row ACK did not settle")
	}
	if _, m, err := scopedComparisonFutureTLS(t, f, netip.MustParseAddr("1.1.1.1")); err == nil || m.RouteScopedExecution != nil || f.good.Load() != 2 {
		t.Fatal("exact domain AND observed address broadened", err, m)
	}
	if after, _ := f.f.service.ReadRuntimePersistentRepairs(t.Context(), f.f.profile.ID); !reflect.DeepEqual(read.Records[0].Scoped, after.Records[0].Scoped) {
		t.Fatal("ordinary business renewed durable review")
	}
	if _, err := json.Marshal(holder); err == nil {
		t.Fatal("opaque installation serialized")
	}
	if err := InstallPersistentRepairScopedExecutionCollection(context.Background(), holder, holder); err == nil {
		t.Fatal("installed token reused")
	}
	current, _ := f.f.service.ReadRuntimePersistentRepairs(t.Context(), f.f.profile.ID)
	current = persistentScopedActualToggle(t, f, current, false, 91882)
	empty := persistentScopedActualInstall(t, f, current, holder)
	if _, m, err := scopedComparisonFutureTLS(t, f, netip.MustParseAddr("8.8.8.8")); err == nil || m.RouteScopedExecution != nil || f.good.Load() != 2 {
		t.Fatal("disabled recipe still executed", err, m)
	}
	current = persistentScopedActualToggle(t, f, current, true, 91883)
	active := persistentScopedActualInstall(t, f, current, empty)
	if body, m, err := scopedComparisonFutureTLS(t, f, netip.MustParseAddr("8.8.8.8")); err != nil || m.RouteScopedExecution == nil || fmt.Sprintf("%x", sha256.Sum256(body)) != f.r.HTTP.BodySHA256 {
		t.Fatal("reenabled independently current recipe", err, m)
	}
	if !active.Installed() {
		t.Fatal("actual replacement missing")
	}
	current, _ = f.f.service.ReadRuntimePersistentRepairs(t.Context(), f.f.profile.ID)
	r := current.Records[0]
	payload, _ := json.Marshal(map[string]any{"expected_collection_revision": current.CollectionRevision, "expected_record_revision": r.Revision, "expected_record_sha256": r.RecordSHA256(), "profile_id": current.ProfileID, "record_id": r.RecordID()})
	result, err := f.f.service.ExecuteCoreMutation(t.Context(), enhancementGrantNativeMutation(t, appservice.CoreMutationRevokeRuntimePersistentRepair, payload, 91884))
	if err != nil || result.State != appservice.MutationStateCommitted {
		t.Fatal("public persistent revoke", err, result)
	}
	current, _ = f.f.service.ReadRuntimePersistentRepairs(t.Context(), f.f.profile.ID)
	_ = persistentScopedActualInstall(t, f, current, active)
	if _, m, err := scopedComparisonFutureTLS(t, f, netip.MustParseAddr("8.8.8.8")); err == nil || m.RouteScopedExecution != nil {
		t.Fatal("revoked recipe executed future body", err, m)
	}
}

func persistentScopedActualToggle(t *testing.T, f nativeScopedComparisonFixture, read appservice.RuntimePersistentRepairReadResult, enabled bool, nonce uint64) appservice.RuntimePersistentRepairReadResult {
	t.Helper()
	r := read.Records[0]
	payload, _ := json.Marshal(map[string]any{"enabled": enabled, "expected_collection_revision": read.CollectionRevision, "expected_configuration_revision": read.ConfigurationRevision, "expected_record_revision": r.Revision, "expected_record_sha256": r.RecordSHA256(), "profile_id": read.ProfileID, "record_id": r.RecordID()})
	out, err := f.f.service.ExecuteCoreMutation(t.Context(), enhancementGrantNativeMutation(t, appservice.CoreMutationSetRuntimePersistentRepairEnabled, payload, nonce))
	if err != nil || out.State != appservice.MutationStateCommitted {
		t.Fatal("independent persistent toggle", err, out)
	}
	next, err := f.f.service.ReadRuntimePersistentRepairs(t.Context(), read.ProfileID)
	if err != nil {
		t.Fatal(err)
	}
	return next
}

func TestPersistentScopedActualEqualContentSourceABARequiresReview(t *testing.T) {
	f, p := persistentScopedActualFixture(t)
	read := persistentScopedActualApply(t, f, p, 91901)
	h := persistentScopedActualInstall(t, f, read, nil)
	f.f.outer.ForceSet("healthy-alt")
	f.f.outer.ForceSet("Inner")
	if h.Installed() {
		t.Fatal("old Native source revived through manual selection ABA")
	}
	publication := f.p.grant.Binding().Publication
	catalog, err := f.f.service.AdmitRuntimeRouteCatalog(t.Context(), appservice.RuntimeCatalogAdmissionRequest{ProfileID: read.ProfileID, ExpectedStateVersion: read.SourceStateVersion, ExpectedConfigurationRevision: read.ConfigurationRevision, ExpectedOwnerEpoch: publication.OwnerEpoch, ExpectedArtifactSHA256: publication.ArtifactSHA256, NowUnixMS: time.Now().UnixMilli()}, temporaryScopedActualReader())
	if err != nil {
		t.Fatal("actual parser recapture after ABA", err)
	}
	reader := persistentScopedActualReader().(appservice.RuntimePersistentRepairScopedBindingReader)
	err = f.f.service.ReconcileRuntimePersistentRepairScopedBindings(t.Context(), appservice.RuntimePersistentRepairScopedExecutionCollectionRequest{ProfileID: read.ProfileID, ExpectedStateVersion: read.SourceStateVersion, ExpectedConfigurationRevision: read.ConfigurationRevision, CatalogIdentitySHA256: catalog.Catalog.IdentitySHA256, ExpectedCollectionRevision: read.CollectionRevision}, reader)
	if err != nil {
		t.Fatal("actual source audit", err)
	}
	current, err := f.f.service.ReadRuntimePersistentRepairs(t.Context(), read.ProfileID)
	if err != nil || current.Records[0].State != appservice.RuntimePersistentRepairNeedsReview || !reflect.DeepEqual(current.Records[0].Scoped, read.Records[0].Scoped) {
		t.Fatal("ABA silently rebound durable recipe", err, current)
	}
	if _, m, err := scopedComparisonFutureTLS(t, f, netip.MustParseAddr("8.8.8.8")); err == nil || m.RouteScopedExecution != nil || f.good.Load() != 1 {
		t.Fatal("needs-review record executed", err, m)
	}
}

func TestPersistentScopedActualThirtySecondReadExpiryFreshIndependentRecordBinding(t *testing.T) {
	f, p := persistentScopedActualFixture(t)
	read := persistentScopedActualApply(t, f, p, 91905)
	h := persistentScopedActualInstall(t, f, read, nil)
	original := persistentScopedDetached(read.Records[0].Scoped)
	until := time.UnixMilli(h.private.binding.ValidUntilUnixMS).Add(20 * time.Millisecond)
	if wait := time.Until(until); wait > 0 {
		time.Sleep(wait)
	}
	if h.Installed() {
		t.Fatal("short native metadata deadline renewed")
	}
	if _, m, err := scopedComparisonFutureTLS(t, f, netip.MustParseAddr("8.8.8.8")); err == nil || m.RouteScopedExecution != nil {
		t.Fatal("expired runtime actor used", err, m)
	}
	current, err := f.f.service.ReadRuntimePersistentRepairs(t.Context(), read.ProfileID)
	if err != nil {
		t.Fatal(err)
	}
	publication := h.private.binding.Publication
	catalog, err := f.f.service.AdmitRuntimeRouteCatalog(t.Context(), appservice.RuntimeCatalogAdmissionRequest{ProfileID: read.ProfileID, ExpectedStateVersion: current.SourceStateVersion, ExpectedConfigurationRevision: current.ConfigurationRevision, ExpectedOwnerEpoch: publication.OwnerEpoch, ExpectedArtifactSHA256: publication.ArtifactSHA256, NowUnixMS: time.Now().UnixMilli()}, temporaryScopedActualReader())
	if err != nil {
		t.Fatal("actual native readmission", err)
	}
	f.f.catalog = catalog
	fresh := persistentScopedActualInstall(t, f, current, h)
	if fresh.private.leases[0] == h.private.leases[0] || fresh.private.bindings[0].actor == h.private.bindings[0].actor || h.Installed() || !fresh.Installed() {
		t.Fatal("expired actor renewed in place")
	}
	body, m, err := scopedComparisonFutureTLS(t, f, netip.MustParseAddr("8.8.8.8"))
	if err != nil || m.RouteScopedExecution == nil || fmt.Sprintf("%x", sha256.Sum256(body)) != f.r.HTTP.BodySHA256 {
		t.Fatal("saved independent review could not fresh bind actual same source", err, m)
	}
	after, _ := f.f.service.ReadRuntimePersistentRepairs(t.Context(), read.ProfileID)
	if !reflect.DeepEqual(original, after.Records[0].Scoped) {
		t.Fatal("metadata issuance rewrote/renewed reviewed provenance")
	}
}

func TestPersistentScopedActualSubRuleOutputKeepsNativeUIDRejection(t *testing.T) {
	f, p := persistentScopedActualFixture(t, `sub-rules:
  repair:
    - UID,12345,REJECT
    - DOMAIN,blocked.example,REJECT
    - MATCH,Review
rules:
  - UID,54321,REJECT
  - SUB-RULE,(DOMAIN,example.com),repair
  - MATCH,DIRECT
`)
	if p.Scoped.Rule.RuleIndex != 1 || p.Scoped.Rule.BindingOrdinal == p.Scoped.Rule.RuleIndex || p.Scoped.Rule.ResolutionKind != "concrete_rule" {
		t.Fatal("actual nested output anchor flattened", p.Scoped.Rule)
	}
	read := persistentScopedActualApply(t, f, p, 91911)
	_ = persistentScopedActualInstall(t, f, read, nil)
	body, m, err := persistentScopedFutureTLSUID(t, f, 22222)
	if err != nil || m.RouteScopedExecution == nil || m.Uid != 22222 || m.RouteRuleIndex != p.Scoped.Rule.RuleIndex || fmt.Sprintf("%x", sha256.Sum256(body)) != f.r.HTTP.BodySHA256 {
		t.Fatal("actual nested original match lost UID or scope", err, m)
	}
	beforeGood, beforeOrigin := f.good.Load(), f.originCalls.Load()
	if _, m, err := persistentScopedFutureTLSUID(t, f, 12345); err == nil || m.RouteScopedExecution != nil || m.Uid != 12345 || f.good.Load() != beforeGood || f.originCalls.Load() != beforeOrigin {
		t.Fatal("persistent recipe crossed nested native UID rejection", err, m)
	}
	if _, m, err := persistentScopedFutureTLSUID(t, f, 54321); err == nil || m.RouteScopedExecution != nil || f.good.Load() != beforeGood {
		t.Fatal("persistent recipe crossed earlier top-level UID rejection", err, m)
	}
}

func TestPersistentScopedActualSelectedOtherRootKeepsNativeFallbackPolicy(t *testing.T) {
	f := scopedComparisonNativeConfiguredFixture(t, "tls", nil, netip.MustParseAddr("8.8.8.8"), scopedComparisonNativeOptions{extraGroups: "  - {name: OtherGood, type: fallback, proxies: [healthy-alt, local-proxy]}\n", selectedRoot: "OtherGood", otherGroups: []string{"OtherGood"}, within: false})
	f, p := persistentScopedActualReview(t, f)
	if p.Scoped.Recipe.Kind != "native_root" || p.Scoped.Recipe.FirstMember != nil || p.Scoped.Recipe.SelectedRoot.Name != "OtherGood" || p.Scoped.Recipe.SelectedRoot.Kind != "Fallback" || !p.Scoped.Permissions.AllowSelectedOtherRoot || p.Scoped.Permissions.WithinOriginalGroup {
		t.Fatal("selected native root flattened or permissions broadened", p.Scoped)
	}
	read := persistentScopedActualApply(t, f, p, 91931)
	_ = persistentScopedActualInstall(t, f, read, nil)
	body, m, err := scopedComparisonFutureTLS(t, f, netip.MustParseAddr("8.8.8.8"))
	if err != nil || m.RouteScopedExecution == nil || fmt.Sprintf("%x", sha256.Sum256(body)) != f.r.HTTP.BodySHA256 {
		t.Fatal("other root actual native-policy socket", err, m)
	}
	uses := DrainRuntimePersistentRepairScopedUses(128)
	if len(uses) != 1 || strings.Join(uses[0].Facts().AdapterChain, "/") != "healthy-alt/OtherGood" {
		t.Fatal("other root was relabeled or flattened to original group", uses)
	}
	if f.f.outer.Now() != "Inner" || f.f.inner.Now() != "local-proxy" {
		t.Fatal("persistent other-root actor changed original manual selections")
	}
}

func TestPersistentScopedActualProviderRoleAndContentChangeNeedsReview(t *testing.T) {
	dir := t.TempDir()
	oldHome := C.Path.HomeDir()
	C.SetHomeDir(dir)
	t.Cleanup(func() { C.SetHomeDir(oldHome) })
	providerFile := filepath.Join(dir, "verified.yaml")
	f := scopedComparisonNativeConfiguredFixture(t, "tls", nil, netip.MustParseAddr("8.8.8.8"), scopedComparisonNativeOptions{providerFile: providerFile, within: true})
	f, p := persistentScopedActualReview(t, f)
	role := p.Scoped.Recipe.FirstMember
	if role == nil || role.SourceKind != "provider" || role.ProviderName != "verified" || role.ConfigurationSHA256 == "" || role.SemanticSHA256 == "" {
		t.Fatal("provider leaf collapsed to configured/global name", p.Scoped.Recipe)
	}
	read := persistentScopedActualApply(t, f, p, 91941)
	h := persistentScopedActualInstall(t, f, read, nil)
	body, m, err := scopedComparisonFutureTLS(t, f, netip.MustParseAddr("8.8.8.8"))
	if err != nil || m.RouteScopedExecution == nil || fmt.Sprintf("%x", sha256.Sum256(body)) != f.r.HTTP.BodySHA256 {
		t.Fatal("actual provider selected future body", err, m)
	}
	// A real test-owned provider resource changes independently of the original
	// Core YAML. Update reads that file through the actual Mihomo provider.
	if err := os.WriteFile(providerFile, []byte("proxies:\n  - {name: healthy-alt, type: http, server: '127.0.0.1', port: 1}\n"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := tunnel.Providers()["verified"].Update(); err != nil {
		t.Fatal("actual provider content update", err)
	}
	if h.Installed() {
		t.Fatal("changed provider kept old native actor")
	}
	current, err := f.f.service.ReadRuntimePersistentRepairs(t.Context(), read.ProfileID)
	if err != nil {
		t.Fatal(err)
	}
	publication := h.private.binding.Publication
	catalog, err := f.f.service.AdmitRuntimeRouteCatalog(t.Context(), appservice.RuntimeCatalogAdmissionRequest{ProfileID: read.ProfileID, ExpectedStateVersion: current.SourceStateVersion, ExpectedConfigurationRevision: current.ConfigurationRevision, ExpectedOwnerEpoch: publication.OwnerEpoch, ExpectedArtifactSHA256: publication.ArtifactSHA256, NowUnixMS: time.Now().UnixMilli()}, temporaryScopedActualReader())
	if err != nil {
		t.Fatal(err)
	}
	err = f.f.service.ReconcileRuntimePersistentRepairScopedBindings(t.Context(), appservice.RuntimePersistentRepairScopedExecutionCollectionRequest{ProfileID: read.ProfileID, ExpectedStateVersion: current.SourceStateVersion, ExpectedConfigurationRevision: current.ConfigurationRevision, CatalogIdentitySHA256: catalog.Catalog.IdentitySHA256, ExpectedCollectionRevision: current.CollectionRevision}, persistentScopedActualReader().(appservice.RuntimePersistentRepairScopedBindingReader))
	if err != nil {
		t.Fatal("actual provider source audit", err)
	}
	after, err := f.f.service.ReadRuntimePersistentRepairs(t.Context(), read.ProfileID)
	if err != nil || after.Records[0].State != appservice.RuntimePersistentRepairNeedsReview || after.ConfigurationRevision != read.ConfigurationRevision || !reflect.DeepEqual(after.Records[0].Scoped, read.Records[0].Scoped) {
		t.Fatal("provider change silently rebound/rewrote original config", err, after)
	}
}

func TestPersistentScopedActualRevocationDoesNotTruncateAlreadySentBodyOrLoseOriginalUse(t *testing.T) {
	persistentScopedActualHeldBodyScenario(t, 0)
}
func TestPersistentScopedActualOriginalHeldBodyUseSurvivesIssuedBookEviction(t *testing.T) {
	persistentScopedActualHeldBodyScenario(t, 34)
}
func persistentScopedActualHeldBodyScenario(t *testing.T, republications int) {
	gate := make(chan struct{})
	defer close(gate)
	f := scopedComparisonNativeFixture(t, "tls", gate, netip.MustParseAddr("8.8.8.8"))
	released, abort := make(chan struct{}), make(chan struct{})
	// On a failed review join the sender before closing the server gate.
	// Otherwise a delayed send can panic in a subsequent test.
	defer func() { close(abort); <-released }()
	go func() {
		defer close(released)
		until := time.Now().Add(2 * time.Second)
		for f.originCalls.Load() == 0 && time.Now().Before(until) {
			select {
			case <-abort:
				return
			case <-time.After(time.Millisecond):
			}
		}
		select {
		case <-abort:
		case gate <- struct{}{}:
		case <-time.After(time.Second):
		}
	}()
	f, p := persistentScopedActualReview(t, f)
	<-released
	read := persistentScopedActualApply(t, f, p, 91951)
	h := persistentScopedActualInstall(t, f, read, nil)
	type result struct {
		body     []byte
		metadata *C.Metadata
		err      error
	}
	done := make(chan result, 1)
	go func() {
		body, m, err := scopedComparisonFutureTLS(t, f, netip.MustParseAddr("8.8.8.8"))
		done <- result{body, m, err}
	}()
	until := time.Now().Add(time.Second)
	for f.originCalls.Load() < 2 && time.Now().Before(until) {
		time.Sleep(time.Millisecond)
	}
	if f.originCalls.Load() != 2 {
		t.Fatal("real selected request never entered origin before revoke")
	}
	originalCohort := h.private.core
	for i := 0; i < republications; i++ {
		h = persistentScopedActualInstall(t, f, read, h)
	}
	r := read.Records[0]
	payload, _ := json.Marshal(map[string]any{"expected_collection_revision": read.CollectionRevision, "expected_record_revision": r.Revision, "expected_record_sha256": r.RecordSHA256(), "profile_id": read.ProfileID, "record_id": r.RecordID()})
	out, err := f.f.service.ExecuteCoreMutation(t.Context(), enhancementGrantNativeMutation(t, appservice.CoreMutationRevokeRuntimePersistentRepair, payload, 91952))
	if err != nil || out.State != appservice.MutationStateCommitted {
		t.Fatal("actual revoke while existing body is held", err, out)
	}
	revoked, err := f.f.service.ReadRuntimePersistentRepairs(t.Context(), read.ProfileID)
	if err != nil {
		t.Fatal(err)
	}
	_ = persistentScopedActualInstall(t, f, revoked, h)
	select {
	case <-done:
		t.Fatal("revocation truncated held existing body")
	default:
	}
	gate <- struct{}{}
	completed := <-done
	if completed.err != nil || completed.metadata.RouteScopedExecution == nil || fmt.Sprintf("%x", sha256.Sum256(completed.body)) != f.r.HTTP.BodySHA256 || f.good.Load() != 2 || f.originCalls.Load() != 2 {
		t.Fatal("existing original request/body was truncated or replayed", completed.err, completed.metadata)
	}
	uses := DrainRuntimePersistentRepairScopedUses(128)
	if len(uses) != 1 || !uses[0].NativeCurrent() {
		t.Fatal("late actual original use custody lost", uses)
	}
	if retained, ok := uses[0].(appservice.RuntimePersistentRepairScopedUseCollectionWitness); !ok || retained.ScopedUseCollection() != originalCohort {
		t.Fatal("original allocated cohort custody was replaced by metadata refresh")
	}
	if republications > 0 {
		if _, err := f.f.service.ReportRuntimeScopedPersistentRepairUses(t.Context(), read.ProfileID, []appservice.RuntimePersistentRepairScopedUseWitness{persistentScopedUseWithoutCollection{uses[0]}}); err == nil {
			t.Fatal("old issuance book was not actually evicted; late-use regression fixture ineffective")
		}
	}
	receipt, err := f.f.service.ReportRuntimeScopedPersistentRepairUses(t.Context(), read.ProfileID, uses)
	if err != nil || receipt.AcceptedCount != 1 {
		t.Fatal("revoked independent record lost historical actual use", err, receipt)
	}
	AcknowledgeRuntimePersistentRepairScopedUses(uses, receipt)
	if _, m, err := scopedComparisonFutureTLS(t, f, netip.MustParseAddr("8.8.8.8")); err == nil || m.RouteScopedExecution != nil || f.good.Load() != 2 {
		t.Fatal("late terminal renewed future execution", err, m)
	}
}

type persistentScopedUseWithoutCollection struct {
	appservice.RuntimePersistentRepairScopedUseWitness
}

func TestPersistentScopedActualSQLiteCloseOpenFreshBindingFromIndependentCommittedRecord(t *testing.T) {
	dir := t.TempDir()
	svc, err := appservice.Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	f := scopedComparisonNativeConfiguredFixture(t, "tls", nil, netip.MustParseAddr("8.8.8.8"), scopedComparisonNativeOptions{within: true, service: svc})
	f, p := persistentScopedActualReview(t, f)
	read := persistentScopedActualApply(t, f, p, 91961)
	h := persistentScopedActualInstall(t, f, read, nil)
	saved := persistentScopedDetached(read.Records[0].Scoped)
	if err := svc.Close(); err != nil {
		t.Fatal("actual SQLite owner close", err)
	}
	if f.p.grant.Current() || h.private.leases[0].Current() {
		t.Fatal("closed owner kept original private grant/lease")
	}
	reopened, err := appservice.Open(dir)
	if err != nil {
		t.Fatal("actual independent SQLite reopen", err)
	}
	t.Cleanup(func() { _ = reopened.Close() })
	current, err := reopened.ReadRuntimePersistentRepairs(t.Context(), read.ProfileID)
	if err != nil || len(current.Records) != 1 || !reflect.DeepEqual(saved, current.Records[0].Scoped) {
		t.Fatal("actual durable independent review was lost/rewritten", err, current)
	}
	if len(current.ExecutionStatuses) != 0 && current.ExecutionStatuses[current.Records[0].RecordID()].State == "confirmed_active" {
		t.Fatal("stored desired record reconstructed an installed actor")
	}
	publication := h.private.binding.Publication
	config, err := reopened.RuntimeConfig(t.Context(), model.ListRuntimeConfigRequest{ProfileID: read.ProfileID})
	if err != nil {
		t.Fatal(err)
	}
	yes := true
	artifact, err := reopened.PrepareTunnelArtifact(t.Context(), model.PrepareTunnelArtifactRequest{ProfileID: read.ProfileID, MinimumStateVersion: config.StateVersion, Target: model.TunnelArtifactTargetMihomo, SmartRouting: &yes, HostExecutionCapability: &model.TunnelArtifactHostExecutionCapability{CapabilityID: "netpilot.android.mihomo", Revision: 1, Platform: model.HostPlatformAndroid, IngressMode: model.TunnelArtifactIngressModeTun, Tun: &model.TunnelArtifactTunExecutionCapability{Addresses: []string{"172.19.0.1/30"}, MTU: 9000, DNSCaptureMode: model.TunnelArtifactDNSCaptureModeHijack, DNSAddresses: []string{"172.19.0.2"}, AutoRoute: &yes, StrictRoute: &yes, Stack: "system"}, RouteAutoDetectInterface: &yes, RuleSetPolicy: model.TunnelArtifactRuleSetPolicyEngineManagedRemote, OwnerRuleResolution: model.TunnelArtifactOwnerRuleResolutionUnavailable}})
	if err != nil || "sha256:"+artifact.ConfigHash != publication.ArtifactSHA256 {
		t.Fatal("restart actual artifact re-issuance changed original loaded YAML", err)
	}
	catalog, err := reopened.AdmitRuntimeRouteCatalog(t.Context(), appservice.RuntimeCatalogAdmissionRequest{ProfileID: read.ProfileID, ExpectedStateVersion: current.SourceStateVersion, ExpectedConfigurationRevision: current.ConfigurationRevision, ExpectedOwnerEpoch: publication.OwnerEpoch, ExpectedArtifactSHA256: publication.ArtifactSHA256, NowUnixMS: time.Now().UnixMilli()}, temporaryScopedActualReader())
	if err != nil {
		t.Fatal("actual same source readmission after Core restart", err)
	}
	f.f.service, f.f.catalog = reopened, catalog
	fresh := persistentScopedActualInstall(t, f, current, h)
	if fresh.private.leases[0] == h.private.leases[0] || fresh.private.bindings[0].actor == h.private.bindings[0].actor || !fresh.Installed() {
		t.Fatal("restart restored old private actor instead of fresh committed-record binding")
	}
	body, m, err := scopedComparisonFutureTLS(t, f, netip.MustParseAddr("8.8.8.8"))
	if err != nil || m.RouteScopedExecution == nil || fmt.Sprintf("%x", sha256.Sum256(body)) != f.r.HTTP.BodySHA256 || f.good.Load() != 2 {
		t.Fatal("reopened durable independently authorized record could not execute future actual body", err, m)
	}
	uses := DrainRuntimePersistentRepairScopedUses(128)
	receipt, err := reopened.ReportRuntimeScopedPersistentRepairUses(t.Context(), read.ProfileID, uses)
	if err != nil || receipt.AcceptedCount != 1 {
		t.Fatal("actual restart use custody", err, receipt)
	}
	AcknowledgeRuntimePersistentRepairScopedUses(uses, receipt)
	final, _ := reopened.ReadRuntimePersistentRepairs(t.Context(), read.ProfileID)
	if !reflect.DeepEqual(saved, final.Records[0].Scoped) {
		t.Fatal("fresh runtime actor changed immutable original review")
	}
}
func persistentScopedFutureTLSUID(t *testing.T, f nativeScopedComparisonFixture, uid uint32) ([]byte, *C.Metadata, error) {
	t.Helper()
	client, ingress := net.Pipe()
	m := &C.Metadata{Type: C.INNER, NetWork: C.TCP, DNSMode: C.DNSMapping, Host: f.r.Target.Value, DstIP: netip.MustParseAddr("8.8.8.8"), DstPort: f.r.Target.Port, SrcIP: netip.MustParseAddr("127.0.0.1"), SrcPort: 32104, Uid: uid}
	done := make(chan struct{})
	go func() { tunnel.Tunnel.HandleTCPConn(ingress, m); close(done) }()
	connection := tls.Client(client, &tls.Config{RootCAs: f.roots, ServerName: f.r.Target.Value, MinVersion: tls.VersionTLS12})
	_ = connection.SetDeadline(time.Now().Add(3 * time.Second))
	err := connection.Handshake()
	var body []byte
	if err == nil {
		_, err = fmt.Fprintf(connection, "GET / HTTP/1.1\r\nHost: %s:443\r\nConnection: close\r\n\r\n", f.r.Target.Value)
		if err == nil {
			response, readErr := http.ReadResponse(bufio.NewReader(connection), nil)
			err = readErr
			if err == nil {
				body, err = io.ReadAll(io.LimitReader(response.Body, 1025))
				_ = response.Body.Close()
				if response.StatusCode != 200 {
					err = fmt.Errorf("status %d", response.StatusCode)
				}
			}
		}
	}
	_ = connection.Close()
	select {
	case <-done:
	case <-time.After(4 * time.Second):
		t.Fatal("actual UID business flow did not settle")
	}
	return body, m, err
}
