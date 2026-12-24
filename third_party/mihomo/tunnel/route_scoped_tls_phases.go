package tunnel

import (
	"sync"
	"sync/atomic"
	"time"
)

// TLS phase diagnostics describe a single committed socket. H2 and PSK
// are overlapping ClientHello offers, not negotiated protocol, resumption,
// HTTP stream boundaries or proof of a successful application transaction.
// No host, wire data, path, or phase timing flows back into route selection.
type tlsTimeTotal struct {
	count, micros atomic.Int64
}

func (v *tlsTimeTotal) add(d time.Duration) {
	v.micros.Add(d.Microseconds())
	v.count.Add(1)
}

type tlsStreamTotals struct {
	observed atomic.Int64
	phase    [4]tlsTimeTotal
}

const (
	tlsFirst = iota
	tlsBlock
	tlsPayload
	tlsLongWait
)

type scopedTLSPhases struct {
	h2, psk bool
	// Bytes already handed to the inbound client by a winning TLS race.
	// The ordinary relay's download counter starts at zero on promotion.
	preface uint64
	// A relay reader can finish before the ClientHello Write returns.
	// Keep only the first three elapsed times until that write succeeds.
	// Neither I/O nor the ordinary per-chunk relay holds this lock.
	writeStart time.Duration
	mu         sync.Mutex
	committed  bool
	elapsed    [tlsLongWait]time.Duration
	// First completed upload at least three seconds after the opening
	// reply. Store a monotonic offset. A consumed stamp is never reused.
	longUpload atomic.Int64
}

func (c *routeScopedTCPConn) canCountTLSPhases() bool {
	return c.ownsCommittedStream() && c.flow.admitted.Load() && !c.flow.retired.Load() && !c.localReadClosed.Load() &&
		!c.transferIOFailed() && !c.excludeTLSReply()
}

func (c *routeScopedTCPConn) beginTLSPhases(offer *tlsHelloOffer, preface int) {
	// A promoted winner has already completed the write and handoff.
	if m := c.stageTLSPhases(offer, preface); m != nil {
		m.commit()
	}
}

func (c *routeScopedTCPConn) stageTLSPhases(offer *tlsHelloOffer, preface int) *scopedTLSPhases {
	if !c.ownsCommittedStream() || !c.flow.admitted.Load() || c.flow.retired.Load() || c.localReadClosed.Load() {
		return nil
	}
	m := &scopedTLSPhases{h2: offer.protocols["h2"], psk: offer.psks != 0, preface: uint64(preface),
		writeStart: time.Since(c.flow.dialStarted)}
	if !c.tlsPhases.CompareAndSwap(nil, m) {
		return nil
	}
	return m
}

func (m *scopedTLSPhases) commit() {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.committed {
		return
	}
	m.committed = true
	reviews.tlsStream.observed.Add(1)
	if m.h2 {
		reviews.tlsHtwo.observed.Add(1)
	}
	if m.psk {
		reviews.tlsPSK.observed.Add(1)
	}
	for phase, d := range m.elapsed {
		if d > 0 {
			m.add(phase, d)
		}
	}
}

func (m *scopedTLSPhases) observe(phase int, d time.Duration) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if d <= 0 || m.elapsed[phase] != 0 || phase != tlsFirst && m.elapsed[tlsFirst] == 0 {
		return
	}
	m.elapsed[phase] = d
	if m.committed {
		m.add(phase, d)
	}
}

func (m *scopedTLSPhases) add(phase int, d time.Duration) {
	if d <= 0 {
		return
	}
	reviews.tlsStream.phase[phase].add(d)
	if m.h2 {
		reviews.tlsHtwo.phase[phase].add(d)
	}
	if m.psk {
		reviews.tlsPSK.phase[phase].add(d)
	}
}

// Observe each cumulative byte milestone on the actual read crossing it.
// Reads on a long-lived stream can include idle time. Neither this clock
// nor these totals can become throughput observations or trigger a report.
func (m *scopedTLSPhases) crossing(c *routeScopedTCPConn, n, total uint64) {
	before := total - n + m.preface
	if before >= payloadResponseBytes {
		return
	}
	after := total + m.preface
	block := before < initialResponseBytes && after >= initialResponseBytes
	payload := after >= payloadResponseBytes
	if (!block && !payload) || !c.canCountTLSPhases() {
		return
	}
	// A single read may cross both thresholds. Use the same clock tick.
	d := time.Since(c.flow.dialStarted)
	if block {
		m.observe(tlsBlock, d)
	}
	if payload {
		m.observe(tlsPayload, d)
	}
}

// One elapsed interval per long connection, including scheduling time.
// The successive I/O operations may be unrelated or control frames. No
// timer, payload inspection, extra traffic or connection close is needed.
func (m *scopedTLSPhases) upload(c *routeScopedTCPConn) {
	if m.longUpload.Load() != 0 || c.ongoingWrites.Load() != 1 || !c.canCountTLSPhases() {
		return
	}
	elapsed := time.Since(c.flow.dialStarted)
	if elapsed < 3*time.Second {
		return
	}
	m.mu.Lock()
	first, committed := m.elapsed[tlsFirst], m.committed
	m.mu.Unlock()
	if committed && first > 0 && elapsed-first >= 3*time.Second {
		m.longUpload.CompareAndSwap(0, int64(elapsed))
	}
}

func (m *scopedTLSPhases) followup(c *routeScopedTCPConn) {
	stamp := m.longUpload.Load()
	if stamp <= 0 || !m.longUpload.CompareAndSwap(stamp, -1) || !c.canCountTLSPhases() {
		return
	}
	m.add(tlsLongWait, time.Since(c.flow.dialStarted)-time.Duration(stamp))
}
