package controlv1

import (
	"bytes"
	"context"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/seanbao/netpilot/internal/appservice"
	contractv1 "github.com/seanbao/netpilot/internal/contract/gen/netpilot/v1"
	"github.com/seanbao/netpilot/internal/model"
	"google.golang.org/protobuf/encoding/protowire"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/reflect/protoreflect"
)

func TestExecutorRequestCapacityIsBoundedAndAllowsMaximumChunk(t *testing.T) {
	base := time.Unix(1_700_000_000, 0).UTC()
	service := appservice.New()
	executor := &Executor{Service: service, Now: func() time.Time { return base }}
	content := "proxies: []\n#" + strings.Repeat("x", appservice.MaxProfileContentChunkBytes-len("proxies: []\n#"))
	lease := stageProfileContentForTest(t, executor, base, content, 60_001)
	request := coreReadEnvelopeForTest(base, "maximum-valid-content-chunk", &contractv1.ExecuteRequest{
		Operation: &contractv1.ExecuteRequest_ImportProfile{ImportProfile: &contractv1.ImportProfileRequest{
			SourceName:        "capacity.yaml",
			ContentDescriptor: proto.Clone(lease.GetDescriptor_()).(*contractv1.ProfileContentDescriptor),
		}},
	})
	request.ProfileContentLease = proto.Clone(lease).(*contractv1.ProfileContentLease)
	wire := marshalEnvelopeForTest(t, request)
	if len(wire) >= maxRequestBytes {
		t.Fatalf("descriptor import wire size = %d, want below request cap %d", len(wire), maxRequestBytes)
	}
	response := executeAdversarialWire(t, executor, wire)
	if response.GetExecute().GetImportProfile().GetProfile().GetId() == "" || response.GetError() != nil {
		t.Fatalf("maximum-chunk staged import response = %#v", response)
	}

	failure := executeAdversarialWire(t, executor, make([]byte, maxRequestBytes+1)).GetError()
	requireAdversarialError(t, failure, contractv1.ErrorCode_ERROR_CODE_INVALID_ARGUMENT, "request")
	assertProfileCount(t, service, 0)
}

