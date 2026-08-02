package controlv1

import (
	"strings"
	"testing"
	"time"

	"github.com/seanbao/netpilot/internal/appservice"
	contractv1 "github.com/seanbao/netpilot/internal/contract/gen/netpilot/v1"
)

func TestExecutorRunsTypedCoreLifecycleWithoutMutationRef(t *testing.T) {
	base := time.Now().UTC().Truncate(time.Millisecond)
	service := appservice.New()
	executor := &Executor{Service: service, Now: func() time.Time { return base }}

	initializeEnvelope := coreReadEnvelopeForTest(base, "core-initialize", &contractv1.ExecuteRequest{
		Operation: &contractv1.ExecuteRequest_InitializeCore{InitializeCore: &contractv1.InitializeCoreRequest{
			DataDir: t.TempDir(),
		}},
	})
	initialize := executeEnvelopeForTest(t, executor, initializeEnvelope)
	if initialize.GetError() != nil || initialize.GetExecute().GetInitializeCore().GetState() !=
		contractv1.CoreLifecycleState_CORE_LIFECYCLE_STATE_INITIALIZED {
		t.Fatalf("typed Core initialize = %#v", initialize)
	}
	if err := appservice.DefaultService().Flush(t.Context()); err != nil {
		t.Fatalf("replacement default service is not usable: %v", err)
	}

	flush := executeEnvelopeForTest(t, executor, coreReadEnvelopeForTest(base, "core-flush", &contractv1.ExecuteRequest{
		Operation: &contractv1.ExecuteRequest_FlushCore{FlushCore: &contractv1.FlushCoreRequest{}},
	}))
	if flush.GetError() != nil || flush.GetExecute().GetFlushCore().GetState() !=
		contractv1.CoreLifecycleState_CORE_LIFECYCLE_STATE_FLUSHED {
		t.Fatalf("typed Core flush = %#v", flush)
	}

	closeResponse := executeEnvelopeForTest(t, executor, coreReadEnvelopeForTest(base, "core-close", &contractv1.ExecuteRequest{
		Operation: &contractv1.ExecuteRequest_CloseCore{CloseCore: &contractv1.CloseCoreRequest{}},
	}))
	if closeResponse.GetError() != nil || closeResponse.GetExecute().GetCloseCore().GetState() !=
		contractv1.CoreLifecycleState_CORE_LIFECYCLE_STATE_CLOSED {
		t.Fatalf("typed Core close = %#v", closeResponse)
	}
	repeated := executeEnvelopeForTest(t, executor, coreReadEnvelopeForTest(base, "core-close-repeat", &contractv1.ExecuteRequest{
		Operation: &contractv1.ExecuteRequest_CloseCore{CloseCore: &contractv1.CloseCoreRequest{}},
	}))
	if repeated.GetError() != nil || repeated.GetExecute().GetCloseCore().GetState() !=
		contractv1.CoreLifecycleState_CORE_LIFECYCLE_STATE_CLOSED {
		t.Fatalf("repeated typed Core close = %#v", repeated)
	}
	failure := executeEnvelopeForTest(t, executor, coreReadEnvelopeForTest(base, "core-flush-closed", &contractv1.ExecuteRequest{
		Operation: &contractv1.ExecuteRequest_FlushCore{FlushCore: &contractv1.FlushCoreRequest{}},
	})).GetError()
	if failure.GetCode() != contractv1.ErrorCode_ERROR_CODE_FAILED_PRECONDITION {
		t.Fatalf("flush closed Core error = %#v", failure)
	}
}

