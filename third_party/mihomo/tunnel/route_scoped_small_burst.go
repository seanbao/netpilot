package tunnel

import (
	"crypto/tls"
	"encoding/binary"
	"sync/atomic"
	"time"
)

// An opaque stream may provide no trustworthy request boundary (notably
// HTTP/2). Observe only the first bounded burst of downstream bytes after
// prompt encrypted uploads. This is an optional path timing hint. It cannot
// identify a stream, prove a complete response, or create a success/failure.
// Keep no payload and publish nothing until the original socket closes.
type scopedSmallBurst struct {
	h2 bool
	// Writer-owned until the original terminal. Publish only the end of a
	// qualifying upload, as elapsed nanoseconds from the first read + 1.
	// In particular, an HTTP/2 window update never touches the read state.
	writing    atomic.Bool
	ccs        bool
	up         uint64
	uploads    int
	lastUpload time.Duration
	published  atomic.Int64

	// Reader-owned. A different upload after the checkpoint withdraws
	// the cue, even if there is no later read to see the changed stamp.
	busy, reading     atomic.Bool
	offer             *tlsHelloOffer // serial only, released after ServerHello
	helloPrefix       []byte
	down, before      uint64
	steps, remaining  int
	seen              int64
	lastRead, reached time.Time
}

const (
	smallBurstFloor  = 1 << 10
	smallBurstPrompt = 100 * time.Millisecond
)

func smallBurstOffer(o *tlsHelloOffer) bool {
	if o == nil || !o.versions[tls.VersionTLS13] || o.psks != 0 || len(o.protocols) == 0 {
		return false
	}
	for protocol := range o.protocols {
		if protocol != "h2" && protocol != "http/1.1" {
			return false
		}
	}
	return true
}

// Use only after matching the complete ServerHello to the actual offer.
// The existing validator requires these suites to negotiate TLS 1.3.
// Fragmented TCP reads share the bounded ServerHello collector.
func smallBurstTLS13(record []byte) bool {
	const sessionOffset = 5 + 4 + 2 + 32
	if len(record) <= sessionOffset || record[0] != 22 {
		return false
	}
	off := sessionOffset + 1 + int(record[sessionOffset])
	if len(record) < off+2 || 5+int(binary.BigEndian.Uint16(record[3:])) < off+2 {
		return false
	}
	cipher := binary.BigEndian.Uint16(record[off:])
	return cipher >= 0x1301 && cipher <= 0x1305
}

// Opposite directions may progress independently. Two callbacks in the
// same direction cannot safely assign ordering and invalidate the cue.
func (b *scopedSmallBurst) observe(c *routeScopedTCPConn, wire []byte, total uint64, readStarted time.Time, upload bool) {
	active := &b.busy
	if upload {
		active = &b.writing
	}
	if !active.CompareAndSwap(false, true) {
		c.smallBurst.Store(nil)
		return
	}
	defer active.Store(false)
	r := c.flow.responseWaiting.Load()
	if r == nil || r.conn != c || total >= initialResponseBytes ||
		!b.step(r, wire, total, readStarted, time.Now(), upload) {
		c.smallBurst.Store(nil)
	}
}

func (b *scopedSmallBurst) step(r *routeScopedResponseWaiting, wire []byte, total uint64, start, at time.Time, upload bool) bool {
	if at.Before(r.finished) || at.Sub(r.finished) > 3*time.Second {
		return false
	}
	if upload {
		if total != b.up+uint64(len(wire)) || total > 8<<10 {
			return false
		}
		b.up = total
		return b.writeFlight(wire, at, r.finished)
	}
	b.steps++
	if b.steps > 96 || total != b.down+uint64(len(wire)) {
		return false
	}
	before := b.down
	b.down = total
	if offer := b.offer; offer != nil {
		if b.published.Load() != 0 {
			return false
		}
		if wire = initialServerHello(&b.helloPrefix, wire); wire == nil {
			return true
		}
		b.offer = nil
		retry, valid := singleRecordServerHello(offer, wire)
		return valid && !retry && smallBurstTLS13(wire)
	}
	stamp := b.published.Load()
	if stamp == 0 {
		return true
	}
	if stamp != b.seen {
		if !b.reached.IsZero() || b.remaining != 0 {
			return false
		}
		b.seen, b.before = stamp, before
	}
	// Only measure when the relay was reading promptly. A quiet open
	// connection after a data burst cannot stretch or repeat this hint.
	ref := r.finished.Add(time.Duration(stamp - 1))
	if b.lastRead.After(ref) {
		ref = b.lastRead
	}
	if start.IsZero() || start.After(at) || at.Before(ref) || start.Sub(ref) > smallBurstPrompt || !b.encryptedDown(wire) {
		return false
	}
	b.lastRead = at
	if total-b.before >= smallBurstFloor && b.reached.IsZero() {
		b.reached = at
	}
	return b.reached.IsZero() || at.Sub(b.reached) <= smallBurstPrompt
}