func TestExecutorRejectsNestedUnknownAndAmbiguousOneofWireWithoutSideEffects(t *testing.T) {
	base := time.Unix(1_700_000_000, 0).UTC()
	service := appservice.New()
	executor := &Executor{Service: service, Now: func() time.Time { return base }}

	t.Run("nested unknown field", func(t *testing.T) {
		request := coreReadEnvelopeForTest(base, "nested-unknown", &contractv1.ExecuteRequest{
			Operation: &contractv1.ExecuteRequest_ListProfiles{ListProfiles: &contractv1.ListProfilesRequest{}},
		})
		nested := request.GetExecute().GetListProfiles().ProtoReflect()
		nested.SetUnknown(protowire.AppendVarint(protowire.AppendTag(nil, 99, protowire.VarintType), 1))
		failure := executeAdversarialWire(t, executor, marshalEnvelopeForTest(t, request)).GetError()
		requireAdversarialError(t, failure, contractv1.ErrorCode_ERROR_CODE_INVALID_ARGUMENT, "request")
	})

	t.Run("root oneof conflict", func(t *testing.T) {
		request := coreReadEnvelopeForTest(base, "root-oneof-conflict", &contractv1.ExecuteRequest{
			Operation: &contractv1.ExecuteRequest_ListProfiles{ListProfiles: &contractv1.ListProfilesRequest{}},
		})
		wire := marshalEnvelopeForTest(t, request)
		wire = appendMessageFieldForTest(wire, request.ProtoReflect().Descriptor().Fields().ByName("cancel"), nil)
		failure := executeAdversarialWire(t, executor, wire).GetError()
		requireAdversarialError(t, failure, contractv1.ErrorCode_ERROR_CODE_INVALID_ARGUMENT, "request")
	})

	t.Run("nested operation conflict", func(t *testing.T) {
		save := &contractv1.SaveProfileRequest{
			SourceName:        "must-not-save.yaml",
			ContentDescriptor: profileContentDescriptorForTest(runtimeExecutorProfile),
		}
		envelope := runtimeMutationEnvelopeForTest(
			t, base, "nested-operation-conflict", contractv1.Operation_OPERATION_SAVE_PROFILE, save, 8_001,
		)
		metadata := proto.Clone(envelope).(*contractv1.RequestEnvelope)
		metadata.Request = nil
		wire := marshalEnvelopeForTest(t, metadata)
		execute := &contractv1.ExecuteRequest{Operation: &contractv1.ExecuteRequest_ImportProfile{
			ImportProfile: &contractv1.ImportProfileRequest{
				SourceName:        "first.yaml",
				ContentDescriptor: profileContentDescriptorForTest("{}"),
			},
		}}
		executeWire, err := proto.MarshalOptions{Deterministic: true}.Marshal(execute)
		if err != nil {
			t.Fatalf("marshal first operation: %v", err)
		}
		executeWire = appendMessageFieldForTest(
			executeWire,
			execute.ProtoReflect().Descriptor().Fields().ByName("save_profile"),
			mustMarshalAdversarialMessage(t, save),
		)
		wire = appendMessageFieldForTest(
			wire,
			envelope.ProtoReflect().Descriptor().Fields().ByName("execute"),
			executeWire,
		)
		failure := executeAdversarialWire(t, executor, wire).GetError()
		requireAdversarialError(t, failure, contractv1.ErrorCode_ERROR_CODE_INVALID_ARGUMENT, "request")
	})

	t.Run("repeated same operation field", func(t *testing.T) {
		save := &contractv1.SaveProfileRequest{
			SourceName:        "must-not-repeat.yaml",
			ContentDescriptor: profileContentDescriptorForTest(runtimeExecutorProfile),
		}
		envelope := runtimeMutationEnvelopeForTest(
			t, base, "repeated-operation", contractv1.Operation_OPERATION_SAVE_PROFILE, save, 8_002,
		)
		metadata := proto.Clone(envelope).(*contractv1.RequestEnvelope)
		metadata.Request = nil
		wire := marshalEnvelopeForTest(t, metadata)
		execute := &contractv1.ExecuteRequest{}
		field := execute.ProtoReflect().Descriptor().Fields().ByName("save_profile")
		payload := mustMarshalAdversarialMessage(t, save)
		executeWire := appendMessageFieldForTest(nil, field, payload)
		executeWire = appendMessageFieldForTest(executeWire, field, payload)
		wire = appendMessageFieldForTest(
			wire,
			envelope.ProtoReflect().Descriptor().Fields().ByName("execute"),
			executeWire,
		)
		failure := executeAdversarialWire(t, executor, wire).GetError()
		requireAdversarialError(t, failure, contractv1.ErrorCode_ERROR_CODE_INVALID_ARGUMENT, "request")
	})

	assertProfileCount(t, service, 0)
}

