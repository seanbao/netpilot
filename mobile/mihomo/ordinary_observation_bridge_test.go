package mihomo

import (
	"context"
	"encoding/json"
	"errors"
	"net"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/metacubex/mihomo/common/ruleauthority"
	"github.com/metacubex/mihomo/tunnel"
	"github.com/seanbao/netpilot/internal/appservice"
	"github.com/seanbao/netpilot/internal/model"
)

// Only the retained TUN and packet ingress are host fixtures. Positive rows
// below come from real literal DIRECT sockets and the original private native
// recorder; no enhancement Confirm, lease, selection, probe or DTO is used.
type ordinaryBridgeTestFixture struct {
	f       enhancementGrantNativeFixture
	bridge  *ordinaryObservationBridge
	buffer  *routeAttemptObservationBuffer
	install ordinaryObservationInstall
	binding *ordinaryCoreObservationBinding
	settled chan *tunnel.RouteAttemptObservationWitness
}

func newOrdinaryBridgeTestFixture(t *testing.T) ordinaryBridgeTestFixture {
	t.Helper()
	prior := currentOrdinaryCoreObservationBinding.Load()
	t.Cleanup(func() { currentOrdinaryCoreObservationBinding.Store(prior) })
	f := newEnhancementGrantNativeFixtureWithYAML(t, strings.Replace(enhancementGrantNativeYAML, "direct.example", "ordinary.example", 1))
	planning := scopedEnhancementDNSPlanning(t, f)
	config := enhancementGrantNativeConfig(t, f.service, f.profile.ID)
	install := ordinaryObservationInstall{Profile: planning.Profile, ConfigurationRevision: config.ConfigurationRevision,
		ArtifactSHA256: f.catalog.Catalog.Source.ArtifactSHA256, OwnerEpoch: f.catalog.Catalog.Source.OwnerEpoch, MinimumStateVersion: config.StateVersion,
		Network: model.RuntimeNetworkContextObservation{AndroidNetworkGeneration: 7, Revision: 3, Transport: "wifi", IPv4Available: true, IPv6Available: true, DNSEpoch: 2, RouteEpoch: 1}}
	bridge := &ordinaryObservationBridge{}
	if _, err := bridge.bind(f.service, ordinaryBridgeJSON(t, install)); err != nil {
		t.Fatal("actual Core artifact and original Native owner/DNS bind", err)
	}
	binding := currentOrdinaryCoreObservationBinding.Load()
	if binding == nil || binding.service != f.service || !binding.current() {
		t.Fatal("original binding was not privately retained")
	}
	buffer := testRouteAttemptBuffer(t, routeAttemptBufferCapacity)
	settled := make(chan *tunnel.RouteAttemptObservationWitness, routeAttemptBatchLimit)
	if err := tunnel.SetRouteAttemptWitnessObserver(func(w *tunnel.RouteAttemptObservationWitness) {
		buffer.offerWitness(w)
		notifyOrdinaryTestSettled(settled, w)
	}); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = tunnel.SetRouteAttemptWitnessObserver(routeAttemptObservations.offerWitness) })
	return ordinaryBridgeTestFixture{f: f, bridge: bridge, buffer: buffer, install: install, binding: binding, settled: settled}
}

func ordinaryBridgeJSON(t *testing.T, value any) string {
	t.Helper()
	encoded, err := json.Marshal(value)
	if err != nil {
		t.Fatal(err)
	}
	return string(encoded)
}

// Each call has an independent real association/peer; this can capture rows
// on both sides of a source withdrawal without replaying the first packet.
func ordinaryBridgeActualUDP(t *testing.T, fixture ordinaryBridgeTestFixture) {
	t.Helper()
	scopedMigrationIngress(t)
	server, err := net.ListenPacket("udp4", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = server.Close() })
	finished := make(chan error, 1)
	go func() {
		_ = server.SetReadDeadline(time.Now().Add(3 * time.Second))
		packet := make([]byte, 256)
		n, peer, e := server.ReadFrom(packet)
		if e == nil {
			_, e = server.WriteTo(packet[:n], peer)
		}
		finished <- e
	}()
	destination := server.LocalAddr().(*net.UDPAddr).AddrPort()
	front := scopedUDPActualIngress(t, "ordinary.example", destination)
	socketStarted := time.Now()
	socketDeadline := socketStarted.Add(3 * time.Second)
	client := dialFreshOrdinaryTestUDP(t, front.LocalAddr().String(), socketDeadline)
	t.Cleanup(func() { _ = client.Close() })
	body := []byte("bridge original literal DIRECT full UDP body")
	nativeBefore := ordinaryTestNativeSourceDiagnostic(client.LocalAddr().String())
	t.Log(nativeBefore)
	if _, err = client.Write(body); err != nil {
		t.Fatal(err)
	}
	reply := make([]byte, 256)
	n, err := client.Read(reply)
	if err != nil || string(reply[:n]) != string(body) {
		t.Fatal("actual DIRECT body changed", err)
	}
	if err := <-finished; err != nil {
		t.Fatal("actual original peer", err)
	}
	awaitOrdinaryTestSettled(t, fixture.settled, fixture.buffer, "ordinary.example", destination, len(body), socketStarted.UnixNano(), socketDeadline, nativeBefore)
}

func ordinaryBridgePending(t *testing.T, b *routeAttemptObservationBuffer) *RouteAttemptObservationBatchWitness {
	t.Helper()
	w, err := b.readWitness(routeAttemptBatchLimit)
	if err != nil || w == nil {
		t.Fatal("existing exact pending batch missing", err)
	}
	return w
}

