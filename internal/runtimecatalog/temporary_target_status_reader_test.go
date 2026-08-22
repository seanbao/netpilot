package runtimecatalog

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"

	"github.com/seanbao/netpilot/internal/appservice"
	"github.com/seanbao/netpilot/internal/routing"
)

func TestTemporaryExecutionReaderPreservesCanonicalPublicationAndUnsignedIdentity(t *testing.T) {
	// This adapter only transports native facts. The Core separately joins the
	// full collection to an issued snapshot, as exercised by the native pipeline.
	wire := temporaryTargetExecutionWire{Authority: temporaryTargetWire{OwnerEpoch: "owner", NativeEpoch: ^uint64(0), SnapshotGeneration: ^uint64(0) - 1},
		Collection: routing.TemporaryTargetRouteCollection{Epoch: ^uint64(0) - 2}, LiveRecordIDs: []string{"record"}, ObservedAtUnixMS: 123}
	encoded, _ := json.Marshal(wire)
	raw := string(encoded)
	validated := false
	reader := NewTemporaryTargetReader(TemporaryTargetNativePort{ReadExecution: func() (string, error) { return raw, nil }, ValidateExecution: func(expected string) error {
		validated = true
		if expected != raw {
			return errors.New("source changed")
		}
		return nil
	}}).(appservice.RuntimeTemporaryTargetExecutionReader)
	value, err := reader.ReadRuntimeTemporaryTargetExecution(context.Background())
	if err != nil || value.Authority.Publication.NativeEpoch != ^uint64(0) || value.Authority.SnapshotGeneration != ^uint64(0)-1 || value.Collection.Epoch != ^uint64(0)-2 {
		t.Fatal(value, err)
	}
	if err := reader.ValidateRuntimeTemporaryTargetExecution(context.Background(), value); err != nil || !validated {
		t.Fatal(err)
	}
	if !strings.Contains(raw, "18446744073709551615") {
		t.Fatal("unsigned epoch coerced")
	}
	for _, invalid := range []string{"", "{}", raw + "{}", strings.Replace(raw, "{", "{\"unknown\":1,", 1), strings.Replace(raw, "{", "{\"observed_at_unix_ms\":123,", 1), strings.Repeat("x", 300*1024+1)} {
		raw = invalid
		if _, err := reader.ReadRuntimeTemporaryTargetExecution(context.Background()); err == nil {
			t.Fatal("invalid native wire accepted")
		}
	}
	raw = string(encoded) + " "
	if err := reader.ValidateRuntimeTemporaryTargetExecution(context.Background(), value); err == nil {
		t.Fatal("changed native publication validated")
	}
}

func TestTemporaryExecutionReaderUnavailableAndCancellationDoNotCallNative(t *testing.T) {
	reader := NewTemporaryTargetReader(TemporaryTargetNativePort{}).(appservice.RuntimeTemporaryTargetExecutionReader)
	if _, err := reader.ReadRuntimeTemporaryTargetExecution(context.Background()); !errors.Is(err, appservice.ErrRuntimeTemporaryTargetRouteSource) {
		t.Fatal(err)
	}
	if err := reader.ValidateRuntimeTemporaryTargetExecution(context.Background(), appservice.RuntimeTemporaryTargetExecutionPublication{}); !errors.Is(err, appservice.ErrRuntimeTemporaryTargetRouteSource) {
		t.Fatal(err)
	}
	called := false
	reader = NewTemporaryTargetReader(TemporaryTargetNativePort{ReadExecution: func() (string, error) { called = true; return "", nil }, ValidateExecution: func(string) error { called = true; return nil }}).(appservice.RuntimeTemporaryTargetExecutionReader)
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := reader.ReadRuntimeTemporaryTargetExecution(ctx); !errors.Is(err, context.Canceled) || called {
		t.Fatal("cancelled read reached native")
	}
	if err := reader.ValidateRuntimeTemporaryTargetExecution(ctx, appservice.RuntimeTemporaryTargetExecutionPublication{}); !errors.Is(err, context.Canceled) || called {
		t.Fatal("cancelled CAS reached native")
	}
}
