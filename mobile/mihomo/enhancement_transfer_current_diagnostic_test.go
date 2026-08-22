package mihomo

import (
	"context"
	"errors"
	"reflect"
	"sync/atomic"
	"testing"

	"github.com/metacubex/mihomo/tunnel"
	"github.com/seanbao/netpilot/internal/appservice"
)

type transferCurrentCountingContext struct {
	context.Context
	checks atomic.Int32
}

func (c *transferCurrentCountingContext) Err() error { c.checks.Add(1); return c.Context.Err() }

func TestTransferCurrentDiagnosticPreservesOriginalReturnAndUnexecutedContext(t *testing.T) {
	request := appservice.RuntimeEnhancementTargetTransferCurrentRequest{ProfileID: "diagnostic-unmatched-profile", RecordID: "diagnostic-unmatched-record"}
	plain := &transferCurrentCountingContext{Context: context.Background()}
	before, beforeErr := ReadRuntimeEnhancementTargetTransferCurrent(plain, request)
	var diagnostic RuntimeEnhancementTransferCurrentDiagnostic
	calls := 0
	restore := SetRuntimeEnhancementTransferCurrentDiagnosticObserver(func(value RuntimeEnhancementTransferCurrentDiagnostic) { calls++; diagnostic = value })
	observed := &transferCurrentCountingContext{Context: context.Background()}
	after, afterErr := ReadRuntimeEnhancementTargetTransferCurrent(observed, request)
	restore()
	if !reflect.DeepEqual(before, after) || !errors.Is(afterErr, beforeErr) || calls != 1 || plain.checks.Load() != observed.checks.Load() || observed.checks.Load() != 1 {
		t.Fatal("observer changed original return/error/context calls", before, after, beforeErr, afterErr, calls, plain.checks.Load(), observed.checks.Load())
	}
	if diagnostic.Stage != "installation_missing" && diagnostic.Stage != "session_missing" || !diagnostic.ParentContextChecked || diagnostic.ParentContextErrorKind != "none" || diagnostic.ContextChecked || diagnostic.ContextErrorKind != "not_checked" || diagnostic.SourceChecked || diagnostic.TrialMetadataChecked || diagnostic.BudgetLockChecked || diagnostic.AccountChecked {
		t.Fatal("early missing source invented an inner ctx/source/budget check", diagnostic)
	}
	if diagnostic.ProfileID != request.ProfileID || diagnostic.RecordID != request.RecordID {
		t.Fatal("captured read identity was changed")
	}
	restorePanic := SetRuntimeEnhancementTransferCurrentDiagnosticObserver(func(RuntimeEnhancementTransferCurrentDiagnostic) { panic("diagnostic failure") })
	panicRead, panicErr := ReadRuntimeEnhancementTargetTransferCurrent(context.Background(), request)
	restorePanic()
	if !reflect.DeepEqual(panicRead, before) || !errors.Is(panicErr, beforeErr) {
		t.Fatal("observer panic changed source return/error", panicRead, panicErr)
	}
}

func TestTransferCurrentDiagnosticOriginalParentErrorAndCleanup(t *testing.T) {
	var rows []RuntimeEnhancementTransferCurrentDiagnostic
	restore := SetRuntimeEnhancementTransferCurrentDiagnosticObserver(func(value RuntimeEnhancementTransferCurrentDiagnostic) { rows = append(rows, value) })
	obs, err := ReadRuntimeEnhancementTargetTransferCurrent(nil, appservice.RuntimeEnhancementTargetTransferCurrentRequest{})
	if !errors.Is(err, ErrScopedEnhancementUnavailable) || !reflect.DeepEqual(obs, appservice.RuntimeEnhancementTargetTransferCurrentObservation{}) {
		t.Fatal("nil parent semantics changed", obs, err)
	}
	parent, cancel := context.WithCancel(context.Background())
	cancel()
	_, err = ReadRuntimeEnhancementTargetTransferCurrent(parent, appservice.RuntimeEnhancementTargetTransferCurrentRequest{})
	restore()
	if !errors.Is(err, context.Canceled) || len(rows) != 2 || rows[0].Stage != "invalid_parent" || rows[0].ParentContextChecked || rows[0].ContextChecked || rows[1].Stage != "parent_error" || !rows[1].ParentContextChecked || rows[1].ParentContextErrorKind != "cancelled" || rows[1].ContextChecked || rows[1].SourceChecked {
		t.Fatal("parent early-return did not record only original checks", err, rows)
	}
	first, second := 0, 0
	restoreFirst := SetRuntimeEnhancementTransferCurrentDiagnosticObserver(func(RuntimeEnhancementTransferCurrentDiagnostic) { first++ })
	restoreSecond := SetRuntimeEnhancementTransferCurrentDiagnosticObserver(func(RuntimeEnhancementTransferCurrentDiagnostic) { second++ })
	restoreFirst()
	_, _ = ReadRuntimeEnhancementTargetTransferCurrent(nil, appservice.RuntimeEnhancementTargetTransferCurrentRequest{})
	restoreSecond()
	_, _ = ReadRuntimeEnhancementTargetTransferCurrent(nil, appservice.RuntimeEnhancementTargetTransferCurrentRequest{})
	if first != 0 || second != 1 {
		t.Fatal("retired observer was restored by newer cleanup", first, second)
	}
	restoreFirst()
	restoreSecond()
}

