package appservice

import (
	"encoding/json"
	"os"
	"reflect"
	"strings"
	"testing"

	"github.com/seanbao/netpilot/internal/model"
	"github.com/seanbao/netpilot/internal/routing"
)

func TestTransferNativeMonotonicClockDoesNotRequireWallClockEquality(t *testing.T) {
	data, err := os.ReadFile("testdata/transfer-monotonic-native.json")
	if err != nil {
		t.Fatal(err)
	}
	var raw model.RuntimeObservation
	if err := json.Unmarshal(data, &raw); err != nil {
		t.Fatal(err)
	}
	if err := model.ValidateRuntimeTransfer(raw); err != nil {
		t.Fatal(err)
	}
	path := routing.BoundPathRef{Type: routing.PathTypeDirect, GraphGeneration: 1}
	stream := runtimeTargetTransferStream{Admission: runtimeTransferAdmission{
		Key:            runtimeTransferKey{owner: raw.Transfer.NativeOwnerEpoch, attempt: raw.Transfer.AttemptID},
		CatalogBinding: &routing.RouteObservedBinding{}, Target: routing.TargetDescriptor{Identity: routing.TargetIdentity{Protocol: routing.TargetTCP}},
		Path: path, AdapterChain: []string{"DIRECT"}, DestinationIP: "198.51.100.10"}, Last: &raw}
	s, ok := qualifyRuntimeTransferSample(&stream)
	if !ok || s.ElapsedNS == s.ObservedUnixNS-s.StartedUnixNS {
		t.Fatal("native clock regression fixture no longer exercises distinct clocks", s)
	}
	if !validRuntimeTransferSampleDuration(s) {
		t.Fatal("legitimate native monotonic interval rejected")
	}
	for _, elapsed := range []int64{0, -1, defaultTransferMinElapsedNS - 1, defaultTransferDecisionTTLMS*1_000_000 + 1} {
		bad := s
		bad.ElapsedNS = elapsed
		if validRuntimeTransferSampleDuration(bad) {
			t.Fatal("unbounded interval accepted", elapsed)
		}
	}
	item := runtimeTransferDecision{RetiredAtUnixMS: s.StartedUnixNS/1_000_000 - 1000, ValidUntilUnixMS: s.ObservedUnixNS/1_000_000 + 300_000,
		Samples: []runtimeTransferSample{{StreamSHA256: "sha256:" + strings.Repeat("a", 64), Path: path, AdapterChain: s.AdapterChain, RequestedAddress: s.RequestedAddress, ObservedUnixNS: s.StartedUnixNS - 2_000_000_000}}}
	if !validTransferContinuationSample(item, runtimeTransferReviewSample{AdmissionUnixNS: s.StartedUnixNS - 1_000_000, Sample: s}) {
		t.Fatal("real sample cannot enter continuing review")
	}
}

func TestTransferMonotonicDurationPersistsWithoutRewritingMeasuredRate(t *testing.T) {
	store, err := newFileStore(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	svc, _, _, _, _ := catalogTransferSamples(t, store, 0, false, func(raw *model.RuntimeObservation) {
		// Clock readings are sampled separately in the native producer.
		for i := range raw.Transfer.Windows {
			raw.Transfer.Windows[i].ElapsedNS += 17
		}
	})
	defer svc.Close()
	value := store.state.RuntimeTargetLearning
	if len(value.TransferDecisions) != 1 || len(value.TransferDecisions[0].Samples) != 3 {
		t.Fatal("measured samples were dropped")
	}
	for _, s := range value.TransferDecisions[0].Samples {
		if s.ElapsedNS != 3_000_000_051 || transferSampleRate(s) != 255999 {
			t.Fatal("monotonic duration or measured rate rewritten", s)
		}
	}
	loaded, err := store.coreState.Load()
	if err != nil || !reflect.DeepEqual(value.TransferDecisions, loaded.state.RuntimeTargetLearning.TransferDecisions) {
		t.Fatal("native clock offsets could not survive SQLite load", err)
	}
}
