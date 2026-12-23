//go:build linux && netpilot_transfer_lab

package mihomo

import (
	"bufio"
	"bytes"
	"context"
	"crypto/sha256"
	"crypto/tls"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"sync/atomic"
	"testing"
	"time"

	"github.com/metacubex/mihomo/component/resolver"
	"github.com/metacubex/mihomo/component/trie"
	C "github.com/metacubex/mihomo/constant"
	"github.com/metacubex/mihomo/tunnel"
	"github.com/seanbao/netpilot/internal/appservice"
)

func TestScopedThreeLeafFairNaturalHTTPSDownloads(t *testing.T) {
	inScopedDirectNamespaceFor(t, 2*time.Minute, func(t *testing.T) { runFairNaturalHTTPSDownloads(t, 2, fairSteadyDownloads) })
}

// Same server and rates as the serial three-leaf case. Three simultaneous
// downloads on proxy-1 together deliver more than the faster single proxy-2.
func TestScopedConcurrentBaselineHTTPSDownloads(t *testing.T) {
	inScopedDirectNamespaceFor(t, 2*time.Minute, func(t *testing.T) { runFairNaturalHTTPSDownloads(t, 2, fairConcurrentBaseline) })
}

func TestScopedSixLeafFairNaturalHTTPSDownloads(t *testing.T) {
	inScopedDirectNamespaceFor(t, 4*time.Minute, func(t *testing.T) { runFairNaturalHTTPSDownloads(t, 5, fairSteadyDownloads) })
}

func TestScopedContradictedChallengerStillMeasuresNextHTTPSDownload(t *testing.T) {
	inScopedDirectNamespaceFor(t, 2*time.Minute, func(t *testing.T) { runFairNaturalHTTPSDownloads(t, 2, fairChangingDirect) })
}

func TestScopedClosedHighVolumeHTTPSDownloadCanWinThreeNewConnections(t *testing.T) {
	inScopedDirectNamespaceFor(t, 2*time.Minute, func(t *testing.T) { runFairNaturalHTTPSDownloads(t, 2, fairHighVolume) })
}

func TestScopedNativeSuccessorUsesDistinctOrdinaryFallback(t *testing.T) {
	inScopedDirectNamespaceFor(t, 4*time.Minute, func(t *testing.T) { runFairNaturalHTTPSDownloads(t, 3, fairSuccessor) })
}

type fairDownloadScenario uint8

const (
	fairSteadyDownloads fairDownloadScenario = iota
	fairChangingDirect
	fairHighVolume
	fairSuccessor
	fairConcurrentBaseline
)

