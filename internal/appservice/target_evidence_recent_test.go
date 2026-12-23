package appservice

import (
	"bytes"
	"encoding/json"
	"fmt"
	"reflect"
	"testing"
	"time"
)

func TestRecentHistorySealedRowsRequireAllFieldsAndCurrentOwnership(t *testing.T) {
	store, err := newFileStore(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	svc, w, now := newOrdinaryObservationFixture(t, store)
	result, err := svc.ReportRuntimeOrdinaryTargetObservations(t.Context(), []RuntimeOrdinaryTargetObservationWitness{w}, time.UnixMilli(now))
	if err != nil || result.AcceptedCount != 1 {
		t.Fatal(result, err)
	}
	source := store.state.RuntimeTargetLearning
	image := store.coreState.evidence.Load()
	if image == nil || len(image.recent) != 1 {
		t.Fatal("expected a committed recent event")
	}
	original := source.RecentEvents[0]
	if original.OrdinaryObservation.UID == nil || len(original.AdapterChain) == 0 {
		t.Fatal("incomplete fixture")
	}
	check := func(t *testing.T, state *stateFile, wantReuse, valid bool) {
		t.Helper()
		matched := matchTargetEvidence(image, state)
		if (len(matched.image.recent) > 0 && matched.image.recent[0] != nil) != wantReuse {
			t.Fatal("incorrect row reuse")
		}
		if a, b := validateTargetLearningWithMatches(state, matched), validateRuntimeTargetLearningState(state); (a == nil) != valid || (b == nil) != valid {
			t.Fatalf("cached=%v full=%v", a, b)
		}
	}
	check(t, &store.state, true, true)
	for _, tc := range []struct {
		name   string
		change func(*stateFile)
		same   bool
	}{
		{"missing profile", func(s *stateFile) { delete(s.Profiles, w.source.Profile.ID) }, true},
		{"duplicate", func(s *stateFile) {
			s.RuntimeTargetLearning.RecentEvents = append(s.RuntimeTargetLearning.RecentEvents, original)
		}, true},
		{"cleared", func(s *stateFile) {
			d, _ := runtimeTargetDescriptor(original)
			s.RuntimeTargetLearning.OrdinaryClearBarriers = []runtimeOrdinaryTargetClearBarrier{{ProfileID: w.source.Profile.ID, Target: d.Identity, ClearedThroughUnixNS: original.StartedUnixNS}}
		}, true},
		{"corrupt hash", func(s *stateFile) {
			s.RuntimeTargetLearning.RecentEvents[0].OrdinaryObservation.Source.IdentitySHA256 = ""
		}, false},
		{"altered source", func(s *stateFile) {
			s.RuntimeTargetLearning.RecentEvents[0].OrdinaryObservation.Source.NetworkContext.DNSEpoch++
		}, false},
		{"expired window", func(s *stateFile) {
			s.RuntimeTargetLearning.RecentEvents[0].OrdinaryObservation.DiagnosticUntilUnixMS++
		}, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			state := cloneStateFile(store.state)
			tc.change(&state)
			check(t, &state, tc.same, false)
		})
	}
	detached := cloneRuntimeTargetLearning(source)
	*detached.RecentEvents[0].OrdinaryObservation.UID++
	detached.RecentEvents[0].AdapterChain[0] = "changed"
	if matchRecentEvents(detached.RecentEvents, image.recent)[0] != nil ||
		!reflect.DeepEqual(original, image.recent[0].event) || original.AdapterChain[0] == "changed" {
		t.Fatal("the sealed image shared mutable data or omitted a field")
	}
}

