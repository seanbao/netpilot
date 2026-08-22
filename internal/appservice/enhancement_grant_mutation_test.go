package appservice

import (
	"bytes"
	"context"
	"encoding/json"
	"math"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/seanbao/netpilot/internal/model"
)

func TestEnhancementGrantJournalCommandsCannotSupplyNativeOrDesiredFacts(t *testing.T) {
	h := "sha256:" + strings.Repeat("a", 64)
	p := confirmEnhancementGrantMutationPayload{ExpectedCollectionRevision: h, ExpectedSlotRevision: h, ProfileID: "profile",
		ReviewID: "egrp1:" + strings.Repeat("b", 32), ReviewSHA256: h}
	raw, _ := json.Marshal(p)
	canonical, _, handled, err := canonicalEnhancementGrantMutationPayload(CoreMutationConfirmEnhancementGrant, raw)
	if err != nil || !handled || !bytes.Equal(canonical, raw) {
		t.Fatal("current exact reference command was rejected")
	}
	for name, bad := range map[string][]byte{
		"native_capture":      append(append([]byte{}, raw[:len(raw)-1]...), []byte(`,"capture":{"complete":true}}`)...),
		"desired_record":      append(append([]byte{}, raw[:len(raw)-1]...), []byte(`,"record":{"origin":"explicit_review_confirm"}}`)...),
		"permission_override": append(append([]byte{}, raw[:len(raw)-1]...), []byte(`,"permissions":{"hedge":true}}`)...),
		"all_rules":           append(append([]byte{}, raw[:len(raw)-1]...), []byte(`,"scope":"all_rules"}`)...),
		"duplicate":           append(append([]byte{}, raw[:len(raw)-1]...), []byte(`,"profile_id":"profile"}`)...),
		"missing":             []byte(`{"profile_id":"profile"}`),
		"trailing":            append(append([]byte{}, raw...), []byte(`{}`)...),
		"whitespace_shape":    append([]byte(" "), raw...),
	} {
		t.Run(name, func(t *testing.T) {
			if _, _, handled, err := canonicalEnhancementGrantMutationPayload(CoreMutationConfirmEnhancementGrant, bad); !handled || err == nil {
				t.Fatal("non-current reference shape was accepted")
			}
		})
	}
}

func TestEnhancementGrantJournalConfirmMissingLiveLeaseRejectsAndReplays(t *testing.T) {
	s, id, _ := enhancementFixtureService(t, false)
	store := s.stateStore()
	before := cloneEnhancementGrants(store.state.EnhancementGrants)
	h := "sha256:" + strings.Repeat("a", 64)
	p := confirmEnhancementGrantMutationPayload{ExpectedCollectionRevision: enhancementGrantCollectionRevision(before, store.version.Lineage),
		ExpectedSlotRevision: h, ProfileID: id, ReviewID: "egrp1:" + strings.Repeat("b", 32), ReviewSHA256: h}
	now := time.Now()
	command := mutationRequestForTest(t, now, 51001, CoreMutationConfirmEnhancementGrant, p)
	first := executeMutationForTest(t, s, command, now)
	if first.State != MutationStateRejectedTerminal || !reflect.DeepEqual(before, store.state.EnhancementGrants) {
		t.Fatal("missing process-local review changed desired permissions")
	}
	again := executeMutationForTest(t, s, command, now.Add(time.Millisecond))
	if !again.Replayed || again.State != MutationStateRejectedTerminal || !reflect.DeepEqual(before, store.state.EnhancementGrants) {
		t.Fatal("terminal missing-lease rejection was not safely replayed")
	}
}

