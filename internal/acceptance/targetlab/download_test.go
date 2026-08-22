//go:build linux

package targetlab

import (
	"context"
	"io"
	"net"
	"net/http"
	"net/url"
	"strings"
	"testing"
	"time"
)

func startDownloadLab(t *testing.T) *Lab {
	t.Helper()
	lab, err := Start(Config{EnableDownloads: true})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = lab.Close() })
	return lab
}

func TestDownloadsSeparatePartialBodyStallFromHealthySharedAddress(t *testing.T) {
	lab := startDownloadLab(t)
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	entry, err := Calibrate(ctx, lab)
	if err != nil || !entry.Passed {
		t.Fatalf("normal entry/health endpoints: %+v %v", entry, err)
	}
	report, err := CalibrateDownloads(ctx, lab)
	if err != nil || !report.Passed || len(report.Attempts) != 4 {
		t.Fatalf("downloads: %+v %v", report, err)
	}
	full, partial := 0, 0
	for _, a := range report.Attempts {
		if !a.ConditionConfirmed || !a.TLSIdentityVerified || a.HTTPStatus != 200 || a.DeclaredBodyBytes != DownloadBodyBytes {
			t.Fatalf("missing post-TLS evidence: %+v", a)
		}
		if a.BodyComplete {
			full++
			if a.ReadBodyBytes != DownloadBodyBytes {
				t.Fatal("first byte counted as full download")
			}
		} else {
			partial++
			if a.Target != "download" || a.Path != "CONTROLLED_PROXY" || a.ReadBodyBytes != DownloadStallAfterBytes || a.Outcome != "partial_body_read_timeout" {
				t.Fatalf("wrong injected fault: %+v", a)
			}
		}
	}
	if full != 3 || partial != 1 || report.DeviceValidation != "not_run" {
		t.Fatalf("matrix classification: %+v", report)
	}
	for _, scope := range []string{"business", "calibration"} {
		var targets []DownloadTarget
		for _, target := range lab.Manifest().DownloadTargets {
			if target.Scope == scope {
				targets = append(targets, target)
			}
		}
		a, _ := url.Parse(targets[0].URL)
		b, _ := url.Parse(targets[1].URL)
		if a.Hostname() == b.Hostname() || a.Port() != b.Port() {
			t.Fatal("negative control is not a different domain on the same IP/port")
		}
	}
	for _, r := range lab.DownloadReceipts() {
		if r.Scope != "calibration" || !strings.HasPrefix(r.RequestID, "cal-") {
			t.Fatal("host calibration contaminated business endpoints")
		}
	}
	// A server/client pair must not validate after losing identity, completeness,
	// the actual proxy socket join, or the boundary between partial and complete.
	for _, a := range report.Attempts {
		var target DownloadTarget
		var receipt DownloadReceipt
		for _, v := range lab.Manifest().DownloadTargets {
			if v.Scope == "calibration" && v.Name == a.Target {
				target = v
			}
		}
		for _, v := range lab.DownloadReceipts() {
			if v.RequestID == a.RequestID {
				receipt = v
			}
		}
		_, proxies := lab.Receipts()
		for _, mutate := range []func(*DownloadReceipt){
			func(r *DownloadReceipt) { r.RunID = "wrong" },
			func(r *DownloadReceipt) { r.Scope = "business" },
			func(r *DownloadReceipt) { r.Authority = "another.example:443" },
			func(r *DownloadReceipt) { r.RequestID = "another" },
			func(r *DownloadReceipt) { r.WrittenBodyBytes-- },
			func(r *DownloadReceipt) { r.WrittenBodySHA256 = strings.Repeat("0", 64) },
			func(r *DownloadReceipt) { r.Outcome = "in_progress" },
		} {
			forged := receipt
			mutate(&forged)
			if correlateDownload(lab.Manifest(), target, a, forged, proxies) {
				t.Fatalf("forged receipt accepted: %+v", forged)
			}
		}
		if a.Path == "CONTROLLED_PROXY" && correlateDownload(lab.Manifest(), target, a, receipt, nil) {
			t.Fatal("missing proxy source socket join accepted")
		}
		forged := a
		forged.BodyComplete = !a.BodyComplete
		if correlateDownload(lab.Manifest(), target, forged, receipt, proxies) {
			t.Fatal("partial and complete confused")
		}
	}
}

func TestDownloadCalibrationCannotEnterBusinessOrReceiptEndpoints(t *testing.T) {
	lab := startDownloadLab(t)
	for _, proxy := range []bool{false, true} {
		transport, err := NewCalibrationTransport(lab.Manifest(), proxy)
		if err != nil {
			t.Fatal(err)
		}
		defer transport.CloseIdleConnections()
		client := &http.Client{Transport: transport, Timeout: time.Second}
		for _, target := range lab.Manifest().DownloadTargets {
			paths := []string{"/v1/download/req-" + strings.Repeat("a", 32), "/v1/receipt/cal-" + strings.Repeat("a", 32),
				"/v1/download/cal-" + strings.Repeat("a", 32) + "?token=secret", "/v1/download/cal-invalid"}
			if target.Scope == "business" {
				paths = append(paths, "/v1/download/cal-"+strings.Repeat("a", 32))
			}
			for _, path := range paths {
				if response, err := client.Get(target.URL + path); err == nil {
					response.Body.Close()
					t.Fatalf("calibration scope escaped: %s", target.URL+path)
				}
			}
		}
	}
	if len(lab.DownloadReceipts()) != 0 {
		t.Fatal("denied host request reached download source")
	}
}

