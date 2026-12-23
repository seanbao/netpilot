package mihomo

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"net"
	"net/netip"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/metacubex/mihomo/component/nat"
	"github.com/metacubex/mihomo/tunnel"
	"github.com/seanbao/netpilot/internal/appservice"
	pb "github.com/seanbao/netpilot/internal/contract/gen/netpilot/v1"
	"github.com/seanbao/netpilot/internal/controlv1"
	"github.com/seanbao/netpilot/internal/model"
	"google.golang.org/protobuf/proto"
)

func fullOrdinaryAttempt(tb testing.TB) tunnel.RouteAttemptObservation {
	tb.Helper()
	var event tunnel.RouteAttemptObservation
	fields := reflect.ValueOf(&event).Elem()
	for i := range fields.NumField() {
		field := fields.Field(i)
		switch field.Kind() {
		case reflect.String:
			field.SetString(fields.Type().Field(i).Name + ":雪\n\"")
		case reflect.Bool:
			field.SetBool(true)
		case reflect.Uint16, reflect.Uint32, reflect.Uint64:
			field.SetUint(uint64(100 + i))
		case reflect.Int64:
			field.SetInt(1_800_000_000_000_000_000 + int64(i))
		case reflect.Slice:
			if fields.Type().Field(i).Name != "AdapterChain" {
				tb.Fatalf("fixture must cover %s", fields.Type().Field(i).Name)
			}
			field.Set(reflect.ValueOf([]string{"京", "Proxy:Group", "DIRECT"}))
		default:
			tb.Fatalf("fixture must cover %s", fields.Type().Field(i).Name)
		}
	}
	return event
}

func TestOrdinaryAttemptConversionMatchesJSON(t *testing.T) {
	malformed := fullOrdinaryAttempt(t)
	malformed.Host = "example\xff\xfe"
	malformed.AdapterChain = []string{"node\xff\xfe", ""}
	for name, observation := range map[string]tunnel.RouteAttemptObservation{
		"all fields":      fullOrdinaryAttempt(t),
		"zero values":     {},
		"empty chain":     {AdapterChain: []string{}},
		"malformed UTF-8": malformed,
	} {
		t.Run(name, func(t *testing.T) {
			wire, err := json.Marshal(observation)
			if err != nil {
				t.Fatal(err)
			}
			var want appservice.RuntimeTargetEvent
			if err := json.Unmarshal(wire, &want); err != nil {
				t.Fatal(err)
			}
			got := runtimeTargetEventFromDetachedAttempt(observation)
			gotFields, wantFields := reflect.ValueOf(got), reflect.ValueOf(want)
			for i := range gotFields.NumField() {
				if !reflect.DeepEqual(gotFields.Field(i).Interface(), wantFields.Field(i).Interface()) {
					t.Errorf("%s = %v, legacy JSON = %v", gotFields.Type().Field(i).Name,
						gotFields.Field(i).Interface(), wantFields.Field(i).Interface())
				}
			}
		})
	}
}

var benchmarkOrdinaryAttemptEvent appservice.RuntimeTargetEvent

func BenchmarkOrdinaryAttemptConversion(b *testing.B) {
	observation := fullOrdinaryAttempt(b)
	b.Run("JSON", func(b *testing.B) {
		b.ReportAllocs()
		for b.Loop() {
			wire, err := json.Marshal(observation)
			if err != nil {
				b.Fatal(err)
			}
			var event appservice.RuntimeTargetEvent
			if err := json.Unmarshal(wire, &event); err != nil {
				b.Fatal(err)
			}
			benchmarkOrdinaryAttemptEvent = event
		}
	})
	b.Run("Typed", func(b *testing.B) {
		b.ReportAllocs()
		for b.Loop() {
			benchmarkOrdinaryAttemptEvent = runtimeTargetEventFromDetachedAttempt(observation)
		}
	})
}

