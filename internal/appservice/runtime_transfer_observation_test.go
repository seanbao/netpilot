package appservice

import (
	"context"
	"database/sql"
	"encoding/json"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/seanbao/netpilot/internal/model"
)

func transferObservationFixture() model.RuntimeObservation {
	const start = int64(1_700_000_000_123_456_789)
	return model.RuntimeObservation{ID: "transfer-flow", State: "active", Network: "tcp", Host: "download.example",
		Destination: "198.51.100.1:443", Rule: "RULE-SET,downloads", Outbound: "group", OutboundType: "proxy", Chain: []string{"leaf", "group"},
		CreatedAt: start / 1_000_000_000, ObservedAt: start/1_000_000_000 + 2, UploadBytes: 100, DownloadBytes: 1000,
		Transfer: &model.RuntimeTransferObservation{NativeOwnerEpoch: "rm1:" + strings.Repeat("a", 32) + ":9007199254740993",
			AttemptID: strings.Repeat("b", 32) + ":18446744073709551615", Windows: []model.RuntimeTransferWindow{{
				Sequence: 1, StartedUnixNS: start, ObservedUnixNS: start + 1_000_000_000, ElapsedNS: 1_000_000_000,
				UploadEndBytes: 100, DownloadEndBytes: 1000,
			}}}}
}

func TestRuntimeTransferReportPreservesIdentityAndRejectsEquivocation(t *testing.T) {
	svc, profileID := runtimeEvidenceServiceForTest(t)
	defer svc.Close()
	report := func(value model.RuntimeObservation) *model.ReportRuntimeObservationsResult {
		t.Helper()
		result, err := reportRuntimeObservationsWithEvidenceForTest(svc, context.Background(), model.ReportRuntimeObservationRequest{ProfileID: profileID, Observations: []model.RuntimeObservation{value}})
		if err != nil {
			t.Fatal(err)
		}
		return result
	}
	first := transferObservationFixture()
	if got := report(first); got.AcceptedCount != 1 {
		t.Fatalf("raw transfer was not accepted: %+v", got)
	}
	if got := report(first); got.DuplicateCount != 1 {
		t.Fatal("same window was counted again")
	}
	for _, mutate := range []func(*model.RuntimeObservation){
		func(v *model.RuntimeObservation) { v.Transfer.AttemptID = strings.Repeat("c", 32) + ":1" },
		func(v *model.RuntimeObservation) {
			v.Transfer.NativeOwnerEpoch = "rm1:" + strings.Repeat("c", 32) + ":1"
		},
		func(v *model.RuntimeObservation) { v.Transfer.Windows[0].ElapsedNS++ },
		func(v *model.RuntimeObservation) { v.Transfer.Windows[0].DownloadStartBytes++ },
		func(v *model.RuntimeObservation) { v.Host = "other.example" },
		func(v *model.RuntimeObservation) { v.Chain[0] = "different-leaf" },
		func(v *model.RuntimeObservation) { v.Transfer.Windows[0].Sequence = 0 },
		func(v *model.RuntimeObservation) { v.Transfer.Windows[0].Terminal = true },
	} {
		candidate := cloneRuntimeObservations([]model.RuntimeObservation{first})[0]
		mutate(&candidate)
		if got := report(candidate); got.IgnoredCount != 1 || got.AcceptedCount != 0 {
			t.Fatalf("conflicting or malformed transfer changed history: %+v", got)
		}
	}
	// A missed interval is retained as a sequence gap, never zero progress.
	next := cloneRuntimeObservations([]model.RuntimeObservation{first})[0]
	next.ObservedAt += 10
	next.DownloadBytes = 3000
	w := &next.Transfer.Windows[0]
	w.Sequence = 8
	w.StartedUnixNS += 8_000_000_000
	w.ObservedUnixNS += 8_000_000_000
	w.UploadStartBytes = 100
	w.DownloadStartBytes, w.DownloadEndBytes = 2500, 3000
	if got := report(next); got.AcceptedCount != 1 {
		t.Fatal("bounded retained-prefix loss was rejected")
	}
	if got := report(first); got.IgnoredCount != 1 {
		t.Fatal("old windows returned after newer capture")
	}
	missing := next
	missing.Transfer = nil
	missing.ObservedAt++
	missing.DownloadBytes++
	got := report(missing)
	if got.AcceptedCount != 1 || !reflect.DeepEqual(got.RuntimeConfig.Observations[0].Transfer, next.Transfer) {
		t.Fatal("missing telemetry erased or refreshed the last measured windows")
	}
	if len(got.RuntimeConfig.MetricSamples) != 0 || len(got.RuntimeConfig.DecisionCache) != 0 {
		t.Fatal("raw window storage created metric/path learning without native event admission")
	}
}

