package controlv1

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/seanbao/netpilot/internal/appservice"
	contractv1 "github.com/seanbao/netpilot/internal/contract/gen/netpilot/v1"
	"github.com/seanbao/netpilot/internal/model"
	"google.golang.org/protobuf/encoding/protojson"
	"google.golang.org/protobuf/encoding/protowire"
	"google.golang.org/protobuf/proto"
)

func TestLargeRuleProfilesImportSavePreviewAndList(t *testing.T) {
	for _, count := range []int{5000, 8192} {
		t.Run(fmt.Sprint(count), func(t *testing.T) {
			now := time.Now().UTC().Truncate(time.Millisecond)
			e := &Executor{Service: appservice.New(), Now: func() time.Time { return now }}
			content := "mode: rule\nproxies: [{Name: Office, type: direct}, {name: 101, type: direct}]\nrules:\n  - DOMAIN,office.test,Office\n  - DOMAIN,numeric.test,101\n" +
				strings.Repeat("  - MATCH,DIRECT\n", count-2)
			lease := stageProfileContentForTest(t, e, now, content, 1)
			im := coreReadEnvelopeForTest(now, "import", &contractv1.ExecuteRequest{Operation: &contractv1.ExecuteRequest_ImportProfile{ImportProfile: &contractv1.ImportProfileRequest{
				SourceName: "large.yaml", ContentDescriptor: lease.GetDescriptor_(),
			}}})
			im.ProfileContentLease = lease
			response := executeEnvelopeForTest(t, e, im)
			profile := response.GetExecute().GetImportProfile().GetProfile()
			if response.GetError() != nil || len(profile.GetRules()) != count || len(profile.GetNodes()) != 2 ||
				profile.Nodes[0].DisplayName != "Office" || profile.Nodes[1].DisplayName != "101" {
				t.Fatalf("import projected %d rules, %d nodes: %v", len(profile.GetRules()), len(profile.GetNodes()), response.GetError())
			}
			save := executeEnvelopeForTest(t, e, stagedSaveMutationEnvelopeForTest(t, e, now, "save", "large.yaml", content, nil, nil, 2))
			id := save.GetExecute().GetSaveProfile().GetProfileId()
			if id == "" {
				t.Fatalf("save: %v", save.GetError())
			}
			list := executeEnvelopeForTest(t, e, coreReadEnvelopeForTest(now, "list", &contractv1.ExecuteRequest{Operation: &contractv1.ExecuteRequest_ListProfiles{ListProfiles: &contractv1.ListProfilesRequest{}}}))
			rows := list.GetExecute().GetListProfiles().GetProfiles()
			if len(rows) != 1 || rows[0].GetId() != id || int(rows[0].GetRuleCount()) != count {
				t.Fatalf("list: %v %v", rows, list.GetError())
			}
			version, err := modelStateVersion(list.GetExecute().GetListProfiles().GetStateVersion())
			if err != nil {
				t.Fatal(err)
			}
			preview := executeEnvelopeForTest(t, e, previewProfileArtifactEnvelopeForTest(t, e, content, &id, &rows[0].ContentSha256, version, now, "preview", 3))
			if got := preview.GetExecute().GetPreviewProfileArtifact(); got.GetConfigYaml() == "" || strings.Count(got.GetConfigYaml(), "MATCH,DIRECT") < count-2 {
				t.Fatalf("preview omitted source rules: %v", preview.GetError())
			}
		})
	}
}

func TestExecutorRunsTypedProfileReadsWithoutJSONAdapters(t *testing.T) {
	service := appservice.New()
	base := time.Now().UTC().Truncate(time.Millisecond)
	executor := &Executor{Service: service, Now: func() time.Time { return base }}

	importLease := stageProfileContentForTest(t, executor, base, runtimeExecutorProfile, 1)
	importEnvelope := coreReadEnvelopeForTest(
		base,
		"profile-import",
		&contractv1.ExecuteRequest{Operation: &contractv1.ExecuteRequest_ImportProfile{
			ImportProfile: &contractv1.ImportProfileRequest{
				SourceName:        "typed-profile.yaml",
				ContentDescriptor: proto.Clone(importLease.GetDescriptor_()).(*contractv1.ProfileContentDescriptor),
			},
		}},
	)
	importEnvelope.ProfileContentLease = proto.Clone(importLease).(*contractv1.ProfileContentLease)
	importedResponse := executeEnvelopeForTest(t, executor, importEnvelope)
	imported := importedResponse.GetExecute().GetImportProfile().GetProfile()
	if imported.GetId() == "" || imported.GetSourceName() != "typed-profile.yaml" ||
		imported.GetEngine() != "mihomo" || len(imported.GetNodes()) == 0 ||
		imported.GetContentSizeBytes() != uint64(len([]byte(runtimeExecutorProfile))) ||
		imported.GetContentSha256() != canonicalContentSHA256(runtimeExecutorProfile) {
		t.Fatalf("typed import projection = %#v", imported)
	}

	saved, err := service.SaveProfile(context.Background(), model.ImportProfileRequest{
		SourceName: "saved-profile.yaml",
		Content:    runtimeExecutorProfile,
	})
	if err != nil {
		t.Fatalf("save profile fixture: %v", err)
	}
	if _, err := service.CompileProfile(context.Background(), model.CompileProfileRequest{
		ProfileID: saved.ID,
		Target:    "mihomo",
	}); err != nil {
		t.Fatalf("compile saved profile fixture: %v", err)
	}
	listResponse := executeEnvelopeForTest(
		t,
		executor,
		coreReadEnvelopeForTest(
			base,
			"profile-list",
			&contractv1.ExecuteRequest{Operation: &contractv1.ExecuteRequest_ListProfiles{
				ListProfiles: &contractv1.ListProfilesRequest{},
			}},
		),
	).GetExecute().GetListProfiles()
	if listResponse.GetActiveProfileId() != saved.ID ||
		len(listResponse.GetProfiles()) != 1 ||
		listResponse.GetProfiles()[0].GetId() != saved.ID ||
		listResponse.GetProfiles()[0].GetSourceName() != saved.SourceName ||
		listResponse.GetProfiles()[0].GetEngine() != saved.Engine ||
		listResponse.GetProfiles()[0].GetConfigHash() != saved.ConfigHash ||
		listResponse.GetProfiles()[0].GetImportedUnixSeconds() != saved.ImportedAt ||
		listResponse.GetProfiles()[0].GetContentSizeBytes() != uint64(len([]byte(runtimeExecutorProfile))) ||
		listResponse.GetProfiles()[0].GetContentSha256() != saved.ContentSHA256 ||
		listResponse.GetProfiles()[0].GetNodeCount() != uint32(len(saved.Nodes)) ||
		listResponse.GetProfiles()[0].GetProxyGroupCount() != uint32(len(saved.ProxyGroups)) ||
		listResponse.GetProfiles()[0].GetRuleCount() != uint32(len(saved.Rules)) ||
		listResponse.GetProfiles()[0].GetWarningCount() != uint32(len(saved.Warnings)) ||
		!listResponse.GetProfiles()[0].GetActive() ||
		!validProtoStateVersionForTest(listResponse.GetStateVersion()) {
		t.Fatalf("typed profile list = %#v", listResponse)
	}
	listJSON, err := protojson.Marshal(listResponse)
	if err != nil {
		t.Fatalf("marshal profile list JSON: %v", err)
	}
	var decodedList map[string]any
	if err := json.Unmarshal(listJSON, &decodedList); err != nil {
		t.Fatalf("decode profile list JSON: %v", err)
	}
	records, ok := decodedList["profiles"].([]any)
	if !ok || len(records) != 1 {
		t.Fatalf("profile list JSON records = %#v", decodedList["profiles"])
	}
	record, ok := records[0].(map[string]any)
	if !ok {
		t.Fatalf("profile list JSON record = %#v", records[0])
	}
	for _, forbidden := range []string{
		"profile",
		"content",
		"nodes",
		"proxyGroups",
		"rules",
		"warnings",
		"compileSummary",
	} {
		if _, leaked := record[forbidden]; leaked {
			t.Fatalf("OP105 JSON leaked %q: %s", forbidden, listJSON)
		}
	}
	listWire, err := proto.Marshal(listResponse)
	if err != nil {
		t.Fatalf("marshal profile list wire: %v", err)
	}
	if bytes.Contains(listWire, []byte(runtimeExecutorProfile)) {
		t.Fatal("OP105 protobuf wire leaked raw profile content")
	}

	invalid := coreReadEnvelopeForTest(
		base,
		"profile-list-token",
		&contractv1.ExecuteRequest{Operation: &contractv1.ExecuteRequest_ListProfiles{
			ListProfiles: &contractv1.ListProfilesRequest{PageToken: "legacy-json-cursor"},
		}},
	)
	failure := executeEnvelopeForTest(t, executor, invalid).GetError()
	if failure.GetCode() != contractv1.ErrorCode_ERROR_CODE_CONFLICT ||
		!failure.GetRetryable() ||
		failure.GetFieldViolations()[0].GetField() != "list_profiles.page_token" {
		t.Fatalf("invalid typed list error = %#v", failure)
	}
}

func TestExecutorListProfilesUsesStablePagedSnapshotAndRetryableFences(t *testing.T) {
	service := appservice.New()
	base := time.Unix(1_735_689_600, 0).UTC()
	now := base
	executor := &Executor{Service: service, Now: func() time.Time { return now }}
	savedIDs := make(map[string]struct{}, 5)
	for index := 0; index < 5; index++ {
		saved, err := service.SaveProfile(context.Background(), model.ImportProfileRequest{
			SourceName: fmt.Sprintf("paged-%d.yaml", index),
			Content:    runtimeExecutorProfile,
		})
		if err != nil {
			t.Fatalf("save paged profile %d: %v", index, err)
		}
		savedIDs[saved.ID] = struct{}{}
	}
	baseline, err := service.ListProfiles(context.Background())
	if err != nil {
		t.Fatalf("list paged profile baseline: %v", err)
	}
	minimum, err := stateVersionMessage(baseline.StateVersion)
	if err != nil {
		t.Fatalf("map paged profile minimum: %v", err)
	}

	first := executeEnvelopeForTest(
		t,
		executor,
		coreReadEnvelopeForTest(
			now,
			"profile-list-page-1",
			&contractv1.ExecuteRequest{Operation: &contractv1.ExecuteRequest_ListProfiles{
				ListProfiles: &contractv1.ListProfilesRequest{
					PageSize:            2,
					MinimumStateVersion: proto.Clone(minimum).(*contractv1.StateVersion),
				},
			}},
		),
	).GetExecute().GetListProfiles()
	if len(first.GetProfiles()) != 2 || first.GetNextPageToken() == "" ||
		first.GetActiveProfileId() != baseline.ActiveProfileID ||
		first.GetStateVersion().GetLineage() != baseline.StateVersion.Lineage ||
		first.GetStateVersion().GetGeneration() != baseline.StateVersion.Generation {
		t.Fatalf("first stable profile page = %#v", first)
	}

	late, err := service.SaveProfile(context.Background(), model.ImportProfileRequest{
		SourceName: "late-profile.yaml",
		Content:    runtimeExecutorProfile,
	})
	if err != nil {
		t.Fatalf("save late profile: %v", err)
	}
	now = now.Add(time.Second)
	// Go Mobile builds a lightweight Executor per exchange while retaining the
	// process-owned Service. Continuations therefore live with the Service, not
	// an individual transport adapter instance.
	continuationExecutor := &Executor{
		Service: service,
		Now:     func() time.Time { return now },
	}
	second := executeEnvelopeForTest(
		t,
		continuationExecutor,
		coreReadEnvelopeForTest(
			now,
			"profile-list-page-2",
			&contractv1.ExecuteRequest{Operation: &contractv1.ExecuteRequest_ListProfiles{
				ListProfiles: &contractv1.ListProfilesRequest{
					PageSize:            2,
					PageToken:           first.GetNextPageToken(),
					MinimumStateVersion: proto.Clone(minimum).(*contractv1.StateVersion),
				},
			}},
		),
	).GetExecute().GetListProfiles()
	if len(second.GetProfiles()) != 2 || second.GetNextPageToken() == "" ||
		second.GetActiveProfileId() != first.GetActiveProfileId() ||
		!proto.Equal(second.GetStateVersion(), first.GetStateVersion()) {
		t.Fatalf("second stable profile page = %#v", second)
	}
	now = now.Add(time.Second)
	third := executeEnvelopeForTest(
		t,
		executor,
		coreReadEnvelopeForTest(
			now,
			"profile-list-page-3",
			&contractv1.ExecuteRequest{Operation: &contractv1.ExecuteRequest_ListProfiles{
				ListProfiles: &contractv1.ListProfilesRequest{
					PageSize:  2,
					PageToken: second.GetNextPageToken(),
				},
			}},
		),
	).GetExecute().GetListProfiles()
	if len(third.GetProfiles()) != 1 || third.GetNextPageToken() != "" ||
		third.GetActiveProfileId() != first.GetActiveProfileId() ||
		!proto.Equal(third.GetStateVersion(), first.GetStateVersion()) {
		t.Fatalf("terminal stable profile page = %#v", third)
	}

	allSummaries := append(
		append(
			append([]*contractv1.ProfileSummary(nil), first.GetProfiles()...),
			second.GetProfiles()...,
		),
		third.GetProfiles()...,
	)
	seen := make(map[string]struct{}, len(allSummaries))
	activeCount := 0
	for _, summary := range allSummaries {
		profileID := summary.GetId()
		if profileID == late.ID {
			t.Fatalf("stable profile snapshot leaked later identity %q", late.ID)
		}
		if _, duplicate := seen[profileID]; duplicate {
			t.Fatalf("stable profile snapshot repeated identity %q", profileID)
		}
		seen[profileID] = struct{}{}
		if summary.GetActive() {
			activeCount++
			if profileID != first.GetActiveProfileId() {
				t.Fatalf("active marker %q differs from global identity %q", profileID, first.GetActiveProfileId())
			}
		}
	}
	if len(seen) != len(savedIDs) || activeCount != 1 {
		t.Fatalf("drained stable profile snapshot = %d identities / %d active", len(seen), activeCount)
	}

	assertProfileListConflict := func(
		requestID string,
		request *contractv1.ListProfilesRequest,
		field string,
	) {
		t.Helper()
		failure := executeEnvelopeForTest(
			t,
			executor,
			coreReadEnvelopeForTest(
				now,
				requestID,
				&contractv1.ExecuteRequest{Operation: &contractv1.ExecuteRequest_ListProfiles{
					ListProfiles: request,
				}},
			),
		).GetError()
		if failure.GetCode() != contractv1.ErrorCode_ERROR_CODE_CONFLICT ||
			!failure.GetRetryable() ||
			len(failure.GetFieldViolations()) != 1 ||
			failure.GetFieldViolations()[0].GetField() != field {
			t.Fatalf("%s profile list error = %#v", requestID, failure)
		}
	}
	assertProfileListConflict(
		"profile-list-forged-token",
		&contractv1.ListProfilesRequest{PageSize: 2, PageToken: "forged"},
		"list_profiles.page_token",
	)
	assertProfileListConflict(
		"profile-list-cross-size-token",
		&contractv1.ListProfilesRequest{PageSize: 3, PageToken: first.GetNextPageToken()},
		"list_profiles.page_token",
	)
	olderMinimum := proto.Clone(minimum).(*contractv1.StateVersion)
	olderMinimum.Generation--
	assertProfileListConflict(
		"profile-list-injected-minimum",
		&contractv1.ListProfilesRequest{
			PageSize:            2,
			PageToken:           first.GetNextPageToken(),
			MinimumStateVersion: olderMinimum,
		},
		"list_profiles.minimum_state_version",
	)
	futureMinimum := proto.Clone(minimum).(*contractv1.StateVersion)
	futureMinimum.Generation += 100
	assertProfileListConflict(
		"profile-list-future-minimum",
		&contractv1.ListProfilesRequest{
			PageSize:            2,
			MinimumStateVersion: futureMinimum,
		},
		"list_profiles.minimum_state_version",
	)

	now = base.Add(3 * time.Minute)
	assertProfileListConflict(
		"profile-list-expired-token",
		&contractv1.ListProfilesRequest{PageSize: 2, PageToken: first.GetNextPageToken()},
		"list_profiles.page_token",
	)
	restarted := &Executor{Service: appservice.New(), Now: func() time.Time { return now }}
	restartFailure := executeEnvelopeForTest(
		t,
		restarted,
		coreReadEnvelopeForTest(
			now,
			"profile-list-restart-token",
			&contractv1.ExecuteRequest{Operation: &contractv1.ExecuteRequest_ListProfiles{
				ListProfiles: &contractv1.ListProfilesRequest{
					PageSize:  2,
					PageToken: second.GetNextPageToken(),
				},
			}},
		),
	).GetError()
	if restartFailure.GetCode() != contractv1.ErrorCode_ERROR_CODE_CONFLICT ||
		!restartFailure.GetRetryable() ||
		restartFailure.GetFieldViolations()[0].GetField() != "list_profiles.page_token" {
		t.Fatalf("restarted profile continuation error = %#v", restartFailure)
	}
}