func TestRecentHistoryIndexRingEvictionAndRollback(t *testing.T) {
	dir := t.TempDir()
	store, err := newFileStore(dir)
	if err != nil {
		t.Fatal(err)
	}
	svc, w, now := newOrdinaryObservationFixture(t, store)
	send := func(start, count int) error {
		rows := make([]RuntimeOrdinaryTargetObservationWitness, count)
		for i := range rows {
			item := &ordinaryObservationTestWitness{live: true, source: w.source, facts: cloneOrdinaryFacts(w.facts)}
			item.facts.Event.AttemptID = fmt.Sprintf("ring-%03d", start+i)
			rows[i] = item
		}
		result, err := svc.ReportRuntimeOrdinaryTargetObservations(t.Context(), rows, time.UnixMilli(now))
		if err == nil && result.AcceptedCount != uint32(count) {
			t.Fatal(result)
		}
		if err != nil && len(result.Receipts) != 0 {
			t.Fatal("returned receipts for an uncommitted batch")
		}
		return err
	}
	if err := send(0, 256); err != nil {
		t.Fatal(err)
	}
	db := store.coreState.history.db
	prior := store.coreState.evidence.Load()
	if _, err := db.Exec(`CREATE TEMP TRIGGER block_delta BEFORE INSERT ON core_target_evidence BEGIN SELECT RAISE(ABORT,'blocked delta');END`); err != nil {
		t.Fatal(err)
	}
	if err := send(256, 1); err == nil || prior != store.coreState.evidence.Load() {
		t.Fatal("uncommitted cache publication", err)
	}
	if _, err := db.Exec("DROP TRIGGER block_delta"); err != nil {
		t.Fatal(err)
	}
	if err := send(256, 1); err != nil {
		t.Fatal(err)
	}
	for i, row := range store.coreState.evidence.Load().recent[:255] {
		if row != prior.recent[i+1] {
			t.Fatal("shifted row was rebuilt", i)
		}
	}
	if err := send(257, 1); err != nil {
		t.Fatal(err)
	}
	var rows int
	if err := db.QueryRow("SELECT COUNT(*) FROM core_target_evidence").Scan(&rows); err != nil || rows != 257 {
		t.Fatal(rows, err)
	}
	var header []byte
	if err := db.QueryRow("SELECT payload FROM core_business_state").Scan(&header); err != nil {
		t.Fatal(err)
	}
	var disk sqliteBusinessProjection
	if json.Unmarshal(header, &disk) != nil || disk.Index == nil || len(disk.Index.Recent) != 256 || disk.RuntimeTargetLearning.RecentEvents != nil || disk.RuntimeScopedTargetCache != nil {
		t.Fatal("bad recent-only index")
	}
	logical := disk.Index.logicalHeaderBytes(len(header))
	for _, row := range store.coreState.evidence.Load().recent {
		logical += len(row.payload)
	}
	original, err := encodeCoreBusinessState(store.state)
	if err != nil || logical != len(original) {
		t.Fatal("budget mismatch", logical, len(original), err)
	}
	current, err := store.coreState.Load()
	if err != nil {
		t.Fatal(err)
	}
	reencoded, err := encodeCoreBusinessState(current.state)
	if err != nil || !bytes.Equal(original, reencoded) {
		t.Fatal("not the same canonical history", err)
	}
	previous, err := store.coreState.LoadRecovery()
	if err != nil || previous.state.RuntimeTargetLearning.RecentEvents[0].AttemptID != "ring-001" || current.state.RuntimeTargetLearning.RecentEvents[0].AttemptID != "ring-002" {
		t.Fatal("generation ownership", err)
	}
}

func TestRecentTargetEventCloneAndCanonicalShape(t *testing.T) {
	_, w, _ := newOrdinaryObservationFixture(t, nil)
	event := w.facts.Event
	event.OrdinaryObservation = &RuntimeOrdinaryTargetObservationMetadata{UID: w.facts.UID, Source: w.source}
	for _, chain := range [][]string{nil, {}, {"a", "b"}} {
		event.AdapterChain = chain
		source := &runtimeTargetLearningState{RecentEvents: []RuntimeTargetEvent{event}}
		raw, err := json.Marshal(source)
		if err != nil {
			t.Fatal(err)
		}
		var want runtimeTargetLearningState
		if err := json.Unmarshal(raw, &want); err != nil {
			t.Fatal(err)
		}
		got := cloneRuntimeTargetLearning(source)
		if !reflect.DeepEqual(got, &want) {
			t.Fatal("typed clone changed the storage shape")
		}
		mutateScopedCacheLeaves(reflect.ValueOf(got))
		after, err := json.Marshal(source)
		if err != nil || !bytes.Equal(after, raw) {
			t.Fatal("cloned history aliases original", err)
		}
	}
}