func TestEnhancementGrantJournalRevokeUsesExactDesiredCASAndSQLiteReplay(t *testing.T) {
	s, id, dir := enhancementFixtureService(t, true)
	record := seedEnhancementStorageFixture(t, s, id) // Desired-only storage seed; revocation needs no native authority.
	store := s.stateStore()
	before := cloneEnhancementGrants(store.state.EnhancementGrants)
	scope := enhancementGrantScopeSHA256(record.Scope)
	p := revokeEnhancementGrantMutationPayload{ExpectedCollectionRevision: enhancementGrantCollectionRevision(before, store.version.Lineage),
		ExpectedRecordRevision: record.Revision, ExpectedRecordSHA256: record.IdentitySHA256,
		ExpectedSlotRevision: enhancementGrantSlotRevision(before, store.version.Lineage, id, scope), ProfileID: id, RecordID: record.ID}
	now := time.Now().Add(time.Millisecond)
	for i, mutate := range []func(*revokeEnhancementGrantMutationPayload){
		func(p *revokeEnhancementGrantMutationPayload) {
			p.ExpectedCollectionRevision = "sha256:" + strings.Repeat("f", 64)
		},
		func(p *revokeEnhancementGrantMutationPayload) {
			p.ExpectedSlotRevision = "sha256:" + strings.Repeat("f", 64)
		},
		func(p *revokeEnhancementGrantMutationPayload) { p.ExpectedRecordRevision++ },
		func(p *revokeEnhancementGrantMutationPayload) {
			p.ExpectedRecordSHA256 = "sha256:" + strings.Repeat("f", 64)
		},
		func(p *revokeEnhancementGrantMutationPayload) { p.RecordID += "-different" },
	} {
		bad := p
		mutate(&bad)
		command := mutationRequestForTest(t, now, 51010+i, CoreMutationRevokeEnhancementGrant, bad)
		outcome := executeMutationForTest(t, s, command, now)
		if outcome.State != MutationStateRejectedTerminal || !reflect.DeepEqual(before, store.state.EnhancementGrants) {
			t.Fatal("stale desired fence revoked or changed record provenance")
		}
	}
	command := mutationRequestForTest(t, now, 51020, CoreMutationRevokeEnhancementGrant, p)
	outcome := executeMutationForTest(t, s, command, now)
	if outcome.State != MutationStateCommitted || outcome.EnhancementGrant == nil || outcome.EnhancementGrant.State != model.EnhancementGrantRevoked ||
		len(outcome.Result) > maxMutationResultBytes || bytes.Contains(outcome.Result, []byte("native")) || bytes.Contains(outcome.Result, []byte("executable")) {
		t.Fatal("revocation did not issue a bounded desired-only receipt")
	}
	slot := store.state.EnhancementGrants.Slots[0]
	if slot.State != model.EnhancementGrantRevoked || slot.Revision <= before.Slots[0].Revision || !reflect.DeepEqual(record, *slot.Record) {
		t.Fatal("revocation changed immutable record or failed to advance tombstone")
	}
	installed := cloneEnhancementGrants(store.state.EnhancementGrants)
	if err := s.Close(); err != nil {
		t.Fatal(err)
	}
	reopened, err := newFileStore(dir)
	if err != nil {
		t.Fatal(err)
	}
	resumed := newServiceWithStore(reopened)
	defer resumed.Close()
	again := executeMutationForTest(t, resumed, command, now.Add(time.Millisecond))
	if !again.Replayed || again.State != MutationStateCommitted || !bytes.Equal(again.Result, outcome.Result) ||
		!reflect.DeepEqual(installed, reopened.state.EnhancementGrants) || len(reopened.enhancementGrantPreviews) != 0 {
		t.Fatal("SQLite terminal replay revived grant or required a native lease")
	}
	staleNewID := mutationRequestForTest(t, now, 51021, CoreMutationRevokeEnhancementGrant, p)
	if got := executeMutationForTest(t, resumed, staleNewID, now.Add(2*time.Millisecond)); got.State != MutationStateRejectedTerminal ||
		!reflect.DeepEqual(installed, reopened.state.EnhancementGrants) {
		t.Fatal("new logical ID reused pre-revocation collection/slot")
	}
}

