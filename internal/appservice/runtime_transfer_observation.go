package appservice

import (
	"math"
	"reflect"

	"github.com/seanbao/netpilot/internal/model"
)

// Transfer windows are immutable observations. This is a custody check for raw
// history, not target-event admission or permission to use them in routing.
func runtimeTransferRegresses(previous, next model.RuntimeObservation) bool {
	old, current := previous.Transfer, next.Transfer
	if current == nil {
		return old != nil // merge retains previous facts when the producer omits new samples.
	}
	if old == nil {
		return false
	}
	if old.AttemptID != current.AttemptID || old.NativeOwnerEpoch != current.NativeOwnerEpoch ||
		previous.Host != next.Host || previous.Destination != next.Destination || previous.Rule != next.Rule ||
		previous.Outbound != next.Outbound || previous.OutboundType != next.OutboundType || !reflect.DeepEqual(previous.Chain, next.Chain) {
		return true
	}
	if len(old.Windows) == 0 || len(current.Windows) == 0 {
		return true
	}
	oldFirst, oldLast := old.Windows[0], old.Windows[len(old.Windows)-1]
	first, last := current.Windows[0], current.Windows[len(current.Windows)-1]
	// Only an advancing terminal carrier may recover earlier real windows
	// lost by observation delivery. Ordinary/old carriers cannot move history
	// backwards. The immutable overlap and cross-window boundaries below still
	// apply; this never reconstructs an interval from aggregate counters.
	if last.Sequence < oldLast.Sequence || first.Sequence < oldFirst.Sequence &&
		(!last.Terminal || last.Sequence <= oldLast.Sequence) {
		return true
	}
	if _, valid := runtimeTransferWindowUnion(old.Windows, current.Windows); !valid {
		return true
	}
	if oldLast.Terminal && (last.Sequence != oldLast.Sequence || previous.UploadBytes != next.UploadBytes || previous.DownloadBytes != next.DownloadBytes) {
		return true
	}
	return false
}

// Both inputs are bounded real observation carriers. The temporary union is
// at most sixteen windows; callers retain only the existing last-eight view.
// Gaps remain gaps and every overlapping immutable field must match exactly.
func runtimeTransferWindowUnion(previous, incoming []model.RuntimeTransferWindow) ([]model.RuntimeTransferWindow, bool) {
	if len(previous) > model.MaxRuntimeTransferWindows || len(incoming) > model.MaxRuntimeTransferWindows {
		return nil, false
	}
	joined := make([]model.RuntimeTransferWindow, 0, len(previous)+len(incoming))
	for i, j := 0, 0; i < len(previous) || j < len(incoming); {
		var window model.RuntimeTransferWindow
		switch {
		case j == len(incoming) || i < len(previous) && previous[i].Sequence < incoming[j].Sequence:
			window = previous[i]
			i++
		case i == len(previous) || incoming[j].Sequence < previous[i].Sequence:
			window = incoming[j]
			j++
		default:
			if previous[i] != incoming[j] {
				return nil, false
			}
			window = previous[i]
			i++
			j++
		}
		if len(joined) > 0 {
			known := joined[len(joined)-1]
			if known.Terminal || window.Sequence <= known.Sequence || window.StartedUnixNS < known.ObservedUnixNS ||
				window.UploadStartBytes < known.UploadEndBytes || window.DownloadStartBytes < known.DownloadEndBytes {
				return nil, false
			}
			if known.Sequence != math.MaxInt64 && window.Sequence == known.Sequence+1 &&
				(window.StartedUnixNS != known.ObservedUnixNS || window.UploadStartBytes != known.UploadEndBytes || window.DownloadStartBytes != known.DownloadEndBytes) {
				return nil, false
			}
		}
		joined = append(joined, window)
	}
	return joined, true
}
