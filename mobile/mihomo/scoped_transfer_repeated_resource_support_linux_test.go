//go:build linux && netpilot_transfer_lab

package mihomo

import (
	"bufio"
	"bytes"
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/sha256"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/json"
	"fmt"
	"io"
	"math/big"
	"net"
	"net/http"
	"net/netip"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/metacubex/mihomo/common/ruleauthority"
	"github.com/metacubex/mihomo/component/resolver"
	nativeconfig "github.com/metacubex/mihomo/config"
	C "github.com/metacubex/mihomo/constant"
	nativeDNS "github.com/metacubex/mihomo/dns"
	"github.com/metacubex/mihomo/tunnel"
	D "github.com/miekg/dns"
	"github.com/seanbao/netpilot/internal/appservice"
	pb "github.com/seanbao/netpilot/internal/contract/gen/netpilot/v1"
	"github.com/seanbao/netpilot/internal/controlv1"
	"github.com/seanbao/netpilot/internal/model"
	"google.golang.org/protobuf/encoding/protojson"
	"google.golang.org/protobuf/proto"
)

type scopedRepeatedReceipt struct {
	ID, Host, Path, Origin, SHA256 string
	Bytes                          int
	ElapsedMS                      int64
	TLSVersion                     uint16
}

type scopedRepeatedResourceLab struct {
	f                   enhancementGrantNativeFixture
	planning            ScopedEnhancementPlanningContext
	collection          *ScopedEnhancementExecutionCollection
	learner             *appservice.RuntimeEnhancementTargetLearner
	query               appservice.RuntimeEnhancementTargetQuery
	original, fast, dir string
	ruleOrdinal         uint32
	observedHost        string
	alternateAddress    string
	policy              *model.RoutingPolicyBundle
	grants              appservice.EnhancementGrantReadResult
	source              ruleauthority.Token
	roots               *x509.CertPool
	body                []byte
	phase               atomic.Uint32
	held                chan struct{}
	heldOnce            sync.Once
	mu                  sync.Mutex
	server, client      []scopedRepeatedReceipt
	ready               chan scopedRepeatedReceipt
	traces              []map[string]any
	captures            []appservice.RuntimeEnhancementExecutionCollectionBinding
	trial               *appservice.RuntimeEnhancementTransferTrial
	originalTrial       appservice.RuntimeEnhancementTransferTrialMetadata
	initial             *pb.RuntimeEnhancementTargetTransferEvidence
	readings            map[string]*pb.RuntimeEnhancementTargetTransferEvidence
	metadataByID        map[string]*C.Metadata
}

func scopedRepeatedNumber(n int) string { return fmt.Sprint(n) }

func newScopedRepeatedResourceLab(t *testing.T, direction string) *scopedRepeatedResourceLab {
	t.Helper()
	return newScopedRepeatedResourceLabWithRules(t, direction, "  - DOMAIN,download.example,%s\n  - DOMAIN,proxy-only.example,Review\n  - MATCH,REJECT\n", 0)
}

