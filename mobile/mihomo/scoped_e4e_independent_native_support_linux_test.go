//go:build linux && netpilot_transfer_lab

package mihomo

import (
	"bufio"
	"bytes"
	"context"
	"crypto/sha256"
	"crypto/tls"
	"encoding/hex"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/netip"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"testing"
	"time"

	"github.com/metacubex/mihomo/common/ruleauthority"
	"github.com/metacubex/mihomo/component/resolver"
	nativeconfig "github.com/metacubex/mihomo/config"
	C "github.com/metacubex/mihomo/constant"
	nativeDNS "github.com/metacubex/mihomo/dns"
	"github.com/metacubex/mihomo/tunnel"
	"github.com/seanbao/netpilot/internal/appservice"
	pb "github.com/seanbao/netpilot/internal/contract/gen/netpilot/v1"
	"github.com/seanbao/netpilot/internal/controlv1"
	"google.golang.org/protobuf/encoding/protojson"
	"google.golang.org/protobuf/proto"
)

// These exports are detached evidence, never serialized execution authority.
// The same original E4e TLS servers, source pacing and complete-body receipts
// are used by every arm. Only the default arm's permission/learning seam changes.
type scopedE4EProof struct {
	EvidenceScope             string                                                    `json:"evidence_scope"`
	UnauthorizedBefore        appservice.EnhancementGrantReadResult                     `json:"unauthorized_before"`
	ConfirmedPermission       appservice.EnhancementGrantReadResult                     `json:"confirmed_permission"`
	SourceCaptures            []appservice.RuntimeEnhancementExecutionCollectionBinding `json:"source_captures"`
	OriginalTrial             appservice.RuntimeEnhancementTransferTrialMetadata        `json:"original_trial"`
	PrivateNativeCoreOutcomes []map[string]any                                          `json:"private_native_core_outcomes"`
	Resources                 []scopedE4EResource                                       `json:"resources"`
	PublicPages               map[string]*pb.ReadRuntimeEnhancementTargetCacheResponse  `json:"public_pages"`
	PublicOperations          []scopedE4EOperation                                      `json:"public_operations"`
	PermissionAfter           appservice.EnhancementGrantReadResult                     `json:"permission_after"`
	NegativeDecisions         []scopedE4ENegativeDecision                               `json:"negative_decisions,omitempty"`
}

type scopedE4EOperation struct {
	Label, RequestFile, ResponseFile, RequestSHA256, ResponseSHA256 string
	CanonicalMutationPayloadFile, CanonicalMutationPayloadSHA256    string
}

type scopedE4EResource struct {
	ReadPauseCount                                                    int
	ReadPauseNS                                                       int64
	AttemptID, ActualCoreFlowIdentity, ActualNativeFlowIdentity       string
	ActualSelection                                                   *appservice.RuntimeEnhancementTargetSelectionFacts
	ID, Host, BodyFile, BodySHA256, RequestedAddress, RuleFingerprint string
	BodyBytes                                                         int
	TraceStart, TraceEnd                                              int
	Scoped                                                            bool
	ActualRuleIndex                                                   uint32
	ActualRuleIndexKnown                                              bool
	ActualTLSVersion                                                  uint16
	VerifiedServerName, PeerCertificateSHA256, PeerCertificateFile    string
	ApplicationLocal, ApplicationRemote                               string
	StartedUnixNS, FinishedUnixNS, RequestDeadlineUnixNS              int64
	HTTPStatus                                                        int
	HTTPContentLength                                                 int64
	ResponseEOF                                                       bool
	ActualOriginalTargetSource, ActualOriginalTargetConfidence        string
	ActualOriginalDNSUntilUnixMS                                      int64
}

type scopedE4EClientEvidence struct {
	ID, Host, BodyFile, BodySHA256, PeerCertificateFile, PeerCertificateSHA256 string
	BodyBytes                                                                  int
	StartedUnixNS, FinishedUnixNS, RequestDeadlineUnixNS                       int64
	HTTPStatus                                                                 int
	HTTPContentLength                                                          int64
	ResponseEOF                                                                bool
	ActualTLSVersion                                                           uint16
	VerifiedServerName                                                         string
	VerifiedChainCount                                                         int
	TLSHandshakeComplete                                                       bool
	ApplicationLocal, ApplicationRemote                                        string
	body                                                                       []byte
	peerCertificate                                                            []byte
}

