//go:build linux

package targetlab

import (
	"bufio"
	"context"
	"crypto/tls"
	"encoding/json"
	"io"
	"net"
	"net/http"
	"net/url"
	"strings"
	"testing"
	"time"
)

func startTestLab(t *testing.T) *Lab {
	t.Helper()
	lab, err := Start(Config{})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := lab.Close(); err != nil {
			t.Error(err)
		}
	})
	return lab
}

func TestCalibrationProvesEachPathAndCorrelatesFullResponses(t *testing.T) {
	lab := startTestLab(t)
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	report, err := Calibrate(ctx, lab)
	if err != nil || !report.Passed || len(report.Attempts) != 10 {
		t.Fatalf("calibration=%+v err=%v", report, err)
	}
	for _, attempt := range report.Attempts {
		if !attempt.ConditionConfirmed || attempt.Success != attempt.ExpectedSuccess {
			t.Fatalf("bad condition: %+v", attempt)
		}
		if attempt.Success && (attempt.BodyBytes < 4096 || len(attempt.BodySHA256) != 64) {
			t.Fatalf("incomplete response: %+v", attempt)
		}
		if attempt.Success && (!attempt.EOF || !attempt.TLSVerified || attempt.HTTPStatus != 200 ||
			attempt.HTTPContentLength != int64(len(attempt.Body)) || attempt.BodyBytes != len(attempt.Body) ||
			attempt.BodySHA256 != hash(attempt.Body) || len(attempt.TransferEncoding) != 0 || len(attempt.TLSLeafSHA256) != 64) {
			t.Fatal("calibration client completion/TLS/body evidence missing")
		}
	}
	receipts, proxies := lab.Receipts()
	if len(receipts) != 8 || len(proxies) != 5 {
		t.Fatalf("unexpected source receipts: %d proxy receipts: %d", len(receipts), len(proxies))
	}
	for _, receipt := range receipts {
		if receipt.Response.Scope != "calibration" || !strings.HasPrefix(receipt.Response.RequestID, "cal-") {
			t.Fatalf("calibration contaminated business evidence: %+v", receipt)
		}
	}
}

func TestCalibrationCannotAccessBusinessOrChooseExitUsingHeaders(t *testing.T) {
	lab := startTestLab(t)
	for _, proxy := range []bool{false, true} {
		transport, err := NewCalibrationTransport(lab.Manifest(), proxy)
		if err != nil {
			t.Fatal(err)
		}
		defer transport.CloseIdleConnections()
		client := &http.Client{Transport: transport, Timeout: time.Second}
		for _, target := range lab.Manifest().Targets {
			if target.Scope != "business" {
				continue
			}
			_, err := client.Get(target.URL + "/v1/receipt/cal-" + strings.Repeat("a", 32))
			if err == nil {
				t.Fatal("calibration entered business endpoint")
			}
		}
	}
	transport, _ := NewCalibrationTransport(lab.Manifest(), false)
	defer transport.CloseIdleConnections()
	for _, target := range lab.Manifest().Targets {
		if target.Scope != "calibration" || target.Name != "alpha" {
			continue
		}
		request, _ := http.NewRequest(http.MethodGet, target.URL+"/v1/receipt/cal-"+strings.Repeat("b", 32), nil)
		request.Header.Set("X-Targetlab-Egress", "CONTROLLED_PROXY")
		request.Header.Set("X-Targetlab-Connection-ID", "forged")
		response, err := (&http.Client{Transport: transport, Timeout: time.Second}).Do(request)
		if err != nil {
			t.Fatal(err)
		}
		body, _ := io.ReadAll(response.Body)
		response.Body.Close()
		var parsed Response
		if err := json.Unmarshal(body, &parsed); err != nil {
			t.Fatal(err)
		}
		if parsed.Egress != "DIRECT" || parsed.ConnectionID != "" {
			t.Fatalf("client forged egress: %+v", parsed)
		}
	}
}

