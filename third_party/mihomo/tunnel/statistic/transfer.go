package statistic

import (
	"math"
	"sync"
	"time"

	"github.com/metacubex/mihomo/common/atomic"
	C "github.com/metacubex/mihomo/constant"
)

// TransferWindow records adapter-stream byte progress, including idle intervals.
// It is not application goodput, a completed download, or a path-health verdict.
// Sequence belongs to one tracker UUID; omitted older windows are observable gaps.
type TransferWindow struct {
	Sequence           int64 `json:"sequence"`
	StartedUnixNS      int64 `json:"startedUnixNs"`
	ObservedUnixNS     int64 `json:"observedUnixNs"`
	ElapsedNS          int64 `json:"elapsedNs"`
	UploadStartBytes   int64 `json:"uploadStartBytes"`
	UploadEndBytes     int64 `json:"uploadEndBytes"`
	DownloadStartBytes int64 `json:"downloadStartBytes"`
	DownloadEndBytes   int64 `json:"downloadEndBytes"`
	Terminal           bool  `json:"terminal,omitempty"`
}

// Sampling reads the existing atomic counters only when a snapshot is requested.
// No hook, mutex, clock read, timer or additional allocation enters the I/O path.
// Other snapshot readers cannot consume evidence or force sub-second samples.
type transferSampler struct {
	mu       sync.Mutex
	clock    func() time.Time
	at       time.Time
	upload   int64
	download int64
	sequence int64
	windows  []TransferWindow
	disabled bool
	closedAt *time.Time
}

const maxTransferWindows = 8
const transferSamplingInterval = time.Second

func newTransferSampler(start time.Time, upload, download int64) *transferSampler {
	return &transferSampler{at: start, upload: upload, download: download}
}

func (s *transferSampler) capture(info *TrackerInfo, terminal bool) (int64, int64, *time.Time, []TransferWindow) {
	s.mu.Lock()
	defer s.mu.Unlock()
	upload, download := s.sampleLocked(info, terminal)
	return upload, download, s.closedAt, append([]TransferWindow(nil), s.windows...)
}

func (s *transferSampler) sampleLocked(info *TrackerInfo, terminal bool) (int64, int64) {
	if s.closedAt != nil {
		return s.upload, s.download
	}
	now := time.Now()
	if s.clock != nil {
		now = s.clock()
	}
	upload, download := info.UploadTotal.Load(), info.DownloadTotal.Load()
	elapsed := now.Sub(s.at)
	if upload < s.upload || download < s.download || upload < 0 || download < 0 ||
		elapsed < 0 || now.UnixNano() < s.at.UnixNano() || elapsed > 0 && now.UnixNano() == s.at.UnixNano() || s.at.UnixNano() <= 0 {
		// A broken counter/clock never turns into a huge rate or a learned failure.
		// Keep ordinary counters available, but retire this connection's windows.
		s.disabled, s.windows = true, nil
	}
	if !s.disabled && (elapsed >= transferSamplingInterval || terminal && elapsed > 0) {
		if s.sequence == math.MaxInt64 {
			s.disabled, s.windows = true, nil
		} else {
			s.sequence++
			window := TransferWindow{Sequence: s.sequence, StartedUnixNS: s.at.UnixNano(),
				ObservedUnixNS: now.UnixNano(), ElapsedNS: int64(elapsed),
				UploadStartBytes: s.upload, UploadEndBytes: upload,
				DownloadStartBytes: s.download, DownloadEndBytes: download, Terminal: terminal}
			if len(s.windows) == maxTransferWindows {
				copy(s.windows, s.windows[1:])
				s.windows[len(s.windows)-1] = window
			} else {
				s.windows = append(s.windows, window)
			}
			s.at, s.upload, s.download = now, upload, download
		}
	}
	if terminal {
		closedAt := now
		s.closedAt = &closedAt
		s.upload, s.download = upload, download
	}
	return upload, download
}

// snapshot detaches both active and terminal facts. A closed sampler freezes its
// counters before late writers and future readers can change the published result.
func (info *TrackerInfo) snapshot(terminalAt *time.Time) *TrackerInfo {
	upload, download := info.UploadTotal.Load(), info.DownloadTotal.Load()
	closedAt := info.ClosedAt
	windows := info.TransferWindows
	if info.transfer != nil {
		upload, download, closedAt, windows = info.transfer.capture(info, terminalAt != nil)
	} else {
		windows = append([]TransferWindow(nil), windows...)
		if terminalAt != nil {
			closedAt = terminalAt
		}
	}
	return info.detachedSnapshot(upload, download, closedAt, windows)
}

func (info *TrackerInfo) detachedSnapshot(upload, download int64, closedAt *time.Time, windows []TransferWindow) *TrackerInfo {
	if closedAt != nil {
		at := *closedAt
		closedAt = &at
	}
	return &TrackerInfo{UUID: info.UUID, Metadata: cloneTrackerMetadata(info.Metadata),
		UploadTotal: atomic.NewInt64(upload), DownloadTotal: atomic.NewInt64(download),
		Start: info.Start, ClosedAt: closedAt, Chain: append(info.Chain[:0:0], info.Chain...),
		ProviderChain: append(info.ProviderChain[:0:0], info.ProviderChain...),
		Rule:          info.Rule, RulePayload: info.RulePayload, TransferWindows: windows, monitorEpoch: info.monitorEpoch}
}

// Freeze stream identity at tracker creation and detach each published copy.
// Neither caller metadata reuse nor snapshot readers may relabel byte windows.
func cloneTrackerMetadata(metadata *C.Metadata) *C.Metadata {
	if metadata != nil {
		metadata = metadata.Clone()
		metadata.SrcGeoIP = append(metadata.SrcGeoIP[:0:0], metadata.SrcGeoIP...)
		metadata.DstGeoIP = append(metadata.DstGeoIP[:0:0], metadata.DstGeoIP...)
		metadata.RoutePlanFallbackAdapters = append(metadata.RoutePlanFallbackAdapters[:0:0], metadata.RoutePlanFallbackAdapters...)
		metadata.RoutePlanFailedAdapters = append(metadata.RoutePlanFailedAdapters[:0:0], metadata.RoutePlanFailedAdapters...)
		// Observational copies retain wire facts, not live execution capabilities
		// or mutable socket-address pointers (none of these fields are JSON).
		metadata.RouteTemporaryAdmission, metadata.RoutePersistentAdmission = nil, nil
		metadata.RouteTransferTrialAdmission = nil
		metadata.RawSrcAddr, metadata.RawDstAddr = nil, nil
	}
	return metadata
}
