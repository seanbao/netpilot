package targetlab

import (
	"bytes"
	"context"
	"crypto/tls"
	"crypto/x509"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"testing"
	"time"
)

func physicalDownloadTestLab(t *testing.T) (*Lab, Manifest) {
	t.Helper()
	return physicalDownloadTestLabScene(t, PhysicalDownloadProxySlowDirectFast)
}

func physicalDownloadTestLabScene(t *testing.T, scene string) (*Lab, Manifest) {
	t.Helper()
	spec := physicalTestSpec()
	spec.Ports = physicalAvailablePorts(t)
	spec.DNSAnswerTTLSeconds = 60
	spec.DownloadScenario = scene
	plan, err := NewPhysicalPairPlan(spec)
	if err != nil {
		t.Fatal(err)
	}
	raw, _ := json.MarshalIndent(plan, "", "  ")
	restored, err := RestorePhysicalPairPlan(append(raw, '\n'), []byte(plan.PrivateKeyPEM))
	if err != nil {
		t.Fatal(err)
	}
	expected, err := restored.ExpectedManifest()
	if err != nil {
		t.Fatal(err)
	}
	lab, err := Start(Config{Physical: restored, ListenIP: spec.ListenIP, AdvertiseIP: spec.AdvertiseIP})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = lab.Close() })
	before, _ := json.Marshal(expected)
	after, _ := json.Marshal(lab.Manifest())
	if !bytes.Equal(before, after) {
		t.Fatal("physical download expected/actual manifest changed")
	}
	return lab, expected
}

// Explicit loopback fixture paths; this test does not execute Android or assert
// that the product selected a baseline, trial or preferred download path.
func physicalDownloadHTTP(t *testing.T, manifest Manifest, proxy bool) *http.Client {
	t.Helper()
	roots := x509.NewCertPool()
	if !roots.AppendCertsFromPEM([]byte(manifest.CA)) {
		t.Fatal("CA missing")
	}
	tr := &http.Transport{TLSClientConfig: &tls.Config{RootCAs: roots, MinVersion: tls.VersionTLS12}, DisableKeepAlives: true, ForceAttemptHTTP2: false}
	tr.DialContext = func(ctx context.Context, network, address string) (net.Conn, error) {
		_, port, err := net.SplitHostPort(address)
		if err != nil {
			return nil, err
		}
		return (&net.Dialer{}).DialContext(ctx, "tcp4", net.JoinHostPort("127.0.0.1", port))
	}
	if proxy {
		tr.Proxy = func(*http.Request) (*url.URL, error) {
			return &url.URL{Scheme: "http", Host: manifest.ProxyAddress}, nil
		}
	}
	t.Cleanup(tr.CloseIdleConnections)
	return &http.Client{Transport: tr, Timeout: 24 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return fmt.Errorf("redirect refused") }}
}