func TestEnhancementGrantRevokeImportedCopyKeepsSameIDOriginalRecordUntouched(t *testing.T) {
	svc, originalID, _ := enhancementFixtureService(t, false)
	record := seedEnhancementStorageFixture(t, svc, originalID)
	copyProfile, err := svc.SaveProfile(context.Background(), model.ImportProfileRequest{
		SourceName: "restored-copy.yaml", Content: "mode: rule\nrules:\n  - MATCH,DIRECT\n"})
	if err != nil {
		t.Fatal(err)
	}
	store := svc.stateStore()
	now := time.Now().Add(time.Second)
	candidate := cloneStateFile(store.state)
	if err := restoreEnhancementInputs(&candidate, copyProfile.ID, []model.EnhancementGrantRecord{record}, now.UnixMilli()); err != nil {
		t.Fatal(err)
	}
	store.mu.Lock()
	err = store.mutateAndSaveLocked(func() { store.state = candidate })
	store.mu.Unlock()
	if err != nil {
		t.Fatal(err)
	}
	before := cloneEnhancementGrants(store.state.EnhancementGrants)
	scope := enhancementGrantScopeSHA256(record.Scope)
	p := revokeEnhancementGrantMutationPayload{ProfileID: copyProfile.ID, RecordID: record.ID,
		ExpectedRecordRevision: record.Revision, ExpectedRecordSHA256: record.IdentitySHA256,
		ExpectedCollectionRevision: enhancementGrantCollectionRevision(before, store.version.Lineage),
		ExpectedSlotRevision:       enhancementGrantSlotRevision(before, store.version.Lineage, copyProfile.ID, scope)}
	result := executeMutationForTest(t, svc, mutationRequestForTest(t, now, 51701, CoreMutationRevokeEnhancementGrant, p), now)
	if result.State != MutationStateCommitted || result.EnhancementGrant == nil || result.EnhancementGrant.ProfileID != copyProfile.ID {
		t.Fatalf("imported copy revocation failed: %#v", result)
	}
	for _, slot := range store.state.EnhancementGrants.Slots {
		if slot.ProfileID == originalID {
			for _, old := range before.Slots {
				if old.ProfileID == originalID && !reflect.DeepEqual(old, slot) {
					t.Fatal("same record ID caused revocation of the original profile")
				}
			}
		} else if slot.ProfileID == copyProfile.ID && (slot.State != model.EnhancementGrantRevoked || slot.Record == nil || !reflect.DeepEqual(*slot.Record, record)) {
			t.Fatal("revocation rebound or changed immutable portable provenance")
		}
	}
	read, err := svc.ReadEnhancementGrants(context.Background(), copyProfile.ID)
	if err != nil || len(read.Slots) != 1 || read.Slots[0].State != model.EnhancementGrantRevoked || read.Slots[0].Record.Source.ProfileID != originalID {
		t.Fatalf("revoked portable record cannot be read for its local owner: %v", err)
	}
}

func TestEnhancementGrantEmptyCollectionConfigurationABAChangesReviewFences(t *testing.T) {
	s, id, _ := enhancementFixtureService(t, false)
	store := s.stateStore()
	before := cloneEnhancementGrants(store.state.EnhancementGrants)
	scope := "sha256:" + strings.Repeat("a", 64)
	lineage := store.version.Lineage
	configuration, _ := profileConfigurationRevision(store.state, id, lineage)
	collection := enhancementGrantCollectionRevision(before, lineage)
	slot := enhancementGrantSlotRevision(before, lineage, id, scope)
	for _, name := range []string{"different.yaml", "grant.yaml"} {
		p := store.state.Profiles[id]
		h := p.ContentRef.ContentSHA256
		if _, err := s.SaveProfile(context.Background(), model.ImportProfileRequest{ProfileID: &id, ExpectedProfileContentSHA256: &h, SourceName: name, Content: p.Content}); err != nil {
			t.Fatal(err)
		}
	}
	current, _ := profileConfigurationRevision(store.state, id, lineage)
	after := store.state.EnhancementGrants
	if configuration != current || len(after.Slots) != 0 || after.Epoch < before.Epoch+2 ||
		collection == enhancementGrantCollectionRevision(after, lineage) || slot == enhancementGrantSlotRevision(after, lineage, id, scope) {
		t.Fatal("empty/no-active-slot A-to-B-to-A revived outstanding review fences")
	}
}