func TestExecutorRejectsOversizedRepeatedInputsWithoutStateChanges(t *testing.T) {
	service, profileID, base, executor := runtimeHostExecutorForTest(t)
	before, err := service.RuntimeConfig(context.Background(), model.ListRuntimeConfigRequest{ProfileID: profileID})
	if err != nil {
		t.Fatalf("runtime config before adversarial inputs: %v", err)
	}

	t.Run("metric samples", func(t *testing.T) {
		samples := make([]*contractv1.MetricSample, maxRuntimeEvidenceBatch+1)
		for index := range samples {
			samples[index] = &contractv1.MetricSample{Id: "invalid-but-unreached"}
		}
		request := coreReadEnvelopeForTest(base, "too-many-metrics", &contractv1.ExecuteRequest{
			Operation: &contractv1.ExecuteRequest_ReportMetricSamples{ReportMetricSamples: &contractv1.ReportMetricSamplesRequest{
				ProfileId: profileID, EvidenceBatchId: "too-many-metrics", Samples: samples,
			}},
		})
		failure := executeEnvelopeForTest(t, executor, request).GetError()
		requireAdversarialError(t, failure, contractv1.ErrorCode_ERROR_CODE_INVALID_ARGUMENT, "report_metric_samples.samples")
	})

	t.Run("runtime observations", func(t *testing.T) {
		observations := make([]*contractv1.RuntimeObservation, maxRuntimeEvidenceBatch+1)
		for index := range observations {
			observations[index] = &contractv1.RuntimeObservation{Id: "invalid-but-unreached"}
		}
		request := coreReadEnvelopeForTest(base, "too-many-observations", &contractv1.ExecuteRequest{
			Operation: &contractv1.ExecuteRequest_ReportRuntimeObservations{ReportRuntimeObservations: &contractv1.ReportRuntimeObservationsRequest{
				ProfileId: profileID, EvidenceBatchId: "too-many-observations", Observations: observations,
			}},
		})
		failure := executeEnvelopeForTest(t, executor, request).GetError()
		requireAdversarialError(t, failure, contractv1.ErrorCode_ERROR_CODE_INVALID_ARGUMENT, "report_runtime_observations.observations")
	})

	t.Run("runtime planning paths", func(t *testing.T) {
		mapped, mapErr := runtimeConfigResponse(before)
		if mapErr != nil {
			t.Fatalf("map runtime config: %v", mapErr)
		}
		request := coreReadEnvelopeForTest(base, "too-many-planning-paths", &contractv1.ExecuteRequest{
			Operation: &contractv1.ExecuteRequest_PlanRuntimePaths{PlanRuntimePaths: &contractv1.PlanRuntimePathsRequest{
				Host: "capacity.example",
				Snapshot: &contractv1.RuntimePathPlanningSnapshot{
					ProfileId: profileID, StateVersion: mapped.GetStateVersion(), RuntimePolicy: mapped.GetRuntimePolicy(), AvailablePaths: mapped.GetAvailablePaths(),
				},
			}},
		})
		failure := executeEnvelopeForTest(t, executor, request).GetError()
		requireAdversarialError(t, failure, contractv1.ErrorCode_ERROR_CODE_INVALID_ARGUMENT, "plan_runtime_paths.snapshot")
	})

	after, err := service.RuntimeConfig(context.Background(), model.ListRuntimeConfigRequest{ProfileID: profileID})
	if err != nil {
		t.Fatalf("runtime config after adversarial inputs: %v", err)
	}
	if !reflect.DeepEqual(after, before) {
		t.Fatalf("over-limit requests changed runtime state:\nbefore=%#v\nafter=%#v", before, after)
	}
}

func TestExecutorRejectsOverLimitProfileAndLegalLengthMaliciousPayload(t *testing.T) {
	base := time.Unix(1_700_000_000, 0).UTC()
	service := appservice.New()
	executor := &Executor{Service: service, Now: func() time.Time { return base }}
	content := "proxies:\n" + strings.Repeat("  - {}\n", maxProfileItems+1)
	lease := stageProfileContentForTest(t, executor, base, content, 70_001)
	request := coreReadEnvelopeForTest(base, "too-many-profile-items", &contractv1.ExecuteRequest{
		Operation: &contractv1.ExecuteRequest_ImportProfile{ImportProfile: &contractv1.ImportProfileRequest{
			SourceName:        "too-many-items.yaml",
			ContentDescriptor: proto.Clone(lease.GetDescriptor_()).(*contractv1.ProfileContentDescriptor),
		}},
	})
	request.ProfileContentLease = proto.Clone(lease).(*contractv1.ProfileContentLease)
	wire := marshalEnvelopeForTest(t, request)
	if len(wire) >= maxRequestBytes {
		t.Fatalf("malicious profile wire size = %d, want below request limit %d", len(wire), maxRequestBytes)
	}
	failure := executeAdversarialWire(t, executor, wire).GetError()
	requireAdversarialError(t, failure, contractv1.ErrorCode_ERROR_CODE_FAILED_PRECONDITION, "import_profile.content_descriptor")
	assertProfileCount(t, service, 0)
}

