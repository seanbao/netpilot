package appservice

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"math"
	"testing"
	"time"

	"github.com/seanbao/netpilot/internal/routing"
)

func transferControlPayloadForTest(page *RuntimeTargetEvidencePage, target routing.TargetIdentity, paused bool) setRuntimeTargetTransferPausedPayload {
	revision := page.TransferControl.Revision
	return setRuntimeTargetTransferPausedPayload{ProfileID: page.ProfileID, ExpectedConfigurationRevision: page.ConfigurationRevision,
		ExpectedControlRevision: &revision, Paused: &paused, Target: runtimeTargetMutationIdentity{Kind: string(target.Kind), Value: target.Value, Port: target.Port, Protocol: string(target.Protocol), Family: string(target.Family)}}
}

func TestTargetTransferControlDurableReplayPauseResumeAndClear(t *testing.T) {
	currentScopedTransferControlDurableReplayPauseResumeAndClear(t)
}

func TestTargetTransferControlCanonicalPresenceAndRevisionExhaustion(t *testing.T) {
	c := newCurrentScopedTransferControl(t, nil)
	svc, req := c.f.svc, c.req
	store := svc.stateStore()
	target := c.f.query.Target.Identity
	page := c.page(t)
	valid := transferControlPayloadForTest(page, target, false)
	raw, _ := json.Marshal(valid)
	canonical, _, err := canonicalCoreMutationPayload(CoreMutationSetRuntimeTargetTransferPaused, raw)
	if err != nil || !bytes.Contains(canonical, []byte(`"expected_control_revision":0`)) || !bytes.Contains(canonical, []byte(`"paused":false`)) {
		t.Fatal("explicit zero/false lost", err)
	}
	for _, field := range []string{"expected_control_revision", "paused"} {
		var v map[string]any
		if err := json.Unmarshal(raw, &v); err != nil {
			t.Fatal(err)
		}
		delete(v, field)
		body, _ := json.Marshal(v)
		if _, _, err := canonicalCoreMutationPayload(CoreMutationSetRuntimeTargetTransferPaused, body); err == nil {
			t.Fatal("missing required presence accepted", field)
		}
	}
	profile := store.state.Profiles[req.ProfileID]
	profile.TransferControls = &storedTargetTransferControls{Revision: math.MaxUint64}
	store.state.Profiles[req.ProfileID] = profile
	exhausted := uint64(math.MaxUint64)
	valid.ExpectedControlRevision = &exhausted
	if _, rejection := applySetRuntimeTargetTransferPaused(&store.state, valid, store.versionLocked()); rejection == nil || rejection.code != "failed_precondition" {
		t.Fatal("control revision wrapped")
	}
}