func ordinaryBridgePersist(t *testing.T, x ordinaryBridgeTestFixture, batch *RouteAttemptObservationBatchWitness) ordinaryObservationBridgeResult {
	t.Helper()
	facts := batch.Facts()
	encoded, err := x.bridge.persist(x.f.service, x.buffer, facts.BufferEpoch, facts.BatchToken, facts.LastSequence)
	if err != nil {
		t.Fatal("exact ordinary batch persistence", err)
	}
	var result ordinaryObservationBridgeResult
	if err := json.Unmarshal([]byte(encoded), &result); err != nil {
		t.Fatal(err)
	}
	if result.BufferEpoch != facts.BufferEpoch || result.BatchToken != facts.BatchToken || result.LastSequence != facts.LastSequence || len(result.Rows) != len(facts.Entries) {
		t.Fatal("receipt lost exact original pending identity", result)
	}
	for i, row := range result.Rows {
		if row.Sequence != facts.Entries[i].Sequence {
			t.Fatal("receipt changed original row order", i, row)
		}
	}
	ordinaryBridgeAssertPending(t, x.buffer, batch)
	return result
}

func ordinaryBridgeAssertPending(t *testing.T, buffer *routeAttemptObservationBuffer, batch *RouteAttemptObservationBatchWitness) {
	t.Helper()
	again := ordinaryBridgePending(t, buffer)
	if again.pending != batch.pending || !reflect.DeepEqual(again.Facts(), batch.Facts()) {
		t.Fatal("ordinary bridge ACKed, consumed, or changed exact shared pending batch")
	}
}

func ordinaryBridgeAssertNoHistory(t *testing.T, x ordinaryBridgeTestFixture, before model.StateVersion) {
	t.Helper()
	config := enhancementGrantNativeConfig(t, x.f.service, x.f.profile.ID)
	page, err := x.f.service.ListRuntimeTargetEvidencePage(t.Context(), appservice.RuntimeTargetPageRequest{First: &appservice.RuntimeTargetPageFirst{ProfileID: x.f.profile.ID}}, time.Now())
	if err != nil || len(page.Items) != 0 || page.Scope != nil || config.StateVersion != before {
		t.Fatal("untrusted observation created history/learning or a durable write", err, page, config.StateVersion, before)
	}
}

func TestOrdinaryObservationBridgeBindingRejectsMismatchedSubjects(t *testing.T) {
	x := newOrdinaryBridgeTestFixture(t)
	before := enhancementGrantNativeConfig(t, x.f.service, x.f.profile.ID).StateVersion
	created := x.binding.createdUnixNS
	for _, tc := range []struct {
		name string
		edit func(*ordinaryObservationInstall)
	}{
		{"profile", func(v *ordinaryObservationInstall) { v.Profile.ID += "-other" }},
		{"profile-content", func(v *ordinaryObservationInstall) { v.Profile.ContentSHA256 = "sha256:" + strings.Repeat("a", 64) }},
		{"configuration", func(v *ordinaryObservationInstall) { v.ConfigurationRevision = "sha256:" + strings.Repeat("b", 64) }},
		{"artifact", func(v *ordinaryObservationInstall) { v.ArtifactSHA256 = "sha256:" + strings.Repeat("c", 64) }},
		{"minimum-missing", func(v *ordinaryObservationInstall) { v.MinimumStateVersion = model.StateVersion{} }},
		{"minimum-newer", func(v *ordinaryObservationInstall) { v.MinimumStateVersion.Generation++ }},
		{"minimum-lineage", func(v *ordinaryObservationInstall) { v.MinimumStateVersion.Lineage = "s1:" + strings.Repeat("f", 32) }},
		{"owner", func(v *ordinaryObservationInstall) { v.OwnerEpoch += "-other" }},
		{"android-network", func(v *ordinaryObservationInstall) { v.Network.AndroidNetworkGeneration++ }},
		{"network-revision", func(v *ordinaryObservationInstall) { v.Network.Revision++ }},
		{"dns-epoch", func(v *ordinaryObservationInstall) { v.Network.DNSEpoch++ }},
		{"route-epoch-missing", func(v *ordinaryObservationInstall) { v.Network.RouteEpoch = 0 }},
		{"unknown-transport", func(v *ordinaryObservationInstall) { v.Network.Transport = "unknown" }},
		{"no-address-family", func(v *ordinaryObservationInstall) { v.Network.IPv4Available, v.Network.IPv6Available = false, false }},
	} {
		t.Run(tc.name, func(t *testing.T) {
			input := x.install
			tc.edit(&input)
			if response, err := x.bridge.bind(x.f.service, ordinaryBridgeJSON(t, input)); err == nil || response != "" {
				t.Fatal("mismatched binding accepted", response, err)
			}
			if currentOrdinaryCoreObservationBinding.Load() != x.binding || x.binding.createdUnixNS != created || !x.binding.current() {
				t.Fatal("rejected subject replaced/renewed original binding")
			}
		})
	}
	ordinaryBridgeAssertNoHistory(t, x, before)
}

