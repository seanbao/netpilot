package targetlab

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"io"
	"net"
	"net/http"
	"net/url"
	"time"
)

type DownloadAttempt struct {
	Target              string `json:"target"`
	RequestID           string `json:"request_id"`
	Path                string `json:"path"`
	ExpectedSuccess     bool   `json:"expected_success"`
	TLSIdentityVerified bool   `json:"tls_identity_verified"`
	HTTPStatus          int    `json:"http_status"`
	DeclaredBodyBytes   int64  `json:"declared_body_bytes"`
	ReadBodyBytes       int    `json:"read_body_bytes"`
	ReadBodySHA256      string `json:"read_body_sha256"`
	BodyComplete        bool   `json:"body_complete"`
	ConnectionID        string `json:"connection_id,omitempty"`
	Outcome             string `json:"outcome"`
	ElapsedMS           int64  `json:"elapsed_ms"`
	ConditionConfirmed  bool   `json:"condition_confirmed"`
}

type DownloadCalibrationReport struct {
	RunID            string            `json:"run_id"`
	Scope            string            `json:"scope"`
	Status           string            `json:"status"`
	Passed           bool              `json:"passed"`
	Attempts         []DownloadAttempt `json:"attempts"`
	DeviceValidation string            `json:"device_validation"`
}

// CalibrateDownloads is an explicit host path selection, never a NetPilot
// routing result. It reads the complete 1 MiB body on healthy paths and checks
// a TLS-verified HTTP 200 followed by a real read deadline after 64 KiB on the
// faulty path. The independent same-address control must complete both paths.
func CalibrateDownloads(ctx context.Context, lab *Lab) (DownloadCalibrationReport, error) {
	m := lab.Manifest()
	report := DownloadCalibrationReport{RunID: m.RunID, Scope: "isolated_host_download_calibration_only", Status: "not_run", DeviceValidation: "not_run"}
	if len(m.DownloadTargets) == 0 {
		return report, nil
	}
	report.Status, report.Passed = "completed", true
	for _, target := range m.DownloadTargets {
		if target.Scope != "calibration" {
			continue
		}
		for _, proxy := range []bool{false, true} {
			if err := ctx.Err(); err != nil {
				return report, err
			}
			transport, err := NewCalibrationTransport(m, proxy)
			if err != nil {
				return report, err
			}
			id := make([]byte, 16)
			if _, err := rand.Read(id); err != nil {
				transport.CloseIdleConnections()
				return report, err
			}
			a := DownloadAttempt{Target: target.Name, RequestID: "cal-" + hex.EncodeToString(id), Path: "DIRECT", ExpectedSuccess: true}
			if proxy {
				a.Path, a.ExpectedSuccess = "CONTROLLED_PROXY", target.Condition != "proxy_stalls_body"
			}
			transport.OnProxyConnectResponse = func(_ context.Context, _ *url.URL, _ *http.Request, response *http.Response) error {
				a.ConnectionID = response.Header.Get("X-Targetlab-Connection-ID")
				return nil
			}
			client := &http.Client{Transport: transport, Timeout: time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return errors.New("download redirects forbidden") }}
			request, err := http.NewRequestWithContext(ctx, http.MethodGet, target.URL+"/v1/download/"+a.RequestID, nil)
			if err != nil {
				transport.CloseIdleConnections()
				return report, err
			}
			request.Header.Set("Accept-Encoding", "identity")
			start := time.Now()
			response, requestErr := client.Do(request)
			a.Outcome = "transport_failed_unconfirmed"
			if requestErr == nil {
				a.TLSIdentityVerified = response.TLS != nil && len(response.TLS.VerifiedChains) > 0
				a.HTTPStatus, a.DeclaredBodyBytes = response.StatusCode, response.ContentLength
				body, readErr := io.ReadAll(io.LimitReader(response.Body, DownloadBodyBytes+1))
				_ = response.Body.Close()
				a.ReadBodyBytes, a.ReadBodySHA256 = len(body), hash(body)
				a.BodyComplete = readErr == nil && len(body) == target.BodyBytes && a.ReadBodySHA256 == target.BodySHA256
				var timeout net.Error
				a.Outcome = "body_contract_failed"
				if a.BodyComplete {
					a.Outcome = "complete_https_download"
				} else if errors.As(readErr, &timeout) && timeout.Timeout() && len(body) == DownloadStallAfterBytes &&
					a.ReadBodySHA256 == hash(downloadBody(m.RunID, target.Name)[:DownloadStallAfterBytes]) {
					a.Outcome = "partial_body_read_timeout"
				}
				if !a.TLSIdentityVerified || a.HTTPStatus != http.StatusOK || response.ContentLength != int64(target.BodyBytes) ||
					response.Header.Get("Content-Type") != "application/octet-stream" || response.Header.Get("Content-Encoding") != "" || len(response.TransferEncoding) != 0 ||
					response.Header.Get("X-Targetlab-Run-ID") != m.RunID || response.Header.Get("X-Targetlab-Request-ID") != a.RequestID ||
					response.Header.Get("X-Targetlab-Egress") != a.Path || response.Header.Get("X-Targetlab-Connection-ID") != a.ConnectionID {
					a.Outcome = "response_identity_failed"
				}
			}
			a.ElapsedMS = time.Since(start).Milliseconds()
			transport.CloseIdleConnections()
			// A server receipt is completed by its handler after the client closes;
			// wait only for that exact request, bounded by the fault's own deadline.
			waitCtx, cancel := context.WithTimeout(ctx, DownloadStallDuration+time.Second)
			a.ConditionConfirmed = awaitDownloadReceipt(waitCtx, lab, m, target, a)
			cancel()
			report.Attempts = append(report.Attempts, a)
			report.Passed = report.Passed && a.ConditionConfirmed
		}
	}
	if len(report.Attempts) != 4 {
		return report, errors.New("incomplete controlled download matrix")
	}
	return report, ctx.Err()
}