func TestTransferCurrentDiagnosticOriginalSourceGuardsRemainUnknownAndPure(t *testing.T) {
	l := newScopedTransferNativeLab(t)
	session := installedScopedEnhancements.Load().sessions[0]
	b := session.binding
	request := appservice.RuntimeEnhancementTargetTransferCurrentRequest{ProfileID: b.ProfileID, RecordID: b.RecordID, RecordSHA256: b.RecordSHA256, ScopeSHA256: b.ScopeSHA256,
		CatalogIdentitySHA256: b.CatalogIdentitySHA256, Publication: b.Publication, NetworkContextID: session.context.Network.OpaqueID, DNSContextID: session.dnsContextID,
		OriginalAdapter: session.facts.OriginalRootName, BindingOrdinal: session.facts.ScopeBindingOrdinal, RuleSpace: session.facts.RuleSpace, RuleFingerprint: session.facts.RuleFingerprint}
	var rows []RuntimeEnhancementTransferCurrentDiagnostic
	restore := SetRuntimeEnhancementTransferCurrentDiagnosticObserver(func(value RuntimeEnhancementTransferCurrentDiagnostic) { rows = append(rows, value) })
	defer restore()
	operations.Lock()
	operationsObs, operationsErr := ReadRuntimeEnhancementTargetTransferCurrent(context.Background(), request)
	operations.Unlock()
	state.mu.Lock()
	stateObs, stateErr := ReadRuntimeEnhancementTargetTransferCurrent(context.Background(), request)
	state.mu.Unlock()
	zero := appservice.RuntimeEnhancementTargetTransferCurrentObservation{}
	if operationsErr != nil || stateErr != nil || !reflect.DeepEqual(operationsObs, zero) || !reflect.DeepEqual(stateObs, zero) || len(rows) != 2 {
		t.Fatal("controlled original source locks became known/error", operationsObs, stateObs, operationsErr, stateErr, rows)
	}
	if rows[0].Stage != "first_source_unknown" || rows[0].SourceGuard != "operations_unavailable" || !rows[0].OperationsChecked || rows[0].OperationsAcquired || rows[0].StateChecked || rows[0].ContextChecked || rows[0].BudgetLockChecked {
		t.Fatal("operations failure added source/state/context/budget work", rows[0])
	}
	if rows[1].Stage != "first_source_unknown" || rows[1].SourceGuard != "state_unavailable" || !rows[1].OperationsAcquired || !rows[1].StateChecked || rows[1].StateAcquired || rows[1].ContextChecked || rows[1].BudgetLockChecked {
		t.Fatal("state failure did not preserve original short-circuit", rows[1])
	}
	// A real table publication, not an edited source/epoch, makes this old
	// installed observation explicitly false rather than unknown.
	tunnel.UpdateRules(tunnel.Rules(), nil, tunnel.RuleProviders())
	lost, err := ReadRuntimeEnhancementTargetTransferCurrent(context.Background(), request)
	if err != nil || lost.SourceCurrent == nil || *lost.SourceCurrent || lost.ObservedAtUnixMS <= 0 || lost.Trial != nil || len(rows) != 3 || rows[2].Stage != "first_source_changed" || !rows[2].SourceKnown || rows[2].SourceCurrent || rows[2].ContextChecked || rows[2].BudgetLockChecked {
		t.Fatal("real source change did not retain original explicit false", lost, err, rows)
	}
	if l.slow.tcpConnects.Load() != 0 || l.fast.tcpConnects.Load() != 0 {
		t.Fatal("diagnostic source query allocated business/trial sockets")
	}
}