func TestOrdinaryObservationBridgeStrictJSONAndUnavailableSource(t *testing.T) {
	x := newOrdinaryBridgeTestFixture(t)
	valid := ordinaryBridgeJSON(t, x.install)
	for name, input := range map[string]string{
		"empty": "", "too-large": strings.Repeat(" ", 8193), "malformed": "{", "wrong-kind": "[]", "null": "null",
		"unknown":         strings.TrimSuffix(valid, "}") + `,"caller_current":true}`,
		"nested-unknown":  strings.Replace(valid, `"network":{`, `"network":{"caller_current":true,`, 1),
		"trailing-object": valid + " {}", "trailing-value": valid + " true", "trailing-junk": valid + "!",
	} {
		t.Run(name, func(t *testing.T) {
			if response, err := x.bridge.bind(x.f.service, input); err == nil || response != "" {
				t.Fatal("ambiguous serialized binding accepted", response, err)
			}
			if currentOrdinaryCoreObservationBinding.Load() != x.binding {
				t.Fatal("malformed input replaced private binding")
			}
		})
	}
	for _, kind := range []string{"missing-owner", "missing-dns", "revoked-dns"} {
		t.Run(kind, func(t *testing.T) {
			operations.Lock()
			owner, dns := currentRouteAuthorityOwner.Load(), dnsCapture
			switch kind {
			case "missing-owner":
				currentRouteAuthorityOwner.Store(nil)
			case "missing-dns":
				dnsCapture = nil
			case "revoked-dns":
				dns.revoked.Store(true)
			}
			operations.Unlock()
			t.Cleanup(func() {
				operations.Lock()
				currentRouteAuthorityOwner.Store(owner)
				dnsCapture = dns
				dns.revoked.Store(false)
				operations.Unlock()
			})
			if _, err := x.bridge.bind(x.f.service, valid); err == nil {
				t.Fatal("missing original owner/DNS accepted")
			}
		})
	}
	x.bridge.mu.Lock()
	if _, err := x.bridge.bind(x.f.service, valid); err == nil {
		t.Error("contended bridge accepted")
	}
	x.bridge.mu.Unlock()
	if _, err := x.bridge.bind(nil, valid); err == nil {
		t.Fatal("nil Core service accepted")
	}
	var absent *ordinaryObservationBridge
	if _, err := absent.bind(x.f.service, valid); err == nil {
		t.Fatal("nil bridge accepted")
	}
	t.Run("closed-core-service", func(t *testing.T) {
		if err := x.f.service.Close(); err != nil {
			t.Fatal(err)
		}
		if response, err := x.bridge.bind(x.f.service, valid); err == nil || response != "" {
			t.Fatal("closed Core's readable snapshot minted a new binding", response, err)
		}
		if currentOrdinaryCoreObservationBinding.Load() != x.binding {
			t.Fatal("rejected closed Core replaced original native binding")
		}
	})
}

func TestOrdinaryObservationBridgeIdenticalBindNeverRenews(t *testing.T) {
	x := newOrdinaryBridgeTestFixture(t)
	ordinaryBridgeActualUDP(t, x)
	batch := ordinaryBridgePending(t, x.buffer)
	var original *ordinaryCoreObservationWitness
	for i, row := range batch.Rows() {
		if row.Facts().Disposition == "bidirectional_datagram" {
			var err error
			original, err = prepareOrdinaryCoreObservation(batch, i, x.binding)
			if err != nil {
				t.Fatal(err)
			}
		}
	}
	if original == nil || !original.Current() {
		t.Fatal("real original DIRECT settled witness missing")
	}
	source, facts, created := original.Source(), original.Facts(), x.binding.createdUnixNS
	for i := 0; i < 3; i++ {
		if _, err := x.bridge.bind(x.f.service, ordinaryBridgeJSON(t, x.install)+" \n\t"); err != nil {
			t.Fatal("identical binding", err)
		}
		if currentOrdinaryCoreObservationBinding.Load() != x.binding || x.binding.createdUnixNS != created || original.Source() != source || !reflect.DeepEqual(original.Facts(), facts) || !original.Current() {
			t.Fatal("same binding rebased original actor/time/deadline/facts")
		}
	}
	copyBinding, copyBatch, copyRow, copyWitness := *x.binding, *batch, *batch.Rows()[0], *original
	if copyBinding.current() || copyBatch.NativeCurrent() || copyRow.Authentic() || copyWitness.Current() {
		t.Fatal("private value copy minted observation custody")
	}
	if _, err := prepareOrdinaryCoreObservation(&copyBatch, 0, x.binding); err == nil {
		t.Fatal("copied pending batch authenticated")
	}
	if _, err := json.Marshal(original); err == nil || json.Unmarshal([]byte(`{}`), &copyWitness) == nil {
		t.Fatal("Core observation witness could be serialized/restored")
	}
	if _, err := json.Marshal(batch); err == nil || json.Unmarshal([]byte(`{}`), &copyBatch) == nil {
		t.Fatal("pending batch could be serialized/restored")
	}
	// Even the actual original facts, labels and timestamps cannot mint a
	// second private row through the diagnostic JSON compatibility lane.
	before := enhancementGrantNativeConfig(t, x.f.service, x.f.profile.ID).StateVersion
	var detached routeAttemptBatch
	if err := json.Unmarshal([]byte(ordinaryBridgeJSON(t, batch.Facts())), &detached); err != nil {
		t.Fatal(err)
	}
	reconstructed := testRouteAttemptBuffer(t, routeAttemptBufferCapacity)
	for _, row := range detached.Entries {
		reconstructed.offer(row.Observation)
	}
	dtoFixture := x
	dtoFixture.buffer = reconstructed
	dtoResult := ordinaryBridgePersist(t, dtoFixture, ordinaryBridgePending(t, reconstructed))
	for _, row := range dtoResult.Rows {
		if row.Disposition != "rejected" || row.ReasonCode != "ordinary_source_unavailable" {
			t.Fatal("actual serialized facts borrowed original private custody", row)
		}
	}
	ordinaryBridgeAssertNoHistory(t, x, before)
	ordinaryBridgeAssertPending(t, x.buffer, batch)
	result := ordinaryBridgePersist(t, x, batch)
	for _, row := range result.Rows {
		if row.Disposition != "accepted" || row.ReasonCode != "ordinary_native_history_only" {
			t.Fatal("original current real row not admitted as history-only", row)
		}
	}
	ClearOrdinaryRouteObservation(x.install.OwnerEpoch + "-stale")
	if !original.Current() {
		t.Fatal("foreign teardown revoked current binding")
	}
	ClearOrdinaryRouteObservation(x.install.OwnerEpoch)
	if original.Current() || currentOrdinaryCoreObservationBinding.Load() != nil {
		t.Fatal("exact teardown left old private observation current")
	}
	ordinaryBridgeAssertPending(t, x.buffer, batch)
}

