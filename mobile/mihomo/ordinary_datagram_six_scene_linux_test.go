//go:build linux && netpilot_datagram_lab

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
	"github.com/metacubex/mihomo/tunnel"
	quic "github.com/metacubex/quic-go"
	"github.com/metacubex/quic-go/http3"
	tls "github.com/metacubex/tls"
	pb "github.com/seanbao/netpilot/internal/contract/gen/netpilot/v1"
	"github.com/seanbao/netpilot/internal/controlv1"
	"github.com/seanbao/netpilot/internal/model"
	"google.golang.org/protobuf/encoding/protojson"
	"google.golang.org/protobuf/proto"
)

const ordinarySixSceneEnv = "NETPILOT_ORDINARY_SIX_SCENE_DIR"

// The namespace has no external interface. Documentation-address peers are
// actual bound sockets, not fabricated global metadata or an enhancement grant.
// Host apply/TUN ingress remain fixtures; this is not Android/VPN evidence.
func TestOrdinaryDirectDatagramSixSceneWholeExporter(t *testing.T) {
	if os.Getenv("NETPILOT_ORDINARY_SIX_SCENE_CHILD") == "1" {
		runOrdinaryDatagramSixScenes(t)
		return
	}
	executable, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(t.Context(), 90*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, "unshare", "-Urn", "sh", "-eu", "-c", `ip link set lo up
ip addr add 198.51.100.10/32 dev lo
ip -6 addr add 2001:db8::10/128 dev lo nodad
exec "$@"`, "ordinary-six-scene", executable, "-test.run=^TestOrdinaryDirectDatagramSixSceneWholeExporter$", "-test.v", "-test.timeout=75s")
	cmd.Env = append(os.Environ(), "NETPILOT_ORDINARY_SIX_SCENE_CHILD=1")
	output, err := cmd.CombinedOutput()
	if dir := os.Getenv(ordinarySixSceneEnv); dir != "" {
		// The child created this fresh directory. Never replace an old receipt.
		ordinarySixWrite(t, dir, "native.log", output)
	}
	if err != nil {
		t.Fatalf("isolated ordinary UDP/HTTP3 lab: %v\n%s", err, output)
	}
	t.Logf("%s", output)
}

type ordinarySixSceneLab struct {
	f       enhancementGrantNativeFixture
	buffer  *routeAttemptObservationBuffer
	settled <-chan *tunnel.RouteAttemptObservationWitness
	bridge  ordinaryObservationBridge
	dir     string
	nonce   uint64
	native  map[string]*pb.RuntimeTargetEvent
	targets map[string]*pb.RuntimeTargetIdentity
}