func TestProfileSummaryMessageAllowsEmptyLegacyConfigHashAndMapsAuthorityFields(t *testing.T) {
	summary := validProfileSummaryForMappingTest()
	summary.ConfigHash = ""

	mapped, err := profileSummaryMessage(&summary)
	if err != nil {
		t.Fatalf("map legacy summary with empty config hash: %v", err)
	}
	if mapped.GetId() != summary.ID ||
		mapped.GetSourceName() != summary.SourceName ||
		mapped.GetEngine() != summary.Engine ||
		mapped.GetConfigHash() != "" ||
		mapped.GetImportedUnixSeconds() != summary.ImportedAt ||
		mapped.GetUpdatedUnixSeconds() != summary.UpdatedAt ||
		mapped.GetContentSizeBytes() != summary.ContentSizeBytes ||
		mapped.GetContentSha256() != summary.ContentSHA256 ||
		mapped.GetNodeCount() != summary.NodeCount ||
		mapped.GetProxyGroupCount() != summary.ProxyGroupCount ||
		mapped.GetRuleCount() != summary.RuleCount ||
		mapped.GetWarningCount() != summary.WarningCount ||
		mapped.GetActive() != summary.Active {
		t.Fatalf("mapped profile summary = %#v, want %#v", mapped, summary)
	}
}

func TestProfileSummaryMessageRejectsMalformedAuthorityFields(t *testing.T) {
	tests := []struct {
		name   string
		mutate func(*model.ProfileSummary)
	}{
		{name: "padded profile ID", mutate: func(summary *model.ProfileSummary) {
			summary.ID = " profile-summary"
		}},
		{name: "oversized profile ID", mutate: func(summary *model.ProfileSummary) {
			summary.ID = strings.Repeat("i", 257)
		}},
		{name: "padded source name", mutate: func(summary *model.ProfileSummary) {
			summary.SourceName = "summary.yaml "
		}},
		{name: "source name control character", mutate: func(summary *model.ProfileSummary) {
			summary.SourceName = "summary\n.yaml"
		}},
		{name: "oversized source name", mutate: func(summary *model.ProfileSummary) {
			summary.SourceName = strings.Repeat("s", 513)
		}},
		{name: "padded engine", mutate: func(summary *model.ProfileSummary) {
			summary.Engine = " mihomo"
		}},
		{name: "oversized engine", mutate: func(summary *model.ProfileSummary) {
			summary.Engine = strings.Repeat("e", 129)
		}},
		{name: "padded config hash", mutate: func(summary *model.ProfileSummary) {
			summary.ConfigHash = " config-hash"
		}},
		{name: "config hash control character", mutate: func(summary *model.ProfileSummary) {
			summary.ConfigHash = "config\x00hash"
		}},
		{name: "oversized config hash", mutate: func(summary *model.ProfileSummary) {
			summary.ConfigHash = strings.Repeat("c", 513)
		}},
		{name: "negative import time", mutate: func(summary *model.ProfileSummary) {
			summary.ImportedAt = -1
		}},
		{name: "negative update time", mutate: func(summary *model.ProfileSummary) {
			summary.UpdatedAt = -1
		}},
		{name: "empty content", mutate: func(summary *model.ProfileSummary) {
			summary.ContentSizeBytes = 0
		}},
		{name: "oversized content", mutate: func(summary *model.ProfileSummary) {
			summary.ContentSizeBytes = appservice.MaxProfileContentBytes + 1
		}},
		{name: "non-canonical content hash", mutate: func(summary *model.ProfileSummary) {
			summary.ContentSHA256 = "sha256:" + strings.Repeat("A", 64)
		}},
		{name: "node count overflow", mutate: func(summary *model.ProfileSummary) {
			summary.NodeCount = maxProfileItems + 1
		}},
		{name: "proxy group count overflow", mutate: func(summary *model.ProfileSummary) {
			summary.ProxyGroupCount = maxProfileItems + 1
		}},
		{name: "rule count overflow", mutate: func(summary *model.ProfileSummary) {
			summary.RuleCount = maxProfileRuleItems + 1
		}},
		{name: "warning count overflow", mutate: func(summary *model.ProfileSummary) {
			summary.WarningCount = maxProfileItems + 1
		}},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			summary := validProfileSummaryForMappingTest()
			test.mutate(&summary)
			if mapped, err := profileSummaryMessage(&summary); err == nil {
				t.Fatalf("malformed profile summary mapped as %#v", mapped)
			}
		})
	}
}

func validProfileSummaryForMappingTest() model.ProfileSummary {
	return model.ProfileSummary{
		ID:               "profile-summary",
		SourceName:       "summary.yaml",
		Engine:           "mihomo",
		ConfigHash:       "config-hash",
		ImportedAt:       1,
		UpdatedAt:        2,
		ContentSizeBytes: 1,
		ContentSHA256:    "sha256:" + strings.Repeat("1", 64),
		NodeCount:        1,
		ProxyGroupCount:  2,
		RuleCount:        3,
		WarningCount:     4,
		Active:           true,
	}
}

func TestExecutorGetProfileContentUsesExactBytesFenceAndReadSemantics(t *testing.T) {
	service := appservice.New()
	base := time.Now().UTC().Truncate(time.Millisecond)
	executor := &Executor{Service: service, Now: func() time.Time { return base }}
	raw := "\n# 中文字节与末尾空白\r\n" + runtimeExecutorProfile + "\n\n"
	saved, err := service.SaveProfile(context.Background(), model.ImportProfileRequest{
		SourceName: "exact-content.yaml",
		Content:    raw,
	})
	if err != nil {
		t.Fatalf("save exact content: %v", err)
	}
	listed, err := service.ListProfiles(context.Background())
	if err != nil {
		t.Fatalf("list before OP124: %v", err)
	}
	request := coreReadEnvelopeForTest(
		base,
		"profile-content",
		&contractv1.ExecuteRequest{Operation: &contractv1.ExecuteRequest_GetProfileContent{
			GetProfileContent: &contractv1.GetProfileContentRequest{
				ProfileId:             saved.ID,
				ExpectedContentSha256: saved.ContentSHA256,
			},
		}},
	)
	content := executeEnvelopeForTest(t, executor, request).GetExecute().GetGetProfileContent()
	if content.GetProfileId() != saved.ID ||
		content.GetContent() != raw ||
		content.GetContentSha256() != saved.ContentSHA256 ||
		content.GetContentSizeBytes() != uint64(len([]byte(raw))) ||
		content.GetStateVersion().GetLineage() != listed.StateVersion.Lineage ||
		content.GetStateVersion().GetGeneration() != listed.StateVersion.Generation {
		t.Fatalf("OP124 exact content response = %#v", content)
	}
	after, err := service.ListProfiles(context.Background())
	if err != nil {
		t.Fatalf("list after OP124: %v", err)
	}
	if after.StateVersion != listed.StateVersion {
		t.Fatalf("OP124 mutated state: before=%#v after=%#v", listed.StateVersion, after.StateVersion)
	}

	oldHash := saved.ContentSHA256
	updated, err := service.SaveProfile(context.Background(), model.ImportProfileRequest{
		ProfileID:                    &saved.ID,
		SourceName:                   "exact-content.yaml",
		Content:                      raw + "# changed\n",
		ExpectedProfileContentSHA256: &oldHash,
	})
	if err != nil {
		t.Fatalf("update content: %v", err)
	}
	if updated.ContentSHA256 == oldHash {
		t.Fatal("content update did not change full hash")
	}
	stale := executeEnvelopeForTest(t, executor, request).GetError()
	if stale.GetCode() != contractv1.ErrorCode_ERROR_CODE_CONFLICT ||
		len(stale.GetFieldViolations()) != 1 ||
		stale.GetFieldViolations()[0].GetField() != "get_profile_content.expected_content_sha256" {
		t.Fatalf("OP124 stale fence error = %#v", stale)
	}

	unknown := coreReadEnvelopeForTest(
		base,
		"profile-content-unknown",
		&contractv1.ExecuteRequest{Operation: &contractv1.ExecuteRequest_GetProfileContent{
			GetProfileContent: &contractv1.GetProfileContentRequest{
				ProfileId:             "profile_ffffffffffffffffffffffffffffffff",
				ExpectedContentSha256: updated.ContentSHA256,
			},
		}},
	)
	if failure := executeEnvelopeForTest(t, executor, unknown).GetError(); failure.GetCode() != contractv1.ErrorCode_ERROR_CODE_NOT_FOUND {
		t.Fatalf("OP124 unknown profile error = %#v", failure)
	}

	invalid := coreReadEnvelopeForTest(
		base,
		"profile-content-invalid",
		&contractv1.ExecuteRequest{Operation: &contractv1.ExecuteRequest_GetProfileContent{
			GetProfileContent: &contractv1.GetProfileContentRequest{
				ProfileId:             saved.ID,
				ExpectedContentSha256: strings.TrimPrefix(updated.ContentSHA256, "sha256:"),
			},
		}},
	)
	if failure := executeEnvelopeForTest(t, executor, invalid).GetError(); failure.GetCode() != contractv1.ErrorCode_ERROR_CODE_INVALID_ARGUMENT {
		t.Fatalf("OP124 invalid hash error = %#v", failure)
	}

	withMutationRef := proto.Clone(unknown).(*contractv1.RequestEnvelope)
	withMutationRef.RequestId = stringPointer("profile-content-with-ref")
	withMutationRef.MutationRef = &contractv1.MutationRef{}
	if failure := executeEnvelopeForTest(t, executor, withMutationRef).GetError(); failure.GetCode() != contractv1.ErrorCode_ERROR_CODE_INVALID_ARGUMENT ||
		len(failure.GetFieldViolations()) != 1 ||
		failure.GetFieldViolations()[0].GetField() != "mutation_ref" {
		t.Fatalf("OP124 MutationRef error = %#v", failure)
	}

	oversizedRaw := "proxies: []\n#" + strings.Repeat("x", maxProfileContentReadBytes)
	if _, err := service.SaveProfile(context.Background(), model.ImportProfileRequest{
		SourceName: "legacy-oversized.yaml",
		Content:    oversizedRaw,
	}); !errors.Is(err, appservice.ErrProfileContentTooLarge) {
		t.Fatalf("oversized product save error = %v, want ErrProfileContentTooLarge", err)
	}
}

