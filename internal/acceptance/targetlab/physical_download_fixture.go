package targetlab

import (
	"bytes"
	"errors"
	"io"
	"net/http"
	"strings"
	"time"
)

// This opt-in scene reuses the Linux E4e resources and real source pacing. It
// supplies no product authorization, selection, synthetic throughput or retry.
const (
	PhysicalDownloadProxySlowDirectFast = "proxy_slow_direct_fast_v1"
	PhysicalDownloadDirectSlowProxyFast = "direct_slow_proxy_fast_v1"
	PhysicalDownloadOriginLimited       = "origin_limited_v1"
	PhysicalDownloadEarlyProgressBudget = "early_progress_budget_v1"
)

// PhysicalDownloadScenarioSupported admits only the frozen physical scenes.
// The omitted legacy scene is handled by the caller, never arbitrary pacing.
func PhysicalDownloadScenarioSupported(scene string) bool {
	_, _, _, ok := physicalDownloadScene(scene)
	return ok
}

func physicalDownloadScene(scene string) (condition string, directUS, proxyUS int64, supported bool) {
	switch scene {
	case PhysicalDownloadProxySlowDirectFast:
		return "proxy_slow_direct_fast", 62500, 125000, true
	case PhysicalDownloadDirectSlowProxyFast:
		return "direct_slow_proxy_fast", 125000, 62500, true
	case PhysicalDownloadOriginLimited:
		return "origin_limited", 125000, 125000, true
	case PhysicalDownloadEarlyProgressBudget:
		return "early_progress_budget", 62500, 125000, true
	}
	return "", 0, 0, false
}

const physicalDownloadHeldMaxWait = 90 * time.Second
const physicalDownloadHeldPrefix = "/v1/download-held/"
const physicalDownloadHeldDripInterval = 4 * time.Second
const physicalDownloadHeldDripCount = 3

// PhysicalDownloadHeldBodyFlush records only a successful body Write+Flush on
// the original TLS response. These are source I/O facts, not Native windows.
type PhysicalDownloadHeldBodyFlush struct {
	WrittenBodyBytes int       `json:"written_body_bytes"`
	SourceElapsedNS  int64     `json:"source_elapsed_ns"`
	FlushedAt        time.Time `json:"flushed_at"`
}

func physicalDownloadHosts(spec PhysicalPairSpec) []string {
	if spec.DownloadScenario == "" {
		return nil
	}
	var hosts []string
	for _, scope := range []string{"business", "calibration"} {
		for _, name := range []string{"download", "download-proxy-only"} {
			hosts = append(hosts, name+"."+scope+"."+spec.PairID+".targetlab.test")
		}
	}
	return hosts
}

func physicalDownloadHeldBody() []byte { return []byte("held original connection content") }

func physicalDownloadDestination(target Target, scene string) downloadDestination {
	_, directUS, proxyUS, supported := physicalDownloadScene(scene)
	if !supported {
		panic("unvalidated physical download scenario")
	}
	body := bytes.Repeat([]byte("actual measured download content\n"), 32768)
	t := DownloadTarget{Target: target, BodyBytes: len(body), BodySHA256: hash(body), ChunkBytes: 16384,
		Scenario: scene, DirectChunkDelayUS: directUS, ProxyChunkDelayUS: proxyUS}
	if target.Name == "download-proxy-only" {
		body = []byte("proxy-only target content")
		t.BodyBytes, t.BodySHA256 = len(body), hash(body)
	} else if target.Scope == "business" {
		held := physicalDownloadHeldBody()
		t.HeldPathPrefix, t.HeldBodyBytes, t.HeldBodySHA256, t.HeldMaxWaitMS = physicalDownloadHeldPrefix, len(held), hash(held), physicalDownloadHeldMaxWait.Milliseconds()
	}
	return downloadDestination{target: t, body: body}
}

