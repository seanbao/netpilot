package controlv1

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/seanbao/netpilot/internal/appservice"
	contractv1 "github.com/seanbao/netpilot/internal/contract/gen/netpilot/v1"
	"github.com/seanbao/netpilot/internal/model"
	"google.golang.org/protobuf/proto"
)

func TestExecutorGetProfileDetailReturnsCorrelatedPureTypedSnapshot(t *testing.T) {
	service := appservice.New()
	base := time.Unix(1_735_689_600, 0).UTC()
	executor := &Executor{Service: service, Now: func() time.Time { return base }}
	saved, err := service.SaveProfile(context.Background(), model.ImportProfileRequest{
		SourceName: "detail.yaml",
		Content:    runtimeExecutorProfile,
	})
	if err != nil {
		t.Fatalf("save profile: %v", err)
	}
	listed, err := service.ListProfiles(context.Background())
	if err != nil {
		t.Fatalf("list profile: %v", err)
	}
	if len(listed.Profiles) != 1 {
		t.Fatalf("profile summary list = %#v", listed)
	}
	summary := listed.Profiles[0]
	if summary.ID != saved.ID || summary.ContentSHA256 != saved.ContentSHA256 {
		t.Fatalf("OP105 summary = %#v, want saved profile identity", summary)
	}
	request := profileDetailEnvelopeForTest(
		base,
		"get-profile-detail",
		summary.ID,
		summary.ContentSHA256,
		&listed.StateVersion,
	)
	response := executeEnvelopeForTest(t, executor, request)
	detail := response.GetExecute().GetGetProfileDetail()
	if response.GetRequestId() != "get-profile-detail" ||
		detail.GetProfile().GetId() != summary.ID ||
		detail.GetProfile().GetContentSha256() != summary.ContentSHA256 ||
		detail.GetProfile().GetContentSizeBytes() != summary.ContentSizeBytes ||
		len(detail.GetProfile().GetNodes()) != int(summary.NodeCount) ||
		len(detail.GetProfile().GetProxyGroups()) != int(summary.ProxyGroupCount) ||
		len(detail.GetProfile().GetRules()) != int(summary.RuleCount) ||
		len(detail.GetProfile().GetWarnings()) != int(summary.WarningCount) ||
		detail.GetUpdatedUnixSeconds() <= 0 ||
		detail.GetStateVersion().GetLineage() != listed.StateVersion.Lineage ||
		detail.GetStateVersion().GetGeneration() != listed.StateVersion.Generation {
		t.Fatalf("OP130 detail response = %#v", response)
	}
	after, err := service.ListProfiles(context.Background())
	if err != nil {
		t.Fatalf("list after detail: %v", err)
	}
	if after.StateVersion != listed.StateVersion {
		t.Fatalf("OP130 advanced StateVersion: before=%#v after=%#v", listed.StateVersion, after.StateVersion)
	}
}