func TestExecutorRunsAllProfileMutationsAndJournalReadsAsTypedBinary(t *testing.T) {
	service := appservice.New()
	base := time.Now().UTC().Truncate(time.Millisecond)
	executor := &Executor{Service: service, Now: func() time.Time { return base }}

	saveEnvelope := stagedSaveMutationEnvelopeForTest(
		t,
		executor,
		base,
		"profile-save",
		"journal-profile.yaml",
		runtimeExecutorProfile,
		nil,
		nil,
		901,
	)
	saved := executeEnvelopeForTest(t, executor, saveEnvelope).GetExecute().GetSaveProfile()
	if saved.GetProfileId() == "" || saved.GetMutation().GetState() != contractv1.MutationState_MUTATION_STATE_COMMITTED {
		t.Fatalf("typed save response = %#v", saved)
	}
	savedProfileID := saved.GetProfileId()
	updatedContent := runtimeExecutorProfile + "\n# stable identity update\n"
	expectedOriginalHash := canonicalContentSHA256(runtimeExecutorProfile)
	updateEnvelope := stagedSaveMutationEnvelopeForTest(
		t,
		executor,
		base,
		"profile-update",
		"journal-profile-updated.yaml",
		updatedContent,
		&savedProfileID,
		&expectedOriginalHash,
		990,
	)
	updated := executeEnvelopeForTest(t, executor, updateEnvelope).GetExecute().GetSaveProfile()
	if updated.GetProfileId() != savedProfileID ||
		updated.GetMutation().GetState() != contractv1.MutationState_MUTATION_STATE_COMMITTED {
		t.Fatalf("typed update response = %#v, want stable ID %q", updated, savedProfileID)
	}
	profiles := executeEnvelopeForTest(
		t,
		executor,
		coreReadEnvelopeForTest(
			base,
			"profile-list-after-update",
			&contractv1.ExecuteRequest{Operation: &contractv1.ExecuteRequest_ListProfiles{
				ListProfiles: &contractv1.ListProfilesRequest{},
			}},
		),
	).GetExecute().GetListProfiles()
	if len(profiles.GetProfiles()) != 1 ||
		profiles.GetActiveProfileId() != savedProfileID ||
		profiles.GetProfiles()[0].GetId() != savedProfileID ||
		profiles.GetProfiles()[0].GetContentSha256() != canonicalContentSHA256(updatedContent) ||
		profiles.GetProfiles()[0].GetContentSizeBytes() != uint64(len([]byte(updatedContent))) {
		t.Fatalf("typed profile update list = %#v", profiles)
	}
	updatedContentRead := executeEnvelopeForTest(
		t,
		executor,
		coreReadEnvelopeForTest(
			base,
			"profile-content-after-update",
			&contractv1.ExecuteRequest{Operation: &contractv1.ExecuteRequest_GetProfileContent{
				GetProfileContent: &contractv1.GetProfileContentRequest{
					ProfileId:             savedProfileID,
					ExpectedContentSha256: canonicalContentSHA256(updatedContent),
				},
			}},
		),
	).GetExecute().GetGetProfileContent()
	if updatedContentRead.GetContent() != updatedContent {
		t.Fatalf("typed profile update OP124 content = %#v", updatedContentRead)
	}
	unknownProfileID := "profile_ffffffffffffffffffffffffffffffff"
	missingExpectedHash := canonicalContentSHA256(runtimeExecutorProfile)
	unknown := stagedSaveMutationEnvelopeForTest(
		t,
		executor,
		base,
		"profile-update-unknown",
		"missing.yaml",
		runtimeExecutorProfile,
		&unknownProfileID,
		&missingExpectedHash,
		991,
	)
	unknownError := executeEnvelopeForTest(t, executor, unknown).GetError()
	if unknownError.GetCode() != contractv1.ErrorCode_ERROR_CODE_NOT_FOUND {
		t.Fatalf("unknown typed profile update error = %#v, want NOT_FOUND", unknownError)
	}

	query := coreReadEnvelopeForTest(
		base,
		"profile-query",
		&contractv1.ExecuteRequest{Operation: &contractv1.ExecuteRequest_QueryMutation{
			QueryMutation: &contractv1.QueryMutationRequest{Ref: proto.Clone(saveEnvelope.GetMutationRef()).(*contractv1.MutationRef)},
		}},
	)
	queried := executeEnvelopeForTest(t, executor, query).GetExecute().GetQueryMutation()
	if !proto.Equal(queried.GetReceipt().GetRef(), saveEnvelope.GetMutationRef()) ||
		queried.GetReceipt().GetState() != contractv1.MutationState_MUTATION_STATE_COMMITTED ||
		queried.GetTerminalError() != nil {
		t.Fatalf("typed mutation query = %#v", queried)
	}

	listed := executeEnvelopeForTest(
		t,
		executor,
		coreReadEnvelopeForTest(
			base,
			"profile-mutation-list",
			&contractv1.ExecuteRequest{Operation: &contractv1.ExecuteRequest_ListMutations{
				ListMutations: &contractv1.ListMutationsRequest{
					States:   []contractv1.MutationState{contractv1.MutationState_MUTATION_STATE_COMMITTED},
					PageSize: 16,
				},
			}},
		),
	).GetExecute().GetListMutations()
	if len(listed.GetMutations()) != 2 ||
		!proto.Equal(listed.GetMutations()[0].GetRef(), saveEnvelope.GetMutationRef()) ||
		!proto.Equal(listed.GetMutations()[1].GetRef(), updateEnvelope.GetMutationRef()) ||
		!validProtoStateVersionForTest(listed.GetSnapshotVersion()) ||
		listed.GetSnapshotUnixMs() <= 0 || listed.GetDedupeFloorUnixMs() <= 0 {
		t.Fatalf("typed mutation list = %#v", listed)
	}

	profileID := saved.GetProfileId()
	mutations := []struct {
		name      string
		operation contractv1.Operation
		payload   proto.Message
		profileID string
		nonce     int
	}{
		{"activate", contractv1.Operation_OPERATION_ACTIVATE_PROFILE, &contractv1.ActivateProfileRequest{ProfileId: profileID}, profileID, 902},
		{"rename", contractv1.Operation_OPERATION_RENAME_PROFILE, &contractv1.RenameProfileRequest{ProfileId: profileID, SourceName: "renamed.yaml"}, profileID, 903},
		{"delete", contractv1.Operation_OPERATION_DELETE_PROFILE, &contractv1.DeleteProfileRequest{ProfileId: profileID}, profileID, 904},
	}
	for _, mutation := range mutations {
		payload := mutation.payload
		switch mutation.operation {
		case contractv1.Operation_OPERATION_RENAME_PROFILE:
			payload = &contractv1.RenameProfileRequest{
				ProfileId:  mutation.profileID,
				SourceName: "renamed.yaml",
				Owner: profileCatalogMutationOwnerMessageForTest(
					t,
					service,
					mutation.profileID,
				),
			}
		case contractv1.Operation_OPERATION_DELETE_PROFILE:
			payload = &contractv1.DeleteProfileRequest{
				ProfileId: mutation.profileID,
				Owner: profileCatalogMutationOwnerMessageForTest(
					t,
					service,
					mutation.profileID,
				),
			}
		}
		envelope := runtimeMutationEnvelopeForTest(
			t, base, "profile-"+mutation.name, mutation.operation, payload, mutation.nonce,
		)
		response := executeEnvelopeForTest(t, executor, envelope).GetExecute()
		var gotID string
		var receipt *contractv1.MutationReceipt
		switch mutation.operation {
		case contractv1.Operation_OPERATION_ACTIVATE_PROFILE:
			gotID, receipt = response.GetActivateProfile().GetProfileId(), response.GetActivateProfile().GetMutation()
		case contractv1.Operation_OPERATION_RENAME_PROFILE:
			gotID, receipt = response.GetRenameProfile().GetProfileId(), response.GetRenameProfile().GetMutation()
		case contractv1.Operation_OPERATION_DELETE_PROFILE:
			gotID, receipt = response.GetDeleteProfile().GetProfileId(), response.GetDeleteProfile().GetMutation()
		}
		if gotID != mutation.profileID || receipt.GetState() != contractv1.MutationState_MUTATION_STATE_COMMITTED {
			t.Fatalf("typed %s response id=%q receipt=%#v", mutation.name, gotID, receipt)
		}
	}
}

func profileCatalogMutationOwnerMessageForTest(
	t *testing.T,
	service *appservice.Service,
	profileID string,
) *contractv1.ProfileCatalogMutationOwner {
	t.Helper()
	catalog, err := service.ListProfiles(context.Background())
	if err != nil {
		t.Fatalf("list profile catalog owner: %v", err)
	}
	version, err := stateVersionMessage(catalog.StateVersion)
	if err != nil {
		t.Fatalf("map profile catalog owner version: %v", err)
	}
	for index := range catalog.Profiles {
		summary := &catalog.Profiles[index]
		if summary.ID != profileID {
			continue
		}
		mapped, err := profileSummaryMessage(summary)
		if err != nil {
			t.Fatalf("map profile catalog owner summary: %v", err)
		}
		return &contractv1.ProfileCatalogMutationOwner{
			CatalogStateVersion:    version,
			CatalogActiveProfileId: catalog.ActiveProfileID,
			Summary:                mapped,
		}
	}
	t.Fatalf("profile catalog owner target %q is missing", profileID)
	return nil
}

// OP162/163/164 replace the old probe-created cache's read/clear/restore
// positive path. Original policy/overlay/diagnostic journal abilities remain
// exercised, while diagnostic DTOs never authorize scoped execution.
func TestExecutorRunsRuntimeReadAndCurrentScopedJournaledMutations(t *testing.T) {
	f := newEnhancementControlFixture(t, true)
	service, profileID, base, executor := f.svc, f.profile, f.base, f.e
	initial := executeRuntimeReadForTest(t, executor, profileID, base, "runtime-read-initial")
	if initial.GetProfileId() != profileID || !validProtoStateVersionForTest(initial.GetStateVersion()) || initial.GetRuntimePolicy() == nil {
		t.Fatalf("initial runtime response = %#v", initial)
	}

	policy := &contractv1.UpsertRuntimePolicyRequest{
		ProfileId: profileID,
		Policy: &contractv1.RuntimePolicyCommand{
			Enabled:          boolPointer(true),
			CandidatePaths:   []*contractv1.PathRef{{Type: contractv1.PathType_PATH_TYPE_DIRECT}},
			Strategy:         contractv1.RuntimeStrategy_RUNTIME_STRATEGY_LATENCY_FIRST,
			LogLevel:         contractv1.RuntimeLogLevel_RUNTIME_LOG_LEVEL_INFO,
			CacheTtlSeconds:  3600,
			SuspectThreshold: 2,
			ProbeTimeoutMs:   5000,
			ProbeExpected:    "auto",
			BandwidthBytes:   524288,
		},
	}
	policyEnvelope := runtimeMutationEnvelopeForTest(
		t,
		base,
		"runtime-policy",
		contractv1.Operation_OPERATION_UPSERT_RUNTIME_POLICY,
		policy,
		1,
	)
	policyResponse := executeEnvelopeForTest(t, executor, policyEnvelope)
	policyCommit := policyResponse.GetExecute().GetUpsertRuntimePolicy()
	requireRuntimeCommitForTest(t, policyCommit, profileID)
	policyVersion := proto.Clone(policyCommit.GetMutation().GetStateVersion()).(*contractv1.StateVersion)

	// A lost response followed by the exact same ref is a replay, not a second
	// business write. The compact receipt retains the original generation.
	replayed := executeEnvelopeForTest(t, executor, policyEnvelope).GetExecute().GetUpsertRuntimePolicy()
	requireRuntimeCommitForTest(t, replayed, profileID)
	if !proto.Equal(replayed.GetMutation().GetStateVersion(), policyVersion) {
		t.Fatalf("policy replay version = %#v, want %#v", replayed.GetMutation().GetStateVersion(), policyVersion)
	}

	create := &contractv1.UpsertRuleOverlayRequest{
		ProfileId: profileID,
		Action:    &contractv1.UpsertRuleOverlayRequest_Create{Create: runtimeRuleCommandForTest("typed.example")},
	}
	executeRuntimeMutationForTest(
		t, executor, base, "runtime-rule-create", contractv1.Operation_OPERATION_UPSERT_RULE_OVERLAY,
		create, 2,
	)
	afterCreate := executeRuntimeReadForTest(t, executor, profileID, base, "runtime-read-after-create")
	if len(afterCreate.GetRuleOverlays()) != 1 || afterCreate.GetRuleOverlays()[0].GetId() == "" {
		t.Fatalf("created rule projection = %#v", afterCreate.GetRuleOverlays())
	}
	ruleID := afterCreate.GetRuleOverlays()[0].GetId()

	update := &contractv1.UpsertRuleOverlayRequest{
		ProfileId: profileID,
		Action: &contractv1.UpsertRuleOverlayRequest_Update{Update: &contractv1.UpdateRuleOverlayCommand{
			RuleId: ruleID,
			Rule:   runtimeRuleCommandForTest("updated.example"),
		}},
	}
	executeRuntimeMutationForTest(
		t, executor, base, "runtime-rule-update", contractv1.Operation_OPERATION_UPSERT_RULE_OVERLAY,
		update, 3,
	)

	deleteRule := &contractv1.DeleteRuleOverlayRequest{ProfileId: profileID, RuleId: ruleID}
	executeRuntimeMutationForTest(
		t, executor, base, "runtime-rule-delete", contractv1.Operation_OPERATION_DELETE_RULE_OVERLAY,
		deleteRule, 4,
	)

	if _, err := service.ReportMetricSamples(context.Background(), model.ReportMetricSampleRequest{
		ProfileID: profileID,
		Provenance: modelRuntimeEvidenceProvenanceForExecutorTest(
			t,
			service,
			profileID,
		),
		Samples: []model.MetricSample{{
			ID:         "executor-cache-seed",
			ProfileID:  profileID,
			MatchKind:  "DOMAIN",
			MatchValue: "cache.example",
			Path:       model.PathRef{Type: "direct"},
			Success:    true,
			LatencyMS:  10,
		}},
	}); err != nil {
		t.Fatalf("retain automatic-probe diagnostic: %v", err)
	}
	// SQLite telemetry remains a deferred batch until the ordinary public
	// durability barrier; a committed read correctly shows its prior baseline.
	if err := service.Flush(context.Background()); err != nil {
		t.Fatal("commit diagnostic batch", err)
	}
	diagnostic := executeRuntimeReadForTest(t, executor, profileID, base, "runtime-diagnostic-inert")
	if len(diagnostic.GetDecisionCache()) != 0 || len(diagnostic.GetMetricSamples()) != 1 {
		t.Fatal("automatic-probe diagnostic became implicit learning", diagnostic)
	}
	seed := seedScopedRuntimeLearningForExecutorTest(t, f, "cache.example", 0, 893001)
	other := seed
	other.query.Target.Identity.Value = "other-cache.example"
	ingestScopedRuntimeOutcomeForExecutorTest(t, other, "trusted-control:other-cache.example")
	before := scopedRuntimeCacheReadForExecutorTest(t, f, "runtime-scoped-before", &contractv1.ReadRuntimeEnhancementTargetCacheRequest{Selector: &contractv1.ReadRuntimeEnhancementTargetCacheRequest_First{First: &contractv1.RuntimeEnhancementTargetCachePageFirst{ProfileId: profileID, PageSize: 8}}})
	if len(before.Entries) != 2 || before.TotalEntries != 2 {
		t.Fatal("public scoped seed missing", before)
	}
	beforeEntry := scopedRuntimeCacheEntryForExecutorTest(t, before, "cache.example")
	beforeOther := scopedRuntimeCacheEntryForExecutorTest(t, before, "other-cache.example")
	configured, err := service.RuntimeConfig(context.Background(), model.ListRuntimeConfigRequest{ProfileID: profileID})
	if err != nil {
		t.Fatal(err)
	}
	if beforeEntry.ValidUntilUnixMs <= time.Now().UnixMilli() {
		t.Fatal("public scoped seed already expired", beforeEntry)
	}
	clearEnvelope := runtimeMutationEnvelopeForTest(t, time.Now(), "runtime-scoped-clear", contractv1.Operation_OPERATION_CLEAR_RUNTIME_ENHANCEMENT_TARGET_CACHE,
		&contractv1.ClearRuntimeEnhancementTargetCacheRequest{ProfileId: profileID, ExpectedCacheRevision: before.CacheRevision,
			Scope: &contractv1.ClearRuntimeEnhancementTargetCacheRequest_Target{Target: runtimeTargetIdentityMessage(seed.query.Target.Identity)}}, 893002)
	clearedResponse := executeEnvelopeForTest(t, executor, clearEnvelope)
	cleared := clearedResponse.GetExecute().GetClearRuntimeEnhancementTargetCache()
	if clearedResponse.GetError() != nil || cleared == nil || cleared.Mutation.State != contractv1.MutationState_MUTATION_STATE_COMMITTED || cleared.Result.AffectedTargets != 1 || cleared.Result.SnapshotId == "" {
		t.Fatal("current exact-target journal clear failed", clearedResponse)
	}
	afterClear := scopedRuntimeCacheReadForExecutorTest(t, f, "runtime-scoped-after-clear", &contractv1.ReadRuntimeEnhancementTargetCacheRequest{Selector: &contractv1.ReadRuntimeEnhancementTargetCacheRequest_First{First: &contractv1.RuntimeEnhancementTargetCachePageFirst{ProfileId: profileID, PageSize: 8}}})
	if len(afterClear.Entries) != 1 || !proto.Equal(afterClear.Entries[0], beforeOther) || afterClear.SavedSnapshotId != cleared.Result.SnapshotId || len(afterClear.SavedTargets) != 1 || afterClear.SavedTargets[0].Value != "cache.example" {
		t.Fatal("clear lost actual rollback scope", afterClear)
	}
	if _, hot := other.learner.Read(other.lease, other.query, time.Now().UnixMilli()); !hot {
		t.Fatal("exact-target clear revoked another target's actual health")
	}
	if _, hot := seed.learner.Read(seed.lease, seed.query, time.Now().UnixMilli()); hot {
		t.Fatal("journal clear retained authenticated health")
	}
	restoreEnvelope := runtimeMutationEnvelopeForTest(t, time.Now(), "runtime-scoped-restore", contractv1.Operation_OPERATION_RESTORE_RUNTIME_ENHANCEMENT_TARGET_CACHE,
		&contractv1.RestoreRuntimeEnhancementTargetCacheRequest{ProfileId: profileID, ExpectedCacheRevision: afterClear.CacheRevision, SnapshotId: cleared.Result.SnapshotId}, 893003)
	restoredResponse := executeEnvelopeForTest(t, executor, restoreEnvelope)
	restored := restoredResponse.GetExecute().GetRestoreRuntimeEnhancementTargetCache()
	if restoredResponse.GetError() != nil || restored == nil || restored.Mutation.State != contractv1.MutationState_MUTATION_STATE_COMMITTED || restored.Result.AffectedTargets != 1 {
		t.Fatal("current scoped journal restore failed", restoredResponse)
	}
	afterRestore := scopedRuntimeCacheReadForExecutorTest(t, f, "runtime-scoped-after-restore", &contractv1.ReadRuntimeEnhancementTargetCacheRequest{Selector: &contractv1.ReadRuntimeEnhancementTargetCacheRequest_First{First: &contractv1.RuntimeEnhancementTargetCachePageFirst{ProfileId: profileID, PageSize: 8}}})
	if len(afterRestore.Entries) != 2 || !proto.Equal(scopedRuntimeCacheEntryForExecutorTest(t, afterRestore, "cache.example"), beforeEntry) || !proto.Equal(scopedRuntimeCacheEntryForExecutorTest(t, afterRestore, "other-cache.example"), beforeOther) {
		t.Fatal("restore changed original facts or extended their deadline", afterRestore)
	}
	if _, hot := seed.learner.Read(seed.lease, seed.query, time.Now().UnixMilli()); !hot {
		t.Fatal("same-process exact restore lost authentic scoped health")
	}
	for _, journal := range []struct {
		envelope *contractv1.RequestEnvelope
		result   *contractv1.RuntimeEnhancementTargetCacheMutationResponse
	}{{clearEnvelope, cleared}, {restoreEnvelope, restored}} {
		replay := executeEnvelopeForTest(t, executor, journal.envelope)
		var replayed *contractv1.RuntimeEnhancementTargetCacheMutationResponse
		if journal.envelope.MutationRef.Operation == contractv1.Operation_OPERATION_CLEAR_RUNTIME_ENHANCEMENT_TARGET_CACHE {
			replayed = replay.GetExecute().GetClearRuntimeEnhancementTargetCache()
		} else {
			replayed = replay.GetExecute().GetRestoreRuntimeEnhancementTargetCache()
		}
		query := executeEnvelopeForTest(t, executor, coreReadEnvelopeForTest(time.Now(), "runtime-scoped-query", &contractv1.ExecuteRequest{Operation: &contractv1.ExecuteRequest_QueryMutation{
			QueryMutation: &contractv1.QueryMutationRequest{Ref: journal.envelope.MutationRef},
		}}))
		if replay.GetError() != nil || !proto.Equal(replayed, journal.result) || query.GetError() != nil || !proto.Equal(query.GetExecute().GetQueryMutation().EnhancementTargetCache, journal.result.Result) {
			t.Fatal("scoped terminal replay/query lost original typed receipt", replay, query)
		}
	}
	clearDiagnostics := &contractv1.ClearRuntimeDiagnosticsRequest{ProfileId: profileID}
	executeRuntimeMutationForTest(
		t, executor, base, "runtime-diagnostics-clear", contractv1.Operation_OPERATION_CLEAR_RUNTIME_DIAGNOSTICS,
		clearDiagnostics, 7,
	)
	final := executeRuntimeReadForTest(t, executor, profileID, base, "runtime-read-final")
	if len(final.GetDecisionCache()) != 0 || len(final.GetMetricSamples()) != 0 || len(final.GetObservations()) != 0 {
		t.Fatalf("diagnostic clear projection = %#v", final)
	}
	stillScoped := scopedRuntimeCacheReadForExecutorTest(t, f, "runtime-scoped-after-diagnostics", &contractv1.ReadRuntimeEnhancementTargetCacheRequest{Selector: &contractv1.ReadRuntimeEnhancementTargetCacheRequest_First{First: &contractv1.RuntimeEnhancementTargetCachePageFirst{ProfileId: profileID, PageSize: 8}}})
	if len(stillScoped.Entries) != 2 || stillScoped.CacheRevision != afterRestore.CacheRevision || !proto.Equal(scopedRuntimeCacheEntryForExecutorTest(t, stillScoped, "cache.example"), beforeEntry) || !proto.Equal(scopedRuntimeCacheEntryForExecutorTest(t, stillScoped, "other-cache.example"), beforeOther) || len(f.read(t).Slots) != 1 {
		t.Fatal("diagnostic clear altered separate scoped history or consent", stillScoped)
	}
	preserved, err := service.RuntimeConfig(context.Background(), model.ListRuntimeConfigRequest{ProfileID: profileID})
	if err != nil || preserved.ConfigurationRevision != configured.ConfigurationRevision || preserved.Profile.ContentSHA256 != configured.Profile.ContentSHA256 || !reflect.DeepEqual(preserved.RuntimePolicy, configured.RuntimePolicy) || !reflect.DeepEqual(preserved.RuleOverlays, configured.RuleOverlays) {
		t.Fatal("positive cache journal/diagnostic commands changed original configuration", preserved, err)
	}
}