func TestTLSHostnameAndResponseContentRemainVerified(t *testing.T) {
	lab := startTestLab(t)
	transport, _ := NewCalibrationTransport(lab.Manifest(), false)
	defer transport.CloseIdleConnections()
	transport.TLSClientConfig.ServerName = "wrong.targetlab.test"
	for _, target := range lab.Manifest().Targets {
		if target.Scope == "calibration" && target.Name == "alpha" {
			_, err := (&http.Client{Transport: transport, Timeout: time.Second}).Get(target.URL + "/v1/receipt/cal-" + strings.Repeat("c", 32))
			if err == nil {
				t.Fatal("wrong TLS hostname accepted")
			}
		}
	}
	receipts, _ := lab.Receipts()
	if len(receipts) != 0 {
		t.Fatal("TLS failure emitted HTTP receipt")
	}
	m := lab.Manifest()
	target := Target{Name: "alpha", Scope: "calibration"}
	attempt := CalibrationAttempt{RequestID: "cal-" + strings.Repeat("c", 32), Path: "DIRECT"}
	forged := Response{RunID: m.RunID, RequestID: attempt.RequestID, Target: target.Name, Scope: "calibration", Egress: "DIRECT", ObservedPeer: "127.0.0.1:1234", Payload: "incomplete", PayloadSHA256: hash([]byte("incomplete"))}
	if validateResponse(m, target, attempt, forged) {
		t.Fatal("self-consistent hash of incomplete payload accepted")
	}
}

func TestCloseReleasesAllBoundTCPAndDNSPorts(t *testing.T) {
	lab := startTestLab(t)
	manifest := lab.Manifest()
	addresses := map[string]bool{manifest.ProxyAddress: true}
	for _, target := range manifest.Targets {
		parsed, _ := url.Parse(target.URL)
		_, port, _ := net.SplitHostPort(parsed.Host)
		addresses[net.JoinHostPort("127.0.0.1", port)] = true
	}
	if err := lab.Close(); err != nil {
		t.Fatal(err)
	}
	for address := range addresses {
		listener, err := net.Listen("tcp4", address)
		if err != nil {
			t.Fatalf("retained TCP resource %s: %v", address, err)
		}
		listener.Close()
	}
	address, _ := net.ResolveUDPAddr("udp4", manifest.DNSAddress)
	listener, err := net.ListenUDP("udp4", address)
	if err != nil {
		t.Fatal(err)
	}
	listener.Close()
}

