package mihomo

import (
	"bytes"
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/sha256"
	"crypto/x509"
	"fmt"
	"io"
	"math/big"
	"net"
	"net/netip"
	"sync"
	"testing"
	"time"

	http "github.com/metacubex/http"
	"github.com/metacubex/mihomo/component/sniffer"
	C "github.com/metacubex/mihomo/constant"
	"github.com/metacubex/mihomo/tunnel"
	"github.com/metacubex/mihomo/tunnel/statistic"
	quic "github.com/metacubex/quic-go"
	"github.com/metacubex/quic-go/http3"
	tls "github.com/metacubex/tls"
	"github.com/seanbao/netpilot/internal/appservice"
	pb "github.com/seanbao/netpilot/internal/contract/gen/netpilot/v1"
	"github.com/seanbao/netpilot/internal/controlv1"
	"github.com/seanbao/netpilot/internal/routing"
	"google.golang.org/protobuf/proto"
)

const scopedQUICFallbackWait = 80 * time.Millisecond
const scopedQUICFallbackBody = "HTTP/3 response from the authorized loopback origin"

func TestScopedUDPActualQUICInitialBlackholeRescue(t *testing.T) {
	for _, version := range []quic.Version{quic.Version1, quic.Version2} {
		t.Run(version.String(), func(t *testing.T) {
			t.Cleanup(tunnel.SetRouteScopedQUICInitialTimeoutForTesting(scopedQUICFallbackWait))
			primary := newScopedUDPRelayFixture(t)
			primary.discard.Store(true)
			f, planning, backup, _, _, _, destination := scopedUDPActualLabWithPrimary(t, "udp4", primary)
			_, learner := scopedMigrationInstall(t, f, planning, nil, 53201)
			origin, config := scopedQUICFallbackOrigin(t, version, false)
			peer := netip.AddrPortFrom(destination, 443)
			scopedQUICFallbackAllow(primary, peer, origin)
			scopedQUICFallbackAllow(backup, peer, origin)
			backup.completionArmed.Store(true)
			front := scopedUDPActualIngress(t, "scope.example", peer)
			client := scopedQUICFallbackClient(t, front.LocalAddr(), config, version)
			scopedQUICFallbackGet(t, client)

			initial := scopedQUICFallbackTake(t, primary.discarded)
			replay := scopedQUICFallbackTake(t, backup.completions)
			if primary.associations.Load() != 1 || primary.forwarded.Load() != 0 || backup.associations.Load() != 1 ||
				replay.payloadSHA != initial {
				t.Fatalf("the first backup write must be the exact blackholed Initial: primary=%d backup=%d", primary.associations.Load(), backup.associations.Load())
			}

			rows := scopedQUICFallbackOutcomes(t, 2)
			var failed, succeeded *ScopedEnhancementUDPOutcome
			for _, row := range rows {
				outcome := row.(*ScopedEnhancementUDPOutcome)
				switch row.Facts().Kind {
				case routing.TargetFailureQUICInitialTimeout:
					failed = outcome
				case "datagram_bidirectional":
					succeeded = outcome
				}
			}
			if failed == nil || succeeded == nil {
				t.Fatal("missing exact timeout or matched reply receipt")
			}
			timeout, valid := failed.TargetQUICInitialTimeout()
			winner, matched := succeeded.TargetDatagramExchange()
			closedAt := failed.native.Association().ClosedAtUnixMS()
			state := sniffer.QUICInitialV1
			if version == quic.Version2 {
				state = sniffer.QUICInitialV2
			}
			if !valid || !matched || closedAt <= 0 || closedAt > winner.StartedAtUnixMS ||
				timeout.QUICInitialFallbackUsed || timeout.QUICInitialAttemptCount != 1 || timeout.QUICInitialState != state || timeout.ReceivedBytes != 0 ||
				!winner.QUICInitialFallbackUsed || winner.QUICInitialAttemptCount != 2 || winner.QUICInitialState != state || winner.FirstReplyElapsedMS == 0 ||
				failed.Facts().AdapterChain[0] != "local-proxy" || succeeded.Facts().AdapterChain[0] != "healthy-alt" || timeout.CandidateIdentity == winner.CandidateIdentity {
				t.Fatalf("incorrect native close ordering or egress attribution: closed=%d timeout=%+v winner=%+v", closedAt, timeout, winner)
			}
			if observation, err := learner.Ingest(t.Context(), rows); err != nil || observation.Accepted != 2 || observation.Ignored != 0 ||
				!failed.settled.Load() || !succeeded.settled.Load() {
				t.Fatal("Core did not commit both original UDP receipts", observation, err)
			}
			active := statistic.DefaultManager.Snapshot().Connections
			found := false
			for _, tracker := range active {
				if tracker.Metadata.NetWork.String() == "udp" && tracker.Metadata.DstIP == destination && tracker.Metadata.DstPort == 443 {
					if tracker.Chain.Last() != "healthy-alt" || tracker.Metadata.RouteChangeReason != "fallback" ||
						tracker.Metadata.RouteSelectionBasis != "fallback" || tracker.Metadata.RouteDirectRaced || tracker.Metadata.RouteServerHelloUS != 0 {
						t.Fatalf("active tracker still attributes the retired socket: %+v", tracker.Chain)
					}
					found = true
				}
			}
			if !found {
				t.Fatal("missing active backup tracker")
			}
			scopedQUICFallbackAssertWire(t, f, succeeded.Facts().Query.Target.Identity, timeout, winner)

			// A fresh source must choose the healthy path immediately after one
			// verified timeout, while the first successful connection stays put.
			another := scopedUDPActualIngress(t, "scope.example", peer)
			scopedQUICFallbackGet(t, scopedQUICFallbackClient(t, another.LocalAddr(), config, version))
			if primary.associations.Load() != 1 || backup.associations.Load() != 2 {
				t.Fatal("the next association used the cooling candidate", primary.associations.Load(), backup.associations.Load())
			}
		})
	}
}

