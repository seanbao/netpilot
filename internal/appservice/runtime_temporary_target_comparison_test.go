package appservice

import (
	"context"
	"errors"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/seanbao/netpilot/internal/model"
	"github.com/seanbao/netpilot/internal/routing"
	"github.com/seanbao/netpilot/internal/targetverify"
)

type temporaryComparisonTestReader struct {
	*temporaryTargetAuthorityTestReader
	proof routing.FixedAddressComparison
	err   error
	reads int
}

func (r *temporaryComparisonTestReader) ReadRuntimeTargetComparison(_ context.Context, native RuntimeTemporaryTargetRouteNativeAuthority, identity string) (routing.FixedAddressComparison, error) {
	r.reads++
	if r.err != nil {
		return routing.FixedAddressComparison{}, r.err
	}
	if native != r.native || identity != r.proof.IdentitySHA256 {
		return routing.FixedAddressComparison{}, ErrRuntimeTemporaryTargetRouteSource
	}
	return r.proof, nil
}

func temporaryComparisonFixture(t *testing.T) (temporaryTargetAuthorityFixture, *temporaryComparisonTestReader, RuntimeTemporaryTargetRoutePreviewRequest) {
	return temporaryComparisonFixtureForOutcome(t, "failed")
}

func temporaryComparisonFixtureForOutcome(t *testing.T, outcome string) (temporaryTargetAuthorityFixture, *temporaryComparisonTestReader, RuntimeTemporaryTargetRoutePreviewRequest) {
	t.Helper()
	return temporaryComparisonFixtureWithStore(t, outcome, nil)
}

func temporaryComparisonFixtureWithStore(t *testing.T, outcome string, store *stateStore) (temporaryTargetAuthorityFixture, *temporaryComparisonTestReader, RuntimeTemporaryTargetRoutePreviewRequest) {
	t.Helper()
	f := temporaryTargetAuthoritySetupAt(t, store, func(e *RuntimeTargetEvent) {
		e.CandidateAdapter, e.DialOutcome, e.Disposition, e.FailureKind, e.ActualAdapter = e.OriginalAdapter, "failed", "failed", "connection_refused", ""
		if outcome == "returned_connection" {
			e.DialOutcome, e.Disposition, e.FailureKind, e.ActualAdapter = outcome, "winner", "", e.OriginalAdapter
		}
	}, mutationTestNow.UnixMilli())
	resolved, err := f.resolve()
	if err != nil {
		t.Fatal(err)
	}
	var selected routing.BoundPathRef
	for _, path := range resolved.AllowedCandidates {
		if path.Type == routing.PathTypeDirect {
			selected = path
		}
	}
	proof := routing.FixedAddressComparison{VerificationID: "verify:core-join", Source: resolved.Authority.Source,
		CatalogIdentitySHA256: resolved.Authority.CatalogIdentitySHA256, SnapshotIdentitySHA256: f.reader.native.SnapshotIdentitySHA256,
		SnapshotGeneration: f.reader.native.SnapshotGeneration, DNSCapture: routing.TargetComparisonDNSCapture(f.reader.native.DNSCapture), Rule: resolved.Rule,
		Target: f.request.Observation.Target, DestinationIP: "183.2.172.177", SelectedPath: selected,
		Original: targetverify.Result{Path: "AUTO", Target: f.request.Observation.Target, ContextValid: true,
			Layers: []targetverify.Layer{{Name: "adapter", Outcome: "failed", Failure: "transport_failed"}}},
		Selected: targetverify.Result{Path: "DIRECT", Target: f.request.Observation.Target, ContextValid: true, CertificateSHA256: strings.Repeat("1", 64),
			Layers: []targetverify.Layer{{Name: "adapter", Outcome: "returned_connection"}, {Name: "tls", Outcome: "verified"}}},
		StartedAtUnixMS: f.now - 1, VerifiedAtUnixMS: f.now, ValidUntilUnixMS: f.now + 20_000}
	proof.IdentitySHA256, err = routing.FixedAddressComparisonIdentity(proof)
	if err != nil {
		t.Fatal(err)
	}
	if err := routing.ValidateFixedAddressComparison(proof); err != nil {
		t.Fatal(err)
	}
	r := &temporaryComparisonTestReader{temporaryTargetAuthorityTestReader: f.reader, proof: proof}
	req := RuntimeTemporaryTargetRoutePreviewRequest{Context: f.request, ExpectedSlotRevision: f.readTemporary(t).SlotRevision,
		SelectedPath: &model.PathRef{Type: "direct"}, DurationSeconds: 300, VerifiedComparisonIdentitySHA256: proof.IdentitySHA256}
	return f, r, req
}

