package tunnel

import (
	"bytes"
	"encoding/binary"
	"errors"
	"io"
	"maps"
	"sync"
	"sync/atomic"
	"time"
)

// A finite TLS stream without an offered multiplexed protocol can expose
// waiting beyond the first server flight. The retained observation consists of
// timing and counts; it carries no certificate or application bytes.
type scopedShortExchange struct {
	mu                         sync.Mutex
	reading, writing, rejected atomic.Bool
	readSince                  atomic.Int64
	wait, lastDown, lastUp     time.Time
	active                     time.Duration
	replies, encryptedRecords  int
	eof                        bool
	responseAfterWrite         bool
	// The TLS offer carries only handshake negotiation fields. Release it on the
	// first complete ServerHello, or after the one allowed HelloRetryRequest.
	offer       *tlsHelloOffer
	expectRetry bool
	retrySent   time.Time
	helloPrefix []byte
}

func singleStreamTLSOffer(offer tlsHelloOffer) bool {
	return len(offer.protocols) == 0 || len(offer.protocols) == 1 && offer.protocols["http/1.1"]
}

func singleStreamClientHello(b []byte) *tlsHelloOffer {
	offer := singleRecordClientHello(b)
	if offer == nil || !singleStreamTLSOffer(*offer) {
		return nil
	}
	return offer
}

func singleRecordClientHello(b []byte) *tlsHelloOffer {
	return singleRecordClientHelloForName(b, "")
}

func singleRecordClientHelloForName(b []byte, observedName string) *tlsHelloOffer {
	if len(b) < 6 || len(b) > maxClientHelloRecord || b[0] != 22 || b[1] != 3 || b[2] < 1 || b[2] > 3 || int(binary.BigEndian.Uint16(b[3:])) != len(b)-5 {
		return nil
	}
	offer, ok := parseScopedClientHelloForName(b[5:], observedName)
	if !ok {
		return nil
	}
	return &offer
}

// An HRR is a TLS handshake flight. Count only the wait on the same
// socket for the final validated ServerHello. Neither flight can prove an
// application exchange. A partial or unexpected retry drops this optional
// timing without affecting the stream.
func (x *scopedShortExchange) observeServerHello(wire []byte, readStarted, at time.Time) {
	x.mu.Lock()
	defer x.mu.Unlock()
	if x.offer == nil || x.expectRetry {
		return
	}
	// The server can send its compatibility CCS after HRR in a separate read.
	if !x.retrySent.IsZero() {
		wire = bytes.TrimPrefix(wire, []byte{20, 3, 3, 0, 1, 1})
		if len(wire) == 0 {
			return
		}
	} else if wire = initialServerHello(&x.helloPrefix, wire); wire == nil {
		return
	}
	retry, valid := singleRecordServerHello(x.offer, wire)
	// An alert, unsupported or malformed first reply still has a raw
	// first-down timestamp. It cannot qualify later encrypted records as an
	// exchange on a negotiated stream. Never change what the relay forwards.
	if !valid {
		x.rejected.Store(true)
		x.offer = nil
		return
	}
	if !x.retrySent.IsZero() {
		if retry || readStarted.IsZero() || readStarted.Sub(x.retrySent) > responseStartPromptLimit || at.Before(x.retrySent) {
			x.rejected.Store(true)
		} else {
			from := x.retrySent
			if readStarted.After(from) {
				from = readStarted
			}
			x.active += at.Sub(from)
		}
		x.retrySent = time.Time{}
	} else if retry {
		x.expectRetry = true
		return
	}
	x.offer = nil
}