func newScopedRepeatedResourceLabWithRules(t *testing.T, direction, rules string, ruleOrdinal uint32) *scopedRepeatedResourceLab {
	return newScopedRepeatedResourceLabWithSource(t, direction, rules, ruleOrdinal, "")
}
func newScopedRepeatedResourceLabWithSource(t *testing.T, direction, rules string, ruleOrdinal uint32, source string) *scopedRepeatedResourceLab {
	t.Helper()
	if direction != "proxy_to_direct" && direction != "direct_to_proxy" {
		t.Fatal("unknown repeated-resource direction")
	}
	interfaces, err := net.Interfaces()
	if err != nil || len(interfaces) != 1 || interfaces[0].Name != "lo" {
		t.Fatal("closed namespace must expose only loopback", interfaces, err)
	}
	l := &scopedRepeatedResourceLab{ruleOrdinal: ruleOrdinal, observedHost: "download.example", original: "Review", fast: "DIRECT", held: make(chan struct{}), ready: make(chan scopedRepeatedReceipt, 32),
		body: bytes.Repeat([]byte("actual measured download content\n"), 32768), readings: map[string]*pb.RuntimeEnhancementTargetTransferEvidence{}, metadataByID: map[string]*C.Metadata{}}
	if direction == "direct_to_proxy" {
		l.original, l.fast = "DIRECT", "Review"
	}
	if base := os.Getenv("NETPILOT_SCOPED_REPEATED_RESOURCE_DIR"); base != "" {
		l.dir = filepath.Join(base, direction)
		if err := os.Mkdir(l.dir, 0700); err != nil {
			t.Fatal("whole exporter requires fresh direction directory", err)
		}
	}
	t.Cleanup(func() { l.heldOnce.Do(func() { close(l.held) }) })
	l.startPeers(t)
	catalogReadFixture(t, 0)
	isolateTemporaryTargetNativeFence(t)
	drainScopedTCPQueueForTest()
	svc := appservice.New()
	t.Cleanup(func() { _ = svc.Close() })
	yaml := fmt.Sprintf(`mode: rule
dns:
  enable: true
  ipv6: false
  nameserver: [udp://198.51.100.53:53]
  default-nameserver: [198.51.100.53]
proxies:
  - {name: local-proxy, type: http, server: 198.51.100.20, port: 3128}
proxy-groups:
  - {name: Inner, type: select, proxies: [local-proxy]}
  - {name: Review, type: select, proxies: [Inner]}
rules:
%s`, fmt.Sprintf(rules, l.original))
	if source != "" {
		yaml = source
	}
	// Use the existing production new-Profile content/initial-policy import,
	// only for bootstrap. No legacy observation or routing pipeline is used.
	bootstrap := &measuredTransferLab{svc: svc}
	l.policy, _, _ = e4ePrepareBuiltin(t, bootstrap, yaml)
	parsed, err := nativeconfig.Parse([]byte(bootstrap.artifact.ConfigYAML))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		for _, proxy := range parsed.Proxies {
			_ = proxy.Close()
		}
	})
	tunnel.UpdateProxies(parsed.Proxies, parsed.Providers)
	tunnel.UpdateRules(parsed.Rules, parsed.SubRules, parsed.RuleProviders)
	dns := nativeDNS.NewResolver(nativeDNS.Config{Main: parsed.DNS.NameServer, Default: parsed.DNS.DefaultNameserver})
	oldResolver, oldDirect := resolver.DefaultResolver, resolver.DirectHostResolver
	resolver.DefaultResolver, resolver.DirectHostResolver = dns.Resolver, dns.Resolver
	t.Cleanup(func() {
		dns.ResetConnection()
		resolver.DefaultResolver, resolver.DirectHostResolver = oldResolver, oldDirect
	})
	operations.Lock()
	noteDNSLoadedArtifact(bootstrap.artifact.ConfigYAML)
	operations.Unlock()
	owner := "rm1:" + strings.Repeat("b", 32) + ":1"
	if _, err := BindRouteAuthorityOwnerJSON(owner, "sha256:"+bootstrap.artifact.ConfigHash); err != nil {
		t.Fatal(err)
	}
	c := enhancementGrantNativeConfig(t, svc, bootstrap.profile)
	admitted, err := svc.AdmitRuntimeRouteCatalog(t.Context(), appservice.RuntimeCatalogAdmissionRequest{ProfileID: bootstrap.profile,
		ExpectedStateVersion: c.StateVersion, ExpectedConfigurationRevision: c.ConfigurationRevision, ExpectedOwnerEpoch: owner,
		ExpectedArtifactSHA256: "sha256:" + bootstrap.artifact.ConfigHash, NowUnixMS: time.Now().UnixMilli()}, scopedMigrationReader())
	if err != nil {
		t.Fatal("actual original catalog admission", err)
	}
	l.f = enhancementGrantNativeFixture{service: svc, profile: c.Profile, catalog: admitted}
	l.planning = scopedEnhancementDNSPlanning(t, l.f)
	scopedMigrationIngress(t)
	l.source = ruleauthority.Read()
	return l
}

