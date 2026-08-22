package targetlab

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"net"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"
)

const (
	DownloadBodyBytes       = 1024 * 1024
	DownloadChunkBytes      = 32 * 1024
	DownloadStallAfterBytes = 64 * 1024
	DownloadStallDuration   = 3 * time.Second
)

// DownloadTarget shares the normal targetlab DNS, TLS identity checks and
// source-socket ownership. Its control has a different hostname on the same
// address AND port. Calibration and business still use separate endpoints.
type DownloadTarget struct {
	Target
	BodyBytes          int    `json:"body_bytes"`
	BodySHA256         string `json:"body_sha256"`
	ChunkBytes         int    `json:"chunk_bytes"`
	StallAfterBytes    int    `json:"stall_after_bytes"`
	MaxStallMS         int64  `json:"max_stall_ms"`
	Scenario           string `json:"scenario,omitempty"`
	DirectChunkDelayUS int64  `json:"direct_chunk_delay_us,omitempty"`
	ProxyChunkDelayUS  int64  `json:"proxy_chunk_delay_us,omitempty"`
	HeldPathPrefix     string `json:"held_path_prefix,omitempty"`
	HeldBodyBytes      int    `json:"held_body_bytes,omitempty"`
	HeldBodySHA256     string `json:"held_body_sha256,omitempty"`
	HeldMaxWaitMS      int64  `json:"held_max_wait_ms,omitempty"`
}

// A successful Write only proves that the server accepted bytes for sending.
// Client completion requires an independent full-body length/hash/EOF result.
// Headers sent by a client never determine egress, ownership or the fault.
type DownloadReceipt struct {
	RunID              string                          `json:"run_id"`
	RequestID          string                          `json:"request_id"`
	Target             string                          `json:"target"`
	Scope              string                          `json:"scope"`
	Authority          string                          `json:"authority"`
	Method             string                          `json:"method"`
	Egress             string                          `json:"egress"`
	ConnectionID       string                          `json:"connection_id,omitempty"`
	ObservedPeer       string                          `json:"observed_peer"`
	ObservedLocal      string                          `json:"observed_local"`
	DeclaredBodyBytes  int                             `json:"declared_body_bytes"`
	DeclaredBodySHA256 string                          `json:"declared_body_sha256"`
	WrittenBodyBytes   int                             `json:"written_body_bytes"`
	WrittenBodySHA256  string                          `json:"written_body_sha256"`
	Outcome            string                          `json:"outcome"`
	StartedAt          time.Time                       `json:"started_at"`
	StallStartedAt     time.Time                       `json:"stall_started_at,omitempty"`
	FinishedAt         time.Time                       `json:"finished_at"`
	Scenario           string                          `json:"scenario,omitempty"`
	ChunkBytes         int                             `json:"chunk_bytes,omitempty"`
	ChunkDelayUS       int64                           `json:"chunk_delay_us,omitempty"`
	PacingPauseCount   int                             `json:"pacing_pause_count,omitempty"`
	PacingPauseNS      int64                           `json:"pacing_pause_ns,omitempty"`
	SourceElapsedNS    int64                           `json:"source_elapsed_ns,omitempty"`
	Held               bool                            `json:"held,omitempty"`
	HeldReleaseState   string                          `json:"held_release_state,omitempty"`
	HeldBodyFlushes    []PhysicalDownloadHeldBodyFlush `json:"held_body_flushes,omitempty"`
}

type downloadDestination struct {
	target DownloadTarget
	body   []byte // frozen before any listener is served
}

func downloadBody(run, name string) []byte {
	seed := []byte("netpilot-controlled-download-v1:" + run + ":" + name + "\n")
	return bytes.Repeat(seed, (DownloadBodyBytes+len(seed)-1)/len(seed))[:DownloadBodyBytes]
}

