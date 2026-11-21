//go:build (linux && !android) || windows

package desktophost

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/metacubex/mihomo/tunnel/statistic"
	pb "github.com/seanbao/netpilot/internal/contract/gen/netpilot/v1"
	"google.golang.org/protobuf/proto"
)

func TestUnknownCommandRecoveryAndFailedSettlement(t *testing.T) {
	for _, path := range []string{"reserved-on-disk", "legacy-unknown", "settlement-write-failed"} {
		t.Run(path, func(t *testing.T) {
			h := &Coordinator{statePath: filepath.Join(privateTestDir(t), "state")}
			if err := h.openState(); err != nil {
				t.Fatal(err)
			}
			h.advanceCursor()
			payload := &pb.StopTunnelRequest{Reason: pb.TunnelStopReason_TUNNEL_STOP_REASON_USER, ExpectedTunnel: h.state.Cursor, ExpectedHostStateVersion: h.version()}
			ref := request(t, 213, payload).MutationRef
			c := &pb.HostCommandReceipt{Ref: ref, TunnelSession: h.state.Cursor, State: pb.MutationState_MUTATION_STATE_RUNNING,
				Phase: pb.HostCommandPhase_HOST_COMMAND_PHASE_PREPARING, UpdatedUnixMs: ref.CreatedUnixMs, HostStateVersion: h.version()}
			h.state.Commands[ref.LogicalId] = c
			if path != "reserved-on-disk" {
				c.State = pb.MutationState_MUTATION_STATE_UNKNOWN
				c.Phase = pb.HostCommandPhase_HOST_COMMAND_PHASE_SETTLED
				c.TerminalError = &pb.StructuredError{Message: "previous failure"}
				c.TerminalUnixMs = ref.CreatedUnixMs
			}
			if path == "settlement-write-failed" {
				c.State = pb.MutationState_MUTATION_STATE_REJECTED_TERMINAL
				h.statePath = filepath.Dir(h.statePath) // Cannot replace a directory.
				if err := h.saveSettlement(c); err == nil {
					t.Fatal("expected failed settlement write")
				}
			} else {
				if err := h.save(); err != nil {
					t.Fatal(err)
				}
				h = &Coordinator{statePath: h.statePath}
				if err := h.openState(); err != nil {
					t.Fatal(err)
				}
				raw, err := readPrivateFile(h.statePath, 16<<20)
				var durable hostState
				if err != nil || json.Unmarshal(raw, &durable) != nil || !proto.Equal(durable.Commands[ref.LogicalId], h.state.Commands[ref.LogicalId]) {
					t.Fatal("normalized receipt was not persisted", err)
				}
			}
			rows := h.unsettled(time.Now().UnixMilli())
			if len(rows) != 1 {
				t.Fatal("snapshot lost original receipt", rows)
			}
			got := rows[0]
			if !proto.Equal(got.Ref, ref) || !proto.Equal(got.TunnelSession, payload.ExpectedTunnel) || !proto.Equal(got.HostStateVersion, h.version()) ||
				got.State != pb.MutationState_MUTATION_STATE_UNKNOWN || got.Phase != pb.HostCommandPhase_HOST_COMMAND_PHASE_DISPATCHED ||
				got.TerminalUnixMs != 0 || got.TerminalError != nil || got.Replayed || got.UpdatedUnixMs < ref.CreatedUnixMs || got.UpdatedUnixMs > ref.ExpiresUnixMs {
				t.Fatal("invalid snapshot receipt", got)
			}
		})
	}
}

type blockingTracker struct {
	statistic.Tracker
	closing chan struct{}
	release chan struct{}
	once    sync.Once
}

func (t *blockingTracker) Close() error {
	t.once.Do(func() { close(t.closing) })
	<-t.release
	return t.Tracker.Close()
}

type observedProxy struct {
	memoryProxy
	restored chan struct{}
}

func (p observedProxy) write(ctx context.Context, value proxyValue) error {
	err := p.memoryProxy.write(ctx, value)
	if value.Key == "server" && !value.Present {
		close(p.restored)
	}
	return err
}

