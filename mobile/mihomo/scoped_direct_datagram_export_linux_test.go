//go:build linux && netpilot_datagram_lab

// Actual literal DIRECT UDP4/UDP6 and HTTP3 through a private user/network
// namespace. Only host ingress/TUN lifecycle is a fixture; no legacy hot plan
// or serialized outcome creates execution permission.
package mihomo

import (
	"bytes"
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/sha256"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math/big"
	"net"
	"net/netip"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	http "github.com/metacubex/http"
	quic "github.com/metacubex/quic-go"
	"github.com/metacubex/quic-go/http3"
	tls "github.com/metacubex/tls"
	"github.com/seanbao/netpilot/internal/appservice"
	pb "github.com/seanbao/netpilot/internal/contract/gen/netpilot/v1"
	"github.com/seanbao/netpilot/internal/controlv1"
	"github.com/seanbao/netpilot/internal/routing"
	"google.golang.org/protobuf/encoding/protojson"
	"google.golang.org/protobuf/proto"
)

const scopedDirectDatagramFixtureEnv = "NETPILOT_SCOPED_DIRECT_DATAGRAM_FIXTURE_DIR"

func TestScopedDirectDatagramWholeExporter(t *testing.T) {
	if os.Getenv("NETPILOT_SCOPED_DIRECT_DATAGRAM_CHILD") == "1" {
		runScopedDirectDatagramWhole(t)
		return
	}
	executable, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 90*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, "unshare", "-Urn", "sh", "-eu", "-c", `ip link set lo up
ip addr add 198.51.100.10/32 dev lo
ip -6 addr add 2001:db8::10/128 dev lo nodad
exec "$@"`, "scoped-direct-datagram", executable, "-test.run=^TestScopedDirectDatagramWholeExporter$", "-test.v", "-test.timeout=75s")
	cmd.Env = append(os.Environ(), "NETPILOT_SCOPED_DIRECT_DATAGRAM_CHILD=1")
	output, err := cmd.CombinedOutput()
	if dir := os.Getenv(scopedDirectDatagramFixtureEnv); dir != "" {
		if e := os.MkdirAll(dir, 0700); e != nil {
			t.Fatal(e)
		}
		if e := os.WriteFile(filepath.Join(dir, "native.log"), output, 0600); e != nil {
			t.Fatal(e)
		}
	}
	if err != nil {
		t.Fatalf("isolated literal DIRECT namespace: %v\n%s", err, output)
	}
	t.Logf("%s", output)
}

type scopedDirectDatagramLab struct {
	f       enhancementGrantNativeFixture
	learner *appservice.RuntimeEnhancementTargetLearner
	dir     string
	traces  []map[string]any // diagnostic facts only, never input to authority
}