func (lab *measuredTransferLab) observeE4EClientBody(id, host string, body []byte, state tls.ConnectionState, local, remote string, status int, length int64, started, finished, deadline time.Time, eof bool) {
	if !lab.e4eEvidenceEnabled {
		return
	}
	e := scopedE4EClientEvidence{ID: id, Host: host, BodyFile: id + ".actual-client-body", BodySHA256: e4eSHA(body), BodyBytes: len(body),
		StartedUnixNS: started.UnixNano(), FinishedUnixNS: finished.UnixNano(), RequestDeadlineUnixNS: deadline.UnixNano(), HTTPStatus: status, HTTPContentLength: length,
		ResponseEOF: eof, ActualTLSVersion: state.Version, VerifiedServerName: state.ServerName, VerifiedChainCount: len(state.VerifiedChains), TLSHandshakeComplete: state.HandshakeComplete,
		ApplicationLocal: local, ApplicationRemote: remote, body: append([]byte(nil), body...)}
	if len(state.PeerCertificates) != 0 {
		e.PeerCertificateFile, e.PeerCertificateSHA256 = id+".peer-certificate.der", e4eSHA(state.PeerCertificates[0].Raw)
		e.peerCertificate = append([]byte(nil), state.PeerCertificates[0].Raw...)
	}
	lab.mu.Lock()
	lab.clientEvidence = append(lab.clientEvidence, e)
	lab.mu.Unlock()
}

func e4eExportClientEvidence(t *testing.T, lab *measuredTransferLab, output string) []scopedE4EClientEvidence {
	t.Helper()
	lab.mu.Lock()
	rows := append([]scopedE4EClientEvidence(nil), lab.clientEvidence...)
	lab.mu.Unlock()
	for _, row := range rows {
		e4eWriteNew(t, filepath.Join(output, row.BodyFile), row.body)
		if row.PeerCertificateFile != "" {
			e4eWriteNew(t, filepath.Join(output, row.PeerCertificateFile), row.peerCertificate)
		}
	}
	return rows
}

type scopedE4EProcessInterface struct {
	Name      string   `json:"name"`
	Addresses []string `json:"addresses"`
}

type scopedE4EProcess struct {
	ActualPID        int                         `json:"actual_pid"`
	NetworkNamespace string                      `json:"network_namespace"`
	Interfaces       []scopedE4EProcessInterface `json:"interfaces"`
	StartedUnixNS    int64                       `json:"started_unix_ns"`
	FinishedUnixNS   int64                       `json:"finished_unix_ns"`
}

func scopedE4EReadProcess(t *testing.T) scopedE4EProcess {
	t.Helper()
	p := scopedE4EProcess{ActualPID: os.Getpid(), StartedUnixNS: time.Now().UnixNano()}
	var err error
	p.NetworkNamespace, err = os.Readlink("/proc/self/ns/net")
	if err != nil {
		t.Fatal("actual child network namespace observation", err)
	}
	interfaces, err := net.Interfaces()
	if err != nil || len(interfaces) != 1 || interfaces[0].Name != "lo" {
		t.Fatal("E4e child namespace is not closed loopback", interfaces, err)
	}
	addresses, err := interfaces[0].Addrs()
	if err != nil {
		t.Fatal(err)
	}
	var actual []string
	for _, address := range addresses {
		actual = append(actual, address.String())
	}
	sort.Strings(actual)
	expected := []string{"127.0.0.1/8", "198.51.100.10/32", "198.51.100.11/32", "198.51.100.20/32", "198.51.100.21/32", "198.51.100.53/32", "::1/128"}
	if len(actual) != len(expected) {
		t.Fatal("E4e namespace interface address set changed", actual)
	}
	for i := range expected {
		if actual[i] != expected[i] {
			t.Fatal("E4e namespace interface address changed", actual)
		}
	}
	p.Interfaces = []scopedE4EProcessInterface{{Name: "lo", Addresses: actual}}
	return p
}

type scopedE4EDriver struct {
	lab    *measuredTransferLab
	scope  *scopedRepeatedResourceLab
	proof  *scopedE4EProof
	output string
}

