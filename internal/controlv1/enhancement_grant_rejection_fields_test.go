package controlv1

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/seanbao/netpilot/internal/appservice"
	pb "github.com/seanbao/netpilot/internal/contract/gen/netpilot/v1"
	"github.com/seanbao/netpilot/internal/model"
	"google.golang.org/protobuf/proto"
)

const originalGrantConflictMessage = "enhancement grant references changed or review expired; read and review again"

func requireGrantConflictField(t *testing.T, response *pb.ResponseEnvelope, field string) {
	t.Helper()
	e := response.GetError()
	if e == nil || response.GetExecute() != nil || e.Code != pb.ErrorCode_ERROR_CODE_CONFLICT || e.Origin != pb.ErrorOrigin_ERROR_ORIGIN_CORE ||
		e.Message != originalGrantConflictMessage || len(e.FieldViolations) != 1 || e.FieldViolations[0].Field != field || e.FieldViolations[0].Description != originalGrantConflictMessage {
		t.Fatalf("real rejected request changed code/message/shape or lost safe field: %+v", response)
	}
}

func TestEnhancementGrantReadOriginalWireFencesExposeOnlySafeFields(t *testing.T) {
	for _, tc := range []struct{ reason, field string }{
		{"state_version", "expected_state_version"},
		{"configuration", "expected_configuration_revision"},
		{"owner", "catalog_reference.owner"},
		{"artifact", "catalog_reference.artifact"},
	} {
		t.Run(tc.reason, func(t *testing.T) {
			f := newEnhancementControlFixture(t, false)
			q := proto.Clone(f.choicesRequest).(*pb.ReadEnhancementGrantChoicesRequest)
			q.ExpectedStateVersion = proto.Clone(f.choices.SourceStateVersion).(*pb.StateVersion)
			q.Kind, q.Limit = pb.EnhancementGrantChoiceKind_ENHANCEMENT_GRANT_CHOICE_KIND_GROUP, 1
			switch tc.reason {
			case "state_version":
				q.ExpectedStateVersion.Generation++
			case "configuration":
				q.ExpectedConfigurationRevision = "sha256:" + strings.Repeat("0", 64)
			case "owner":
				q.ExpectedOwnerEpoch = "rm1:" + strings.Repeat("0", 32) + ":2"
			case "artifact":
				q.ExpectedArtifactSha256 = "sha256:" + strings.Repeat("0", 64)
			}
			beforeReads := f.reader.graphReads
			request := coreReadEnvelopeForTest(time.Now(), "safe-reason-"+tc.reason, &pb.ExecuteRequest{Operation: &pb.ExecuteRequest_ReadEnhancementGrantChoices{ReadEnhancementGrantChoices: q}})
			response := executeEnvelopeForTest(t, f.e, request)
			requireGrantConflictField(t, response, "read_enhancement_grant_choices."+tc.field)
			if f.reader.graphReads != beforeReads || len(f.read(t).Slots) != 0 {
				t.Fatal("reason field bypassed a source rejection or created consent")
			}
		})
	}
}

func TestEnhancementGrantColdAdmissionActualDurableWriteKeepsCallerCASRejected(t *testing.T) {
	f := newEnhancementControlFixture(t, false)
	q := proto.Clone(f.choicesRequest).(*pb.ReadEnhancementGrantChoicesRequest)
	q.ExpectedStateVersion = proto.Clone(f.choices.SourceStateVersion).(*pb.StateVersion)
	q.Kind, q.Limit = pb.EnhancementGrantChoiceKind_ENHANCEMENT_GRANT_CHOICE_KIND_GROUP, 1
	// A genuine trusted-port mismatch consumes the retained source first.
	f.reader.badSource = true
	old := executeEnvelopeForTest(t, f.e, coreReadEnvelopeForTest(time.Now(), "retire-reason-source", &pb.ExecuteRequest{Operation: &pb.ExecuteRequest_ReadEnhancementGrantChoices{ReadEnhancementGrantChoices: q}}))
	if old.GetError() == nil {
		t.Fatal("fixture did not retire its actual catalog")
	}
	f.reader.badSource = false
	hooks := 0
	f.e.BeforeScopedEnhancementCatalogAdmission = func(ctx context.Context, svc *appservice.Service) error {
		hooks++
		// Real Core transaction, not a forged response or substituted RootError.
		_, err := svc.SaveProfile(ctx, model.ImportProfileRequest{SourceName: "unrelated-cold-reason.yaml", Content: "mode: rule\nrules:\n  - MATCH,DIRECT\n"})
		return err
	}
	beforeReads := f.reader.catalogReads
	response := executeEnvelopeForTest(t, f.e, coreReadEnvelopeForTest(time.Now(), "cold-reason-after-real-write", &pb.ExecuteRequest{Operation: &pb.ExecuteRequest_ReadEnhancementGrantChoices{ReadEnhancementGrantChoices: q}}))
	requireGrantConflictField(t, response, "read_enhancement_grant_choices.catalog_admission.state_version")
	if hooks != 1 || f.reader.catalogReads != beforeReads || len(f.read(t).Slots) != 0 {
		t.Fatal("cold hook read native or created consent after stale caller CAS")
	}
}

func TestEnhancementGrantTrustedSourceReasonKeepsOriginalFailedPrecondition(t *testing.T) {
	f := newEnhancementControlFixture(t, false)
	q := proto.Clone(f.choicesRequest).(*pb.ReadEnhancementGrantChoicesRequest)
	q.ExpectedStateVersion = proto.Clone(f.choices.SourceStateVersion).(*pb.StateVersion)
	q.Kind, q.Limit = pb.EnhancementGrantChoiceKind_ENHANCEMENT_GRANT_CHOICE_KIND_GROUP, 1
	f.reader.badSource = true
	r := executeEnvelopeForTest(t, f.e, coreReadEnvelopeForTest(time.Now(), "source-reason-code", &pb.ExecuteRequest{Operation: &pb.ExecuteRequest_ReadEnhancementGrantChoices{ReadEnhancementGrantChoices: q}}))
	e := r.GetError()
	if e == nil || r.GetExecute() != nil || e.Code != pb.ErrorCode_ERROR_CODE_FAILED_PRECONDITION || e.Origin != pb.ErrorOrigin_ERROR_ORIGIN_CORE ||
		e.Message != "enhancement grant needs a current trusted native source" || len(e.FieldViolations) != 1 ||
		e.FieldViolations[0].Field != "read_enhancement_grant_choices.catalog_reference.source" {
		t.Fatal("safe reason changed original trusted-source rejection", r)
	}
}