func TestProxyRejectsUnknownAuthorityAndHostRebinding(t *testing.T) {
	lab := startTestLab(t)
	proxyURL := &url.URL{Scheme: "http", Host: lab.Manifest().ProxyAddress}
	transport := &http.Transport{Proxy: http.ProxyURL(proxyURL), TLSClientConfig: &tls.Config{MinVersion: tls.VersionTLS12}}
	defer transport.CloseIdleConnections()
	if _, err := (&http.Client{Transport: transport, Timeout: time.Second}).Get("https://example.invalid/"); err == nil {
		t.Fatal("lab became an open proxy")
	}
	_, rejected := lab.Receipts()
	if len(rejected) != 1 || rejected[0].Authority != "" || rejected[0].AuthoritySHA256 != hash([]byte("example.invalid:443")) ||
		rejected[0].RejectionReason != "unknown_authority" || rejected[0].Scope != "unattributed" ||
		rejected[0].HTTPStatus != http.StatusForbidden || rejected[0].UpstreamConnectState != "not_started" ||
		rejected[0].ConnectionID != "" || rejected[0].OutboundLocal != "" || rejected[0].OutboundRemote != "" {
		t.Fatal("unknown CONNECT was not retained as a redacted, unconnected diagnostic", rejected)
	}
	// Same owned hostname with another owned target's port must still get the
	// original wire 403. It cannot become an alias, allocate a slot or dial.
	var ownedURL, otherURL *url.URL
	for _, target := range lab.Manifest().Targets {
		u, _ := url.Parse(target.URL)
		if target.Scope == "calibration" && target.Name == "beta" {
			ownedURL = u
		}
		if target.Scope == "calibration" && target.Name == "alpha" {
			otherURL = u
		}
	}
	if ownedURL == nil || otherURL == nil || ownedURL.Port() == otherURL.Port() {
		t.Fatal("existing fixture lacks the owned host/different port negative")
	}
	wrongAuthority := net.JoinHostPort(ownedURL.Hostname(), otherURL.Port())
	conn, err := net.DialTimeout("tcp4", lab.Manifest().ProxyAddress, time.Second)
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	if err := conn.SetDeadline(time.Now().Add(time.Second)); err != nil {
		t.Fatal(err)
	}
	rejectedRequest := &http.Request{Method: http.MethodConnect, Host: wrongAuthority, URL: &url.URL{Host: wrongAuthority},
		Header: http.Header{"Proxy-Authorization": {"Basic secret-must-not-enter-receipts"}}}
	if err := rejectedRequest.Write(conn); err != nil {
		t.Fatal(err)
	}
	wrongResponse, err := http.ReadResponse(bufio.NewReader(conn), rejectedRequest)
	if err != nil {
		t.Fatal(err)
	}
	_ = wrongResponse.Body.Close()
	_, rejected = lab.Receipts()
	if wrongResponse.StatusCode != http.StatusForbidden || len(rejected) != 2 {
		t.Fatal("owned-host wrong-port request did not keep the original 403", wrongResponse.StatusCode, rejected)
	}
	last := rejected[1]
	if last.Authority != wrongAuthority || last.AuthoritySHA256 != hash([]byte(wrongAuthority)) ||
		last.RejectionReason != "owned_host_wrong_port" || last.Scope != "unattributed" || last.ObservedUnixMS <= 0 ||
		last.Outcome != "denied_before_connect" || last.HTTPStatus != http.StatusForbidden ||
		last.UpstreamConnectState != "not_started" || last.ConnectionID != "" ||
		last.OutboundLocal != "" || last.OutboundRemote != "" || len(lab.slots) != 0 {
		t.Fatal("owned-host mismatch lost its safe no-connect diagnostic", last)
	}
	encoded, err := json.Marshal(rejected)
	if err != nil || strings.Contains(string(encoded), "secret-must-not-enter-receipts") || strings.Contains(string(encoded), "example.invalid") {
		t.Fatal("denial receipt exported credentials or unknown authority")
	}
	// CONNECT to a permitted health authority cannot smuggle alpha through its TLS stream.
	cal, _ := NewCalibrationTransport(lab.Manifest(), true)
	defer cal.CloseIdleConnections()
	var health, alpha Target
	for _, target := range lab.Manifest().Targets {
		if target.Scope == "calibration" {
			if target.Name == "health" {
				health = target
			}
			if target.Name == "alpha" {
				alpha = target
			}
		}
	}
	request, _ := http.NewRequest(http.MethodGet, health.URL+"/v1/receipt/cal-"+strings.Repeat("d", 32), nil)
	parsedAlpha, _ := url.Parse(alpha.URL)
	request.Host = parsedAlpha.Host
	response, err := (&http.Client{Transport: cal, Timeout: time.Second}).Do(request)
	if err != nil {
		t.Fatal(err)
	}
	defer response.Body.Close()
	if response.StatusCode != http.StatusForbidden {
		t.Fatalf("rebound proxy authority status=%d", response.StatusCode)
	}
}

func TestNativeHealthHEADUsesSeparateEvidenceScope(t *testing.T) {
	lab := startTestLab(t)
	manifest := lab.Manifest()
	transport, _ := NewCalibrationTransport(manifest, false)
	defer transport.CloseIdleConnections()
	// This is a host health-check adapter, not the calibration or business driver.
	// Resolve exactly the generated health URL and retain normal CA/hostname checks.
	parsed, _ := url.Parse(manifest.HealthURL)
	transport.Proxy = nil
	transport.DialContext = func(ctx context.Context, _, authority string) (net.Conn, error) {
		if authority != parsed.Host {
			return nil, io.EOF
		}
		_, port, _ := net.SplitHostPort(authority)
		return (&net.Dialer{}).DialContext(ctx, "tcp4", net.JoinHostPort("127.0.0.1", port))
	}
	response, err := (&http.Client{Transport: transport, Timeout: time.Second}).Head(manifest.HealthURL)
	if err != nil {
		t.Fatal(err)
	}
	defer response.Body.Close()
	body, err := io.ReadAll(response.Body)
	if err != nil || len(body) != 0 || response.StatusCode != 200 {
		t.Fatalf("HEAD status=%d body=%d err=%v", response.StatusCode, len(body), err)
	}
	receipts, _ := lab.Receipts()
	if len(receipts) != 1 || receipts[0].Response.Scope != "health_check" || receipts[0].Method != http.MethodHead || !strings.HasPrefix(receipts[0].Response.RequestID, "health-") {
		t.Fatalf("health probe contaminated business evidence: %+v", receipts)
	}
}