// Interleave the producer's operations lock after Core has read the real
// native row. Holding it through the next check makes the race deterministic.
type contendedOrdinaryWitness struct {
	*ordinaryCoreObservationWitness
	lockAfterRead int
	locked        bool
}

func (w *contendedOrdinaryWitness) Facts() appservice.RuntimeOrdinaryTargetObservationFacts {
	facts := w.ordinaryCoreObservationWitness.Facts()
	w.lockAfterRead--
	if w.lockAfterRead == 0 {
		operations.Lock()
		w.locked = true
	}
	return facts
}

func TestOrdinaryPersistenceContentionAcrossCommit(t *testing.T) {
	for _, tc := range []struct {
		name          string
		lockAfterRead int
	}{
		{"before save", 1},
		{"after save", 2},
	} {
		t.Run(tc.name, func(t *testing.T) {
			x := newOrdinaryBridgeTestFixture(t)
			ordinaryBridgeActualUDP(t, x)
			batch := ordinaryBridgePending(t, x.buffer)
			original, err := prepareOrdinaryCoreObservation(batch, 0, x.binding)
			if err != nil {
				t.Fatal(err)
			}
			w := &contendedOrdinaryWitness{ordinaryCoreObservationWitness: original, lockAfterRead: tc.lockAfterRead}
			report := func() (appservice.RuntimeTargetReportResult, error) {
				return x.f.service.ReportRuntimeOrdinaryTargetObservations(t.Context(), []appservice.RuntimeOrdinaryTargetObservationWitness{w}, time.Now())
			}
			result, err := report()
			if !w.locked {
				t.Fatal("Core never read the original witness")
			}
			operations.Unlock()
			if !errors.Is(err, appservice.ErrRuntimeOrdinaryObservationBusy) || len(result.Receipts) != 0 {
				t.Fatalf("busy original source must retain the batch without a receipt: %+v, %v", result, err)
			}
			ordinaryBridgeAssertPending(t, x.buffer, batch)
			result, err = report()
			if err != nil || len(result.Receipts) != 1 {
				t.Fatal(result, err)
			}
			want := "accepted"
			if tc.lockAfterRead == 2 {
				want = "duplicate"
			}
			if got := result.Receipts[0].Disposition; got != want {
				t.Fatalf("retry of the original row = %q, want %q", got, want)
			}
		})
	}
}

func TestOrdinaryObservationBridgeBusyPreservesOriginalPendingForRetry(t *testing.T) {
	for _, kind := range []string{"operations", "row-ring"} {
		t.Run(kind, func(t *testing.T) {
			x := newOrdinaryBridgeTestFixture(t)
			ordinaryBridgeActualUDP(t, x)
			batch := ordinaryBridgePending(t, x.buffer)
			before := enhancementGrantNativeConfig(t, x.f.service, x.f.profile.ID).StateVersion
			created := x.binding.createdUnixNS
			var index = -1
			for i, row := range batch.Rows() {
				if row.Facts().Disposition == "bidirectional_datagram" {
					index = i
				}
			}
			if index < 0 {
				t.Fatal("actual original matched row absent")
			}
			original, err := prepareOrdinaryCoreObservation(batch, index, x.binding)
			if err != nil || !original.Current() {
				t.Fatal("original privately retained current row", err)
			}
			source, facts := original.Source(), original.Facts()
			if kind == "operations" {
				operations.Lock()
				pending := batch.Facts()
				encoded, e := x.bridge.persistForHost(x.f.service, x.buffer, pending.BufferEpoch, pending.BatchToken, pending.LastSequence)
				_, wrongToken := x.bridge.persistForHost(x.f.service, x.buffer, pending.BufferEpoch, "wrong", pending.LastSequence)
				operations.Unlock()
				var retry ordinaryObservationBridgeResult
				if e != nil || json.Unmarshal([]byte(encoded), &retry) != nil || !retry.Retry || retry.Rows != nil ||
					retry.BufferEpoch != pending.BufferEpoch || retry.BatchToken != pending.BatchToken || retry.LastSequence != pending.LastSequence {
					t.Fatal("busy original source was terminally discarded/accepted", encoded, e)
				}
				if !errors.Is(wrongToken, appservice.ErrRuntimeOrdinaryTargetObservation) {
					t.Fatal("busy original source hid a foreign token", wrongToken)
				}
			} else {
				// The producer lock no longer guards an already frozen row.
				// Even a concurrent read-only Native operation must not turn
				// that immutable original into an unsuccessful source check.
				operations.RLock()
				x.buffer.mu.Lock()
				current := original.Current()
				same, e := prepareOrdinaryCoreObservation(batch, index, x.binding)
				x.buffer.mu.Unlock()
				operations.RUnlock()
				if !current || e != nil || same.row != original.row || same.Source() != source || !reflect.DeepEqual(same.Facts(), facts) {
					t.Fatal("producer activity blocked or changed the frozen original", e)
				}
			}
			ordinaryBridgeAssertPending(t, x.buffer, batch)
			ordinaryBridgeAssertNoHistory(t, x, before)
			if !original.Current() || original.Source() != source || !reflect.DeepEqual(original.Facts(), facts) || x.binding.createdUnixNS != created {
				t.Fatal("same original row retry rebased its source or facts")
			}
			result := ordinaryBridgePersist(t, x, batch)
			for _, row := range result.Rows {
				if row.Disposition != "accepted" || row.ReasonCode != "ordinary_native_history_only" {
					t.Fatal("released original source did not persist same pending facts", row)
				}
			}
			if _, err := x.buffer.ack(testRouteAttemptAck(batch.Facts())); err != nil {
				t.Fatal(err)
			}
			if original.Current() || batch.NativeCurrent() || batch.rowNativeCurrent(index) {
				t.Fatal("original witness outlived the exact batch ACK")
			}
		})
	}
}