func TestScopedUDPActualQUICFallbackOutlivesInitialDialDeadline(t *testing.T) {
	t.Cleanup(tunnel.SetRouteScopedQUICInitialTimeoutForTesting(C.DefaultUDPTimeout + 100*time.Millisecond))
	primary := newScopedUDPRelayFixture(t)
	primary.discard.Store(true)
	f, planning, backup, _, echo, _, destination := scopedUDPActualLabWithPrimary(t, "udp4", primary)
	scopedMigrationInstall(t, f, planning, nil, 53204)
	peer := netip.AddrPortFrom(destination, 443)
	scopedQUICFallbackAllow(primary, peer, echo.pc)
	scopedQUICFallbackAllow(backup, peer, echo.pc)
	front := scopedUDPActualIngress(t, "scope.example", peer)
	client, err := net.Dial("udp4", front.LocalAddr().String())
	if err != nil {
		t.Fatal(err)
	}
	defer client.Close()
	initial := captureScopedQUICInitial(t, "scope.example")
	started := time.Now()
	_ = client.SetDeadline(started.Add(C.DefaultUDPTimeout + 3*time.Second))
	if _, err := client.Write(initial); err != nil {
		t.Fatal(err)
	}
	if got := scopedQUICFallbackTake(t, primary.discarded); got != sha256.Sum256(initial) {
		t.Fatal("primary did not receive the original Initial")
	}
	reply := make([]byte, 8192)
	n, err := client.Read(reply)
	if err != nil || !bytes.Equal(reply[:n], append([]byte("A:"), initial...)) || time.Since(started) < C.DefaultUDPTimeout ||
		primary.associations.Load() != 1 || backup.associations.Load() != 1 {
		t.Fatalf("fallback did not replay after the initial dial deadline: primary=%d backup=%d read=%v", primary.associations.Load(), backup.associations.Load(), err)
	}
}

func TestScopedUDPTerminalObservationRetryWindowIncludesQUICTimeout(t *testing.T) {
	for _, kind := range []string{"datagram_bidirectional", routing.TargetFailureQUICInitialTimeout, "association_closed"} {
		outcome := &ScopedEnhancementUDPOutcome{facts: appservice.RuntimeEnhancementTargetOutcome{Kind: kind, ObservedAtUnixMS: 10_000}}
		want := int64(10_500)
		if kind == "association_closed" {
			want = 0
		}
		if got := outcome.TerminalObservationRetryUntilUnixMS(); got != want {
			t.Errorf("retry-until for %q = %d, want %d", kind, got, want)
		}
	}
}