func TestExecutorRejectsInvalidRuntimeEnvelopeAndCorrelation(t *testing.T) {
	service := appservice.New()
	profile, err := service.SaveProfile(context.Background(), model.ImportProfileRequest{
		SourceName: "invalid-runtime-envelope.yaml",
		Content:    runtimeExecutorProfile,
	})
	if err != nil {
		t.Fatalf("save profile: %v", err)
	}
	base := time.Now().UTC().Truncate(time.Millisecond)
	executor := &Executor{Service: service, Now: func() time.Time { return base }}
	policy := &contractv1.UpsertRuntimePolicyRequest{
		ProfileId: profile.ID,
		Policy: &contractv1.RuntimePolicyCommand{
			Enabled:          boolPointer(true),
			CandidatePaths:   []*contractv1.PathRef{{Type: contractv1.PathType_PATH_TYPE_DIRECT}},
			Strategy:         contractv1.RuntimeStrategy_RUNTIME_STRATEGY_BALANCED,
			LogLevel:         contractv1.RuntimeLogLevel_RUNTIME_LOG_LEVEL_ERROR,
			CacheTtlSeconds:  3600,
			SuspectThreshold: 2,
			ProbeTimeoutMs:   5000,
			ProbeExpected:    "auto",
			BandwidthBytes:   524288,
		},
	}
	envelope := runtimeMutationEnvelopeForTest(
		t, base, "invalid-fingerprint", contractv1.Operation_OPERATION_UPSERT_RUNTIME_POLICY,
		policy, 20,
	)
	envelope.MutationRef.PayloadFingerprint = "sha256:" + stringsRepeat("0", 64)
	response := executeEnvelopeForTest(t, executor, envelope)
	if response.GetError().GetCode() != contractv1.ErrorCode_ERROR_CODE_INVALID_ARGUMENT {
		t.Fatalf("wrong fingerprint response = %#v", response.GetError())
	}

	read := runtimeReadEnvelopeForTest(profile.ID, base, "read-with-ref")
	read.MutationRef = proto.Clone(envelope.MutationRef).(*contractv1.MutationRef)
	response = executeEnvelopeForTest(t, executor, read)
	if response.GetError().GetCode() != contractv1.ErrorCode_ERROR_CODE_INVALID_ARGUMENT {
		t.Fatalf("read MutationRef response = %#v", response.GetError())
	}

	missing := runtimeReadEnvelopeForTest("missing-profile", base, "read-missing")
	response = executeEnvelopeForTest(t, executor, missing)
	if response.GetError().GetCode() != contractv1.ErrorCode_ERROR_CODE_NOT_FOUND {
		t.Fatalf("missing profile response = %#v", response.GetError())
	}

	oversized := runtimeReadEnvelopeForTest(profile.ID, base, "read-oversized-limit")
	oversized.GetExecute().GetGetRuntimeConfig().ObservationLimit = maxObservationLimit + 1
	response = executeEnvelopeForTest(t, executor, oversized)
	if response.GetError().GetCode() != contractv1.ErrorCode_ERROR_CODE_INVALID_ARGUMENT {
		t.Fatalf("oversized limit response = %#v", response.GetError())
	}

	unknownWire := marshalEnvelopeForTest(t, runtimeReadEnvelopeForTest(profile.ID, base, "read-unknown"))
	unknownWire = protowire.AppendTag(unknownWire, 99, protowire.VarintType)
	unknownWire = protowire.AppendVarint(unknownWire, 1)
	var unknownResponse contractv1.ResponseEnvelope
	if err := proto.Unmarshal(executor.Execute(context.Background(), unknownWire), &unknownResponse); err != nil {
		t.Fatalf("decode unknown-field response: %v", err)
	}
	if unknownResponse.GetError().GetCode() != contractv1.ErrorCode_ERROR_CODE_INVALID_ARGUMENT {
		t.Fatalf("unknown field response = %#v", unknownResponse.GetError())
	}
}

func TestExecutorPreparesPureTunnelArtifactFromCoveringStateVersion(t *testing.T) {
	service := appservice.New()
	profile, err := service.SaveProfile(context.Background(), model.ImportProfileRequest{
		SourceName: "prepare-tunnel-artifact.yaml",
		Content:    runtimeExecutorProfile,
	})
	if err != nil {
		t.Fatalf("save profile: %v", err)
	}
	before, err := service.RuntimeConfig(context.Background(), model.ListRuntimeConfigRequest{ProfileID: profile.ID})
	if err != nil {
		t.Fatalf("runtime config before prepare: %v", err)
	}
	base := time.Now().UTC().Truncate(time.Millisecond)
	executor := &Executor{Service: service, Now: func() time.Time { return base }}

	request := prepareTunnelArtifactEnvelopeForTest(
		profile.ID,
		before.StateVersion,
		base,
		"prepare-tunnel-artifact",
	)
	requestedCapability := request.GetExecute().GetPrepareTunnelArtifact().GetHostExecutionCapability()
	response := executeEnvelopeForTest(t, executor, request)
	artifact := response.GetExecute().GetPrepareTunnelArtifact()
	if response.GetError() != nil || artifact == nil {
		t.Fatalf("prepare tunnel artifact response = %#v", response)
	}
	if artifact.GetProfileId() != profile.ID ||
		artifact.GetTarget() != contractv1.TunnelArtifactTarget_TUNNEL_ARTIFACT_TARGET_MIHOMO ||
		artifact.GetConfigYaml() == "" || artifact.GetValidUntilUnixSeconds() != 0 ||
		!validProtoStateVersionForTest(artifact.GetSourceStateVersion()) {
		t.Fatalf("prepare tunnel artifact projection = %#v", artifact)
	}
	source, err := modelStateVersion(artifact.GetSourceStateVersion())
	if err != nil || !source.Covers(before.StateVersion) {
		t.Fatalf("source version = %#v, minimum = %#v, err = %v", source, before.StateVersion, err)
	}
	digest := sha256.Sum256([]byte(artifact.GetConfigYaml()))
	if artifact.GetConfigHash() != hex.EncodeToString(digest[:]) {
		t.Fatalf("config hash = %q, want full SHA-256 %q", artifact.GetConfigHash(), hex.EncodeToString(digest[:]))
	}
	if !proto.Equal(artifact.GetHostExecutionCapability(), requestedCapability) {
		t.Fatalf(
			"host execution capability echo = %#v, want exact request %#v",
			artifact.GetHostExecutionCapability(),
			requestedCapability,
		)
	}
	executionSummary := artifact.GetExecutionSummary()
	mihomoSummary := executionSummary.GetMihomo()
	if executionSummary == nil || mihomoSummary == nil ||
		mihomoSummary.GetTunExecutionMode() != contractv1.TunnelArtifactTunExecutionMode_TUNNEL_ARTIFACT_TUN_EXECUTION_MODE_HOST_EXTERNAL_FD ||
		mihomoSummary.GetHostAutoRouteEnabled() ||
		mihomoSummary.GetHostStrictRouteEnabled() ||
		mihomoSummary.GetConfigTunEnabled() ||
		mihomoSummary.GetConfigAutoRouteEnabled() ||
		mihomoSummary.GetConfigStrictRouteEnabled() ||
		mihomoSummary.GetConfigRouteAutoDetectInterfaceEnabled() ||
		!mihomoSummary.GetDnsHijackEnabled() ||
		mihomoSummary.GetTunStack() != "system" ||
		mihomoSummary.GetTunMtu() != 1400 ||
		mihomoSummary.GetRouteRuleCount() != 1 ||
		mihomoSummary.GetProxyCount() != 1 ||
		mihomoSummary.GetProxyGroupCount() != 1 ||
		mihomoSummary.FirstMatchRuleTarget == nil ||
		mihomoSummary.GetFirstMatchRuleTarget() != "AUTO" {
		t.Fatalf("typed Mihomo execution summary = %#v", executionSummary)
	}
	for _, want := range []string{
		"mtu: 1400",
		"auto-route: false",
		"strict-route: false",
		"auto-detect-interface: false",
		"dns-hijack:",
		"- any:53",
		"- tcp://any:53",
	} {
		if !strings.Contains(artifact.GetConfigYaml(), want) {
			t.Fatalf("compiled artifact omitted explicit Host execution value %q:\n%s", want, artifact.GetConfigYaml())
		}
	}
	after, err := service.RuntimeConfig(context.Background(), model.ListRuntimeConfigRequest{ProfileID: profile.ID})
	if err != nil {
		t.Fatalf("runtime config after prepare: %v", err)
	}
	if after.StateVersion != before.StateVersion {
		t.Fatalf("pure prepare advanced state version from %#v to %#v", before.StateVersion, after.StateVersion)
	}
}

