package tunnel

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/netip"
	"strings"
	"sync/atomic"
	"syscall"
	"testing"
	"time"

	C "github.com/metacubex/mihomo/constant"
	"github.com/metacubex/mihomo/tunnel/statistic"
)

func TestSelectedAttemptBindingFollowsSingleRetryRaceAndFallbackWinner(t *testing.T) {
	for _, mode := range []string{"single", "retry", "primary_race", "secondary", "fallback", "all_failed"} {
		t.Run(mode, func(t *testing.T) {
			observed := routeAttemptTestObserver(t)
			var calls atomic.Int32
			primary := &routeDialTestProxy{name: "PRIMARY", dial: func(_ context.Context, m *C.Metadata) (C.Conn, error) {
				if m.RouteAttemptID != "" || m.RouteAttemptOwnerEpoch != "" {
					t.Error("dial inherited an earlier attempt binding")
				}
				if mode == "secondary" || mode == "fallback" || mode == "all_failed" || mode == "retry" && calls.Add(1) == 1 {
					return nil, syscall.ECONNREFUSED
				}
				return newRouteDialTestConn("primary-leaf"), nil
			}}
			secondary := &routeDialTestProxy{name: "SECONDARY", dial: func(context.Context, *C.Metadata) (C.Conn, error) {
				if mode == "fallback" || mode == "all_failed" {
					return nil, syscall.ENETUNREACH
				}
				return newRouteDialTestConn("secondary-leaf"), nil
			}}
			fallback := &routeDialTestProxy{name: "FALLBACK", dial: func(context.Context, *C.Metadata) (C.Conn, error) {
				if mode == "all_failed" {
					return nil, syscall.ECONNREFUSED
				}
				return newRouteDialTestConn("fallback-leaf"), nil
			}}
			t.Cleanup(installRouteDialTestProxies(primary, secondary, fallback))
			metadata := routeDialTestMetadata(2_000)
			metadata.RouteOwnerEpoch = "rm1:" + strings.Repeat("a", 32) + ":1"
			metadata.RouteAttemptID, metadata.RouteAttemptOwnerEpoch = "stale", "old-owner"
			count := 1
			if mode == "single" || mode == "retry" {
				metadata.RoutePlanSecondaryAdapter = ""
			}
			if mode == "retry" || mode == "secondary" {
				count = 2
			}
			if mode == "fallback" || mode == "all_failed" {
				metadata.RoutePlanFallbackAdapters = []string{"FALLBACK"}
				count = 3
			}
			conn, selected, _, err := dialTCPRoutePlan(context.Background(), primary, metadata, func(C.Proxy, error) {})
			events := routeAttemptTestCollect(t, observed, count)
			if mode == "all_failed" {
				if err == nil || conn != nil || selected.RouteAttemptID != "" || selected.RouteAttemptOwnerEpoch != "" {
					t.Fatal("failed dial retained a selected attempt")
				}
				return
			}
			if err != nil || conn == nil {
				t.Fatalf("unexpected dial result: %v", err)
			}
			defer conn.Close()
			matched := 0
			for _, event := range events {
				if event.Stage == "settled" && event.AttemptID == selected.RouteAttemptID {
					matched++
					if event.Disposition != "winner" || event.OwnerEpoch != selected.RouteAttemptOwnerEpoch ||
						event.ActualAdapter != conn.Chains()[0] {
						t.Fatalf("selected stream linked a different attempt: %+v", event)
					}
				}
			}
			if matched != 1 {
				t.Fatalf("expected exactly one settled winner, got %d", matched)
			}
		})
	}
}

func TestSelectedAttemptBindingKeepsCapturedOwnerAndCannotResettle(t *testing.T) {
	observed := routeAttemptTestObserver(t)
	metadata := routeDialTestMetadata(0)
	metadata.RouteOwnerEpoch = "rm1:" + strings.Repeat("a", 32) + ":1"
	oldOwner := metadata.RouteOwnerEpoch
	recorder := beginRouteAttempt(metadata, &routeDialTestProxy{name: "GROUP"})
	metadata.RouteOwnerEpoch = "rm1:" + strings.Repeat("b", 32) + ":2"
	conn := newRouteDialTestConn("leaf")
	defer conn.Close()
	recorder.complete(context.Background(), conn, nil)
	recorder.settleSelectedConnection(metadata, "winner")
	last := routeAttemptTestCollect(t, observed, 1)[2]
	if metadata.RouteAttemptID != last.AttemptID || metadata.RouteAttemptOwnerEpoch != oldOwner {
		t.Fatal("stream link borrowed the current owner instead of the attempt owner")
	}
	recorder.settleSelectedConnection(metadata, "failed")
	if metadata.RouteAttemptID != last.AttemptID || metadata.RouteAttemptOwnerEpoch != oldOwner || len(observed) != 0 {
		t.Fatal("duplicate settlement changed the selected stream link")
	}
}

