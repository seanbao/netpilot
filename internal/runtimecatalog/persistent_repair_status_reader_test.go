package runtimecatalog

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"

	"github.com/seanbao/netpilot/internal/appservice"
)

func TestPersistentExecutionReaderPreservesExactWireAndRejectsUnknownJSON(t *testing.T) {
	// Wire transport fixture only; Core separately validates authority and
	// issuance. Actual native wire composition is tested in mobile/mihomo.
	wire := persistentRepairExecutionWire{Authority: temporaryTargetWire{SnapshotGeneration: 9007199254740995, NativeEpoch: 9007199254740997}, LiveRecordIDs: []string{}, ObservedAtUnixMS: 1000}
	b, _ := json.Marshal(wire)
	raw := string(b)
	validated := ""
	r := NewTemporaryTargetReader(TemporaryTargetNativePort{ReadPersistentExecution: func() (string, error) { return raw, nil }, ValidatePersistentExecution: func(expected string) error { validated = expected; return nil }}).(appservice.RuntimePersistentRepairExecutionReader)
	v, err := r.ReadRuntimePersistentRepairExecution(context.Background())
	if err != nil || v.Authority.SnapshotGeneration != wire.Authority.SnapshotGeneration || v.Authority.Publication.NativeEpoch != wire.Authority.NativeEpoch {
		t.Fatal("wire integer truncated", err)
	}
	if err := r.ValidateRuntimePersistentRepairExecution(context.Background(), v); err != nil || validated != raw {
		t.Fatal("validation changed exact wire", err)
	}
	for _, bad := range []string{raw + "{}", strings.Replace(raw, "{", "{\"unknown\":true,", 1), strings.Replace(raw, "{", "{\"observed_at_unix_ms\":1000,", 1), strings.Repeat("x", 800*1024)} {
		raw = bad
		if _, err := r.ReadRuntimePersistentRepairExecution(context.Background()); err == nil {
			t.Fatal("noncanonical or oversized persistent wire accepted")
		}
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := r.ReadRuntimePersistentRepairExecution(ctx); !errors.Is(err, context.Canceled) {
		t.Fatal("cancelled read", err)
	}
	missing := NewTemporaryTargetReader(TemporaryTargetNativePort{}).(appservice.RuntimePersistentRepairExecutionReader)
	if _, err := missing.ReadRuntimePersistentRepairExecution(context.Background()); err == nil {
		t.Fatal("missing native source accepted")
	}
}