func TestTemporaryTargetComparisonJoinsConnectedObservationOnlyWithReproducedLaterFailure(t *testing.T) {
	for _, failure := range []string{"tls_transport", "tls_certificate", "http_contract"} {
		t.Run(failure, func(t *testing.T) {
			f, r, req := temporaryComparisonFixtureForOutcome(t, "returned_connection")
			before := cloneStateFile(f.svc.stateStore().state)
			r.proof.Original.Layers = []routing.TargetVerificationLayer{{Name: "adapter", Outcome: "returned_connection"}, {Name: "tls", Outcome: "failed", Failure: "transport_failed"}}
			if failure == "tls_certificate" {
				r.proof.Original.Layers[1].Failure = "certificate_invalid"
			}
			if failure == "http_contract" {
				c := routing.TargetVerificationHTTPContract{Path: "/resource", StatusCode: 200, BodySHA256: strings.Repeat("2", 64), BodyLimit: 1024}
				c.ID = routing.TargetVerificationContractID(r.proof.Target, c)
				r.proof.HTTP = &c
				r.proof.Original.Layers[1] = routing.TargetVerificationLayer{Name: "tls", Outcome: "verified"}
				r.proof.Original.Layers = append(r.proof.Original.Layers, routing.TargetVerificationLayer{Name: "http", Outcome: "failed", Failure: "contract_mismatch"})
				r.proof.Selected.Layers = append(r.proof.Selected.Layers, routing.TargetVerificationLayer{Name: "http", Outcome: "verified"})
				r.proof.Selected.HTTPContractID, r.proof.Selected.HTTPStatus = c.ID, c.StatusCode
				r.proof.Selected.BodyComplete, r.proof.Selected.BodySHA256, r.proof.Selected.BodyBytes = true, c.BodySHA256, 256
			}
			var err error
			r.proof.IdentitySHA256, err = routing.FixedAddressComparisonIdentity(r.proof)
			if err != nil {
				t.Fatal(err)
			}
			req.VerifiedComparisonIdentitySHA256 = r.proof.IdentitySHA256
			preview, err := f.svc.previewRuntimeTemporaryTargetRoute(context.Background(), req, r, func() time.Time { return time.UnixMilli(f.now) })
			if err != nil {
				t.Fatal(err)
			}
			_, outcome := f.applyTemporary(t, preview, 9972)
			if outcome.State != MutationStateCommitted || r.reads != 2 || preview.MatchScope.DomainAndVerifiedAddresses == nil {
				t.Fatalf("later-layer comparison was not revalidated and committed narrowly: %+v", outcome)
			}
			if !reflect.DeepEqual(before.RuntimeTargetLearning, f.svc.stateStore().state.RuntimeTargetLearning) || !reflect.DeepEqual(before.Profiles, f.svc.stateStore().state.Profiles) {
				t.Fatal("manual check relabeled the business observation or changed the original rules")
			}
		})
	}
}

func TestTemporaryTargetComparisonJoinsFailureAndCommitsExactConjunction(t *testing.T) {
	f, r, req := temporaryComparisonFixture(t)
	before := cloneStateFile(f.svc.stateStore().state)
	preview, err := f.svc.previewRuntimeTemporaryTargetRoute(context.Background(), req, r, func() time.Time { return time.UnixMilli(f.now) })
	if err != nil {
		t.Fatal(err)
	}
	scope := preview.MatchScope.DomainAndVerifiedAddresses
	if preview.MatchScope.ExactTarget != nil || scope == nil || scope.Target != req.Context.Observation.Target || len(scope.Addresses) != 1 ||
		scope.Addresses[0].Address != r.proof.DestinationIP || scope.Addresses[0].VerificationIdentitySHA256 != r.proof.IdentitySHA256 || preview.ValidUntilUnixMS != r.proof.ValidUntilUnixMS {
		t.Fatalf("wrong scope or validity: %+v", preview)
	}
	if !reflect.DeepEqual(before, f.svc.stateStore().state) {
		t.Fatal("preview wrote state")
	}
	_, outcome := f.applyTemporary(t, preview, 9970)
	if outcome.State != MutationStateCommitted || r.reads != 2 {
		t.Fatalf("comparison was not re-read at commit: %+v reads=%d", outcome, r.reads)
	}
	record := f.readTemporary(t).Records[0].Record
	if !reflect.DeepEqual(record.MatchScope, preview.MatchScope) || record.SelectedPath != r.proof.SelectedPath || record.ExpiresAtUnixMS != f.now+300_000 {
		t.Fatalf("commit widened verified scope or changed expiry: %+v", record)
	}
	if !reflect.DeepEqual(before.RuntimeTargetLearning, f.svc.stateStore().state.RuntimeTargetLearning) || !reflect.DeepEqual(before.Profiles, f.svc.stateStore().state.Profiles) {
		t.Fatal("manual comparison modified learning or original rules")
	}
}