func TestDownloadCannotForgeEgressAndKeepsTLSHostnameValidation(t *testing.T) {
	lab := startDownloadLab(t)
	var target DownloadTarget
	for _, t := range lab.Manifest().DownloadTargets {
		if t.Scope == "calibration" && t.Name == "download" {
			target = t
		}
	}
	transport, _ := NewCalibrationTransport(lab.Manifest(), false)
	defer transport.CloseIdleConnections()
	request, _ := http.NewRequest(http.MethodGet, target.URL+"/v1/download/cal-"+strings.Repeat("b", 32), nil)
	request.Header.Set("X-Targetlab-Egress", "CONTROLLED_PROXY")
	request.Header.Set("X-Targetlab-Connection-ID", "forged")
	response, err := (&http.Client{Transport: transport, Timeout: time.Second}).Do(request)
	if err != nil {
		t.Fatal(err)
	}
	body, err := io.ReadAll(response.Body)
	response.Body.Close()
	if err != nil || len(body) != DownloadBodyBytes || hash(body) != target.BodySHA256 ||
		response.Header.Get("X-Targetlab-Egress") != "DIRECT" || response.Header.Get("X-Targetlab-Connection-ID") != "" {
		t.Fatal("client header selected or mislabeled path")
	}
	transport.TLSClientConfig.ServerName = "wrong.targetlab.test"
	if response, err := (&http.Client{Transport: transport, Timeout: time.Second}).Get(target.URL + "/v1/download/cal-" + strings.Repeat("c", 32)); err == nil {
		response.Body.Close()
		t.Fatal("download accepted wrong TLS hostname")
	}
}

func TestDownloadProxyRejectsSharedAddressHostRebinding(t *testing.T) {
	lab := startDownloadLab(t)
	var fault, control DownloadTarget
	for _, target := range lab.Manifest().DownloadTargets {
		if target.Scope != "calibration" {
			continue
		}
		if target.Name == "download" {
			fault = target
		} else {
			control = target
		}
	}
	transport, _ := NewCalibrationTransport(lab.Manifest(), true)
	defer transport.CloseIdleConnections()
	request, _ := http.NewRequest(http.MethodGet, control.URL+"/v1/download/cal-"+strings.Repeat("d", 32), nil)
	u, _ := url.Parse(fault.URL)
	request.Host = u.Host
	response, err := (&http.Client{Transport: transport, Timeout: time.Second}).Do(request)
	if err != nil {
		t.Fatal(err)
	}
	response.Body.Close()
	if response.StatusCode != http.StatusForbidden || len(lab.DownloadReceipts()) != 0 {
		t.Fatal("CONNECT authority rebound through shared server")
	}
}

func TestDownloadCloseDrainsStalledReceiptAndReleasesResources(t *testing.T) {
	lab := startDownloadLab(t)
	var target DownloadTarget
	for _, v := range lab.Manifest().DownloadTargets {
		if v.Scope == "calibration" && v.Name == "download" {
			target = v
		}
	}
	transport, _ := NewCalibrationTransport(lab.Manifest(), true)
	defer transport.CloseIdleConnections()
	response, err := (&http.Client{Transport: transport, Timeout: 5 * time.Second}).Get(target.URL + "/v1/download/cal-" + strings.Repeat("e", 32))
	if err != nil {
		t.Fatal(err)
	}
	defer response.Body.Close()
	if _, err := io.CopyN(io.Discard, response.Body, DownloadStallAfterBytes); err != nil {
		t.Fatal(err)
	}
	if err := lab.Close(); err != nil {
		t.Fatal(err)
	}
	receipts := lab.DownloadReceipts()
	if len(receipts) != 1 || receipts[0].Outcome != "controlled_stall_client_closed" || receipts[0].FinishedAt.IsZero() {
		t.Fatalf("close returned before stalled handler receipt: %+v", receipts)
	}
	for _, target := range lab.Manifest().DownloadTargets {
		u, _ := url.Parse(target.URL)
		listener, err := net.Listen("tcp4", net.JoinHostPort("127.0.0.1", u.Port()))
		if err != nil {
			t.Fatal(err)
		}
		listener.Close()
	}
}

func TestDownloadDisabledDoesNotCreateEvidence(t *testing.T) {
	lab := startTestLab(t)
	report, err := CalibrateDownloads(context.Background(), lab)
	if err != nil || report.Status != "not_run" || report.Passed || len(report.Attempts) != 0 || len(lab.Manifest().DownloadTargets) != 0 {
		t.Fatalf("disabled download calibration: %+v %v", report, err)
	}
}