func TestPhysicalDownloadSceneManifestAndClosedHeldRequest(t *testing.T) {
	lab, m := physicalDownloadTestLab(t)
	if m.DownloadScenario != PhysicalDownloadProxySlowDirectFast || len(m.Targets) != 10 || len(m.DownloadTargets) != 4 {
		t.Fatal("scene replaced ordinary targets or lacks separate downloads")
	}
	main := m.DownloadTargets[0]
	if main.Name != "download" || main.BodyBytes != 1081344 || main.BodySHA256 != "a6e806e7b04f7d732128fb6ada106a98e149f92fada3c89c089b36942bc6c962" ||
		main.ChunkBytes != 16384 || main.DirectChunkDelayUS != 62500 || main.ProxyChunkDelayUS != 125000 || main.HeldMaxWaitMS != 90000 || main.HeldBodyBytes != 32 ||
		main.HeldBodySHA256 != "769fd15537f11bab308580b082d760babaef2a61ad19984e5f55f2847de71461" {
		t.Fatal("frozen E4e body/pacing/held metadata changed", main)
	}
	if m.DownloadTargets[2].HeldPathPrefix != "" || m.DownloadTargets[2].HeldMaxWaitMS != 0 {
		t.Fatal("calibration advertised a business-only held control")
	}
	proxyOnly := m.DownloadTargets[1]
	if proxyOnly.Name != "download-proxy-only" || proxyOnly.Condition != "proxy_only" || proxyOnly.BodyBytes != 25 ||
		proxyOnly.BodySHA256 != "394d641c3757a831e8836a2c77df4639e5d0bedad67cf1bff4ed5cbc4795999d" {
		t.Fatal("proxy-only resource changed", proxyOnly)
	}
	u, _ := url.Parse(main.URL)
	_, dnsPort, _ := net.SplitHostPort(m.DNSAddress)
	answer := physicalDNSAnswer(t, net.JoinHostPort("127.0.0.1", dnsPort), u.Hostname())
	if len(answer.Answers) != 1 || answer.Answers[0].Header.TTL != 60 {
		t.Fatal("download hostname lost frozen DNS answer")
	}
	id := "req-" + strings.Repeat("a", 32)
	if lab.ReleasePhysicalDownloadHeld(id) == nil {
		t.Fatal("unknown release accepted")
	}
	response, err := physicalDownloadHTTP(t, m, true).Get(main.URL + main.HeldPathPrefix + id)
	if err != nil {
		t.Fatal(err)
	}
	defer response.Body.Close()
	one := make([]byte, 1)
	if _, err := io.ReadFull(response.Body, one); err != nil || one[0] != 'h' {
		t.Fatal("original held first byte absent", err)
	}
	began := time.Now()
	if err := lab.Close(); err != nil || time.Since(began) > 5*time.Second {
		t.Fatal("CLOSE failed to cancel held handler in original cleanup budget", err)
	}
	if lab.ReleasePhysicalDownloadHeld(id) == nil {
		t.Fatal("late release accepted after close")
	}
	rows := lab.DownloadReceipts()
	if len(rows) != 1 || rows[0].RequestID != id || rows[0].WrittenBodyBytes != 1 || rows[0].Outcome != "held_client_closed" {
		t.Fatal("close created/replayed/completed held business", rows)
	}
	resource := lab.ResourceSnapshot()
	if resource["active_connections"] != 0 || resource["active_download_handlers"] != 0 || resource["close_completed"] != true {
		t.Fatal("known owned resources retained", resource)
	}
	spec := physicalTestSpec()
	spec.DownloadScenario = "unknown"
	if _, err := NewPhysicalPairPlan(spec); err == nil {
		t.Fatal("unknown scenario accepted")
	}
}