func (l *scopedRepeatedResourceLab) startPeers(t *testing.T) {
	t.Helper()
	packet, err := net.ListenPacket("udp4", "198.51.100.53:53")
	if err != nil {
		t.Fatal(err)
	}
	dns := &D.Server{PacketConn: packet, Handler: D.HandlerFunc(func(w D.ResponseWriter, q *D.Msg) {
		r := new(D.Msg)
		r.SetReply(q)
		for _, question := range q.Question {
			if question.Qtype == D.TypeA {
				r.Answer = append(r.Answer, &D.A{Hdr: D.RR_Header{Name: question.Name, Rrtype: D.TypeA, Class: D.ClassINET, Ttl: 60}, A: net.ParseIP("198.51.100.10")})
			}
		}
		_ = w.WriteMsg(r)
	})}
	go func() { _ = dns.ActivateAndServe() }()
	t.Cleanup(func() { _ = dns.Shutdown() })
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	certificate := &x509.Certificate{SerialNumber: big.NewInt(1), Subject: pkix.Name{CommonName: "NetPilot actual scoped recurring resources"},
		DNSNames: []string{"download.example", "proxy-only.example", "another.example"}, NotBefore: time.Now().Add(-time.Hour), NotAfter: time.Now().Add(time.Hour),
		KeyUsage: x509.KeyUsageDigitalSignature, ExtKeyUsage: []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth}, BasicConstraintsValid: true}
	der, err := x509.CreateCertificate(rand.Reader, certificate, certificate, &key.PublicKey, key)
	if err != nil {
		t.Fatal(err)
	}
	cert, err := x509.ParseCertificate(der)
	if err != nil {
		t.Fatal(err)
	}
	l.roots = x509.NewCertPool()
	l.roots.AddCert(cert)
	if l.dir != "" {
		if err := os.WriteFile(filepath.Join(l.dir, "actual-server-certificate.der"), der, 0600); err != nil {
			t.Fatal(err)
		}
	}
	listener, err := tls.Listen("tcp4", "198.51.100.10:443", &tls.Config{Certificates: []tls.Certificate{{Certificate: [][]byte{der}, PrivateKey: key}}, MinVersion: tls.VersionTLS12})
	if err != nil {
		t.Fatal(err)
	}
	server := &http.Server{Handler: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		host := strings.Split(r.Host, ":")[0]
		path := "DIRECT"
		if strings.HasPrefix(r.RemoteAddr, "198.51.100.20:") {
			path = "Review"
		}
		id, body := r.Header.Get("X-Lab-Request"), l.body
		if host == "proxy-only.example" || host == "another.example" {
			if path != "Review" {
				http.Error(w, "proxy required", http.StatusForbidden)
				return
			}
			body = []byte("proxy-only target content")
		}
		held := r.URL.Path == "/held"
		if held {
			body = []byte("held original connection content")
		}
		origin := r.Context().Value(http.LocalAddrContextKey).(net.Addr).String()
		w.Header().Set("Content-Length", fmt.Sprint(len(body)))
		w.Header().Set("X-Lab-Path", path)
		w.Header().Set("X-Lab-Origin", origin)
		start, delay := time.Now(), 62500*time.Microsecond
		if path != l.fast {
			delay *= 2
		}
		if phase := l.phase.Load(); phase != 0 {
			delay = 62500 * time.Microsecond
			if path == l.fast {
				delay *= 4
			} else if phase >= 2 {
				delay *= 8
			} else {
				delay *= 2
			}
		}
		if held {
			if _, err := w.Write(body[:1]); err != nil {
				return
			}
			w.(http.Flusher).Flush()
			select {
			case <-l.held:
			case <-r.Context().Done():
				return
			}
			if _, err := w.Write(body[1:]); err != nil {
				return
			}
		} else {
			for offset := 0; offset < len(body); offset += 16384 {
				if offset != 0 && host != "proxy-only.example" {
					time.Sleep(delay)
				}
				end := min(offset+16384, len(body))
				if _, err := w.Write(body[offset:end]); err != nil {
					return
				}
				w.(http.Flusher).Flush()
			}
		}
		receipt := scopedRepeatedReceipt{ID: id, Host: host, Path: path, Origin: origin, SHA256: fmt.Sprintf("%x", sha256.Sum256(body)), Bytes: len(body), ElapsedMS: time.Since(start).Milliseconds(), TLSVersion: r.TLS.Version}
		if l.dir != "" {
			if err := os.WriteFile(filepath.Join(l.dir, id+".actual-server-body"), body, 0600); err != nil {
				t.Error("retain full served resource", id, err)
			}
		}
		l.mu.Lock()
		l.server = append(l.server, receipt)
		l.mu.Unlock()
		l.ready <- receipt
	})}
	go func() { _ = server.Serve(listener) }()
	t.Cleanup(func() { _ = server.Close() })
	proxyListener, err := net.Listen("tcp4", "198.51.100.20:3128")
	if err != nil {
		t.Fatal(err)
	}
	proxy := &http.Server{Handler: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodConnect || r.Host != "download.example:443" && r.Host != "proxy-only.example:443" && r.Host != "another.example:443" && r.Host != "198.51.100.10:443" {
			http.Error(w, "unexpected CONNECT authority", http.StatusForbidden)
			return
		}
		dialer := net.Dialer{LocalAddr: &net.TCPAddr{IP: net.ParseIP("198.51.100.20")}, Timeout: time.Second}
		upstream, err := dialer.Dial("tcp4", "198.51.100.10:443")
		if err != nil {
			http.Error(w, "unavailable", http.StatusBadGateway)
			return
		}
		defer upstream.Close()
		client, rw, err := w.(http.Hijacker).Hijack()
		if err != nil {
			return
		}
		defer client.Close()
		_ = client.SetDeadline(time.Now().Add(6 * time.Minute))
		_ = upstream.SetDeadline(time.Now().Add(6 * time.Minute))
		_, _ = rw.WriteString("HTTP/1.1 200 Connection Established\r\n\r\n")
		_ = rw.Flush()
		done := make(chan struct{})
		go func() { _, _ = io.Copy(upstream, rw); _ = upstream.Close(); close(done) }()
		_, _ = io.Copy(client, upstream)
		_ = client.Close()
		<-done
	})}
	go func() { _ = proxy.Serve(proxyListener) }()
	t.Cleanup(func() { _ = proxy.Close() })
}

func (l *scopedRepeatedResourceLab) envelope(execute *pb.ExecuteRequest, label string) *pb.RequestEnvelope {
	v, fingerprint, id, deadline := pb.ProtocolVersion, pb.SchemaFingerprint, "scoped-repeated-"+label, time.Now().Add(time.Minute).UnixMilli()
	return &pb.RequestEnvelope{ProtocolVersion: &v, SchemaFingerprint: &fingerprint, RequestId: &id, DeadlineUnixMs: &deadline,
		Request: &pb.RequestEnvelope_Execute{Execute: execute}}
}

func (l *scopedRepeatedResourceLab) execute(t *testing.T, request *pb.RequestEnvelope, label string) *pb.ResponseEnvelope {
	t.Helper()
	input, err := proto.Marshal(request)
	if err != nil {
		t.Fatal(err)
	}
	output := controlv1.NewExecutor(l.f.service).Execute(t.Context(), input)
	response := new(pb.ResponseEnvelope)
	if err := proto.Unmarshal(output, response); err != nil {
		t.Fatal("actual whole typed response", label, err)
	}
	if l.dir != "" {
		for suffix, data := range map[string][]byte{"request.pb": input, "response.pb": output} {
			if err := os.WriteFile(filepath.Join(l.dir, label+"."+suffix), data, 0600); err != nil {
				t.Fatal(err)
			}
		}
		data, err := protojson.MarshalOptions{UseProtoNames: true, Indent: "  "}.Marshal(response)
		if err != nil || os.WriteFile(filepath.Join(l.dir, label+".response.json"), data, 0600) != nil {
			t.Fatal("retain actual whole JSON", err)
		}
	}
	if response.GetError() != nil {
		t.Fatal("actual public typed operation", label, response.GetError())
	}
	return response
}

