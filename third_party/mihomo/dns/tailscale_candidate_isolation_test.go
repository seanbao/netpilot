//go:build foss && with_gvisor && cmfa && !no_tailscale

package dns_test

import (
	"context"
	"fmt"
	"net"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/metacubex/mihomo/adapter/outbound"
	"github.com/metacubex/mihomo/common/ruleauthority"
	"github.com/metacubex/mihomo/config"
	C "github.com/metacubex/mihomo/constant"
	"github.com/metacubex/mihomo/dns"
	D "github.com/miekg/dns"
)

// This responder controls the genuine exported DNS registration API. It is not
// a Tailscale peer/server or proof of a physical Android/Tailscale connection.
type tailscaleCandidateOldDNSControl struct{ calls atomic.Int32 }

func (*tailscaleCandidateOldDNSControl) Address() string  { return "registry-control://loopback" }
func (*tailscaleCandidateOldDNSControl) ResetConnection() {}
func (c *tailscaleCandidateOldDNSControl) ExchangeContext(ctx context.Context, query *D.Msg) (*D.Msg, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	c.calls.Add(1)
	answer := new(D.Msg)
	answer.SetReply(query)
	answer.Answer = []D.RR{&D.A{Hdr: D.RR_Header{Name: query.Question[0].Name, Rrtype: D.TypeA, Class: D.ClassINET, Ttl: 0}, A: net.IPv4(127, 0, 0, 42)}}
	return answer, nil
}

func tailscaleCandidateTestHome(t *testing.T) string {
	t.Helper()
	oldHome := C.Path.HomeDir()
	home := t.TempDir()
	C.SetHomeDir(home)
	t.Cleanup(func() { C.SetHomeDir(oldHome) })
	return home
}

func tailscaleCandidateOldQuery(t *testing.T, resolver *dns.Resolver, control *tailscaleCandidateOldDNSControl, phase string, expectedCalls int32) {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()
	query := new(D.Msg)
	query.SetQuestion(phase+".tailscale-candidate.invalid.", D.TypeA)
	query.Id = uint16(40000 + expectedCalls)
	answer, err := resolver.ExchangeContext(ctx, query)
	t.Logf("actual existing named resolver query phase=%s fqdn=%s question_id=%d old_control_calls=%d error=%v", phase, query.Question[0].Name, query.Id, control.calls.Load(), err)
	if err != nil || answer == nil || len(answer.Answer) != 1 || control.calls.Load() != expectedCalls {
		t.Errorf("actual old named DNS resolver lost its registered object: phase=%s error=%v answer=%v calls=%d want=%d", phase, err, answer, control.calls.Load(), expectedCalls)
		return
	}
	a, ok := answer.Answer[0].(*D.A)
	if !ok || !a.A.Equal(net.IPv4(127, 0, 0, 42)) {
		t.Errorf("actual old named DNS resolver returned a different registration: phase=%s answer=%v", phase, answer)
	}
}

func tailscaleCandidateAssertNoBackendState(t *testing.T, home, relative string) {
	t.Helper()
	if _, err := os.Stat(filepath.Join(home, relative)); !os.IsNotExist(err) {
		t.Errorf("constructor-only test must not initialize tsnet backend state: path=%s error=%v", relative, err)
	}
}