// All routes serve the same complete bytes over a trusted TLS connection. The
// server knows the real leaf by its network peer. No request chooses a leaf.
func runFairNaturalHTTPSDownloads(t *testing.T, proxies int, scenario fairDownloadScenario) {
	drainScopedTCPQueueForTest()
	const host = "example.com"
	public := netip.MustParseAddr("8.8.8.8")
	payload := bytes.Repeat([]byte("independent-business-file\n"), 20*1024)
	if scenario == fairHighVolume {
		const length = 24_755_429
		payload = bytes.Repeat([]byte("0123456789abcdef"), length/16+1)[:length]
	}
	digest := sha256.Sum256(payload)
	peers := map[string]string{public.String(): "DIRECT"}
	interval := map[string]time.Duration{"DIRECT": 460 * time.Millisecond}
	for i := 1; i <= proxies; i++ {
		name := fmt.Sprintf("proxy-%d", i)
		peers[fmt.Sprintf("127.0.0.%d", i+1)] = name
		interval[name] = 385 * time.Millisecond
	}
	// The six-route case puts four slow paths well outside the policy's
	// significance margin. The three-route case also covers a near tie
	// between the first two routes before the much faster third is found.
	if proxies > 2 {
		for leaf := range interval {
			if leaf != "proxy-1" {
				interval[leaf] = 670 * time.Millisecond
			}
		}
	}
	fastest := fmt.Sprintf("proxy-%d", proxies)
	interval[fastest] = 227 * time.Millisecond
	if scenario == fairHighVolume {
		interval[fastest] = 135 * time.Millisecond
	}
	var firstBriefLeaf atomic.Pointer[string]
	var directDownloads atomic.Int32
	if scenario == fairChangingDirect {
		interval["DIRECT"] = 218 * time.Millisecond
	}
	origin := httptest.NewUnstartedServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		peer, err := netip.ParseAddrPort(r.RemoteAddr)
		leaf := peers[peer.Addr().String()]
		if err != nil || leaf == "" || r.Host != host || r.URL.Path != "/fixture" {
			http.Error(w, "invalid", 400)
			return
		}
		w.Header().Set("X-Fixture-Leaf", leaf)
		w.Header().Set("Content-Length", fmt.Sprint(len(payload)))
		if scenario == fairChangingDirect && leaf == "DIRECT" && directDownloads.Add(1) == 3 {
			// The third real connection starts faster, then continues at a
			// fraction of its original speed on the very same TLS stream.
			split := len(payload) * 3 / 4
			if sendScopedTransferSegments(w, payload[:split], 32) {
				sendScopedTransferSegments(w, payload[split:], 112)
			}
			return
		}
		gap := interval[leaf]
		if scenario == fairSuccessor && leaf != "DIRECT" && leaf != "proxy-1" {
			// The quicker first challenger becomes the ordinary RTT winner, but its
			// subsecond transfers do not qualify as sustained samples. The last
			// unmeasured leaf remains a separate real socket and speed trial.
			firstBriefLeaf.CompareAndSwap(nil, &leaf)
			gap = 227 * time.Millisecond
			if *firstBriefLeaf.Load() == leaf {
				gap = 10 * time.Millisecond
			}
		}
		for i := 0; i < 17; i++ {
			if i > 0 {
				time.Sleep(gap)
			}
			if _, err := w.Write(payload[len(payload)*i/17 : len(payload)*(i+1)/17]); err != nil {
				return
			}
			w.(http.Flusher).Flush()
		}
	}))
	origin.Listener.Close()
	var err error
	origin.Listener, err = net.Listen("tcp4", net.JoinHostPort(public.String(), "443"))
	if err != nil {
		t.Fatal(err)
	}
	origin.StartTLS()
	t.Cleanup(origin.Close)
	originalHosts := resolver.DefaultHosts
	resolver.DefaultHosts = resolver.NewHosts(trie.New[resolver.HostValue]())
	t.Cleanup(func() { resolver.DefaultHosts = originalHosts })
	if err := resolver.DefaultHosts.Insert(host, resolver.HostValue{IPs: []netip.Addr{public}}); err != nil {
		t.Fatal(err)
	}
	var endpoints []netip.AddrPort
	for i := 1; i <= proxies; i++ {
		var delay time.Duration
		if scenario == fairSuccessor && i == 1 {
			delay = 220 * time.Millisecond
		}
		port := shortRequestProxyPort(t, origin.Listener.Addr().String(), fmt.Sprintf("proxy-%d", i), fmt.Sprintf("127.0.0.%d", i+1), delay)
		endpoints = append(endpoints, netip.AddrPortFrom(netip.MustParseAddr("127.0.0.1"), port))
	}
	f := proxyMatchFixture(t, endpoints, "proxy-1")
	scopedMigrationReadmit(t, &f)
	planning := scopedEnhancementDNSPlanning(t, f)
	scopedMigrationIngress(t)
	collection, learner := installProxyMatchGrant(t, f, planning, false)
	renewals := 0
	observed := map[string]int{}
	trialByLeaf := map[string]string{}
	trialCounts := map[string]int{}
	attempts := map[string]bool{}
	requests, reserve, timeout := (proxies+1)*3+2, 13*time.Second, 15*time.Second
	if scenario == fairChangingDirect {
		requests++
		reserve, timeout = 18*time.Second, 20*time.Second
	}
	if scenario == fairHighVolume {
		requests++
	}
	var differentFallbackTrials, afterCreditOrdinary int
	var ordinaryIdentity string
	var previousTrialUntil int64
	if scenario == fairSuccessor {
		requests = 17
	}
	withdrawn := false
	var verifiedHighVolumeTrials int
	openDownload := func(i int) (*C.Metadata, *http.Response, func(), error) {
		m := &C.Metadata{Type: C.INNER, NetWork: C.TCP, DNSMode: C.DNSMapping, Host: host, DstIP: public, DstPort: 443, SrcIP: netip.MustParseAddr("127.0.0.1"), SrcPort: uint16(34500 + i)}
		client, ingress := net.Pipe()
		done := make(chan struct{})
		go func() { defer close(done); tunnel.Tunnel.HandleTCPConn(ingress, m) }()
		if scenario == fairHighVolume {
			resp, err := openPeerClosedDownload(client, origin.Client(), host, timeout)
			return m, resp, func() { _ = client.Close(); <-done }, err
		}
		tr := origin.Client().Transport.(*http.Transport).Clone()
		tr.DisableKeepAlives = true
		tr.DialContext = func(context.Context, string, string) (net.Conn, error) { return client, nil }
		resp, err := (&http.Client{Transport: tr, Timeout: timeout}).Get("https://" + host + "/fixture")
		return m, resp, func() {
			tr.CloseIdleConnections()
			client.Close()
			<-done
		}, err
	}
	first := 0
	if scenario == fairConcurrentBaseline {
		first, fastest = 3, "proxy-1"
		results := make(chan error, first)
		for i := range first {
			go func() {
				m, resp, finish, err := openDownload(i)
				var body []byte
				if err == nil {
					body, err = io.ReadAll(resp.Body)
					resp.Body.Close()
				}
				finish()
				if err == nil && (resp.StatusCode != 200 || resp.TLS == nil || len(resp.TLS.VerifiedChains) == 0 ||
					resp.Header.Get("X-Fixture-Leaf") != "proxy-1" || sha256.Sum256(body) != digest || m.RouteScopedExecution == nil) {
					err = fmt.Errorf("unverified concurrent download %d", i)
				}
				results <- err
			}()
		}
		for range first {
			if err := <-results; err != nil {
				t.Error(err)
			}
		}
		rows := DrainScopedEnhancementTCPOutcomes(128)
		for _, row := range rows {
			x := row.Facts()
			if x.Kind != "transport_closed" {
				continue
			}
			if len(x.AdapterChain) == 0 || x.AdapterChain[0] != fastest || x.Trial != nil || x.AttemptID == "" || attempts[x.AttemptID] {
				t.Fatal("unexpected or duplicate baseline")
			}
			attempts[x.AttemptID] = true
			observed[fastest]++
		}
		if res, err := learner.Ingest(t.Context(), rows); observed[fastest] != first || err != nil || res.Accepted != len(rows) {
			t.Fatal("missing parallel observations", observed, res, err)
		}
	}
	for i := first; i < requests; i++ {
		if scenario == fairSuccessor && i == 9 {
			// The insufficient previous trial must cross its actual deadline before
			// any new allocation. Keep the original exploration deadline intact.
			if previousTrialUntil == 0 {
				t.Fatal("the genuine earlier trial was not observed")
			}
			time.Sleep(time.Until(time.UnixMilli(previousTrialUntil)))
		}
		old := installedScopedEnhancements.Load().sessions[0]
		if time.Until(old.deadline) < reserve {
			scopedMigrationReadmit(t, &f)
			collection, learner = scopedMigrationRefresh(t, f, planning, collection)
			renewals++
		}
		m, resp, finish, err := openDownload(i)
		var body []byte
		var closed []appservice.RuntimeEnhancementTargetOutcomeWitness
		if err == nil {
			if scenario == fairChangingDirect && i == 5 {
				var nextRead time.Time
				body, closed, err = readScopedChangingHTTPSBody(t, resp.Body, learner, func(row appservice.RuntimeEnhancementTargetOutcome) {
					if withdrawn || time.Now().Before(nextRead) || row.Kind != "transport_progress" {
						return
					}
					nextRead = time.Now().Add(300 * time.Millisecond)
					id := row.Query.Target.Identity
					cache, e := f.service.ReadRuntimeEnhancementTargetCache(t.Context(), appservice.RuntimeEnhancementTargetCacheRequest{ProfileID: f.profile.ID, Target: &id, NowUnixMS: time.Now().UnixMilli()})
					if e == nil && len(cache.Entries) == 1 {
						v := cache.Entries[0].Transfer
						withdrawn = v != nil && v.Withdrawal != nil && v.Withdrawal.ReasonCode == "contrary_active_progress"
					}
				})
			} else {
				if scenario == fairHighVolume {
					if resp.ContentLength != int64(len(payload)) {
						t.Fatal("wrong declared size", resp.ContentLength)
					}
					body = make([]byte, int(resp.ContentLength))
					_, err = io.ReadFull(resp.Body, body)
				} else {
					body, err = io.ReadAll(resp.Body)
				}
			}
			if closeErr := resp.Body.Close(); err == nil && scenario == fairHighVolume {
				err = closeErr
			}
		}
		finish()
		if err != nil || resp.StatusCode != 200 || resp.TLS == nil || len(resp.TLS.VerifiedChains) == 0 || sha256.Sum256(body) != digest || m.RouteScopedExecution == nil {
			t.Fatalf("request %d: err=%v, bytes=%d, scoped=%t", i+1, err, len(body), m.RouteScopedExecution != nil)
		}
		leaf := resp.Header.Get("X-Fixture-Leaf")
		observed[leaf]++
		rows := append(closed, DrainScopedEnhancementTCPOutcomes(128)...)
		var terminal appservice.RuntimeEnhancementTargetOutcome
		for _, row := range rows {
			fact := row.Facts()
			if fact.Kind == "transport_closed" {
				if terminal.AttemptID != "" {
					t.Fatal("two closes for one download")
				}
				terminal = fact
			}
		}
		if terminal.AttemptID == "" || terminal.Selection == nil || len(terminal.AdapterChain) == 0 || terminal.AdapterChain[0] != leaf {
			t.Fatalf("request %d, actual leaf %s, terminal chain %v", i+1, leaf, terminal.AdapterChain)
		}
		if attempts[terminal.AttemptID] {
			t.Fatalf("request %d reused a closed attempt", i+1)
		}
		attempts[terminal.AttemptID] = true
		ordinaryLeaf := firstBriefLeaf.Load()
		if scenario == fairSuccessor && ordinaryLeaf != nil && leaf == *ordinaryLeaf {
			ordinaryIdentity = terminal.CandidateIdentity
		}
		if terminal.Selection.ActualAttemptLane == "trial_candidate" {
			if terminal.Trial == nil {
				t.Fatal("trial without native custody")
			}
			m := terminal.Trial.Metadata()
			if m.CandidateIdentity != terminal.CandidateIdentity || m.IdentitySHA256 == "" || m.IdentitySHA256 != terminal.Selection.TrialIdentitySHA256 || m.MaxNewConnections != 3 || m.MaxConcurrentConnections != 1 {
				t.Fatalf("request %d used an unbound or excessive trial for %s", i+1, leaf)
			}
			if scenario == fairSuccessor && ordinaryLeaf != nil && leaf == *ordinaryLeaf {
				previousTrialUntil = m.ValidUntilUnixMS
			}
			if scenario == fairSuccessor && ordinaryLeaf != nil && leaf != *ordinaryLeaf && leaf != "DIRECT" && leaf != "proxy-1" {
				if ordinaryIdentity == "" || terminal.Selection.SelectedCandidateIdentity != ordinaryIdentity || m.BaselineIdentity == ordinaryIdentity || m.CandidateIdentity == ordinaryIdentity {
					t.Fatal("successor trial lost the distinct measured baseline or actual ranked fallback")
				}
				differentFallbackTrials++
			}
			if previous := trialByLeaf[leaf]; previous != "" && previous != m.IdentitySHA256 {
				t.Fatalf("request %d reissued an allowance for %s", i+1, leaf)
			}
			trialByLeaf[leaf] = m.IdentitySHA256
			trialCounts[m.IdentitySHA256]++
			if scenario == fairHighVolume && leaf == fastest {
				if !terminal.ClosedBulkProgress || terminal.ElapsedMS < 2000 || terminal.ElapsedMS >= 3000 || len(terminal.Windows) < 3 {
					t.Fatal("missing authentic completed high-volume evidence", terminal.ElapsedMS, len(terminal.Windows))
				}
				verifiedHighVolumeTrials++
			}
		}
		res, err := learner.Ingest(t.Context(), rows)
		if err != nil || res.Accepted != len(rows) {
			t.Fatalf("request %d, ingest %+v/%v: %v", i+1, res, len(rows), err)
		}
		id := terminal.Query.Target.Identity
		c, err := f.service.ReadRuntimeEnhancementTargetCache(t.Context(), appservice.RuntimeEnhancementTargetCacheRequest{ProfileID: f.profile.ID, Target: &id, NowUnixMS: time.Now().UnixMilli()})
		if err != nil || len(c.Entries) != 1 {
			t.Fatal("cache", err)
		}
		state := "none"
		var samples []string
		var budget string
		if ev := c.Entries[0].Transfer; ev != nil {
			state = ev.State
			for _, p := range ev.Paths {
				if scenario == fairChangingDirect && i >= 8 && len(p.AdapterChain) > 0 && p.AdapterChain[0] == "DIRECT" {
					t.Fatal("withdrawn candidate still contributes qualified transfer samples")
				}
				samples = append(samples, fmt.Sprintf("%v:%d/%d rates=%d-%d", p.AdapterChain, p.SampleCount, p.TrialSampleCount, p.LowerBytesPerSecond, p.UpperBytesPerSecond))
			}
			if ev.Current != nil && ev.Current.Trial != nil {
				b := ev.Current.Trial
				if b.UsedConnections != nil && b.ActiveConnections != nil && b.RemainingConnections != nil {
					budget = fmt.Sprintf("%d/%d/%d", *b.UsedConnections, *b.ActiveConnections, *b.RemainingConnections)
				}
			}
		}
		rank := terminal.Selection.RankBasis
		// A completed comparison can legitimately change the ordinary winner.
		// Once trial credit is spent, verify that the actual socket follows
		// that request's own normal Rank result without another trial charge.
		if scenario == fairSuccessor && differentFallbackTrials == 3 && terminal.Trial == nil &&
			terminal.Selection.ActualAttemptLane == "rank_selected" && terminal.Selection.SelectedCandidateIdentity == terminal.CandidateIdentity {
			afterCreditOrdinary++
		}
		if scenario != fairSuccessor && i >= (proxies+1)*3 && (leaf != fastest || terminal.Selection.ActualAttemptLane != "rank_selected" || rank != "target_transfer_preferred" && rank != "transfer_baseline_retained") {
			t.Errorf("warm request %d selected %s with rank %s lane %s, expected measured fastest %s", i+1, leaf, rank, terminal.Selection.ActualAttemptLane, fastest)
		}
		t.Logf("request=%d leaf=%s rank=%s lane=%s state=%s budget=%s samples=%v renewal=%d", i+1, leaf, rank, terminal.Selection.ActualAttemptLane, state, budget, samples, renewals)
	}
	if scenario == fairSuccessor && (differentFallbackTrials != 3 || afterCreditOrdinary == 0) {
		t.Fatalf("fourth-leaf trials %d, later sockets following ordinary Rank %d, actual origins %v", differentFallbackTrials, afterCreditOrdinary, observed)
	}
	if scenario == fairHighVolume && verifiedHighVolumeTrials != 3 {
		t.Fatal("fast leaf did not contribute three distinct, complete trial streams", verifiedHighVolumeTrials)
	}
	if scenario == fairChangingDirect && !withdrawn {
		t.Fatal("contradictory progress was not observed on the active challenger")
	}
	for _, leaf := range peers {
		if observed[leaf] < 3 {
			t.Errorf("only %d complete business downloads via %s; distribution %v", observed[leaf], leaf, observed)
		}
	}
	if len(trialByLeaf) != proxies || len(trialCounts) != proxies || renewals == 0 {
		t.Errorf("challenged %d separate leaves across %d unique trials and %d renewals", len(trialByLeaf), len(trialCounts), renewals)
	}
	for leaf, identity := range trialByLeaf {
		if trialCounts[identity] != 3 {
			t.Errorf("%s used %d connections on its one trial", leaf, trialCounts[identity])
		}
	}
	if f.outer.Now() != "proxy-1" {
		t.Fatal("manual group choice changed")
	}
}