func runScopedE4EDefaultArm(t *testing.T, lab *measuredTransferLab, result *e4eArmResult, originalYAML, original, fast, output string) {
	t.Helper()
	p := &scopedE4EProof{EvidenceScope: "L2 original isolated native DIRECT/CONNECT sockets and verified TLS/full-body/source-peer/CONNECT-tuple receipts; retained host lifecycle fixture, not Android/TUN/public/battery or complete E4e/J6b. Uniform passive socket observers add the same per-request cost to all arms. Requested address is not observed origin.", PublicPages: map[string]*pb.ReadRuntimeEnhancementTargetCacheResponse{}}
	result.Scoped = p
	l := &scopedRepeatedResourceLab{observedHost: "download.example", original: original, fast: fast, body: lab.body, roots: lab.roots,
		readings: map[string]*pb.RuntimeEnhancementTargetTransferEvidence{}}
	d := &scopedE4EDriver{lab: lab, scope: l, proof: p, output: output}
	t.Cleanup(func() {
		p.SourceCaptures = append([]appservice.RuntimeEnhancementExecutionCollectionBinding(nil), l.captures...)
		p.PrivateNativeCoreOutcomes = append([]map[string]any(nil), l.traces...)
		p.OriginalTrial = l.originalTrial
		if l.f.service != nil {
			var err error
			ctx, cancel := context.WithTimeout(context.Background(), 500*time.Millisecond)
			defer cancel()
			p.PermissionAfter, err = l.f.service.ReadEnhancementGrants(ctx, l.f.profile.ID)
			if err != nil {
				t.Error("actual final scoped permission read", err)
			}
		}
	})
	catalogReadFixture(t, 0)
	isolateTemporaryTargetNativeFence(t)
	drainScopedTCPQueueForTest()
	result.DefaultPolicy, result.DefaultPolicyImport, result.DefaultPolicyImportRequest = e4ePrepareBuiltin(t, lab, originalYAML)
	l.policy = result.DefaultPolicy
	engineYAML := lab.artifact.ConfigYAML
	result.EngineYAMLSHA = e4eSHA([]byte(engineYAML))
	e4eWriteNew(t, filepath.Join(output, "engine.yaml"), []byte(engineYAML))
	parsed, err := nativeconfig.Parse([]byte(engineYAML))
	if err != nil {
		t.Fatal(err)
	}
	oldHosts := resolver.DefaultHosts
	resolver.DefaultHosts = resolver.NewHosts(parsed.Hosts)
	dns := nativeDNS.NewResolver(nativeDNS.Config{Main: parsed.DNS.NameServer, Default: parsed.DNS.DefaultNameserver})
	oldResolver, oldDirect := resolver.DefaultResolver, resolver.DirectHostResolver
	resolver.DefaultResolver, resolver.DirectHostResolver = dns.Resolver, dns.Resolver
	t.Cleanup(func() {
		dns.ResetConnection()
		resolver.DefaultHosts, resolver.DefaultResolver, resolver.DirectHostResolver = oldHosts, oldResolver, oldDirect
		for _, proxy := range parsed.Proxies {
			_ = proxy.Close()
		}
		for _, provider := range parsed.Providers {
			if closer, ok := provider.(interface{ Close() error }); ok {
				_ = closer.Close()
			}
		}
	})
	tunnel.UpdateProxies(parsed.Proxies, parsed.Providers)
	tunnel.UpdateRules(parsed.Rules, parsed.SubRules, parsed.RuleProviders)
	operations.Lock()
	noteDNSLoadedArtifact(engineYAML)
	operations.Unlock()
	if _, err := BindRouteAuthorityOwnerJSON(lab.owner, "sha256:"+lab.artifact.ConfigHash); err != nil {
		t.Fatal(err)
	}
	c := enhancementGrantNativeConfig(t, lab.svc, lab.profile)
	admitted, err := lab.svc.AdmitRuntimeRouteCatalog(t.Context(), appservice.RuntimeCatalogAdmissionRequest{ProfileID: lab.profile,
		ExpectedStateVersion: c.StateVersion, ExpectedConfigurationRevision: c.ConfigurationRevision, ExpectedOwnerEpoch: lab.owner,
		ExpectedArtifactSHA256: "sha256:" + lab.artifact.ConfigHash, NowUnixMS: time.Now().UnixMilli()}, scopedMigrationReader())
	if err != nil {
		t.Fatal("actual E4e original native catalog admission", err)
	}
	l.f = enhancementGrantNativeFixture{service: lab.svc, profile: c.Profile, catalog: admitted}
	l.planning = scopedEnhancementDNSPlanning(t, l.f)
	scopedMigrationIngress(t)
	l.source = ruleauthority.Read()
	p.UnauthorizedBefore, err = lab.svc.ReadEnhancementGrants(t.Context(), lab.profile)
	if err != nil || len(p.UnauthorizedBefore.Slots) != 0 || installedScopedEnhancements.Load() != nil {
		t.Fatal("default import silently granted automatic execution", err)
	}
	result.Before = e4eReadCost(t)
	// One original held request starts before consent. It remains the same TLS
	// stream through the exact grant and all later learning, not a new sample.
	finishHeld := d.openHeld(t, original)
	d.authorize(t, result.Direction)
	result.Cold = d.download(t, "download.example", "cold", original, "ordinary")
	if l.health(t).Trial != nil {
		t.Fatal("trial issued before three actual authorized baseline resources")
	}
	result.Others = append(result.Others, d.download(t, "proxy-only.example", "other-cold", "AUTO", "ungranted"))
	for i := 1; i < 3; i++ {
		result.Learning = append(result.Learning, d.download(t, "download.example", fmt.Sprintf("learning-baseline-%d", i), original, "ordinary"))
		if i < 2 && l.health(t).Trial != nil {
			t.Fatal("partial actual baseline cohort received a trial")
		}
	}
	if result.NegativeScenario != "" {
		d.completeNegative(t, result, finishHeld)
		return
	}
	l.trial = l.health(t).Trial
	if l.trial == nil {
		d.page(t, "three-baselines-no-trial")
		t.Fatal("current scoped default did not issue a finite trial")
	}
	l.originalTrial = l.trial.Metadata()
	if m := l.originalTrial; m.MaxNewConnections != 3 || m.MaxConcurrentConnections != 1 || m.DialTimeoutMS != 1000 {
		t.Fatal("original trial differs from frozen finite budget", m)
	}
	d.page(t, "trial-issued")
	for i := 0; i < 3; i++ {
		result.Learning = append(result.Learning, d.download(t, "download.example", fmt.Sprintf("learning-trial-%d", i), fast, "trial_candidate"))
		result.TrialIDs = append(result.TrialIDs, p.Resources[len(p.Resources)-1].ActualSelection.TrialIdentitySHA256)
		v := d.page(t, fmt.Sprintf("trial-complete-%d", i)).Entries[0].Transfer
		if v.Trial == nil || v.Trial.IdentitySha256 != l.originalTrial.IdentitySHA256 || i < 2 && l.health(t).TransferComparison != nil {
			t.Fatal("actual trial was replaced or partial cohort promoted", i, v)
		}
	}
	v := d.page(t, "comparison-ready").Entries[0].Transfer
	if v.State != "comparison_ready" || len(v.Paths) != 2 || v.ComparisonIdentitySha256 == "" || l.health(t).TransferComparison == nil {
		t.Fatal("six actual complete learning resources did not produce a comparison", v)
	}
	result.Warm = d.download(t, "download.example", "warm", fast, "ordinary")
	d.page(t, "warm-adopted")
	result.Others = append(result.Others, d.download(t, "proxy-only.example", "other-warm", "AUTO", "ungranted"))
	finishHeld()
	result.HeldPreserved = true
	d.page(t, "after-held")
	l.checkPermission(t)
	e4eCheckReceipts(t, lab, result.ResourceCount)
	e4eCheckSocketReceipts(t, lab, result.ResourceCount)
	if len(lab.clients) != 10 || len(result.Learning) != 5 || len(result.TrialIDs) != 3 || len(p.Resources) != 10 || len(lab.accepted) != 0 {
		t.Fatal("original resource/learning budget changed or legacy evidence entered scoped arm")
	}
	result.PolicyUnchanged = true
	result.Passed = true
}

