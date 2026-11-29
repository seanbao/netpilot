//go:build (linux && !android) || windows

package desktophost

import (
	"fmt"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	pb "github.com/seanbao/netpilot/internal/contract/gen/netpilot/v1"
	"google.golang.org/protobuf/proto"
)

type desktopSlowLoad struct {
	server  *Server
	control net.Conn
	command *pb.RequestEnvelope
	finish  <-chan *pb.ResponseEnvelope
	unblock func()
}

func blockDesktopLoad(t *testing.T, reload bool, beforeReload func(*Server)) desktopSlowLoad {
	t.Helper()
	entered, release := make(chan struct{}), make(chan struct{})
	var once sync.Once
	unblock := func() { once.Do(func() { close(release) }) }
	var stalled atomic.Bool
	provider := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !stalled.Load() {
			fmt.Fprintln(w, "fixture.example")
			return
		}
		close(entered)
		select {
		case <-release:
			w.WriteHeader(http.StatusServiceUnavailable)
		case <-r.Context().Done():
		}
	}))
	t.Cleanup(provider.Close)
	o := isolated(t)
	s := startTest(t, o)
	t.Cleanup(unblock)
	c := connect(t, s.Ready(), 'C')
	peer := connect(t, s.Ready(), 'C')
	yaml := fmt.Sprintf("rule-providers:\n  slow: {type: http, behavior: domain, format: text, interval: 0, path: rules/slow, url: %q}\nrules: ['MATCH,DIRECT']\n", provider.URL)
	id := saveProfileContent(t, c, []byte(yaml), false)
	if reload {
		startProfile(t, c, id)
		// Only the test-owned cached fixture is removed to force a cold reload.
		if err := os.Remove(filepath.Join(o.DataDir, "mihomo", "rules", "slow")); err != nil {
			t.Fatal(err)
		}
		if beforeReload != nil {
			beforeReload(s)
		}
	}
	stalled.Store(true)
	snap := result(t, c, request(t, 219, &pb.HostSnapshotRequest{})).GetGetHostSnapshot().Durable
	var req *pb.RequestEnvelope
	if reload {
		req = request(t, 205, &pb.ApplyTunnelPreferencesRequest{SmartRouting: proto.Bool(true), ExpectedPreferencesGeneration: snap.Preferences.Generation, ExpectedTunnel: snap.TunnelLifecycle.Session, ExpectedHostStateVersion: snap.HostStateVersion})
	} else {
		req = request(t, 212, &pb.StartTunnelRequest{ProfileId: id, SmartRouting: proto.Bool(false), ExpectedTunnel: snap.TunnelLifecycle.Session, ExpectedHostStateVersion: snap.HostStateVersion})
	}
	done := make(chan *pb.ResponseEnvelope, 1)
	go func() { reply, _ := framedExchange(peer, req); done <- reply }()
	select {
	case <-entered:
	case r := <-done:
		t.Fatalf("load settled before HTTP: %v", r.GetError())
	case <-time.After(5 * time.Second):
		t.Fatal("load did not reach provider")
	}
	return desktopSlowLoad{s, c, req, done, unblock}
}

