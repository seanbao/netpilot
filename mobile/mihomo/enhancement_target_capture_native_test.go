package mihomo

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"net/netip"
	"testing"
	"time"

	"github.com/metacubex/mihomo/tunnel"
	"github.com/seanbao/netpilot/internal/appservice"
	"github.com/seanbao/netpilot/internal/routing"
)

func actualTargetReview(t *testing.T, f enhancementGrantNativeFixture, within bool) appservice.EnhancementGrantReview {
	t.Helper()
	config := enhancementGrantNativeConfig(t, f.service, f.profile.ID)
	choices, err := f.service.ReadEnhancementTargetChoices(context.Background(), appservice.EnhancementTargetChoicesRequest{ProfileID: f.profile.ID,
		ExpectedStateVersion: config.StateVersion, ExpectedConfigurationRevision: config.ConfigurationRevision, CatalogIdentitySHA256: f.catalog.Catalog.IdentitySHA256, Limit: 64})
	if err != nil {
		t.Fatal(err)
	}
	for _, c := range choices.Choices {
		if c.Target.Value != "scope.example" || c.Rule.OriginalAdapter != "Review" {
			continue
		}
		deny := false
		review, err := f.service.PreviewEnhancementTargetGrant(context.Background(), appservice.EnhancementTargetGrantReviewRequest{ProfileID: f.profile.ID,
			ExpectedStateVersion: config.StateVersion, ExpectedConfigurationRevision: config.ConfigurationRevision, CatalogIdentitySHA256: f.catalog.Catalog.IdentitySHA256,
			ObservationReference: c.ObservationReference, Target: c.Target, Permissions: appservice.EnhancementGrantPermissionIntent{WithinOriginalGroup: &within,
				OtherGroupNames: []string{}, DirectToProxy: &deny, ProxyToDirect: &deny, ActiveProbe: &deny, Hedge: &deny}})
		if err != nil {
			t.Fatal(err)
		}
		return review
	}
	t.Fatal("no actual scope.example first-match observation")
	return appservice.EnhancementGrantReview{}
}

