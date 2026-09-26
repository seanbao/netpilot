//go:build (linux && !android) || windows

package desktophost

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"net"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	pb "github.com/seanbao/netpilot/internal/contract/gen/netpilot/v1"
	"google.golang.org/protobuf/proto"
)

func TestUnknownCommandRecoveryAndFailedSettlement(t *testing.T) {
	for _, path := range []string{"reserved-on-disk", "legacy-unknown", "settlement-write-failed"} {
		t.Run(path, func(t *testing.T) {
			h := &Coordinator{statePath: filepath.Join(t.TempDir(), "state")}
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

func TestSystemProxyJournalLimitsAndLegacyRecovery(t *testing.T) {
	addr := &net.TCPAddr{IP: net.IPv4(127, 0, 0, 1), Port: 7890}
	for _, scenario := range []string{"at-limit", "one-over", "escaped", "legacy", "wrong-key", "over-recovery-limit"} {
		t.Run(scenario, func(t *testing.T) {
			backend := memoryProxy{values: make(map[string]proxyValue)}
			p := systemProxy{backend: backend, journal: filepath.Join(t.TempDir(), "journal")}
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