func TestUnobservedOrIncompleteAttemptCannotSupplyTransferBinding(t *testing.T) {
	for _, mode := range []string{"no_observer", "missing_owner", "omitted_identity", "cancelled"} {
		t.Run(mode, func(t *testing.T) {
			ClearRouteAttemptObserver()
			t.Cleanup(ClearRouteAttemptObserver)
			if mode != "no_observer" {
				routeAttemptTestObserver(t)
			}
			metadata := routeDialTestMetadata(0)
			metadata.RoutePlanSecondaryAdapter = ""
			metadata.RouteOwnerEpoch = "rm1:" + strings.Repeat("a", 32) + ":1"
			metadata.RouteAttemptID, metadata.RouteAttemptOwnerEpoch = "stale", "old-owner"
			if mode == "missing_owner" {
				metadata.RouteOwnerEpoch = ""
			}
			if mode == "omitted_identity" {
				metadata.Host = "https://private.example/secret"
			}
			ctx, cancel := context.WithCancel(context.Background())
			defer cancel()
			proxy := &routeDialTestProxy{name: "PRIMARY", dial: func(context.Context, *C.Metadata) (C.Conn, error) {
				if mode == "cancelled" {
					cancel()
				}
				return newRouteDialTestConn("leaf"), nil
			}}
			conn, selected, _, err := dialTCPRoutePlan(ctx, proxy, metadata, func(C.Proxy, error) {})
			if conn != nil {
				defer conn.Close()
			}
			if selected.RouteAttemptID != "" || selected.RouteAttemptOwnerEpoch != "" {
				t.Fatal("unobserved, cancelled or incomplete attempt provided a stream link")
			}
			if mode != "cancelled" && (err != nil || conn == nil) {
				t.Fatal("missing telemetry changed original connection behavior")
			}
		})
	}
}

func TestSelectedAttemptAndRealStreamWindowReachNativeSnapshotTogether(t *testing.T) {
	observed := routeAttemptTestObserver(t)
	metadata := routeDialTestMetadata(0)
	metadata.RoutePlanSecondaryAdapter = ""
	metadata.RouteOwnerEpoch = "rm1:" + strings.Repeat("a", 32) + ":1"
	stream := newRouteDialTestConn("actual-leaf")
	defer stream.Close()
	_ = stream.SetDeadline(time.Now().Add(5 * time.Second))
	_ = stream.peer.SetDeadline(time.Now().Add(5 * time.Second))
	proxy := &routeDialTestProxy{name: "PRIMARY", dial: func(context.Context, *C.Metadata) (C.Conn, error) { return stream, nil }}
	metadata.DNSMode, metadata.DstIP = C.DNSMapping, netip.MustParseAddr("198.51.100.1")
	dialMetadata := metadata.Pure()
	if dialMetadata == metadata || dialMetadata.Host != "" {
		t.Fatal("test did not exercise independent pure dial metadata")
	}
	conn, selected, _, err := dialTCPRoutePlan(context.Background(), proxy, dialMetadata, func(C.Proxy, error) {})
	if err != nil {
		t.Fatal(err)
	}
	last := routeAttemptTestCollect(t, observed, 1)[2]
	// Production handleTCPConn tracks the inbound metadata after copying the
	// final dial outcome; tracking selected directly misses this handoff.
	copyTCPRouteDialOutcome(metadata, selected)
	tracker := statistic.NewTCPTracker(conn, statistic.DefaultManager, metadata, nil, 0, 0, false)
	// Reusing the caller's metadata after tracker creation cannot relabel the
	// stream's target or attempt as bytes continue arriving.
	selected.RouteAttemptID, selected.RouteAttemptOwnerEpoch, selected.Host = "reused", "new-owner", "different.example"
	metadata.RouteAttemptID, metadata.RouteAttemptOwnerEpoch, metadata.Host = "reused-inbound", "other-owner", "other.example"
	defer tracker.Close()
	t.Cleanup(statistic.DefaultManager.ResetRecentlyClosed)
	payload := bytes.Repeat([]byte("selected-path-transfer"), 4096)
	done := make(chan error, 1)
	go func() { _, err := stream.peer.Write(payload); done <- err }()
	received := make([]byte, len(payload))
	if _, err := io.ReadFull(tracker, received); err != nil {
		t.Fatal(err)
	}
	if err := <-done; err != nil || !bytes.Equal(payload, received) {
		t.Fatal("stream changed or failed", err)
	}
	_ = tracker.Close()
	body, err := json.Marshal(statistic.DefaultManager.SnapshotWithRecentlyClosed(5 * time.Second))
	if err != nil {
		t.Fatal(err)
	}
	var capture struct {
		Connections []struct {
			ID       string `json:"id"`
			Metadata struct {
				Attempt string `json:"routeAttemptId"`
				Owner   string `json:"routeAttemptOwnerEpoch"`
				Host    string `json:"host"`
			} `json:"metadata"`
			Windows []statistic.TransferWindow `json:"transferWindows"`
		} `json:"connections"`
	}
	if err := json.Unmarshal(body, &capture); err != nil {
		t.Fatal(err)
	}
	for _, item := range capture.Connections {
		if item.ID != tracker.ID() {
			continue
		}
		if item.Metadata.Attempt != last.AttemptID || item.Metadata.Owner != last.OwnerEpoch || item.Metadata.Host != last.Host || len(item.Windows) != 1 ||
			item.Windows[0].DownloadEndBytes != int64(len(payload)) || !item.Windows[0].Terminal {
			t.Fatalf("stream bytes lost their selected attempt: %+v", item)
		}
		return
	}
	t.Fatal("selected stream missing from production snapshot")
}
