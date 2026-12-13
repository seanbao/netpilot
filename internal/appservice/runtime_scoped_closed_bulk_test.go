package appservice

import (
	"reflect"
	"testing"
	"time"

	"github.com/seanbao/netpilot/internal/model"
	"github.com/seanbao/netpilot/internal/routing"
)

func TestScopedClosedBulkAccountsForEntireLiveStream(t *testing.T) {
	const start = int64(10 * time.Second)
	newStream := func() *runtimeTargetTransferStream {
		a := runtimeTransferAdmission{Key: runtimeTransferKey{owner: "native", attempt: "one"}, Target: routing.TargetDescriptor{Identity: routing.TargetIdentity{Protocol: routing.TargetTCP}}, CatalogBinding: &routing.RouteObservedBinding{}, AdapterChain: []string{"DIRECT"}}
		s := &runtimeTargetTransferStream{Admission: a, Last: &model.RuntimeObservation{State: "closed", Transfer: &model.RuntimeTransferObservation{}}}
		at, bytes := start, int64(0)
		for i, dt := range []int64{1_050_000_000, 1_010_000_000, 150_000_000} {
			w := model.RuntimeTransferWindow{Sequence: int64(i + 1), StartedUnixNS: at, ObservedUnixNS: at + dt, ElapsedNS: dt, Terminal: i == 2, UploadStartBytes: 32, UploadEndBytes: 32, DownloadStartBytes: bytes, DownloadEndBytes: bytes + (8 << 20)}
			if i == 0 {
				w.UploadStartBytes = 0
			}
			s.Last.Transfer.Windows = append(s.Last.Transfer.Windows, w)
			at, bytes = w.ObservedUnixNS, w.DownloadEndBytes
		}
		s.Progress = runtimeTargetTransferProgress{Windows: 3, UploadBytes: 32, DownloadBytes: bytes, ElapsedNS: at - start, Terminal: true}
		return s
	}
	s := newStream()
	facts := RuntimeEnhancementTargetOutcome{Kind: "transport_closed", ClosedBulkProgress: true, UploadBytes: 32, DownloadBytes: 24 << 20}
	whole, ok := qualifyScopedClosedBulk(s, facts)
	if !ok || !whole.ClosedBulk || whole.StartedUnixNS != start || whole.ObservedUnixNS != start+2_210_000_000 || whole.ElapsedNS != 2_210_000_000 || whole.DownloadBytes != 24<<20 || whole.Windows != 3 {
		t.Fatal("whole-flow measured bytes/time were lost", whole)
	}
	for _, name := range []string{"missing-prefix", "tiny-total", "short", "nonterminal", "idle-tail", "delayed-inactive-first", "long-lived", "wrong-protocol", "no-native-close", "failed-close", "wrong-counters", "no-catalog"} {
		row := newStream()
		actual := facts
		switch name {
		case "no-native-close":
			actual.ClosedBulkProgress = false
		case "failed-close":
			actual.CloseFailed = true
		case "wrong-counters":
			actual.DownloadBytes--
		case "wrong-protocol":
			row.Admission.Target.Identity.Protocol = routing.TargetUDP
		case "no-catalog":
			row.Admission.CatalogBinding = nil
		case "missing-prefix":
			row.Progress.MissingWindows = true
		case "tiny-total":
			row.Progress.DownloadBytes = 8<<20 - 1
		case "short":
			row.Progress.ElapsedNS = closedBulkMinElapsedNS - 1
		case "nonterminal":
			row.Last.Transfer.Windows[2].Terminal = false
		case "idle-tail":
			tail := &row.Last.Transfer.Windows[2]
			tail.DownloadEndBytes = tail.DownloadStartBytes
			tail.ElapsedNS = 600_000_000
		case "delayed-inactive-first":
			row.Last.Transfer.Windows[0].DownloadEndBytes = 1024
		case "long-lived":
			row.Progress.ElapsedNS = int64(6 * time.Second)
		}
		if _, ok := qualifyScopedClosedBulk(row, actual); ok {
			t.Fatal("accepted", name)
		}
	}
	old := whole
	old.ClosedBulk = false
	if validRuntimeTransferSampleDuration(old) {
		t.Fatal("unmarked sub-three-second history claimed a measured early completion")
	}

	dir := t.TempDir()
	store, err := newFileStore(dir)
	if err != nil {
		t.Fatal(err)
	}
	svc, _, _, _, _ := catalogTransferSamples(t, store, 0, false, nil)
	base := store.state.RuntimeTargetLearning.TransferDecisions[0].Samples
	// This is a storage compatibility check. Preserve all prior opaque
	// identities and leave two established legacy window samples unchanged.
	updated := base[0]
	updated.ClosedBulk, updated.DownloadBytes, updated.ElapsedNS, updated.Windows = true, whole.DownloadBytes, whole.ElapsedNS, whole.Windows
	updated.ObservedUnixNS = updated.StartedUnixNS + updated.ElapsedNS
	base[0] = updated
	if err := validateRuntimeTransferDecisions(store.state.RuntimeTargetLearning); err != nil {
		t.Fatal(err)
	}
	store.mu.Lock()
	err = store.saveLocked()
	store.mu.Unlock()
	if err != nil {
		t.Fatal(err)
	}
	if err := svc.Close(); err != nil {
		t.Fatal(err)
	}
	reopened, err := newFileStore(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer newServiceWithStore(reopened).Close()
	got := reopened.state.RuntimeTargetLearning.TransferDecisions[0].Samples
	if !reflect.DeepEqual(base, got) || got[1].ClosedBulk || !got[0].ClosedBulk {
		t.Fatal("mixed old/new measured samples changed across restart")
	}
}