func e4eCurrentRunID(t *testing.T) string {
	t.Helper()
	runID := os.Getenv("NETPILOT_E4E_RUN_ID")
	decoded, err := hex.DecodeString(runID)
	if err != nil || len(runID) != 16 || len(decoded) != 8 || runID != strings.ToLower(runID) {
		t.Fatal("use scripts/targetlab/run_scoped_e4e_independent.py with a fresh 16-hex run identity")
	}
	return runID
}

func e4eCheckSocketReceipts(t *testing.T, lab *measuredTransferLab, want int) {
	t.Helper()
	lab.mu.Lock()
	sources := append([]measuredTransferSourceSocketReceipt(nil), lab.sourceSockets...)
	proxies := append([]measuredTransferProxySocketReceipt(nil), lab.proxySockets...)
	clients := append([]measuredTransferReceipt(nil), lab.clients...)
	lab.mu.Unlock()
	if len(sources) != want || len(clients) != want {
		t.Fatal("missing actual source socket receipts", len(sources), len(clients), want)
	}
	seen, used := map[string]bool{}, map[int]bool{}
	for _, source := range sources {
		if seen[source.ID] || source.StartedUnixNS <= 0 || source.FinishedUnixNS < source.StartedUnixNS {
			t.Fatal("replayed/invalid actual source socket receipt", source)
		}
		seen[source.ID] = true
		joined := false
		for _, client := range clients {
			if client.ID == source.ID && client.Host == source.Host && client.Path == source.Path && client.Origin == source.ObservedLocal {
				joined = true
			}
		}
		if !joined {
			t.Fatal("actual source socket is not the completed client resource", source)
		}
		peerHost, _, err := net.SplitHostPort(source.ObservedPeer)
		if err != nil || source.ObservedLocal != "198.51.100.10:443" {
			t.Fatal("actual source socket boundary changed", source, err)
		}
		if source.Path == "DIRECT" {
			if peerHost == "198.51.100.20" || peerHost == "198.51.100.21" {
				t.Fatal("DIRECT resource physically used controlled proxy", source)
			}
			continue
		}
		if source.Path != "AUTO" || peerHost != "198.51.100.20" && peerHost != "198.51.100.21" {
			t.Fatal("proxy resource had no controlled proxy peer", source)
		}
		matches, matchedIndex := 0, -1
		for index, proxy := range proxies {
			if !used[index] && proxy.UpstreamLocal == source.ObservedPeer && proxy.UpstreamRemote == source.ObservedLocal && proxy.ObservedUnixNS <= source.StartedUnixNS &&
				(proxy.Authority == source.Host+":443" || proxy.Authority == "198.51.100.10:443") {
				matches++
				matchedIndex = index
			}
		}
		if matches != 1 {
			t.Fatal("actual complete proxy resource lacks unique CONNECT/source socket join", source, matches)
		}
		used[matchedIndex] = true
	}
	for index, proxy := range proxies {
		if !used[index] && proxy.Authority != "198.51.100.20:8080" {
			t.Fatal("extra or unaccounted actual proxy business socket", proxy)
		}
	}
}