func TestOrdinaryObservationBridgeIngressBusyKeepsOriginalHistory(t *testing.T) {
	x := newOrdinaryBridgeTestFixture(t)
	// A concurrent match publication may hold the index while the synchronous real ingress
	// callback runs. It must not make the original private source disappear.
	if err := tunnel.SetRouteAttemptWitnessObserver(func(w *tunnel.RouteAttemptObservationWitness) {
		nativeTargetMatchRetention.mu.Lock()
		x.buffer.offerWitness(w)
		nativeTargetMatchRetention.mu.Unlock()
		notifyOrdinaryTestSettled(x.settled, w)
	}); err != nil {
		t.Fatal(err)
	}
	ordinaryBridgeActualUDP(t, x)
	before := enhancementGrantNativeConfig(t, x.f.service, x.f.profile.ID).StateVersion
	raw, err := x.buffer.read(routeAttemptBatchLimit)
	if err != nil {
		t.Fatal(err)
	}
	publicBefore := ordinaryBridgeJSON(t, raw)
	nativeTargetMatchRetention.mu.Lock()
	encoded, busyErr := x.bridge.persist(x.f.service, x.buffer, raw.BufferEpoch, raw.BatchToken, raw.LastSequence)
	forHost, hostErr := x.bridge.persistForHost(x.f.service, x.buffer, raw.BufferEpoch, raw.BatchToken, raw.LastSequence)
	nativeTargetMatchRetention.mu.Unlock()
	if encoded != "" || !errors.Is(busyErr, appservice.ErrRuntimeOrdinaryObservationBusy) || errors.Is(busyErr, context.DeadlineExceeded) {
		t.Fatal("busy original source lost its distinct retry reason", encoded, busyErr)
	}
	var deferred ordinaryObservationBridgeResult
	if hostErr != nil || json.Unmarshal([]byte(forHost), &deferred) != nil || !deferred.Retry || deferred.Rows != nil ||
		deferred.BufferEpoch != raw.BufferEpoch || deferred.BatchToken != raw.BatchToken || deferred.LastSequence != raw.LastSequence {
		t.Fatal("JNI lost the exact pending identity or emitted a receipt", hostErr)
	}
	ordinaryBridgeAssertNoHistory(t, x, before)
	batch := ordinaryBridgePending(t, x.buffer)
	if ordinaryBridgeJSON(t, batch.Facts()) != publicBefore {
		t.Fatal("recovering private custody changed public observations or pending identity")
	}
	// Once retained, unrelated capture eviction cannot make the same pending
	// occurrence lose its source on the bridge's next read.
	nativeTargetMatchRetention.mu.Lock()
	for _, row := range batch.Rows() {
		if observed := nativeObservedTargetMatches[row.SourceFacts().MatchReference]; observed != nil {
			nativeTargetMatchRetention.remove(observed)
		}
	}
	nativeTargetMatchRetention.mu.Unlock()
	result := ordinaryBridgePersist(t, x, batch)
	if len(result.Rows) == 0 {
		t.Fatal("real original request produced no ordinary rows")
	}
	for _, row := range result.Rows {
		if row.Disposition != "accepted" || row.ReasonCode != "ordinary_native_history_only" {
			t.Fatal("ingress contention permanently discarded original history", row)
		}
	}
	page, err := x.f.service.ListRuntimeTargetEvidencePage(t.Context(), appservice.RuntimeTargetPageRequest{First: &appservice.RuntimeTargetPageFirst{ProfileID: x.f.profile.ID}}, time.Now())
	if err != nil || len(page.Items) != 1 || page.Scope != nil {
		t.Fatal("same original request absent from ordinary target history", err, page)
	}
}

func TestOrdinaryObservationBridgeIngressRetiredSourceDoesNotWaitForControl(t *testing.T) {
	x := newOrdinaryBridgeTestFixture(t)
	if err := tunnel.SetRouteAttemptWitnessObserver(func(w *tunnel.RouteAttemptObservationWitness) {
		nativeTargetMatchRetention.mu.Lock()
		x.buffer.offerWitness(w)
		nativeTargetMatchRetention.mu.Unlock()
		notifyOrdinaryTestSettled(x.settled, w)
	}); err != nil {
		t.Fatal(err)
	}
	ordinaryBridgeActualUDP(t, x)
	before := enhancementGrantNativeConfig(t, x.f.service, x.f.profile.ID).StateVersion
	raw, err := x.buffer.read(routeAttemptBatchLimit)
	if err != nil {
		t.Fatal(err)
	}
	finish := ruleauthority.Begin(ruleauthority.Proxies)
	finish() // A real stable publication retires the original source.
	nativeTargetMatchRetention.mu.Lock()
	encoded, err := x.bridge.persist(x.f.service, x.buffer, raw.BufferEpoch, raw.BatchToken, raw.LastSequence)
	nativeTargetMatchRetention.mu.Unlock()
	if err != nil {
		t.Fatal("retired source kept the shared batch waiting for control", err)
	}
	var result ordinaryObservationBridgeResult
	if err := json.Unmarshal([]byte(encoded), &result); err != nil || len(result.Rows) != len(raw.Entries) {
		t.Fatal("retired source lost exact row receipts", err, result)
	}
	for _, row := range result.Rows {
		if row.Disposition != "rejected" || row.ReasonCode != "ordinary_source_unavailable" {
			t.Fatal("retired source inherited a newer publication", row)
		}
	}
	ordinaryBridgeAssertNoHistory(t, x, before)
}