func TestRuntimeTransferCoreReportReadPageAndRestartOwnTheirData(t *testing.T) {
	directory := t.TempDir()
	store, err := newFileStore(directory)
	if err != nil {
		t.Fatal(err)
	}
	svc := newServiceWithStore(store)
	defer svc.Close()
	profile, err := svc.SaveProfile(context.Background(), model.ImportProfileRequest{SourceName: "transfer.yaml", Content: "mode: rule\nproxies: []\nproxy-groups: []\nrules:\n  - MATCH,DIRECT\n"})
	if err != nil {
		t.Fatal(err)
	}
	upsertRuntimePolicyForTest(t, svc, profile.ID, model.RuntimePolicy{Enabled: true, LogLevel: "info"})
	value := transferObservationFixture()
	value.State, value.ClosedAt, value.Transfer.Windows[0].Terminal = "closed", value.ObservedAt, true
	req := withRuntimeObservationReportProvenanceForTest(svc, model.ReportRuntimeObservationRequest{ProfileID: profile.ID, Observations: []model.RuntimeObservation{value}})
	result, err := svc.ReportRuntimeObservationsWithEvidence(context.Background(), req)
	if err != nil || result.AcceptedCount != 1 {
		t.Fatalf("report: %v %+v", err, result)
	}
	want := model.CloneRuntimeTransferObservation(value.Transfer)
	req.Observations[0].Transfer.Windows[0].DownloadEndBytes = 99999
	result.RuntimeConfig.Observations[0].Transfer.AttemptID = "caller-changed"
	if err := svc.Flush(context.Background()); err != nil {
		t.Fatal(err)
	}
	owner := model.RuntimeEvidenceOwner{ProfileID: profile.ID, TunnelSession: req.Provenance.TunnelSession, TunnelArtifact: req.Provenance.TunnelArtifact}
	page, err := svc.ListRuntimeObservationPage(context.Background(), model.RuntimeObservationPageRequest{Owner: &owner, PageSize: 8}, time.Now())
	if err != nil || len(page.Observations) != 1 || !reflect.DeepEqual(page.Observations[0].Transfer, want) {
		t.Fatalf("page: %+v %v", page, err)
	}
	page.Observations[0].Transfer.Windows[0].ElapsedNS = 999
	// A separate view and persisted reopen must both retain the original bytes.
	config, err := svc.RuntimeConfig(context.Background(), model.ListRuntimeConfigRequest{ProfileID: profile.ID})
	if err != nil || !reflect.DeepEqual(config.Observations[0].Transfer, want) {
		t.Fatal("query alias reached Core", err)
	}
	if err := svc.Close(); err != nil {
		t.Fatal(err)
	}
	reopened, err := newFileStore(directory)
	if err != nil {
		t.Fatal(err)
	}
	reloaded := newServiceWithStore(reopened)
	defer reloaded.Close()
	config, err = reloaded.RuntimeConfig(context.Background(), model.ListRuntimeConfigRequest{ProfileID: profile.ID})
	if err != nil || len(config.Observations) != 1 || !reflect.DeepEqual(config.Observations[0].Transfer, want) {
		t.Fatal("restart lost exact raw transfer", err)
	}
}