// A client can read one TLS record in several calls. Retain at most a
// single incomplete ServerHello, never a slice of the caller's read buffer.
// A malformed header goes straight to the existing rejection path.
func initialServerHello(helloPrefix *[]byte, wire []byte) []byte {
	const limit = 5 + 16384
	prefix := *helloPrefix
	*helloPrefix = nil
	if len(prefix) != 0 {
		if len(wire) > limit-len(prefix) {
			wire = wire[:limit-len(prefix)]
		}
		wire = append(prefix, wire...)
	}
	if len(wire) > 0 && wire[0] != 22 {
		return wire
	}
	if len(wire) >= 5 {
		size := int(binary.BigEndian.Uint16(wire[3:5]))
		if size < 4 || size > 16384 || len(wire) >= size+5 {
			return wire
		}
		if len(wire) >= 9 {
			body := int(wire[6])<<16 | int(wire[7])<<8 | int(wire[8])
			if wire[5] != 2 || size != body+4 {
				return wire
			}
		}
	}
	if len(prefix) == 0 {
		wire = bytes.Clone(wire)
	}
	*helloPrefix = wire
	return nil
}

func singleRecordServerHello(offer *tlsHelloOffer, wire []byte) (bool, bool) {
	if len(wire) < 9 || wire[0] != 22 || wire[1] != 3 || wire[2] != 3 || wire[5] != 2 {
		return false, false
	}
	size := int(binary.BigEndian.Uint16(wire[3:5]))
	if size < 4 || size > 16384 || size > len(wire)-5 {
		return false, false
	}
	record := tlsBytes(wire[6 : 5+size])
	var body tlsBytes
	if !record.ReadUint24LengthPrefixed(&body) || !record.Empty() {
		return false, false
	}
	return offer.serverHello(body)
}

func (x *scopedShortExchange) begin(flag *atomic.Bool) time.Time {
	if x.rejected.Load() {
		return time.Time{}
	}
	if !flag.CompareAndSwap(false, true) {
		x.rejected.Store(true)
		return time.Time{}
	}
	return time.Now()
}

func (x *scopedShortExchange) finishWrite(start, at time.Time, wire []byte, err error, first *routeScopedResponseWaiting) {
	if start.IsZero() {
		return
	}
	defer x.writing.Store(false)
	x.mu.Lock()
	defer x.mu.Unlock()
	if err != nil || len(wire) == 0 {
		x.rejected.Store(true)
		return
	}
	if first == nil || x.eof {
		return
	}
	if x.expectRetry {
		// The compatibility CCS can precede CH2 in the same TCP write.
		wire = bytes.TrimPrefix(wire, []byte{20, 3, 3, 0, 1, 1})
		if len(wire) == 0 {
			return
		}
		next := singleStreamClientHello(wire)
		if next == nil || x.offer == nil || next.session != x.offer.session ||
			!maps.Equal(next.ciphers, x.offer.ciphers) || !maps.Equal(next.versions, x.offer.versions) ||
			!maps.Equal(next.protocols, x.offer.protocols) || start.Before(first.finished) ||
			at.Sub(first.finished) > responseStartPromptLimit {
			x.rejected.Store(true)
			return
		}
		x.offer = next
		x.retrySent = at
		x.expectRetry = false
		return
	}
	if !x.retrySent.IsZero() || x.offer != nil {
		x.rejected.Store(true)
		return
	}
	records, ok := shortExchangeTLSRecords(wire)
	if !ok {
		x.rejected.Store(true)
		return
	}
	if records == 0 { // CCS and short encrypted alerts do not launch a request.
		return
	}
	x.encryptedRecords += records
	x.responseAfterWrite = false
	last := x.lastDown
	if last.IsZero() {
		last = first.finished
	}
	if start.Before(first.finished) || at.Sub(last) > responseStartPromptLimit || at.Sub(first.finished) > 3*time.Second || x.replies >= 8 {
		x.rejected.Store(true)
		return
	}
	// Several consecutive writes may carry TLS Finished then the actual
	// request. Only the wait after the most recent completed upload counts.
	x.wait = at
	x.lastUp = at
}