func (l *scopedRepeatedResourceLab) authorize(t *testing.T, direction string) {
	l.authorizeWithBackup(t, direction, "Review")
}
func (l *scopedRepeatedResourceLab) authorizeWithBackup(t *testing.T, direction, backup string) {
	t.Helper()
	c := enhancementGrantNativeConfig(t, l.f.service, l.f.profile.ID)
	p := &pb.EnhancementGrantPermissionIntent{WithinOriginalGroup: proto.Bool(false), DirectToProxy: proto.Bool(false), ProxyToDirect: proto.Bool(true), ActiveProbe: proto.Bool(false), Hedge: proto.Bool(false)}
	if direction == "direct_to_proxy" {
		p.DirectToProxy, p.ProxyToDirect, p.OtherGroupNames = proto.Bool(true), proto.Bool(false), []string{backup}
	}
	preview := &pb.PreviewEnhancementGrantRequest{ProfileId: l.f.profile.ID, ExpectedStateVersion: &pb.StateVersion{Lineage: c.StateVersion.Lineage, Generation: c.StateVersion.Generation},
		ExpectedConfigurationRevision: c.ConfigurationRevision, CatalogIdentitySha256: l.f.catalog.Catalog.IdentitySHA256, Permissions: p,
		Scope: &pb.PreviewEnhancementGrantRequest_Rule{Rule: &pb.EnhancementGrantRuleReference{BindingOrdinal: proto.Uint32(l.ruleOrdinal)}}}
	review := l.execute(t, l.envelope(&pb.ExecuteRequest{Operation: &pb.ExecuteRequest_PreviewEnhancementGrant{PreviewEnhancementGrant: preview}}, "public-independent-rule-preview"), "public-independent-rule-preview").GetExecute().GetPreviewEnhancementGrant().GetReview()
	if review == nil {
		t.Fatal("actual independent direction preview missing")
	}
	confirm := &pb.ConfirmEnhancementGrantRequest{ProfileId: l.f.profile.ID, ReviewId: review.ReviewId, ReviewSha256: review.ReviewSha256,
		ExpectedCollectionRevision: review.CollectionRevision, ExpectedSlotRevision: review.SlotRevision}
	canonical, err := controlv1.CanonicalMutationPayload(confirm)
	if err != nil {
		t.Fatal(err)
	}
	request := l.envelope(&pb.ExecuteRequest{Operation: &pb.ExecuteRequest_ConfirmEnhancementGrant{ConfirmEnhancementGrant: confirm}}, "public-independent-rule-confirm")
	created, expires := time.Now().Add(-time.Minute).UnixMilli(), time.Now().Add(time.Hour).UnixMilli()
	request.MutationRef = &pb.MutationRef{LogicalId: fmt.Sprintf("m1:%d:%d:%032x", created, expires, 973001), Operation: pb.Operation_OPERATION_CONFIRM_ENHANCEMENT_GRANT,
		PayloadFingerprint: fmt.Sprintf("sha256:%x", sha256.Sum256(canonical)), CreatedUnixMs: created, ExpiresUnixMs: expires}
	result := l.execute(t, request, "public-independent-rule-confirm").GetExecute().GetConfirmEnhancementGrant().GetResult()
	if result == nil || result.RecordId == "" || result.CollectionEpoch == 0 {
		t.Fatal("actual scoped public Confirm receipt missing")
	}
	l.grants, err = l.f.service.ReadEnhancementGrants(t.Context(), l.f.profile.ID)
	if err != nil || len(l.grants.Slots) != 1 || l.grants.Slots[0].Record.Scope.Kind != "rule" {
		t.Fatal("independent exact-rule permission missing", err)
	}
	l.collection, l.learner = scopedMigrationRefresh(t, l.f, l.planning, nil)
	l.captures = append(l.captures, l.collection.private.core.Binding())
}

// Actual source expiry alone triggers a new production control capture. This
// never modifies the old capture/lease, original grant, DNS source, native
// publication, trial pointer/metadata or owner-owned quota registry.
func (l *scopedRepeatedResourceLab) ensureSource(t *testing.T) {
	t.Helper()
	l.ensureSourceThrough(t, time.Now())
}

// The measured download fixture has no controller timer. Before admitting
// a new resource it can request the same renewal lead as the controller.
// Natural expiry fixtures still wait for their original deadline.
func (l *scopedRepeatedResourceLab) ensureSourceForDownload(t *testing.T) {
	t.Helper()
	// Match scopedLeaseRenewalLead in the mobile controller.
	l.ensureSourceThrough(t, time.Now().Add(ScopedSetupWindow+2*time.Second))
}