func awaitDownloadReceipt(ctx context.Context, lab *Lab, m Manifest, target DownloadTarget, a DownloadAttempt) bool {
	ticker := time.NewTicker(5 * time.Millisecond)
	defer ticker.Stop()
	for {
		var matches []DownloadReceipt
		for _, r := range lab.DownloadReceipts() {
			if r.RunID == m.RunID && r.RequestID == a.RequestID {
				matches = append(matches, r)
			}
		}
		if len(matches) > 1 {
			return false
		}
		if len(matches) == 1 && matches[0].Outcome != "in_progress" {
			_, proxies := lab.Receipts()
			return correlateDownload(m, target, a, matches[0], proxies)
		}
		select {
		case <-ctx.Done():
			return false
		case <-ticker.C:
		}
	}
}

func correlateDownload(m Manifest, target DownloadTarget, a DownloadAttempt, r DownloadReceipt, proxies []ProxyReceipt) bool {
	u, err := url.Parse(target.URL)
	if err != nil || r.RunID != m.RunID || r.RequestID != a.RequestID || r.Target != target.Name || r.Scope != "calibration" ||
		r.Authority != u.Host || r.Method != http.MethodGet || r.Egress != a.Path || r.ConnectionID != a.ConnectionID ||
		r.DeclaredBodyBytes != target.BodyBytes || r.DeclaredBodySHA256 != target.BodySHA256 || r.WrittenBodyBytes != a.ReadBodyBytes ||
		r.WrittenBodySHA256 != a.ReadBodySHA256 || r.ObservedPeer == "" || r.ObservedLocal == "" ||
		r.StartedAt.IsZero() || r.FinishedAt.Before(r.StartedAt) || !a.TLSIdentityVerified || a.HTTPStatus != 200 || a.DeclaredBodyBytes != int64(target.BodyBytes) {
		return false
	}
	if a.ExpectedSuccess {
		if !a.BodyComplete || a.Outcome != "complete_https_download" || r.Outcome != "complete_body_written" || !r.StallStartedAt.IsZero() ||
			a.ReadBodyBytes != target.BodyBytes || a.ReadBodySHA256 != target.BodySHA256 {
			return false
		}
	} else if a.Path != "CONTROLLED_PROXY" || target.Condition != "proxy_stalls_body" || a.BodyComplete || a.Outcome != "partial_body_read_timeout" ||
		a.ReadBodyBytes != DownloadStallAfterBytes || a.ReadBodySHA256 != hash(downloadBody(m.RunID, target.Name)[:DownloadStallAfterBytes]) ||
		(r.Outcome != "controlled_stall_client_closed" && r.Outcome != "controlled_stall_deadline") || r.StallStartedAt.Before(r.StartedAt) || r.FinishedAt.Before(r.StallStartedAt) {
		return false
	}
	if a.Path == "DIRECT" {
		return r.ConnectionID == ""
	}
	matched := 0
	for _, p := range proxies {
		if p.ConnectionID == r.ConnectionID && p.Scope == r.Scope && p.Authority == r.Authority && p.Outcome == "connected" &&
			p.OutboundLocal == r.ObservedPeer && p.OutboundRemote == r.ObservedLocal {
			matched++
		}
	}
	return matched == 1
}