func (d *scopedE4EDriver) execute(t *testing.T, request *pb.RequestEnvelope, label string, canonicalPayload []byte) *pb.ResponseEnvelope {
	t.Helper()
	input, err := proto.Marshal(request)
	if err != nil {
		t.Fatal(err)
	}
	output := controlv1.NewExecutor(d.lab.svc).Execute(t.Context(), input)
	response := new(pb.ResponseEnvelope)
	if err := proto.Unmarshal(output, response); err != nil {
		t.Fatal("actual E4e typed response decode", label, err)
	}
	o := scopedE4EOperation{Label: label, RequestFile: label + ".request.pb", ResponseFile: label + ".response.pb", RequestSHA256: e4eSHA(input), ResponseSHA256: e4eSHA(output)}
	e4eWriteNew(t, filepath.Join(d.output, o.RequestFile), input)
	e4eWriteNew(t, filepath.Join(d.output, o.ResponseFile), output)
	for suffix, message := range map[string]proto.Message{"request.json": request, "response.json": response} {
		wire, err := protojson.MarshalOptions{UseProtoNames: true, Indent: "  "}.Marshal(message)
		if err != nil {
			t.Fatal(err)
		}
		e4eWriteNew(t, filepath.Join(d.output, label+"."+suffix), wire)
	}
	if canonicalPayload != nil {
		o.CanonicalMutationPayloadFile = label + ".canonical-mutation-payload.json"
		o.CanonicalMutationPayloadSHA256 = e4eSHA(canonicalPayload)
		e4eWriteNew(t, filepath.Join(d.output, o.CanonicalMutationPayloadFile), canonicalPayload)
	}
	d.proof.PublicOperations = append(d.proof.PublicOperations, o)
	if response.GetError() != nil {
		t.Fatal("actual E4e typed public operation", label, response.GetError())
	}
	return response
}

func (d *scopedE4EDriver) envelope(request *pb.ExecuteRequest, label string) *pb.RequestEnvelope {
	v, schema, id, deadline := pb.ProtocolVersion, pb.SchemaFingerprint, "scoped-e4e-"+label, time.Now().Add(time.Minute).UnixMilli()
	return &pb.RequestEnvelope{ProtocolVersion: &v, SchemaFingerprint: &schema, RequestId: &id, DeadlineUnixMs: &deadline,
		Request: &pb.RequestEnvelope_Execute{Execute: request}}
}

func (d *scopedE4EDriver) authorize(t *testing.T, direction string) {
	t.Helper()
	l := d.scope
	c := enhancementGrantNativeConfig(t, l.f.service, l.f.profile.ID)
	p := &pb.EnhancementGrantPermissionIntent{WithinOriginalGroup: proto.Bool(false), DirectToProxy: proto.Bool(false), ProxyToDirect: proto.Bool(true), ActiveProbe: proto.Bool(false), Hedge: proto.Bool(false)}
	if direction == "direct_to_proxy" {
		p.DirectToProxy, p.ProxyToDirect, p.OtherGroupNames = proto.Bool(true), proto.Bool(false), []string{"AUTO"}
	}
	preview := &pb.PreviewEnhancementGrantRequest{ProfileId: l.f.profile.ID, ExpectedStateVersion: &pb.StateVersion{Lineage: c.StateVersion.Lineage, Generation: c.StateVersion.Generation},
		ExpectedConfigurationRevision: c.ConfigurationRevision, CatalogIdentitySha256: l.f.catalog.Catalog.IdentitySHA256, Permissions: p,
		Scope: &pb.PreviewEnhancementGrantRequest_Rule{Rule: &pb.EnhancementGrantRuleReference{BindingOrdinal: proto.Uint32(0)}}}
	r := d.execute(t, d.envelope(&pb.ExecuteRequest{Operation: &pb.ExecuteRequest_PreviewEnhancementGrant{PreviewEnhancementGrant: preview}}, "rule-preview"), "rule-preview", nil).GetExecute().GetPreviewEnhancementGrant().GetReview()
	if r == nil || r.Scope == nil || r.Scope.GetRule() == nil || r.Scope.GetRule().Value != "download.example" || r.Scope.GetRule().OriginalAdapter != l.original {
		t.Fatal("review did not bind actual original download rule", r)
	}
	confirm := &pb.ConfirmEnhancementGrantRequest{ProfileId: l.f.profile.ID, ReviewId: r.ReviewId, ReviewSha256: r.ReviewSha256,
		ExpectedCollectionRevision: r.CollectionRevision, ExpectedSlotRevision: r.SlotRevision}
	canonical, err := controlv1.CanonicalMutationPayload(confirm)
	if err != nil {
		t.Fatal(err)
	}
	request := d.envelope(&pb.ExecuteRequest{Operation: &pb.ExecuteRequest_ConfirmEnhancementGrant{ConfirmEnhancementGrant: confirm}}, "rule-confirm")
	created, expires := time.Now().Add(-time.Second).UnixMilli(), time.Now().Add(time.Minute).UnixMilli()
	request.MutationRef = &pb.MutationRef{LogicalId: fmt.Sprintf("m1:%d:%d:%032x", created, expires, 974001), Operation: pb.Operation_OPERATION_CONFIRM_ENHANCEMENT_GRANT,
		PayloadFingerprint: fmt.Sprintf("sha256:%x", sha256.Sum256(canonical)), CreatedUnixMs: created, ExpiresUnixMs: expires}
	confirmed := d.execute(t, request, "rule-confirm", canonical).GetExecute().GetConfirmEnhancementGrant().GetResult()
	if confirmed == nil || confirmed.RecordId == "" || confirmed.CollectionEpoch == 0 {
		t.Fatal("actual current public Confirm lacks committed grant", confirmed)
	}
	l.grants, err = l.f.service.ReadEnhancementGrants(t.Context(), l.f.profile.ID)
	if err != nil || len(l.grants.Slots) != 1 || l.grants.Slots[0].Record == nil || l.grants.Slots[0].Record.ID != confirmed.RecordId ||
		l.grants.Slots[0].Record.Scope.Kind != "rule" || l.grants.Slots[0].Record.Scope.Rule.Value != "download.example" {
		t.Fatal("actual confirmed exact-rule permission unavailable", err)
	}
	d.proof.ConfirmedPermission = l.grants
	l.collection, l.learner = scopedMigrationRefresh(t, l.f, l.planning, nil)
	l.captures = append(l.captures, l.collection.private.core.Binding())
}