// A reply reaching the caller does not join the producer's successful send
// return. Notify only after the original private row offer has completed; the
// channel is a test synchronization boundary, never a Core observation input.
func notifyOrdinaryTestSettled(completed chan<- *tunnel.RouteAttemptObservationWitness, witness *tunnel.RouteAttemptObservationWitness) {
	if witness == nil {
		return
	}
	select {
	case completed <- witness:
	default:
	}
}

// Each client must start a real new native source-key association. An unused
// OS socket may reuse a port whose old native sender is still alive; retain
// rejected sockets until cleanup so allocation cannot choose that port again.
func dialFreshOrdinaryTestUDP(t *testing.T, destination string, deadline time.Time) net.Conn {
	t.Helper()
	table, ok := tunnel.NatTable().(*nat.Table)
	if !ok {
		t.Fatalf("actual native source read port unavailable: %T", tunnel.NatTable())
	}
	var unused []net.Conn
	t.Cleanup(func() {
		for _, socket := range unused {
			_ = socket.Close()
		}
	})
	var allocations []string
	dialer := net.Dialer{Deadline: deadline}
	for attempt := 0; attempt < 32; attempt++ {
		if !time.Now().Before(deadline) {
			t.Fatalf("fresh real socket allocation exhausted original deadline: %v", allocations)
		}
		client, err := dialer.Dial("udp4", destination)
		if err != nil {
			t.Fatalf("actual socket allocation failed within original deadline: %v; allocations=%v", err, allocations)
		}
		if err := client.SetDeadline(deadline); err != nil {
			_ = client.Close()
			t.Fatal(err)
		}
		sender, state, exists := table.LoadNativeSource(client.LocalAddr().String())
		allocations = append(allocations, fmt.Sprintf("source=%s nativeExists=%t sender=%T state=%T", client.LocalAddr(), exists, sender, state))
		if !exists {
			if !time.Now().Before(deadline) {
				_ = client.Close()
				t.Fatalf("fresh real socket allocation exhausted original deadline: %v", allocations)
			}
			t.Logf("fresh native association socket selected; allocations=%v", allocations)
			return client
		}
		// No request has been sent. Close only this unused client at cleanup;
		// never delete, close or replace the existing native sender or its key.
		unused = append(unused, client)
	}
	t.Fatalf("fresh real socket allocation exceeded 32 attempts within original deadline: %v", allocations)
	return nil
}

func ordinaryTestNativeSourceDiagnostic(source string) string {
	table, ok := tunnel.NatTable().(*nat.Table)
	if !ok {
		return fmt.Sprintf("source=%s nativeSourceReadPortUnavailable=%T", source, tunnel.NatTable())
	}
	sender, state, exists := table.LoadNativeSource(source)
	return fmt.Sprintf("source=%s nativeExists=%t sender=%T state=%T", source, exists, sender, state)
}

func awaitOrdinaryTestSettled(t *testing.T, completed <-chan *tunnel.RouteAttemptObservationWitness, buffer *routeAttemptObservationBuffer, host string, peer netip.AddrPort, bodyBytes int, notBefore int64, deadline time.Time, nativeBefore string) {
	t.Helper()
	var notes []string
	fail := func(reason string) {
		t.Helper()
		t.Fatalf("%s; %s peer=%s bytes=%d offered=%d droppedContended=%d droppedCapacity=%d droppedInvalid=%d callbacks=%v", reason, nativeBefore, peer, bodyBytes,
			buffer.offered.Load(), buffer.droppedContended.Load(), buffer.droppedCapacity.Load(), buffer.droppedInvalid.Load(), notes)
	}
	remaining := time.Until(deadline)
	if remaining <= 0 {
		fail("original socket deadline ended before native settled offer completed")
	}
	timer := time.NewTimer(remaining)
	defer timer.Stop()
	for {
		select {
		case witness := <-completed:
			if !time.Now().Before(deadline) {
				fail("original socket deadline ended before native settled offer completed")
			}
			facts := witness.Facts()
			matched, ok := witness.MatchedDatagram()
			if len(notes) < 16 {
				notes = append(notes, fmt.Sprintf("stage=%s disposition=%s host=%s destination=%s:%d authentic=%t matched=%t peer=%s:%d bytes=%d/%d startDeltaNS=%d",
					facts.Stage, facts.Disposition, facts.Host, facts.DestinationIP, facts.DestinationPort, witness.Authentic(), ok,
					matched.PeerIP, matched.PeerPort, matched.SentBytes, matched.ReceivedBytes, facts.StartedUnixNS-notBefore))
			}
			if facts.StartedUnixNS >= notBefore && facts.Host == host &&
				facts.Stage == "settled" && facts.Disposition == "bidirectional_datagram" && ok &&
				matched.PeerIP == peer.Addr().Unmap().String() && matched.PeerPort == peer.Port() &&
				matched.SentBytes > 0 && matched.ReceivedBytes > 0 &&
				(bodyBytes == 0 || matched.SentBytes == uint64(bodyBytes) && matched.ReceivedBytes == uint64(bodyBytes)) {
				return
			}
		case <-timer.C:
			fail("actual matching native settled offer did not complete within original socket deadline")
		}
	}
}