// The caller holds l.mu. Only one original business request may be held in a
// scene. Its request ID and socket are retained; release never makes a request.
func (l *Lab) beginPhysicalDownloadHeldLocked(id string) (chan struct{}, bool) {
	if l.physicalHeldID != "" {
		return nil, false
	}
	l.physicalHeldID, l.physicalHeldState = id, "waiting"
	if l.physicalDownloadScenario == PhysicalDownloadEarlyProgressBudget {
		l.physicalHeldState = "dripping"
	}
	l.physicalHeldRelease = make(chan struct{})
	return l.physicalHeldRelease, true
}

// ReleasePhysicalDownloadHeld is fixture stdin control, never a network API.
// Duplicate, unknown and late releases fail. Close cancels the original handler.
func (l *Lab) ReleasePhysicalDownloadHeld(id string) error {
	l.mu.Lock()
	defer l.mu.Unlock()
	if !PhysicalDownloadScenarioSupported(l.physicalDownloadScenario) || l.closed ||
		!requestID.MatchString(id) || !strings.HasPrefix(id, "req-") || id != l.physicalHeldID || l.physicalHeldState != "waiting" {
		return errors.New("original physical held request cannot be released")
	}
	l.physicalHeldState = "released"
	close(l.physicalHeldRelease)
	return nil
}

// writePhysicalDownloadEarlyProgress uses the existing held HTTP handler and
// absolute held ceiling. It never opens/replays a request. Release is admitted
// only after three real 4s body flushes; the original response then sends exactly
// the unsent suffix. Client/owned Close interrupts both drip and release waits.
func (l *Lab) writePhysicalDownloadEarlyProgress(w http.ResponseWriter, r *http.Request, body []byte, release <-chan struct{}, sourceStarted time.Time, index int, receipt *DownloadReceipt, digest io.Writer) {
	controller := http.NewResponseController(w)
	if controller.Flush() != nil {
		receipt.Outcome = "body_flush_failed"
		return
	}
	deadline := time.NewTimer(time.Until(sourceStarted.Add(physicalDownloadHeldMaxWait)))
	defer deadline.Stop()
	cancelled := func() { receipt.HeldReleaseState, receipt.Outcome = "client_closed", "held_client_closed" }
	expired := func() { receipt.HeldReleaseState, receipt.Outcome = "deadline", "held_deadline" }
	write := func(chunk []byte) bool {
		n, err := w.Write(chunk)
		_, _ = digest.Write(chunk[:n])
		receipt.WrittenBodyBytes += n
		if err != nil || n != len(chunk) {
			receipt.Outcome = "body_write_failed"
			return false
		}
		if controller.Flush() != nil {
			receipt.Outcome = "body_flush_failed"
			return false
		}
		return true
	}
	for sent := 0; sent < physicalDownloadHeldDripCount; sent++ {
		timer := time.NewTimer(physicalDownloadHeldDripInterval)
		select {
		case <-r.Context().Done():
			timer.Stop()
			cancelled()
			return
		case <-deadline.C:
			timer.Stop()
			expired()
			return
		case <-timer.C:
		}
		if !write(body[sent : sent+1]) {
			return
		}
		receipt.HeldBodyFlushes = append(receipt.HeldBodyFlushes, PhysicalDownloadHeldBodyFlush{
			WrittenBodyBytes: receipt.WrittenBodyBytes, SourceElapsedNS: time.Since(sourceStarted).Nanoseconds(), FlushedAt: time.Now().UTC(),
		})
		l.mu.Lock()
		if sent+1 == physicalDownloadHeldDripCount {
			receipt.HeldReleaseState = "waiting"
		}
		snapshot := *receipt
		snapshot.HeldBodyFlushes = append([]PhysicalDownloadHeldBodyFlush(nil), receipt.HeldBodyFlushes...)
		l.downloadReceipts[index] = snapshot
		if sent+1 == physicalDownloadHeldDripCount && !l.closed {
			l.physicalHeldState = "waiting"
		}
		l.mu.Unlock()
	}
	select {
	case <-r.Context().Done():
		cancelled()
		return
	case <-deadline.C:
		expired()
		return
	case <-release:
		receipt.HeldReleaseState = "released"
	}
	if write(body[receipt.WrittenBodyBytes:]) {
		receipt.Outcome = "complete_body_written"
	}
}