func (d *scopedE4EDriver) page(t *testing.T, label string) *pb.ReadRuntimeEnhancementTargetCacheResponse {
	return d.readTargetPage(t, label, true)
}

func (d *scopedE4EDriver) readTargetPage(t *testing.T, label string, requireTransfer bool) *pb.ReadRuntimeEnhancementTargetCacheResponse {
	t.Helper()
	l := d.scope
	l.ensureSource(t)
	target := &pb.RuntimeTargetIdentity{Kind: "domain", Value: "download.example", Port: 443, Protocol: "tcp", Family: "any"}
	request := &pb.ExecuteRequest{Operation: &pb.ExecuteRequest_ReadRuntimeEnhancementTargetCache{ReadRuntimeEnhancementTargetCache: &pb.ReadRuntimeEnhancementTargetCacheRequest{
		Selector: &pb.ReadRuntimeEnhancementTargetCacheRequest_First{First: &pb.RuntimeEnhancementTargetCachePageFirst{ProfileId: l.f.profile.ID, PageSize: 2, Target: target}}}}}
	p := d.execute(t, d.envelope(request, label), label, nil).GetExecute().GetReadRuntimeEnhancementTargetCache()
	if p == nil || !p.Complete || p.ProfileId != l.f.profile.ID || !proto.Equal(p.SelectedTarget, target) || p.TotalEntries != 1 || len(p.Entries) != 1 || requireTransfer && p.Entries[0].Transfer == nil {
		t.Fatal("actual complete public transfer page missing or mixed", label, p)
	}
	d.proof.PublicPages[label] = p
	l.checkPermission(t)
	return p
}

func (d *scopedE4EDriver) connect(t *testing.T, host, id, resource string, deadline time.Time) (*tls.Conn, *http.Response, *C.Metadata, <-chan struct{}, error) {
	t.Helper()
	client, ingress := net.Pipe()
	m := &C.Metadata{Type: C.INNER, NetWork: C.TCP, DNSMode: C.DNSNormal, Host: host, DstIP: netip.MustParseAddr("198.51.100.10"), DstPort: 443,
		SrcIP: netip.MustParseAddr("127.0.0.1"), SrcPort: 33001}
	done := make(chan struct{})
	go func() { tunnel.Tunnel.HandleTCPConn(ingress, m); close(done) }()
	_ = client.SetDeadline(deadline)
	conn := tls.Client(client, &tls.Config{RootCAs: d.lab.roots, ServerName: host, MinVersion: tls.VersionTLS12})
	t.Cleanup(func() { _ = conn.Close() })
	if err := conn.Handshake(); err != nil {
		_ = conn.Close()
		return nil, nil, m, done, fmt.Errorf("actual verified E4e TLS handshake %s: %w", id, err)
	}
	state := conn.ConnectionState()
	if len(state.VerifiedChains) != 1 || len(state.PeerCertificates) != 1 || state.ServerName != host {
		_ = conn.Close()
		return nil, nil, m, done, fmt.Errorf("actual E4e TLS did not verify original host %s", id)
	}
	if _, err := fmt.Fprintf(conn, "GET %s HTTP/1.1\r\nHost: %s:443\r\nX-Lab-Request: %s\r\nConnection: close\r\n\r\n", resource, host, id); err != nil {
		_ = conn.Close()
		return nil, nil, m, done, err
	}
	response, err := http.ReadResponse(bufio.NewReader(conn), nil)
	if err != nil {
		_ = conn.Close()
		return nil, nil, m, done, fmt.Errorf("actual E4e HTTP response %s: %w", id, err)
	}
	return conn, response, m, done, nil
}