func TestExecutorPreviewsBoundStagedProfileArtifactWithoutStateMutation(t *testing.T) {
	service := appservice.New()
	baseProfile, err := service.SaveProfile(context.Background(), model.ImportProfileRequest{
		SourceName: "preview-base.yaml",
		Content:    runtimeExecutorProfile,
	})
	if err != nil {
		t.Fatalf("save base profile: %v", err)
	}
	before, err := service.RuntimeConfig(
		context.Background(),
		model.ListRuntimeConfigRequest{ProfileID: baseProfile.ID},
	)
	if err != nil {
		t.Fatalf("runtime config before preview: %v", err)
	}
	base := time.Now().UTC().Truncate(time.Millisecond)
	executor := &Executor{Service: service, Now: func() time.Time { return base }}
	draftContent := runtimeExecutorProfile + "\n# staged unsaved draft\n"
	request := previewProfileArtifactEnvelopeForTest(
		t,
		executor,
		draftContent,
		&baseProfile.ID,
		&baseProfile.ContentSHA256,
		before.StateVersion,
		base,
		"preview-profile-artifact",
		126,
	)
	requested := request.GetExecute().GetPreviewProfileArtifact()
	lease := proto.Clone(request.GetProfileContentLease()).(*contractv1.ProfileContentLease)
	response := executeEnvelopeForTest(t, executor, request)
	preview := response.GetExecute().GetPreviewProfileArtifact()
	if response.GetError() != nil || preview == nil {
		t.Fatalf("preview profile artifact response = %#v", response)
	}
	if !proto.Equal(preview.GetContentDescriptor(), requested.GetContentDescriptor()) ||
		preview.BaseProfileId == nil ||
		preview.GetBaseProfileId() != baseProfile.ID ||
		preview.GetTarget() != contractv1.TunnelArtifactTarget_TUNNEL_ARTIFACT_TARGET_MIHOMO ||
		preview.GetConfigYaml() == "" ||
		preview.GetValidUntilUnixSeconds() != 0 ||
		!validProtoStateVersionForTest(preview.GetSourceStateVersion()) ||
		!proto.Equal(
			preview.GetHostExecutionCapability(),
			requested.GetHostExecutionCapability(),
		) ||
		preview.GetExecutionSummary().GetMihomo() == nil {
		t.Fatalf("preview profile artifact projection = %#v", preview)
	}
	source, err := modelStateVersion(preview.GetSourceStateVersion())
	if err != nil || !source.Covers(before.StateVersion) {
		t.Fatalf(
			"preview source version = %#v, minimum = %#v, err = %v",
			source,
			before.StateVersion,
			err,
		)
	}
	digest := sha256.Sum256([]byte(preview.GetConfigYaml()))
	if preview.GetConfigHash() != hex.EncodeToString(digest[:]) {
		t.Fatalf(
			"preview config hash = %q, want %q",
			preview.GetConfigHash(),
			hex.EncodeToString(digest[:]),
		)
	}
	after, err := service.RuntimeConfig(
		context.Background(),
		model.ListRuntimeConfigRequest{ProfileID: baseProfile.ID},
	)
	if err != nil {
		t.Fatalf("runtime config after preview: %v", err)
	}
	if !reflect.DeepEqual(after, before) {
		t.Fatalf("pure staged preview changed runtime state\nbefore: %#v\nafter: %#v", before, after)
	}

	staleHash := "sha256:" + strings.Repeat("0", 64)
	request.GetExecute().GetPreviewProfileArtifact().ExpectedBaseProfileContentSha256 =
		&staleHash
	response = executeEnvelopeForTest(t, executor, request)
	if response.GetError().GetCode() != contractv1.ErrorCode_ERROR_CODE_CONFLICT ||
		response.GetError().GetFieldViolations()[0].GetField() !=
			"preview_profile_artifact.expected_base_profile_content_sha256" {
		t.Fatalf("stale preview base fence response = %#v", response)
	}

	request.GetExecute().GetPreviewProfileArtifact().ExpectedBaseProfileContentSha256 = nil
	response = executeEnvelopeForTest(t, executor, request)
	if response.GetError().GetCode() != contractv1.ErrorCode_ERROR_CODE_INVALID_ARGUMENT ||
		response.GetError().GetFieldViolations()[0].GetField() !=
			"preview_profile_artifact.base_profile_id" {
		t.Fatalf("partial preview base fence response = %#v", response)
	}

	request.GetExecute().GetPreviewProfileArtifact().BaseProfileId = nil
	request.ProfileContentLease = nil
	response = executeEnvelopeForTest(t, executor, request)
	if response.GetError().GetCode() != contractv1.ErrorCode_ERROR_CODE_INVALID_ARGUMENT ||
		response.GetError().GetFieldViolations()[0].GetField() != "profile_content_lease" {
		t.Fatalf("lease-less preview response = %#v", response)
	}

	request.ProfileContentLease = lease
	request.GetExecute().GetPreviewProfileArtifact().SmartRouting = nil
	response = executeEnvelopeForTest(t, executor, request)
	if response.GetError().GetCode() != contractv1.ErrorCode_ERROR_CODE_INVALID_ARGUMENT ||
		response.GetError().GetFieldViolations()[0].GetField() !=
			"preview_profile_artifact.smart_routing" {
		t.Fatalf("implicit smart-routing preview response = %#v", response)
	}
}

func TestExecutorRejectsRetiredTunnelArtifactTarget(t *testing.T) {
	base := time.Unix(1_700_000_000, 0).UTC()
	executor := &Executor{Service: appservice.New(), Now: func() time.Time { return base }}
	request := prepareTunnelArtifactEnvelopeForTest(
		"profile-shelved-target",
		model.StateVersion{Lineage: "s1:11111111111111111111111111111111", Generation: 1},
		base,
		"prepare-shelved-target",
	)
	request.GetExecute().GetPrepareTunnelArtifact().Target =
		contractv1.TunnelArtifactTarget_TUNNEL_ARTIFACT_TARGET_SING_BOX

	response := executeEnvelopeForTest(t, executor, request)
	if response.GetExecute() != nil ||
		response.GetError().GetCode() != contractv1.ErrorCode_ERROR_CODE_INVALID_ARGUMENT ||
		response.GetError().GetRetryable() ||
		len(response.GetError().GetFieldViolations()) != 1 ||
		response.GetError().GetFieldViolations()[0].GetField() != "prepare_tunnel_artifact.target" {
		t.Fatalf("retired target response = %#v", response)
	}
}

func TestTunnelArtifactHostExecutionCapabilityMappingPreservesExactTypedValues(t *testing.T) {
	requested := tunnelArtifactHostExecutionCapabilityForTest()
	mapped, err := modelTunnelArtifactHostExecutionCapability(requested)
	if err != nil {
		t.Fatalf("map request capability: %v", err)
	}
	if mapped.Platform != model.HostPlatformLinux ||
		mapped.OwnerRuleResolution != model.TunnelArtifactOwnerRuleResolutionUnavailable ||
		mapped.Tun.AutoRoute == nil || *mapped.Tun.AutoRoute ||
		mapped.Tun.StrictRoute == nil || *mapped.Tun.StrictRoute ||
		mapped.RouteAutoDetectInterface == nil || *mapped.RouteAutoDetectInterface {
		t.Fatalf("mapped capability synthesized platform defaults: %#v", mapped)
	}
	roundTrip, err := tunnelArtifactHostExecutionCapabilityMessage(mapped)
	if err != nil {
		t.Fatalf("map response capability: %v", err)
	}
	if !proto.Equal(roundTrip, requested) {
		t.Fatalf("capability round trip = %#v, want %#v", roundTrip, requested)
	}
}

func TestExecutorRejectsMissingOrInvalidTunnelArtifactHostExecutionCapability(t *testing.T) {
	base := time.Unix(1_700_000_000, 0).UTC()
	executor := &Executor{Service: appservice.New(), Now: func() time.Time { return base }}
	minimum := model.StateVersion{
		Lineage:    "s1:11111111111111111111111111111111",
		Generation: 1,
	}
	tests := []struct {
		name  string
		field string
		alter func(*contractv1.PrepareTunnelArtifactRequest)
	}{
		{
			name:  "missing capability",
			field: tunnelArtifactHostExecutionCapabilityField,
			alter: func(request *contractv1.PrepareTunnelArtifactRequest) {
				request.HostExecutionCapability = nil
			},
		},
		{
			name:  "invalid capability identifier",
			field: tunnelArtifactHostExecutionCapabilityField + ".capability_id",
			alter: func(request *contractv1.PrepareTunnelArtifactRequest) {
				request.HostExecutionCapability.CapabilityId = "Linux Test"
			},
		},
		{
			name:  "zero capability revision",
			field: tunnelArtifactHostExecutionCapabilityField + ".revision",
			alter: func(request *contractv1.PrepareTunnelArtifactRequest) {
				request.HostExecutionCapability.Revision = 0
			},
		},
		{
			name:  "unspecified platform",
			field: tunnelArtifactHostExecutionCapabilityField + ".platform",
			alter: func(request *contractv1.PrepareTunnelArtifactRequest) {
				request.HostExecutionCapability.Platform = contractv1.Platform_PLATFORM_UNSPECIFIED
			},
		},
		{
			name:  "unknown platform",
			field: tunnelArtifactHostExecutionCapabilityField + ".platform",
			alter: func(request *contractv1.PrepareTunnelArtifactRequest) {
				request.HostExecutionCapability.Platform = contractv1.Platform(99)
			},
		},
		{
			name:  "unspecified ingress",
			field: tunnelArtifactHostExecutionCapabilityField + ".ingress_mode",
			alter: func(request *contractv1.PrepareTunnelArtifactRequest) {
				request.HostExecutionCapability.IngressMode =
					contractv1.TunnelArtifactIngressMode_TUNNEL_ARTIFACT_INGRESS_MODE_UNSPECIFIED
			},
		},
		{
			name:  "missing tun",
			field: tunnelArtifactHostExecutionCapabilityField + ".tun",
			alter: func(request *contractv1.PrepareTunnelArtifactRequest) {
				request.HostExecutionCapability.Tun = nil
			},
		},
		{
			name:  "invalid tun prefix",
			field: tunnelArtifactHostExecutionCapabilityField + ".tun.addresses[0]",
			alter: func(request *contractv1.PrepareTunnelArtifactRequest) {
				request.HostExecutionCapability.Tun.Addresses[0] = "10.77.0.1"
			},
		},
		{
			name:  "invalid tun mtu",
			field: tunnelArtifactHostExecutionCapabilityField + ".tun.mtu",
			alter: func(request *contractv1.PrepareTunnelArtifactRequest) {
				request.HostExecutionCapability.Tun.Mtu = 575
			},
		},
		{
			name:  "unspecified dns capture",
			field: tunnelArtifactHostExecutionCapabilityField + ".tun.dns_capture_mode",
			alter: func(request *contractv1.PrepareTunnelArtifactRequest) {
				request.HostExecutionCapability.Tun.DnsCaptureMode =
					contractv1.TunnelArtifactDNSCaptureMode_TUNNEL_ARTIFACT_DNS_CAPTURE_MODE_UNSPECIFIED
			},
		},
		{
			name:  "dns outside tun prefix",
			field: tunnelArtifactHostExecutionCapabilityField + ".tun.dns_addresses[0]",
			alter: func(request *contractv1.PrepareTunnelArtifactRequest) {
				request.HostExecutionCapability.Tun.DnsAddresses[0] = "10.88.0.2"
			},
		},
		{
			name:  "missing explicit auto route",
			field: tunnelArtifactHostExecutionCapabilityField + ".tun.auto_route",
			alter: func(request *contractv1.PrepareTunnelArtifactRequest) {
				request.HostExecutionCapability.Tun.AutoRoute = nil
			},
		},
		{
			name:  "missing explicit strict route",
			field: tunnelArtifactHostExecutionCapabilityField + ".tun.strict_route",
			alter: func(request *contractv1.PrepareTunnelArtifactRequest) {
				request.HostExecutionCapability.Tun.StrictRoute = nil
			},
		},
		{
			name:  "missing tun stack",
			field: tunnelArtifactHostExecutionCapabilityField + ".tun.stack",
			alter: func(request *contractv1.PrepareTunnelArtifactRequest) {
				request.HostExecutionCapability.Tun.Stack = ""
			},
		},
		{
			name:  "unsupported tun stack",
			field: tunnelArtifactHostExecutionCapabilityField + ".tun.stack",
			alter: func(request *contractv1.PrepareTunnelArtifactRequest) {
				request.HostExecutionCapability.Tun.Stack = "lwip"
			},
		},
		{
			name:  "strict route without auto route",
			field: tunnelArtifactHostExecutionCapabilityField + ".tun.strict_route",
			alter: func(request *contractv1.PrepareTunnelArtifactRequest) {
				request.HostExecutionCapability.Tun.StrictRoute = boolPointer(true)
			},
		},
		{
			name:  "missing explicit route auto detect",
			field: tunnelArtifactHostExecutionCapabilityField + ".route_auto_detect_interface",
			alter: func(request *contractv1.PrepareTunnelArtifactRequest) {
				request.HostExecutionCapability.RouteAutoDetectInterface = nil
			},
		},
		{
			name:  "unspecified rule set policy",
			field: tunnelArtifactHostExecutionCapabilityField + ".rule_set_policy",
			alter: func(request *contractv1.PrepareTunnelArtifactRequest) {
				request.HostExecutionCapability.RuleSetPolicy =
					contractv1.TunnelArtifactRuleSetPolicy_TUNNEL_ARTIFACT_RULE_SET_POLICY_UNSPECIFIED
			},
		},
		{
			name:  "unspecified owner rule resolution",
			field: tunnelArtifactHostExecutionCapabilityField + ".owner_rule_resolution",
			alter: func(request *contractv1.PrepareTunnelArtifactRequest) {
				request.HostExecutionCapability.OwnerRuleResolution =
					contractv1.TunnelArtifactOwnerRuleResolution_TUNNEL_ARTIFACT_OWNER_RULE_RESOLUTION_UNSPECIFIED
			},
		},
	}
	for index, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			request := prepareTunnelArtifactEnvelopeForTest(
				"profile-host-execution",
				minimum,
				base,
				fmt.Sprintf("invalid-host-execution-%d", index),
			)
			test.alter(request.GetExecute().GetPrepareTunnelArtifact())
			response := executeEnvelopeForTest(t, executor, request)
			if response.GetExecute() != nil ||
				response.GetError().GetCode() != contractv1.ErrorCode_ERROR_CODE_INVALID_ARGUMENT ||
				response.GetError().GetRetryable() ||
				len(response.GetError().GetFieldViolations()) != 1 ||
				response.GetError().GetFieldViolations()[0].GetField() != test.field {
				t.Fatalf("invalid capability response = %#v", response)
			}
		})
	}
}

func TestExecutorKeepsTunnelArtifactIndependentOfLearningCacheDeadline(t *testing.T) {
	f := newEnhancementControlFixture(t, true)
	seedScopedRuntimeLearningForExecutorTest(t, f, "ttl-evidence.example", 0, 893090)
	cache := scopedRuntimeCacheReadForExecutorTest(t, f, "artifact-scoped-cache-before", &contractv1.ReadRuntimeEnhancementTargetCacheRequest{Selector: &contractv1.ReadRuntimeEnhancementTargetCacheRequest_First{First: &contractv1.RuntimeEnhancementTargetCachePageFirst{ProfileId: f.profile, PageSize: 8}}})
	if len(cache.Entries) != 1 || cache.Entries[0].ValidUntilUnixMs <= time.Now().UnixMilli() {
		t.Fatal("current finite scoped learning missing", cache)
	}
	before, err := f.svc.RuntimeConfig(context.Background(), model.ListRuntimeConfigRequest{ProfileID: f.profile})
	if err != nil {
		t.Fatal(err)
	}
	wantLearningDeadline := cache.Entries[0].ValidUntilUnixMs

	response := executeEnvelopeForTest(
		t,
		f.e,
		prepareTunnelArtifactEnvelopeForTest(f.profile, before.StateVersion, time.Now(), "prepare-tunnel-artifact-ttl"),
	)
	artifact := response.GetExecute().GetPrepareTunnelArtifact()
	if response.GetError() != nil || artifact == nil {
		t.Fatalf("prepare tunnel artifact response = %#v", response)
	}
	if artifact.GetValidUntilUnixSeconds() != 0 ||
		strings.Contains(artifact.GetConfigYaml(), "ttl-evidence.example") {
		t.Fatalf(
			"learning cache leaked into artifact: valid-until=%d learning-deadline=%d\n%s",
			artifact.GetValidUntilUnixSeconds(),
			wantLearningDeadline,
			artifact.GetConfigYaml(),
		)
	}
	after, err := f.svc.RuntimeConfig(context.Background(), model.ListRuntimeConfigRequest{ProfileID: f.profile})
	if err != nil {
		t.Fatalf("runtime config after prepare: %v", err)
	}
	afterCache := scopedRuntimeCacheReadForExecutorTest(t, f, "artifact-scoped-cache-after", &contractv1.ReadRuntimeEnhancementTargetCacheRequest{Selector: &contractv1.ReadRuntimeEnhancementTargetCacheRequest_First{First: &contractv1.RuntimeEnhancementTargetCachePageFirst{ProfileId: f.profile, PageSize: 8}}})
	if after.StateVersion != before.StateVersion || after.ConfigurationRevision != before.ConfigurationRevision || after.Profile.ContentSHA256 != before.Profile.ContentSHA256 ||
		len(after.DecisionCache) != 0 || afterCache.CacheRevision != cache.CacheRevision || len(afterCache.Entries) != 1 ||
		afterCache.Entries[0].ObservedAtUnixMs != cache.Entries[0].ObservedAtUnixMs || afterCache.Entries[0].ValidUntilUnixMs != wantLearningDeadline {
		t.Fatal("artifact preparation changed original configuration, raw cache CAS or learning deadline", after, afterCache)
	}
}

