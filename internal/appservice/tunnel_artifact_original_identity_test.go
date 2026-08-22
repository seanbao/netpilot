package appservice

import (
	"context"
	"fmt"
	"reflect"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/seanbao/netpilot/internal/model"
	"github.com/seanbao/netpilot/internal/routing"
)

// A deterministic version of the existing context Err capture probe. Prepare
// calls Err after releasing its captured snapshot lock and before compiling.
// The callback uses actual public mutations, not a manually rewritten snapshot.
type originalArtifactCaptureContext struct {
	context.Context
	calls        int
	once         sync.Once
	afterCapture func()
}

func TestOriginalAppliedArtifactBindingRequiresExactPreparedVersionAndKeepsOriginalTicket(t *testing.T) {
	svc, w, now := newOrdinaryObservationFixture(t, nil)
	config := runtimeConfigForMutationTest(t, svc, w.source.Profile.ID)
	no := false
	req := model.PrepareTunnelArtifactRequest{ProfileID: config.ProfileID, MinimumStateVersion: config.StateVersion, Target: model.TunnelArtifactTargetMihomo, SmartRouting: &no, HostExecutionCapability: testTunnelArtifactHostExecutionCapability()}
	original, err := svc.PrepareTunnelArtifact(t.Context(), req)
	if err != nil {
		t.Fatal(err)
	}
	profile := routing.ProfileIdentity{ID: original.ProfileID, ContentSHA256: original.ProfileContentSHA256}
	validate := func(version model.StateVersion) error {
		return svc.ValidateRuntimeOriginalAppliedObservationBinding(t.Context(), profile, original.ConfigurationRevision, "sha256:"+original.ConfigHash, version)
	}
	if err := validate(original.SourceStateVersion); err != nil {
		t.Fatal("exact original compiler receipt", err)
	}
	// This is actual public ordinary telemetry over a trusted private source
	// test port, not all_rules/AutomaticProbe learning or a hand-made ticket.
	got, err := svc.ReportRuntimeOrdinaryTargetObservations(t.Context(), []RuntimeOrdinaryTargetObservationWitness{w}, time.UnixMilli(now))
	if err != nil || got.AcceptedCount != 1 {
		t.Fatal(got, err)
	}
	current := runtimeConfigForMutationTest(t, svc, config.ProfileID)
	if current.StateVersion == original.SourceStateVersion || current.ConfigurationRevision != original.ConfigurationRevision || current.Profile.ContentSHA256 != original.ProfileContentSHA256 {
		t.Fatal("telemetry counterfactual changed wrong subject")
	}
	if err := validate(current.StateVersion); err == nil {
		t.Fatal("later telemetry version stood in for original exact preparation")
	}
	req.MinimumStateVersion = current.StateVersion
	newer, err := svc.PrepareTunnelArtifact(t.Context(), req)
	if err != nil || newer.ConfigHash != original.ConfigHash || newer.ConfigurationRevision != original.ConfigurationRevision {
		t.Fatal("newer same-byte genuine preparation counterfactual", newer, err)
	}
	if err := validate(original.SourceStateVersion); err != nil {
		t.Fatal("new equal-byte preparation erased original ticket", err)
	}
	if err := validate(newer.SourceStateVersion); err != nil {
		t.Fatal("new exact ticket not independently valid", err)
	}
	for i := 0; i < 32; i++ {
		copy := &ordinaryObservationTestWitness{source: w.source, facts: cloneOrdinaryFacts(w.facts), live: true}
		copy.facts.Event.AttemptID = fmt.Sprintf("original-ticket-telemetry:%02d", i)
		got, err := svc.ReportRuntimeOrdinaryTargetObservations(t.Context(), []RuntimeOrdinaryTargetObservationWitness{copy}, time.UnixMilli(now+int64(i)+1))
		if err != nil || got.AcceptedCount != 1 {
			t.Fatal(got, err)
		}
		req.MinimumStateVersion = svc.stateStore().versionLocked()
		result, err := svc.PrepareTunnelArtifact(t.Context(), req)
		if err != nil || result.ConfigHash != original.ConfigHash {
			t.Fatal("bounded real preparation changed compiled bytes", result, err)
		}
	}
	if len(svc.stateStore().runtimeArtifactIssued) != runtimeArtifactTicketLimit || validate(original.SourceStateVersion) == nil {
		t.Fatal("bounded receipt queue grew or restored evicted original version")
	}
	if svc.stateStore().state.RuntimeTargetLearning.Snapshot != nil || len(svc.stateStore().enhancementGrantCommitted) != 0 {
		t.Fatal("ordinary telemetry minted routing scope/permissions")
	}
}