func TestOrdinaryObservationBridgePendingIdentityAndDTOCannotMintRows(t *testing.T) {
	x := newOrdinaryBridgeTestFixture(t)
	before := enhancementGrantNativeConfig(t, x.f.service, x.f.profile.ID).StateVersion
	unknown := testRouteAttemptEvent("untrusted-ordinary")
	x.buffer.offer(unknown)
	other := unknown
	other.AttemptID, other.PlanIdentity, other.PlanGeneration = "separate-typed-other", "separate-plan", 1
	x.buffer.offer(other)
	batch := ordinaryBridgePending(t, x.buffer)
	facts := batch.Facts()
	if batch.NativeCurrent() || batch.Authentic() || batch.Rows()[0] != nil {
		t.Fatal("bare DTO offer authenticated native row")
	}
	for _, kind := range []string{"epoch", "token", "last-sequence", "empty-token", "zero-sequence"} {
		t.Run(kind, func(t *testing.T) {
			epoch, token, last := facts.BufferEpoch, facts.BatchToken, facts.LastSequence
			switch kind {
			case "epoch":
				epoch += "-other"
			case "token":
				token += "-other"
			case "last-sequence":
				last++
			case "empty-token":
				token = ""
			case "zero-sequence":
				last = 0
			}
			if _, err := x.bridge.persist(x.f.service, x.buffer, epoch, token, last); err == nil {
				t.Fatal("foreign pending identity accepted")
			}
			ordinaryBridgeAssertPending(t, x.buffer, batch)
		})
	}
	result := ordinaryBridgePersist(t, x, batch)
	if result.Rows[0].Disposition != "rejected" || result.Rows[0].ReasonCode != "ordinary_source_unavailable" ||
		result.Rows[1].Disposition != "other" || result.Rows[1].ReasonCode != "separate_reporter" {
		t.Fatal("unknown ordinary row became failure learning or swallowed another reporter", result)
	}
	var fromJSON routeAttemptBatch
	if err := json.Unmarshal([]byte(ordinaryBridgeJSON(t, facts)), &fromJSON); err != nil {
		t.Fatal(err)
	}
	reconstructed := testRouteAttemptBuffer(t, 4)
	for _, row := range fromJSON.Entries {
		reconstructed.offer(row.Observation)
	}
	jsonBatch := ordinaryBridgePending(t, reconstructed)
	if jsonBatch.NativeCurrent() || jsonBatch.Authentic() || jsonBatch.Rows()[0] != nil {
		t.Fatal("serialized metadata minted private row")
	}
	ordinaryBridgeAssertNoHistory(t, x, before)
}

func TestOrdinaryObservationBridgeMixedRetiredDNSRowsRemainIsolated(t *testing.T) {
	x := newOrdinaryBridgeTestFixture(t)
	ordinaryBridgeActualUDP(t, x)
	x.buffer.mu.Lock()
	oldCount := x.buffer.size
	x.buffer.mu.Unlock()
	if oldCount == 0 {
		t.Fatal("original native rows missing")
	}
	oldBinding := x.binding
	_ = scopedEnhancementDNSPlanning(t, x.f) // New actual private DNS capture, same public labels.
	if _, err := x.bridge.bind(x.f.service, ordinaryBridgeJSON(t, x.install)); err != nil {
		t.Fatal("current original successor DNS context", err)
	}
	x.binding = currentOrdinaryCoreObservationBinding.Load()
	if x.binding == oldBinding || x.binding.dns == oldBinding.dns || oldBinding.current() {
		t.Fatal("DNS pointer replacement borrowed old source custody")
	}
	ordinaryBridgeActualUDP(t, x)
	other := testRouteAttemptEvent("other-producer-in-mixed-batch")
	other.PlanIdentity, other.PlanGeneration = "separate-plan", 1
	x.buffer.offer(other)
	batch := ordinaryBridgePending(t, x.buffer)
	if batch.NativeCurrent() {
		t.Fatal("mixed retired/unknown source authenticated whole batch")
	}
	for i := 0; i < oldCount; i++ {
		if _, err := prepareOrdinaryCoreObservation(batch, i, x.binding); err == nil || batch.rowNativeCurrent(i) {
			t.Fatal("old DNS row borrowed successor binding", i)
		}
	}
	result := ordinaryBridgePersist(t, x, batch)
	var accepted int
	for i, row := range result.Rows {
		switch {
		case i < oldCount:
			if row.Disposition != "rejected" || row.ReasonCode != "ordinary_source_unavailable" {
				t.Fatal("old source was relabeled or learned", row)
			}
		case i == len(result.Rows)-1:
			if row.Disposition != "other" || row.ReasonCode != "separate_reporter" {
				t.Fatal("mixed separate reporter swallowed", row)
			}
		default:
			if row.Disposition != "accepted" || row.ReasonCode != "ordinary_native_history_only" {
				t.Fatal("unknown old row poisoned independent real current row", row)
			}
			accepted++
		}
	}
	if accepted == 0 {
		t.Fatal("no actual independently current row admitted")
	}
	report, err := x.f.service.ReadRuntimeTargetEvidence(t.Context(), appservice.RuntimeTargetReadRequest{ProfileID: x.f.profile.ID, NowUnixMS: time.Now().UnixMilli()})
	if err != nil || report.Learning != nil || report.ScopeIdentitySHA256 != "" || !report.ObservationOnly || len(report.RecentEvents) != accepted {
		t.Fatal("mixed source isolation became learning or lost real raw history", err, report)
	}
	for _, event := range report.RecentEvents {
		if event.OrdinaryObservation == nil || event.OrdinaryObservation.Source.DNSContextID != x.binding.dns.source.DNSContextID || event.PlanIdentity != "" || event.TargetEpoch != 0 || event.TransferTrialIdentitySHA256 != "" {
			t.Fatal("current raw history acquired route/trial authority", event)
		}
	}
	duplicate := ordinaryBridgePersist(t, x, batch)
	for i := oldCount; i < len(duplicate.Rows)-1; i++ {
		if duplicate.Rows[i].Disposition != "duplicate" || duplicate.Rows[i].ReasonCode != "ordinary_already_recorded" {
			t.Fatal("exact pending retry changed durable row identity", duplicate.Rows[i])
		}
	}
}