// Validate only the outer envelope, allowing a record body to span reads.
// Split headers, cleartext alerts and incomplete tails stay unmeasured.
// This does not authenticate ciphertext or identify multiplexed frames.
func (b *scopedSmallBurst) encryptedDown(wire []byte) bool {
	for len(wire) != 0 {
		if b.remaining == 0 {
			if len(wire) < 5 || wire[0] != 23 || wire[1] != 3 || wire[2] != 3 {
				return false
			}
			b.remaining = int(binary.BigEndian.Uint16(wire[3:]))
			if b.remaining < 17 || b.remaining > 16384+256 {
				return false
			}
			wire = wire[5:]
		}
		if len(wire) < b.remaining {
			b.remaining -= len(wire)
			break
		}
		wire = wire[b.remaining:]
		b.remaining = 0
	}
	return true
}

// Count only outer record lengths. Allow one compact flight (Finished,
// optionally a multiplexing preface, then the encrypted upload). A later
// substantial write or a second data epoch invalidates the whole observation.
// Small control-sized records neither reset the timer nor earn a measurement.
func (b *scopedSmallBurst) writeFlight(wire []byte, at, first time.Time) bool {
	previous := b.uploads
	for len(wire) > 0 {
		if len(wire) < 5 || wire[1] != 3 || wire[2] != 3 {
			return false
		}
		n := int(binary.BigEndian.Uint16(wire[3:]))
		if n == 0 || n > len(wire)-5 {
			return false
		}
		switch wire[0] {
		case 20:
			if b.ccs || b.uploads != 0 || n != 1 || wire[5] != 1 {
				return false
			}
			b.ccs = true
		case 23:
			// Restrict to an unpadded Finished-sized first encrypted record.
			// Short control-sized records cannot substitute for the upload.
			if n < 17 || n > 2048 || b.uploads == 0 && n != 53 && n != 69 {
				return false
			}
			if n > 43 {
				gap := at.Sub(first)
				if b.uploads >= 3 || b.uploads == 2 && !b.h2 || gap > responseStartPromptLimit ||
					b.uploads != 0 && (gap < b.lastUpload || gap-b.lastUpload > smallBurstPrompt) {
					return false
				}
				b.uploads++
				b.lastUpload = gap
			}
		default:
			return false
		}
		wire = wire[n+5:]
	}
	if b.uploads >= 2 && b.uploads != previous {
		if stamp := int64(b.lastUpload) + 1; stamp > b.published.Load() {
			b.published.Store(stamp)
		} else {
			return false
		}
	}
	return true
}

func (c *routeScopedTCPConn) captureSmallBurst(closed time.Time, up, down uint64) (time.Duration, uint32) {
	b := c.smallBurst.Swap(nil)
	if b == nil || !b.busy.CompareAndSwap(false, true) || !b.writing.CompareAndSwap(false, true) ||
		c.transferIOFailed() || c.ongoingWrites.Load() != 0 || c.quietRejected.Load() || !c.ownsCommittedStream() {
		return 0, 0
	}
	r := c.flow.responseWaiting.Load()
	if r == nil || r.conn != c || b.up != up || b.down != down || down >= initialResponseBytes || b.remaining != 0 ||
		b.seen == 0 || b.seen != b.published.Load() || b.reached.IsZero() || closed.Before(b.reached) || closed.Sub(b.reached) > smallBurstPrompt ||
		closed.Sub(r.started) > 30*time.Second {
		return 0, 0
	}
	band := uint32(1)
	if down-b.before >= 16<<10 {
		band = 3
	} else if down-b.before >= 4<<10 {
		band = 2
	}
	return b.reached.Sub(r.started), band
}

// SmallBurstWaiting returns an original-dial-to-1KiB timing and a post-upload
// size band [1,4), [4,16), [16,64) KiB. Caller must compare like bands only.
func (o *RouteScopedTCPOutcome) SmallBurstWaiting() (time.Duration, uint32, bool) {
	if o == nil || o.smallBurstWait <= 0 || o.smallBurstBand == 0 || o.facts.Kind != "transport_closed" ||
		o.facts.CloseFailed || o.flow == nil || o.flow.terminal.Load() != o {
		return 0, 0, false
	}
	if _, _, _, ok := o.ResponseStartWaiting(); !ok {
		return 0, 0, false
	}
	return o.smallBurstWait, o.smallBurstBand, true
}