func (l *scopedDirectDatagramLab) read(t *testing.T, label string, target routing.TargetIdentity) *pb.ReadRuntimeEnhancementTargetCacheResponse {
	t.Helper()
	version, schema, id, deadline := pb.ProtocolVersion, pb.SchemaFingerprint, "scoped-direct-"+label, time.Now().Add(time.Minute).UnixMilli()
	q := &pb.RequestEnvelope{ProtocolVersion: &version, SchemaFingerprint: &schema, RequestId: &id, DeadlineUnixMs: &deadline,
		Request: &pb.RequestEnvelope_Execute{Execute: &pb.ExecuteRequest{Operation: &pb.ExecuteRequest_ReadRuntimeEnhancementTargetCache{ReadRuntimeEnhancementTargetCache: &pb.ReadRuntimeEnhancementTargetCacheRequest{
			Selector: &pb.ReadRuntimeEnhancementTargetCacheRequest_First{First: &pb.RuntimeEnhancementTargetCachePageFirst{ProfileId: l.f.profile.ID, PageSize: 2,
				Target: &pb.RuntimeTargetIdentity{Kind: string(target.Kind), Value: target.Value, Port: uint32(target.Port), Protocol: string(target.Protocol), Family: string(target.Family)}}}}}}}}
	before := enhancementGrantNativeConfig(t, l.f.service, l.f.profile.ID)
	input, err := proto.Marshal(q)
	if err != nil {
		t.Fatal(err)
	}
	output := controlv1.NewExecutor(l.f.service).Execute(t.Context(), input)
	r := new(pb.ResponseEnvelope)
	if err := proto.Unmarshal(output, r); err != nil || r.GetError() != nil {
		t.Fatal(label, err, r.GetError())
	}
	page := r.GetExecute().GetReadRuntimeEnhancementTargetCache()
	if page == nil || !page.Complete || len(page.Entries) != 1 {
		t.Fatal("exact public scoped target page", label, page)
	}
	v := page.Entries[0]
	if v.Source == nil || v.Source.OriginalAdapter != "DIRECT" || v.Target.GetProtocol() != "udp" || v.RecordId == "" {
		t.Fatal("literal rule/UDP source absent", label, v)
	}
	for _, path := range v.Paths {
		if path.IdentityKind != "scoped_branch" || path.CandidateIdentity == "" {
			t.Fatal("native identity replaced by alias", path)
		}
	}
	if v.Transfer != nil && (v.Transfer.Trial != nil || v.Transfer.ComparisonIdentitySha256 != "") {
		t.Fatal("UDP became TCP throughput/trial", v.Transfer)
	}
	if len(v.SetupPriors) != 0 || len(v.ResponseStartPriors) != 0 {
		t.Fatal("UDP produced TCP timing priors")
	}
	after := enhancementGrantNativeConfig(t, l.f.service, l.f.profile.ID)
	if before.StateVersion != after.StateVersion || before.ConfigurationRevision != after.ConfigurationRevision {
		t.Fatal("public read committed state")
	}
	if l.dir != "" {
		for suffix, data := range map[string][]byte{"request.pb": input, "response.pb": output} {
			if err := os.WriteFile(filepath.Join(l.dir, label+"."+suffix), data, 0600); err != nil {
				t.Fatal(err)
			}
		}
		data, err := (protojson.MarshalOptions{Indent: "  ", UseProtoNames: true}).Marshal(r)
		if err != nil {
			t.Fatal(err)
		}
		if err = os.WriteFile(filepath.Join(l.dir, label+".response.json"), data, 0600); err != nil {
			t.Fatal(err)
		}
	}
	return page
}