func TestExecutorGetProfileDetailClassifiesRequestAndSnapshotFences(t *testing.T) {
	service := appservice.New()
	base := time.Unix(1_735_689_600, 0).UTC()
	executor := &Executor{Service: service, Now: func() time.Time { return base }}
	saved, err := service.SaveProfile(context.Background(), model.ImportProfileRequest{
		SourceName: "detail-fences.yaml",
		Content:    runtimeExecutorProfile,
	})
	if err != nil {
		t.Fatalf("save profile: %v", err)
	}
	listed, err := service.ListProfiles(context.Background())
	if err != nil {
		t.Fatalf("list profile: %v", err)
	}

	for name, request := range map[string]*contractv1.RequestEnvelope{
		"blank id": profileDetailEnvelopeForTest(
			base, "detail-blank", "", saved.ContentSHA256, nil,
		),
		"spaced id": profileDetailEnvelopeForTest(
			base, "detail-spaced", " "+saved.ID, saved.ContentSHA256, nil,
		),
		"long id": profileDetailEnvelopeForTest(
			base, "detail-long", strings.Repeat("p", 257), saved.ContentSHA256, nil,
		),
		"invalid hash": profileDetailEnvelopeForTest(
			base, "detail-hash", saved.ID, strings.Repeat("f", 64), nil,
		),
		"invalid minimum": profileDetailEnvelopeForTest(
			base,
			"detail-minimum",
			saved.ID,
			saved.ContentSHA256,
			&model.StateVersion{Lineage: "invalid", Generation: 1},
		),
	} {
		t.Run(name, func(t *testing.T) {
			failure := executeEnvelopeForTest(t, executor, request).GetError()
			if failure.GetCode() != contractv1.ErrorCode_ERROR_CODE_INVALID_ARGUMENT ||
				failure.GetRetryable() ||
				len(failure.GetFieldViolations()) != 1 {
				t.Fatalf("invalid OP130 request error = %#v", failure)
			}
		})
	}

	missing := executeEnvelopeForTest(
		t,
		executor,
		profileDetailEnvelopeForTest(
			base,
			"detail-missing",
			"missing-profile",
			saved.ContentSHA256,
			nil,
		),
	).GetError()
	if missing.GetCode() != contractv1.ErrorCode_ERROR_CODE_NOT_FOUND ||
		missing.GetRetryable() ||
		missing.GetFieldViolations()[0].GetField() != "get_profile_detail.profile_id" {
		t.Fatalf("missing OP130 error = %#v", missing)
	}

	stale := executeEnvelopeForTest(
		t,
		executor,
		profileDetailEnvelopeForTest(
			base,
			"detail-stale",
			saved.ID,
			"sha256:"+strings.Repeat("f", 64),
			nil,
		),
	).GetError()
	if stale.GetCode() != contractv1.ErrorCode_ERROR_CODE_CONFLICT ||
		stale.GetRetryable() ||
		stale.GetFieldViolations()[0].GetField() !=
			"get_profile_detail.expected_content_sha256" {
		t.Fatalf("stale OP130 error = %#v", stale)
	}

	otherLineage := listed.StateVersion
	otherLineage.Lineage = "s1:" + strings.Repeat("f", 32)
	tooNew := listed.StateVersion
	tooNew.Generation++
	for name, minimum := range map[string]model.StateVersion{
		"cross lineage": otherLineage,
		"too new":       tooNew,
	} {
		t.Run(name, func(t *testing.T) {
			failure := executeEnvelopeForTest(
				t,
				executor,
				profileDetailEnvelopeForTest(
					base,
					"detail-"+strings.ReplaceAll(name, " ", "-"),
					saved.ID,
					saved.ContentSHA256,
					&minimum,
				),
			).GetError()
			if failure.GetCode() != contractv1.ErrorCode_ERROR_CODE_CONFLICT ||
				!failure.GetRetryable() ||
				failure.GetFieldViolations()[0].GetField() !=
					"get_profile_detail.minimum_state_version" {
				t.Fatalf("minimum OP130 error = %#v", failure)
			}
		})
	}
}

func TestExecutorGetProfileDetailClassifiesContextInternalAndCorrelationFailures(t *testing.T) {
	base := time.Unix(1_735_689_600, 0).UTC()
	hash := "sha256:" + strings.Repeat("1", 64)
	request := profileDetailEnvelopeForTest(
		base,
		"detail-injected",
		"profile-detail",
		hash,
		nil,
	)
	for name, injected := range map[string]error{
		"cancelled": context.Canceled,
		"deadline":  context.DeadlineExceeded,
		"internal":  appservice.ErrProfileDetailInconsistent,
	} {
		t.Run(name, func(t *testing.T) {
			executor := &Executor{
				Service: appservice.New(),
				Now:     func() time.Time { return base },
				GetProfileDetail: func(
					context.Context,
					model.GetProfileDetailRequest,
				) (*model.ProfileDetail, error) {
					return nil, injected
				},
			}
			failure := executeEnvelopeForTest(t, executor, request).GetError()
			switch {
			case errors.Is(injected, context.Canceled):
				if failure.GetCode() != contractv1.ErrorCode_ERROR_CODE_CANCELLED ||
					!failure.GetRetryable() {
					t.Fatalf("cancelled OP130 error = %#v", failure)
				}
			case errors.Is(injected, context.DeadlineExceeded):
				if failure.GetCode() != contractv1.ErrorCode_ERROR_CODE_DEADLINE_EXCEEDED ||
					!failure.GetRetryable() {
					t.Fatalf("deadline OP130 error = %#v", failure)
				}
			default:
				if failure.GetCode() != contractv1.ErrorCode_ERROR_CODE_INTERNAL ||
					failure.GetRetryable() {
					t.Fatalf("internal OP130 error = %#v", failure)
				}
			}
		})
	}

	executor := &Executor{
		Service: appservice.New(),
		Now:     func() time.Time { return base },
		GetProfileDetail: func(
			context.Context,
			model.GetProfileDetailRequest,
		) (*model.ProfileDetail, error) {
			return &model.ProfileDetail{
				Profile: &model.Profile{
					ID:               "another-profile",
					SourceName:       "detail.yaml",
					Engine:           "mihomo",
					ContentSizeBytes: 1,
					ContentSHA256:    hash,
				},
				UpdatedAt: 1,
				StateVersion: model.StateVersion{
					Lineage:    "s1:" + strings.Repeat("1", 32),
					Generation: 1,
				},
			}, nil
		},
	}
	if failure := executeEnvelopeForTest(t, executor, request).GetError(); failure.GetCode() != contractv1.ErrorCode_ERROR_CODE_INTERNAL {
		t.Fatalf("miscorrelated OP130 detail error = %#v", failure)
	}
}