func TestProxyRestoredBeforeBlockedTracker(t *testing.T) {
	for _, mode := range []string{"stop", "close", "quit"} {
		t.Run(mode, func(t *testing.T) {
			o := isolated(t)
			s := startTest(t, o)
			h := s.host
			proxy := observedProxy{memoryProxy{map[string]proxyValue{}}, make(chan struct{})}
			h.mu.Lock()
			h.engine.proxy = systemProxy{backend: proxy, journal: filepath.Join(o.DataDir, "proxy.json")}
			h.engine.options.SystemProxy = true
			h.mu.Unlock()
			control := connect(t, s.Ready(), 'C')
			profile := saveProfile(t, control)
			session := startProfile(t, control, profile)
			tracker, _ := trackedPipe(t)
			blocked := &blockingTracker{Tracker: tracker, closing: make(chan struct{}), release: make(chan struct{})}
			statistic.DefaultManager.Join(blocked)
			release := sync.OnceFunc(func() { close(blocked.release) })
			defer release()
			wait := func(ch <-chan struct{}, label string) {
				t.Helper()
				select {
				case <-ch:
				case <-time.After(2 * time.Second):
					t.Fatalf("timed out waiting for %s", label)
				}
			}
			done := make(chan error, 1)
			if mode == "stop" {
				go func() {
					h.mu.Lock()
					defer h.mu.Unlock()
					done <- h.stop(t.Context())
				}()
			} else {
				conn := connect(t, s.Ready(), 'K')
				request, _ := json.Marshal(map[string]string{"owner_epoch": session.Runtime.Monitor.RouteAuthoritySource.OwnerEpoch, "profile_id": profile, "id": tracker.ID()})
				if err := writeFrame(conn, request); err != nil {
					t.Fatal(err)
				}
				wait(blocked.closing, "active IPC tracker close")
				if mode == "quit" {
					quit := connect(t, s.Ready(), 'Q')
					quit.SetReadDeadline(time.Now().Add(2 * time.Second))
					var ack [1]byte
					if _, err := io.ReadFull(quit, ack[:]); err != nil || ack[0] != 1 {
						t.Fatal("missing proxy restoration acknowledgement", err)
					}
				}
				go func() { done <- s.Close() }()
			}
			wait(blocked.closing, "tracker teardown")
			wait(proxy.restored, "system proxy restoration")
			select {
			case <-done:
				t.Fatal("teardown returned before tracker release")
			default:
			}
			release()
			if err := <-done; err != nil {
				t.Fatal(err)
			}
		})
	}
}

func TestElevationKeepsLiveProxyUntilApprovedHandoff(t *testing.T) {
	o := isolated(t)
	s := startTest(t, o)
	h := s.host
	backend := memoryProxy{map[string]proxyValue{}}
	journal := filepath.Join(o.DataDir, "proxy.json")
	h.mu.Lock()
	h.engine.proxy = systemProxy{backend: backend, journal: journal}
	h.engine.options.SystemProxy = true
	h.mu.Unlock()
	c := connect(t, s.Ready(), 'C')
	startProfile(t, c, saveProfile(t, c))
	before, _ := h.event()
	original, err := os.ReadFile(journal)
	if err != nil {
		t.Fatal(err)
	}
	checkLive := func() {
		t.Helper()
		after, _ := h.event()
		record, err := os.ReadFile(journal)
		if after.Mixed != before.Mixed || after.Owner != before.Owner || !after.SystemProxy ||
			backend.values["server"].Value != before.Mixed || backend.values["enable"].Value != "1" ||
			err != nil || string(record) != string(original) {
			t.Fatal("running proxy changed", after, err)
		}
	}
	// Old clients cannot use the former pre-consent restore operation.
	if inspection[bool](t, s, 'P', map[string]bool{"pause_for_elevation": true}) {
		t.Fatal("legacy pause accepted")
	}
	checkLive()
	prepare := func(owner string, commit bool) bool {
		return inspection[bool](t, s, 'P', map[string]any{"owner_epoch": owner, "elevation_handoff": commit})
	}
	if prepare("stale", true) {
		t.Fatal("stale session accepted")
	}
	checkLive()
	if !prepare(before.Owner, true) || !prepare(before.Owner, false) {
		t.Fatal("failed readiness rollback")
	}
	checkLive()
	if !prepare(before.Owner, true) || !inspection[bool](t, s, 'P', map[string]any{
		"owner_epoch": before.Owner, "elevation_acknowledged": true,
	}) {
		t.Fatal("handoff refused")
	}
	if err := s.Close(); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(journal); !errors.Is(err, os.ErrNotExist) ||
		backend.values["server"].Present || backend.values["enable"].Present {
		t.Fatal("child receipt stranded the account on the outgoing listener", err)
	}
}