func TestOrdinaryObservationBridgeDifferentServiceAndStaleOwnerCannotRelabel(t *testing.T) {
	for _, kind := range []string{"different-service", "owner-retired"} {
		t.Run(kind, func(t *testing.T) {
			x := newOrdinaryBridgeTestFixture(t)
			before := enhancementGrantNativeConfig(t, x.f.service, x.f.profile.ID).StateVersion
			ordinaryBridgeActualUDP(t, x)
			batch := ordinaryBridgePending(t, x.buffer)
			originalSource, ok := batch.rowSourceFacts(0)
			if !ok {
				t.Fatal("actual privately captured source absent")
			}
			if kind == "different-service" {
				other := appservice.New()
				t.Cleanup(func() { _ = other.Close() })
				pending := batch.Facts()
				encoded, err := x.bridge.persist(other, x.buffer, pending.BufferEpoch, pending.BatchToken, pending.LastSequence)
				if err != nil {
					t.Fatal("different service should yield explicit unknown row rejection", err)
				}
				var result ordinaryObservationBridgeResult
				if err := json.Unmarshal([]byte(encoded), &result); err != nil || len(result.Rows) != len(pending.Entries) {
					t.Fatal("different service receipt missing", err)
				}
				for _, row := range result.Rows {
					if row.Disposition != "rejected" || row.ReasonCode != "ordinary_source_unavailable" {
						t.Fatal("foreign Core service borrowed original binding", row)
					}
				}
				if currentOrdinaryCoreObservationBinding.Load() != nil || x.binding.current() {
					t.Fatal("foreign service retained original live binding")
				}
				if _, err := x.bridge.bind(x.f.service, ordinaryBridgeJSON(t, x.install)); err != nil {
					t.Fatal("legitimate current Core/Native rebind", err)
				}
				successor := currentOrdinaryCoreObservationBinding.Load()
				if successor == x.binding || successor.createdUnixNS <= x.binding.createdUnixNS || successor.owner != x.binding.owner || successor.dns != x.binding.dns {
					t.Fatal("replacement source lost exact actual owner/DNS custody")
				}
				for i := range batch.Rows() {
					if _, err := prepareOrdinaryCoreObservation(batch, i, successor); err == nil {
						t.Fatal("later service rebind relabeled original older row", i)
					}
				}
			} else {
				ClearRouteAuthorityOwner(x.install.OwnerEpoch)
				if x.binding.current() || batch.rowNativeCurrent(0) || currentOrdinaryCoreObservationBinding.Load() != nil {
					t.Fatal("exact owner retirement did not withdraw original source")
				}
			}
			result := ordinaryBridgePersist(t, x, batch)
			for _, row := range result.Rows {
				if row.Disposition != "rejected" || row.ReasonCode != "ordinary_source_unavailable" {
					t.Fatal("stale original source became accepted/learned failure", row)
				}
			}
			if batch.Rows()[0].SourceFacts() != originalSource.Match {
				t.Fatal("binding changes mutated original Native source facts")
			}
			ordinaryBridgeAssertNoHistory(t, x, before)
		})
	}
}

func TestOrdinaryObservationBridgeOriginalApplyRequiresExactCompilerSnapshot(t *testing.T) {
	f := newOrdinaryBridgeTestFixture(t)
	config := enhancementGrantNativeConfig(t, f.f.service, f.f.profile.ID)
	// A genuine fresh public prepare supplies the exact snapshot identity.
	// Host capability and compiled bytes remain the fixture's actual compiler
	// path; no metadata-only ticket is manufactured.
	truth := true
	prepared, err := f.f.service.PrepareTunnelArtifact(t.Context(), model.PrepareTunnelArtifactRequest{ProfileID: config.ProfileID, MinimumStateVersion: config.StateVersion,
		Target: model.TunnelArtifactTargetMihomo, SmartRouting: &truth, HostExecutionCapability: &model.TunnelArtifactHostExecutionCapability{
			CapabilityID: "netpilot.android.mihomo", Revision: 1, Platform: model.HostPlatformAndroid, IngressMode: model.TunnelArtifactIngressModeTun,
			Tun: &model.TunnelArtifactTunExecutionCapability{Addresses: []string{"172.19.0.1/30"}, MTU: 9000, DNSCaptureMode: model.TunnelArtifactDNSCaptureModeHijack,
				DNSAddresses: []string{"172.19.0.2"}, AutoRoute: &truth, StrictRoute: &truth, Stack: "system"}, RouteAutoDetectInterface: &truth,
			RuleSetPolicy: model.TunnelArtifactRuleSetPolicyEngineManagedRemote, OwnerRuleResolution: model.TunnelArtifactOwnerRuleResolutionUnavailable}})
	if err != nil {
		t.Fatal(err)
	}
	input := f.install
	input.OriginalApply = true
	input.MinimumStateVersion = prepared.SourceStateVersion
	input.ConfigurationRevision = prepared.ConfigurationRevision
	input.Profile.ContentSHA256 = prepared.ProfileContentSHA256
	input.ArtifactSHA256 = "sha256:" + prepared.ConfigHash
	if input.ArtifactSHA256 != f.install.ArtifactSHA256 {
		t.Fatal("actual preparation did not match loaded fixture bytes")
	}
	if _, err := f.bridge.bind(f.f.service, ordinaryBridgeJSON(t, input)); err != nil {
		t.Fatal("exact original apply tuple", err)
	}
	wrong := input
	wrong.MinimumStateVersion.Generation++
	if _, err := f.bridge.bind(f.f.service, ordinaryBridgeJSON(t, wrong)); err == nil {
		t.Fatal("later unissued version borrowed original compiled bytes")
	}
}