func TestScopedUDPActualQUICInitialZeroReplay(t *testing.T) {
	for _, early := range []bool{false, true} {
		name := "non_quic"
		if early {
			name = "coalesced_zero_rtt"
		}
		t.Run(name, func(t *testing.T) {
			t.Cleanup(tunnel.SetRouteScopedQUICInitialTimeoutForTesting(scopedQUICFallbackWait))
			primary := newScopedUDPRelayFixture(t)
			primary.discard.Store(true)
			f, planning, backup, _, echo, _, destination := scopedUDPActualLabWithPrimary(t, "udp4", primary)
			scopedMigrationInstall(t, f, planning, nil, 53202)
			peer := netip.AddrPortFrom(destination, 443)
			scopedQUICFallbackAllow(primary, peer, echo.pc)
			scopedQUICFallbackAllow(backup, peer, echo.pc)
			body := []byte("uninterpreted UDP datagram")
			if early {
				body = scopedQUICFallbackCapture0RTT(t)
			}
			front := scopedUDPActualIngress(t, "scope.example", peer)
			client, err := net.Dial("udp4", front.LocalAddr().String())
			if err != nil {
				t.Fatal(err)
			}
			defer client.Close()
			if _, err := client.Write(body); err != nil {
				t.Fatal(err)
			}
			if got := scopedQUICFallbackTake(t, primary.discarded); got != sha256.Sum256(body) {
				t.Fatal("blackhole did not receive the original full datagram")
			}
			readDeadline := time.Now().Add(3 * scopedQUICFallbackWait)
			_ = client.SetReadDeadline(readDeadline)
			if n, err := client.Read(make([]byte, 8192)); err == nil || n != 0 {
				t.Fatal("unexpected response from a silent path", n, err)
			}
			if primary.associations.Load() != 1 || primary.received.Load() != 1 || backup.associations.Load() != 0 || backup.received.Load() != 0 ||
				len(DrainScopedEnhancementUDPObservations(64)) != 0 {
				t.Fatal("a non-replayable datagram caused migration or path learning")
			}
		})
	}
}

func TestScopedUDPActualQUICInitialEstablishedSocketSurvivesLoss(t *testing.T) {
	t.Cleanup(tunnel.SetRouteScopedQUICInitialTimeoutForTesting(scopedQUICFallbackWait))
	primary := newScopedUDPRelayFixture(t)
	f, planning, backup, _, _, _, destination := scopedUDPActualLabWithPrimary(t, "udp4", primary)
	scopedMigrationInstall(t, f, planning, nil, 53203)
	origin, config := scopedQUICFallbackOrigin(t, quic.Version1, false)
	peer := netip.AddrPortFrom(destination, 443)
	scopedQUICFallbackAllow(primary, peer, origin)
	scopedQUICFallbackAllow(backup, peer, origin)
	front := scopedUDPActualIngress(t, "scope.example", peer)
	client := scopedQUICFallbackClient(t, front.LocalAddr(), config, quic.Version1)
	scopedQUICFallbackGet(t, client)
	rows := scopedQUICFallbackOutcomes(t, 1)
	reply, ok := rows[0].(*ScopedEnhancementUDPOutcome).TargetDatagramExchange()
	if !ok || reply.QUICInitialFallbackUsed || reply.QUICInitialAttemptCount != 1 || reply.FirstReplyElapsedMS == 0 {
		t.Fatal("first path did not win the original connection", reply)
	}
	found := false
	for _, tracker := range statistic.DefaultManager.Snapshot().Connections {
		m := tracker.Metadata
		if m.NetWork.String() == "udp" && m.DstIP == destination && m.DstPort == 443 {
			found = true
			if m.RouteSelectionBasis != "original" || m.RouteCandidateCount < 2 || m.RouteDirectRaced || m.RouteServerHelloUS != 0 || m.RouteChangeReason != "" {
				t.Fatalf("first UDP path lost the original decision: basis=%q count=%d race=%t change=%q", m.RouteSelectionBasis, m.RouteCandidateCount, m.RouteDirectRaced, m.RouteChangeReason)
			}
		}
	}
	if !found {
		t.Fatal("missing original QUIC tracker")
	}

	primary.discard.Store(true)
	ctx, cancel := context.WithTimeout(t.Context(), 3*scopedQUICFallbackWait)
	defer cancel()
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, "https://scope.example/while-losing-packets", nil)
	if err != nil {
		t.Fatal(err)
	}
	if response, err := client.Do(request); err == nil {
		_ = response.Body.Close()
		t.Fatal("request completed while the proxy discarded UDP")
	}
	_ = scopedQUICFallbackTake(t, primary.discarded)
	primary.discard.Store(false)
	scopedQUICFallbackGet(t, client)
	if primary.associations.Load() != 1 || backup.associations.Load() != 0 || len(DrainScopedEnhancementUDPObservations(64)) != 0 {
		t.Fatal("an established QUIC connection migrated or produced a failure receipt")
	}
}