func TestMarshalBoundedReplacesOversizedResponse(t *testing.T) {
	protocol := contractv1.ProtocolVersion
	fingerprint := contractv1.SchemaFingerprint
	requestID := "oversized-response"
	completed := int64(1_700_000_000_000)
	traceparent := "00-4bf92f3577b34da6a3ce929d0e0e4736-00f067aa0ba902b7-01"
	tracestate := "vendor=value"
	response := &contractv1.ResponseEnvelope{
		ProtocolVersion: &protocol, SchemaFingerprint: &fingerprint, RequestId: &requestID, CompletedUnixMs: &completed,
		TraceContext: &contractv1.TraceContext{
			Traceparent: &traceparent,
			Tracestate:  &tracestate,
		},
		Response: &contractv1.ResponseEnvelope_Execute{Execute: &contractv1.ExecuteResponse{
			Result: &contractv1.ExecuteResponse_ImportProfile{ImportProfile: &contractv1.ImportProfileResponse{
				Profile: &contractv1.Profile{Id: "profile-large", Warnings: []string{strings.Repeat("x", maxResponseBytes+1)}},
			}},
		}},
	}
	encoded := marshalBounded(response)
	if repeated := marshalBounded(response); !bytes.Equal(encoded, repeated) {
		t.Fatal("bounded fallback is not deterministic")
	}
	decoded := requireBoundedEncodingFallback(t, encoded)
	if decoded.GetProtocolVersion() != protocol ||
		decoded.GetSchemaFingerprint() != fingerprint ||
		decoded.GetRequestId() != requestID ||
		decoded.GetCompletedUnixMs() != completed ||
		!proto.Equal(decoded.GetTraceContext(), response.GetTraceContext()) {
		t.Fatalf("bounded fallback correlation = %#v, want original response metadata", decoded)
	}
	if decoded.GetExecute() != nil || strings.Contains(string(encoded), strings.Repeat("x", 1024)) {
		t.Fatal("bounded fallback copied the oversized execute payload")
	}
}

func TestMarshalBoundedPreservesCorrelationWhenPayloadCannotBeMarshaled(t *testing.T) {
	protocol := contractv1.ProtocolVersion
	fingerprint := contractv1.SchemaFingerprint
	requestID := "unencodable-response"
	completed := int64(1_700_000_000_123)
	traceparent := "00-4bf92f3577b34da6a3ce929d0e0e4736-00f067aa0ba902b7-01"
	response := &contractv1.ResponseEnvelope{
		ProtocolVersion:   &protocol,
		SchemaFingerprint: &fingerprint,
		RequestId:         &requestID,
		CompletedUnixMs:   &completed,
		TraceContext:      &contractv1.TraceContext{Traceparent: &traceparent},
		Response: &contractv1.ResponseEnvelope_Execute{Execute: &contractv1.ExecuteResponse{
			Result: &contractv1.ExecuteResponse_ImportProfile{ImportProfile: &contractv1.ImportProfileResponse{
				Profile: &contractv1.Profile{Id: string([]byte{0xff})},
			}},
		}},
	}
	if _, err := (proto.MarshalOptions{Deterministic: true}).Marshal(response); err == nil {
		t.Fatal("test response unexpectedly marshaled")
	}

	decoded := requireBoundedEncodingFallback(t, marshalBounded(response))
	if decoded.GetRequestId() != requestID ||
		decoded.GetCompletedUnixMs() != completed ||
		!proto.Equal(decoded.GetTraceContext(), response.GetTraceContext()) {
		t.Fatalf("marshal-error fallback correlation = %#v, want original response metadata", decoded)
	}
}

func TestMarshalBoundedAcceptsStructuredErrorMetadataMap(t *testing.T) {
	protocol := contractv1.ProtocolVersion
	fingerprint := contractv1.SchemaFingerprint
	requestID := "structured-error-metadata"
	completed := int64(1_700_000_000_234)
	response := &contractv1.ResponseEnvelope{
		ProtocolVersion:   &protocol,
		SchemaFingerprint: &fingerprint,
		RequestId:         &requestID,
		CompletedUnixMs:   &completed,
		Response: &contractv1.ResponseEnvelope_Error{
			Error: &contractv1.StructuredError{
				Code:    contractv1.ErrorCode_ERROR_CODE_UNAVAILABLE,
				Origin:  contractv1.ErrorOrigin_ERROR_ORIGIN_CORE,
				Message: "retry later",
				Metadata: map[string]string{
					"authority": "core",
					"scope":     "profile",
				},
			},
		},
	}

	encoded := marshalBounded(response)
	if len(encoded) == 0 || len(encoded) > maxResponseBytes {
		t.Fatalf("structured error response size = %d", len(encoded))
	}
	var decoded contractv1.ResponseEnvelope
	if err := proto.Unmarshal(encoded, &decoded); err != nil {
		t.Fatalf("decode structured error response: %v", err)
	}
	if !proto.Equal(response, &decoded) {
		t.Fatalf("structured error metadata response changed: got %#v, want %#v", &decoded, response)
	}
}