// Actual user traffic may arrive during a read-only catalog, telemetry or
// authorization check. The original match and its owner must survive that overlap.
func TestOrdinaryMatchDuringSharedNativeReadKeepsOriginalSource(t *testing.T) {
	x := newOrdinaryBridgeTestFixture(t)
	func() {
		operations.RLock()
		defer operations.RUnlock()
		ordinaryBridgeActualUDP(t, x)
	}()
	batch := ordinaryBridgePending(t, x.buffer)
	result := ordinaryBridgePersist(t, x, batch)
	accepted := 0
	for _, row := range result.Rows {
		if row.Disposition != "accepted" || row.ReasonCode != "ordinary_native_history_only" {
			t.Fatal("read-only work lost actual UDP owner", row.Disposition, row.ReasonCode)
		}
		accepted++
	}
	if accepted == 0 {
		t.Fatal("actual UDP activity was not retained")
	}
}

// Use the actual Native row. Only the point at which its read encounters
// the deadline is controlled. The storage transaction still runs normally.
type deadlineOrdinaryWitness struct {
	*ordinaryCoreObservationWitness
	failOnCheck int
}

func (w *deadlineOrdinaryWitness) CheckCurrent() error {
	if err := w.ordinaryCoreObservationWitness.CheckCurrent(); err != nil {
		return err
	}
	w.failOnCheck--
	if w.failOnCheck == 0 {
		return context.DeadlineExceeded
	}
	return nil
}

func TestOrdinaryObservationDeadlineRetainsFrozenBatch(t *testing.T) {
	for _, tc := range []struct {
		name string
		at   int
		want string
	}{
		{"capture", 1, "accepted"},
		{"before commit", 2, "accepted"},
		{"after commit", 3, "duplicate"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			x := newOrdinaryBridgeTestFixture(t)
			ordinaryBridgeActualUDP(t, x)
			batch := ordinaryBridgePending(t, x.buffer)
			start := enhancementGrantNativeConfig(t, x.f.service, x.f.profile.ID).StateVersion
			id := batch.Facts()
			rows := make([]appservice.RuntimeOrdinaryTargetObservationWitness, len(id.Entries))
			for i := range id.Entries {
				w, err := prepareOrdinaryCoreObservation(batch, i, x.binding)
				if err != nil {
					t.Fatal(err)
				}
				rows[i] = w
				if i == 0 {
					rows[i] = &deadlineOrdinaryWitness{w, tc.at}
				}
			}
			report, err := x.f.service.ReportPendingOrdinaryObservations(t.Context(), rows)
			if err != context.DeadlineExceeded || len(report.Receipts) != 0 {
				t.Fatalf("deadline returned a receipt or lost its cause: %d, %v", len(report.Receipts), err)
			}
			got, e := x.buffer.ordinaryRetryForHost(id.BufferEpoch, id.BatchToken, id.LastSequence, err)
			var retry ordinaryObservationBridgeResult
			if e != nil || json.Unmarshal([]byte(got), &retry) != nil || !retry.Retry || retry.Rows != nil ||
				retry.BufferEpoch != id.BufferEpoch || retry.BatchToken != id.BatchToken || retry.LastSequence != id.LastSequence {
				t.Fatal("retry must name only the unacknowledged batch", e)
			}
			if raw, e := x.buffer.ordinaryRetryForHost(id.BufferEpoch, id.BatchToken, id.LastSequence+1, err); raw != "" || !errors.Is(e, appservice.ErrRuntimeOrdinaryTargetObservation) {
				t.Fatal("deadline rebound a changed batch", e)
			}
			for _, failure := range []error{context.Canceled, errors.New("write failed"), errors.Join(context.DeadlineExceeded, errors.New("uncertain commit"))} {
				if raw, e := x.buffer.ordinaryRetryForHost(id.BufferEpoch, id.BatchToken, id.LastSequence, failure); raw != "" || e != failure {
					t.Fatal("storage or cancellation failure hidden", e)
				}
			}
			ordinaryBridgeAssertPending(t, x.buffer, batch)
			got, e = x.bridge.persistForHost(x.f.service, x.buffer, id.BufferEpoch, id.BatchToken, id.LastSequence)
			var settled ordinaryObservationBridgeResult
			if e != nil || json.Unmarshal([]byte(got), &settled) != nil || settled.Retry || len(settled.Rows) != len(id.Entries) {
				t.Fatal("retry did not return a complete receipt", e)
			}
			for i, row := range settled.Rows {
				if row.Sequence != id.Entries[i].Sequence || row.Disposition != tc.want {
					t.Fatalf("unexpected receipt at index %d: %s", i, row.Disposition)
				}
			}
			ordinaryBridgeAssertPending(t, x.buffer, batch)
			finish := enhancementGrantNativeConfig(t, x.f.service, x.f.profile.ID).StateVersion
			if finish.Generation != start.Generation+1 || !finish.SameLineage(start) {
				t.Fatal("expected exactly one commit", start.Generation, finish.Generation)
			}
		})
	}
}