func TestExecutorMapsCoreClockedDecisionCacheExpiryMaintenance(t *testing.T) {
	base := time.Unix(1_700_000_000, 0).UTC()
	version := model.StateVersion{
		Lineage:    "s1:11111111111111111111111111111111",
		Generation: 17,
	}
	result := &model.ReconcileExpiredDecisionCachesResult{
		ProfileID:                     "profile-expiry",
		Changed:                       true,
		ExpiredDecisionCount:          2,
		CommittedStateVersion:         version,
		CommittedUnixSeconds:          base.Unix(),
		NextDecisionExpiryUnixSeconds: base.Add(time.Minute).Unix(),
	}
	var observed model.ReconcileExpiredDecisionCachesRequest
	executor := &Executor{
		Service: appservice.New(),
		Now:     func() time.Time { return base },
		ReconcileExpiredDecisionCaches: func(
			_ context.Context,
			request model.ReconcileExpiredDecisionCachesRequest,
		) (*model.ReconcileExpiredDecisionCachesResult, error) {
			observed = request
			return result, nil
		},
	}

	response := executeEnvelopeForTest(
		t,
		executor,
		reconcileExpiredDecisionCachesEnvelopeForTest(
			"profile-expiry",
			base,
			"reconcile-expiry-committed",
		),
	)
	expiry := response.GetExecute().GetReconcileExpiredDecisionCaches()
	if response.GetError() != nil || expiry == nil || observed.ProfileID != "profile-expiry" {
		t.Fatalf("expiry maintenance response = %#v, request = %#v", response, observed)
	}
	if expiry.GetProfileId() != result.ProfileID ||
		!expiry.GetChanged() || expiry.GetExpiredDecisionCount() != 2 ||
		!validProtoStateVersionForTest(expiry.GetStateVersion()) ||
		expiry.CommittedUnixSeconds == nil ||
		expiry.GetCommittedUnixSeconds() != result.CommittedUnixSeconds ||
		expiry.NextDecisionExpiryUnixSeconds == nil ||
		expiry.GetNextDecisionExpiryUnixSeconds() != result.NextDecisionExpiryUnixSeconds {
		t.Fatalf("committed expiry evidence = %#v", expiry)
	}

	result = &model.ReconcileExpiredDecisionCachesResult{
		ProfileID:                     "profile-expiry",
		CommittedStateVersion:         version,
		NextDecisionExpiryUnixSeconds: base.Add(2 * time.Minute).Unix(),
	}
	response = executeEnvelopeForTest(
		t,
		executor,
		reconcileExpiredDecisionCachesEnvelopeForTest(
			"profile-expiry",
			base,
			"reconcile-expiry-noop",
		),
	)
	expiry = response.GetExecute().GetReconcileExpiredDecisionCaches()
	if response.GetError() != nil || expiry == nil || expiry.GetChanged() ||
		expiry.GetExpiredDecisionCount() != 0 || expiry.GetStateVersion() == nil ||
		expiry.CommittedUnixSeconds != nil || expiry.NextDecisionExpiryUnixSeconds == nil ||
		expiry.GetNextDecisionExpiryUnixSeconds() != result.NextDecisionExpiryUnixSeconds {
		t.Fatalf("no-op expiry evidence = %#v", expiry)
	}
}

func TestExecutorRejectsInconsistentDecisionCacheExpiryEvidence(t *testing.T) {
	base := time.Unix(1_700_000_000, 0).UTC()
	validVersion := model.StateVersion{
		Lineage:    "s1:11111111111111111111111111111111",
		Generation: 17,
	}
	tests := []struct {
		name   string
		result model.ReconcileExpiredDecisionCachesResult
	}{
		{
			name: "changed without expired entries",
			result: model.ReconcileExpiredDecisionCachesResult{
				ProfileID:             "profile-expiry",
				Changed:               true,
				CommittedStateVersion: validVersion,
				CommittedUnixSeconds:  base.Unix(),
			},
		},
		{
			name: "expired entries without changed",
			result: model.ReconcileExpiredDecisionCachesResult{
				ProfileID:             "profile-expiry",
				ExpiredDecisionCount:  1,
				CommittedStateVersion: validVersion,
			},
		},
		{
			name: "changed without commit time",
			result: model.ReconcileExpiredDecisionCachesResult{
				ProfileID:             "profile-expiry",
				Changed:               true,
				ExpiredDecisionCount:  1,
				CommittedStateVersion: validVersion,
			},
		},
		{
			name: "no-op with commit time",
			result: model.ReconcileExpiredDecisionCachesResult{
				ProfileID:             "profile-expiry",
				CommittedStateVersion: validVersion,
				CommittedUnixSeconds:  base.Unix(),
			},
		},
		{
			name: "negative next deadline",
			result: model.ReconcileExpiredDecisionCachesResult{
				ProfileID:                     "profile-expiry",
				CommittedStateVersion:         validVersion,
				NextDecisionExpiryUnixSeconds: -1,
			},
		},
		{
			name: "negative commit time",
			result: model.ReconcileExpiredDecisionCachesResult{
				ProfileID:             "profile-expiry",
				CommittedStateVersion: validVersion,
				CommittedUnixSeconds:  -1,
			},
		},
		{
			name: "next deadline does not follow commit",
			result: model.ReconcileExpiredDecisionCachesResult{
				ProfileID:                     "profile-expiry",
				Changed:                       true,
				ExpiredDecisionCount:          1,
				CommittedStateVersion:         validVersion,
				CommittedUnixSeconds:          base.Unix(),
				NextDecisionExpiryUnixSeconds: base.Unix(),
			},
		},
		{
			name: "missing state version",
			result: model.ReconcileExpiredDecisionCachesResult{
				ProfileID: "profile-expiry",
			},
		},
	}
	for index, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			result := test.result
			executor := &Executor{
				Service: appservice.New(),
				Now:     func() time.Time { return base },
				ReconcileExpiredDecisionCaches: func(
					context.Context,
					model.ReconcileExpiredDecisionCachesRequest,
				) (*model.ReconcileExpiredDecisionCachesResult, error) {
					return &result, nil
				},
			}
			response := executeEnvelopeForTest(
				t,
				executor,
				reconcileExpiredDecisionCachesEnvelopeForTest(
					"profile-expiry",
					base,
					fmt.Sprintf("reconcile-expiry-invalid-%d", index),
				),
			)
			if response.GetError().GetCode() != contractv1.ErrorCode_ERROR_CODE_INTERNAL ||
				response.GetExecute() != nil {
				t.Fatalf("inconsistent expiry response = %#v", response)
			}
		})
	}
}

func TestExecutorRejectsMutationRefOnDecisionCacheExpiryMaintenance(t *testing.T) {
	base := time.Unix(1_700_000_000, 0).UTC()
	executor := &Executor{Service: appservice.New(), Now: func() time.Time { return base }}
	request := reconcileExpiredDecisionCachesEnvelopeForTest(
		"profile-expiry",
		base,
		"reconcile-expiry-with-ref",
	)
	request.MutationRef = &contractv1.MutationRef{}
	response := executeEnvelopeForTest(t, executor, request)
	if response.GetError().GetCode() != contractv1.ErrorCode_ERROR_CODE_INVALID_ARGUMENT ||
		len(response.GetError().GetFieldViolations()) != 1 ||
		response.GetError().GetFieldViolations()[0].GetField() != "mutation_ref" {
		t.Fatalf("expiry maintenance mutation ref response = %#v", response)
	}
}

func TestExecutorClassifiesDecisionCacheExpiryProfileFailures(t *testing.T) {
	base := time.Unix(1_700_000_000, 0).UTC()
	executor := &Executor{Service: appservice.New(), Now: func() time.Time { return base }}
	tests := []struct {
		name      string
		profileID string
		code      contractv1.ErrorCode
	}{
		{name: "invalid", profileID: " profile-expiry", code: contractv1.ErrorCode_ERROR_CODE_INVALID_ARGUMENT},
		{name: "missing", profileID: "profile-expiry", code: contractv1.ErrorCode_ERROR_CODE_NOT_FOUND},
	}
	for index, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			response := executeEnvelopeForTest(
				t,
				executor,
				reconcileExpiredDecisionCachesEnvelopeForTest(
					test.profileID,
					base,
					fmt.Sprintf("reconcile-expiry-profile-%d", index),
				),
			)
			if response.GetError().GetCode() != test.code ||
				response.GetError().GetRetryable() ||
				len(response.GetError().GetFieldViolations()) != 1 ||
				response.GetError().GetFieldViolations()[0].GetField() !=
					"reconcile_expired_decision_caches.profile_id" {
				t.Fatalf("expiry profile failure = %#v", response)
			}
		})
	}
}

func TestExecutorClassifiesDecisionCacheExpiryPersistenceAsRetryable(t *testing.T) {
	base := time.Unix(1_700_000_000, 0).UTC()
	executor := &Executor{
		Service: appservice.New(),
		Now:     func() time.Time { return base },
		ReconcileExpiredDecisionCaches: func(
			context.Context,
			model.ReconcileExpiredDecisionCachesRequest,
		) (*model.ReconcileExpiredDecisionCachesResult, error) {
			return nil, fmt.Errorf(
				"installed snapshot durability is uncertain: %w",
				appservice.ErrDecisionCacheExpiryPersistence,
			)
		},
	}
	response := executeEnvelopeForTest(
		t,
		executor,
		reconcileExpiredDecisionCachesEnvelopeForTest(
			"profile-expiry",
			base,
			"reconcile-expiry-persistence",
		),
	)
	if response.GetError().GetCode() != contractv1.ErrorCode_ERROR_CODE_PERSISTENCE_FAILED ||
		!response.GetError().GetRetryable() || response.GetExecute() != nil {
		t.Fatalf("expiry persistence response = %#v", response)
	}
}

func TestExecutorRejectsUnresolvableOwnerRulesBeforeArtifactPublication(t *testing.T) {
	service := appservice.New()
	safeProfile, err := service.SaveProfile(context.Background(), model.ImportProfileRequest{
		SourceName: "safe-base.yaml",
		Content:    runtimeExecutorProfile,
	})
	if err != nil {
		t.Fatalf("save safe profile: %v", err)
	}
	ownerProfile, err := service.SaveProfile(context.Background(), model.ImportProfileRequest{
		SourceName: "owner-rules.yaml",
		Content:    ownerRuleExecutorProfile,
	})
	if err != nil {
		t.Fatalf("save owner-rule profile: %v", err)
	}
	before, err := service.RuntimeConfig(
		context.Background(),
		model.ListRuntimeConfigRequest{ProfileID: ownerProfile.ID},
	)
	if err != nil {
		t.Fatalf("runtime config before rejection: %v", err)
	}
	base := time.Now().UTC().Truncate(time.Millisecond)
	executor := &Executor{Service: service, Now: func() time.Time { return base }}

	response := executeEnvelopeForTest(
		t,
		executor,
		prepareTunnelArtifactEnvelopeForTest(
			ownerProfile.ID,
			before.StateVersion,
			base,
			"prepare-owner-rule-rejected",
		),
	)
	assertOwnerRuleRejection(
		t,
		response,
		"prepare_tunnel_artifact.profile_id",
	)
	afterPrepare, err := service.RuntimeConfig(
		context.Background(),
		model.ListRuntimeConfigRequest{ProfileID: ownerProfile.ID},
	)
	if err != nil {
		t.Fatalf("runtime config after prepare rejection: %v", err)
	}
	if !reflect.DeepEqual(afterPrepare, before) {
		t.Fatalf("owner-rule prepare rejection mutated Core state\nbefore=%#v\nafter=%#v", before, afterPrepare)
	}

	preview := previewProfileArtifactEnvelopeForTest(
		t,
		executor,
		ownerRuleExecutorProfile,
		nil,
		nil,
		before.StateVersion,
		base,
		"preview-owner-rule-rejected",
		8126,
	)
	response = executeEnvelopeForTest(t, executor, preview)
	assertOwnerRuleRejection(
		t,
		response,
		"preview_profile_artifact.content_descriptor",
	)
	afterPreview, err := service.RuntimeConfig(
		context.Background(),
		model.ListRuntimeConfigRequest{ProfileID: ownerProfile.ID},
	)
	if err != nil {
		t.Fatalf("runtime config after preview rejection: %v", err)
	}
	if !reflect.DeepEqual(afterPreview, before) {
		t.Fatalf("owner-rule preview rejection mutated Core state\nbefore=%#v\nafter=%#v", before, afterPreview)
	}
	if safeProfile.ID == ownerProfile.ID {
		t.Fatal("test fixtures unexpectedly share a profile identity")
	}
}

func assertOwnerRuleRejection(
	t *testing.T,
	response *contractv1.ResponseEnvelope,
	field string,
) {
	t.Helper()
	failure := response.GetError()
	if response.GetExecute() != nil ||
		failure.GetCode() != contractv1.ErrorCode_ERROR_CODE_FAILED_PRECONDITION ||
		failure.GetRetryable() ||
		len(failure.GetFieldViolations()) != 1 ||
		failure.GetFieldViolations()[0].GetField() != field ||
		!strings.Contains(failure.GetMessage(), "PROCESS/UID") {
		t.Fatalf("owner-rule rejection = %#v", response)
	}
	if strings.Contains(failure.GetMessage(), "private.browser") {
		t.Fatalf("owner-rule rejection leaked the rule payload: %#v", failure)
	}
}

