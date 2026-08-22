package targetlab

import (
	"errors"
	"io"
	"net"
	"time"
)

// Setup events describe the control handshake only. They neither create an
// association receipt nor share the business evidence's rejection/drop counts.
const maxProxySetupEvents = maxReceipts

type ProxySetupEvent struct {
	Sequence           uint64    `json:"sequence"`
	ConnectionSequence uint64    `json:"connection_sequence"`
	ObservedAt         time.Time `json:"observed_at"`
	AddressFamily      string    `json:"address_family"`
	Stage              string    `json:"stage"`
	Outcome            string    `json:"outcome"`
	Bytes              int       `json:"bytes"`
}

type ProxySetupEvidence struct {
	SchemaVersion   int               `json:"schema_version"`
	RunID           string            `json:"run_id"`
	ConnectionCount uint64            `json:"connection_count"`
	Events          []ProxySetupEvent `json:"events"`
	Dropped         uint64            `json:"dropped_events"`
}

func (p *protocolLab) setupEventLocked(connection uint64, family, stage, outcome string, bytes int) {
	if len(p.setup.Events) >= maxProxySetupEvents {
		p.setup.Dropped++
		return
	}
	p.setup.Events = append(p.setup.Events, ProxySetupEvent{
		Sequence: uint64(len(p.setup.Events) + 1), ConnectionSequence: connection,
		ObservedAt: time.Now().UTC(), AddressFamily: family, Stage: stage, Outcome: outcome, Bytes: bytes,
	})
}

func (p *protocolLab) setupAccepted(family string) uint64 {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.setup.ConnectionCount++
	p.setupEventLocked(p.setup.ConnectionCount, family, "tcp_accept", "ok", 0)
	return p.setup.ConnectionCount
}

func (p *protocolLab) setupEvent(connection uint64, family, stage, outcome string, bytes int) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.setupEventLocked(connection, family, stage, outcome, bytes)
}

func setupIOOutcome(err error) string {
	switch {
	case err == nil:
		return "ok"
	case errors.Is(err, io.EOF):
		return "eof"
	case errors.Is(err, io.ErrUnexpectedEOF):
		return "truncated"
	case errors.Is(err, net.ErrClosed):
		return "closed"
	default:
		var timeout net.Error
		if errors.As(err, &timeout) && timeout.Timeout() {
			return "timeout"
		}
		return "io_error"
	}
}

// This forwards each original Read unchanged, including partial reads/errors.
type setupReadCounter struct {
	io.Reader
	bytes int
}

func (r *setupReadCounter) Read(buffer []byte) (int, error) {
	n, err := r.Reader.Read(buffer)
	r.bytes += n
	return n, err
}

func (l *Lab) ProxySetupEvidence() ProxySetupEvidence {
	if l.extended == nil {
		return ProxySetupEvidence{SchemaVersion: 1, RunID: l.manifest.RunID, Events: []ProxySetupEvent{}}
	}
	p := l.extended
	p.mu.Lock()
	defer p.mu.Unlock()
	return ProxySetupEvidence{SchemaVersion: 1, RunID: l.manifest.RunID,
		ConnectionCount: p.setup.ConnectionCount, Events: append([]ProxySetupEvent{}, p.setup.Events...), Dropped: p.setup.Dropped}
}