func (l *scopedRepeatedResourceLab) ensureSourceThrough(t *testing.T, through time.Time) {
	t.Helper()
	if through.UnixMilli() < l.collection.ValidUntilUnixMS() {
		return
	}
	old := l.collection.private.core.Binding()
	if time.Now().UnixMilli() < old.ValidUntilUnixMS {
		// A normal catalog read reuses its current inspection until expiry.
		// Mirror the controller's explicit metadata refresh for a live lease.
		ref, err := l.collection.ReadContextForRenewal(t.Context())
		if err != nil || ref.CatalogCaptureID != old.CatalogCaptureID || ref.Publication != old.Publication {
			t.Fatal("download renewal lost its current source", err)
		}
		if ref.RefreshRequired {
			if err := l.f.service.RefreshRuntimeScopedExecutionMetadata(t.Context(), l.f.profile.ID, ref.CatalogCaptureID, ref.Publication); err != nil {
				t.Fatal("refresh download source", err)
			}
		}
	}
	l.collection, l.learner = scopedMigrationRefresh(t, l.f, l.planning, l.collection)
	fresh := l.collection.private.core.Binding()
	if fresh.CaptureID == old.CaptureID || fresh.CatalogCaptureID != old.CatalogCaptureID || fresh.Publication != old.Publication || fresh.CollectionRevision != old.CollectionRevision ||
		fresh.CatalogIdentitySHA256 != old.CatalogIdentitySHA256 || fresh.ValidUntilUnixMS-fresh.IssuedAtUnixMS != 30_000 || !ruleauthority.Current(l.source) || ruleauthority.Read() != l.source {
		t.Fatal("real short-source recapture changed grant/native epoch or original lifetime", old, fresh)
	}
	l.captures = append(l.captures, fresh)
	l.checkPermission(t)
	t.Logf("real production recapture old_capture=%s old_until=%d fresh_capture=%s fresh_issued=%d fresh_until=%d same_publication=%+v", old.CaptureID, old.ValidUntilUnixMS, fresh.CaptureID, fresh.IssuedAtUnixMS, fresh.ValidUntilUnixMS, fresh.Publication)
}

func (l *scopedRepeatedResourceLab) checkPermission(t *testing.T) {
	t.Helper()
	now, err := l.f.service.ReadEnhancementGrants(t.Context(), l.f.profile.ID)
	if err != nil || now.CollectionRevision != l.grants.CollectionRevision || now.ConfigurationRevision != l.grants.ConfigurationRevision || !reflect.DeepEqual(now.Slots, l.grants.Slots) || !reflect.DeepEqual(now.SlotRevisions, l.grants.SlotRevisions) {
		t.Fatal("comparison or source recapture rewrote/renewed confirmed permission", err)
	}
	c := enhancementGrantNativeConfig(t, l.f.service, l.f.profile.ID)
	if !reflect.DeepEqual(c.RoutingPolicy, l.policy) {
		t.Fatal("recurring resources changed actual default preset")
	}
	if l.trial != nil && l.trial.Metadata() != l.originalTrial {
		t.Fatal("source recapture renewed original finite trial metadata")
	}
}

func (l *scopedRepeatedResourceLab) pump(t *testing.T, allowExpiredHeld bool) {
	t.Helper()
	rows := DrainScopedEnhancementTCPOutcomes(64)
	for _, row := range rows {
		f := row.Facts()
		private := row.(*ScopedEnhancementTCPOutcome)
		trace := map[string]any{"kind": f.Kind, "attempt_id": f.AttemptID, "candidate_identity": f.CandidateIdentity, "started_unix_ns": f.StartedUnixNS,
			"observed_unix_ns": f.ObservedUnixNS, "windows": f.Windows, "selection": f.Selection, "adapter_chain": f.AdapterChain, "requested_address": f.RequestedAddress,
			"upload_bytes": f.UploadBytes, "download_bytes": f.DownloadBytes, "target": f.Query.Target, "rule_fingerprint": f.Query.RuleFingerprint,
			"binding_ordinal": f.Query.BindingOrdinal, "lease_binding": row.Lease().Binding(), "source_current": row.Current(), "native_current": private.native.Current(),
			"native_observation_current": private.session.observationNativeCurrent(), "original_source_deadline": private.session.deadline.UnixMilli(),
			"actual_core_flow_admitted": f.Flow != nil, "actual_native_flow_retained": private.native.EstablishedFlow() != nil}
		if f.Flow != nil {
			nativeFlow := private.native.EstablishedFlow()
			if nativeFlow == nil {
				t.Fatal("actual Core flow lost its original physical native flow", f.AttemptID)
			}
			opened := nativeFlow.Facts()
			if opened.Kind != "transport_opened" || opened.AttemptID != f.AttemptID || opened.CandidateIdentity != f.CandidateIdentity ||
				opened.StartedUnixNS != f.StartedUnixNS || !reflect.DeepEqual(opened.AdapterChain, f.AdapterChain) || opened.RequestedAddress != f.RequestedAddress ||
				!reflect.DeepEqual(scopedEnhancementSelectionFacts(opened.Selection), f.Selection) {
				t.Fatal("original admitted physical flow/attempt/selection was replaced", f.Kind, opened, f)
			}
			trace["actual_core_flow_identity"], trace["actual_native_flow_identity"] = fmt.Sprintf("%p", f.Flow), fmt.Sprintf("%p", nativeFlow)
			trace["actual_original_admission"] = map[string]any{"attempt_id": opened.AttemptID, "candidate_identity": opened.CandidateIdentity,
				"started_unix_ns": opened.StartedUnixNS, "resolution": opened.Resolution, "selection": opened.Selection, "adapter_chain": opened.AdapterChain, "requested_address": opened.RequestedAddress}
		}
		l.traces = append(l.traces, trace)
		if f.Query.Target.Identity.Value != l.observedHost || f.Query.OriginalAdapter != l.original || f.Query.BindingOrdinal != l.ruleOrdinal || f.RequestedAddress != "" && f.RequestedAddress != "198.51.100.10" && f.RequestedAddress != l.alternateAddress {
			t.Fatal("actual private resource identity changed", f.Kind, f.Query)
		}
		l.query = f.Query
		deadline, tries := time.Now().Add(500*time.Millisecond), 0
		for {
			tries++
			result, err := l.learner.Ingest(context.Background(), []appservice.RuntimeEnhancementTargetOutcomeWitness{row})
			if err == nil && result.Accepted == 1 && result.Ignored == 0 {
				trace["accepted"], trace["ingest_tries"] = 1, tries
				if f.Kind == "transport_closed" && f.Flow != nil {
					trace["actual_terminal_settled"] = f.Flow.TerminalSettled()
				}
				break
			}
			// The original held stream predates all cohorts and naturally
			// expires for learning. Its full TLS body still completes. Do not
			// manufacture fresh observation custody for that old connection.
			if allowExpiredHeld && f.Kind == "transport_closed" && f.Flow != nil && !f.Flow.Current() && err == nil && result.Accepted == 0 && result.Ignored == 1 {
				trace["ignored_expired_original_held"] = true
				break
			}
			if !time.Now().Before(deadline) {
				l.saveProof(t, "ingestion-failed")
				t.Fatalf("original real private outcome failed kind=%s attempt=%s accepted=%d ignored=%d err=%v flow=%p current=%t native=%t lease_current=%t observation_current=%t deadline=%d now=%d selection=%+v windows=%+v", f.Kind, f.AttemptID, result.Accepted, result.Ignored, err, f.Flow, row.Current(), private.native.Current(), row.Lease().Current(), row.Lease().ObservationCurrent(), private.session.deadline.UnixMilli(), time.Now().UnixMilli(), f.Selection, f.Windows)
			}
			time.Sleep(time.Millisecond)
		}
	}
}