func TestTargetSpecificityUsesOnlyUniqueExactGrantAndNeverBorrowsLowerPermission(t *testing.T) {
	for _, lower := range []string{"group", "rule", "rule-and-group"} {
		t.Run("target-over-"+lower, func(t *testing.T) {
			drainScopedTCPQueueForTest()
			f, socks, planning := scopedSocketFixture(t)
			socks.mu.Lock()
			socks.allowedTCP = map[string]bool{"other.example:80": true}
			socks.mu.Unlock()
			if lower == "rule-and-group" {
				scopedEnhancementIssue(t, f, scopedSocketReview(t, f, false, true), 48203)
			}
			lowerOwner := scopedEnhancementIssue(t, f, scopedSocketReview(t, f, lower != "group", true), 48201)
			first, learner := scopedMigrationRefresh(t, f, planning, nil)
			if body, _, err := scopedTCPExchange(t, "scope.example"); err != nil || sha256.Sum256(body) != sha256.Sum256(socks.body) {
				t.Fatal("lower real grant positive", err)
			}
			_ = DrainScopedEnhancementTCPOutcomes(64)
			// This exact TARGET owns this endpoint's authorized member choice;
			// the lower grant is neither merged nor an alternative owner.
			_ = scopedEnhancementIssue(t, f, actualTargetReview(t, f, true), 48202)
			next, _ := scopedMigrationRefresh(t, f, planning, first)
			before := socks.tcpConnects.Load()
			if body, m, err := scopedTCPExchange(t, "scope.example"); err != nil || sha256.Sum256(body) != sha256.Sum256(socks.body) || m.RouteScopedExecution == nil || socks.tcpConnects.Load() != before+1 {
				t.Fatal("unique exact TARGET did not own real traffic", err)
			}
			rows := DrainScopedEnhancementTCPOutcomes(64)
			if len(rows) == 0 {
				t.Fatal("exact owned native attempt did not produce actual outcome")
			}
			for _, w := range rows {
				if w.Lease().Binding().Scope.Kind != "target" {
					t.Fatal("record ordering chose lower scope")
				}
			}
			// A duplicate registration of the real confirmed TARGET is an
			// ambiguous same-specificity owner, not additional permission.
			actualSet := installedScopedEnhancements.Load()
			var realTarget *ScopedEnhancementExecution
			for _, s := range actualSet.sessions {
				if s.facts.ScopeKind == "target" {
					realTarget = s
				}
			}
			duplicate := &installedScopedEnhancementSet{collection: actualSet.collection, sessions: append(append([]*ScopedEnhancementExecution{}, actualSet.sessions...), realTarget)}
			installedScopedEnhancements.Store(duplicate)
			if body, m, err := scopedTCPExchange(t, "scope.example"); err == nil || len(body) != 0 || m.RouteScopedExecution != nil || socks.tcpConnects.Load() != before+1 {
				t.Fatal("duplicate exactTARGET owner merged permissions")
			}
			installedScopedEnhancements.Store(actualSet)
			if body, m, err := scopedTCPExchange(t, "other.example"); err != nil || sha256.Sum256(body) != sha256.Sum256(socks.body) ||
				socks.tcpConnects.Load() != before+2 || m.RouteGrantSHA256 != lowerOwner.Binding().RecordSHA256 {
				t.Fatal("different endpoint lost independent lower grant", err)
			}
			_ = DrainScopedEnhancementTCPOutcomes(64)
			// Actual capability removal while the same lower native session is
			// still installed/current must preserve the exact declaration fence.
			set := installedScopedEnhancements.Load()
			var targetSession *ScopedEnhancementExecution
			for _, s := range set.sessions {
				if s.facts.ScopeKind == "target" {
					targetSession = s
				}
			}
			if targetSession == nil || !next.Current() {
				t.Fatal("real target cohort not installed")
			}
			lease := targetSession.lease
			targetSession.lease = nil
			if body, m, err := scopedTCPExchange(t, "scope.example"); err == nil || len(body) != 0 || m.RouteScopedExecution != nil || socks.tcpConnects.Load() != before+2 {
				t.Fatal("missing target lease borrowed lower permission")
			}
			targetSession.lease = lease
			targetSession.retired.Store(true)
			if body, m, err := scopedTCPExchange(t, "scope.example"); err == nil || len(body) != 0 || m.RouteScopedExecution != nil || socks.tcpConnects.Load() != before+2 {
				t.Fatal("retired target declaration fell through to lower scope")
			}
			_ = learner
		})
	}
}

func TestTargetObservedActualRejectAndLocalCannotBecomePermission(t *testing.T) {
	f, _, _ := scopedSocketFixture(t)
	_, _, _ = scopedTCPExchange(t, "blocked.example")
	_, _, _ = scopedTCPExchangeDestination(t, "direct.example", 80, netip.MustParseAddr("127.0.0.1"))
	config := enhancementGrantNativeConfig(t, f.service, f.profile.ID)
	choices, err := f.service.ReadEnhancementTargetChoices(context.Background(), appservice.EnhancementTargetChoicesRequest{ProfileID: f.profile.ID,
		ExpectedStateVersion: config.StateVersion, ExpectedConfigurationRevision: config.ConfigurationRevision, CatalogIdentitySHA256: f.catalog.Catalog.IdentitySHA256, Limit: 64})
	if err != nil {
		t.Fatal(err)
	}
	for _, c := range choices.Choices {
		if c.Target.Value == "blocked.example" || c.Target.Value == "127.0.0.1" {
			t.Fatal("actual rejected/local occurrence became an eligible grant choice", c)
		}
	}
	operations.Lock()
	defer operations.Unlock()
	for _, observed := range nativeObservedTargetMatches {
		facts := observed.native.Facts()
		if facts.Resolution.Host == "blocked.example" && facts.Binding.Disposition != "reject" {
			t.Fatal("actual readonly reject first-match was rewritten")
		}
	}
	_ = tunnel.Status()
}