// A detached diagnostic retains its original TTL after execution authority
// ends. The real lease has already expired when this test runs. Advance only
// the read executor's clock to check the separate diagnostic deadline.
func (l *scopedDirectDatagramLab) readDiagnosticAfterLease(t *testing.T, target routing.TargetIdentity, original *pb.RuntimeEnhancementTargetCacheEntry) {
	t.Helper()
	selected := &pb.RuntimeTargetIdentity{Kind: string(target.Kind), Value: target.Value, Port: uint32(target.Port),
		Protocol: string(target.Protocol), Family: string(target.Family)}
	before := enhancementGrantNativeConfig(t, l.f.service, l.f.profile.ID)
	expires := time.UnixMilli(original.ValidUntilUnixMs)
	retainedAt := time.Now()
	if !retainedAt.Before(expires) {
		t.Fatal("original detached diagnostic expired before the post-lease check")
	}
	checks := []struct {
		label string
		at    time.Time
		count uint32
	}{
		{"quic-held-after-original-expiry", retainedAt, 1},
		{"quic-held-after-diagnostic-expiry", expires, 0},
		{"quic-held-after-diagnostic-expiry-repeat", expires.Add(time.Millisecond), 0},
	}
	var previous *pb.ReadRuntimeEnhancementTargetCacheResponse
	for _, check := range checks {
		label := check.label
		version, schema, id, deadline := pb.ProtocolVersion, pb.SchemaFingerprint, "scoped-direct-"+label, check.at.Add(time.Minute).UnixMilli()
		q := &pb.RequestEnvelope{ProtocolVersion: &version, SchemaFingerprint: &schema, RequestId: &id, DeadlineUnixMs: &deadline,
			Request: &pb.RequestEnvelope_Execute{Execute: &pb.ExecuteRequest{Operation: &pb.ExecuteRequest_ReadRuntimeEnhancementTargetCache{ReadRuntimeEnhancementTargetCache: &pb.ReadRuntimeEnhancementTargetCacheRequest{
				Selector: &pb.ReadRuntimeEnhancementTargetCacheRequest_First{First: &pb.RuntimeEnhancementTargetCachePageFirst{ProfileId: l.f.profile.ID, PageSize: 2, Target: selected}}}}}}}
		input, err := proto.Marshal(q)
		if err != nil {
			t.Fatal(err)
		}
		executor := controlv1.NewExecutor(l.f.service)
		executor.Now = func() time.Time { return check.at }
		output := executor.Execute(t.Context(), input)
		r := new(pb.ResponseEnvelope)
		if err := proto.Unmarshal(output, r); err != nil || r.GetError() != nil {
			t.Fatal(label, err, r.GetError())
		}
		page := r.GetExecute().GetReadRuntimeEnhancementTargetCache()
		if page == nil || !page.Complete || page.ProfileId != l.f.profile.ID || !proto.Equal(page.SelectedTarget, selected) ||
			uint32(len(page.Entries)) != check.count || page.TotalEntries != check.count || page.NextPageToken != "" || page.SnapshotId == "" || page.CacheRevision == "" {
			t.Fatal("public page does not match its original diagnostic deadline", label, page)
		}
		if check.count == 1 && !proto.Equal(page.Entries[0], original) {
			t.Fatal("revocation or lease expiration changed the detached diagnostic", page.Entries[0])
		}
		after := enhancementGrantNativeConfig(t, l.f.service, l.f.profile.ID)
		if before.StateVersion != after.StateVersion || before.ConfigurationRevision != after.ConfigurationRevision ||
			page.SourceStateVersion == nil || page.SourceStateVersion.Lineage != before.StateVersion.Lineage ||
			page.SourceStateVersion.Generation != before.StateVersion.Generation {
			t.Fatal("expired read committed state or changed its raw source/configuration", label)
		}
		if previous != nil && (page.CacheRevision != previous.CacheRevision || page.SnapshotId == previous.SnapshotId) {
			t.Fatal("fresh expired read changed raw cache CAS or reused an old frozen page")
		}
		previous = page
		if l.dir != "" {
			for suffix, data := range map[string][]byte{"request.pb": input, "response.pb": output} {
				if err := os.WriteFile(filepath.Join(l.dir, label+"."+suffix), data, 0600); err != nil {
					t.Fatal(err)
				}
			}
			data, err := (protojson.MarshalOptions{Indent: "  ", UseProtoNames: true}).Marshal(r)
			if err != nil {
				t.Fatal(err)
			}
			if err = os.WriteFile(filepath.Join(l.dir, label+".response.json"), data, 0600); err != nil {
				t.Fatal(err)
			}
		}
	}
}

func (l *scopedDirectDatagramLab) matched(t *testing.T, host string, peer netip.AddrPort) appservice.RuntimeEnhancementTargetOutcomeWitness {
	t.Helper()
	rows := DrainScopedEnhancementUDPOutcomes(64)
	if len(rows) != 1 {
		t.Fatalf("one actual admitted matched association, got%d", len(rows))
	}
	w := rows[0]
	native, nativeOK := w.(*ScopedEnhancementUDPOutcome)
	if !nativeOK || native.session == nil {
		t.Fatal("actual Native outcome concrete custody absent")
	}
	f := w.Facts()
	typed, ok := w.(appservice.RuntimeEnhancementTargetDatagramExchangeWitness)
	if !ok || !w.Current() || w.Lease() == nil {
		t.Fatal("private actual UDP custody unavailable")
	}
	x, matched := typed.TargetDatagramExchange()
	if !matched || f.Kind != "datagram_bidirectional" || f.Query.OriginalAdapter != "DIRECT" || f.Query.Target.Identity.Value != host || f.Query.Target.Identity.Protocol != routing.TargetUDP ||
		f.Flow != nil || f.Trial != nil || len(f.Windows) != 0 || f.ElapsedMS != 0 || !reflect.DeepEqual(f.AdapterChain, []string{"DIRECT"}) ||
		x.PeerIP != peer.Addr().String() || x.PeerPort != peer.Port() || x.SentBytes == 0 || x.ReceivedBytes == 0 || x.AttemptID != f.AttemptID || x.CandidateIdentity != f.CandidateIdentity {
		t.Fatal("real literal DIRECT peer/bytes/layer join", f, x)
	}
	if _, err := json.Marshal(w); err == nil {
		t.Fatal("private witness must not serialize")
	}
	b := w.Lease().Binding()
	if b.Scope.Rule == nil || b.Scope.Rule.OriginalAdapter != "DIRECT" || b.Scope.Rule.BindingOrdinal != f.Query.BindingOrdinal || b.Scope.Rule.RuleFingerprint != f.Query.RuleFingerprint {
		t.Fatal("different original exact rule permission")
	}
	result, err := l.learner.Ingest(t.Context(), rows)
	if err != nil || result.Accepted != 1 || result.Ignored != 0 {
		t.Fatal("real matched private outcome ingest", result, err)
	}
	health, ok := l.learner.Read(w.Lease(), f.Query, time.Now().UnixMilli())
	if !ok || len(health.Health) != 1 || health.Health[0].Health.State != routing.PathHealthHealthy || health.Health[0].Health.ConnectLatencyP50MS != 0 || health.Trial != nil || health.TransferComparison != nil {
		t.Fatal("UDP learning fabricated TCP RTT/trial", health)
	}
	// Detached actual trace never enters a public report, factory or permission.
	l.traces = append(l.traces, map[string]any{"kind": f.Kind, "attempt_id": f.AttemptID, "candidate_identity": f.CandidateIdentity, "record_id": b.RecordID, "record_sha256": b.RecordSHA256,
		"scope_sha256": b.ScopeSHA256, "binding_ordinal": f.Query.BindingOrdinal, "rule_fingerprint": f.Query.RuleFingerprint, "original_adapter": f.Query.OriginalAdapter,
		"target": f.Query.Target.Identity, "network_context_id": native.session.context.Network.OpaqueID, "owner_epoch": b.Publication.OwnerEpoch, "dns_context_id": f.Query.DNSContextID,
		"started_at_unix_ms": f.StartedAtUnixMS, "observed_at_unix_ms": f.ObservedAtUnixMS, "peer_ip": x.PeerIP, "peer_port": x.PeerPort,
		"sent_bytes": x.SentBytes, "received_bytes": x.ReceivedBytes, "adapter_chain": f.AdapterChain})
	return w
}