func (l *scopedRepeatedResourceLab) health(t *testing.T) appservice.RuntimeEnhancementTargetHealth {
	t.Helper()
	l.ensureSource(t)
	s := installedScopedEnhancements.Load().sessions[0]
	until := time.Now().Add(500 * time.Millisecond)
	if s.deadline.Before(until) {
		until = s.deadline
	}
	tries := 0
	for {
		tries++
		h, ok := l.learner.Read(s.lease, l.query, time.Now().UnixMilli())
		if ok {
			if tries > 1 {
				t.Logf("pure same-source Read recovered after unknown tries=%d original_until=%d", tries, s.deadline.UnixMilli())
			}
			return h
		}
		if !time.Now().Before(until) {
			l.export(t, "health-read-failed")
			t.Fatalf("original actual source health unavailable query=%+v lease=%t learner=%t until=%d now=%d", l.query, s.lease.Current(), l.learner.Current(), s.deadline.UnixMilli(), time.Now().UnixMilli())
		}
		time.Sleep(time.Millisecond)
	}
}

func (l *scopedRepeatedResourceLab) export(t *testing.T, label string) *pb.RuntimeEnhancementTargetTransferEvidence {
	t.Helper()
	page := l.transferPage(t, label)
	if page == nil || len(page.Entries) != 1 || page.Entries[0].Transfer == nil {
		t.Fatal("actual whole OP162 transfer missing", label, page)
	}
	v := page.Entries[0].Transfer
	l.readings[label] = v
	return v
}

func (l *scopedRepeatedResourceLab) transferPage(t *testing.T, label string) *pb.ReadRuntimeEnhancementTargetCacheResponse {
	t.Helper()
	response := l.execute(t, l.envelope(&pb.ExecuteRequest{Operation: &pb.ExecuteRequest_ReadRuntimeEnhancementTargetCache{ReadRuntimeEnhancementTargetCache: &pb.ReadRuntimeEnhancementTargetCacheRequest{
		Selector: &pb.ReadRuntimeEnhancementTargetCacheRequest_First{First: &pb.RuntimeEnhancementTargetCachePageFirst{ProfileId: l.f.profile.ID, PageSize: 2,
			Target: &pb.RuntimeTargetIdentity{Kind: "domain", Value: "download.example", Port: 443, Protocol: "tcp", Family: "any"}}}}}}, label), label)
	page := response.GetExecute().GetReadRuntimeEnhancementTargetCache()
	return page
}

func (l *scopedRepeatedResourceLab) checkOriginal(t *testing.T, v *pb.RuntimeEnhancementTargetTransferEvidence, label string) {
	t.Helper()
	l.checkPermission(t)
	initial := l.initial
	if initial != nil && (!proto.Equal(v.Trial, initial.Trial) || !reflect.DeepEqual(v.Paths, initial.Paths) || v.CreatedAtUnixMs != initial.CreatedAtUnixMs || v.ValidUntilUnixMs != initial.ValidUntilUnixMs || time.Now().UnixMilli() >= initial.ValidUntilUnixMs) {
		t.Fatal("review renewed original trial/cohort TTL or overwrote original samples", label, v)
	}
}

