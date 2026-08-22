package runtimecatalog

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"

	"github.com/seanbao/netpilot/internal/appservice"
	"github.com/seanbao/netpilot/internal/dnsevidence"
)

func TestTemporaryTargetReaderRetainsExactNativeWireAndValidatesLive(t *testing.T) {
	value := temporaryTargetWire{OwnerEpoch: "rm1:" + strings.Repeat("1", 32) + ":1", ArtifactSHA256: "sha256:" + strings.Repeat("2", 64),
		NativeEpoch: 9007199254740995, RuleRevision: "sha256:" + strings.Repeat("3", 64), ProxyRevision: "sha256:" + strings.Repeat("4", 64),
		SnapshotIdentitySHA256: "sha256:" + strings.Repeat("5", 64), SnapshotGeneration: 9007199254740997,
		DNSRuntimeToken: strings.Repeat("6", 32), SystemDNSPublicationToken: strings.Repeat("7", 32),
		DNSCapture: dnsevidence.Capture{CaptureID: strings.Repeat("8", 32), OwnerEpoch: "rm1:" + strings.Repeat("1", 32) + ":1",
			ArtifactSHA256: "sha256:" + strings.Repeat("2", 64), AndroidNetworkGeneration: 1, NetworkGeneration: 2, DNSEpoch: 3,
			NetworkContextID: "dns-network-v1:1:2", DNSContextID: "dns-network-v1:1:2:dns:3"}}
	encoded, _ := json.Marshal(value)
	current := string(encoded)
	var addresses []string
	reader := NewTemporaryTargetReader(TemporaryTargetNativePort{Read: func() (string, error) { return current, nil },
		Validate: func(expected, destination string) error {
			if expected != current {
				return errors.New("native changed")
			}
			addresses = append(addresses, destination)
			return nil
		}})
	ctx := context.Background()
	result, err := reader.ReadRuntimeTemporaryTargetRouteAuthority(ctx)
	if err != nil || result.Publication.NativeEpoch != value.NativeEpoch || result.SnapshotGeneration != value.SnapshotGeneration || result.DNSCapture != value.DNSCapture {
		t.Fatalf("native publication lost exact identity: %+v %v", result, err)
	}
	if err := reader.ValidateRuntimeTemporaryTargetRouteAuthority(ctx, result); err != nil {
		t.Fatal(err)
	}
	if err := reader.ValidateRuntimeTemporaryTargetRouteDestination(ctx, result, "8.8.8.9"); err != nil || len(addresses) != 2 || addresses[0] != "" || addresses[1] != "8.8.8.9" {
		t.Fatalf("validation omitted actual IP: %v %v", addresses, err)
	}
	value.SnapshotGeneration++
	encoded, _ = json.Marshal(value)
	current = string(encoded)
	if err := reader.ValidateRuntimeTemporaryTargetRouteAuthority(ctx, result); err == nil {
		t.Fatal("old labels accepted after actual native change")
	}
	for _, raw := range []string{"", "{}", current + "{}", strings.Replace(current, "{", "{\"unknown\":true,", 1),
		strings.Replace(current, "{", "{\"native_epoch\":1,", 1), strings.Repeat("x", 4097)} {
		current = raw
		if _, err := reader.ReadRuntimeTemporaryTargetRouteAuthority(ctx); err == nil {
			t.Fatalf("noncanonical, incomplete, duplicate or oversized read accepted: %.80s", raw)
		}
	}
}

func TestTemporaryTargetReaderDoesNotFallBackFromUnavailableOrCancelledPort(t *testing.T) {
	ctx := context.Background()
	reader := NewTemporaryTargetReader(TemporaryTargetNativePort{})
	if _, err := reader.ReadRuntimeTemporaryTargetRouteAuthority(ctx); !errors.Is(err, appservice.ErrRuntimeTemporaryTargetRouteSource) {
		t.Fatal(err)
	}
	cancelled, cancel := context.WithCancel(ctx)
	called := false
	reader = NewTemporaryTargetReader(TemporaryTargetNativePort{Read: func() (string, error) { called = true; return "", nil }, Validate: func(string, string) error { called = true; return nil }})
	cancel()
	if _, err := reader.ReadRuntimeTemporaryTargetRouteAuthority(cancelled); !errors.Is(err, context.Canceled) || called {
		t.Fatal("cancelled read reached native")
	}
	if err := reader.ValidateRuntimeTemporaryTargetRouteAuthority(cancelled, appservice.RuntimeTemporaryTargetRouteNativeAuthority{}); !errors.Is(err, context.Canceled) || called {
		t.Fatal("cancelled validation reached native")
	}
}