func TestTemporaryTargetComparisonRejectsSelfConsistentButUnrelatedProof(t *testing.T) {
	for _, name := range []string{"domain", "shared_ip", "selected_path", "rule", "owner", "network", "unissued_snapshot", "before_failure", "expired", "partial_tls", "unknown_original", "healthy_original_record", "cancelled_original_record", "losing_original_connection", "failed_other_candidate", "missing_ledger"} {
		t.Run(name, func(t *testing.T) {
			f, r, req := temporaryComparisonFixture(t)
			switch name {
			case "domain":
				r.proof.Target.Value = "other.example"
				r.proof.Original.Target = r.proof.Target
				r.proof.Selected.Target = r.proof.Target
			case "shared_ip":
				r.proof.DestinationIP = "8.8.8.8"
			case "selected_path":
				req.SelectedPath = &model.PathRef{Type: "proxy_group", Name: "AUTO"}
			case "rule":
				r.proof.Rule.RuleFingerprint = "sha256:" + strings.Repeat("3", 64)
			case "owner":
				r.proof.Source.OwnerEpoch = "rm1:" + strings.Repeat("4", 32) + ":9"
			case "network":
				r.proof.DNSCapture.NetworkGeneration++
			case "unissued_snapshot":
				r.proof.SnapshotIdentitySHA256 = "sha256:" + strings.Repeat("5", 64)
			case "before_failure":
				r.proof.StartedAtUnixMS = f.now - 30
			case "expired":
				f.now = r.proof.ValidUntilUnixMS
			case "partial_tls":
				r.proof.Selected.Layers = r.proof.Selected.Layers[:1]
			case "unknown_original":
				r.proof.Original.Layers[0] = targetverify.Layer{Name: "adapter", Outcome: "unknown", Failure: "timeout"}
			case "healthy_original_record":
				e := &f.svc.stateStore().state.RuntimeTargetLearning.RecentEvents[0]
				e.DialOutcome, e.Disposition, e.FailureKind, e.ActualAdapter = "returned_connection", "winner", "", e.CandidateAdapter
			case "cancelled_original_record", "losing_original_connection":
				e := &f.svc.stateStore().state.RuntimeTargetLearning.RecentEvents[0]
				e.DialOutcome, e.Disposition, e.FailureKind, e.ActualAdapter = "returned_connection", "winner", "", e.CandidateAdapter
				r.proof.Original.Layers = []routing.TargetVerificationLayer{{Name: "adapter", Outcome: "returned_connection"}, {Name: "tls", Outcome: "failed", Failure: "transport_failed"}}
				if name == "cancelled_original_record" {
					e.CancellationReason = "caller_cancelled"
				} else {
					e.Disposition = "loser"
				}
			case "failed_other_candidate":
				f.svc.stateStore().state.RuntimeTargetLearning.RecentEvents[0].CandidateAdapter = "DIRECT"
			case "missing_ledger":
				r.err = errors.New("native job gone")
			}
			var err error
			r.proof.IdentitySHA256, err = routing.FixedAddressComparisonIdentity(r.proof)
			if err != nil {
				t.Fatal(err)
			}
			req.VerifiedComparisonIdentitySHA256 = r.proof.IdentitySHA256
			if _, err := f.svc.previewRuntimeTemporaryTargetRoute(context.Background(), req, r, func() time.Time { return time.UnixMilli(f.now) }); err == nil {
				t.Fatal("unrelated or incomplete evidence authorized repair")
			}
			if f.svc.stateStore().state.RuntimeTemporaryTargetRoutes != nil || len(f.svc.stateStore().runtimeTemporaryTargetPreviews) != 0 {
				t.Fatal("rejected comparison changed route or acquired lease")
			}
		})
	}
}

func TestTemporaryTargetComparisonLostAfterPreviewCannotCommitOrDowngrade(t *testing.T) {
	for _, name := range []string{"lost_job", "changed_result", "expiry"} {
		t.Run(name, func(t *testing.T) {
			f, r, req := temporaryComparisonFixture(t)
			preview, err := f.svc.previewRuntimeTemporaryTargetRoute(context.Background(), req, r, func() time.Time { return time.UnixMilli(f.now) })
			if err != nil {
				t.Fatal(err)
			}
			switch name {
			case "lost_job":
				r.err = errors.New("native restart")
			case "changed_result":
				r.proof.Selected.ContextValid = false
			case "expiry":
				f.now = r.proof.ValidUntilUnixMS
			}
			_, outcome := f.applyTemporary(t, preview, 9971)
			if outcome.State != MutationStateRejectedTerminal || f.svc.stateStore().state.RuntimeTemporaryTargetRoutes != nil {
				t.Fatalf("lost proof committed or widened: %+v", outcome)
			}
		})
	}
}