func TestEnhancementGrantObsoleteMigrationOriginIsNotConfirmation(t *testing.T) {
	s, id, _ := enhancementFixtureService(t, false)
	r := enhancementFixtureRecord(t, s.stateStore().state, s.stateStore().version.Lineage, id)
	r.Origin = "explicit_legacy_migration_review"
	r.IdentitySHA256 = enhancementGrantRecordSHA256(r)
	if validateEnhancementGrantRecord(r) == nil {
		t.Fatal("obsolete legacy origin was treated as explicit current confirmation")
	}
}

func TestEnhancementGrantJournalForeignProvenanceRevisionDoesNotBecomeLocalEpoch(t *testing.T) {
	s, id, _ := enhancementFixtureService(t, false)
	store := s.stateStore()
	record := enhancementFixtureRecord(t, store.state, store.version.Lineage, id)
	record.Revision = math.MaxUint64
	record.IdentitySHA256 = enhancementGrantRecordSHA256(record)
	now := time.Now().Add(time.Millisecond)
	store.mu.Lock()
	if err := store.mutateAndSaveLocked(func() {
		if err := restoreEnhancementInputs(&store.state, id, []model.EnhancementGrantRecord{record}, now.UnixMilli()); err != nil {
			t.Fatal(err)
		}
	}); err != nil {
		t.Fatal(err)
	}
	store.mu.Unlock()
	v := store.state.EnhancementGrants
	scope := enhancementGrantScopeSHA256(record.Scope)
	p := revokeEnhancementGrantMutationPayload{ExpectedCollectionRevision: enhancementGrantCollectionRevision(v, store.version.Lineage),
		ExpectedRecordRevision: record.Revision, ExpectedRecordSHA256: record.IdentitySHA256,
		ExpectedSlotRevision: enhancementGrantSlotRevision(v, store.version.Lineage, id, scope), ProfileID: id, RecordID: record.ID}
	command := mutationRequestForTest(t, now, 51030, CoreMutationRevokeEnhancementGrant, p)
	outcome := executeMutationForTest(t, s, command, now)
	if outcome.State != MutationStateCommitted || outcome.EnhancementGrant == nil ||
		store.state.EnhancementGrants.Epoch == math.MaxUint64 || store.state.EnhancementGrants.Slots[0].Record.Revision != math.MaxUint64 ||
		!reflect.DeepEqual(record, *store.state.EnhancementGrants.Slots[0].Record) {
		t.Fatal("foreign provenance could not be revoked without rewriting its revision or moving local clock")
	}
}

