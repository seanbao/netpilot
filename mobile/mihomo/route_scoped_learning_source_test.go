package mihomo

import (
	"context"
	"net"
	"testing"
	"time"

	"github.com/seanbao/netpilot/internal/appservice"
)

type learningDeniedTCP struct{ *ScopedEnhancementTCPOutcome }

func (*learningDeniedTCP) Current() bool { return false }

type learningDeniedUDP struct{ *ScopedEnhancementUDPOutcome }

func (*learningDeniedUDP) Current() bool { return false }

// Real, private adapter and flow receipts cross the learner's source fence.
// No lock contention may convert a source loss or an expired receipt into an ACK.
func TestLearningSourceRealReceiptContention(t *testing.T) {
	for _, protocol := range []string{"tcp", "tcp-progress", "udp"} {
		t.Run(protocol, func(t *testing.T) {
			drainScopedTCPQueueForTest()
			var rows []appservice.RuntimeEnhancementTargetOutcomeWitness
			var learner *appservice.RuntimeEnhancementTargetLearner
			if protocol == "tcp-progress" {
				l := newScopedTransferNativeLab(t)
				learner = l.learner
				body, _, err := scopedTransferNativeExchange(t, "scope.example")
				if err != nil || len(body) != len(l.slow.body) {
					t.Fatal("loopback transfer", err, len(body))
				}
				rows = DrainScopedEnhancementTCPOutcomes(64)
				found := false
				for _, row := range rows {
					f := row.Facts()
					found = found || f.Kind == "transport_progress" && f.Flow != nil && len(f.Windows) > 0
				}
				if !found {
					t.Fatal("missing original transport progress")
				}
			} else if protocol == "tcp" {
				f, socks, planning := scopedSocketFixture(t)
				_ = scopedEnhancementIssue(t, f, scopedSocketReview(t, f, true, true), 47822)
				_, learner = scopedMigrationRefresh(t, f, planning, nil)
				if body, _, err := scopedTCPExchange(t, "scope.example"); err != nil || len(body) != len(socks.body) {
					t.Fatal("loopback body", err)
				}
				rows = DrainScopedEnhancementTCPOutcomes(64)
				if len(rows) != 3 {
					t.Fatal("missing actual refusal, return or terminal", len(rows))
				}
			} else {
				f, planning, relay, _, _, _, dst := scopedUDPActualLab(t, "udp4")
				ordinal := uint32(0)
				_, learner = scopedMigrationInstall(t, f, planning, &ordinal, 47823)
				c, err := net.ListenPacket("udp4", "127.0.0.1:0")
				if err != nil {
					t.Fatal(err)
				}
				defer c.Close()
				scopedUDPActualSend(t, c.LocalAddr(), "scope.example", dst, []byte("learning-context"), "A:", relay)
				rows = DrainScopedEnhancementUDPOutcomes(64)
				if len(rows) != 1 {
					t.Fatal("missing actual datagram", len(rows))
				}
			}
			ctx, cancel := context.WithTimeout(t.Context(), time.Second)
			defer cancel()
			for _, row := range rows {
				live := row.(interface {
					CurrentForLearning(context.Context, appservice.RuntimeEnhancementTargetOutcomeWitness) bool
				})
				if !row.Current() || !live.CurrentForLearning(ctx, row) {
					t.Fatal("invalid fixture source", row.Facts().Kind)
				}
				switch w := row.(type) {
				case *ScopedEnhancementTCPOutcome:
					if live.CurrentForLearning(ctx, &learningDeniedTCP{w}) {
						t.Fatal("TCP wrapper denial bypassed")
					}
				case *ScopedEnhancementUDPOutcome:
					if live.CurrentForLearning(ctx, &learningDeniedUDP{w}) {
						t.Fatal("UDP wrapper denial bypassed")
					}
				}
				operations.Lock()
				immediate := row.Current()
				released := make(chan struct{})
				time.AfterFunc(3*time.Millisecond, func() { operations.Unlock(); close(released) })
				bounded := live.CurrentForLearning(ctx, row)
				<-released
				if immediate || !bounded {
					t.Fatal("source wait changed producer or lost original receipt", row.Facts().Kind, immediate, bounded)
				}
			}
			r, err := learner.Ingest(ctx, rows)
			if err != nil || r.Accepted != len(rows) {
				t.Fatal("ingest", r, err)
			}
		})
	}
}