func TestTailscalePrivateConstructorAndClosePreserveOldNamedDNSRegistration(t *testing.T) {
	home := tailscaleCandidateTestHome(t)
	const name = "actual-private-tailscale-registration"
	oldControl := &tailscaleCandidateOldDNSControl{}
	unregisterOld := dns.RegisterTailscaleDnsClient(name, oldControl)
	t.Cleanup(unregisterOld)
	oldResolver := dns.NewNamedTailscaleResolverForTest(name)
	old := dns.ReadTailscaleRegistryForTest(name)
	source := ruleauthority.Read()
	if !ruleauthority.Current(source) {
		t.Fatal("original actual source is unavailable before constructor control")
	}
	tailscaleCandidateOldQuery(t, oldResolver, oldControl, "before-constructor", 1)
	candidate, err := outbound.NewTailscale(outbound.TailscaleOption{Name: name, StateDir: "private-constructor-state", ControlURL: "http://127.0.0.1:9", UDP: true})
	if err != nil || candidate == nil {
		t.Fatal("actual tagged NewTailscale constructor failed before registry observation", err)
	}
	t.Cleanup(func() { _ = candidate.Close() })
	afterConstructor := dns.ReadTailscaleRegistryForTest(name)
	t.Logf("actual registry before={%s} after-private-NewTailscale={%s} original_source_current=%t", old, afterConstructor, ruleauthority.Current(source))
	if !old.Equal(afterConstructor) {
		t.Error("private real NewTailscale replaced the existing named DNS registration before publication")
	}
	if !ruleauthority.Current(source) {
		t.Error("private constructor withdrew the original actual routing source")
	}
	tailscaleCandidateAssertNoBackendState(t, home, "private-constructor-state")
	// Never query the private candidate before Close: a real Tailscale transport
	// query could lazily start tsnet. Close marks startOnce without starting it.
	if err := candidate.Close(); err != nil {
		t.Fatal("close constructor-only candidate", err)
	}
	afterClose := dns.ReadTailscaleRegistryForTest(name)
	t.Logf("actual registry after-private-Close={%s} original_source_current=%t", afterClose, ruleauthority.Current(source))
	if !old.Equal(afterClose) {
		t.Error("closing an unpublished Tailscale deleted/replaced the old named DNS registration")
	}
	tailscaleCandidateOldQuery(t, oldResolver, oldControl, "after-private-close", 2)
	if !ruleauthority.Current(source) {
		t.Error("private candidate cleanup changed the actual original routing source")
	}
	tailscaleCandidateAssertNoBackendState(t, home, "private-constructor-state")
}

func TestTailscaleRejectedConfigParsePreservesOldNamedDNSRegistrationAndSource(t *testing.T) {
	home := tailscaleCandidateTestHome(t)
	const name = "actual-rejected-tailscale-registration"
	oldControl := &tailscaleCandidateOldDNSControl{}
	unregisterOld := dns.RegisterTailscaleDnsClient(name, oldControl)
	t.Cleanup(unregisterOld)
	oldResolver := dns.NewNamedTailscaleResolverForTest(name)
	old := dns.ReadTailscaleRegistryForTest(name)
	source := ruleauthority.Read()
	if !ruleauthority.Current(source) {
		t.Fatal("original actual source is unavailable before rejected Parse control")
	}
	tailscaleCandidateOldQuery(t, oldResolver, oldControl, "before-rejected-parse", 1)
	// The valid real Tailscale proxy is constructed before the deliberately
	// unsupported top-level rule rejects Parse. No authentication is provided;
	// the unused control URL is loopback and tsnet is never started.
	yaml := fmt.Sprintf("proxies:\n  - name: %s\n    type: tailscale\n    state-dir: private-rejected-state\n    control-url: http://127.0.0.1:9\n    udp: true\nrules:\n  - TAILSCALE-CANDIDATE-UNSUPPORTED,example.invalid,DIRECT\n", name)
	candidate, err := config.Parse([]byte(yaml))
	if err == nil || candidate != nil || !strings.Contains(err.Error(), "rules[0]") || !strings.Contains(err.Error(), "unsupported rule type") {
		t.Fatalf("actual Parse did not reach its rule rejection after the real proxy constructor: config=%v error=%v", candidate, err)
	}
	afterRejectedParse := dns.ReadTailscaleRegistryForTest(name)
	t.Logf("actual rejected Parse error=%v registry_before={%s} registry_after={%s} original_source_current=%t", err, old, afterRejectedParse, ruleauthority.Current(source))
	if !old.Equal(afterRejectedParse) {
		t.Error("rejected real config.Parse changed the old named Tailscale DNS registration before any Apply")
		// Do not query the failed candidate's transport: only the real registry
		// snapshot is inspected, so no private tsnet backend can start here.
	} else {
		tailscaleCandidateOldQuery(t, oldResolver, oldControl, "after-rejected-parse", 2)
	}
	if !ruleauthority.Current(source) {
		t.Error("rejected candidate Parse changed the actual original routing source")
	}
	tailscaleCandidateAssertNoBackendState(t, home, "private-rejected-state")
}