func scopedQUICFallbackOrigin(t *testing.T, version quic.Version, early bool) (net.PacketConn, *tls.Config) {
	t.Helper()
	return scopedQUICFallbackOriginAt(t, version, early, "127.0.0.1:0")
}

func scopedQUICFallbackOriginAt(t *testing.T, version quic.Version, early bool, address string) (net.PacketConn, *tls.Config) {
	t.Helper()
	pc, err := net.ListenPacket("udp4", address)
	if err != nil {
		t.Fatal(err)
	}
	return pc, serveScopedQUICOrigin(t, version, early, pc)
}
func serveScopedQUICOrigin(t *testing.T, version quic.Version, early bool, sockets ...net.PacketConn) *tls.Config {
	t.Helper()
	return serveScopedQUICOriginContent(t, version, early, scopedQUICFallbackBody, sockets...)
}
func serveScopedQUICOriginContent(t *testing.T, version quic.Version, early bool, content string, sockets ...net.PacketConn) *tls.Config {
	t.Helper()
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	cert := &x509.Certificate{SerialNumber: big.NewInt(1), DNSNames: []string{"scope.example"},
		NotBefore: time.Now().Add(-time.Minute), NotAfter: time.Now().Add(time.Hour),
		KeyUsage: x509.KeyUsageDigitalSignature, ExtKeyUsage: []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth}}
	der, err := x509.CreateCertificate(rand.Reader, cert, cert, &key.PublicKey, key)
	if err != nil {
		t.Fatal(err)
	}
	root, err := x509.ParseCertificate(der)
	if err != nil {
		t.Fatal(err)
	}
	roots := x509.NewCertPool()
	roots.AddCert(root)
	server := &http3.Server{
		TLSConfig:  &tls.Config{Certificates: []tls.Certificate{{Certificate: [][]byte{der}, PrivateKey: key}}},
		QUICConfig: &quic.Config{Versions: []quic.Version{version}, Allow0RTT: early},
		Handler: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if r.ProtoMajor != 3 || r.TLS == nil || r.TLS.ServerName != "scope.example" {
				t.Error("unexpected HTTP/3 origin identity")
			}
			_, _ = io.WriteString(w, content)
		}),
	}
	for _, pc := range sockets {
		done := make(chan struct{})
		go func() {
			defer close(done)
			_ = server.Serve(pc)
		}()
		t.Cleanup(func() { _ = server.Close(); _ = pc.Close(); <-done })
	}
	return &tls.Config{RootCAs: roots, CurvePreferences: []tls.CurveID{tls.X25519}}
}

func scopedQUICFallbackAllow(relay *scopedUDPRelayFixture, peer netip.AddrPort, origin net.PacketConn) {
	relay.mu.Lock()
	relay.allowed[peer.String()] = origin.LocalAddr().(*net.UDPAddr)
	relay.mu.Unlock()
}

func scopedQUICFallbackClient(t *testing.T, address net.Addr, config *tls.Config, version quic.Version) *http.Client {
	t.Helper()
	transport := &http3.Transport{TLSClientConfig: config, Dial: func(ctx context.Context, _ string, tlsConfig *tls.Config, quicConfig *quic.Config) (*quic.Conn, error) {
		quicConfig.Versions = []quic.Version{version}
		return quic.DialAddrEarly(ctx, address.String(), tlsConfig, quicConfig)
	}}
	t.Cleanup(func() { _ = transport.Close() })
	return &http.Client{Transport: transport, Timeout: 3 * time.Second}
}