func TestRuntimeTransferHistoryV4MigrationPreservesExistingPayloadAndRejectsCorruptWindows(t *testing.T) {
	_, profileID, version, owner, now := runtimeObservationPageFixture(t)
	legacy := runtimeObservationPageRecord(owner, model.RuntimeEvidenceProducerConnectionMonitor, 1, "old-transferless", now.Unix())
	ref := mustRuntimeHistoryReferenceForTest(t)
	directory := t.TempDir()
	history, err := newSQLiteRuntimeHistoryStore(directory)
	if err != nil {
		t.Fatal(err)
	}
	if err := history.Initialize(ref, runtimeHistorySnapshot{Profiles: map[string]runtimeHistoryProfile{profileID: {Observations: []model.RuntimeObservation{legacy}}}}, version); err != nil {
		t.Fatal(err)
	}
	var before []byte
	if err := history.db.QueryRow("SELECT payload FROM runtime_history_observations").Scan(&before); err != nil {
		t.Fatal(err)
	}
	if _, err := history.db.Exec("PRAGMA user_version = 4"); err != nil {
		t.Fatal(err)
	}
	if err := history.Close(); err != nil {
		t.Fatal(err)
	}
	history, err = newSQLiteRuntimeHistoryStore(directory)
	if err != nil {
		t.Fatal(err)
	}
	defer history.Close()
	assertSQLiteSchemaVersionForTest(t, history.db, runtimeHistoryDatabaseSchemaVersion)
	var after []byte
	if err := history.db.QueryRow("SELECT payload FROM runtime_history_observations").Scan(&after); err != nil {
		t.Fatal(err)
	}
	if string(before) != string(after) {
		t.Fatal("payload migration rewrote legacy observation bytes")
	}
	loaded, loadedVersion, err := history.Load(ref)
	if err != nil || loadedVersion != version || !reflect.DeepEqual(loaded.Profiles[profileID].Observations[0], legacy) {
		t.Fatal("migration changed old record or state version", err)
	}
	bad := transferObservationFixture()
	bad.Transfer.Windows[0].ElapsedNS = 0
	payload, err := json.Marshal(bad)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := history.db.Exec("UPDATE runtime_history_observations SET payload = ?", payload); err != nil {
		t.Fatal(err)
	}
	if _, _, err := history.Load(ref); err == nil {
		t.Fatal("invalid stored transfer became readable evidence")
	}
}

func TestRuntimeTransferMigrationDoesNotRepairMissingCurrentObjects(t *testing.T) {
	directory := t.TempDir()
	db, err := sql.Open("sqlite3", filepath.Join(directory, runtimeHistoryDatabaseName))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec("PRAGMA user_version = 5"); err != nil {
		t.Fatal(err)
	}
	db.Close()
	if _, err := newSQLiteRuntimeHistoryStore(directory); err == nil {
		t.Fatal("incomplete current schema was repaired")
	}
}

func TestRuntimeTransferTerminalRecoveryRequiresExactImmutableOverlap(t *testing.T) {
	base := transferObservationFixture()
	first := base.Transfer.Windows[0]
	for index := int64(1); index < 4; index++ {
		window := first
		window.Sequence += index
		window.StartedUnixNS += index * first.ElapsedNS
		window.ObservedUnixNS += index * first.ElapsedNS
		window.UploadStartBytes, window.UploadEndBytes = index*100, (index+1)*100
		window.DownloadStartBytes, window.DownloadEndBytes = index*1000, (index+1)*1000
		base.Transfer.Windows = append(base.Transfer.Windows, window)
	}
	base.Transfer.Windows[3].Terminal, base.State = true, "closed"
	base.UploadBytes, base.DownloadBytes = 400, 4000
	previous := cloneRuntimeObservations([]model.RuntimeObservation{base})[0]
	previous.State = "active"
	previous.Transfer.Windows = previous.Transfer.Windows[2:3]
	previous.UploadBytes, previous.DownloadBytes = 300, 3000
	if runtimeTransferRegresses(previous, base) {
		t.Fatal("advancing exact terminal recovery was treated as a regression")
	}
	for name, change := range map[string]func(*model.RuntimeTransferWindow){
		"sequence":       func(w *model.RuntimeTransferWindow) { w.Sequence-- },
		"started":        func(w *model.RuntimeTransferWindow) { w.StartedUnixNS++ },
		"observed":       func(w *model.RuntimeTransferWindow) { w.ObservedUnixNS++ },
		"elapsed":        func(w *model.RuntimeTransferWindow) { w.ElapsedNS++ },
		"upload_start":   func(w *model.RuntimeTransferWindow) { w.UploadStartBytes++ },
		"upload_end":     func(w *model.RuntimeTransferWindow) { w.UploadEndBytes++ },
		"download_start": func(w *model.RuntimeTransferWindow) { w.DownloadStartBytes++ },
		"download_end":   func(w *model.RuntimeTransferWindow) { w.DownloadEndBytes++ },
		"terminal":       func(w *model.RuntimeTransferWindow) { w.Terminal = true },
	} {
		t.Run(name, func(t *testing.T) {
			next := cloneRuntimeObservations([]model.RuntimeObservation{base})[0]
			change(&next.Transfer.Windows[2])
			if !runtimeTransferRegresses(previous, next) {
				t.Fatal("changed immutable overlap was admitted")
			}
		})
	}
}