func TestElevationProxyRestoredOnFailedHandoff(t *testing.T) {
	for _, failure := range []string{"before-child-ack", "mutex-timeout", "window-create", "port-in-use", "ipc-listen", "coordinator-open"} {
		t.Run(failure, func(t *testing.T) {
			t.Setenv("XDG_CONFIG_HOME", privateTestDir(t))
			t.Setenv("LOCALAPPDATA", privateTestDir(t))
			o := isolated(t)
			o.SystemProxy = true
			prior := proxyValue{Key: "server", Value: "previous.example:8080", Present: true}
			backend := memoryProxy{map[string]proxyValue{"server": prior}}
			old, err := startWithProxy(o, backend, true)
			if err != nil {
				t.Fatal(err)
			}
			defer old.Close()
			c := connect(t, old.Ready(), 'C')
			startProfile(t, c, saveProfile(t, c))
			event, _ := old.host.event()
			journal := old.host.engine.proxy.journal
			if err := old.host.prepareElevation(t.Context(), event.Owner, elevationPrepared); err != nil {
				t.Fatal(err)
			}
			if failure != "before-child-ack" {
				if err := old.host.prepareElevation(t.Context(), event.Owner, elevationAcknowledged); err != nil {
					t.Fatal(err)
				}
			}
			if err := old.Close(); err != nil {
				t.Fatal(err)
			}
			// Mutex timeout and window creation failure never start a daemon
			// that could repair the account. Check before any successor runs.
			if backend.values["server"] != prior || backend.values["enable"].Present {
				t.Fatal("outgoing daemon left a dead loopback proxy", backend.values)
			}
			if failure == "port-in-use" || failure == "ipc-listen" || failure == "coordinator-open" {
				o.ResumeSession = true
				canProxy := failure != "coordinator-open"
				if failure == "ipc-listen" {
					o.Listen = "invalid"
				}
				if failure == "port-in-use" {
					blocked, err := net.Listen("tcp4", event.Mixed)
					if err != nil {
						t.Fatal(err)
					}
					defer blocked.Close()
				}
				successor, err := startWithProxy(o, backend, canProxy)
				if err == nil {
					successor.Close()
					t.Fatal("unexpectedly resumed")
				}
				if failure == "port-in-use" {
					// Keep the real port occupied across supervisor retries.
					if successor, err = startWithProxy(o, backend, true); err == nil {
						successor.Close()
						t.Fatal("retry unexpectedly acquired the port")
					}
				}
			}
			if backend.values["server"] != prior || backend.values["enable"].Present {
				t.Fatal("failed handoff left the login proxy changed", backend.values)
			}
			if _, err := os.Stat(journal); !errors.Is(err, os.ErrNotExist) {
				t.Fatal("recovered journal not retired", err)
			}
			lock, err := lockDirectory(filepath.Dir(journal))
			if err != nil {
				t.Fatal("account proxy lock not released", err)
			}
			lock.Close()
		})
	}
}

func TestApprovedElevationResumesExactProfileAndPort(t *testing.T) {
	o := isolated(t)
	s := startTest(t, o)
	c := connect(t, s.Ready(), 'C')
	profile := saveProfile(t, c)
	startProfile(t, c, profile)
	before, _ := s.host.event()
	for _, phase := range []elevationPhase{elevationPrepared, elevationAcknowledged} {
		if err := s.host.prepareElevation(t.Context(), before.Owner, phase); err != nil {
			t.Fatal(err)
		}
	}
	if err := s.Close(); err != nil {
		t.Fatal(err)
	}
	o.ResumeSession = true
	resumed := startTest(t, o)
	after, _ := resumed.host.event()
	if after.Mixed != before.Mixed || after.Owner == "" || after.Owner == before.Owner ||
		resumed.host.engine.profile != profile || !resumed.host.state.SessionActive || resumed.host.state.ElevationHandoff != nil {
		t.Fatal("replacement session not ready on the original listener", after)
	}
	if err := resumed.Close(); err != nil {
		t.Fatal(err)
	}
	if again, err := Start(o); err == nil {
		again.Close()
		t.Fatal("replayed consumed handoff")
	}
}

// Exercise the mixed listener during the first simulated OS write.
type servingProxy struct {
	memoryProxy
	origin string
}