func ordinarySixWrite(t *testing.T, dir, name string, data []byte) {
	t.Helper()
	if dir == "" {
		return
	}
	f, err := os.OpenFile(filepath.Join(dir, name), os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
	if err != nil {
		t.Fatal("fresh unmodified export", name, err)
	}
	_, err = f.Write(data)
	closeErr := f.Close()
	if err != nil || closeErr != nil {
		t.Fatal(name, err, closeErr)
	}
}

func (l *ordinarySixSceneLab) execute(t *testing.T, label string, q *pb.RequestEnvelope) *pb.ExecuteResponse {
	t.Helper()
	v, schema, id, deadline := pb.ProtocolVersion, pb.SchemaFingerprint, "ordinary-six-"+label, time.Now().Add(time.Minute).UnixMilli()
	q.ProtocolVersion, q.SchemaFingerprint, q.RequestId, q.DeadlineUnixMs = &v, &schema, &id, &deadline
	input, err := proto.Marshal(q)
	if err != nil {
		t.Fatal(err)
	}
	output := controlv1.NewExecutor(l.f.service).Execute(t.Context(), input)
	r := new(pb.ResponseEnvelope)
	if err := proto.Unmarshal(output, r); err != nil || r.GetError() != nil || r.GetRequestId() != id || r.GetSchemaFingerprint() != schema {
		t.Fatal(label, err, r.GetError())
	}
	ordinarySixWrite(t, l.dir, label+".request.pb", input)
	ordinarySixWrite(t, l.dir, label+".response.pb", output)
	return r.GetExecute()
}

type ordinarySixSceneRead struct {
	page *pb.ReadRuntimeTargetEvidenceResponse
	rows []*pb.RuntimeTargetEvidenceItem
}

func (l *ordinarySixSceneLab) read(t *testing.T, label string, target *pb.RuntimeTargetIdentity) ordinarySixSceneRead {
	t.Helper()
	before := enhancementGrantNativeConfig(t, l.f.service, l.f.profile.ID)
	q := &pb.RequestEnvelope{Request: &pb.RequestEnvelope_Execute{Execute: &pb.ExecuteRequest{Operation: &pb.ExecuteRequest_ReadRuntimeTargetEvidence{ReadRuntimeTargetEvidence: &pb.ReadRuntimeTargetEvidenceRequest{
		Selector: &pb.ReadRuntimeTargetEvidenceRequest_FirstPage{FirstPage: &pb.RuntimeTargetEvidenceFirstPage{ProfileId: l.f.profile.ID, Target: target, PageSize: 2}}}}}}}
	page := l.execute(t, label, q).GetReadRuntimeTargetEvidence()
	read := ordinarySixSceneRead{page: page}
	for index := 0; ; index++ {
		if index >= 16 || page == nil || !page.ObservationOnly || page.Scope != nil || page.CurrentNetworkVerified || page.ScopeStatus != "native_observation" ||
			page.Offset != uint32(len(read.rows)) || len(page.Items) > 2 || page.SnapshotId != read.page.SnapshotId || page.SnapshotUnixMs != read.page.SnapshotUnixMs ||
			!proto.Equal(page.SourceStateVersion, read.page.SourceStateVersion) || page.ConfigurationRevision != read.page.ConfigurationRevision ||
			page.TotalRetainedItems != read.page.TotalRetainedItems || !proto.Equal(page.SelectedTarget, target) {
			t.Fatal("ordinary captured page continuity/scope", label, page)
		}
		read.rows = append(read.rows, page.Items...)
		if page.Complete {
			if page.NextPageToken != "" || uint32(len(read.rows)) != page.TotalRetainedItems {
				t.Fatal("ordinary complete page coverage", page)
			}
			break
		}
		if len(page.Items) != 2 || page.NextPageToken == "" {
			t.Fatal("ordinary bounded continuation absent", page)
		}
		q = &pb.RequestEnvelope{Request: &pb.RequestEnvelope_Execute{Execute: &pb.ExecuteRequest{Operation: &pb.ExecuteRequest_ReadRuntimeTargetEvidence{ReadRuntimeTargetEvidence: &pb.ReadRuntimeTargetEvidenceRequest{
			Selector: &pb.ReadRuntimeTargetEvidenceRequest_PageToken{PageToken: page.NextPageToken}}}}}}
		page = l.execute(t, fmt.Sprintf("%s-page-%d", label, index+2), q).GetReadRuntimeTargetEvidence()
	}
	for _, item := range read.rows {
		if !item.ObservationOnly || item.ObservationSourceSha256 == "" || item.Target.Epoch != 0 || item.Target.RecentResult != nil || item.Transfer != nil || item.Detail == nil ||
			item.Detail.Level != "" || item.Detail.Summary != nil || item.Detail.Observation != nil || item.Detail.VerificationId != "" {
			t.Fatal("ordinary row became a learned result", label, item)
		}
		raw := item.Detail.RawEvent
		if raw == nil || raw.Transport != "udp" || raw.TargetEpoch != 0 || raw.PlanGeneration != 0 || raw.PlanIdentity != "" || raw.TargetScopeIdentity != "" || raw.TargetScopeEpoch != 0 ||
			raw.RouteSelectionKind != "" || raw.TemporaryRecordId != "" || raw.PersistentRecordId != "" || raw.TransferTrialIdentitySha256 != "" || raw.OriginalAdapter != "DIRECT" {
			t.Fatal("raw native row borrowed execution identity", label, raw)
		}
		if raw.Stage == "started" {
			if raw.DialOutcome != "pending" || raw.ActualAdapter != "" || len(raw.AdapterChain) != 0 {
				t.Fatal("started event borrowed later adapter success", raw)
			}
		} else if raw.ActualAdapter != "DIRECT" || !reflect.DeepEqual(raw.AdapterChain, []string{"DIRECT"}) {
			t.Fatal("actual completed datagram lost literal DIRECT", raw)
		}
		meta := raw.OrdinaryObservation
		if meta == nil || meta.Source == nil || meta.Source.ProfileId != l.f.profile.ID || meta.Source.ProfileContentSha256 != l.f.profile.ContentSHA256 ||
			meta.Source.ConfigurationRevision != before.ConfigurationRevision || meta.Source.Publication.OwnerEpoch != l.f.catalog.Catalog.Source.OwnerEpoch || meta.Uid != nil ||
			meta.Source.IssuedAtUnixMs > raw.StartedUnixNs/1_000_000 || meta.DiagnosticUntilUnixMs != raw.ObservedUnixNs/1_000_000+300000 {
			t.Fatal("original source/deadline/unknown UID changed", label, meta)
		}
		expected := l.native[raw.AttemptId+":"+raw.Stage]
		copy := proto.Clone(raw).(*pb.RuntimeTargetEvent)
		copy.OrdinaryObservation = nil
		if expected == nil || !proto.Equal(expected, copy) || raw.StartedUnixNs <= 1<<53 || raw.ObservedUnixNs < raw.StartedUnixNs {
			t.Fatal("native JSON -> private Core -> whole PB lost exact integer or field", label, raw)
		}
	}
	after := enhancementGrantNativeConfig(t, l.f.service, l.f.profile.ID)
	if before.StateVersion != after.StateVersion || before.ConfigurationRevision != after.ConfigurationRevision {
		t.Fatal("read renewed original source or mutated Core")
	}
	return read
}

func (l *ordinarySixSceneLab) persist(t *testing.T, label, host string, peer netip.AddrPort, exactBytes uint64, began, deadline time.Time) *pb.RuntimeTargetIdentity {
	t.Helper()
	// Echo receipt can precede the sender's WriteTo return. Wait for its
	// actual settled offer before freezing the first batch, under the
	// original socket deadline. The callback cannot replace a missing row.
	awaitOrdinaryTestSettled(t, l.settled, l.buffer, host, peer, int(exactBytes), began.UnixNano(), deadline, label)
	w, err := l.buffer.readWitness(128)
	if err != nil || w == nil || !w.Authentic() || !w.NativeCurrent() {
		t.Fatal("actual retained original pending custody", label, err)
	}
	batch := w.Facts()
	raw, err := json.Marshal(batch)
	if err != nil {
		t.Fatal(err)
	}
	ordinarySixWrite(t, l.dir, label+".native.json", raw)
	var decoded routeAttemptBatch
	if err := json.Unmarshal(raw, &decoded); err != nil || decoded.LastSequence != batch.LastSequence || len(decoded.Entries) != len(batch.Entries) {
		t.Fatal("exact native envelope integers", err)
	}
	matched := 0
	var sources []map[string]any
	for i, row := range w.Rows() {
		if row == nil || !row.Authentic() || decoded.Entries[i].Sequence != batch.Entries[i].Sequence || !reflect.DeepEqual(decoded.Entries[i].Observation, batch.Entries[i].Observation) {
			t.Fatal("private row/decoded JSON mismatch")
		}
		o := row.Facts()
		if o.Host != host || !ordinaryObservationIsNative(o) || o.OriginalAdapter != "DIRECT" {
			t.Fatal("ordinary literal rule borrowed an actor/plan", o)
		}
		if o.Stage == "started" {
			if o.DialOutcome != "pending" || o.ActualAdapter != "" || len(o.AdapterChain) != 0 {
				t.Fatal("first Native event borrowed future connection outcome", o)
			}
		} else if o.ActualAdapter != "DIRECT" || !reflect.DeepEqual(o.AdapterChain, []string{"DIRECT"}) {
			t.Fatal("actual Native datagram lost literal DIRECT", o)
		}
		// Core's real private wrapper enriches only original native match/source
		// custody. The exported Native JSON above remains byte-for-byte raw.
		projected, err := prepareOrdinaryCoreObservation(w, i, currentOrdinaryCoreObservationBinding.Load())
		if err != nil {
			t.Fatal("actual original source projection", label, err)
		}
		var literal ordinaryCoreObservationWitness
		copied := *projected
		if literal.Current() || copied.Current() {
			t.Fatal("literal/copy minted source authority")
		}
		if _, err := json.Marshal(projected); err == nil {
			t.Fatal("private witness serialized as source authority")
		}
		sources = append(sources, map[string]any{"attempt_id": o.AttemptID, "stage": o.Stage, "source": projected.Source(), "native_source": row.SourceFacts()})
		data, err := json.Marshal(projected.Facts().Event)
		expected := new(pb.RuntimeTargetEvent)
		if err != nil || protojson.Unmarshal(data, expected) != nil {
			t.Fatal("native event protobuf decoding", err)
		}
		l.native[o.AttemptID+":"+o.Stage] = expected
		if o.Stage == "settled" {
			x, ok := row.MatchedDatagram()
			if !ok || o.Disposition != "bidirectional_datagram" || o.DialOutcome != "returned_packet_connection" || o.DestinationIP != peer.Addr().String() || o.DestinationPort != peer.Port() ||
				x.PeerIP != peer.Addr().String() || x.PeerPort != peer.Port() || x.SentBytes == 0 || x.ReceivedBytes == 0 || (exactBytes > 0 && (x.SentBytes != exactBytes || x.ReceivedBytes != exactBytes)) {
				t.Fatal("actual matched datagram peer/bytes", label, o, x)
			}
			matched++
		}
	}
	if matched != 1 {
		t.Fatal("one real association must yield exactly one matched datagram", label, matched)
	}
	sourceJSON, err := json.Marshal(sources)
	if err != nil {
		t.Fatal(err)
	}
	ordinarySixWrite(t, l.dir, label+".source.json", sourceJSON)
	ack := testRouteAttemptAck(batch)
	ackJSON, err := json.Marshal(ack)
	if err != nil {
		t.Fatal(err)
	}
	ordinarySixWrite(t, l.dir, label+".pending.json", ackJSON)
	result, err := l.bridge.persist(l.f.service, l.buffer, batch.BufferEpoch, batch.BatchToken, batch.LastSequence)
	if err != nil {
		t.Fatal("original pending persistence", label, err)
	}
	var receipt ordinaryObservationBridgeResult
	if err := json.Unmarshal([]byte(result), &receipt); err != nil || receipt.BufferEpoch != batch.BufferEpoch || receipt.BatchToken != batch.BatchToken || receipt.LastSequence != batch.LastSequence || len(receipt.Rows) != len(batch.Entries) {
		t.Fatal("same pending persistence receipt", err, receipt)
	}
	for i, row := range receipt.Rows {
		if row.Sequence != batch.Entries[i].Sequence || row.Disposition != "accepted" || row.ReasonCode != "ordinary_native_history_only" {
			t.Fatal("ordinary row was not durably accepted", label, row)
		}
	}
	ordinarySixWrite(t, l.dir, label+".persist.json", []byte(result))
	version := enhancementGrantNativeConfig(t, l.f.service, l.f.profile.ID).StateVersion
	replay, err := l.bridge.persist(l.f.service, l.buffer, batch.BufferEpoch, batch.BatchToken, batch.LastSequence)
	var repeated ordinaryObservationBridgeResult
	if err != nil || json.Unmarshal([]byte(replay), &repeated) != nil || len(repeated.Rows) != len(receipt.Rows) || enhancementGrantNativeConfig(t, l.f.service, l.f.profile.ID).StateVersion != version {
		t.Fatal("exact pending retry renewed history", label, err)
	}
	for _, row := range repeated.Rows {
		if row.Disposition != "duplicate" || row.ReasonCode != "ordinary_already_recorded" {
			t.Fatal("pending replay did not stay duplicate", row)
		}
	}
	ordinarySixWrite(t, l.dir, label+".persist-replay.json", []byte(replay))
	l.buffer.mu.Lock()
	stillPending := l.buffer.pending.Load() == w.pending
	l.buffer.mu.Unlock()
	if !stillPending {
		t.Fatal("persistence swallowed Host ACK ownership")
	}
	target := &pb.RuntimeTargetIdentity{Kind: "domain", Value: host, Port: uint32(peer.Port()), Protocol: "udp", Family: "any"}
	page := l.read(t, label, target)
	found := false
	for _, item := range page.rows {
		meta := item.Detail.RawEvent.OrdinaryObservation
		if item.Detail.RawEvent.AttemptId == batch.Entries[len(batch.Entries)-1].Observation.AttemptID && meta.MatchedDatagram {
			if meta.PeerIp != peer.Addr().String() || meta.PeerPort != uint32(peer.Port()) || meta.SentBytes == 0 || meta.ReceivedBytes == 0 || (exactBytes > 0 && (meta.SentBytes != exactBytes || meta.ReceivedBytes != exactBytes)) {
				t.Fatal("whole protobuf changed actual peer/counters", meta)
			}
			found = true
		}
	}
	if !found {
		t.Fatal("whole public page lost original matched row")
	}
	if _, err := l.buffer.ack(ack); err != nil || w.NativeCurrent() {
		t.Fatal("exact original Host ACK retirement", err)
	}
	if replay, err := l.buffer.ack(ack); err != nil || !replay.Replayed {
		t.Fatal("exact ACK replay", err)
	}
	l.targets[host] = target
	return target
}

func (l *ordinarySixSceneLab) noNewAssociation(t *testing.T, label string) {
	t.Helper()
	batch, err := l.buffer.read(128)
	if err != nil || len(batch.Entries) != 0 || batch.BatchToken != "" {
		t.Fatal("held association created another Native event", label, err, batch)
	}
}

func (l *ordinarySixSceneLab) clear(t *testing.T, label string, target *pb.RuntimeTargetIdentity) {
	t.Helper()
	read := l.read(t, label+"-before", target)
	page := read.page
	if len(read.rows) == 0 {
		t.Fatal("clear requires original nonempty history")
	}
	command := &pb.ClearRuntimeTargetEvidenceRequest{ProfileId: page.ProfileId, ExpectedConfigurationRevision: page.ConfigurationRevision, ObservationOnly: true,
		ExpectedObservationSourceSha256: read.rows[0].ObservationSourceSha256, ExpectedStateVersion: proto.Clone(page.SourceStateVersion).(*pb.StateVersion), Target: target}
	payload, err := controlv1.CanonicalMutationPayload(command)
	if err != nil {
		t.Fatal(err)
	}
	digest := sha256.Sum256(payload)
	created, expires := time.Now().Add(-time.Minute).UnixMilli(), time.Now().Add(time.Hour).UnixMilli()
	l.nonce++
	q := &pb.RequestEnvelope{MutationRef: &pb.MutationRef{LogicalId: fmt.Sprintf("m1:%d:%d:%032x", created, expires, l.nonce), Operation: pb.Operation_OPERATION_CLEAR_RUNTIME_TARGET_EVIDENCE,
		PayloadFingerprint: fmt.Sprintf("sha256:%x", digest), CreatedUnixMs: created, ExpiresUnixMs: expires},
		Request: &pb.RequestEnvelope_Execute{Execute: &pb.ExecuteRequest{Operation: &pb.ExecuteRequest_ClearRuntimeTargetEvidence{ClearRuntimeTargetEvidence: command}}}}
	result := l.execute(t, label, q).GetClearRuntimeTargetEvidence()
	if result.GetMutation().GetState() != pb.MutationState_MUTATION_STATE_COMMITTED || !result.GetResult().GetObservationOnly() || result.GetResult().GetTargetEpoch() != 0 ||
		result.GetResult().GetPreviousTargetEpoch() != 0 || result.GetResult().GetScopeEpoch() != 0 || result.GetResult().GetAppliesToNewConnections() || result.GetResult().GetObservationSourceSha256() == command.ExpectedObservationSourceSha256 {
		t.Fatal("public history clear minted execution or reused old subject", result)
	}
	replay := l.execute(t, label+"-replay", proto.Clone(q).(*pb.RequestEnvelope)).GetClearRuntimeTargetEvidence()
	if !proto.Equal(result, replay) {
		t.Fatal("exact public clear replay changed committed receipt")
	}
}

func runOrdinaryDatagramSixScenes(t *testing.T) {
	dir := os.Getenv(ordinarySixSceneEnv)
	if dir != "" {
		if !filepath.IsAbs(dir) || filepath.Clean(dir) != dir {
			t.Fatal("clean absolute fresh output directory required")
		}
		if err := os.Mkdir(dir, 0700); err != nil {
			t.Fatal("fresh absent output directory required", err)
		}
	}
	socks := newScopedSOCKSFixture(t)
	yaml := strings.Replace(scopedSOCKSYAML(t, socks), "rules:\n  - DOMAIN,direct.example,DIRECT\n  - DOMAIN,blocked.example,REJECT\n  - MATCH,Review",
		"rules:\n  - DOMAIN,echo4.example,DIRECT\n  - DOMAIN,echo6.example,DIRECT\n  - DOMAIN,quic.example,DIRECT\n  - DOMAIN,quic-invalid.example,DIRECT\n  - MATCH,REJECT", 1)
	if !strings.Contains(yaml, "DOMAIN,echo4.example,DIRECT") {
		t.Fatal("literal fixture template mismatch")
	}
	f := newEnhancementGrantNativeFixtureWithYAMLStrategy(t, yaml, "RUNTIME_STRATEGY_BALANCED")
	planning := scopedEnhancementDNSPlanning(t, f) // actual owner/DNS capture; no grant or actor
	config := enhancementGrantNativeConfig(t, f.service, f.profile.ID)
	buffer, err := newRouteAttemptObservationBuffer(512)
	if err != nil {
		t.Fatal(err)
	}
	completed := make(chan *tunnel.RouteAttemptObservationWitness, routeAttemptBatchLimit)
	if err := tunnel.SetRouteAttemptWitnessObserver(func(w *tunnel.RouteAttemptObservationWitness) {
		buffer.offerWitness(w)
		notifyOrdinaryTestSettled(completed, w)
	}); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = tunnel.SetRouteAttemptWitnessObserver(routeAttemptObservations.offerWitness) })
	prior := currentOrdinaryCoreObservationBinding.Load()
	t.Cleanup(func() { currentOrdinaryCoreObservationBinding.Store(prior) })
	l := &ordinarySixSceneLab{f: f, buffer: buffer, settled: completed, dir: dir, nonce: 85000, native: map[string]*pb.RuntimeTargetEvent{}, targets: map[string]*pb.RuntimeTargetIdentity{}}
	install := ordinaryObservationInstall{Profile: planning.Profile, ConfigurationRevision: config.ConfigurationRevision, ArtifactSHA256: f.catalog.Catalog.Source.ArtifactSHA256,
		OwnerEpoch: f.catalog.Catalog.Source.OwnerEpoch, MinimumStateVersion: config.StateVersion,
		Network: model.RuntimeNetworkContextObservation{AndroidNetworkGeneration: 7, Revision: 3, Transport: "wifi", IPv4Available: true, IPv6Available: true, DNSEpoch: 2, RouteEpoch: 1}}
	encoded, err := json.Marshal(install)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := l.bridge.bind(f.service, string(encoded)); err != nil {
		t.Fatal("original Host apply/source before first actual business", err)
	}
	scopedMigrationIngress(t)
	for _, tc := range []struct{ host, family, address, label string }{{"echo4.example", "udp4", "198.51.100.10:0", "ipv4"}, {"echo6.example", "udp6", "[2001:db8::10]:0", "ipv6"}} {
		server, err := net.ListenPacket(tc.family, tc.address)
		if err != nil {
			t.Fatal("real isolated dual-stack origin", err)
		}
		defer server.Close()
		_ = server.SetDeadline(time.Now().Add(10 * time.Second))
		served := make(chan string, 3)
		go func() {
			for i := 0; i < 3; i++ {
				data := make([]byte, 512)
				n, from, err := server.ReadFrom(data)
				if err != nil {
					served <- "error:" + err.Error()
					return
				}
				served <- string(data[:n])
				_, _ = server.WriteTo(data[:n], from)
			}
		}()
		peer := server.LocalAddr().(*net.UDPAddr).AddrPort()
		front := datagramIngress(t, tc.host, peer) // actual packet ingress only
		for i, phase := range []string{"cold", "repeat"} {
			client, err := net.Dial("udp4", front.LocalAddr().String())
			if err != nil {
				t.Fatal(err)
			}
			defer client.Close() // reserve both real source ports through all checks
			payload := []byte(tc.host + ":" + phase)
			exchange := func() (time.Time, time.Time) {
				began := time.Now()
				deadline := began.Add(3 * time.Second)
				if err := client.SetDeadline(deadline); err != nil {
					t.Fatal(err)
				}
				if _, err := client.Write(payload); err != nil {
					t.Fatal(err)
				}
				data := make([]byte, 512)
				n, err := client.Read(data)
				if err != nil || !bytes.Equal(data[:n], payload) || <-served != string(payload) {
					t.Fatal("one original actual echo payload", err)
				}
				return began, deadline
			}
			began, deadline := exchange()
			l.persist(t, tc.label+"-"+phase, tc.host, peer, uint64(len(payload)), began, deadline)
			if i == 0 {
				exchange() // same association: another business packet, not another sample
				l.noNewAssociation(t, tc.label+"-held-repeat")
			}
		}
		page := l.read(t, tc.label+"-two-associations", l.targets[tc.host])
		matched := 0
		for _, row := range page.rows {
			if row.Detail.RawEvent.OrdinaryObservation.MatchedDatagram {
				matched++
			}
		}
		if matched != 2 {
			t.Fatal("two new ordinary associations cannot collapse or mint epoch", tc.label, matched)
		}
	}
	runOrdinarySixQUIC(t, l)
	for _, host := range []string{"echo4.example", "echo6.example", "quic-invalid.example"} {
		l.clear(t, host+"-clear", l.targets[host])
	}
	grants, err := f.service.ReadEnhancementGrants(t.Context(), f.profile.ID)
	if err != nil || len(grants.Slots) != 0 || installedScopedEnhancements.Load() != nil || socks.tcpConnects.Load() != 0 || socks.httpRequests.Load() != 0 {
		t.Fatal("ordinary six scenes acquired consent/actor or borrowed proxy", err, grants)
	}
	proof, err := json.MarshalIndent(map[string]any{"producer": "TestOrdinaryDirectDatagramSixSceneWholeExporter", "schema_fingerprint": pb.SchemaFingerprint,
		"scenes": []string{"ipv4-cold", "ipv4-repeat", "ipv6-cold", "ipv6-repeat", "quic", "quic-certificate-mismatch"}, "ordinary_only": true,
		"enhancement_grant_count": 0, "target_epoch": 0, "core_health_promoted": false, "scope": "isolated Linux actual DIRECT UDP4/6/HTTP3 plus private Native/Core whole PB; fixture Host/TUN, not Android VPN or remote path"}, "", "  ")
	if err != nil {
		t.Fatal(err)
	}
	ordinarySixWrite(t, dir, "provenance.json", proof)
}

