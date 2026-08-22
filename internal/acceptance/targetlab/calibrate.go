package targetlab

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"syscall"
	"time"
)

type CalibrationAttempt struct {
	Target             string   `json:"target"`
	RequestID          string   `json:"request_id"`
	Path               string   `json:"path"`
	ExpectedSuccess    bool     `json:"expected_success"`
	Success            bool     `json:"success"`
	ConditionConfirmed bool     `json:"condition_confirmed"`
	Outcome            string   `json:"outcome"`
	ElapsedMS          int64    `json:"elapsed_ms"`
	BodySHA256         string   `json:"body_sha256,omitempty"`
	BodyBytes          int      `json:"body_bytes,omitempty"`
	Body               []byte   `json:"body_bytes_base64,omitempty"`
	HTTPStatus         int      `json:"http_status,omitempty"`
	HTTPContentLength  int64    `json:"http_content_length,omitempty"`
	TransferEncoding   []string `json:"http_transfer_encoding"`
	EOF                bool     `json:"response_eof"`
	TLSVerified        bool     `json:"tls_verified"`
	TLSLeafSHA256      string   `json:"tls_leaf_sha256,omitempty"`
	ConnectionID       string   `json:"connection_id,omitempty"`
}

type CalibrationReport struct {
	RunID    string               `json:"run_id"`
	Scope    string               `json:"scope"`
	Passed   bool                 `json:"passed"`
	Attempts []CalibrationAttempt `json:"attempts"`
}

// Calibrate checks all paths, including the expected failures. Its dedicated
// targets and cal IDs cannot produce business evidence or warm product learning.
func Calibrate(ctx context.Context, lab *Lab) (CalibrationReport, error) {
	m := lab.Manifest()
	report := CalibrationReport{RunID: m.RunID, Scope: "isolated_host_calibration_only", Passed: true}
	for _, target := range m.Targets {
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
			idBytes := make([]byte, 16)
			if _, err := rand.Read(idBytes); err != nil {
				return report, err
			}
			attempt := CalibrationAttempt{Target: target.Name, RequestID: "cal-" + hex.EncodeToString(idBytes), Path: "DIRECT", ExpectedSuccess: target.Condition != "proxy_only"}
			if proxy {
				attempt.Path, attempt.ExpectedSuccess = "CONTROLLED_PROXY", target.Condition != "direct_only"
			}
			connectStatus := 0
			transport.OnProxyConnectResponse = func(_ context.Context, _ *url.URL, _ *http.Request, response *http.Response) error {
				connectStatus = response.StatusCode
				attempt.ConnectionID = response.Header.Get("X-Targetlab-Connection-ID")
				return nil
			}
			client := &http.Client{Transport: transport, Timeout: 5 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return errors.New("calibration redirects forbidden") }}
			request, err := http.NewRequestWithContext(ctx, http.MethodGet, target.URL+"/v1/receipt/"+attempt.RequestID, nil)
			if err != nil {
				return report, err
			}
			start := time.Now()
			response, requestErr := client.Do(request)
			if requestErr != nil {
				attempt.Outcome = "transport_failed_unconfirmed"
				if !proxy && errors.Is(requestErr, syscall.ECONNREFUSED) {
					attempt.Outcome = "tcp_refused"
				}
				if proxy && connectStatus == http.StatusBadGateway {
					attempt.Outcome = "proxy_denied_before_connect"
				}
				attempt.ConditionConfirmed = !attempt.ExpectedSuccess && (attempt.Outcome == "tcp_refused" && !proxy || attempt.Outcome == "proxy_denied_before_connect" && proxy)
				if proxy && attempt.ConditionConfirmed {
					_, proxies := lab.Receipts()
					matched := 0
					authority, _ := url.Parse(target.URL)
					for _, receipt := range proxies {
						if receipt.ConnectionID == attempt.ConnectionID && receipt.Authority == authority.Host && receipt.Scope == "calibration" && receipt.Outcome == "denied_before_connect" {
							matched++
						}
					}
					attempt.ConditionConfirmed = matched == 1
				}
			} else {
				body, readErr := io.ReadAll(io.LimitReader(response.Body, 64*1024+1))
				var extra [1]byte
				_, eofErr := response.Body.Read(extra[:])
				closeErr := response.Body.Close()
				attempt.Body = append([]byte(nil), body...)
				attempt.BodySHA256, attempt.BodyBytes = hash(body), len(body)
				attempt.HTTPStatus, attempt.HTTPContentLength = response.StatusCode, response.ContentLength
				attempt.TransferEncoding = append([]string(nil), response.TransferEncoding...)
				attempt.EOF = eofErr == io.EOF
				if response.TLS != nil && len(response.TLS.PeerCertificates) != 0 {
					attempt.TLSVerified = len(response.TLS.VerifiedChains) != 0 && response.TLS.ServerName == request.URL.Hostname()
					attempt.TLSLeafSHA256 = hash(response.TLS.PeerCertificates[0].Raw)
				}
				attempt.Outcome = "response_contract_failed"
				var result Response
				if readErr == nil && closeErr == nil && attempt.EOF && attempt.TLSVerified && len(response.TransferEncoding) == 0 && len(body) <= 64*1024 && response.StatusCode == 200 && response.ContentLength == int64(len(body)) && json.Unmarshal(body, &result) == nil && validateResponse(m, target, attempt, result) && (!proxy || attempt.ConnectionID == result.ConnectionID) {
					attempt.Success = true
					attempt.BodySHA256, attempt.BodyBytes, attempt.ConnectionID = hash(body), len(body), result.ConnectionID
					attempt.Outcome = "complete_https_response"
					attempt.ConditionConfirmed = attempt.ExpectedSuccess && correlate(lab, attempt, result)
				}
			}
			attempt.ElapsedMS = time.Since(start).Milliseconds()
			transport.CloseIdleConnections()
			report.Attempts = append(report.Attempts, attempt)
			report.Passed = report.Passed && attempt.ConditionConfirmed
		}
	}
	if len(report.Attempts) != 10 {
		return report, fmt.Errorf("incomplete calibration matrix")
	}
	return report, nil
}

func validateResponse(m Manifest, target Target, attempt CalibrationAttempt, response Response) bool {
	expectedPayload := strings.Repeat("netpilot-targetlab-v1:"+m.RunID+":"+target.Name+":"+attempt.RequestID+"\n", 64)
	return response.RunID == m.RunID && response.RequestID == attempt.RequestID && response.Target == target.Name && response.Scope == "calibration" && response.Egress == attempt.Path && response.Payload == expectedPayload && response.PayloadSHA256 == hash([]byte(expectedPayload)) && response.ObservedPeer != "" && response.ObservedLocal != "" && (attempt.Path != "DIRECT" || response.ConnectionID == "")
}

func correlate(lab *Lab, attempt CalibrationAttempt, response Response) bool {
	receipts, proxies := lab.Receipts()
	matched := 0
	for _, receipt := range receipts {
		if receipt.Response.RequestID == attempt.RequestID && receipt.Response == response && receipt.BodySHA256 == attempt.BodySHA256 && receipt.BodyBytes == attempt.BodyBytes {
			matched++
		}
	}
	if matched != 1 {
		return false
	}
	if response.Egress == "DIRECT" {
		return response.ConnectionID == ""
	}
	for _, receipt := range proxies {
		if receipt.ConnectionID == response.ConnectionID && receipt.Outcome == "connected" && receipt.OutboundLocal == response.ObservedPeer && receipt.OutboundRemote == response.ObservedLocal && receipt.Scope == "calibration" {
			return true
		}
	}
	return false
}
