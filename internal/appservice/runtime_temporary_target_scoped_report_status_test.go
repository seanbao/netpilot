package appservice

import (
	"bytes"
	"context"
	"reflect"
	"testing"
	"time"
)

type temporaryScopedUseTestWitness struct {
	execution *RuntimeTemporaryTargetScopedExecutionLease
	facts     RuntimeTemporaryTargetScopedUseFacts
	current   bool
}

func (w *temporaryScopedUseTestWitness) NativeCurrent() bool { return w.current }
func (w *temporaryScopedUseTestWitness) Execution() *RuntimeTemporaryTargetScopedExecutionLease {
	return w.execution
}
func (w *temporaryScopedUseTestWitness) Facts() RuntimeTemporaryTargetScopedUseFacts { return w.facts }
func temporaryScopedUseFixture(t *testing.T, svc *Service, req RuntimeTemporaryTargetRouteContextRequest, port *temporaryScopedTestPort) (*CoreMutationOutcome, *temporaryScopedUseTestWitness) {
	t.Helper()
	_, applied := temporaryScopedApply(t, svc, temporaryScopedPreview(t, svc, req, port, 900), 899001)
	if applied.State != MutationStateCommitted {
		t.Fatal(applied)
	}
	execution, err := svc.PrepareRuntimeScopedTemporaryTargetExecution(context.Background(), temporaryScopedExecutionRequest(svc, req, applied), port)
	if err != nil || !execution.Current() {
		t.Fatal(execution, err)
	}
	r := execution.Record()
	now := time.Now().UnixMilli()
	return applied, &temporaryScopedUseTestWitness{current: true, execution: execution, facts: RuntimeTemporaryTargetScopedUseFacts{SchemaVersion: 1,
		AttemptReference: "native-temporary-use:fixture", RecordID: r.RecordID, RecordRevision: r.Revision, RecordSHA256: r.IdentitySHA256,
		StartedAtUnixMS: now, SettledAtUnixMS: now, DialOutcome: "returned_connection", CandidateReference: r.Source.SelectedCandidate.CandidateReference,
		AdapterChain: []string{"AUTO", "DIRECT"}, OriginalDestinationIP: "93.184.216.34", DestinationIP: "93.184.216.34", DownloadBytes: 100}}
}