func scopedQUICFallbackGet(t *testing.T, client *http.Client) {
	t.Helper()
	if err := readVerifiedQUICFallback(client); err != nil {
		t.Fatal(err)
	}
}

func readVerifiedQUICFallback(client *http.Client) error {
	response, err := client.Get("https://scope.example/actual")
	if err != nil {
		return err
	}
	defer response.Body.Close()
	body, err := io.ReadAll(response.Body)
	if err != nil || response.ProtoMajor != 3 || response.StatusCode != http.StatusOK ||
		response.TLS == nil || len(response.TLS.VerifiedChains) == 0 || string(body) != scopedQUICFallbackBody {
		return fmt.Errorf("HTTP/3 response or server identity did not survive: %v body=%q", err, body)
	}
	return nil
}

func scopedQUICFallbackTake[T any](t *testing.T, ch <-chan T) T {
	t.Helper()
	select {
	case value := <-ch:
		return value
	case <-time.After(2 * time.Second):
		t.Fatal("timed out waiting for fixture I/O")
		var zero T
		return zero
	}
}

func scopedQUICFallbackOutcomes(t *testing.T, count int) []appservice.RuntimeEnhancementTargetOutcomeWitness {
	t.Helper()
	var rows []appservice.RuntimeEnhancementTargetOutcomeWitness
	tick := time.NewTicker(time.Millisecond)
	defer tick.Stop()
	deadline := time.NewTimer(400 * time.Millisecond)
	defer deadline.Stop()
	for {
		rows = append(rows, DrainScopedEnhancementUDPObservations(64)...)
		if len(rows) >= count {
			if len(rows) != count {
				t.Fatalf("got %d UDP outcomes, want %d", len(rows), count)
			}
			return rows
		}
		select {
		case <-tick.C:
		case <-deadline.C:
			t.Fatalf("got %d UDP outcomes, want %d", len(rows), count)
		}
	}
}

func scopedQUICFallbackAssertWire(t *testing.T, f enhancementGrantNativeFixture, target routing.TargetIdentity, failed, winner appservice.RuntimeEnhancementTargetDatagramExchange) {
	t.Helper()
	first := &pb.RuntimeEnhancementTargetCachePageFirst{ProfileId: f.profile.ID, PageSize: 2,
		Target: &pb.RuntimeTargetIdentity{Kind: string(target.Kind), Value: target.Value, Port: uint32(target.Port), Protocol: "udp", Family: string(target.Family)}}
	command := &pb.ReadRuntimeEnhancementTargetCacheRequest{Selector: &pb.ReadRuntimeEnhancementTargetCacheRequest_First{First: first}}
	version, fingerprint, id, deadline := pb.ProtocolVersion, pb.SchemaFingerprint, "quic-fallback-actual", time.Now().Add(time.Minute).UnixMilli()
	request, err := proto.Marshal(&pb.RequestEnvelope{ProtocolVersion: &version, SchemaFingerprint: &fingerprint, RequestId: &id, DeadlineUnixMs: &deadline,
		Request: &pb.RequestEnvelope_Execute{Execute: &pb.ExecuteRequest{Operation: &pb.ExecuteRequest_ReadRuntimeEnhancementTargetCache{ReadRuntimeEnhancementTargetCache: command}}}})
	if err != nil {
		t.Fatal(err)
	}
	response := new(pb.ResponseEnvelope)
	if err := proto.Unmarshal(controlv1.NewExecutor(f.service).Execute(t.Context(), request), response); err != nil || response.GetError() != nil {
		t.Fatal("whole Control-v1 cache read", err, response.GetError())
	}
	page := response.GetExecute().GetReadRuntimeEnhancementTargetCache()
	if len(page.GetEntries()) != 1 {
		t.Fatal("missing scoped UDP cache entry", page)
	}
	entry := page.Entries[0]
	if entry.Transfer != nil || len(entry.DatagramAttempts) != 2 || len(entry.Paths) != 2 {
		t.Fatal("missing exact UDP diagnostics or a transfer leaked", entry)
	}
	attempts := make(map[string]*pb.RuntimeEnhancementDatagramAttempt)
	for _, attempt := range entry.DatagramAttempts {
		attempts[attempt.AttemptId] = attempt
	}
	if row := attempts[failed.AttemptID]; row.GetStage() != routing.TargetFailureQUICInitialTimeout || row.GetQuicInitialAttemptCount() != 1 ||
		row.GetQuicInitialFallbackUsed() || row.GetQuicInitialState() != failed.QUICInitialState || row.GetSentBytes() != failed.SentBytes || row.GetReceivedBytes() != 0 {
		t.Fatal("timeout changed across persistence or protobuf", row)
	}
	if row := attempts[winner.AttemptID]; row.GetStage() != "matched_bidirectional" || row.GetQuicInitialAttemptCount() != 2 ||
		!row.GetQuicInitialFallbackUsed() || row.GetQuicInitialState() != winner.QUICInitialState || row.GetFirstReplyElapsedMs() != winner.FirstReplyElapsedMS {
		t.Fatal("fallback details changed across persistence or protobuf", row)
	}
	for _, path := range entry.Paths {
		switch path.CandidateIdentity {
		case failed.CandidateIdentity:
			if path.Level != "dial" || path.Summary.CooldownUntilUnixMs <= page.SnapshotUnixMs || path.Summary.ConsecutiveFailures != 1 {
				t.Fatal("a single verified blackhole did not open the scoped cooldown", path)
			}
		case winner.CandidateIdentity:
			if path.Level != "bidirectional" || path.Summary.LatencyP50Ms != 0 || path.Summary.SuccessCount != 1 {
				t.Fatal("a UDP reply leaked into latency or transfer learning", path)
			}
		default:
			t.Fatal("unexpected path evidence", path)
		}
	}
}