func TestEnhancementGrantJournalSQLiteTerminalFailureRollsBackBusinessAndResumesRevoke(t *testing.T) {
	s, id, _ := enhancementFixtureService(t, true)
	record := seedEnhancementStorageFixture(t, s, id)
	store := s.stateStore()
	before := cloneEnhancementGrants(store.state.EnhancementGrants)
	p := revokeEnhancementGrantMutationPayload{ExpectedCollectionRevision: enhancementGrantCollectionRevision(before, store.version.Lineage),
		ExpectedRecordRevision: record.Revision, ExpectedRecordSHA256: record.IdentitySHA256,
		ExpectedSlotRevision: enhancementGrantSlotRevision(before, store.version.Lineage, id, enhancementGrantScopeSHA256(record.Scope)), ProfileID: id, RecordID: record.ID}
	now := time.Now().Add(time.Millisecond)
	command := mutationRequestForTest(t, now, 51031, CoreMutationRevokeEnhancementGrant, p)
	// This trigger fails the terminal journal write AFTER the business row was
	// updated inside the same actual SQLite transaction. The reservation write
	// is permitted. No fake snapshot backend substitutes for production storage.
	_, err := store.coreState.history.db.Exec(`CREATE TRIGGER enhancement_grant_terminal_fault BEFORE UPDATE ON core_mutation_journal
WHEN NEW.operation = 'revoke_enhancement_grant' AND NEW.state = 'committed'
BEGIN SELECT RAISE(ABORT, 'injected enhancement terminal failure'); END`)
	if err != nil {
		t.Fatal(err)
	}
	first := executeMutationForTest(t, s, command, now)
	if first.State != MutationStateReserved || first.ErrorCode != "persistence_failed" || first.Terminal ||
		!reflect.DeepEqual(before, store.state.EnhancementGrants) {
		t.Fatal("failed terminal SQLite write installed an unjournalled revocation", first)
	}
	var durableState string
	if err := store.coreState.history.db.QueryRow("SELECT state FROM core_mutation_journal WHERE logical_id = ?", command.LogicalID).Scan(&durableState); err != nil || durableState != MutationStateReserved {
		t.Fatal("terminal failure did not retain only the durable reservation", err)
	}
	var payload []byte
	if err := store.coreState.history.db.QueryRow("SELECT payload FROM core_business_state WHERE singleton = 1").Scan(&payload); err != nil {
		t.Fatal(err)
	}
	var durable coreBusinessStateFileV13
	if err := json.Unmarshal(payload, &durable); err != nil || !reflect.DeepEqual(before, durable.EnhancementGrants) {
		t.Fatal("SQLite transaction leaked candidate business revocation", err)
	}
	if _, err := store.coreState.history.db.Exec("DROP TRIGGER enhancement_grant_terminal_fault"); err != nil {
		t.Fatal(err)
	}
	resumed, err := s.resumeCoreMutationAt(context.Background(), CoreMutationResumeRequest{LogicalID: command.LogicalID}, now.Add(time.Millisecond))
	if err != nil || resumed.State != MutationStateCommitted || resumed.EnhancementGrant == nil || resumed.EnhancementGrant.State != model.EnhancementGrantRevoked {
		t.Fatal("desired revocation reservation could not safely resume", err, resumed)
	}
}

func TestEnhancementGrantJournalConfirmRechecksNativeAndDeadlineBeforeCommit(t *testing.T) {
	// Trusted-port unit fixtures verify the Core journal boundary. They do not
	// claim native object provenance or an executable granted request.
	for _, name := range []string{"native_changed_after_candidate", "wall_clock_rollback", "exact_deadline_after_candidate", "context_cancelled", "last_clock_deadline", "last_clock_cancelled"} {
		t.Run(name, func(t *testing.T) {
			s, req, reader, now := enhancementReviewTestFixture(t, nil)
			review, err := s.previewEnhancementGroupGrant(context.Background(), req, func() time.Time { return now })
			if err != nil {
				t.Fatal(err)
			}
			store := s.stateStore()
			before := cloneEnhancementGrants(store.state.EnhancementGrants)
			lease := store.enhancementGrantPreviews[review.ReviewID]
			p := confirmEnhancementGrantMutationPayload{ExpectedCollectionRevision: review.CollectionRevision, ExpectedSlotRevision: review.SlotRevision,
				ProfileID: req.ProfileID, ReviewID: review.ReviewID, ReviewSHA256: review.ReviewSHA256}
			command := mutationRequestForTest(t, now, 51100, CoreMutationConfirmEnhancementGrant, p)
			ctx, cancel := context.WithCancel(context.Background())
			defer cancel()
			calls := 0
			clock := func() time.Time {
				calls++
				if calls >= 5 && name == "last_clock_deadline" {
					return lease.Deadline
				}
				if calls >= 5 && name == "last_clock_cancelled" {
					cancel()
				}
				if calls >= 4 {
					switch name {
					case "wall_clock_rollback":
						return lease.Created.Add(-time.Millisecond)
					case "exact_deadline_after_candidate":
						return lease.Deadline
					case "context_cancelled":
						cancel()
					}
				}
				return now.Add(time.Millisecond)
			}
			if name == "native_changed_after_candidate" {
				reader.graphChangeAt = reader.graphValidations + 2 // Apply passes; terminal revalidation fails.
			}
			outcome, err := s.executeCoreMutationWithClock(ctx, command, clock)
			if err != nil || outcome.State != MutationStateRejectedTerminal || !reflect.DeepEqual(before, store.state.EnhancementGrants) ||
				len(store.enhancementGrantPreviews) != 0 {
				t.Fatal("late retirement installed candidate desired consent or kept revivable review", err, outcome)
			}
		})
	}
}