func TestMarshalBoundedFailsClosedForInvalidResponseEnvelope(t *testing.T) {
	protocol := contractv1.ProtocolVersion
	fingerprint := contractv1.SchemaFingerprint
	requestID := "valid-correlation"
	completed := int64(1_700_000_000_456)
	validMetadata := func() *contractv1.ResponseEnvelope {
		return &contractv1.ResponseEnvelope{
			ProtocolVersion:   &protocol,
			SchemaFingerprint: &fingerprint,
			RequestId:         &requestID,
			CompletedUnixMs:   &completed,
		}
	}

	tests := map[string]*contractv1.ResponseEnvelope{
		"nil response":    nil,
		"missing payload": validMetadata(),
		"nil execute": func() *contractv1.ResponseEnvelope {
			response := validMetadata()
			response.Response = &contractv1.ResponseEnvelope_Execute{}
			return response
		}(),
		"missing protocol": func() *contractv1.ResponseEnvelope {
			response := validMetadata()
			response.ProtocolVersion = nil
			return response
		}(),
		"wrong protocol": func() *contractv1.ResponseEnvelope {
			response := validMetadata()
			invalid := contractv1.ProtocolVersion + 1
			response.ProtocolVersion = &invalid
			return response
		}(),
		"missing schema": func() *contractv1.ResponseEnvelope {
			response := validMetadata()
			response.SchemaFingerprint = nil
			return response
		}(),
		"invalid request id": func() *contractv1.ResponseEnvelope {
			response := validMetadata()
			invalid := "contains space"
			response.RequestId = &invalid
			return response
		}(),
		"invalid completion": func() *contractv1.ResponseEnvelope {
			response := validMetadata()
			invalid := int64(0)
			response.CompletedUnixMs = &invalid
			return response
		}(),
	}
	for name, response := range tests {
		t.Run(name, func(t *testing.T) {
			first := marshalBounded(response)
			second := marshalBounded(response)
			if !bytes.Equal(first, second) {
				t.Fatal("fail-closed fallback is not deterministic")
			}
			decoded := requireBoundedEncodingFallback(t, first)
			if decoded.GetProtocolVersion() != contractv1.ProtocolVersion ||
				decoded.GetSchemaFingerprint() != contractv1.SchemaFingerprint {
				t.Fatalf("fail-closed fallback contract metadata = %#v", decoded)
			}
			correlationValid := response != nil &&
				response.ProtocolVersion != nil &&
				response.GetProtocolVersion() == contractv1.ProtocolVersion &&
				response.SchemaFingerprint != nil &&
				response.GetSchemaFingerprint() == contractv1.SchemaFingerprint &&
				response.RequestId != nil &&
				requestIDPattern.MatchString(response.GetRequestId()) &&
				response.CompletedUnixMs != nil &&
				response.GetCompletedUnixMs() > 0
			if !correlationValid {
				if decoded.GetRequestId() != "invalid-request" ||
					decoded.GetCompletedUnixMs() != failClosedCompletedUnixMS ||
					decoded.GetTraceContext() != nil {
					t.Fatalf("invalid correlation was retained: %#v", decoded)
				}
			} else if decoded.GetRequestId() != requestID ||
				decoded.GetCompletedUnixMs() != completed {
				t.Fatalf("valid correlation was not retained for invalid payload: %#v", decoded)
			}
		})
	}
}

