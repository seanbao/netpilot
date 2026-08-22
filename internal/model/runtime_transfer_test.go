package model

import (
	"math"
	"strings"
	"testing"
)

func validTransferForTest() RuntimeObservation {
	return RuntimeObservation{State: "active", Network: "tcp", CreatedAt: 100, ObservedAt: 102, UploadBytes: 100, DownloadBytes: 1000,
		Transfer: &RuntimeTransferObservation{NativeOwnerEpoch: "rm1:" + strings.Repeat("a", 32) + ":1", AttemptID: strings.Repeat("b", 32) + ":1",
			Windows: []RuntimeTransferWindow{{Sequence: 1, StartedUnixNS: 100_000_000_001, ObservedUnixNS: 101_000_000_001, ElapsedNS: 1_000_000_000, UploadEndBytes: 100, DownloadEndBytes: 1000}}}}
}

func TestRuntimeTransferBoundsDoNotAdmitMalformedWindows(t *testing.T) {
	if err := ValidateRuntimeTransfer(validTransferForTest()); err != nil {
		t.Fatal(err)
	}
	for _, mutate := range []func(*RuntimeObservation){
		func(v *RuntimeObservation) { v.Transfer.Windows = nil },
		func(v *RuntimeObservation) { v.Transfer.Windows = make([]RuntimeTransferWindow, 9) },
		func(v *RuntimeObservation) { v.Transfer.AttemptID = strings.Repeat("b", 32) + ":18446744073709551616" },
		func(v *RuntimeObservation) {
			v.Transfer.NativeOwnerEpoch = "rm1:" + strings.Repeat("a", 32) + ":9223372036854775808"
		},
		func(v *RuntimeObservation) { v.Transfer.NativeOwnerEpoch = "rm1:" + strings.Repeat("0", 32) + ":1" },
		func(v *RuntimeObservation) { v.Transfer.Windows[0].ElapsedNS = 0 },
		func(v *RuntimeObservation) { v.Transfer.Windows[0].Sequence = -1 },
		func(v *RuntimeObservation) { v.Transfer.Windows[0].StartedUnixNS = 0 },
		func(v *RuntimeObservation) { v.Transfer.Windows[0].ObservedUnixNS = 99_000_000_000 },
		func(v *RuntimeObservation) { v.Transfer.Windows[0].UploadStartBytes = 101 },
		func(v *RuntimeObservation) { v.Transfer.Windows[0].DownloadEndBytes = 1001 },
		func(v *RuntimeObservation) { v.Transfer.Windows[0].DownloadStartBytes = -1 },
		func(v *RuntimeObservation) { v.CreatedAt = math.MaxInt64 },
		func(v *RuntimeObservation) { v.ObservedAt = 100 },
		func(v *RuntimeObservation) { v.Network = "" },
		func(v *RuntimeObservation) { v.Transfer.Windows[0].Terminal = true },
		func(v *RuntimeObservation) {
			w := v.Transfer.Windows[0]
			w.Sequence = 3
			v.Transfer.Windows = append(v.Transfer.Windows, w)
		},
	} {
		value := validTransferForTest()
		mutate(&value)
		if ValidateRuntimeTransfer(value) == nil {
			t.Fatalf("malformed raw transfer admitted: %+v", value)
		}
	}
	closed := validTransferForTest()
	closed.State, closed.ClosedAt, closed.Transfer.Windows[0].Terminal = "closed", 102, true
	if err := ValidateRuntimeTransfer(closed); err != nil {
		t.Fatal(err)
	}
	closed.DownloadBytes++
	if ValidateRuntimeTransfer(closed) == nil {
		t.Fatal("terminal capture failed to freeze totals")
	}
}