func TestExecutorRejectsUnsafeCoreDataDirectories(t *testing.T) {
	base := time.Now().UTC().Truncate(time.Millisecond)
	executor := &Executor{Service: appservice.New(), Now: func() time.Time { return base }}
	for name, dataDir := range map[string]string{
		"empty":       "",
		"relative":    "relative/state",
		"whitespace":  " /tmp/netpilot-state",
		"control":     "/tmp/netpilot\nstate",
		"not-clean":   "/tmp/netpilot/../state",
		"over-length": "/" + strings.Repeat("a", maxCoreDataDirBytes),
	} {
		t.Run(name, func(t *testing.T) {
			failure := executeEnvelopeForTest(t, executor, coreReadEnvelopeForTest(base, "invalid-data-dir-"+name, &contractv1.ExecuteRequest{
				Operation: &contractv1.ExecuteRequest_InitializeCore{InitializeCore: &contractv1.InitializeCoreRequest{DataDir: dataDir}},
			})).GetError()
			if failure.GetCode() != contractv1.ErrorCode_ERROR_CODE_INVALID_ARGUMENT ||
				len(failure.GetFieldViolations()) != 1 || failure.GetFieldViolations()[0].GetField() != "initialize_core.data_dir" {
				t.Fatalf("unsafe data_dir error = %#v", failure)
			}
		})
	}
}

func TestExecutorRunsBoundedTypedRedaction(t *testing.T) {
	base := time.Now().UTC().Truncate(time.Millisecond)
	executor := &Executor{Service: appservice.New(), Now: func() time.Time { return base }}
	response := executeEnvelopeForTest(t, executor, coreReadEnvelopeForTest(base, "typed-redact", &contractv1.ExecuteRequest{
		Operation: &contractv1.ExecuteRequest_RedactText{RedactText: &contractv1.RedactTextRequest{Text: "password=mobile-secret"}},
	}))
	if response.GetError() != nil || response.GetExecute().GetRedactText().GetText() != "password=<redacted>" {
		t.Fatalf("typed redaction = %#v", response)
	}

	boundary := strings.Repeat("a", maxRedactTextBytes)
	boundaryResponse := executeEnvelopeForTest(t, executor, coreReadEnvelopeForTest(base, "typed-redact-boundary", &contractv1.ExecuteRequest{
		Operation: &contractv1.ExecuteRequest_RedactText{RedactText: &contractv1.RedactTextRequest{Text: boundary}},
	}))
	if boundaryResponse.GetError() != nil || len(boundaryResponse.GetExecute().GetRedactText().GetText()) != maxRedactTextBytes {
		t.Fatalf("boundary redaction = %#v", boundaryResponse.GetError())
	}

	oversized := executeEnvelopeForTest(t, executor, coreReadEnvelopeForTest(base, "typed-redact-oversized", &contractv1.ExecuteRequest{
		Operation: &contractv1.ExecuteRequest_RedactText{RedactText: &contractv1.RedactTextRequest{Text: boundary + "a"}},
	})).GetError()
	if oversized.GetCode() != contractv1.ErrorCode_ERROR_CODE_INVALID_ARGUMENT ||
		len(oversized.GetFieldViolations()) != 1 || oversized.GetFieldViolations()[0].GetField() != "redact_text.text" {
		t.Fatalf("oversized redaction error = %#v", oversized)
	}
}

func TestLifecycleAndRedactionRejectMutationRefs(t *testing.T) {
	base := time.Now().UTC().Truncate(time.Millisecond)
	executor := &Executor{Service: appservice.New(), Now: func() time.Time { return base }}
	envelope := coreReadEnvelopeForTest(base, "redact-mutation-ref", &contractv1.ExecuteRequest{
		Operation: &contractv1.ExecuteRequest_RedactText{RedactText: &contractv1.RedactTextRequest{Text: "safe"}},
	})
	envelope.MutationRef = &contractv1.MutationRef{}
	failure := executeEnvelopeForTest(t, executor, envelope).GetError()
	if failure.GetCode() != contractv1.ErrorCode_ERROR_CODE_INVALID_ARGUMENT ||
		len(failure.GetFieldViolations()) != 1 || failure.GetFieldViolations()[0].GetField() != "mutation_ref" {
		t.Fatalf("redaction MutationRef error = %#v", failure)
	}
}
