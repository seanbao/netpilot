package controlv1

import (
	contractv1 "github.com/seanbao/netpilot/internal/contract/gen/netpilot/v1"
	"github.com/seanbao/netpilot/internal/model"
)

func modelRuntimeTransfer(value *contractv1.RuntimeTransferObservation) *model.RuntimeTransferObservation {
	if value == nil {
		return nil
	}
	result := &model.RuntimeTransferObservation{NativeOwnerEpoch: value.GetNativeOwnerEpoch(), AttemptID: value.GetAttemptId()}
	// Leave an invalid empty collection for ordinary item rejection rather than
	// copying an oversized optional telemetry payload before Core validation.
	if len(value.GetWindows()) > model.MaxRuntimeTransferWindows {
		return result
	}
	for _, window := range value.GetWindows() {
		result.Windows = append(result.Windows, model.RuntimeTransferWindow{
			Sequence: window.GetSequence(), StartedUnixNS: window.GetStartedUnixNs(), ObservedUnixNS: window.GetObservedUnixNs(),
			ElapsedNS: window.GetElapsedNs(), UploadStartBytes: window.GetUploadStartBytes(), UploadEndBytes: window.GetUploadEndBytes(),
			DownloadStartBytes: window.GetDownloadStartBytes(), DownloadEndBytes: window.GetDownloadEndBytes(), Terminal: window.GetTerminal(),
		})
	}
	return result
}

func runtimeTransferMessage(value *model.RuntimeTransferObservation) *contractv1.RuntimeTransferObservation {
	if value == nil {
		return nil
	}
	result := &contractv1.RuntimeTransferObservation{NativeOwnerEpoch: value.NativeOwnerEpoch, AttemptId: value.AttemptID}
	for _, window := range value.Windows {
		result.Windows = append(result.Windows, &contractv1.RuntimeTransferWindow{
			Sequence: window.Sequence, StartedUnixNs: window.StartedUnixNS, ObservedUnixNs: window.ObservedUnixNS,
			ElapsedNs: window.ElapsedNS, UploadStartBytes: window.UploadStartBytes, UploadEndBytes: window.UploadEndBytes,
			DownloadStartBytes: window.DownloadStartBytes, DownloadEndBytes: window.DownloadEndBytes, Terminal: window.Terminal,
		})
	}
	return result
}