func sendScopedTransferSegments(w http.ResponseWriter, payload []byte, segments int) bool {
	for i := 0; i < segments; i++ {
		time.Sleep(100 * time.Millisecond)
		if _, err := w.Write(payload[len(payload)*i/segments : len(payload)*(i+1)/segments]); err != nil {
			return false
		}
		w.(http.Flusher).Flush()
	}
	return true
}

// Consume native progress while the real socket is still moving: the bounded
// queue deliberately coalesces intermediate windows if it is drained only at EOF.
func readScopedChangingHTTPSBody(t *testing.T, body io.Reader, learner *appservice.RuntimeEnhancementTargetLearner, progress func(appservice.RuntimeEnhancementTargetOutcome)) ([]byte, []appservice.RuntimeEnhancementTargetOutcomeWitness, error) {
	t.Helper()
	var data bytes.Buffer
	var closed []appservice.RuntimeEnhancementTargetOutcomeWitness
	buf := make([]byte, 8192)
	for {
		n, err := body.Read(buf)
		data.Write(buf[:n])
		for _, row := range DrainScopedEnhancementTCPOutcomes(64) {
			fact := row.Facts()
			if fact.Kind == "transport_closed" {
				closed = append(closed, row)
				continue
			}
			scopedTransferIngestLiveOriginalRows(t, learner, []appservice.RuntimeEnhancementTargetOutcomeWitness{row})
			progress(fact)
		}
		if err == io.EOF {
			return data.Bytes(), closed, nil
		}
		if err != nil {
			return data.Bytes(), closed, err
		}
	}
}