func (l *Lab) addDownloadTarget(target Target) {
	if l.physicalDownloadScenario != "" {
		d := physicalDownloadDestination(target, l.physicalDownloadScenario)
		u, _ := url.Parse(target.URL)
		l.downloads[u.Host] = d
		l.manifest.DownloadTargets = append(l.manifest.DownloadTargets, d.target)
		return
	}
	body := downloadBody(l.manifest.RunID, target.Name)
	t := DownloadTarget{Target: target, BodyBytes: len(body), BodySHA256: hash(body), ChunkBytes: DownloadChunkBytes}
	if target.Condition == "proxy_stalls_body" {
		t.StallAfterBytes, t.MaxStallMS = DownloadStallAfterBytes, DownloadStallDuration.Milliseconds()
	}
	u, _ := url.Parse(target.URL)
	l.downloads[u.Host] = downloadDestination{target: t, body: body}
	l.manifest.DownloadTargets = append(l.manifest.DownloadTargets, t)
}

func (l *Lab) DownloadReceipts() []DownloadReceipt {
	l.mu.Lock()
	defer l.mu.Unlock()
	receipts := append([]DownloadReceipt(nil), l.downloadReceipts...)
	for i := range receipts {
		receipts[i].HeldBodyFlushes = append([]PhysicalDownloadHeldBodyFlush(nil), receipts[i].HeldBodyFlushes...)
	}
	return receipts
}