func (p servingProxy) write(ctx context.Context, v proxyValue) error {
	if v.Key == "server" && v.Present {
		body, err := httpThrough(v.Value, p.origin)
		if err != nil || body != "ready" {
			return errors.New("publishing a proxy that cannot serve requests")
		}
	}
	return p.memoryProxy.write(ctx, v)
}

func TestElevationPublishesProxyAfterServingResumes(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", privateTestDir(t))
	t.Setenv("LOCALAPPDATA", privateTestDir(t))
	o := isolated(t)
	o.SystemProxy = true
	account := memoryProxy{map[string]proxyValue{}}
	old, err := startWithProxy(o, account, true)
	if err != nil {
		t.Fatal(err)
	}
	defer old.Close()
	c := connect(t, old.Ready(), 'C')
	startProfile(t, c, saveProfile(t, c))
	before, _ := old.host.event()
	if err := old.host.prepareElevation(t.Context(), before.Owner, elevationPrepared); err != nil {
		t.Fatal(err)
	}
	if err := old.Close(); err != nil || account.values["server"].Present {
		t.Fatal("outgoing proxy still active", err)
	}
	origin := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		io.WriteString(w, "ready")
	}))
	defer origin.Close()
	o.ResumeSession = true
	next, err := startWithProxy(o, servingProxy{account, origin.URL}, true)
	if err != nil {
		t.Fatal(err)
	}
	defer next.Close()
	if account.values["server"].Value != before.Mixed || !account.values["enable"].Present {
		t.Fatal("successor did not apply the serving endpoint", account.values)
	}
}

func TestSystemProxyJournalLimitsAndLegacyRecovery(t *testing.T) {
	addr := &net.TCPAddr{IP: net.IPv4(127, 0, 0, 1), Port: 7890}
	for _, scenario := range []string{"at-limit", "one-over", "escaped", "legacy", "wrong-key", "over-recovery-limit"} {
		t.Run(scenario, func(t *testing.T) {
			backend := memoryProxy{values: make(map[string]proxyValue)}
			p := systemProxy{backend: backend, journal: filepath.Join(privateTestDir(t), "journal")}
			applied := backend.settings(addr)
			before := proxyValue{Key: "server", Present: true}
			changes := []proxyChange{{before, applied[0]}, {proxyValue{Key: "enable"}, applied[1]}}
			base, err := json.Marshal(changes)
			if err != nil {
				t.Fatal(err)
			}
			before.Value = strings.Repeat("x", maxProxyJournalBytes-len(base))
			switch scenario {
			case "one-over":
				before.Value += "x"
			case "escaped":
				before.Value = strings.Repeat("<", maxProxyJournalBytes/5)
			case "over-recovery-limit":
				before.Value = strings.Repeat("x", maxLegacyProxyJournalBytes)
			case "legacy", "wrong-key":
				before.Value += strings.Repeat("x", 4096)
			}
			changes[0].Before = before
			backend.values["server"] = before
			switch scenario {
			case "at-limit":
				if err := p.enable(context.Background(), addr); err != nil {
					t.Fatal(err)
				}
				if err := p.restore(); err != nil || backend.values["server"] != before {
					t.Fatal("exact-limit journal did not round trip", err)
				}
			case "one-over", "escaped":
				if err := p.enable(context.Background(), addr); !errors.Is(err, errProxyJournalTooLarge) {
					t.Fatal("oversized encoding accepted", err)
				}
				if _, err := os.Stat(p.journal); !errors.Is(err, os.ErrNotExist) || backend.values["server"] != before || len(backend.values) != 1 {
					t.Fatal("oversized enable changed settings or installed a journal")
				}
			default:
				backend.values["server"] = applied[0]
				userEdit := proxyValue{Key: "enable", Value: "user changed", Present: true}
				backend.values["enable"] = userEdit
				if scenario == "wrong-key" {
					changes[1].Before.Key = "unknown"
				}
				raw, err := json.Marshal(changes)
				if err != nil {
					t.Fatal(err)
				}
				if err := atomicPrivateWrite(p.journal, raw); err != nil {
					t.Fatal(err)
				}
				if scenario == "legacy" {
					if err := p.enable(context.Background(), addr); !errors.Is(err, errProxyJournalTooLarge) {
						t.Fatal("oversized re-enable accepted", err)
					}
					kept, err := os.ReadFile(p.journal)
					if err != nil || !bytes.Equal(raw, kept) || backend.values["server"] != applied[0] || backend.values["enable"] != userEdit {
						t.Fatal("failed re-enable changed the existing journal or OS settings", err)
					}
				}
				err = p.restore()
				_, statErr := os.Stat(p.journal)
				if scenario == "legacy" {
					if err != nil || backend.values["server"] != before || backend.values["enable"] != userEdit || !errors.Is(statErr, os.ErrNotExist) {
						t.Fatal("legacy recovery lost prior settings or overwrote a user edit", err)
					}
				} else if err == nil || statErr != nil || backend.values["server"] != applied[0] || backend.values["enable"] != userEdit {
					t.Fatal("invalid legacy journal changed settings or was discarded", err)
				}
			}
		})
	}
}