func runOrdinarySixQUIC(t *testing.T, l *ordinarySixSceneLab) {
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	certificate := &x509.Certificate{SerialNumber: big.NewInt(1), Subject: pkix.Name{CommonName: "quic.example"}, DNSNames: []string{"quic.example"},
		NotBefore: time.Now().Add(-time.Minute), NotAfter: time.Now().Add(time.Hour), KeyUsage: x509.KeyUsageDigitalSignature,
		ExtKeyUsage: []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth}, BasicConstraintsValid: true}
	der, err := x509.CreateCertificate(rand.Reader, certificate, certificate, &key.PublicKey, key)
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
	body := bytes.Repeat([]byte("complete HTTP/3 content through the actual native UDP path\n"), 8192)
	var requests atomic.Int32
	ids := make(chan string, 2)
	started, resume := make(chan struct{}), make(chan struct{})
	var once sync.Once
	release := func() { once.Do(func() { close(resume) }) }
	t.Cleanup(release)
	server := &http3.Server{TLSConfig: &tls.Config{Certificates: []tls.Certificate{{Certificate: [][]byte{der}, PrivateKey: key}}, MinVersion: tls.VersionTLS13}, Handler: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		requests.Add(1)
		if r.ProtoMajor != 3 || r.TLS == nil || r.TLS.ServerName != "quic.example" || r.URL.Path != "/complete" || r.Method != http.MethodGet || r.Header.Get("Cookie") != "" || r.Header.Get("Authorization") != "" {
			t.Error("actual original HTTP3 method/identity")
		}
		id := r.Header.Get("X-Lab-Request")
		ids <- id
		w.Header().Set("X-Lab-Request", id)
		w.Header().Set("Content-Length", fmt.Sprint(len(body)))
		_, _ = w.Write(body[:4096])
		w.(http.Flusher).Flush()
		if id == "quic-held-complete" {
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
		return quic.DialAddr(ctx, front.LocalAddr().String(), cfg, qcfg)
	}}
	t.Cleanup(func() { _ = transport.Close() })
	client := &http.Client{Transport: transport, Timeout: 10 * time.Second}
	get := func(id string) *http.Response {
		req, err := http.NewRequest(http.MethodGet, "https://quic.example/complete", nil)
		if err != nil {
			t.Fatal(err)
		}
		req.Header.Set("X-Lab-Request", id)
		r, err := client.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		if r.StatusCode != http.StatusOK || r.ProtoMajor != 3 || r.TLS == nil || !r.TLS.HandshakeComplete || len(r.TLS.VerifiedChains) == 0 || r.TLS.ServerName != "quic.example" ||
			r.Header.Get("X-Lab-Request") != id || <-ids != id {
			t.Fatal("actual TLS/HTTP3 verified identity")
		}
		return r
	}
	var resources []map[string]any
	complete := func(id string, r *http.Response, prefix []byte) {
		rest, err := io.ReadAll(io.LimitReader(r.Body, int64(len(body)-len(prefix)+1)))
		_ = r.Body.Close()
		got := append(prefix, rest...)
		if err != nil || !bytes.Equal(got, body) || len(got) != len(body) {
			t.Fatal("complete original HTTP3 bytes/hash", id, err)
		}
		resources = append(resources, map[string]any{"id": id, "protocol": r.Proto, "bytes": len(got), "sha256": fmt.Sprintf("%x", sha256.Sum256(got)),
			"certificate_sha256": fmt.Sprintf("%x", sha256.Sum256(r.TLS.PeerCertificates[0].Raw)), "verified_tls": true})
	}
	began := time.Now()
	complete("quic-cold-complete", get("quic-cold-complete"), nil)
	l.persist(t, "quic", "quic.example", peer, 0, began, began.Add(client.Timeout))
	held := get("quic-held-complete")
	defer held.Body.Close()
	<-started
	prefix := make([]byte, 4096)
	if _, err := io.ReadFull(held.Body, prefix); err != nil || !bytes.Equal(prefix, body[:4096]) {
		t.Fatal("held actual response prefix", err)
	}
	l.noNewAssociation(t, "quic-held")
	l.clear(t, "quic-clear-while-held", l.targets["quic.example"])
	release()
	complete("quic-held-complete", held, prefix)
	l.noNewAssociation(t, "quic-held-after-clear")
	badFront := datagramIngress(t, "quic-invalid.example", peer)
	badTransport := &http3.Transport{TLSClientConfig: &tls.Config{RootCAs: roots, MinVersion: tls.VersionTLS13}, Dial: func(ctx context.Context, _ string, cfg *tls.Config, qcfg *quic.Config) (*quic.Conn, error) {
		return quic.DialAddr(ctx, badFront.LocalAddr().String(), cfg, qcfg)
	}}
	t.Cleanup(func() { _ = badTransport.Close() })
	badClient := &http.Client{Transport: badTransport, Timeout: 5 * time.Second}
	began = time.Now()
	response, err := badClient.Get("https://quic-invalid.example/complete")
	if response != nil {
		_ = response.Body.Close()
	}
	if err == nil || !strings.Contains(err.Error(), "certificate") || !strings.Contains(err.Error(), "quic-invalid.example") || requests.Load() != 2 {
		t.Fatal("wrong-name certificate must fail before another HTTP request", err, requests.Load())
	}
	l.persist(t, "quic-certificate-mismatch", "quic-invalid.example", peer, 0, began, began.Add(badClient.Timeout))
	proof, err := json.MarshalIndent(map[string]any{"complete_resources": resources, "server_request_count": requests.Load(), "negative_tls_error": err.Error(),
		"business_requests_replayed": false, "held_connection_survived_history_clear": true, "core_passive_layer": "ordinary_matched_datagram_only",
		"core_tls_or_http_success": false, "scope": "isolated actual UDP/QUIC/HTTP3; application TLS proof stays outside passive Core history"}, "", "  ")
	if err != nil {
		t.Fatal(err)
	}
	ordinarySixWrite(t, l.dir, "quic-proof.json", proof)
}