func TestEnhancementGrantJournalReservedConfirmCannotRestoreReviewAfterSQLiteRestart(t *testing.T) {
	dir := t.TempDir()
	store, err := newFileStore(dir)
	if err != nil {
		t.Fatal(err)
	}
	s, req, _, now := enhancementReviewTestFixture(t, store)
	review, err := s.previewEnhancementGroupGrant(context.Background(), req, func() time.Time { return now })
	if err != nil {
		t.Fatal(err)
	}
	before := cloneEnhancementGrants(store.state.EnhancementGrants)
	p := confirmEnhancementGrantMutationPayload{ExpectedCollectionRevision: review.CollectionRevision, ExpectedSlotRevision: review.SlotRevision,
		ProfileID: req.ProfileID, ReviewID: review.ReviewID, ReviewSHA256: review.ReviewSHA256}
	command := mutationRequestForTest(t, now, 51101, CoreMutationConfirmEnhancementGrant, p)
	_, err = store.coreState.history.db.Exec(`CREATE TRIGGER enhancement_confirm_terminal_fault BEFORE UPDATE ON core_mutation_journal
WHEN NEW.operation = 'confirm_enhancement_grant' AND NEW.state = 'committed'
BEGIN SELECT RAISE(ABORT, 'injected confirm terminal failure'); END`)
	if err != nil {
		t.Fatal(err)
	}
	first := executeMutationForTest(t, s, command, now.Add(time.Millisecond))
	if first.State != MutationStateReserved || first.ErrorCode != "persistence_failed" || !reflect.DeepEqual(before, store.state.EnhancementGrants) {
		t.Fatal("failed atomic confirmation changed grant business state", first)
	}
	if _, err := store.coreState.history.db.Exec("DROP TRIGGER enhancement_confirm_terminal_fault"); err != nil {
		t.Fatal(err)
	}
	if err := s.Close(); err != nil {
		t.Fatal(err)
	}
	reopened, err := newFileStore(dir)
	if err != nil {
		t.Fatal(err)
	}
	resumedService := newServiceWithStore(reopened)
	defer resumedService.Close()
	resumed, err := resumedService.resumeCoreMutationAt(context.Background(), CoreMutationResumeRequest{LogicalID: command.LogicalID}, now.Add(2*time.Millisecond))
	if err != nil || resumed.State != MutationStateRejectedTerminal || len(reopened.enhancementGrantPreviews) != 0 ||
		!reflect.DeepEqual(before, reopened.state.EnhancementGrants) {
		t.Fatal("persisted command restored an ephemeral review/native binding", err, resumed)
	}
}

