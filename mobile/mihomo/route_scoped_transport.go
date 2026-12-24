package mihomo

import (
	"github.com/metacubex/mihomo/common/transportstats"
	"github.com/seanbao/netpilot/internal/appservice"
)

// The exact TCP/UDP witness is checked with the original lease on both sides
// of commit. Copy only its frozen numeric interval, never call into a live
// connection from the learning worker.
func transportObservation(s transportstats.Sample, reason, attempt, candidate string) appservice.RuntimeTransportObservation {
	return appservice.RuntimeTransportObservation{
		AttemptID: attempt, CandidateIdentity: candidate, Kind: s.Kind, Terminal: reason,
		AtUnixMS: s.AtUnixMS, RTT: s.RTT, Minimum: s.Minimum, Deviation: s.Deviation,
		Sent: s.Sent, Retransmitted: s.Retransmitted, Lost: s.Lost, Window: s.Window, Family: s.Family,
		Congested: s.Congested, Correction: s.Correction, Shared: s.Shared, Reused: s.Reused, Concurrent: s.Concurrent, Suppressed: s.Suppressed,
	}
}

func (o *ScopedEnhancementTCPOutcome) TargetTransportObservation() (appservice.RuntimeTransportObservation, bool) {
	if o == nil || o.native == nil || o.facts.Flow == nil {
		return appservice.RuntimeTransportObservation{}, false
	}
	s, reason, ok := o.native.TransportObservation()
	if !ok || reason == "" && s.Kind == "" {
		return appservice.RuntimeTransportObservation{}, false
	}
	f := o.native.Facts()
	if f.Kind != o.facts.Kind || f.CloseFailed != o.facts.CloseFailed || f.ObservedAtUnixMS != o.facts.ObservedAtUnixMS ||
		f.UploadBytes != o.facts.UploadBytes || f.DownloadBytes != o.facts.DownloadBytes || f.TLSReplyExcluded != o.facts.TLSReplyExcluded {
		return appservice.RuntimeTransportObservation{}, false
	}
	v := transportObservation(s, reason, f.AttemptID, f.CandidateIdentity)
	if reason != "" {
		hello := o.native.TLSHelloReceipt()
		v.BeatWrittenDirect = hello.BeatWrittenDirect() && hello.BelongsTo(o.session)
	}
	return v, true
}

func (o *ScopedEnhancementUDPOutcome) TargetTransportObservation() (appservice.RuntimeTransportObservation, bool) {
	if o == nil || o.native == nil {
		return appservice.RuntimeTransportObservation{}, false
	}
	s, _, ok := o.native.TransportObservation()
	if !ok {
		return appservice.RuntimeTransportObservation{}, false
	}
	f := o.native.Facts()
	if f.Kind != o.facts.Kind || f.ObservedAtUnixMS != o.facts.ObservedAtUnixMS ||
		f.UploadBytes != o.facts.UploadBytes || f.DownloadBytes != o.facts.DownloadBytes {
		return appservice.RuntimeTransportObservation{}, false
	}
	return transportObservation(s, "", f.AttemptID, f.CandidateIdentity), true
}