func TestScopedTemporaryTypedUseDedupRetryLongFlowAndNoLearning(t *testing.T) {
	store, err := newFileStore(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	svc, req, port, _ := temporaryScopedFixture(t, store)
	_, witness := temporaryScopedUseFixture(t, svc, req, port)
	before := cloneStateFile(store.state)
	if _, err := store.coreState.history.db.Exec(`CREATE TRIGGER fail_scoped_use BEFORE UPDATE ON core_business_state WHEN instr(NEW.payload, 'scoped_recent_uses') > 0 BEGIN SELECT RAISE(ABORT, 'controlled use failure'); END`); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.ReportRuntimeScopedTemporaryTargetUses(context.Background(), req.ProfileID, []RuntimeTemporaryTargetScopedUseWitness{witness}); err == nil || len(store.state.RuntimeTemporaryTargetRoutes.Records[0].ScopedRecentUses) != 0 {
		t.Fatal("failed SQLite use leaked record", err)
	}
	if _, err := store.coreState.history.db.Exec("DROP TRIGGER fail_scoped_use"); err != nil {
		t.Fatal(err)
	}
	result, err := svc.ReportRuntimeScopedTemporaryTargetUses(context.Background(), req.ProfileID, []RuntimeTemporaryTargetScopedUseWitness{witness})
	if err != nil || result.AcceptedCount != 1 {
		t.Fatal(result, err)
	}
	result, err = svc.ReportRuntimeScopedTemporaryTargetUses(context.Background(), req.ProfileID, []RuntimeTemporaryTargetScopedUseWitness{witness})
	if err != nil || result.DuplicateCount != 1 {
		t.Fatal(result, err)
	}
	witness.facts.DownloadBytes++
	result, err = svc.ReportRuntimeScopedTemporaryTargetUses(context.Background(), req.ProfileID, []RuntimeTemporaryTargetScopedUseWitness{witness})
	if err != nil || result.RejectedCount != 1 || result.Receipts[0].ReasonCode != "conflicting_duplicate" {
		t.Fatal(result, err)
	}
	witness.facts.AttemptReference = "native-temporary-use:long-flow"
	future := time.Now().Add(31 * time.Second)
	witness.facts.SettledAtUnixMS = future.UnixMilli()
	result, err = svc.reportRuntimeScopedTemporaryTargetUses(context.Background(), req.ProfileID, []RuntimeTemporaryTargetScopedUseWitness{witness}, func() time.Time { return future })
	if err != nil || result.AcceptedCount != 1 {
		t.Fatal("established long flow incorrectly needed old preparation metadata", result, err)
	}
	if !reflect.DeepEqual(before.RuntimeTargetLearning, store.state.RuntimeTargetLearning) || !reflect.DeepEqual(before.Profiles, store.state.Profiles) ||
		!reflect.DeepEqual(before.RuntimeScopedTargetCache, store.state.RuntimeScopedTargetCache) || !reflect.DeepEqual(before.RuntimeTemporaryTargetRoutes.Records[0].Scoped, store.state.RuntimeTemporaryTargetRoutes.Records[0].Scoped) {
		t.Fatal("manual use changed learning/config/directive")
	}
	var raw []byte
	if err := store.coreState.history.db.QueryRow("SELECT payload FROM core_business_state WHERE singleton=1").Scan(&raw); err != nil || !bytes.Contains(raw, []byte("native-temporary-use:long-flow")) {
		t.Fatal("typed use not persisted", err)
	}
}

func TestScopedTemporaryTypedUseBoundsAndRejectsForgedExecution(t *testing.T) {
	svc, req, port, _ := temporaryScopedFixture(t, nil)
	_, witness := temporaryScopedUseFixture(t, svc, req, port)
	for i := 0; i < 12; i++ {
		witness.facts.AttemptReference = "native-temporary-use:" + time.Duration(i).String()
		result, err := svc.ReportRuntimeScopedTemporaryTargetUses(context.Background(), req.ProfileID, []RuntimeTemporaryTargetScopedUseWitness{witness})
		if err != nil || result.AcceptedCount+result.IgnoredCount != 1 {
			t.Fatal(result, err)
		}
	}
	if count := len(svc.stateStore().state.RuntimeTemporaryTargetRoutes.Records[0].ScopedRecentUses); count != 8 {
		t.Fatal("unbounded use history", count)
	}
	for _, reason := range []string{"literal_execution", "native_lost", "wrong_record", "wrong_candidate", "wrong_chain", "old_clock"} {
		t.Run(reason, func(t *testing.T) {
			copy := *witness
			copy.facts.AdapterChain = append([]string(nil), witness.facts.AdapterChain...)
			switch reason {
			case "literal_execution":
				copy.execution = &RuntimeTemporaryTargetScopedExecutionLease{}
			case "native_lost":
				copy.current = false
			case "wrong_record":
				copy.facts.RecordRevision++
			case "wrong_candidate":
				copy.facts.CandidateReference = "other-native-branch"
			case "wrong_chain":
				copy.facts.AdapterChain[1] = "foreign"
			case "old_clock":
				copy.facts.SettledAtUnixMS = copy.facts.StartedAtUnixMS - 1
			}
			result, err := svc.ReportRuntimeScopedTemporaryTargetUses(context.Background(), req.ProfileID, []RuntimeTemporaryTargetScopedUseWitness{&copy})
			if err != nil || result.RejectedCount != 1 {
				t.Fatal("invalid native use accepted", result, err)
			}
		})
	}
}

type temporaryScopedInstallationTestPort struct {
	facts     RuntimeTemporaryTargetScopedInstallationFacts
	installed []*RuntimeTemporaryTargetScopedExecutionLease
	current   bool
}

func (p *temporaryScopedInstallationTestPort) ReadRuntimeTemporaryTargetScopedExecution(context.Context, string) (RuntimeTemporaryTargetScopedInstallationWitness, error) {
	return p, nil
}
func (p *temporaryScopedInstallationTestPort) NativeCurrent() bool { return p.current }
func (p *temporaryScopedInstallationTestPort) Facts() RuntimeTemporaryTargetScopedInstallationFacts {
	f := p.facts
	f.ObservedAtUnixMS = time.Now().UnixMilli()
	return f
}
func (p *temporaryScopedInstallationTestPort) Installed() []*RuntimeTemporaryTargetScopedExecutionLease {
	return p.installed
}

func TestScopedTemporaryStatusRequiresActualOpaqueInstalledHolderAndRetirementAck(t *testing.T) {
	svc, req, prepared, _ := temporaryScopedFixture(t, nil)
	applied, witness := temporaryScopedUseFixture(t, svc, req, prepared)
	p := &temporaryScopedInstallationTestPort{current: true, facts: RuntimeTemporaryTargetScopedInstallationFacts{ProfileID: req.ProfileID,
		ConfigurationRevision: req.ExpectedConfigurationRevision, CatalogIdentitySHA256: req.Scoped.CatalogIdentitySHA256,
		Publication: prepared.facts.Publication, InstallationReference: "native-installation:fixture", CollectionEpoch: applied.TemporaryTargetRoute.Epoch}}
	readReq := RuntimeTemporaryTargetRouteReadRequest{ProfileID: req.ProfileID, Target: &req.Scoped.Target}
	read, err := svc.ReadRuntimeScopedTemporaryTargetRouteWithExecution(context.Background(), readReq, p)
	id := applied.TemporaryTargetRoute.RecordID
	if err != nil || read.ExecutionStatuses[id].State != "pending_install" {
		t.Fatal("desired metadata alone became installed", read, err)
	}
	p.installed = []*RuntimeTemporaryTargetScopedExecutionLease{witness.execution}
	before := cloneStateFile(svc.stateStore().state)
	read, err = svc.ReadRuntimeScopedTemporaryTargetRouteWithExecution(context.Background(), readReq, p)
	if err != nil || read.ExecutionStatuses[id].State != "confirmed_active" || !reflect.DeepEqual(before, svc.stateStore().state) {
		t.Fatal("actual fixture installation lost or read changed state", read, err)
	}
	p.installed = []*RuntimeTemporaryTargetScopedExecutionLease{{}}
	read, err = svc.ReadRuntimeScopedTemporaryTargetRouteWithExecution(context.Background(), readReq, p)
	if err != nil || read.ExecutionStatuses[id].State != "unavailable" {
		t.Fatal("literal lease confirmed installation", read, err)
	}
	p.installed = []*RuntimeTemporaryTargetScopedExecutionLease{witness.execution}
	r := applied.TemporaryTargetRoute
	command := mutationRequestForTest(t, time.Now(), 899010, CoreMutationRevokeRuntimeTemporaryTargetRoute, revokeRuntimeTemporaryTargetMutationPayload{ProfileID: req.ProfileID,
		RecordID: r.RecordID, ExpectedRecordRevision: r.RecordRevision, ExpectedRecordSHA256: r.RecordSHA256, ExpectedSlotRevision: r.SlotRevision})
	ended, err := svc.ExecuteCoreMutation(context.Background(), command)
	if err != nil || ended.State != MutationStateCommitted {
		t.Fatal(ended, err)
	}
	read, err = svc.ReadRuntimeScopedTemporaryTargetRouteWithExecution(context.Background(), readReq, p)
	if err != nil || read.ExecutionStatuses[id].State != "pending_install" {
		t.Fatal("desired revocation became native acknowledgment", read, err)
	}
	p.installed, p.facts.CollectionEpoch = nil, ended.TemporaryTargetRoute.Epoch
	read, err = svc.ReadRuntimeScopedTemporaryTargetRouteWithExecution(context.Background(), readReq, p)
	if err != nil || read.ExecutionStatuses[id].State != "confirmed_inactive" {
		t.Fatal("native empty-holder retirement receipt not recognized", read, err)
	}
}