func (x *scopedShortExchange) finishRead(start, at time.Time, n int, err error, first *routeScopedResponseWaiting) {
	if start.IsZero() {
		return
	}
	defer x.reading.Store(false)
	defer x.readSince.Store(0)
	x.mu.Lock()
	defer x.mu.Unlock()
	if err != nil && !errors.Is(err, io.EOF) {
		x.rejected.Store(true)
		return
	}
	if first == nil {
		return
	}
	if n > 0 {
		if x.writing.Load() {
			x.rejected.Store(true)
			return
		}
		if at.Sub(first.finished) > 3*time.Second {
			x.rejected.Store(true)
			return
		}
		if !x.lastUp.IsZero() {
			ref := x.lastDown
			if !x.wait.IsZero() {
				ref = x.wait
				x.replies++
				x.responseAfterWrite = x.encryptedRecords >= 2 && n >= 128
			}
			if ref.IsZero() || at.Before(ref) || start.Sub(ref) > responseStartPromptLimit || x.replies > 8 {
				x.rejected.Store(true)
				return
			}
			from := start
			if ref.After(from) {
				from = ref
			}
			x.active += at.Sub(from)
			x.wait = time.Time{}
		}
		x.lastDown = at
	}
	if errors.Is(err, io.EOF) {
		x.eof = true
	}
}

// Inspect only complete outer headers. TLS Finished alone and short alert
// records must not make an idle handshake a later request/response sample.
func shortExchangeTLSRecords(wire []byte) (int, bool) {
	n := 0
	for len(wire) > 0 {
		if len(wire) < 5 || wire[1] != 3 || wire[2] != 3 {
			return 0, false
		}
		size := int(binary.BigEndian.Uint16(wire[3:5]))
		if size == 0 || size > len(wire)-5 || (wire[0] != 20 && wire[0] != 23) {
			return 0, false
		}
		// A typical encrypted close_notify is 19 bytes including tag.
		if wire[0] == 23 && size > 32 {
			n++
		}
		wire = wire[5+size:]
	}
	return n, true
}

func (c *routeScopedTCPConn) captureShortExchange(closed time.Time, trial bool) (time.Duration, bool) {
	raw := c.flow.responseWaiting.Load()
	if raw == nil || raw.conn != c || !trial && !c.peerEOF.Load() || c.ongoingWrites.Load() != 0 || c.transferIOFailed() ||
		c.upload.Load() > 256<<10 || c.download.Load() > 256<<10 || closed.Sub(raw.started) > 30*time.Second || closed.Sub(raw.finished) > 3*time.Second {
		return 0, false
	}
	x := c.shortExchange.Load()
	if x == nil || !x.mu.TryLock() {
		return 0, false
	}
	defer x.mu.Unlock()
	if x.rejected.Load() || x.writing.Load() || x.replies == 0 || x.encryptedRecords < 2 || x.expectRetry || !x.retrySent.IsZero() || !x.wait.IsZero() ||
		x.active <= 0 || x.lastDown.IsZero() || x.lastDown.After(closed) {
		return 0, false
	}
	// A local close can beat the peer FIN after a complete response read.
	// This weaker receipt is usable only by the original measured comparison.
	// It cannot supply an exchange duration or a successful application result.
	reply := trial && x.responseAfterWrite && x.lastDown.After(x.lastUp) && closed.Sub(raw.started) <= 2*time.Second
	if x.reading.Load() || !x.eof || !c.peerEOF.Load() {
		return 0, reply
	}
	return raw.finished.Sub(raw.started) + x.active, reply
}

func (o *RouteScopedTCPOutcome) ShortExchangeWaiting() (time.Duration, bool) {
	if o == nil || o.shortExchangeElapsed <= 0 || o.facts.Kind != "transport_closed" || o.facts.CloseFailed || o.flow == nil || o.flow.terminal.Load() != o {
		return 0, false
	}
	_, _, _, ok := o.ResponseStartWaiting()
	return o.shortExchangeElapsed, ok
}