func TestDesktopStatusAndStopDuringProviderPreparation(t *testing.T) {
	for _, reload := range []bool{false, true} {
		t.Run(map[bool]string{false: "start", true: "reload"}[reload], func(t *testing.T) {
			f := blockDesktopLoad(t, reload, nil)
			start := time.Now()
			status := result(t, f.control, request(t, 214, &pb.TunnelStatusRequest{})).GetGetTunnelStatus()
			if time.Since(start) >= 500*time.Millisecond || status.Runtime.Transition.Phase != pb.TunnelTransitionPhase_TUNNEL_TRANSITION_PHASE_STARTING_RUNTIME || status.Runtime.GetIngressActive() != reload || status.Lifecycle.Session.GetSession() == nil {
				t.Fatal("unexpected transition status", status)
			}
			cursor := status.Lifecycle.Session.GetSession()
			stale := proto.CloneOf(cursor)
			stale.Revision++
			stop := func(cursor *pb.TunnelSessionCursor) *pb.RequestEnvelope {
				return request(t, 213, &pb.StopTunnelRequest{ExpectedTunnel: cursor, Reason: pb.TunnelStopReason_TUNNEL_STOP_REASON_USER, ExpectedHostStateVersion: status.Lifecycle.HostStateVersion})
			}
			if bad := exchange(t, f.control, stop(stale)); bad.GetError().GetCode() != pb.ErrorCode_ERROR_CODE_CONFLICT {
				t.Fatal("stale Stop targeted the candidate", bad)
			}
			start = time.Now()
			stopped := result(t, f.control, stop(cursor)).GetStopTunnel()
			if time.Since(start) >= 500*time.Millisecond || stopped.Tunnel.Runtime.GetIngressActive() {
				t.Fatal("Stop did not promptly retire the operation", stopped)
			}
			if r := <-f.finish; r.GetError().GetCode() != pb.ErrorCode_ERROR_CODE_CANCELLED {
				t.Fatal("predecessor was not cancelled", r)
			}
			prior := result(t, f.control, request(t, 216, &pb.QueryHostCommandRequest{Ref: f.command.MutationRef})).GetQueryHostCommand().Command
			if prior.State != pb.MutationState_MUTATION_STATE_REJECTED_TERMINAL || prior.HostStateVersion.Generation+1 != stopped.Command.HostStateVersion.Generation {
				t.Fatal("out of order settlements", prior, stopped.Command)
			}
		})
	}
}

func TestDesktopCancelTargetsPreparingRequest(t *testing.T) {
	f := blockDesktopLoad(t, false, nil)
	cancel := func(id string) pb.CancelDisposition {
		r := envelope()
		r.Request = &pb.RequestEnvelope_Cancel{Cancel: &pb.CancelRequest{TargetRequestId: id}}
		return exchange(t, f.control, r).GetCancel().GetDisposition()
	}
	if d := cancel("another-request"); d != pb.CancelDisposition_CANCEL_DISPOSITION_NOT_FOUND {
		t.Fatal(d)
	}
	start := time.Now()
	if d := cancel(f.command.GetRequestId()); d != pb.CancelDisposition_CANCEL_DISPOSITION_ACCEPTED {
		t.Fatal(d)
	}
	select {
	case r := <-f.finish:
		if r.GetError().GetCode() != pb.ErrorCode_ERROR_CODE_CANCELLED {
			t.Fatal(r)
		}
	case <-time.After(500 * time.Millisecond):
		t.Fatal("cancel stalled")
	}
	if time.Since(start) >= 500*time.Millisecond || cancel(f.command.GetRequestId()) != pb.CancelDisposition_CANCEL_DISPOSITION_ALREADY_COMPLETED {
		t.Fatal("cancel did not settle the exact request")
	}
}

func TestRejectedDesktopReloadPreservesConsentAndLANListener(t *testing.T) {
	links := detectDesktopLanInterfaces()
	if len(links) == 0 {
		t.Skip("requires a local private IPv4 interface for the real LAN listener")
	}
	var active lanStatus
	f := blockDesktopLoad(t, true, func(s *Server) {
		s.host.mu.Lock()
		s.host.engine.lanInterfaces = func() []lanInterface { return links }
		s.host.mu.Unlock()
		current := inspection[lanStatus](t, s, 'L', lanRequest{Action: "status"})
		active = inspection[lanStatus](t, s, 'L', lanRequest{Action: "set", Enabled: proto.Bool(true), Consent: &current.Consent})
		if !active.Active || !active.Enabled {
			t.Fatal(active)
		}
	})
	check := func() {
		current := inspection[lanStatus](t, f.server, 'L', lanRequest{Action: "status"})
		if current != active {
			t.Fatalf("LAN consent or endpoint changed: got %+v, want %+v", current, active)
		}
		c, err := net.DialTimeout("tcp4", net.JoinHostPort(active.Address, fmt.Sprint(active.Port)), time.Second)
		if err != nil {
			t.Fatal("existing listener is unavailable", err)
		}
		c.Close()
	}
	check()
	f.unblock()
	if r := <-f.finish; r.GetError() == nil {
		t.Fatal("expected provider rejection", r)
	}
	check()
}