func TestTargetTransferControlFailedCommitDoesNotPublishPreference(t *testing.T) {
	store, err := newFileStore(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	c := newCurrentScopedTransferControl(t, store)
	svc, req := c.f.svc, c.req
	defer svc.Close()
	target := c.f.query.Target.Identity
	c.f.stream(t, "SQL-trigger-positive-current-flow", 0, nil, "198.51.100.1", false, nil, 64<<10)
	now := time.UnixMilli(c.f.clock.Load())
	page := c.page(t)
	command := mutationRequestForTest(t, now, 120100, CoreMutationSetRuntimeTargetTransferPaused, transferControlPayloadForTest(page, target, true))
	db := store.coreState.history.db
	if _, err := db.Exec("CREATE TRIGGER fail_transfer_control BEFORE UPDATE ON core_business_state BEGIN SELECT RAISE(ABORT, 'injected control commit failure'); END"); err != nil {
		t.Fatal(err)
	}
	result, err := svc.executeCoreMutationAt(context.Background(), command, now)
	if err == nil && result.State == MutationStateCommitted {
		t.Fatal("failed write claimed commit")
	}
	if runtimeCommittedTransferControl(store, req.ProfileID, target).Paused {
		t.Fatal("failed write activated pause")
	}
	if _, err := db.Exec("DROP TRIGGER fail_transfer_control"); err != nil {
		t.Fatal(err)
	}
	result = executeMutationForTest(t, svc, command, now)
	if result.State != MutationStateCommitted || result.TargetTransferControl == nil || !result.TargetTransferControl.Paused {
		t.Fatalf("retry failed: %+v", result)
	}
}

func TestTargetTransferControlSchema20MigrationRetainsExactPayloadAndRollsBack(t *testing.T) {
	store, err := newFileStore(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	svc, _, _, _ := runtimeCatalogTestFixtureWithStore(t, store)
	defer svc.Close()
	db := store.coreState.history.db
	preparePreEnhancementMigrationFixture(t, db)
	var before, after []byte
	if err := db.QueryRow("SELECT payload FROM core_business_state WHERE singleton=1").Scan(&before); err != nil {
		t.Fatal(err)
	}
	if bytes.Contains(before, []byte("transfer_controls")) {
		t.Fatal("not a pre-control fixture")
	}
	for _, fail := range []bool{true, false} {
		preparePreEnhancementMigrationFixture(t, db)
		if _, err := db.Exec("UPDATE core_state_meta SET state_schema=20 WHERE singleton=1"); err != nil {
			t.Fatal(err)
		}
		if fail {
			if _, err := db.Exec("CREATE TRIGGER fail_control_migration BEFORE UPDATE ON core_state_meta BEGIN SELECT RAISE(ABORT,'injected migration failure'); END"); err != nil {
				t.Fatal(err)
			}
		}
		loaded, err := store.coreState.Load()
		if fail && err == nil || !fail && err != nil {
			t.Fatal("unexpected migration outcome", err)
		}
		var schema int
		if err := db.QueryRow("SELECT state_schema FROM core_state_meta WHERE singleton=1").Scan(&schema); err != nil {
			t.Fatal(err)
		}
		want := coreStateSQLiteStorageSchema
		if fail {
			want = 20
		}
		if schema != want {
			t.Fatal("incorrect transactional schema", schema, want)
		}
		if err := db.QueryRow("SELECT payload FROM core_business_state WHERE singleton=1").Scan(&after); err != nil {
			t.Fatal(err)
		}
		if fail && !bytes.Equal(before, after) || !fail && !bytes.Equal(before, preEnhancementMigrationProjection(t, db, after)) {
			t.Fatal("migration rewrote profile bytes")
		}
		if !fail && loaded.version != store.versionLocked() {
			t.Fatal("migration changed business identity")
		}
		if fail {
			if _, err := db.Exec("DROP TRIGGER fail_control_migration"); err != nil {
				t.Fatal(err)
			}
		}
	}
	// Decoder rejects noncanonical persisted preferences rather than repairing data.
	for name, controls := range map[string]*storedTargetTransferControls{
		"zero": {}, "duplicate": {Revision: 1, Paused: []routing.TargetIdentity{{Kind: routing.TargetDomain, Value: "a.example", Port: 443, Protocol: routing.TargetTCP, Family: routing.TargetFamilyAny}, {Kind: routing.TargetDomain, Value: "a.example", Port: 443, Protocol: routing.TargetTCP, Family: routing.TargetFamilyAny}}},
	} {
		t.Run(fmt.Sprint(name), func(t *testing.T) {
			state := cloneStateFile(store.state)
			for id, p := range state.Profiles {
				p.TransferControls = controls
				state.Profiles[id] = p
				break
			}
			if validateTargetTransferControls(&state) == nil {
				t.Fatal("invalid persisted preference accepted")
			}
		})
	}
}

func TestUDPTransferControlUsesSharedCASAndIndependentProtocolTarget(t *testing.T) {
	c := newCurrentScopedTransferControl(t, nil)
	tcp := c.f.query.Target.Identity
	udp := tcp
	udp.Protocol = routing.TargetUDP
	page := func(target routing.TargetIdentity) *RuntimeTargetEvidencePage {
		return targetPageForTest(t, c.f.svc, RuntimeTargetPageRequest{First: &RuntimeTargetPageFirst{ProfileID: c.req.ProfileID, Target: &target, PageSize: 1}}, c.f.clock.Load())
	}
	now := time.UnixMilli(c.f.clock.Load())
	apply := func(p *RuntimeTargetEvidencePage, target routing.TargetIdentity, paused bool, nonce int) *CoreMutationOutcome {
		return executeMutationForTest(t, c.f.svc, mutationRequestForTest(t, now, nonce, CoreMutationSetRuntimeTargetTransferPaused, transferControlPayloadForTest(p, target, paused)), now)
	}
	initial := page(tcp)
	if p := page(udp); p.TransferControl == nil || len(p.Items) != 0 || apply(p, udp, true, 120211).State != MutationStateCommitted {
		t.Fatal("empty UDP pause")
	}
	if !page(udp).TransferControl.Paused || page(tcp).TransferControl.Paused || apply(initial, tcp, true, 120212).State == MutationStateCommitted {
		t.Fatal("protocol isolation or stale CAS")
	}
	if apply(page(tcp), tcp, true, 120213).State != MutationStateCommitted || apply(page(udp), udp, false, 120214).State != MutationStateCommitted || !page(tcp).TransferControl.Paused || page(udp).TransferControl.Paused {
		t.Fatal("TCP/UDP resume isolation")
	}
}