func TestPhysicalDownloadSceneTenOriginalResourcesAndClose(t *testing.T) {
	lab, m := physicalDownloadTestLab(t)
	main, other := m.DownloadTargets[0], m.DownloadTargets[1]
	direct, proxy := physicalDownloadHTTP(t, m, false), physicalDownloadHTTP(t, m, true)
	heldID := "req-" + fmt.Sprintf("%032x", 1)
	heldClient := physicalDownloadHTTP(t, m, true)
	heldClient.Timeout = 90 * time.Second
	held, err := heldClient.Get(main.URL + main.HeldPathPrefix + heldID)
	if err != nil {
		t.Fatal(err)
	}
	defer held.Body.Close()
	first := make([]byte, 1)
	if _, err := io.ReadFull(held.Body, first); err != nil || first[0] != 'h' {
		t.Fatal("held first byte missing", err)
	}
	if lab.ReleasePhysicalDownloadHeld("req-"+strings.Repeat("f", 32)) == nil {
		t.Fatal("different request released original socket")
	}
	sequence := []struct {
		label   string
		target  DownloadTarget
		proxied bool
	}{
		{"cold", main, true}, {"other-cold", other, true}, {"baseline-1", main, true}, {"baseline-2", main, true},
		{"trial-0", main, false}, {"trial-1", main, false}, {"trial-2", main, false}, {"warm", main, false}, {"other-warm", other, true},
	}
	ids := map[string]bool{heldID: true}
	for i, cell := range sequence {
		id := "req-" + fmt.Sprintf("%032x", i+2)
		ids[id] = true
		client := direct
		if cell.proxied {
			client = proxy
		}
		response, err := client.Get(cell.target.URL + "/v1/download/" + id)
		if err != nil {
			t.Fatal(cell.label, err)
		}
		body, err := io.ReadAll(io.LimitReader(response.Body, int64(cell.target.BodyBytes)+1))
		_ = response.Body.Close()
		if err != nil || response.StatusCode != 200 || response.ContentLength != int64(cell.target.BodyBytes) || len(body) != cell.target.BodyBytes || hash(body) != cell.target.BodySHA256 ||
			response.TLS == nil || len(response.TLS.VerifiedChains) == 0 {
			t.Fatal("full TLS/resource mismatch", cell.label, err)
		}
	}
	if err := lab.ReleasePhysicalDownloadHeld(heldID); err != nil {
		t.Fatal(err)
	}
	if lab.ReleasePhysicalDownloadHeld(heldID) == nil {
		t.Fatal("duplicate release accepted")
	}
	tail, err := io.ReadAll(held.Body)
	_ = held.Body.Close()
	heldBody := append(first, tail...)
	if err != nil || len(heldBody) != main.HeldBodyBytes || hash(heldBody) != main.HeldBodySHA256 {
		t.Fatal("original held socket did not complete unchanged", err)
	}
	// Wait only for original handler completion, never another request/close.
	until := time.Now().Add(time.Second)
	for lab.ResourceSnapshot()["active_download_handlers"] != 0 && time.Now().Before(until) {
		time.Sleep(time.Millisecond)
	}
	began := time.Now()
	if err := lab.Close(); err != nil || time.Since(began) > 5*time.Second {
		t.Fatal("owned close deadline", err)
	}
	rows := lab.DownloadReceipts()
	_, proxies := lab.Receipts()
	if len(rows) != 10 || len(proxies) != 6 {
		t.Fatal("extra/missing source or CONNECT requests", len(rows), len(proxies))
	}
	for _, r := range rows {
		if !ids[r.RequestID] || r.RunID != m.RunID || r.Scenario != PhysicalDownloadProxySlowDirectFast || r.Outcome != "complete_body_written" ||
			r.WrittenBodyBytes != r.DeclaredBodyBytes || r.WrittenBodySHA256 != r.DeclaredBodySHA256 || r.ObservedPeer == "" || r.ObservedLocal == "" || r.SourceElapsedNS <= 0 {
			t.Fatal("independent source completion missing", r)
		}
		delete(ids, r.RequestID)
		if r.Target == "download" && !r.Held {
			want := int64(62500)
			if r.Egress == "CONTROLLED_PROXY" {
				want = 125000
			}
			if r.ChunkDelayUS != want || r.PacingPauseCount != 65 || r.PacingPauseNS < 65*want*1000 || r.SourceElapsedNS < r.PacingPauseNS {
				t.Fatal("actual E4e pacing absent", r)
			}
		}
		if r.Held && (r.RequestID != heldID || r.HeldReleaseState != "released") {
			t.Fatal("held source identity/state changed", r)
		}
		if r.Egress == "CONTROLLED_PROXY" {
			matches := 0
			for _, p := range proxies {
				if p.ConnectionID == r.ConnectionID && p.Authority == r.Authority && p.Scope == r.Scope && p.Outcome == "connected" &&
					p.OutboundLocal == r.ObservedPeer && p.OutboundRemote == r.ObservedLocal {
					matches++
				}
			}
			if matches != 1 {
				t.Fatal("actual source/proxy socket join missing", r)
			}
		} else if r.ConnectionID != "" {
			t.Fatal("direct path borrowed proxy ownership", r)
		}
	}
	if len(ids) != 0 || lab.ResourceSnapshot()["active_connections"] != 0 || lab.ResourceSnapshot()["active_download_handlers"] != 0 || lab.ResourceSnapshot()["close_completed"] != true {
		t.Fatal("original requests/resources not final", ids, lab.ResourceSnapshot())
	}
	_, port, _ := net.SplitHostPort(m.DNSAddress)
	n, _ := strconv.Atoi(port)
	udp, err := net.ListenUDP("udp4", &net.UDPAddr{IP: net.ParseIP("127.0.0.1"), Port: n})
	if err != nil {
		t.Fatal("DNS listener retained", err)
	}
	_ = udp.Close()
	evidence, err := json.Marshal(map[string]any{"scope": "staged overlay physical service only; explicit loopback fixture paths, not Android/default strategy acceptance", "manifest": m, "source_receipts": rows, "proxy_receipts": proxies, "resources": lab.ResourceSnapshot()})
	if err != nil {
		t.Fatal(err)
	}
	t.Logf("P10_STAGE_SOURCE_EVIDENCE %s", evidence)
}