func TestMarshalBoundedFallbackIsItselfBounded(t *testing.T) {
	protocol := contractv1.ProtocolVersion
	fingerprint := contractv1.SchemaFingerprint
	requestID := "oversized-correlation"
	completed := int64(1_700_000_000_789)
	traceparent := strings.Repeat("t", maxResponseBytes)
	response := &contractv1.ResponseEnvelope{
		ProtocolVersion:   &protocol,
		SchemaFingerprint: &fingerprint,
		RequestId:         &requestID,
		CompletedUnixMs:   &completed,
		TraceContext:      &contractv1.TraceContext{Traceparent: &traceparent},
		Response: &contractv1.ResponseEnvelope_Execute{Execute: &contractv1.ExecuteResponse{
			Result: &contractv1.ExecuteResponse_ImportProfile{ImportProfile: &contractv1.ImportProfileResponse{
				Profile: &contractv1.Profile{Warnings: []string{strings.Repeat("x", maxResponseBytes)}},
			}},
		}},
	}

	decoded := requireBoundedEncodingFallback(t, marshalBounded(response))
	if decoded.GetRequestId() != "invalid-request" || decoded.GetTraceContext() != nil {
		t.Fatalf("unbounded correlation was retained: %#v", decoded)
	}
}

func requireBoundedEncodingFallback(t *testing.T, encoded []byte) *contractv1.ResponseEnvelope {
	t.Helper()
	if len(encoded) == 0 || len(encoded) > maxResponseBytes {
		t.Fatalf("bounded response size = %d", len(encoded))
	}
	var decoded contractv1.ResponseEnvelope
	if err := proto.Unmarshal(encoded, &decoded); err != nil {
		t.Fatalf("decode bounded fallback: %v", err)
	}
	failure := decoded.GetError()
	if failure.GetCode() != contractv1.ErrorCode_ERROR_CODE_INTERNAL ||
		failure.GetOrigin() != contractv1.ErrorOrigin_ERROR_ORIGIN_CORE ||
		failure.GetMessage() != "Core control response could not be encoded within its transport limit" ||
		failure.GetRetryable() ||
		decoded.GetExecute() != nil {
		t.Fatalf("bounded fallback response = %#v", &decoded)
	}
	return &decoded
}

func executeAdversarialWire(t *testing.T, executor *Executor, wire []byte) *contractv1.ResponseEnvelope {
	t.Helper()
	encoded := executor.Execute(context.Background(), wire)
	if len(encoded) == 0 || len(encoded) > maxResponseBytes {
		t.Fatalf("executor response size = %d, want 1-%d", len(encoded), maxResponseBytes)
	}
	var response contractv1.ResponseEnvelope
	if err := proto.Unmarshal(encoded, &response); err != nil {
		t.Fatalf("decode executor response: %v", err)
	}
	return &response
}

func requireAdversarialError(t *testing.T, failure *contractv1.StructuredError, code contractv1.ErrorCode, field string) {
	t.Helper()
	if failure.GetCode() != code || len(failure.GetFieldViolations()) != 1 || failure.GetFieldViolations()[0].GetField() != field {
		t.Fatalf("structured error = %#v, want code %s field %q", failure, code, field)
	}
}

func assertProfileCount(t *testing.T, service *appservice.Service, want int) {
	t.Helper()
	profiles, err := service.ListProfiles(context.Background())
	if err != nil {
		t.Fatalf("list profiles: %v", err)
	}
	if len(profiles.Profiles) != want {
		t.Fatalf("profile count = %d, want %d", len(profiles.Profiles), want)
	}
}

func appendMessageFieldForTest(input []byte, field protoreflect.FieldDescriptor, message []byte) []byte {
	input = protowire.AppendTag(input, protowire.Number(field.Number()), protowire.BytesType)
	return protowire.AppendBytes(input, message)
}

func mustMarshalAdversarialMessage(t *testing.T, message proto.Message) []byte {
	t.Helper()
	encoded, err := proto.MarshalOptions{Deterministic: true}.Marshal(message)
	if err != nil {
		t.Fatalf("marshal adversarial message: %v", err)
	}
	return encoded
}
