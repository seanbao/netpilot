package appservice

import (
	"time"

	"github.com/seanbao/netpilot/internal/routing"
)

// RuntimeTransportObservation is an optional facet of the private native
// witness. It never creates a target observation, candidate, or permission.
// Terminal describes both directions of one stream. The numeric measurements
// describe a disjoint interval on its (possibly shared) egress socket.
type RuntimeTransportObservation struct {
	BeatWrittenDirect                                             bool // This proxy beat a fully written, overlapping DIRECT ClientHello.
	AttemptID, CandidateIdentity, Kind, Terminal                  string
	AtUnixMS                                                      int64
	RTT, Minimum, Deviation                                       time.Duration
	Sent, Retransmitted, Lost                                     uint64
	Window                                                        uint32
	Family                                                        uint8
	Congested, Correction, Shared, Reused, Concurrent, Suppressed bool
}

func (RuntimeTransportObservation) MarshalJSON() ([]byte, error) {
	return nil, ErrRuntimeEnhancementTargetLearning
}
func (*RuntimeTransportObservation) UnmarshalJSON([]byte) error {
	return ErrRuntimeEnhancementTargetLearning
}

type transportWitness interface {
	TargetTransportObservation() (RuntimeTransportObservation, bool)
}

func transportReceipt(w RuntimeEnhancementTargetOutcomeWitness, f RuntimeEnhancementTargetOutcome) (v RuntimeTransportObservation) {
	source, ok := w.(transportWitness)
	if !ok {
		return v
	}
	defer func() {
		if recover() != nil {
			v = RuntimeTransportObservation{}
		}
	}()
	v, ok = source.TargetTransportObservation()
	if !ok || v.AttemptID == "" || v.AttemptID != f.AttemptID || v.CandidateIdentity == "" || v.CandidateIdentity != f.CandidateIdentity ||
		f.ObservedAtUnixMS < f.StartedAtUnixMS || f.StartedAtUnixMS <= 0 {
		return RuntimeTransportObservation{}
	}
	switch f.Kind {
	case "transport_closed", "transport_progress":
		if f.Flow == nil || f.Query.Target.Identity.Protocol != routing.TargetTCP || (f.Kind == "transport_closed") != (v.Terminal != "") {
			return RuntimeTransportObservation{}
		}
	case "datagram_bidirectional":
		if f.Query.Target.Identity.Protocol != routing.TargetUDP || v.Terminal != "" {
			return RuntimeTransportObservation{}
		}
	default:
		return RuntimeTransportObservation{}
	}
	switch v.Terminal {
	case "", "closed", "peer_stop_eof", "other_error", "io_error", "peer_stop_io", "peer_stop_late_write", "peer_stop_unconfirmed", "peer_reset":
	default:
		return RuntimeTransportObservation{}
	}
	if v.Terminal == "peer_stop_eof" {
		if v.Kind != "quic" && v.Kind != "tcp" || !v.Shared || f.UploadBytes == 0 || f.DownloadBytes == 0 || f.TLSReplyExcluded {
			v.Terminal = "peer_stop_unconfirmed"
		}
	}
	if !v.usable(f) {
		// A missing transport sensor cannot manufacture a good/bad RTT. Keep
		// stream termination distinct, including in a suppressed QUIC window.
		v.AtUnixMS = 0
	}
	return v
}

func (v RuntimeTransportObservation) usable(f RuntimeEnhancementTargetOutcome) bool {
	if v.Suppressed || v.AtUnixMS < f.StartedAtUnixMS || v.AtUnixMS > f.ObservedAtUnixMS ||
		v.RTT <= 0 || v.RTT > 120*time.Second || v.Minimum < 0 || v.Minimum > 120*time.Second || v.Deviation < 0 || v.Deviation > 120*time.Second ||
		v.Sent > 1<<40 || v.Retransmitted > 1<<40 || v.Lost > 1<<40 || f.UploadBytes == 0 || f.DownloadBytes == 0 ||
		v.Family != 4 && v.Family != 6 || !v.Shared && (v.Reused || v.Concurrent) {
		return false
	}
	switch v.Kind {
	case "tcp":
		return v.Lost == 0
	case "quic":
		return v.Shared && v.Retransmitted == 0 && v.Window == 0 && !v.Congested
	}
	return false
}

// Do not change the socket result or repair read/write, throughput, timeout
// or HTTP evidence. This exception is solely for the end of a short exchange
// following strict receiver EOF and a confirmed remote stop on the same flow.
func (v RuntimeTransportObservation) interactionAllowed(f RuntimeEnhancementTargetOutcome) bool {
	switch v.Terminal {
	case "peer_stop_eof":
		if f.Kind != "transport_closed" || f.TLSReplyExcluded {
			return false
		}
		f.CloseFailed = false
	case "peer_reset", "peer_stop_late_write", "peer_stop_io", "peer_stop_unconfirmed", "io_error", "other_error":
		return false
	}
	return responseMeasurementAllowed(f)
}