func TestEnhancementGrantJournalCommittedConfirmAndActiveReplacementSurviveSQLiteWithoutCapability(t *testing.T) {
	dir := t.TempDir()
	store, err := newFileStore(dir)
	if err != nil {
		t.Fatal(err)
	}
	s, req, _, now := enhancementReviewTestFixture(t, store)
	historyBefore := cloneStoredProfile(store.state.Profiles[req.ProfileID]).History
	configuration := req.ExpectedConfigurationRevision
	confirm := func(review EnhancementGrantReview, nonce int, at time.Time) (CoreMutationExecuteRequest, *CoreMutationOutcome) {
		p := confirmEnhancementGrantMutationPayload{ExpectedCollectionRevision: review.CollectionRevision, ExpectedSlotRevision: review.SlotRevision,
			ProfileID: req.ProfileID, ReviewID: review.ReviewID, ReviewSHA256: review.ReviewSHA256}
		command := mutationRequestForTest(t, now, nonce, CoreMutationConfirmEnhancementGrant, p)
		out := executeMutationForTest(t, s, command, at)
		if out.State != MutationStateCommitted || out.EnhancementGrant == nil {
			t.Fatal("reviewed desired permission did not commit atomically", out)
		}
		return command, out
	}
	review, err := s.previewEnhancementGroupGrant(context.Background(), req, func() time.Time { return now })
	if err != nil {
		t.Fatal(err)
	}
	firstCommand, firstOutcome := confirm(review, 51110, now.Add(time.Millisecond))
	firstRecord := cloneEnhancementGrantRecord(*store.state.EnhancementGrants.Slots[0].Record)
	oldReceipt := append([]byte{}, firstOutcome.Result...)
	req.ExpectedStateVersion = store.versionLocked()
	probe := true
	req.Permissions.ActiveProbe = &probe
	secondReview, err := s.previewEnhancementGroupGrant(context.Background(), req, func() time.Time { return now.Add(2 * time.Millisecond) })
	if err != nil || secondReview.ReplacesRecordID != firstRecord.ID || secondReview.ReplacesRecordRevision != firstRecord.Revision || secondReview.ReplacesState != model.EnhancementGrantActive {
		t.Fatal("active replacement review did not display exact prior consent", err)
	}
	secondCommand, secondOutcome := confirm(secondReview, 51111, now.Add(3*time.Millisecond))
	record := store.state.EnhancementGrants.Slots[0].Record
	if record.ID == firstRecord.ID || record.Revision <= firstRecord.Revision || !*record.Permissions.ActiveProbe ||
		!bytes.Equal(store.state.MutationJournal[firstCommand.LogicalID].Result, oldReceipt) {
		t.Fatal("active replacement revived old ID or edited immutable old journal receipt")
	}
	// Desired-grant changes legitimately create a new portable-v3 history
	// checkpoint. This is independent from the configuration CAS revision;
	// already retained history entries must remain immutable.
	historyAfter := store.state.Profiles[req.ProfileID].History
	if len(historyAfter) <= len(historyBefore) {
		t.Fatal("desired replacement did not retain a new legal portable history checkpoint")
	}
	backup, err := decodePortableProfileBackup([]byte(historyAfter[0].BackupContent))
	if err != nil || backup.Version != 3 || len(backup.EnhancementInputs) != 1 ||
		!reflect.DeepEqual(backup.EnhancementInputs[0], firstRecord) || historyAfter[0].Summary.RevisionID != historyAfter[0].BackupRef.ContentSHA256 {
		t.Fatal("replacement history lost immutable prior desired record or legal v3 backup identity", err)
	}
	for _, prior := range historyBefore {
		found := false
		for _, current := range historyAfter {
			if current.Summary.RevisionID == prior.Summary.RevisionID {
				found = reflect.DeepEqual(prior, current)
			}
		}
		if !found {
			t.Fatal("active replacement changed retained profile history provenance")
		}
	}
	if rev, err := profileConfigurationRevision(store.state, req.ProfileID, store.version.Lineage); err != nil || rev != configuration {
		t.Fatal("desired consent incorrectly changed configuration revision", err)
	}
	installed := cloneEnhancementGrants(store.state.EnhancementGrants)
	if err := s.Close(); err != nil {
		t.Fatal(err)
	}
	reopened, err := newFileStore(dir)
	if err != nil {
		t.Fatal(err)
	}
	resumed := newServiceWithStore(reopened)
	defer resumed.Close()
	if !reflect.DeepEqual(installed, reopened.state.EnhancementGrants) || len(reopened.enhancementGrantPreviews) != 0 ||
		reopened.runtimeCatalogAccepted != nil || len(reopened.runtimeCatalogIssued) != 0 {
		t.Fatal("SQLite reopen changed desired consent or restored ephemeral runtime capabilities")
	}
	for i, pair := range []struct {
		command CoreMutationExecuteRequest
		result  []byte
	}{{firstCommand, oldReceipt}, {secondCommand, secondOutcome.Result}} {
		got := executeMutationForTest(t, resumed, pair.command, now.Add(time.Duration(4+i)*time.Millisecond))
		if !got.Replayed || got.State != MutationStateCommitted || !bytes.Equal(got.Result, pair.result) ||
			!reflect.DeepEqual(installed, reopened.state.EnhancementGrants) {
			t.Fatal("terminal replay rebound a native capture, duplicated desired state or changed immutable receipt")
		}
	}
}