func (d *scopedE4EDriver) download(t *testing.T, host, id, path, lane string) measuredTransferReceipt {
	t.Helper()
	l := d.scope
	l.ensureSourceForDownload(t)
	started, traceStart := time.Now(), len(l.traces)
	type bodyResult struct {
		conn     *tls.Conn
		response *http.Response
		metadata *C.Metadata
		done     <-chan struct{}
		body     []byte
		err      error
		pauses   int
		pauseNS  int64
	}
	completed := make(chan bodyResult, 1)
	go func() {
		conn, response, metadata, done, err := d.connect(t, host, id, "/resource", started.Add(24*time.Second))
		if err != nil {
			completed <- bodyResult{conn: conn, response: response, metadata: metadata, done: done, err: err}
			return
		}
		body, pauses, pauseNS, err := d.lab.readTransferBody(io.LimitReader(response.Body, int64(len(d.lab.body)+1)), host == "download.example")
		completed <- bodyResult{conn, response, metadata, done, body, err, pauses, pauseNS}
	}()
	for {
		select {
		case <-ScopedEnhancementTCPOutcomeWake():
			l.pump(t, false)
		case r := <-completed:
			if r.conn == nil || r.response == nil {
				t.Fatal("actual E4e TLS/HTTP establishment failed", id, r.err)
			}
			receipt := d.finish(t, host, id, started, r.conn, r.response, r.metadata, r.done, r.body, r.err, traceStart, r.pauses, r.pauseNS)
			l.pump(t, false)
			d.proof.Resources[len(d.proof.Resources)-1].TraceEnd = len(l.traces)
			if receipt.Path != path {
				t.Fatal("actual complete E4e resource used wrong source-confirmed path", id, path, receipt)
			}
			d.checkResource(t, id, lane, r.metadata, traceStart)
			l.ensureSource(t)
			return receipt
		}
	}
}

func (d *scopedE4EDriver) finish(t *testing.T, host, id string, started time.Time, conn *tls.Conn, response *http.Response, m *C.Metadata, done <-chan struct{}, body []byte, err error, traceStart int, pauses int, pauseNS int64) measuredTransferReceipt {
	t.Helper()
	state := conn.ConnectionState()
	local, remote := conn.LocalAddr().String(), conn.RemoteAddr().String()
	_ = response.Body.Close()
	_ = conn.Close()
	select {
	case <-done:
	case <-time.After(time.Second):
		t.Fatal("actual E4e native handler did not settle", id)
	}
	want := d.lab.body
	if host == "proxy-only.example" {
		want = []byte("proxy-only target content")
	}
	if id == "held-original" {
		want = []byte("held original connection content")
	}
	valid := err == nil && response.StatusCode == 200 && response.ContentLength == int64(len(want)) && bytes.Equal(body, want) && len(state.VerifiedChains) == 1
	// Freeze timing at the same real body/native-settle/validation boundary as
	// the existing independent controls. Evidence disk writes are later cost,
	// never padded into default-arm download duration.
	finished := time.Now()
	r := measuredTransferReceipt{ID: id, Host: host, Path: response.Header.Get("X-Lab-Path"), Origin: response.Header.Get("X-Lab-Origin"), Bytes: len(body), SHA256: e4eSHA(body), ElapsedMS: finished.Sub(started).Milliseconds(), ReadPauseCount: pauses, ReadPauseNS: pauseNS}
	bodyFile := id + ".actual-client-body"
	peerCertificateFile := id + ".peer-certificate.der"
	requestDeadline := started.Add(24 * time.Second)
	if id == "held-original" {
		requestDeadline = started.Add(4 * time.Minute)
	}
	d.lab.observeE4EClientBody(id, host, body, state, local, remote, response.StatusCode, response.ContentLength, started, finished, requestDeadline, err == nil)
	if !valid {
		t.Fatal("actual E4e verified complete resource failed", id, err, response.StatusCode, len(body))
	}
	d.lab.confirmServerReceipt(t, r)
	d.proof.Resources = append(d.proof.Resources, scopedE4EResource{ID: id, Host: host, BodyFile: bodyFile, BodySHA256: r.SHA256, BodyBytes: len(body),
		ReadPauseCount: pauses, ReadPauseNS: pauseNS,
		RequestedAddress: m.RemoteAddress(), RuleFingerprint: m.RouteRuleFingerprint, ActualRuleIndex: m.RouteRuleIndex, ActualRuleIndexKnown: m.RouteRuleIndexKnown, Scoped: m.RouteScopedExecution != nil,
		TraceStart: traceStart, TraceEnd: len(d.scope.traces), ActualTLSVersion: state.Version, VerifiedServerName: state.ServerName,
		PeerCertificateSHA256: e4eSHA(state.PeerCertificates[0].Raw), PeerCertificateFile: peerCertificateFile, ApplicationLocal: local, ApplicationRemote: remote,
		StartedUnixNS: started.UnixNano(), FinishedUnixNS: finished.UnixNano(), RequestDeadlineUnixNS: requestDeadline.UnixNano(),
		HTTPStatus: response.StatusCode, HTTPContentLength: response.ContentLength, ResponseEOF: err == nil,
		ActualOriginalTargetSource: m.RouteTargetHostSource, ActualOriginalTargetConfidence: m.RouteTargetHostConfidence, ActualOriginalDNSUntilUnixMS: m.RouteTargetDNSValidUntilUnixMS})
	t.Logf("actual scoped E4e resource id=%s path=%s bytes=%d sha=%s elapsed_ms=%d scoped=%t", id, r.Path, r.Bytes, r.SHA256, r.ElapsedMS, m.RouteScopedExecution != nil)
	return r
}