func (l *scopedRepeatedResourceLab) connect(t *testing.T, host, id, resource string, budget time.Duration) (*tls.Conn, *http.Response, *C.Metadata, <-chan struct{}) {
	t.Helper()
	client, ingress := net.Pipe()
	m := &C.Metadata{Type: C.INNER, NetWork: C.TCP, DNSMode: C.DNSNormal, Host: host, DstIP: netip.MustParseAddr("198.51.100.10"), DstPort: 443,
		SrcIP: netip.MustParseAddr("127.0.0.1"), SrcPort: 33301}
	done := make(chan struct{})
	go func() { tunnel.Tunnel.HandleTCPConn(ingress, m); close(done) }()
	_ = client.SetDeadline(time.Now().Add(budget))
	conn := tls.Client(client, &tls.Config{RootCAs: l.roots, ServerName: host, MinVersion: tls.VersionTLS12})
	if err := conn.Handshake(); err != nil {
		_ = conn.Close()
		t.Fatal("real native TLS verified handshake", id, err)
	}
	if len(conn.ConnectionState().VerifiedChains) != 1 || conn.ConnectionState().ServerName != host {
		t.Fatal("TLS did not verify the actual original resource identity", id)
	}
	if _, err := fmt.Fprintf(conn, "GET %s HTTP/1.1\r\nHost: %s:443\r\nX-Lab-Request: %s\r\nConnection: close\r\n\r\n", resource, host, id); err != nil {
		_ = conn.Close()
		t.Fatal(err)
	}
	response, err := http.ReadResponse(bufio.NewReader(conn), nil)
	if err != nil {
		_ = conn.Close()
		t.Fatal("actual TLS HTTP response", id, err)
	}
	return conn, response, m, done
}

func (l *scopedRepeatedResourceLab) complete(t *testing.T, host, id string) scopedRepeatedReceipt {
	t.Helper()
	l.ensureSourceForDownload(t)
	start := time.Now()
	type result struct {
		conn     *tls.Conn
		response *http.Response
		metadata *C.Metadata
		done     <-chan struct{}
		body     []byte
		err      error
	}
	completed := make(chan result, 1)
	go func() {
		defer close(completed)
		conn, response, metadata, done := l.connect(t, host, id, "/resource", 45*time.Second)
		body, err := io.ReadAll(io.LimitReader(response.Body, int64(len(l.body)+1)))
		completed <- result{conn, response, metadata, done, body, err}
	}()
	for {
		select {
		case <-ScopedEnhancementTCPOutcomeWake():
			l.pump(t, false)
		case r, ok := <-completed:
			if !ok {
				t.Fatal("resource connection aborted", id)
			}
			receipt := l.finish(t, host, id, start, r.conn, r.response, r.metadata, r.done, r.body, r.err)
			l.pump(t, false)
			l.ensureSource(t)
			return receipt
		}
	}
}