func TestTargetEnhancementActualObservedFirstMatchPublicConfirmColdAndHot(t *testing.T) {
	drainScopedTCPQueueForTest()
	f, socks, planning := scopedSocketFixture(t)
	// A real ordinary access hits the original broken SOCKS leaf. Observation
	// occurs before its real dial; reading later never manufactures a request.
	if body, m, err := scopedTCPExchange(t, "scope.example"); err == nil || len(body) != 0 || m.RouteScopedExecution != nil || socks.tcpConnects.Load() != 0 {
		t.Fatal("ungranted ordinary access became enhanced")
	}
	config := enhancementGrantNativeConfig(t, f.service, f.profile.ID)
	choices, err := f.service.ReadEnhancementTargetChoices(context.Background(), appservice.EnhancementTargetChoicesRequest{ProfileID: f.profile.ID,
		ExpectedStateVersion: config.StateVersion, ExpectedConfigurationRevision: config.ConfigurationRevision, CatalogIdentitySHA256: f.catalog.Catalog.IdentitySHA256, Limit: 64})
	if err != nil || len(choices.Choices) == 0 {
		t.Fatal("actual first-match choices unavailable", err, choices)
	}
	var choice appservice.EnhancementTargetChoice
	for _, c := range choices.Choices {
		if c.Target.Value == "scope.example" && c.Rule.OriginalAdapter == "Review" {
			choice = c
			break
		}
	}
	if choice.ObservationReference == "" || choice.Rule.BindingOrdinal != 2 || choice.Target.Port != 80 || choice.Target.Protocol != routing.TargetTCP {
		t.Fatal("choice lacked actual matched rule/target", choice)
	}
	allow, deny := true, false
	review, err := f.service.PreviewEnhancementTargetGrant(context.Background(), appservice.EnhancementTargetGrantReviewRequest{ProfileID: f.profile.ID,
		ExpectedStateVersion: config.StateVersion, ExpectedConfigurationRevision: config.ConfigurationRevision, CatalogIdentitySHA256: f.catalog.Catalog.IdentitySHA256,
		ObservationReference: choice.ObservationReference, Target: choice.Target, Permissions: appservice.EnhancementGrantPermissionIntent{WithinOriginalGroup: &allow,
			OtherGroupNames: []string{}, DirectToProxy: &deny, ProxyToDirect: &deny, ActiveProbe: &deny, Hedge: &deny}})
	if err != nil || review.Scope.Kind != "target" || review.Scope.Target == nil {
		t.Fatal("real target review", err, review)
	}
	_ = scopedEnhancementIssue(t, f, review, 48101)
	core := scopedCollectionCore(t, f, planning)
	learner, err := f.service.PrepareRuntimeEnhancementTargetLearning(context.Background(), core)
	if err != nil {
		t.Fatal(err)
	}
	native, err := PrepareScopedEnhancementExecutionCollection(context.Background(), core, ScopedEnhancementLearnerHealth(learner))
	if err != nil {
		t.Fatal("actual TARGET native capability preparation", err)
	}
	if err = InstallScopedEnhancementExecutionCollection(context.Background(), native, nil); err != nil {
		t.Fatal(err)
	}
	for attempt := 0; attempt < 2; attempt++ {
		body, m, err := scopedTCPExchange(t, "scope.example")
		if err != nil || sha256.Sum256(body) != sha256.Sum256(socks.body) || m.RouteScopedExecution == nil || socks.tcpConnects.Load() != int64(attempt+1) {
			t.Fatal("actual TARGET complete body", err)
		}
		rows := DrainScopedEnhancementTCPOutcomes(64)
		want := 3
		if attempt > 0 {
			want = 2
		}
		if len(rows) != want {
			t.Fatal("actual target cold/hot attempt count", len(rows), want)
		}
		if result, err := learner.Ingest(context.Background(), rows); err != nil || result.Accepted != len(rows) {
			t.Fatal("actual TARGET evidence ingestion", result, err)
		}
	}
	if body, m, err := scopedTCPExchange(t, "other.example"); err == nil || len(body) != 0 || m.RouteScopedExecution != nil || socks.tcpConnects.Load() != 2 {
		t.Fatal("different endpoint borrowed TARGET permission")
	}
	if f.outer.Now() != "Inner" || f.inner.Now() != "local-proxy" {
		t.Fatal("TARGET selection rewrote manual native group")
	}
}