func TestExecutorClassifiesTunnelArtifactVersionFailures(t *testing.T) {
	service := appservice.New()
	profile, err := service.SaveProfile(context.Background(), model.ImportProfileRequest{
		SourceName: "prepare-version-failures.yaml",
		Content:    runtimeExecutorProfile,
	})
	if err != nil {
		t.Fatalf("save profile: %v", err)
	}
	current, err := service.RuntimeConfig(context.Background(), model.ListRuntimeConfigRequest{ProfileID: profile.ID})
	if err != nil {
		t.Fatalf("runtime config: %v", err)
	}
	base := time.Now().UTC().Truncate(time.Millisecond)
	executor := &Executor{Service: service, Now: func() time.Time { return base }}

	mismatched := current.StateVersion
	mismatched.Lineage = "s1:22222222222222222222222222222222"
	response := executeEnvelopeForTest(t, executor, prepareTunnelArtifactEnvelopeForTest(profile.ID, mismatched, base, "prepare-lineage-mismatch"))
	if response.GetError().GetCode() != contractv1.ErrorCode_ERROR_CODE_FAILED_PRECONDITION || response.GetError().GetRetryable() {
		t.Fatalf("lineage mismatch response = %#v", response.GetError())
	}

	future := current.StateVersion
	future.Generation++
	response = executeEnvelopeForTest(t, executor, prepareTunnelArtifactEnvelopeForTest(profile.ID, future, base, "prepare-future-version"))
	if response.GetError().GetCode() != contractv1.ErrorCode_ERROR_CODE_UNAVAILABLE || !response.GetError().GetRetryable() {
		t.Fatalf("future version response = %#v", response.GetError())
	}

	invalid := prepareTunnelArtifactEnvelopeForTest(profile.ID, current.StateVersion, base, "prepare-invalid-version")
	invalid.GetExecute().GetPrepareTunnelArtifact().MinimumStateVersion = nil
	response = executeEnvelopeForTest(t, executor, invalid)
	if response.GetError().GetCode() != contractv1.ErrorCode_ERROR_CODE_INVALID_ARGUMENT || response.GetError().GetRetryable() {
		t.Fatalf("invalid version response = %#v", response.GetError())
	}
}

func TestExecutorClassifiesExpiredTunnelArtifactCacheAsRetryablePrecondition(t *testing.T) {
	classified, ok := classifyPrepareTunnelArtifactError(fmt.Errorf(
		"capture snapshot: %w",
		&appservice.PrepareTunnelArtifactCacheExpiredError{
			ProfileID:             "profile-expired",
			EvaluationUnixSeconds: 1_700_000_000,
			ExpiredCount:          2,
		},
	))
	if !ok || classified.code != contractv1.ErrorCode_ERROR_CODE_FAILED_PRECONDITION ||
		!classified.retryable || classified.field != "prepare_tunnel_artifact.profile_id" {
		t.Fatalf("expired cache classification = %#v, matched %t", classified, ok)
	}
}

func executeRuntimeMutationForTest(
	t *testing.T,
	executor *Executor,
	base time.Time,
	requestID string,
	operation contractv1.Operation,
	payload proto.Message,
	nonce int,
) *contractv1.RuntimeMutationResponse {
	t.Helper()
	envelope := runtimeMutationEnvelopeForTest(t, base, requestID, operation, payload, nonce)
	response := executeEnvelopeForTest(t, executor, envelope)
	var mutation *contractv1.RuntimeMutationResponse
	switch operation {
	case contractv1.Operation_OPERATION_UPSERT_RUNTIME_POLICY:
		mutation = response.GetExecute().GetUpsertRuntimePolicy()
	case contractv1.Operation_OPERATION_UPSERT_RULE_OVERLAY:
		mutation = response.GetExecute().GetUpsertRuleOverlay()
	case contractv1.Operation_OPERATION_DELETE_RULE_OVERLAY:
		mutation = response.GetExecute().GetDeleteRuleOverlay()
	case contractv1.Operation_OPERATION_CLEAR_DECISION_CACHE:
		mutation = response.GetExecute().GetClearDecisionCache()
	case contractv1.Operation_OPERATION_RESTORE_DECISION_CACHE:
		mutation = response.GetExecute().GetRestoreDecisionCache()
	case contractv1.Operation_OPERATION_CLEAR_RUNTIME_DIAGNOSTICS:
		mutation = response.GetExecute().GetClearRuntimeDiagnostics()
	}
	requireRuntimeCommitForTest(t, mutation, payloadProfileIDForTest(payload))
	return mutation
}

func executeRuntimeReadForTest(t *testing.T, executor *Executor, profileID string, base time.Time, requestID string) *contractv1.RuntimeConfigResponse {
	t.Helper()
	response := executeEnvelopeForTest(t, executor, runtimeReadEnvelopeForTest(profileID, base, requestID))
	if response.GetError() != nil || response.GetExecute().GetGetRuntimeConfig() == nil {
		t.Fatalf("runtime read response = %#v", response)
	}
	return response.GetExecute().GetGetRuntimeConfig()
}

func runtimeReadEnvelopeForTest(profileID string, base time.Time, requestID string) *contractv1.RequestEnvelope {
	protocol := contractv1.ProtocolVersion
	fingerprint := contractv1.SchemaFingerprint
	deadline := base.Add(time.Minute).UnixMilli()
	return &contractv1.RequestEnvelope{
		ProtocolVersion:   &protocol,
		SchemaFingerprint: &fingerprint,
		RequestId:         &requestID,
		DeadlineUnixMs:    &deadline,
		Request: &contractv1.RequestEnvelope_Execute{Execute: &contractv1.ExecuteRequest{
			Operation: &contractv1.ExecuteRequest_GetRuntimeConfig{GetRuntimeConfig: &contractv1.RuntimeConfigRequest{
				ProfileId:          profileID,
				ObservationLimit:   200,
				MetricSampleLimit:  200,
				ChangeHistoryLimit: 50,
			}},
		}},
	}
}

func reconcileExpiredDecisionCachesEnvelopeForTest(
	profileID string,
	base time.Time,
	requestID string,
) *contractv1.RequestEnvelope {
	protocol := contractv1.ProtocolVersion
	fingerprint := contractv1.SchemaFingerprint
	deadline := base.Add(time.Minute).UnixMilli()
	return &contractv1.RequestEnvelope{
		ProtocolVersion:   &protocol,
		SchemaFingerprint: &fingerprint,
		RequestId:         &requestID,
		DeadlineUnixMs:    &deadline,
		Request: &contractv1.RequestEnvelope_Execute{Execute: &contractv1.ExecuteRequest{
			Operation: &contractv1.ExecuteRequest_ReconcileExpiredDecisionCaches{
				ReconcileExpiredDecisionCaches: &contractv1.ReconcileExpiredDecisionCachesRequest{
					ProfileId: profileID,
				},
			},
		}},
	}
}

func coreReadEnvelopeForTest(
	base time.Time,
	requestID string,
	execute *contractv1.ExecuteRequest,
) *contractv1.RequestEnvelope {
	protocol := contractv1.ProtocolVersion
	fingerprint := contractv1.SchemaFingerprint
	deadline := base.Add(time.Minute).UnixMilli()
	return &contractv1.RequestEnvelope{
		ProtocolVersion:   &protocol,
		SchemaFingerprint: &fingerprint,
		RequestId:         &requestID,
		DeadlineUnixMs:    &deadline,
		Request:           &contractv1.RequestEnvelope_Execute{Execute: execute},
	}
}

func stageProfileContentForTest(
	t *testing.T,
	executor *Executor,
	base time.Time,
	content string,
	nonce int,
) *contractv1.ProfileContentLease {
	t.Helper()
	raw := []byte(content)
	token := fmt.Sprintf("test-profile-content-%d-%x", nonce, sha256.Sum256(raw))
	created := base.UnixMilli()
	expires := base.Add(20 * time.Minute).UnixMilli()
	lease := &contractv1.ProfileContentLease{
		OpaqueToken:   &token,
		Descriptor_:   profileContentDescriptorForTest(content),
		CreatedUnixMs: &created,
		ExpiresUnixMs: &expires,
	}
	begin := coreReadEnvelopeForTest(
		base,
		fmt.Sprintf("stage-%d-begin", nonce),
		&contractv1.ExecuteRequest{Operation: &contractv1.ExecuteRequest_PutProfileContent{
			PutProfileContent: &contractv1.PutProfileContentRequest{
				Action: &contractv1.PutProfileContentRequest_Begin{
					Begin: &contractv1.BeginPutProfileContentRequest{Lease: proto.Clone(lease).(*contractv1.ProfileContentLease)},
				},
			},
		}},
	)
	if response := executeEnvelopeForTest(t, executor, begin); response.GetError() != nil ||
		response.GetExecute().GetPutProfileContent().GetState() !=
			contractv1.PutProfileContentState_PUT_PROFILE_CONTENT_STATE_UPLOADING {
		t.Fatalf("begin staged profile content: %#v", response)
	}
	for offset := 0; offset < len(raw); {
		end := offset + appservice.MaxProfileContentChunkBytes
		if end > len(raw) {
			end = len(raw)
		}
		chunk := append([]byte(nil), raw[offset:end]...)
		chunkDigest := sha256.Sum256(chunk)
		chunkHash := "sha256:" + hex.EncodeToString(chunkDigest[:])
		offsetBytes := uint64(offset)
		appendEnvelope := coreReadEnvelopeForTest(
			base,
			fmt.Sprintf("stage-%d-append-%d", nonce, offset),
			&contractv1.ExecuteRequest{Operation: &contractv1.ExecuteRequest_PutProfileContent{
				PutProfileContent: &contractv1.PutProfileContentRequest{
					Action: &contractv1.PutProfileContentRequest_Append{
						Append: &contractv1.AppendPutProfileContentRequest{
							Lease:       proto.Clone(lease).(*contractv1.ProfileContentLease),
							OffsetBytes: &offsetBytes,
							Chunk:       chunk,
							ChunkSha256: &chunkHash,
						},
					},
				},
			}},
		)
		if response := executeEnvelopeForTest(t, executor, appendEnvelope); response.GetError() != nil {
			t.Fatalf("append staged profile content at %d: %#v", offset, response)
		}
		offset = end
	}
	finalize := coreReadEnvelopeForTest(
		base,
		fmt.Sprintf("stage-%d-finalize", nonce),
		&contractv1.ExecuteRequest{Operation: &contractv1.ExecuteRequest_PutProfileContent{
			PutProfileContent: &contractv1.PutProfileContentRequest{
				Action: &contractv1.PutProfileContentRequest_Finalize{
					Finalize: &contractv1.FinalizePutProfileContentRequest{Lease: proto.Clone(lease).(*contractv1.ProfileContentLease)},
				},
			},
		}},
	)
	if response := executeEnvelopeForTest(t, executor, finalize); response.GetError() != nil ||
		response.GetExecute().GetPutProfileContent().GetState() !=
			contractv1.PutProfileContentState_PUT_PROFILE_CONTENT_STATE_COMPLETE {
		t.Fatalf("finalize staged profile content: %#v", response)
	}
	return lease
}

func profileContentDescriptorForTest(content string) *contractv1.ProfileContentDescriptor {
	size := uint64(len([]byte(content)))
	hash := canonicalContentSHA256(content)
	return &contractv1.ProfileContentDescriptor{
		ContentSizeBytes: &size,
		ContentSha256:    &hash,
	}
}

func stagedSaveMutationEnvelopeForTest(
	t *testing.T,
	executor *Executor,
	base time.Time,
	requestID string,
	sourceName string,
	content string,
	profileID *string,
	expectedContentSHA256 *string,
	nonce int,
) *contractv1.RequestEnvelope {
	t.Helper()
	lease := stageProfileContentForTest(t, executor, base, content, nonce+100_000)
	payload := &contractv1.SaveProfileRequest{
		SourceName:                   sourceName,
		ProfileId:                    profileID,
		ContentDescriptor:            proto.Clone(lease.GetDescriptor_()).(*contractv1.ProfileContentDescriptor),
		ExpectedProfileContentSha256: expectedContentSHA256,
	}
	envelope := runtimeMutationEnvelopeForTest(
		t,
		base,
		requestID,
		contractv1.Operation_OPERATION_SAVE_PROFILE,
		payload,
		nonce,
	)
	envelope.ProfileContentLease = proto.Clone(lease).(*contractv1.ProfileContentLease)
	return envelope
}

func prepareTunnelArtifactEnvelopeForTest(
	profileID string,
	minimum model.StateVersion,
	base time.Time,
	requestID string,
) *contractv1.RequestEnvelope {
	protocol := contractv1.ProtocolVersion
	fingerprint := contractv1.SchemaFingerprint
	deadline := base.Add(time.Minute).UnixMilli()
	smartRouting := true
	clashEnabled := true
	return &contractv1.RequestEnvelope{
		ProtocolVersion:   &protocol,
		SchemaFingerprint: &fingerprint,
		RequestId:         &requestID,
		DeadlineUnixMs:    &deadline,
		Request: &contractv1.RequestEnvelope_Execute{Execute: &contractv1.ExecuteRequest{
			Operation: &contractv1.ExecuteRequest_PrepareTunnelArtifact{
				PrepareTunnelArtifact: &contractv1.PrepareTunnelArtifactRequest{
					ProfileId: profileID,
					MinimumStateVersion: &contractv1.StateVersion{
						Lineage:    minimum.Lineage,
						Generation: minimum.Generation,
					},
					Target:       contractv1.TunnelArtifactTarget_TUNNEL_ARTIFACT_TARGET_MIHOMO,
					SmartRouting: &smartRouting,
					ClashApi: &contractv1.TunnelArtifactClashAPI{
						Enabled:            &clashEnabled,
						ExternalController: "127.0.0.1:39123",
					},
					HostExecutionCapability: tunnelArtifactHostExecutionCapabilityForTest(),
				},
			},
		}},
	}
}

func previewProfileArtifactEnvelopeForTest(
	t *testing.T,
	executor *Executor,
	content string,
	baseProfileID *string,
	expectedBaseContentSHA256 *string,
	minimum model.StateVersion,
	base time.Time,
	requestID string,
	nonce int,
) *contractv1.RequestEnvelope {
	t.Helper()
	lease := stageProfileContentForTest(t, executor, base, content, nonce)
	smartRouting := false
	clashEnabled := true
	return &contractv1.RequestEnvelope{
		ProtocolVersion:     proto.Uint32(contractv1.ProtocolVersion),
		SchemaFingerprint:   proto.String(contractv1.SchemaFingerprint),
		RequestId:           proto.String(requestID),
		DeadlineUnixMs:      proto.Int64(base.Add(time.Minute).UnixMilli()),
		ProfileContentLease: proto.Clone(lease).(*contractv1.ProfileContentLease),
		Request: &contractv1.RequestEnvelope_Execute{
			Execute: &contractv1.ExecuteRequest{
				Operation: &contractv1.ExecuteRequest_PreviewProfileArtifact{
					PreviewProfileArtifact: &contractv1.PreviewProfileArtifactRequest{
						SourceName: "staged-draft.yaml",
						ContentDescriptor: proto.Clone(
							lease.GetDescriptor_(),
						).(*contractv1.ProfileContentDescriptor),
						BaseProfileId:                    cloneOptionalString(baseProfileID),
						ExpectedBaseProfileContentSha256: cloneOptionalString(expectedBaseContentSHA256),
						MinimumStateVersion: &contractv1.StateVersion{
							Lineage:    minimum.Lineage,
							Generation: minimum.Generation,
						},
						Target:       contractv1.TunnelArtifactTarget_TUNNEL_ARTIFACT_TARGET_MIHOMO,
						SmartRouting: &smartRouting,
						ClashApi: &contractv1.TunnelArtifactClashAPI{
							Enabled:            &clashEnabled,
							ExternalController: "127.0.0.1:39123",
						},
						HostExecutionCapability: tunnelArtifactHostExecutionCapabilityForTest(),
					},
				},
			},
		},
	}
}