// The high-volume receipt needs a peer EOF. The default HTTP transport
// closes a non-reusable socket as soon as Content-Length is satisfied,
// which can preempt the origin's close and correctly disqualify the flow.
// Own this TLS client through the peer's end of the stream, under the
// original request deadline. Nothing in the native observer is relaxed.
func openPeerClosedDownload(client net.Conn, httpClient *http.Client, host string, timeout time.Duration) (*http.Response, error) {
	if err := client.SetDeadline(time.Now().Add(timeout)); err != nil {
		return nil, err
	}
	config := httpClient.Transport.(*http.Transport).TLSClientConfig.Clone()
	config.ServerName = host
	conn := tls.Client(client, config)
	req, err := http.NewRequest(http.MethodGet, "https://"+host+"/fixture", nil)
	if err != nil {
		return nil, err
	}
	req.Close = true
	if err = req.Write(conn); err != nil {
		return nil, err
	}
	reader := bufio.NewReader(conn)
	resp, err := http.ReadResponse(reader, req)
	if err != nil {
		return nil, err
	}
	state := conn.ConnectionState()
	resp.TLS = &state
	resp.Body = &peerClosedDownload{ReadCloser: resp.Body, reader: reader, wire: client}
	return resp, nil
}

type peerClosedDownload struct {
	io.ReadCloser
	reader *bufio.Reader
	wire   net.Conn
}

func (b *peerClosedDownload) Close() error {
	if err := b.ReadCloser.Close(); err != nil {
		return err
	}
	// TLS close_notify may precede the socket EOF. Reject both trailing
	// plaintext and extra bytes after the final record.
	var one [1]byte
	for _, r := range []io.Reader{b.reader, b.wire} {
		if n, err := r.Read(one[:]); n != 0 || err != io.EOF {
			return fmt.Errorf("expected peer EOF, read %d: %v", n, err)
		}
	}
	return nil
}