type failingProxy struct {
	memoryProxy
	failRead, failApply, failRestore bool
}

func (p *failingProxy) read(ctx context.Context, key string) (proxyValue, error) {
	if p.failRead {
		return proxyValue{}, errors.New("read failed")
	}
	return p.memoryProxy.read(ctx, key)
}
func (p *failingProxy) write(ctx context.Context, v proxyValue) error {
	if (p.failApply && v.Key == "enable") || (p.failRestore && !v.Present) {
		return errors.New("write failed")
	}
	return p.memoryProxy.write(ctx, v)
}

func TestFailedProxyToggleReleasesOrRetainsRecoverableLock(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", privateTestDir(t))
	t.Setenv("LOCALAPPDATA", privateTestDir(t))
	s := startTest(t, isolated(t))
	h := s.host
	c := connect(t, s.Ready(), 'C')
	session := startProfile(t, c, saveProfile(t, c))
	owner := nextEvent(t, connect(t, s.Ready(), 'E'), true).Owner
	p := &failingProxy{memoryProxy: memoryProxy{values: map[string]proxyValue{}}}
	h.mu.Lock()
	h.canProxy = true
	h.engine.proxy.backend = p
	h.mu.Unlock()
	checkLock := func(available bool) {
		t.Helper()
		dir, err := systemProxyDir()
		if err != nil {
			t.Fatal(err)
		}
		lock, err := lockDirectory(dir)
		if lock != nil {
			lock.Close()
		}
		if available && err != nil || !available && !lockBusy(err) {
			t.Fatalf("expected account lock available=%v, got %v", available, err)
		}
	}
	for _, scenario := range []string{"read", "rollback", "pending"} {
		p.failRead, p.failApply, p.failRestore = scenario == "read", scenario != "read", scenario == "pending"
		if h.setSystemProxy(t.Context(), owner, true) == nil {
			t.Fatal("expected failed enable", scenario)
		}
		pending := scenario == "pending"
		event, _ := h.event()
		if event.RestorePending != pending || event.SystemProxy {
			t.Fatal("incorrect recovery state", scenario, event)
		}
		checkLock(!pending)
	}
	if h.setSystemProxy(t.Context(), owner, false) == nil {
		t.Fatal("ignored failed disable retry")
	}
	p.failRestore = false
	if err := h.setSystemProxy(t.Context(), owner, false); err != nil {
		t.Fatal(err)
	}
	if event, _ := h.event(); event.RestorePending || p.values["server"].Present {
		t.Fatal("recovery incomplete")
	}
	checkLock(true)

	// Stop closes ingress even when restoration fails. The stopped event
	// must still allow an explicit disable to recover and release ownership.
	p.failRestore = true
	if h.setSystemProxy(t.Context(), owner, true) == nil {
		t.Fatal("expected another failed apply")
	}
	q := request(t, 213, &pb.StopTunnelRequest{Reason: pb.TunnelStopReason_TUNNEL_STOP_REASON_USER,
		ExpectedTunnel: session.Lifecycle.Session.GetSession(), ExpectedHostStateVersion: session.Lifecycle.HostStateVersion})
	if exchange(t, c, q).GetError() == nil {
		t.Fatal("Stop hid the failed restoration")
	}
	stopped, _ := h.event()
	if stopped.Mixed != "" || !stopped.RestorePending {
		t.Fatal("stopped event lost pending restore")
	}
	p.failRestore = false
	if err := h.setSystemProxy(t.Context(), stopped.Owner, false); err != nil {
		t.Fatal(err)
	}
	checkLock(true)
}