func TestOriginalAppliedArtifactBindingSQLiteReopenCannotRestoreExactReceipt(t *testing.T) {
	dir := t.TempDir()
	store, err := newFileStore(dir)
	if err != nil {
		t.Fatal(err)
	}
	svc, w, _ := newOrdinaryObservationFixture(t, store)
	config := runtimeConfigForMutationTest(t, svc, w.source.Profile.ID)
	no := false
	req := model.PrepareTunnelArtifactRequest{ProfileID: config.ProfileID, MinimumStateVersion: config.StateVersion, Target: model.TunnelArtifactTargetMihomo, SmartRouting: &no, HostExecutionCapability: testTunnelArtifactHostExecutionCapability()}
	result, err := svc.PrepareTunnelArtifact(t.Context(), req)
	if err != nil {
		t.Fatal(err)
	}
	profile := routing.ProfileIdentity{ID: result.ProfileID, ContentSHA256: result.ProfileContentSHA256}
	if err := svc.ValidateRuntimeOriginalAppliedObservationBinding(t.Context(), profile, result.ConfigurationRevision, "sha256:"+result.ConfigHash, result.SourceStateVersion); err != nil {
		t.Fatal(err)
	}
	if err := svc.Close(); err != nil {
		t.Fatal(err)
	}
	loaded, err := newFileStore(dir)
	if err != nil {
		t.Fatal(err)
	}
	fresh := newServiceWithStore(loaded)
	t.Cleanup(func() { _ = fresh.Close() })
	if len(loaded.runtimeArtifactIssued) != 0 || fresh.ValidateRuntimeOriginalAppliedObservationBinding(t.Context(), profile, result.ConfigurationRevision, "sha256:"+result.ConfigHash, result.SourceStateVersion) == nil {
		t.Fatal("persisted original tuple reconstructed a compiler ticket")
	}
	prepared, err := fresh.PrepareTunnelArtifact(t.Context(), req)
	if err != nil {
		t.Fatal(err)
	}
	if err := fresh.ValidateRuntimeOriginalAppliedObservationBinding(t.Context(), profile, prepared.ConfigurationRevision, "sha256:"+prepared.ConfigHash, prepared.SourceStateVersion); err != nil {
		t.Fatal("actual independent new preparation after reopen", err)
	}
}

func (c *originalArtifactCaptureContext) Err() error {
	c.calls++
	if c.calls == 2 {
		c.once.Do(c.afterCapture)
	}
	return c.Context.Err()
}

func TestPrepareTunnelArtifactOriginalIdentityDisabledNoGrantIsSeparateFromCompiledHash(t *testing.T) {
	svc, w, _ := newOrdinaryObservationFixture(t, nil)
	config := runtimeConfigForMutationTest(t, svc, w.source.Profile.ID)
	no := false
	before := cloneStateFile(svc.stateStore().state)
	result, err := svc.PrepareTunnelArtifact(t.Context(), model.PrepareTunnelArtifactRequest{ProfileID: config.ProfileID, MinimumStateVersion: config.StateVersion,
		Target: model.TunnelArtifactTargetMihomo, SmartRouting: &no, HostExecutionCapability: testTunnelArtifactHostExecutionCapability()})
	if err != nil || result == nil {
		t.Fatal(err)
	}
	if result.ProfileContentSHA256 != config.Profile.ContentSHA256 || result.ConfigurationRevision != config.ConfigurationRevision || result.SourceStateVersion != config.StateVersion ||
		result.ConfigHash != tunnelArtifactConfigHash(result.ConfigYAML) || "sha256:"+result.ConfigHash == result.ProfileContentSHA256 {
		t.Fatal("original source was replaced by compiled output identity", result)
	}
	if config.RuntimePolicy.Enabled || len(svc.stateStore().enhancementGrantCommitted) != 0 || svc.stateStore().versionLocked() != config.StateVersion || !reflect.DeepEqual(before, svc.stateStore().state) {
		t.Fatal("identity preparation required/enabled authority or mutated data")
	}
}

func TestPrepareTunnelArtifactOriginalIdentityCannotBeRelabeledAfterSnapshotCapture(t *testing.T) {
	for _, change := range []string{"profile-content", "editable-policy"} {
		t.Run(change, func(t *testing.T) {
			svc, w, _ := newOrdinaryObservationFixture(t, nil)
			original := runtimeConfigForMutationTest(t, svc, w.source.Profile.ID)
			no := false
			changed := false
			ctx := &originalArtifactCaptureContext{Context: t.Context(), afterCapture: func() {
				if change == "profile-content" {
					id, expected := original.ProfileID, original.Profile.ContentSHA256
					_, err := svc.SaveProfile(context.Background(), model.ImportProfileRequest{ProfileID: &id, ExpectedProfileContentSHA256: &expected, SourceName: "changed-source.yaml", Content: strings.Replace(readTunnelArtifactFixture(t), "example-ss.invalid", "changed-source.invalid", 1)})
					if err != nil {
						t.Fatal("actual concurrent profile save", err)
					}
				} else {
					policy := original.RuntimePolicy
					policy.LogLevel = "debug"
					upsertRuntimePolicyForTest(t, svc, original.ProfileID, policy)
				}
				changed = true
			}}
			result, err := svc.PrepareTunnelArtifact(ctx, model.PrepareTunnelArtifactRequest{ProfileID: original.ProfileID, MinimumStateVersion: original.StateVersion, Target: model.TunnelArtifactTargetMihomo,
				SmartRouting: &no, HostExecutionCapability: testTunnelArtifactHostExecutionCapability()})
			if err != nil || result == nil || !changed {
				t.Fatal("public prepare/capture interleaving did not complete", result, err)
			}
			current := runtimeConfigForMutationTest(t, svc, original.ProfileID)
			if current.StateVersion.Generation <= original.StateVersion.Generation || current.ConfigurationRevision == original.ConfigurationRevision {
				t.Fatal("counterfactual did not genuinely change captured subject")
			}
			if change == "profile-content" && current.Profile.ContentSHA256 == original.Profile.ContentSHA256 {
				t.Fatal("public content update did not change source hash")
			}
			if result.SourceStateVersion != original.StateVersion || result.ProfileContentSHA256 != original.Profile.ContentSHA256 || result.ConfigurationRevision != original.ConfigurationRevision ||
				result.ConfigHash != tunnelArtifactConfigHash(result.ConfigYAML) || strings.Contains(result.ConfigYAML, "changed-source.invalid") {
				t.Fatal("later current state relabeled the original compiled snapshot", result, current)
			}
			if svc.stateStore().state.RuntimeTargetLearning != nil || len(svc.stateStore().enhancementGrantCommitted) != 0 {
				t.Fatal("interleaving minted learning/permission")
			}
		})
	}
}