func TestPhysicalDownloadClosedScenesKeepFrozenManifestAndRejectUnknowns(t *testing.T) {
	for _, cell := range []struct {
		scene, condition  string
		directUS, proxyUS int64
	}{
		{PhysicalDownloadProxySlowDirectFast, "proxy_slow_direct_fast", 62500, 125000},
		{PhysicalDownloadDirectSlowProxyFast, "direct_slow_proxy_fast", 125000, 62500},
		{PhysicalDownloadOriginLimited, "origin_limited", 125000, 125000},
		{PhysicalDownloadEarlyProgressBudget, "early_progress_budget", 62500, 125000},
	} {
		t.Run(cell.scene, func(t *testing.T) {
			spec := physicalTestSpec()
			spec.Ports = physicalAvailablePorts(t)
			spec.DownloadScenario = cell.scene
			plan, err := NewPhysicalPairPlan(spec)
			if err != nil {
				t.Fatal(err)
			}
			manifest, err := plan.ExpectedManifest()
			if err != nil || manifest.DownloadScenario != cell.scene || len(manifest.DownloadTargets) != 4 {
				t.Fatal("closed scene manifest", err)
			}
			for _, target := range manifest.DownloadTargets {
				want := cell.condition
				if target.Name == "download-proxy-only" {
					want = "proxy_only"
				}
				if target.Condition != want || target.Scenario != cell.scene || target.DirectChunkDelayUS != cell.directUS || target.ProxyChunkDelayUS != cell.proxyUS || target.ChunkBytes != 16384 || target.StallAfterBytes != 0 || target.MaxStallMS != 0 {
					t.Fatal("scene admitted unfrozen pacing or changed other-target boundary", target)
				}
			}
		})
	}
	for _, scene := range []string{"unknown", "direct_slow_proxy_fast_v1_suffix", "origin_limited_v1:1", "proxy_slow_direct_fast_v1=1", "early_progress_budget_v1:1", "early_progress_budget_v1_suffix"} {
		spec := physicalTestSpec()
		spec.DownloadScenario = scene
		if _, err := NewPhysicalPairPlan(spec); err == nil {
			t.Fatal("unknown/arbitrary pacing admitted", scene)
		}
	}
}