func (l *scopedRepeatedResourceLab) finish(t *testing.T, host, id string, start time.Time, conn *tls.Conn, response *http.Response, m *C.Metadata, done <-chan struct{}, body []byte, err error) scopedRepeatedReceipt {
	t.Helper()
	state := conn.ConnectionState()
	_ = response.Body.Close()
	_ = conn.Close()
	select {
	case <-done:
	case <-time.After(2 * time.Second):
		t.Fatal("actual native original resource failed to settle", id)
	}
	if l.dir != "" {
		if writeErr := os.WriteFile(filepath.Join(l.dir, id+".actual-client-body"), body, 0600); writeErr != nil {
			t.Fatal(writeErr)
		}
	}
	want := l.body
	if host == "proxy-only.example" || host == "another.example" {
		want = []byte("proxy-only target content")
	} else if id == "held-original" {
		want = []byte("held original connection content")
	}
	if err != nil || response.StatusCode != 200 || !bytes.Equal(body, want) || len(state.VerifiedChains) != 1 {
		t.Fatal("actual verified TLS/full resource differs", id, err, response.StatusCode, len(body))
	}
	receipt := scopedRepeatedReceipt{ID: id, Host: host, Path: response.Header.Get("X-Lab-Path"), Origin: response.Header.Get("X-Lab-Origin"), SHA256: fmt.Sprintf("%x", sha256.Sum256(body)), Bytes: len(body), ElapsedMS: time.Since(start).Milliseconds(), TLSVersion: state.Version}
	select {
	case server := <-l.ready:
		if server.ID != receipt.ID || server.Host != receipt.Host || server.Path != receipt.Path || server.Origin != receipt.Origin || server.Bytes != receipt.Bytes || server.SHA256 != receipt.SHA256 || server.TLSVersion != receipt.TLSVersion {
			t.Fatal("actual server/client complete-resource mismatch", receipt, server)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("actual server receipt missing", id)
	}
	l.mu.Lock()
	l.client = append(l.client, receipt)
	l.metadataByID[id] = m
	l.mu.Unlock()
	t.Logf("actual complete TLS resource id=%s path=%s body=%d hash=%s elapsed_ms=%d scoped=%t matched_rule=%s", id, receipt.Path, receipt.Bytes, receipt.SHA256, receipt.ElapsedMS, m.RouteScopedExecution != nil, m.RouteRuleFingerprint)
	return receipt
}

func (l *scopedRepeatedResourceLab) expect(t *testing.T, host, id, path, lane string) {
	t.Helper()
	startTrace := len(l.traces)
	r := l.complete(t, host, id)
	if r.Path != path || r.Origin != "198.51.100.10:443" || l.metadataByID[id].RouteScopedExecution == nil {
		t.Fatal("real native scoped resource used unexpected path", id, path, r)
	}
	l.checkSettledResource(t, id, lane, startTrace)
}

func (l *scopedRepeatedResourceLab) checkSettledResource(t *testing.T, id, lane string, startTrace int) {
	t.Helper()
	terminals := 0
	var originalAttempt, originalCoreFlow, originalNativeFlow string
	for _, trace := range l.traces[startTrace:] {
		attempt := trace["attempt_id"].(string)
		if originalAttempt == "" {
			originalAttempt = attempt
		} else if attempt != originalAttempt {
			t.Fatal("single actual resource mixed independent private attempts", id, originalAttempt, attempt)
		}
		if coreFlow, ok := trace["actual_core_flow_identity"].(string); ok {
			nativeFlow := trace["actual_native_flow_identity"].(string)
			if originalCoreFlow == "" {
				originalCoreFlow, originalNativeFlow = coreFlow, nativeFlow
			} else if originalCoreFlow != coreFlow || originalNativeFlow != nativeFlow {
				t.Fatal("resource progress migrated original native/Core custody", id)
			}
		}
		if trace["kind"] != "transport_closed" {
			continue
		}
		if trace["actual_core_flow_admitted"] != true || trace["actual_native_flow_retained"] != true || trace["actual_terminal_settled"] != true {
			t.Fatal("actual complete resource lost original admitted native/Core flow custody", id, trace)
		}
		selection, ok := trace["selection"].(*appservice.RuntimeEnhancementTargetSelectionFacts)
		if !ok || selection == nil {
			t.Fatal("actual returned resource lacks private original selection", id)
		}
		trialLane := selection.ActualAttemptLane == "trial_candidate"
		if trialLane != (lane == "trial_candidate") || trialLane && selection.TrialIdentitySHA256 != l.originalTrial.IdentitySHA256 || !trialLane && selection.TrialIdentitySHA256 != "" {
			t.Fatal("ordinary resource consumed/recreated finite trial", id, selection)
		}
		terminals++
	}
	if terminals != 1 {
		t.Fatal("actual resource omitted or repeated original privately settled completion", id, terminals)
	}
}

func (l *scopedRepeatedResourceLab) checkOther(t *testing.T, id string) {
	t.Helper()
	r := l.complete(t, "proxy-only.example", id)
	if r.Path != "Review" || l.metadataByID[id].RouteScopedExecution != nil {
		t.Fatal("independent review changed unrelated ungranted proxy rule", r)
	}
}

func (l *scopedRepeatedResourceLab) openHeld(t *testing.T) func() {
	t.Helper()
	start := time.Now()
	conn, response, metadata, done := l.connect(t, "download.example", "held-original", "/held", 6*time.Minute)
	t.Cleanup(func() { _ = conn.Close() })
	first := make([]byte, 1)
	if _, err := io.ReadFull(response.Body, first); err != nil || response.Header.Get("X-Lab-Path") != l.original {
		t.Fatal("original held TLS request failed", err)
	}
	l.pump(t, false)
	return func() {
		l.heldOnce.Do(func() { close(l.held) })
		rest, err := io.ReadAll(response.Body)
		r := l.finish(t, "download.example", "held-original", start, conn, response, metadata, done, append(first, rest...), err)
		if r.Path != l.original {
			t.Fatal("already established original TLS stream migrated")
		}
		l.pump(t, true)
	}
}

func (l *scopedRepeatedResourceLab) assertBodies(t *testing.T) {
	t.Helper()
	l.mu.Lock()
	defer l.mu.Unlock()
	if len(l.server) != 19 || len(l.client) != 19 {
		t.Fatal("original nineteen-resource experiment incomplete/replayed", len(l.server), len(l.client))
	}
	seen := map[string]bool{}
	for _, r := range l.server {
		if seen[r.ID] {
			t.Fatal("original business resource replayed", r.ID)
		}
		seen[r.ID] = true
		found := false
		for _, c := range l.client {
			if c.ID == r.ID && c.Host == r.Host && c.Path == r.Path && c.Origin == r.Origin && c.SHA256 == r.SHA256 && c.Bytes == r.Bytes && c.TLSVersion == r.TLSVersion {
				found = true
			}
		}
		if !found {
			t.Fatal("actual original server/client resource differs", r)
		}
	}
}

func (l *scopedRepeatedResourceLab) saveProof(t *testing.T, phase string) {
	t.Helper()
	if l.dir == "" {
		return
	}
	l.mu.Lock()
	server, client := append([]scopedRepeatedReceipt(nil), l.server...), append([]scopedRepeatedReceipt(nil), l.client...)
	l.mu.Unlock()
	data, err := json.MarshalIndent(map[string]any{"phase": phase, "observed_at": time.Now().UTC().Format(time.RFC3339Nano), "original_path": l.original,
		"initial_fast_path": l.fast, "actual_default_policy": l.policy, "confirmed_exact_rule_permission": l.grants, "actual_source_captures": l.captures,
		"original_trial": l.originalTrial, "actual_private_source_and_outcomes": l.traces, "actual_whole_op162_readings": l.readings,
		"actual_server_receipts": server, "actual_client_receipts": client, "schema_fingerprint": pb.SchemaFingerprint,
		"scope": "actual isolated Linux namespace native DIRECT/CONNECT, identity-verified TLS and nineteen complete resource bodies per direction; current independent Rule permission and private Core custody; not Android TUN, JNI, twenty-paired E4e benefit, battery or whole Goal"}, "", "  ")
	if err != nil {
		t.Error("marshal actual partial/full proof", err)
		return
	}
	if err := os.WriteFile(filepath.Join(l.dir, "source-and-body-proof.json"), data, 0600); err != nil {
		t.Error(err)
	}
}