func TestExecutorGetProfileDetailOversizeReturnsCorrelatedStructuredFailure(t *testing.T) {
	base := time.Unix(1_735_689_600, 0).UTC()
	hash := "sha256:" + strings.Repeat("1", 64)
	executor := &Executor{
		Service: appservice.New(),
		Now:     func() time.Time { return base },
		GetProfileDetail: func(
			context.Context,
			model.GetProfileDetailRequest,
		) (*model.ProfileDetail, error) {
			return &model.ProfileDetail{
				Profile: &model.Profile{
					ID:               "profile-oversize",
					SourceName:       "oversize.yaml",
					ConfigHash:       "config-hash",
					Engine:           "mihomo",
					Warnings:         []string{strings.Repeat("x", maxResponseBytes+1)},
					ContentSizeBytes: 1,
					ContentSHA256:    hash,
				},
				UpdatedAt: 1,
				StateVersion: model.StateVersion{
					Lineage:    "s1:" + strings.Repeat("1", 32),
					Generation: 1,
				},
			}, nil
		},
	}
	request := profileDetailEnvelopeForTest(
		base,
		"detail-oversize",
		"profile-oversize",
		hash,
		nil,
	)
	encoded := executor.Execute(
		context.Background(),
		marshalEnvelopeForTest(t, request),
	)
	if len(encoded) == 0 || len(encoded) > maxResponseBytes {
		t.Fatalf("bounded OP130 failure size = %d", len(encoded))
	}
	response := &contractv1.ResponseEnvelope{}
	if err := proto.Unmarshal(encoded, response); err != nil {
		t.Fatalf("decode OP130 failure: %v", err)
	}
	failure := response.GetError()
	if response.GetRequestId() != "detail-oversize" ||
		failure.GetCode() != contractv1.ErrorCode_ERROR_CODE_FAILED_PRECONDITION ||
		failure.GetRetryable() ||
		failure.GetFieldViolations()[0].GetField() != "get_profile_detail.profile_id" {
		t.Fatalf("oversize OP130 response = %#v", response)
	}
}

func profileDetailEnvelopeForTest(
	base time.Time,
	requestID string,
	profileID string,
	expectedHash string,
	minimum *model.StateVersion,
) *contractv1.RequestEnvelope {
	request := &contractv1.GetProfileDetailRequest{
		ProfileId:             profileID,
		ExpectedContentSha256: expectedHash,
	}
	if minimum != nil {
		request.MinimumStateVersion = &contractv1.StateVersion{
			Lineage:    minimum.Lineage,
			Generation: minimum.Generation,
		}
	}
	return coreReadEnvelopeForTest(
		base,
		requestID,
		&contractv1.ExecuteRequest{
			Operation: &contractv1.ExecuteRequest_GetProfileDetail{
				GetProfileDetail: request,
			},
		},
	)
}