func TestTargetObservedCaptureReadIsStableDetachedAndCannotUseLiteralReference(t *testing.T) {
	f, _, _ := scopedSocketFixture(t)
	_, _, _ = scopedTCPExchange(t, "scope.example")
	config := enhancementGrantNativeConfig(t, f.service, f.profile.ID)
	nativeReader := scopedMigrationReader()
	catalogCapture, err := nativeReader.ReadRuntimeRouteCatalog(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	reader := nativeReader.(appservice.RuntimeEnhancementCaptureReader)
	source := f.catalog.Catalog.Source
	publication := appservice.RuntimeCatalogPublication{OwnerEpoch: source.OwnerEpoch, ArtifactSHA256: source.ArtifactSHA256, NativeEpoch: source.NativeEpoch, RuleRevision: source.RuleRevision, ProxyRevision: source.ProxyRevision}
	parent, err := reader.ReadRuntimeEnhancementCapture(context.Background(), catalogCapture.CaptureID, publication)
	if err != nil {
		t.Fatal(err)
	}
	pub := parent.Publication
	choices, err := ReadRuntimeEnhancementTargetChoices(context.Background(), appservice.RuntimeEnhancementTargetChoicesCaptureRequest{CatalogCaptureID: parent.CatalogCaptureID, EnhancementCaptureID: parent.CaptureID, Publication: pub})
	if err != nil || len(choices) == 0 {
		t.Fatal(err, choices, config)
	}
	first := choices[0]
	request := appservice.RuntimeEnhancementTargetCaptureRequest{CatalogCaptureID: first.CatalogCaptureID, EnhancementCaptureID: first.EnhancementCaptureID, Publication: first.Publication,
		ObservationReference: first.ObservationReference, Target: first.Target.Identity}
	again, err := ReadRuntimeEnhancementTargetCapture(context.Background(), request)
	if err != nil || again.IssuedAtUnixMS != first.IssuedAtUnixMS || again.ValidUntilUnixMS != first.ValidUntilUnixMS || first.ValidUntilUnixMS > parent.ValidUntilUnixMS {
		t.Fatal("read renewed actual observation/parent", err)
	}
	if err = ValidateRuntimeEnhancementTargetCapture(context.Background(), first); err != nil {
		t.Fatal(err)
	}
	edited := first
	edited.Rule.BindingOrdinal++
	if ValidateRuntimeEnhancementTargetCapture(context.Background(), edited) == nil {
		t.Fatal("edited ordinal minted trusted first-match capture")
	}
	request.ObservationReference = "native-target-match-v1:literal"
	if _, err = ReadRuntimeEnhancementTargetCapture(context.Background(), request); err == nil {
		t.Fatal("literal reference constructed native matching custody")
	}
	operations.Lock()
	observed := nativeObservedTargetMatches[first.ObservationReference]
	operations.Unlock()
	if observed == nil || !observed.native.Current() {
		t.Fatal("actual private match witness lost")
	}
	if _, err = json.Marshal(observed.native); err == nil {
		t.Fatal("private match witness serialized")
	}
	oldIssued, oldUntil := first.IssuedAtUnixMS, first.ValidUntilUnixMS
	time.Sleep(time.Millisecond)
	final, err := ReadRuntimeEnhancementTargetCapture(context.Background(), appservice.RuntimeEnhancementTargetCaptureRequest{CatalogCaptureID: first.CatalogCaptureID, EnhancementCaptureID: first.EnhancementCaptureID,
		Publication: first.Publication, ObservationReference: first.ObservationReference, Target: first.Target.Identity})
	if err != nil || final.IssuedAtUnixMS != oldIssued || final.ValidUntilUnixMS != oldUntil {
		t.Fatal("read clock changed original capture deadline")
	}
	operations.Lock()
	global := currentRouteNativeInspection
	operations.Unlock()
	private, privateState := newEnhancementReviewNativePort()
	if _, err := private.InspectionBegin(parent.CatalogCaptureID); err != nil {
		t.Fatal(err)
	}
	privateRequest := appservice.RuntimeEnhancementTargetCaptureRequest{CatalogCaptureID: first.CatalogCaptureID,
		EnhancementCaptureID: privateState.session.Load().header.CaptureID, Publication: first.Publication,
		ObservationReference: first.ObservationReference, Target: first.Target.Identity}
	privateCapture, err := private.TargetCaptureRead(t.Context(), privateRequest)
	if err != nil || privateCapture.ValidUntilUnixMS > first.ValidUntilUnixMS || privateCapture.ValidUntilUnixMS > observed.deadline.UnixMilli() ||
		first.Target.DNSValidUntilUnixMS != 0 && privateCapture.ValidUntilUnixMS > first.Target.DNSValidUntilUnixMS {
		t.Fatal("private review renewed original observation or DNS custody", err)
	}
	if err := private.TargetCaptureValidate(t.Context(), privateCapture); err != nil {
		t.Fatal(err)
	}
	if _, err := ReadRuntimeEnhancementTargetCapture(t.Context(), privateRequest); err == nil {
		t.Fatal("private review became the global execution parent")
	}
	foreign := privateRequest
	foreign.EnhancementCaptureID = first.EnhancementCaptureID
	if _, err := private.TargetCaptureRead(t.Context(), foreign); err == nil {
		t.Fatal("private reader fell back to the global parent")
	}
	againPrivate, err := private.TargetCaptureRead(t.Context(), privateRequest)
	if err != nil || againPrivate.IssuedAtUnixMS != privateCapture.IssuedAtUnixMS || againPrivate.ValidUntilUnixMS != privateCapture.ValidUntilUnixMS {
		t.Fatal("reading private target renewed its retained capture", err)
	}
	operations.Lock()
	unchanged := currentRouteNativeInspection == global
	// Negative control: shorten this test-owned observation wrapper only. This
	// is not claimed as naturally elapsed Native or Android expiry evidence.
	observed.deadline = time.Now().Add(-time.Millisecond)
	operations.Unlock()
	if !unchanged || private.TargetCaptureValidate(t.Context(), privateCapture) == nil {
		t.Fatal("expired original observation was revived by a fresh review")
	}
}

func TestTargetReadDuringExecutionKeepsExactSource(t *testing.T) {
	f, _, _ := scopedSocketFixture(t)
	_, _, _ = scopedTCPExchange(t, "scope.example")
	reader := scopedMigrationReader()
	cat, err := reader.ReadRuntimeRouteCatalog(t.Context())
	if err != nil || cat.Publication.OwnerEpoch != f.catalog.Catalog.Source.OwnerEpoch {
		t.Fatal("catalog", err)
	}
	parent, err := reader.(appservice.RuntimeEnhancementCaptureReader).ReadRuntimeEnhancementCapture(t.Context(), cat.CaptureID, cat.Publication)
	if err != nil {
		t.Fatal(err)
	}
	operations.RLock()
	defer operations.RUnlock()
	req := appservice.RuntimeEnhancementTargetChoicesCaptureRequest{CatalogCaptureID: cat.CaptureID, EnhancementCaptureID: parent.CaptureID, Publication: cat.Publication}
	choices, err := ReadRuntimeEnhancementTargetChoices(t.Context(), req)
	if err != nil || len(choices) == 0 {
		t.Fatal("target choices excluded by an active reader", err)
	}
	first := choices[0]
	capture, err := ReadRuntimeEnhancementTargetCapture(t.Context(), appservice.RuntimeEnhancementTargetCaptureRequest{CatalogCaptureID: first.CatalogCaptureID, EnhancementCaptureID: first.EnhancementCaptureID, Publication: first.Publication, ObservationReference: first.ObservationReference, Target: first.Target.Identity})
	if err != nil || capture.IssuedAtUnixMS != first.IssuedAtUnixMS || capture.ValidUntilUnixMS != first.ValidUntilUnixMS || ValidateRuntimeEnhancementTargetCapture(t.Context(), capture) != nil {
		t.Fatal("lost or renewed the exact stored capture", err)
	}
}
