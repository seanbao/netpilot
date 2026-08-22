package model

import (
	"errors"
	"math"
	"regexp"
	"strconv"
	"strings"
)

const MaxRuntimeTransferWindows = 8

// RuntimeTransferObservation is raw telemetry, not admitted target learning.
// NativeOwnerEpoch and AttemptID refer to the selected dial's settled event.
type RuntimeTransferObservation struct {
	NativeOwnerEpoch string                  `json:"native_owner_epoch"`
	AttemptID        string                  `json:"attempt_id"`
	Windows          []RuntimeTransferWindow `json:"windows"`
}

type RuntimeTransferWindow struct {
	Sequence           int64 `json:"sequence"`
	StartedUnixNS      int64 `json:"started_unix_ns"`
	ObservedUnixNS     int64 `json:"observed_unix_ns"`
	ElapsedNS          int64 `json:"elapsed_ns"`
	UploadStartBytes   int64 `json:"upload_start_bytes"`
	UploadEndBytes     int64 `json:"upload_end_bytes"`
	DownloadStartBytes int64 `json:"download_start_bytes"`
	DownloadEndBytes   int64 `json:"download_end_bytes"`
	Terminal           bool  `json:"terminal"`
}

var nativeTransferAttemptPattern = regexp.MustCompile(`^[0-9a-f]{32}:([1-9][0-9]{0,19})$`)
var nativeTransferOwnerPattern = regexp.MustCompile(`^rm1:([0-9a-f]{32}):([1-9][0-9]{0,18})$`)

func CloneRuntimeTransferObservation(value *RuntimeTransferObservation) *RuntimeTransferObservation {
	if value == nil {
		return nil
	}
	clone := *value
	clone.Windows = append([]RuntimeTransferWindow(nil), value.Windows...)
	return &clone
}

// ValidateRuntimeTransfer checks storage/wire shape and counters only. It cannot
// establish that the linked native event was admitted for this profile or scope.
func ValidateRuntimeTransfer(observation RuntimeObservation) error {
	value := observation.Transfer
	if value == nil {
		return nil
	}
	invalid := errors.New("invalid runtime transfer observation")
	if len(value.AttemptID) > 53 || len(value.NativeOwnerEpoch) > 56 || len(value.Windows) == 0 || len(value.Windows) > MaxRuntimeTransferWindows {
		return invalid
	}
	attempt := nativeTransferAttemptPattern.FindStringSubmatch(value.AttemptID)
	owner := nativeTransferOwnerPattern.FindStringSubmatch(value.NativeOwnerEpoch)
	if attempt == nil || owner == nil || owner[1] == strings.Repeat("0", 32) {
		return invalid
	}
	if _, err := strconv.ParseUint(attempt[1], 10, 64); err != nil {
		return invalid
	}
	if _, err := strconv.ParseInt(owner[2], 10, 64); err != nil {
		return invalid
	}
	if observation.CreatedAt <= 0 || observation.ObservedAt <= 0 || (observation.Network != "tcp" && observation.Network != "udp") {
		return invalid
	}
	for index, window := range value.Windows {
		if window.Sequence <= 0 || window.StartedUnixNS <= 0 || window.ObservedUnixNS <= window.StartedUnixNS || window.ElapsedNS <= 0 ||
			window.UploadStartBytes < 0 || window.UploadEndBytes < window.UploadStartBytes || window.UploadEndBytes > observation.UploadBytes ||
			window.DownloadStartBytes < 0 || window.DownloadEndBytes < window.DownloadStartBytes || window.DownloadEndBytes > observation.DownloadBytes ||
			window.StartedUnixNS/1_000_000_000 < observation.CreatedAt || window.ObservedUnixNS/1_000_000_000 > observation.ObservedAt {
			return invalid
		}
		if window.Terminal && (observation.State != "closed" || index != len(value.Windows)-1 ||
			window.ObservedUnixNS/1_000_000_000 > observation.ClosedAt ||
			window.UploadEndBytes != observation.UploadBytes || window.DownloadEndBytes != observation.DownloadBytes) {
			return invalid
		}
		if index > 0 {
			previous := value.Windows[index-1]
			if previous.Sequence == math.MaxInt64 || window.Sequence != previous.Sequence+1 ||
				window.StartedUnixNS != previous.ObservedUnixNS || window.UploadStartBytes != previous.UploadEndBytes ||
				window.DownloadStartBytes != previous.DownloadEndBytes {
				return invalid
			}
		}
	}
	return nil
}
