package mihomo

import (
	"bytes"
	"context"
	"net"
	"strings"
	"sync/atomic"
	"syscall"
	"testing"

	"github.com/metacubex/mihomo/component/resolver"
	mdns "github.com/metacubex/mihomo/dns"
	D "github.com/miekg/dns"
)

// Fail at the resolver for one proxy endpoint. Never contact that proxy or
// credit its DNS server's error as a refusal/timeout by the destination.
type scopedOfflineDNS struct {
	exchanges atomic.Int32
	failure   error
}

func (*scopedOfflineDNS) Address() string  { return "controlled-dns" }
func (*scopedOfflineDNS) ResetConnection() {}
func (s *scopedOfflineDNS) ExchangeContext(_ context.Context, m *D.Msg) (*D.Msg, error) {
	s.exchanges.Add(1)
	return nil, s.failure
}

func scopedPrimaryOffline(t *testing.T, err error) *scopedOfflineDNS {
	t.Helper()
	server := &scopedOfflineDNS{failure: err}
	old := resolver.ProxyServerHostResolver
	resolver.ProxyServerHostResolver = mdns.NewResolverFromClient(server)
	t.Cleanup(func() { resolver.ProxyServerHostResolver = old })
	return server
}

func TestScopedLookupFailureKeepsFallbackWithoutNodePenalty(t *testing.T) {
	for name, failure := range map[string]error{"refusal": syscall.ECONNREFUSED, "timeout": context.DeadlineExceeded, "network": syscall.ENETUNREACH} {
		t.Run("tcp-"+name, func(t *testing.T) {
			drainScopedTCPQueueForTest()
			socks := newScopedSOCKSFixture(t)
			yaml := strings.Replace(scopedSOCKSYAML(t, socks), "server: 127.0.0.1", "server: unresolved.test", 1)
			f := newEnhancementGrantNativeFixtureWithYAML(t, yaml)
			planning := scopedEnhancementDNSPlanning(t, f)
			scopedMigrationIngress(t)
			_ = scopedEnhancementIssue(t, f, scopedSocketReview(t, f, true, true), 46701)
			core := scopedCollectionCore(t, f, planning)
			learner, err := f.service.PrepareRuntimeEnhancementTargetLearning(t.Context(), core)
			if err != nil {
				t.Fatal(err)
			}
			native, err := PrepareScopedEnhancementExecutionCollection(t.Context(), core, ScopedEnhancementLearnerHealth(learner))
			if err != nil {
				t.Fatal(err)
			}
			if err = InstallScopedEnhancementExecutionCollection(t.Context(), native, nil); err != nil {
				t.Fatal(err)
			}
			dns := scopedPrimaryOffline(t, failure)
			body, _, err := scopedTCPExchange(t, "scope.example")
			if err != nil || !bytes.Equal(body, socks.body) || socks.tcpConnects.Load() != 1 || dns.exchanges.Load() < 1 {
				t.Fatalf("expected one verified fallback; err=%v connects=%d lookups=%d", err, socks.tcpConnects.Load(), dns.exchanges.Load())
			}
			witnesses := DrainScopedEnhancementTCPOutcomes(64)
			for _, w := range witnesses {
				if f := w.Facts(); f.ErrorKind != "" || f.Kind == "adapter_error" {
					t.Fatalf("DNS was learned as %s / %s", f.Kind, f.ErrorKind)
				}
			}
			if len(witnesses) != 2 {
				t.Fatalf("expected only return/close for the alternate, got %d", len(witnesses))
			}
		})
		t.Run("udp-"+name, func(t *testing.T) {
			f, planning, alternate, _, origin, _, destination := scopedUDPActualLabWithHost(t, "udp4", nil, "unresolved.test")
			ordinal := uint32(0)
			_, learner := scopedMigrationInstall(t, f, planning, &ordinal, 51349)
			dns := scopedPrimaryOffline(t, failure)
			local, err := net.ListenPacket("udp4", "127.0.0.1:0")
			if err != nil {
				t.Fatal(err)
			}
			defer local.Close()
			scopedUDPActualSend(t, local.LocalAddr(), "scope.example", destination, []byte("one datagram"), "A:", alternate)
			if dns.exchanges.Load() < 1 || alternate.associations.Load() != 1 || origin.requests.Load() != 1 {
				t.Fatalf("expected DNS failure and a single delivery: %d/%d/%d", dns.exchanges.Load(), alternate.associations.Load(), origin.requests.Load())
			}
			answers := DrainScopedEnhancementUDPOutcomes(64)
			if n := len(DrainScopedEnhancementUDPObservations(64)); n != 0 {
				t.Fatalf("DNS incorrectly scored UDP failures: %d", n)
			}
			if len(answers) != 1 || answers[0].Facts().Kind != "datagram_bidirectional" {
				t.Fatal("alternate missing")
			}
			if result, err := learner.Ingest(t.Context(), answers); err != nil || result.Accepted != 1 {
				t.Fatal("alternate not learned", result, err)
			}
		})
	}
}