// True native DIRECT sockets and original private pending custody. The TUN
// lifecycle and Host apply context are fixtures, not Android/JNI/VPN proof.
func TestOrdinaryNativeDirectUDPToCoreWholeHistory(t *testing.T) {
	for _, family := range []string{"udp4", "udp6"} {
		t.Run(family, func(t *testing.T) {
			buffer, err := newRouteAttemptObservationBuffer(512)
			if err != nil {
				t.Fatal(err)
			}
			completed := make(chan *tunnel.RouteAttemptObservationWitness, routeAttemptBatchLimit)
			if err = tunnel.SetRouteAttemptWitnessObserver(func(w *tunnel.RouteAttemptObservationWitness) {
				buffer.offerWitness(w)
				notifyOrdinaryTestSettled(completed, w)
			}); err != nil {
				t.Fatal(err)
			}
			t.Cleanup(func() { _ = tunnel.SetRouteAttemptWitnessObserver(routeAttemptObservations.offerWitness) })
			f := newEnhancementGrantNativeFixtureWithYAML(t, strings.Replace(enhancementGrantNativeYAML, "direct.example", "ordinary.example", 1))
			planning := scopedEnhancementDNSPlanning(t, f) // no Confirm, grant or actor
			config := enhancementGrantNativeConfig(t, f.service, f.profile.ID)
			network := model.RuntimeNetworkContextObservation{AndroidNetworkGeneration: 7, Revision: 3, Transport: "wifi", IPv4Available: true, IPv6Available: true, DNSEpoch: 2, RouteEpoch: 1}
			prior := currentOrdinaryCoreObservationBinding.Load()
			t.Cleanup(func() { currentOrdinaryCoreObservationBinding.Store(prior) })
			install := ordinaryObservationInstall{Profile: planning.Profile, ConfigurationRevision: config.ConfigurationRevision, Network: network,
				OwnerEpoch: f.catalog.Catalog.Source.OwnerEpoch, ArtifactSHA256: f.catalog.Catalog.Source.ArtifactSHA256, MinimumStateVersion: config.StateVersion}
			encodedInstall, err := json.Marshal(install)
			if err != nil {
				t.Fatal(err)
			}
			bridge := &ordinaryObservationBridge{}
			if _, err := bridge.bind(f.service, string(encodedInstall)); err != nil {
				t.Fatal("primitive original Host binding", err)
			}
			binding := currentOrdinaryCoreObservationBinding.Load()
			_, err = bindOrdinaryCoreObservationForService(planning.Profile, config.ConfigurationRevision, network, f.service)
			if err != nil {
				t.Fatal("original Host apply context", err)
			}
			identical, err := bindOrdinaryCoreObservationForService(planning.Profile, config.ConfigurationRevision, network, f.service)
			if err != nil || identical != binding {
				t.Fatal("identical bind renewed source", err)
			}
			scopedMigrationIngress(t)
			address := "127.0.0.1:0"
			if family == "udp6" {
				address = "[::1]:0"
			}
			server, err := net.ListenPacket(family, address)
			if err != nil {
				t.Fatal("required actual dual-stack local socket", err)
			}
			defer server.Close()
			serverErr := make(chan error, 2)
			go func() {
				p := make([]byte, 256)
				for i := 0; i < 2; i++ {
					_ = server.SetReadDeadline(time.Now().Add(3 * time.Second))
					n, peer, e := server.ReadFrom(p)
					if e == nil {
						_, e = server.WriteTo(p[:n], peer)
					}
					serverErr <- e
					if e != nil {
						return
					}
				}
			}()
			destination := server.LocalAddr().(*net.UDPAddr).AddrPort()
			front := scopedUDPActualIngress(t, "ordinary.example", destination)
			socketStarted := time.Now()
			socketDeadline := socketStarted.Add(3 * time.Second)
			client := dialFreshOrdinaryTestUDP(t, front.LocalAddr().String(), socketDeadline)
			defer client.Close()
			payload := []byte("unchanged native DIRECT full ordinary body")
			nativeBefore := ordinaryTestNativeSourceDiagnostic(client.LocalAddr().String())
			t.Log(nativeBefore)
			if _, err = client.Write(payload); err != nil {
				t.Fatal(err)
			}
			p := make([]byte, 256)
			n, err := client.Read(p)
			if err != nil || string(p[:n]) != string(payload) {
				t.Fatal("actual original response", err)
			}
			if err := <-serverErr; err != nil {
				t.Fatal(err)
			}
			awaitOrdinaryTestSettled(t, completed, buffer, "ordinary.example", destination, len(payload), socketStarted.UnixNano(), socketDeadline, nativeBefore)
			// Other producers legitimately share this existing pending ring. An
			// untrusted diagnostic row cannot authenticate itself or lend source
			// custody, and must not block the current original socket row.
			other := testRouteAttemptEvent("mixed-legacy")
			other.PlanIdentity, other.PlanGeneration = "separate-issued-plan", 1
			buffer.offer(other)
			batch, err := buffer.readWitness(128)
			if err != nil || batch == nil {
				t.Fatal("original private pending custody", err)
			}
			if batch.NativeCurrent() {
				t.Fatal("unknown other row borrowed whole batch authenticity")
			}
			var witness *ordinaryCoreObservationWitness
			for i, row := range batch.Rows() {
				if row.Facts().Disposition != "bidirectional_datagram" {
					continue
				}
				witness, err = prepareOrdinaryCoreObservation(batch, i, binding)
				if err != nil {
					t.Fatal("private original source projection", err)
				}
			}
			if witness == nil || witness.Source().NetworkContext != network {
				t.Fatal("actual settled row missing")
			}
			facts := witness.Facts()
			if facts.Event.RuleType != "Domain" || facts.Event.RuleProviderName != "" || facts.Event.RuleProviderRevision != "" {
				t.Fatalf("actual Native DOMAIN source became inferred/unknown history metadata: %+v", facts.Event)
			}
			if facts.UID != nil || !facts.MatchedDatagram || facts.PeerIP != destination.Addr().String() || facts.PeerPort != destination.Port() ||
				facts.SentBytes != uint64(len(payload)) || facts.ReceivedBytes != uint64(len(payload)) || facts.Event.OriginalAdapter != "DIRECT" || facts.Event.PlanIdentity != "" {
				t.Fatal("original identity/counts changed or authority minted", facts)
			}
			literal, copied := &ordinaryCoreObservationWitness{}, *witness
			if literal.Current() || copied.Current() {
				t.Fatal("literal/copy authenticated source")
			}
			if _, err = json.Marshal(witness); err == nil {
				t.Fatal("serialized private witness")
			}
			result, err := f.service.ReportRuntimeOrdinaryTargetObservations(t.Context(), []appservice.RuntimeOrdinaryTargetObservationWitness{witness}, time.Now())
			if err != nil || result.AcceptedCount != 1 {
				t.Fatal("actual private native -> durable Core", result, err)
			}
			if len(result.Receipts) != 1 || result.Receipts[0].Target == nil {
				t.Fatal("actual Core normalized target absent")
			}
			pending := batch.Facts()
			if _, err := bridge.persist(f.service, buffer, pending.BufferEpoch, pending.BatchToken+"wrong", pending.LastSequence); err == nil {
				t.Fatal("foreign pending identity accepted")
			}
			target := *result.Receipts[0].Target
			v, fingerprint, id, deadline := pb.ProtocolVersion, pb.SchemaFingerprint, "ordinary-actual-"+family, time.Now().Add(time.Minute).UnixMilli()
			q := &pb.RequestEnvelope{ProtocolVersion: &v, SchemaFingerprint: &fingerprint, RequestId: &id, DeadlineUnixMs: &deadline,
				Request: &pb.RequestEnvelope_Execute{Execute: &pb.ExecuteRequest{Operation: &pb.ExecuteRequest_ReadRuntimeTargetEvidence{ReadRuntimeTargetEvidence: &pb.ReadRuntimeTargetEvidenceRequest{
					Selector: &pb.ReadRuntimeTargetEvidenceRequest_FirstPage{FirstPage: &pb.RuntimeTargetEvidenceFirstPage{ProfileId: f.profile.ID, PageSize: 2,
						Target: &pb.RuntimeTargetIdentity{Kind: string(target.Kind), Value: target.Value, Port: uint32(target.Port), Protocol: string(target.Protocol), Family: string(target.Family)}}}}}}}}
			request, err := proto.Marshal(q)
			if err != nil {
				t.Fatal(err)
			}
			response := controlv1.NewExecutor(f.service).Execute(context.Background(), request)
			r := new(pb.ResponseEnvelope)
			if err := proto.Unmarshal(response, r); err != nil || r.GetError() != nil {
				t.Fatal("whole OP142", err, r.GetError())
			}
			page := r.GetExecute().GetReadRuntimeTargetEvidence()
			if page == nil || !page.ObservationOnly || page.Scope != nil || page.CurrentNetworkVerified || page.ScopeStatus != "native_observation" || len(page.Items) != 1 {
				t.Fatal("raw observation became learning scope or disappeared", page)
			}
			item := page.Items[0]
			meta := item.GetDetail().GetRawEvent().GetOrdinaryObservation()
			if item.GetDetail().GetRawEvent().RuleType != facts.Event.RuleType || item.GetDetail().GetRawEvent().RuleProviderName != "" || item.GetDetail().GetRawEvent().RuleProviderRevision != "" {
				t.Fatal("whole ordinary history projection lost actual Native type or invented a provider", item)
			}
			if !item.ObservationOnly || item.ObservationSourceSha256 == "" || item.Target.Epoch != 0 || item.Transfer != nil || item.Target.RecentResult != nil ||
				meta == nil || meta.Uid != nil || !meta.MatchedDatagram || meta.PeerIp != facts.PeerIP || meta.PeerPort != uint32(facts.PeerPort) || meta.SentBytes != facts.SentBytes || meta.ReceivedBytes != facts.ReceivedBytes ||
				meta.Source.IssuedAtUnixMs != witness.Source().IssuedAtUnixMS || meta.Source.ValidUntilUnixMs != witness.Source().ValidUntilUnixMS || meta.DiagnosticUntilUnixMs != facts.Event.ObservedUnixNS/1_000_000+300000 {
				t.Fatal("whole raw identity/bytes/deadlines changed", item)
			}
			if result, err = f.service.ReportRuntimeOrdinaryTargetObservations(t.Context(), []appservice.RuntimeOrdinaryTargetObservationWitness{witness}, time.Now()); err != nil || result.DuplicateCount != 1 {
				t.Fatal("exact durable duplicate", result, err)
			}
			persisted, err := bridge.persist(f.service, buffer, pending.BufferEpoch, pending.BatchToken, pending.LastSequence)
			if err != nil {
				t.Fatal("primitive mixed pending persistence", err)
			}
			var receipt ordinaryObservationBridgeResult
			if err := json.Unmarshal([]byte(persisted), &receipt); err != nil || len(receipt.Rows) != len(pending.Entries) {
				t.Fatal("bounded exact row classification", err, receipt)
			}
			if receipt.Rows[len(receipt.Rows)-1].Disposition != "other" {
				t.Fatal("ordinary bridge swallowed legacy producer", receipt)
			}
			buffer.mu.Lock()
			stillPending := buffer.pending.Load() == batch.pending
			buffer.mu.Unlock()
			if !stillPending {
				t.Fatal("ordinary bridge prematurely ACKed shared batch")
			}
			versionBeforeReplay := enhancementGrantNativeConfig(t, f.service, f.profile.ID).StateVersion
			if _, err := bridge.persist(f.service, buffer, pending.BufferEpoch, pending.BatchToken, pending.LastSequence); err != nil {
				t.Fatal("same original pending bridge retry", err)
			}
			if enhancementGrantNativeConfig(t, f.service, f.profile.ID).StateVersion != versionBeforeReplay {
				t.Fatal("bridge retry renewed or duplicated original history")
			}
			// Other ordinary stages legitimately advanced the durable version.
			current := enhancementGrantNativeConfig(t, f.service, f.profile.ID)
			updated, err := f.service.ListRuntimeTargetEvidencePage(t.Context(), appservice.RuntimeTargetPageRequest{First: &appservice.RuntimeTargetPageFirst{ProfileID: f.profile.ID, Target: &target, PageSize: 2}}, time.Now())
			if err != nil || len(updated.Items) == 0 {
				t.Fatal("updated exact clear subject", err)
			}
			// Capture a real fresh whole read after the additional ordinary stages
			// were durably saved. The exported read and following clear must join
			// the same state/subject, not a patched older response header.
			response = controlv1.NewExecutor(f.service).Execute(context.Background(), request)
			freshRead := new(pb.ResponseEnvelope)
			if err := proto.Unmarshal(response, freshRead); err != nil || freshRead.GetError() != nil {
				t.Fatal("fresh whole read", err, freshRead.GetError())
			}
			freshPage := freshRead.GetExecute().GetReadRuntimeTargetEvidence()
			if freshPage == nil || len(freshPage.Items) == 0 || freshPage.SourceStateVersion.Generation != current.StateVersion.Generation || freshPage.Items[0].ObservationSourceSha256 != updated.Items[0].ObservationSourceSHA256 {
				t.Fatal("fresh wire source differs", freshPage)
			}
			clearCommand := &pb.ClearRuntimeTargetEvidenceRequest{ProfileId: page.ProfileId, ExpectedConfigurationRevision: page.ConfigurationRevision,
				ObservationOnly: true, ExpectedObservationSourceSha256: updated.Items[0].ObservationSourceSHA256,
				ExpectedStateVersion: &pb.StateVersion{Lineage: current.StateVersion.Lineage, Generation: current.StateVersion.Generation},
				Target:               proto.Clone(item.Target.Target).(*pb.RuntimeTargetIdentity)}
			clearPayload, err := controlv1.CanonicalMutationPayload(clearCommand)
			if err != nil {
				t.Fatal(err)
			}
			digest := sha256.Sum256(clearPayload)
			created, expires := time.Now().Add(-time.Minute).UnixMilli(), time.Now().Add(time.Hour).UnixMilli()
			clearID := "ordinary-clear-" + family
			cq := &pb.RequestEnvelope{ProtocolVersion: &v, SchemaFingerprint: &fingerprint, RequestId: &clearID, DeadlineUnixMs: &deadline,
				MutationRef: &pb.MutationRef{LogicalId: fmt.Sprintf("m1:%d:%d:%032x", created, expires, 64001), Operation: pb.Operation_OPERATION_CLEAR_RUNTIME_TARGET_EVIDENCE,
					PayloadFingerprint: fmt.Sprintf("sha256:%x", digest), CreatedUnixMs: created, ExpiresUnixMs: expires},
				Request: &pb.RequestEnvelope_Execute{Execute: &pb.ExecuteRequest{Operation: &pb.ExecuteRequest_ClearRuntimeTargetEvidence{ClearRuntimeTargetEvidence: clearCommand}}}}
			clearRequest, err := proto.Marshal(cq)
			if err != nil {
				t.Fatal(err)
			}
			executor := controlv1.NewExecutor(f.service)
			clearResponse := executor.Execute(t.Context(), clearRequest)
			cr := new(pb.ResponseEnvelope)
			if err := proto.Unmarshal(clearResponse, cr); err != nil || cr.GetError() != nil {
				t.Fatal("actual public ordinary clear journal", err, cr.GetError())
			}
			clear := cr.GetExecute().GetClearRuntimeTargetEvidence()
			if clear.GetMutation().GetState() != pb.MutationState_MUTATION_STATE_COMMITTED || !clear.GetResult().GetObservationOnly() || clear.GetResult().GetTargetEpoch() != 0 ||
				clear.GetResult().GetScopeEpoch() != 0 || clear.GetResult().GetAppliesToNewConnections() || clear.GetResult().GetObservationSourceSha256() == item.ObservationSourceSha256 {
				t.Fatal("ordinary clear created an execution epoch or lost consequence", clear)
			}
			replay := new(pb.ResponseEnvelope)
			if err := proto.Unmarshal(executor.Execute(t.Context(), clearRequest), replay); err != nil || !proto.Equal(clear, replay.GetExecute().GetClearRuntimeTargetEvidence()) {
				t.Fatal("public exact clear replay", err, replay)
			}
			if result, err = f.service.ReportRuntimeOrdinaryTargetObservations(t.Context(), []appservice.RuntimeOrdinaryTargetObservationWitness{witness}, time.Now()); err != nil || result.RejectedCount != 1 {
				t.Fatal("cleared original pending result revived history", result, err)
			}
			if dir := os.Getenv("NETPILOT_ORDINARY_NATIVE_HISTORY_DIR"); dir != "" {
				if err := os.MkdirAll(dir, 0700); err != nil {
					t.Fatal(err)
				}
				for suffix, bytes := range map[string][]byte{"request.pb": request, "response.pb": response, "clear.request.pb": clearRequest, "clear.response.pb": clearResponse} {
					file, err := os.OpenFile(filepath.Join(dir, family+"."+suffix), os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
					if err != nil {
						t.Fatal("whole current fresh capture", err)
					}
					_, err = file.Write(bytes)
					closeErr := file.Close()
					if err != nil || closeErr != nil {
						t.Fatal(err, closeErr)
					}
				}
			}
			changed := network
			changed.Metered = !network.Metered
			successor, err := bindOrdinaryCoreObservation(planning.Profile, config.ConfigurationRevision, changed)
			if err != nil || successor == binding || witness.Current() {
				t.Fatal("new context revived original source", err)
			}
			if _, err := prepareOrdinaryCoreObservation(batch, 0, successor); err == nil {
				t.Fatal("late binding relabeled older row")
			}
			// History clear/source withdrawal cannot migrate or close an already
			// established ordinary association. Only a new original datagram is
			// sent here: the first payload is not replayed by a fallback path.
			second := []byte("same existing association after history/source change")
			if _, err = client.Write(second); err != nil {
				t.Fatal(err)
			}
			n, err = client.Read(p)
			if err != nil || string(p[:n]) != string(second) {
				t.Fatal("source change interrupted existing native association", err)
			}
			if err := <-serverErr; err != nil {
				t.Fatal(err)
			}
			if _, err := buffer.ack(testRouteAttemptAck(batch.Facts())); err != nil || batch.NativeCurrent() {
				t.Fatal("exact ACK retirement", err)
			}
		})
	}
}