func (l *Lab) respondDownload(w http.ResponseWriter, r *http.Request, scope string, private bool) {
	d := l.downloads[r.Host]
	physical := d.target.Scenario != ""
	held := physical && scope == "business" && d.target.Name == "download" && strings.HasPrefix(r.URL.Path, physicalDownloadHeldPrefix)
	prefix := "/v1/download/"
	if held {
		prefix = physicalDownloadHeldPrefix
	}
	id := strings.TrimPrefix(r.URL.Path, prefix)
	privateAllowed := physical && d.target.Condition == "proxy_only"
	if private != privateAllowed || d.target.Scope != scope || r.Method != http.MethodGet || r.URL.RawQuery != "" ||
		r.URL.Path != prefix+id || !requestID.MatchString(id) || (scope == "calibration") != strings.HasPrefix(id, "cal-") ||
		r.Header.Get("Range") != "" || r.ContentLength != 0 || len(r.TransferEncoding) != 0 {
		http.Error(w, "download request rejected", http.StatusBadRequest)
		return
	}
	local, _ := r.Context().Value(http.LocalAddrContextKey).(net.Addr)
	if local == nil {
		http.Error(w, "source socket identity unavailable", http.StatusServiceUnavailable)
		return
	}
	l.mu.Lock()
	owner, proxied := l.proxyOwners[r.RemoteAddr]
	if private && !proxied || proxied && owner.authority != r.Host {
		l.mu.Unlock()
		http.Error(w, "proxy ownership differs", http.StatusForbidden)
		return
	}
	if l.closed || len(l.downloadReceipts) >= maxReceipts {
		l.mu.Unlock()
		http.Error(w, "download receipt capacity exhausted", http.StatusServiceUnavailable)
		return
	}
	body := d.body
	var heldRelease chan struct{}
	if held {
		var admitted bool
		heldRelease, admitted = l.beginPhysicalDownloadHeldLocked(id)
		if !admitted {
			l.mu.Unlock()
			http.Error(w, "original held request already admitted", http.StatusConflict)
			return
		}
		body = physicalDownloadHeldBody()
	}
	sourceStarted := time.Now()
	receipt := DownloadReceipt{RunID: l.manifest.RunID, RequestID: id, Target: d.target.Name, Scope: scope, Authority: r.Host,
		Method: r.Method, Egress: "DIRECT", ConnectionID: owner.id, ObservedPeer: r.RemoteAddr, ObservedLocal: local.String(),
		DeclaredBodyBytes: len(body), DeclaredBodySHA256: hash(body), Outcome: "in_progress", StartedAt: sourceStarted.UTC()}
	if physical {
		l.physicalDownloadActive++
		receipt.Scenario, receipt.ChunkBytes, receipt.ChunkDelayUS = d.target.Scenario, d.target.ChunkBytes, d.target.DirectChunkDelayUS
		if proxied {
			receipt.ChunkDelayUS = d.target.ProxyChunkDelayUS
		}
		receipt.Held = held
		if held {
			receipt.HeldReleaseState = l.physicalHeldState
		}
	}
	if proxied {
		receipt.Egress = "CONTROLLED_PROXY"
	}
	index := len(l.downloadReceipts)
	l.downloadReceipts = append(l.downloadReceipts, receipt)
	l.wg.Add(1)
	l.mu.Unlock()
	digest := sha256.New()
	defer func() {
		defer l.wg.Done()
		receipt.FinishedAt = time.Now().UTC()
		receipt.WrittenBodySHA256 = hex.EncodeToString(digest.Sum(nil))
		l.mu.Lock()
		l.downloadReceipts[index] = receipt
		if physical {
			l.physicalDownloadActive--
			receipt.SourceElapsedNS = time.Since(sourceStarted).Nanoseconds()
			if held {
				l.physicalHeldState = "finished"
			}
			l.downloadReceipts[index] = receipt
		}
		l.mu.Unlock()
	}()
	w.Header().Set("Content-Type", "application/octet-stream")
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("Content-Length", strconv.Itoa(len(body)))
	w.Header().Set("X-Targetlab-Run-ID", receipt.RunID)
	w.Header().Set("X-Targetlab-Request-ID", id)
	w.Header().Set("X-Targetlab-Egress", receipt.Egress)
	w.Header().Set("X-Targetlab-Connection-ID", receipt.ConnectionID)
	w.WriteHeader(http.StatusOK)
	if held && d.target.Scenario == PhysicalDownloadEarlyProgressBudget {
		l.writePhysicalDownloadEarlyProgress(w, r, body, heldRelease, sourceStarted, index, &receipt, digest)
		return
	}
	controller := http.NewResponseController(w)
	limit := len(body)
	stalled := proxied && d.target.Condition == "proxy_stalls_body"
	if stalled {
		limit = DownloadStallAfterBytes
	}
	for offset := 0; offset < limit; {
		if held && offset == 1 {
			timer := time.NewTimer(physicalDownloadHeldMaxWait)
			select {
			case <-heldRelease:
				receipt.HeldReleaseState = "released"
			case <-r.Context().Done():
				timer.Stop()
				receipt.HeldReleaseState = "client_closed"
				receipt.Outcome = "held_client_closed"
				return
			case <-timer.C:
				receipt.HeldReleaseState = "deadline"
				receipt.Outcome = "held_deadline"
				return
			}
			timer.Stop()
		} else if physical && !held && offset > 0 {
			pause := time.Now()
			timer := time.NewTimer(time.Duration(receipt.ChunkDelayUS) * time.Microsecond)
			select {
			case <-timer.C:
			case <-r.Context().Done():
				timer.Stop()
				receipt.Outcome = "pacing_client_closed"
				return
			}
			receipt.PacingPauseCount++
			receipt.PacingPauseNS += time.Since(pause).Nanoseconds()
		}
		chunkBytes := d.target.ChunkBytes
		if held && offset == 0 {
			chunkBytes = 1
		}
		chunk := body[offset:min(offset+chunkBytes, limit)]
		n, err := w.Write(chunk)
		_, _ = digest.Write(chunk[:n])
		receipt.WrittenBodyBytes += n
		if err != nil || n != len(chunk) {
			receipt.Outcome = "body_write_failed"
			return
		}
		offset += n
		if controller.Flush() != nil {
			receipt.Outcome = "body_flush_failed"
			return
		}
	}
	if !stalled {
		receipt.Outcome = "complete_body_written"
		return
	}
	// The path fault begins only after verified TLS, HTTP 200 and 64 KiB of
	// actual body. Do not send the rest, replay the request or change its exit.
	receipt.StallStartedAt = time.Now().UTC()
	timer := time.NewTimer(DownloadStallDuration)
	defer timer.Stop()
	select {
	case <-r.Context().Done():
		receipt.Outcome = "controlled_stall_client_closed"
	case <-timer.C:
		receipt.Outcome = "controlled_stall_deadline"
	}
}