func runScopedDirectDatagramWhole(t *testing.T) {
	dir := os.Getenv(scopedDirectDatagramFixtureEnv)
	if dir != "" {
		if !filepath.IsAbs(dir) || filepath.Clean(dir) != dir {
			t.Fatal("clean absolute fresh export directory required")
		}
		if err := os.Mkdir(dir, 0700); err != nil {
			t.Fatal("export must be a fresh absent child directory", err)
		}
	}
	// Existing import/capture fixture requires its policy-only Review/Inner
	// groups. They are unused, never granted/selected/probed in this exporter.
	// Each business rule below is literal DIRECT and independently confirmed.
	socks := newScopedSOCKSFixture(t)
	yaml := strings.Replace(scopedSOCKSYAML(t, socks), "rules:\n  - DOMAIN,direct.example,DIRECT\n  - DOMAIN,blocked.example,REJECT\n  - MATCH,Review",
		"rules:\n  - DOMAIN,echo4.example,DIRECT\n  - DOMAIN,echo6.example,DIRECT\n  - DOMAIN,quic.example,DIRECT\n  - DOMAIN,quic-invalid.example,DIRECT\n  - MATCH,REJECT", 1)
	if !strings.Contains(yaml, "DOMAIN,echo4.example,DIRECT") {
		t.Fatal("fixture template did not match; no silent alias fallback")
	}
	f := newEnhancementGrantNativeFixtureWithYAMLStrategy(t, yaml, "RUNTIME_STRATEGY_BALANCED")
	_ = scopedMigrationBuildCatalog(t, f) // original-only catalog, never legacy hot authority
	scopedMigrationReadmit(t, &f)
	planning := scopedEnhancementDNSPlanning(t, f)
	// The child namespace has both real addresses; successful UDP6 server bind
	// below is an independent positive gate, not a user permission toggle.
	planning.Network.IPv6Available = true
	scopedMigrationIngress(t)
	for ordinal := uint32(0); ordinal < 4; ordinal++ {
		c := enhancementGrantNativeConfig(t, f.service, f.profile.ID)
		allow, deny := true, false
		request := appservice.EnhancementRuleGrantReviewRequest{ProfileID: f.profile.ID, ExpectedStateVersion: c.StateVersion,
			ExpectedConfigurationRevision: c.ConfigurationRevision, CatalogIdentitySHA256: f.catalog.Catalog.IdentitySHA256, BindingOrdinal: ordinal,
			Permissions: appservice.EnhancementGrantPermissionIntent{WithinOriginalGroup: &allow, OtherGroupNames: []string{}, DirectToProxy: &deny, ProxyToDirect: &deny, ActiveProbe: &deny, Hedge: &deny}}
		// A literal DIRECT actor is not a group. Preserve the old request as
		// an exact public negative, not a blanket error/expiry-as-PASS escape.
		rejected, err := f.service.PreviewEnhancementRuleGrant(t.Context(), request)
		if !errors.Is(err, appservice.ErrEnhancementGrantReview) || rejected.ReviewID != "" ||
			!ScopedEnhancementExecutionRegistryEmpty() || socks.httpRequests.Load() != 0 || socks.tcpConnects.Load() != 0 {
			t.Fatal("literal DIRECT cannot receive within-group authority", ordinal, err)
		}
		// Independent direction consent satisfies the existing public grant
		// contract, but grants no proxy root without a named OtherGroup. This
		// is NOT a no-DIRECT-to-proxy-permission negative-control scenario.
		request.Permissions.WithinOriginalGroup, request.Permissions.DirectToProxy = &deny, &allow
		review, err := f.service.PreviewEnhancementRuleGrant(t.Context(), request)
		if err != nil {
			t.Fatal("explicit exact literal DIRECT public review", ordinal, err)
		}
		permissions := review.Permissions
		if review.Scope.Kind != "rule" || review.Scope.Rule == nil || review.Scope.Rule.BindingOrdinal != ordinal ||
			review.Scope.Rule.OriginalAdapter != "DIRECT" || review.Scope.Rule.OriginalAdapterType != "direct" ||
			review.Scope.Rule.OriginalGroup != nil || review.OriginalGroup.Name != "" ||
			permissions.WithinOriginalGroup == nil || *permissions.WithinOriginalGroup || len(permissions.OtherGroups) != 0 ||
			permissions.DirectToProxy == nil || !*permissions.DirectToProxy || permissions.ProxyToDirect == nil || *permissions.ProxyToDirect ||
			permissions.ActiveProbe == nil || *permissions.ActiveProbe || permissions.Hedge == nil || *permissions.Hedge {
			t.Fatal("literal DIRECT review inferred group, opposite direction, probe or hedge", ordinal)
		}
		lease := scopedEnhancementIssue(t, f, review, 52000+uint64(ordinal))
		binding := lease.Binding()
		if binding.Scope.Kind != "rule" || binding.Scope.Rule == nil || binding.Scope.Rule.BindingOrdinal != ordinal ||
			binding.Scope.Rule.OriginalAdapter != "DIRECT" || binding.Scope.Rule.OriginalAdapterType != "direct" ||
			binding.Scope.Rule.OriginalGroup != nil || !reflect.DeepEqual(binding.Permissions, review.Permissions) ||
			len(binding.Roots) != 1 || binding.Roots[0].Name != "DIRECT" || binding.Roots[0].Kind != "Direct" {
			t.Fatal("committed direction consent created a proxy root or changed the exact rule", ordinal)
		}
	}
	collection, learner := scopedMigrationRefresh(t, f, planning, nil)
	if collection.Len() != 4 {
		t.Fatal("four separate exact-rule scopes required")
	}
	for _, session := range collection.private.set.sessions {
		if session == nil || session.facts.OriginalRootName != "DIRECT" || session.facts.OriginalAdapter != "DIRECT" ||
			session.facts.WithinOriginalGroup || !session.facts.DirectToProxy || session.facts.ProxyToDirect || len(session.networks) != 2 ||
			len(session.binding.Roots) != 1 || session.binding.Roots[0].Name != "DIRECT" || len(session.binding.Permissions.OtherGroups) != 0 {
			t.Fatal("prepared literal DIRECT session borrowed a policy-only group")
		}
		for _, network := range []string{"tcp", "udp"} {
			lane := session.networks[network]
			if len(lane.branches) != 1 || lane.branches[0].execution == nil || lane.branches[0].info.Direction != "direct" ||
				!lane.branches[0].info.Original || lane.original != lane.branches[0].info.Identity {
				t.Fatal("prepared original lane must contain only its actual DIRECT actor", network)
			}
		}
	}
	if socks.httpRequests.Load() != 0 || socks.tcpConnects.Load() != 0 {
		t.Fatal("review or preparation invoked a policy-only proxy")
	}
	l := &scopedDirectDatagramLab{f: f, learner: learner, dir: dir}
	for _, tc := range []struct{ host, family, address, label string }{{"echo4.example", "udp4", "198.51.100.10:0", "ipv4"}, {"echo6.example", "udp6", "[2001:db8::10]:0", "ipv6"}} {
		server, err := net.ListenPacket(tc.family, tc.address)
		if err != nil {
			t.Fatal("real namespace origin", err)
		}
		defer server.Close()
		peer := server.LocalAddr().(*net.UDPAddr).AddrPort()
		front := datagramIngress(t, tc.host, peer) // packet-only helper; does not mint authority
		served := make(chan string, 3)
		go func() {
			for i := 0; i < 3; i++ {
				data := make([]byte, 512)
				n, from, err := server.ReadFrom(data)
				if err != nil {
					served <- "error"
					return
				}
				served <- string(data[:n])
				_, _ = server.WriteTo(data[:n], from)
			}
		}()
		var original appservice.RuntimeEnhancementTargetOutcomeWitness
		for i, phase := range []string{"cold", "warm"} {
			client, err := net.Dial("udp4", front.LocalAddr().String())
			if err != nil {
				t.Fatal(err)
			}
			defer client.Close()
			payload := []byte(tc.host + ":" + phase)
			exchange := func() {
				_ = client.SetDeadline(time.Now().Add(3 * time.Second))
				if _, err := client.Write(payload); err != nil {
					t.Fatal(err)
				}
				data := make([]byte, 512)
				n, err := client.Read(data)
				if err != nil || !bytes.Equal(data[:n], payload) || <-served != string(payload) {
					t.Fatal("actual echo payload/source", err)
				}
			}
			exchange()
			w := l.matched(t, tc.host, peer)
			if x, _ := w.(appservice.RuntimeEnhancementTargetDatagramExchangeWitness).TargetDatagramExchange(); x.SentBytes != uint64(len(payload)) || x.ReceivedBytes != uint64(len(payload)) {
				t.Fatal("exact real one-packet byte sizes", x)
			}
			if i == 0 {
				original = w
			} else if w.Facts().AttemptID == original.Facts().AttemptID || w.Lease().Binding().RecordID != original.Lease().Binding().RecordID {
				t.Fatal("warm must be a fresh association under the same original rule consent")
			}
			page := l.read(t, tc.label+"-"+phase, w.Facts().Query.Target.Identity)
			var successes uint32
			for _, p := range page.Entries[0].Paths {
				if p.Level == "bidirectional" {
					successes += p.Summary.SuccessCount
				}
			}
			if successes != uint32(i+1) {
				t.Fatal("original real sample count", successes)
			}
			if i == 0 {
				exchange() // same actual source/target/association, no second learning fact
				if len(DrainScopedEnhancementUDPOutcomes(64)) != 0 {
					t.Fatal("held association duplicated a matched fact")
				}
				result, err := learner.Ingest(t.Context(), []appservice.RuntimeEnhancementTargetOutcomeWitness{w})
				if err != nil || result.Accepted != 0 || result.Ignored != 1 {
					t.Fatal("exact private replay refilled sample", result, err)
				}
				after := l.read(t, tc.label+"-held-replay-read", w.Facts().Query.Target.Identity)
				if after.CacheRevision != page.CacheRevision || after.SnapshotId == page.SnapshotId || after.ReadRevision == page.ReadRevision {
					t.Fatal("read replay changed CAS or reused frozen page")
				}
			}
		}
	}
	runScopedDirectQUIC(t, l)
	if socks.httpRequests.Load() != 0 || socks.tcpConnects.Load() != 0 {
		t.Fatal("literal DIRECT traffic borrowed proxy fixture")
	}
	if dir != "" {
		data, err := json.MarshalIndent(map[string]any{"actual_matched_datagrams": l.traces, "schema_fingerprint": pb.SchemaFingerprint, "scope": "isolated actual literal DIRECT UDP4/6 and HTTP3; diagnostic trace not authority; no Android/remote-network claim"}, "", "  ")
		if err != nil {
			t.Fatal(err)
		}
		if err = os.WriteFile(filepath.Join(dir, "actual-datagram-trace.json"), data, 0600); err != nil {
			t.Fatal(err)
		}
	}
}