func tunnelArtifactHostExecutionCapabilityForTest() *contractv1.TunnelArtifactHostExecutionCapability {
	autoRoute := false
	strictRoute := false
	routeAutoDetectInterface := false
	return &contractv1.TunnelArtifactHostExecutionCapability{
		CapabilityId: "linux-test-v2",
		Revision:     2,
		Platform:     contractv1.Platform_PLATFORM_LINUX,
		IngressMode:  contractv1.TunnelArtifactIngressMode_TUNNEL_ARTIFACT_INGRESS_MODE_TUN,
		Tun: &contractv1.TunnelArtifactTunExecutionCapability{
			Addresses:      []string{"10.77.0.1/29"},
			Mtu:            1400,
			DnsCaptureMode: contractv1.TunnelArtifactDNSCaptureMode_TUNNEL_ARTIFACT_DNS_CAPTURE_MODE_HIJACK,
			DnsAddresses:   []string{"10.77.0.2"},
			AutoRoute:      &autoRoute,
			StrictRoute:    &strictRoute,
			Stack:          "system",
		},
		RouteAutoDetectInterface: &routeAutoDetectInterface,
		RuleSetPolicy:            contractv1.TunnelArtifactRuleSetPolicy_TUNNEL_ARTIFACT_RULE_SET_POLICY_ENGINE_MANAGED_REMOTE,
		OwnerRuleResolution:      contractv1.TunnelArtifactOwnerRuleResolution_TUNNEL_ARTIFACT_OWNER_RULE_RESOLUTION_UNAVAILABLE,
	}
}

func TestSaveProfileInitialRoutingPolicyCanonicalFingerprint(t *testing.T) {
	contentSHA256 := "sha256:26bf6b226900b7b282d274c5c4970d7c5bde292529454a928ee50341cb33c276"
	payload := &contractv1.SaveProfileRequest{
		SourceName: "saved.yaml",
		ContentDescriptor: &contractv1.ProfileContentDescriptor{
			ContentSizeBytes: proto.Uint64(22),
			ContentSha256:    proto.String(contentSHA256),
		},
		InitialRoutingPolicy: &contractv1.InitialRoutingPolicySelection{
			Selection: &contractv1.InitialRoutingPolicySelection_BuiltIn{
				BuiltIn: &contractv1.SelectBuiltInPolicyCommand{
					Ref: &contractv1.BuiltInPolicyRef{
						Id:      "smart-balanced-v1",
						Version: 1,
					},
					ExpectedProfileContentSha256: contentSHA256,
				},
			},
		},
	}
	canonical, err := CanonicalMutationPayload(payload)
	if err != nil {
		t.Fatalf("canonicalize SaveProfile initial routing policy: %v", err)
	}
	expected := `{"content_descriptor":{"content_sha256":"` + contentSHA256 +
		`","content_size_bytes":22},"initial_routing_policy":{"built_in":{` +
		`"expected_profile_content_sha256":"` + contentSHA256 +
		`","ref":{"id":"smart-balanced-v1","version":1}}},"source_name":"saved.yaml"}`
	if string(canonical) != expected {
		t.Fatalf("canonical SaveProfile initial routing policy = %s, want %s", canonical, expected)
	}
	digest := sha256.Sum256(canonical)
	if got := "sha256:" + hex.EncodeToString(digest[:]); got != "sha256:3112f54d8ceddf4cc0256cc0a46252177dc887093a19a84ef4985dc0ab3558e5" {
		t.Fatalf("canonical SaveProfile initial routing fingerprint = %s", got)
	}
}

func runtimeMutationEnvelopeForTest(
	t *testing.T,
	base time.Time,
	requestID string,
	operation contractv1.Operation,
	payload proto.Message,
	nonce int,
) *contractv1.RequestEnvelope {
	t.Helper()
	canonical, err := CanonicalMutationPayload(payload)
	if err != nil {
		t.Fatalf("canonical payload: %v", err)
	}
	digest := sha256.Sum256(canonical)
	created := base.Add(-time.Minute).UnixMilli()
	expires := base.Add(24 * time.Hour).UnixMilli()
	protocol := contractv1.ProtocolVersion
	fingerprint := contractv1.SchemaFingerprint
	deadline := base.Add(time.Minute).UnixMilli()
	request := executeRequestForPayload(t, payload)
	return &contractv1.RequestEnvelope{
		ProtocolVersion:   &protocol,
		SchemaFingerprint: &fingerprint,
		RequestId:         &requestID,
		DeadlineUnixMs:    &deadline,
		MutationRef: &contractv1.MutationRef{
			LogicalId:          fmt.Sprintf("m1:%d:%d:%032x", created, expires, nonce),
			Operation:          operation,
			PayloadFingerprint: "sha256:" + hex.EncodeToString(digest[:]),
			CreatedUnixMs:      created,
			ExpiresUnixMs:      expires,
		},
		Request: &contractv1.RequestEnvelope_Execute{Execute: request},
	}
}

func executeRequestForPayload(t *testing.T, payload proto.Message) *contractv1.ExecuteRequest {
	t.Helper()
	request := &contractv1.ExecuteRequest{}
	switch typed := payload.(type) {
	case *contractv1.SetSelectorGroupSelectionRequest:
		request.Operation = &contractv1.ExecuteRequest_SetSelectorGroupSelection{SetSelectorGroupSelection: typed}
	case *contractv1.SetRuntimeTargetTransferPausedRequest:
		request.Operation = &contractv1.ExecuteRequest_SetRuntimeTargetTransferPaused{SetRuntimeTargetTransferPaused: typed}
	case *contractv1.ClearRuntimeEnhancementTargetCacheRequest:
		request.Operation = &contractv1.ExecuteRequest_ClearRuntimeEnhancementTargetCache{ClearRuntimeEnhancementTargetCache: typed}
	case *contractv1.RestoreRuntimeEnhancementTargetCacheRequest:
		request.Operation = &contractv1.ExecuteRequest_RestoreRuntimeEnhancementTargetCache{RestoreRuntimeEnhancementTargetCache: typed}
	case *contractv1.DeleteProfileRepairInputRequest:
		request.Operation = &contractv1.ExecuteRequest_DeleteProfileRepairInput{DeleteProfileRepairInput: typed}
	case *contractv1.ApplyProfileUpdateRequest:
		request.Operation = &contractv1.ExecuteRequest_ApplyProfileUpdate{ApplyProfileUpdate: typed}
	case *contractv1.UpdateProfileSubscriptionRequest:
		request.Operation = &contractv1.ExecuteRequest_UpdateProfileSubscription{UpdateProfileSubscription: typed}
	case *contractv1.UpdateAppVpnScopeRequest:
		request.Operation = &contractv1.ExecuteRequest_UpdateAppVpnScope{UpdateAppVpnScope: typed}
	case *contractv1.SaveProfileRequest:
		request.Operation = &contractv1.ExecuteRequest_SaveProfile{SaveProfile: typed}
	case *contractv1.ActivateProfileRequest:
		request.Operation = &contractv1.ExecuteRequest_ActivateProfile{ActivateProfile: typed}
	case *contractv1.RenameProfileRequest:
		request.Operation = &contractv1.ExecuteRequest_RenameProfile{RenameProfile: typed}
	case *contractv1.DeleteProfileRequest:
		request.Operation = &contractv1.ExecuteRequest_DeleteProfile{DeleteProfile: typed}
	case *contractv1.UpsertRuntimePolicyRequest:
		request.Operation = &contractv1.ExecuteRequest_UpsertRuntimePolicy{UpsertRuntimePolicy: typed}
	case *contractv1.UpsertRuleOverlayRequest:
		request.Operation = &contractv1.ExecuteRequest_UpsertRuleOverlay{UpsertRuleOverlay: typed}
	case *contractv1.DeleteRuleOverlayRequest:
		request.Operation = &contractv1.ExecuteRequest_DeleteRuleOverlay{DeleteRuleOverlay: typed}
	case *contractv1.ClearDecisionCacheRequest:
		request.Operation = &contractv1.ExecuteRequest_ClearDecisionCache{ClearDecisionCache: typed}
	case *contractv1.RestoreDecisionCacheRequest:
		request.Operation = &contractv1.ExecuteRequest_RestoreDecisionCache{RestoreDecisionCache: typed}
	case *contractv1.ClearRuntimeTargetEvidenceRequest:
		request.Operation = &contractv1.ExecuteRequest_ClearRuntimeTargetEvidence{ClearRuntimeTargetEvidence: typed}
	case *contractv1.ClearRuntimeDiagnosticsRequest:
		request.Operation = &contractv1.ExecuteRequest_ClearRuntimeDiagnostics{ClearRuntimeDiagnostics: typed}
	case *contractv1.AdoptLegacyRoutingPolicyAuthorityRequest:
		request.Operation = &contractv1.ExecuteRequest_AdoptLegacyRoutingPolicyAuthority{AdoptLegacyRoutingPolicyAuthority: typed}
	default:
		t.Fatalf("unsupported runtime payload %T", payload)
	}
	return request
}

func executeEnvelopeForTest(t *testing.T, executor *Executor, request *contractv1.RequestEnvelope) *contractv1.ResponseEnvelope {
	t.Helper()
	var response contractv1.ResponseEnvelope
	if err := proto.Unmarshal(executor.Execute(context.Background(), marshalEnvelopeForTest(t, request)), &response); err != nil {
		t.Fatalf("decode Core response: %v", err)
	}
	return &response
}

func marshalEnvelopeForTest(t *testing.T, request *contractv1.RequestEnvelope) []byte {
	t.Helper()
	encoded, err := proto.MarshalOptions{Deterministic: true}.Marshal(request)
	if err != nil {
		t.Fatalf("marshal request: %v", err)
	}
	return encoded
}

func requireRuntimeCommitForTest(t *testing.T, mutation *contractv1.RuntimeMutationResponse, profileID string) {
	t.Helper()
	if mutation == nil || mutation.GetProfileId() != profileID || mutation.GetMutation() == nil ||
		mutation.GetMutation().GetState() != contractv1.MutationState_MUTATION_STATE_COMMITTED ||
		!validProtoStateVersionForTest(mutation.GetMutation().GetStateVersion()) || mutation.GetMutation().GetTerminalUnixMs() <= 0 {
		t.Fatalf("runtime mutation commit = %#v", mutation)
	}
}

func validProtoStateVersionForTest(version *contractv1.StateVersion) bool {
	if version == nil {
		return false
	}
	return (model.StateVersion{
		Lineage:    version.GetLineage(),
		Generation: version.GetGeneration(),
	}).Validate() == nil
}

func runtimeRuleCommandForTest(value string) *contractv1.RuleOverlayCommand {
	return &contractv1.RuleOverlayCommand{
		Name:            "typed rule",
		Enabled:         boolPointer(true),
		Kind:            contractv1.RuntimeMatchKind_RUNTIME_MATCH_KIND_DOMAIN,
		Value:           value,
		CandidatePaths:  []*contractv1.PathRef{{Type: contractv1.PathType_PATH_TYPE_DIRECT}},
		Strategy:        contractv1.RuntimeStrategy_RUNTIME_STRATEGY_MANUAL_ORDER,
		CacheTtlSeconds: 3600,
		FixedPath:       &contractv1.PathRef{Type: contractv1.PathType_PATH_TYPE_DIRECT},
	}
}

func payloadProfileIDForTest(payload proto.Message) string {
	switch typed := payload.(type) {
	case *contractv1.UpsertRuntimePolicyRequest:
		return typed.GetProfileId()
	case *contractv1.UpsertRuleOverlayRequest:
		return typed.GetProfileId()
	case *contractv1.DeleteRuleOverlayRequest:
		return typed.GetProfileId()
	case *contractv1.ClearDecisionCacheRequest:
		return typed.GetProfileId()
	case *contractv1.RestoreDecisionCacheRequest:
		return typed.GetProfileId()
	case *contractv1.ClearRuntimeTargetEvidenceRequest:
		return typed.GetProfileId()
	case *contractv1.ClearRuntimeDiagnosticsRequest:
		return typed.GetProfileId()
	default:
		return ""
	}
}

func boolPointer(value bool) *bool { return &value }

func modelRuntimeEvidenceProvenanceForExecutorTest(
	t *testing.T,
	service *appservice.Service,
	profileID string,
) *model.RuntimeEvidenceProvenance {
	t.Helper()
	provenance, err := modelRuntimeEvidenceProvenance(
		runtimeEvidenceProvenanceForTest(
			t,
			service,
			profileID,
			contractv1.RuntimeEvidenceProducerKind_RUNTIME_EVIDENCE_PRODUCER_KIND_AUTOMATIC_PROBE,
		),
		profileID,
		"test.provenance",
		model.RuntimeEvidenceProducerAutomaticProbe,
	)
	if err != nil {
		t.Fatalf("build model runtime evidence provenance: %v", err)
	}
	return provenance
}

func stringsRepeat(value string, count int) string {
	result := ""
	for index := 0; index < count; index++ {
		result += value
	}
	return result
}

func FuzzExecutorNeverPanics(f *testing.F) {
	base := time.Now().UTC().Truncate(time.Millisecond)
	seed := runtimeReadEnvelopeForTest("missing-profile", base, "fuzz-runtime-read")
	encoded, err := proto.MarshalOptions{Deterministic: true}.Marshal(seed)
	if err != nil {
		f.Fatalf("marshal fuzz seed: %v", err)
	}
	f.Add([]byte(nil))
	f.Add([]byte("not protobuf"))
	f.Add(encoded)
	f.Fuzz(func(t *testing.T, input []byte) {
		if len(input) > maxRequestBytes+1 {
			t.Skip()
		}
		executor := &Executor{
			Service: appservice.New(),
			Now:     func() time.Time { return base },
		}
		output := executor.Execute(context.Background(), input)
		if len(output) == 0 || len(output) > maxResponseBytes {
			t.Fatalf("executor output size = %d", len(output))
		}
		var response contractv1.ResponseEnvelope
		if err := proto.Unmarshal(output, &response); err != nil {
			t.Fatalf("executor emitted invalid protobuf: %v", err)
		}
		if response.GetProtocolVersion() != contractv1.ProtocolVersion ||
			response.GetSchemaFingerprint() != contractv1.SchemaFingerprint {
			t.Fatalf("executor emitted invalid response metadata")
		}
	})
}

const runtimeExecutorProfile = `
mixed-port: 7890
proxies:
  - name: demo
    type: ss
    server: example.com
    port: 443
    cipher: aes-128-gcm
    password: test-only
proxy-groups:
  - name: AUTO
    type: select
    proxies: [demo, DIRECT]
rules:
  - MATCH,AUTO
`

const ownerRuleExecutorProfile = `
mixed-port: 7890
proxies:
  - name: demo
    type: ss
    server: example.com
    port: 443
    cipher: aes-128-gcm
    password: test-only
proxy-groups:
  - name: AUTO
    type: select
    proxies: [demo, DIRECT]
rules:
  - PROCESS-NAME,private.browser,AUTO
  - MATCH,AUTO
`