// Each new closed scene proves real TLS/body and source pauses on both paths,
// one original held socket, a proxy-only sibling and actual eight-port cleanup.
// These are fixture measurements, never Android/default-policy acceptance.
func TestPhysicalDownloadNegativeScenesActualPacingHeldReleaseAndClose(t *testing.T) {
	for _, cell := range []struct {
		scene             string
		directUS, proxyUS int64
		heldProxy         bool
	}{
		{PhysicalDownloadDirectSlowProxyFast, 125000, 62500, false},
		{PhysicalDownloadOriginLimited, 125000, 125000, true},
	} {
		t.Run(cell.scene, func(t *testing.T) {
			lab, manifest := physicalDownloadTestLabScene(t, cell.scene)
			main, other := manifest.DownloadTargets[0], manifest.DownloadTargets[1]
			if main.HeldMaxWaitMS != 90000 || main.HeldBodyBytes != 32 || main.BodyBytes != 1081344 || main.BodySHA256 != "a6e806e7b04f7d732128fb6ada106a98e149f92fada3c89c089b36942bc6c962" {
				t.Fatal("original body/held contract changed")
			}
			direct, proxy := physicalDownloadHTTP(t, manifest, false), physicalDownloadHTTP(t, manifest, true)
			heldClient := direct
			if cell.heldProxy {
				heldClient = proxy
			}
			heldID := "req-" + fmt.Sprintf("%032x", 101)
			held, err := heldClient.Get(main.URL + main.HeldPathPrefix + heldID)
			if err != nil {
				t.Fatal(err)
			}
			defer held.Body.Close()
			first := make([]byte, 1)
			if _, err := io.ReadFull(held.Body, first); err != nil || first[0] != 'h' {
				t.Fatal("held original first byte", err)
			}
			if lab.ReleasePhysicalDownloadHeld("req-"+strings.Repeat("f", 32)) == nil {
				t.Fatal("foreign release accepted")
			}
			for i, target := range []DownloadTarget{main, main, other} {
				client := direct
				if i != 0 {
					client = proxy
				}
				response, err := client.Get(target.URL + "/v1/download/req-" + fmt.Sprintf("%032x", i+102))
				if err != nil {
					t.Fatal(err)
				}
				body, err := io.ReadAll(io.LimitReader(response.Body, int64(target.BodyBytes)+1))
				_ = response.Body.Close()
				u, _ := url.Parse(target.URL)
				if err != nil || response.StatusCode != 200 || response.ContentLength != int64(target.BodyBytes) || len(body) != target.BodyBytes || hash(body) != target.BodySHA256 || response.TLS == nil || len(response.TLS.VerifiedChains) == 0 || response.TLS.ServerName != u.Hostname() {
					t.Fatal("actual verified TLS/full body differs", i, err)
				}
			}
			if err := lab.ReleasePhysicalDownloadHeld(heldID); err != nil {
				t.Fatal(err)
			}
			if lab.ReleasePhysicalDownloadHeld(heldID) == nil {
				t.Fatal("duplicate original release accepted")
			}
			tail, err := io.ReadAll(held.Body)
			_ = held.Body.Close()
			if body := append(first, tail...); err != nil || len(body) != 32 || hash(body) != main.HeldBodySHA256 {
				t.Fatal("held original did not complete", err)
			}
			ports, err := lab.PhysicalPorts()
			if err != nil {
				t.Fatal(err)
			}
			beforeClose := time.Now()
			if err := lab.Close(); err != nil || time.Since(beforeClose) > 5*time.Second {
				t.Fatal("original cleanup ceiling", err)
			}
			rows := lab.DownloadReceipts()
			_, proxies := lab.Receipts()
			wantProxy := 2
			if cell.heldProxy {
				wantProxy++
			}
			if len(rows) != 4 || len(proxies) != wantProxy {
				t.Fatal("unexpected scene request/socket count", len(rows), len(proxies))
			}
			for _, row := range rows {
				if row.Scenario != cell.scene || row.Outcome != "complete_body_written" || row.WrittenBodyBytes != row.DeclaredBodyBytes || row.WrittenBodySHA256 != row.DeclaredBodySHA256 || row.ObservedPeer == "" || row.ObservedLocal == "" || row.SourceElapsedNS <= 0 {
					t.Fatal("real scene source receipt", row)
				}
				if row.Target == "download" && !row.Held {
					want := cell.directUS
					if row.Egress == "CONTROLLED_PROXY" {
						want = cell.proxyUS
					}
					if row.ChunkDelayUS != want || row.PacingPauseCount != 65 || row.PacingPauseNS < 65*want*1000 || row.SourceElapsedNS < row.PacingPauseNS {
						t.Fatal("actual source pacing absent", row)
					}
				}
				if row.Held && (row.RequestID != heldID || row.HeldReleaseState != "released") {
					t.Fatal("original held custody", row)
				}
				if row.Egress == "CONTROLLED_PROXY" {
					joined := 0
					for _, p := range proxies {
						if p.ConnectionID == row.ConnectionID && p.Authority == row.Authority && p.Scope == row.Scope && p.Outcome == "connected" && p.OutboundLocal == row.ObservedPeer && p.OutboundRemote == row.ObservedLocal {
							joined++
						}
					}
					if joined != 1 {
						t.Fatal("source/proxy socket did not join", row)
					}
				} else if row.Egress != "DIRECT" || row.ConnectionID != "" {
					t.Fatal("direct borrowed proxy identity", row)
				}
			}
			resource := lab.ResourceSnapshot()
			if resource["active_connections"] != 0 || resource["active_download_handlers"] != 0 || resource["close_completed"] != true {
				t.Fatal("owned resources remain", resource)
			}
			for _, port := range []int{ports.BusinessPublic, ports.BusinessPrivate, ports.BusinessRefusal, ports.CalibrationPublic, ports.CalibrationPrivate, ports.CalibrationRefusal, ports.Proxy} {
				listener, err := net.Listen("tcp4", net.JoinHostPort("127.0.0.1", strconv.Itoa(port)))
				if err != nil {
					t.Fatal("owned TCP listener remains", port, err)
				}
				_ = listener.Close()
			}
			listener, err := net.ListenPacket("udp4", net.JoinHostPort("127.0.0.1", strconv.Itoa(ports.DNS)))
			if err != nil {
				t.Fatal("owned DNS listener remains", err)
			}
			_ = listener.Close()
			t.Logf("closed_scene=%s actual_TLS_bodies=2 plus_proxy_only=1 held_original=1 proxy_CONNECT=%d complete_source_receipts=%d actual_pacing_us_direct=%d proxy=%d all8ports_rebound resources0=true", cell.scene, wantProxy, len(rows), cell.directUS, cell.proxyUS)
		})
	}
}