func (d *scopedE4EDriver) checkResource(t *testing.T, id, lane string, m *C.Metadata, traceStart int) {
	t.Helper()
	l := d.scope
	if lane == "ungranted" {
		if m.RouteScopedExecution != nil || len(l.traces) != traceStart {
			t.Fatal("ungranted same-exit proxy rule borrowed scoped permission", id)
		}
		return
	}
	if m.RouteScopedExecution == nil {
		t.Fatal("authorized resource had no native scoped admission", id)
	}
	terminals, attempt, coreFlow, nativeFlow := 0, "", "", ""
	for _, trace := range l.traces[traceStart:] {
		actualAttempt := trace["attempt_id"].(string)
		if attempt == "" {
			attempt = actualAttempt
		}
		if actualAttempt != attempt {
			t.Fatal("one E4e resource mixed opaque attempts", id)
		}
		if actualCoreFlow, ok := trace["actual_core_flow_identity"].(string); ok {
			actualNativeFlow := trace["actual_native_flow_identity"].(string)
			if coreFlow == "" {
				coreFlow, nativeFlow = actualCoreFlow, actualNativeFlow
			}
			if actualCoreFlow != coreFlow || actualNativeFlow != nativeFlow {
				t.Fatal("E4e progress replaced original private admitted flow", id)
			}
		}
		if trace["kind"] != "transport_closed" {
			continue
		}
		selection, ok := trace["selection"].(*appservice.RuntimeEnhancementTargetSelectionFacts)
		if !ok || selection == nil || trace["actual_core_flow_admitted"] != true || trace["actual_native_flow_retained"] != true || trace["actual_terminal_settled"] != true {
			t.Fatal("complete E4e body lacks original private Core/Native settlement", id, trace)
		}
		trial := selection.ActualAttemptLane == "trial_candidate"
		resource := &d.proof.Resources[len(d.proof.Resources)-1]
		resource.AttemptID, resource.ActualCoreFlowIdentity, resource.ActualNativeFlowIdentity = attempt, coreFlow, nativeFlow
		copySelection := *selection
		resource.ActualSelection = &copySelection
		if trial != (lane == "trial_candidate") || trial && selection.TrialIdentitySHA256 != l.originalTrial.IdentitySHA256 || !trial && selection.TrialIdentitySHA256 != "" {
			t.Fatal("actual E4e candidate/body did not use original finite trial lane", id, selection)
		}
		terminals++
	}
	if terminals != 1 {
		t.Fatal("missing/repeated actual E4e resource completion", id, terminals)
	}
}

func (d *scopedE4EDriver) openHeld(t *testing.T, original string) func() {
	t.Helper()
	started := time.Now()
	conn, response, metadata, done, err := d.connect(t, "download.example", "held-original", "/held", started.Add(4*time.Minute))
	if err != nil {
		t.Fatal("actual pre-consent held TLS/HTTP establishment failed", err)
	}
	first := make([]byte, 1)
	if _, err := io.ReadFull(response.Body, first); err != nil || response.StatusCode != 200 || response.Header.Get("X-Lab-Path") != original || metadata.RouteScopedExecution != nil {
		t.Fatal("pre-consent original held stream acquired unauthorized scope or failed", err)
	}
	if rows := DrainScopedEnhancementTCPOutcomes(64); len(rows) != 0 {
		t.Fatal("default import without consent emitted scoped learning", len(rows))
	}
	return func() {
		d.lab.heldOnce.Do(func() { close(d.lab.releaseHeld) })
		traceStart := len(d.scope.traces)
		rest, err := io.ReadAll(response.Body)
		r := d.finish(t, "download.example", "held-original", started, conn, response, metadata, done, append(first, rest...), err, traceStart, 0, 0)
		d.scope.pump(t, false)
		if r.Path != original || metadata.RouteScopedExecution != nil || len(d.scope.traces) != traceStart {
			t.Fatal("grant/learning replaced or adopted original pre-consent TLS stream")
		}
	}
}