type scopedQUICFallbackSessionCache struct {
	tls.ClientSessionCache
	ready chan struct{}
	once  sync.Once
}

func (c *scopedQUICFallbackSessionCache) Put(key string, state *tls.ClientSessionState) {
	c.ClientSessionCache.Put(key, state)
	if state != nil {
		c.once.Do(func() { close(c.ready) })
	}
}

func scopedQUICFallbackCapture0RTT(t *testing.T) []byte {
	t.Helper()
	origin, config := scopedQUICFallbackOrigin(t, quic.Version2, true)
	cache := &scopedQUICFallbackSessionCache{ClientSessionCache: tls.NewLRUClientSessionCache(1), ready: make(chan struct{})}
	config.ClientSessionCache = cache
	scopedQUICFallbackGet(t, scopedQUICFallbackClient(t, origin.LocalAddr(), config, quic.Version2))
	scopedQUICFallbackTake(t, cache.ready)

	sink, err := net.ListenPacket("udp4", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer sink.Close()
	_ = sink.SetReadDeadline(time.Now().Add(2 * time.Second))
	ctx, cancel := context.WithCancel(t.Context())
	client := scopedQUICFallbackClient(t, sink.LocalAddr(), config, quic.Version2)
	req, err := http.NewRequestWithContext(ctx, http3.MethodGet0RTT, "https://scope.example/early", nil)
	if err != nil {
		cancel()
		t.Fatal(err)
	}
	done := make(chan struct{})
	go func() {
		defer close(done)
		if response, err := client.Do(req); err == nil {
			_ = response.Body.Close()
		}
	}()
	defer func() { cancel(); <-done }()

	var initial []byte
	packet := make([]byte, 8192)
	for {
		n, _, err := sink.ReadFrom(packet)
		if err != nil {
			t.Fatal("did not capture both encrypted Initial and real resumed 0-RTT", err)
		}
		data := packet[:n]
		info, ok := sniffer.InspectQUICInitial(data)
		if ok && info.CoalescedZeroRTT {
			return bytes.Clone(data)
		}
		if ok && info.InitialOnly {
			initial = bytes.Clone(data)
			continue
		}
		if len(initial) != 0 {
			// quic-go may schedule the two encryption levels in separate UDP
			// writes. Coalesce packets from the same real resumed connection.
			coalesced := append(bytes.Clone(initial), data...)
			if info, ok := sniffer.InspectQUICInitial(coalesced); ok && info.CoalescedZeroRTT {
				return coalesced
			}
		}
	}
}