func runScopedDirectQUIC(t *testing.T, l *scopedDirectDatagramLab) {
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	template := &x509.Certificate{SerialNumber: big.NewInt(1), Subject: pkix.Name{CommonName: "quic.example"}, DNSNames: []string{"quic.example"}, NotBefore: time.Now().Add(-time.Minute), NotAfter: time.Now().Add(time.Hour), KeyUsage: x509.KeyUsageDigitalSignature, ExtKeyUsage: []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth}, BasicConstraintsValid: true}
	der, err := x509.CreateCertificate(rand.Reader, template, template, &key.PublicKey, key)
	if err != nil {
		t.Fatal(err)
	}
	cert, err := x509.ParseCertificate(der)
	if err != nil {
		t.Fatal(err)
	}
	roots := x509.NewCertPool()
	roots.AddCert(cert)
	pc, err := net.ListenPacket("udp4", "198.51.100.10:0")
	if err != nil {
		t.Fatal(err)
	}
	peer := pc.LocalAddr().(*net.UDPAddr).AddrPort()
	body := bytes.Repeat([]byte("actual literal DIRECT authenticated held HTTP3 body\n"), 8192)
	started, resume := make(chan struct{}), make(chan struct{})
	var once sync.Once
	release := func() { once.Do(func() { close(resume) }) }
	t.Cleanup(release)
	var requests atomic.Int32
	ids := make(chan string, 2)
	server := &http3.Server{TLSConfig: &tls.Config{Certificates: []tls.Certificate{{Certificate: [][]byte{der}, PrivateKey: key}}, MinVersion: tls.VersionTLS13}, Handler: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		requests.Add(1)
		if r.ProtoMajor != 3 || r.TLS == nil || r.TLS.ServerName != "quic.example" || r.URL.Path != "/complete" || r.Method != http.MethodGet || r.Header.Get("Authorization") != "" || r.Header.Get("Cookie") != "" {
			t.Error("real HTTP3 identity")
		}
		id := r.Header.Get("X-Lab-Request")
		ids <- id
		w.Header().Set("X-Lab-Request", id)
		w.Header().Set("Content-Length", fmt.Sprint(len(body)))
		_, _ = w.Write(body[:4096])
		w.(http.Flusher).Flush()
		if id == "direct-held" {
			close(started)
			<-resume
		}
		_, _ = w.Write(body[4096:])
	})}
	done := make(chan error, 1)
	go func() { done <- server.Serve(pc) }()
	t.Cleanup(func() { release(); _ = server.Close(); _ = pc.Close(); <-done })
	front := datagramIngress(t, "quic.example", peer)
	transport := &http3.Transport{TLSClientConfig: &tls.Config{RootCAs: roots, MinVersion: tls.VersionTLS13}, Dial: func(ctx context.Context, _ string, cfg *tls.Config, qcfg *quic.Config) (*quic.Conn, error) {
		qcfg.KeepAlivePeriod = time.Second
		return quic.DialAddr(ctx, front.LocalAddr().String(), cfg, qcfg)
	}}
	t.Cleanup(func() { _ = transport.Close() })
	client := &http.Client{Transport: transport, Timeout: 45 * time.Second}
	get := func(id string) *http.Response {
		q, err := http.NewRequest(http.MethodGet, "https://quic.example/complete", nil)
		if err != nil {
			t.Fatal(err)
		}
		q.Header.Set("X-Lab-Request", id)
		r, err := client.Do(q)
		if err != nil {
			t.Fatal(err)
		}
		if r.StatusCode != http.StatusOK || r.ProtoMajor != 3 || r.TLS == nil || !r.TLS.HandshakeComplete || len(r.TLS.VerifiedChains) == 0 || r.TLS.ServerName != "quic.example" || r.Header.Get("X-Lab-Request") != id || <-ids != id {
			t.Fatal("actual TLS/HTTP3 verification")
		}
		return r
	}
	first := get("direct-cold")
	got, err := io.ReadAll(io.LimitReader(first.Body, int64(len(body)+1)))
	_ = first.Body.Close()
	if err != nil || !bytes.Equal(got, body) {
		t.Fatal("original authenticated full body", err)
	}
	w := l.matched(t, "quic.example", peer)
	before := l.read(t, "quic-complete", w.Facts().Query.Target.Identity)
	lease := w.Lease()
	deadline := lease.Binding().ValidUntilUnixMS
	held := get("direct-held")
	defer held.Body.Close()
	<-started
	prefix := make([]byte, 4096)
	if _, err := io.ReadFull(held.Body, prefix); err != nil || !bytes.Equal(prefix, body[:4096]) {
		t.Fatal("real held prefix", err)
	}
	if len(DrainScopedEnhancementUDPOutcomes(64)) != 0 {
		t.Fatal("held HTTP3 produced a new association/sample")
	}
	repeated := l.read(t, "quic-held-same-association", w.Facts().Query.Target.Identity)
	if repeated.CacheRevision != before.CacheRevision {
		t.Fatal("held socket refilled learning")
	}
	badFront := datagramIngress(t, "quic-invalid.example", peer)
	badTransport := &http3.Transport{TLSClientConfig: &tls.Config{RootCAs: roots, MinVersion: tls.VersionTLS13}, Dial: func(ctx context.Context, _ string, cfg *tls.Config, qcfg *quic.Config) (*quic.Conn, error) {
		return quic.DialAddr(ctx, badFront.LocalAddr().String(), cfg, qcfg)
	}}
	t.Cleanup(func() { _ = badTransport.Close() })
	badClient := &http.Client{Transport: badTransport, Timeout: 5 * time.Second}
	badResponse, badErr := badClient.Get("https://quic-invalid.example/complete")
	if badResponse != nil {
		_ = badResponse.Body.Close()
	}
	if badErr == nil || !strings.Contains(badErr.Error(), "certificate") || !strings.Contains(badErr.Error(), "quic-invalid.example") || requests.Load() != 2 {
		t.Fatal("actual reachable wrong-name TLS negative", badErr, requests.Load())
	}
	badWitness := l.matched(t, "quic-invalid.example", peer)
	l.read(t, "quic-certificate-mismatch", badWitness.Facts().Query.Target.Identity)
	// Actual public revoke: original held transport remains, no new grant/renewal.
	scopedUDPActualRevoke(t, l.f, lease)
	if deadline != lease.Binding().ValidUntilUnixMS {
		t.Fatal("original deadline changed")
	}
	wait := time.Until(time.UnixMilli(deadline + 150))
	if wait <= 0 || wait > 31*time.Second {
		t.Fatal("original finite lifetime not real", wait)
	}
	timer := time.NewTimer(wait)
	<-timer.C
	if lease.Current() {
		t.Fatal("original authority revived")
	}
	if _, current := l.learner.Read(lease, w.Facts().Query, time.Now().UnixMilli()); current {
		t.Fatal("revoked and expired lease can still read execution health")
	}
	release()
	rest, err := io.ReadAll(io.LimitReader(held.Body, int64(len(body))))
	complete := append(prefix, rest...)
	if err != nil || len(complete) != len(body) || sha256.Sum256(complete) != sha256.Sum256(body) || requests.Load() != 2 || len(ids) != 0 {
		t.Fatal("held actual body interrupted/replayed", err)
	}
	if len(DrainScopedEnhancementUDPOutcomes(64)) != 0 {
		t.Fatal("revoked/expired association renewed learning")
	}
	l.readDiagnosticAfterLease(t, w.Facts().Query.Target.Identity, before.Entries[0])
	if l.dir != "" {
		proof := map[string]any{"server_request_count": requests.Load(), "body_bytes": len(body), "original_body_sha256": fmt.Sprintf("%x", sha256.Sum256(got)), "held_body_sha256": fmt.Sprintf("%x", sha256.Sum256(complete)), "certificate_sha256": fmt.Sprintf("%x", sha256.Sum256(der)), "verified_tls": true, "protocol": "HTTP/3", "wrong_name_failed_before_http": badErr != nil, "original_deadline_unix_ms": deadline, "held_survived_public_revoke_and_original_expiry": true, "core_evidence_level": "bidirectional UDP only", "scope": "actual isolated literal DIRECT host; not JNI/device/public internet"}
		data, err := json.MarshalIndent(proof, "", "  ")
		if err != nil {
			t.Fatal(err)
		}
		if err = os.WriteFile(filepath.Join(l.dir, "quic-proof.json"), data, 0600); err != nil {
			t.Fatal(err)
		}
	}
}
