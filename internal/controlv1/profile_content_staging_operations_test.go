package controlv1

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"testing"
	"time"

	"github.com/seanbao/netpilot/internal/appservice"
	contractv1 "github.com/seanbao/netpilot/internal/contract/gen/netpilot/v1"
	"google.golang.org/protobuf/proto"
)

func TestExecutorPutProfileContentSupportsResumeReplayImportAndRelease(t *testing.T) {
	service := appservice.New()
	base := time.Now().UTC().Truncate(time.Millisecond)
	executor := &Executor{Service: service, Now: func() time.Time { return base }}
	content := []byte("proxies: []\n#" + string(bytes.Repeat([]byte{'x'}, appservice.MaxProfileContentChunkBytes+11)))
	lease := profileContentLeaseMessageForTest("op125-lifecycle", content, base)

	begin := putProfileContentEnvelopeForTest(
		base,
		"op125-begin",
		&contractv1.PutProfileContentRequest_Begin{
			Begin: &contractv1.BeginPutProfileContentRequest{Lease: proto.Clone(lease).(*contractv1.ProfileContentLease)},
		},
	)
	begun := executeEnvelopeForTest(t, executor, begin).GetExecute().GetPutProfileContent()
	if begun.GetState() != contractv1.PutProfileContentState_PUT_PROFILE_CONTENT_STATE_UPLOADING ||
		begun.GetBytesReceived() != 0 || begun.GetReplayed() {
		t.Fatalf("OP125 begin = %#v", begun)
	}

	first := content[:appservice.MaxProfileContentChunkBytes]
	firstOffset := uint64(0)
	firstHash := contentBytesSHA256ForTest(first)
	appendFirst := putProfileContentEnvelopeForTest(
		base,
		"op125-append-first",
		&contractv1.PutProfileContentRequest_Append{
			Append: &contractv1.AppendPutProfileContentRequest{
				Lease:       proto.Clone(lease).(*contractv1.ProfileContentLease),
				OffsetBytes: &firstOffset,
				Chunk:       first,
				ChunkSha256: &firstHash,
			},
		},
	)
	firstResponse := executeEnvelopeForTest(t, executor, appendFirst).GetExecute().GetPutProfileContent()
	if firstResponse.GetBytesReceived() != uint64(len(first)) || firstResponse.GetReplayed() {
		t.Fatalf("OP125 first append = %#v", firstResponse)
	}
	appendFirst.RequestId = stringPointer("op125-append-first-retry")
	replayed := executeEnvelopeForTest(t, executor, appendFirst).GetExecute().GetPutProfileContent()
	if !replayed.GetReplayed() || replayed.GetBytesReceived() != uint64(len(first)) {
		t.Fatalf("OP125 duplicate append = %#v", replayed)
	}

	query := putProfileContentEnvelopeForTest(
		base,
		"op125-query",
		&contractv1.PutProfileContentRequest_Query{
			Query: &contractv1.QueryPutProfileContentRequest{Lease: proto.Clone(lease).(*contractv1.ProfileContentLease)},
		},
	)
	queried := executeEnvelopeForTest(t, executor, query).GetExecute().GetPutProfileContent()
	if queried.GetBytesReceived() != uint64(len(first)) ||
		queried.GetState() != contractv1.PutProfileContentState_PUT_PROFILE_CONTENT_STATE_UPLOADING {
		t.Fatalf("OP125 query = %#v", queried)
	}

	second := content[len(first):]
	secondOffset := uint64(len(first))
	secondHash := contentBytesSHA256ForTest(second)
	appendSecond := putProfileContentEnvelopeForTest(
		base,
		"op125-append-second",
		&contractv1.PutProfileContentRequest_Append{
			Append: &contractv1.AppendPutProfileContentRequest{
				Lease:       proto.Clone(lease).(*contractv1.ProfileContentLease),
				OffsetBytes: &secondOffset,
				Chunk:       second,
				ChunkSha256: &secondHash,
			},
		},
	)
	if failure := executeEnvelopeForTest(t, executor, appendSecond).GetError(); failure != nil {
		t.Fatalf("OP125 second append error = %#v", failure)
	}
	finalize := putProfileContentEnvelopeForTest(
		base,
		"op125-finalize",
		&contractv1.PutProfileContentRequest_Finalize{
			Finalize: &contractv1.FinalizePutProfileContentRequest{Lease: proto.Clone(lease).(*contractv1.ProfileContentLease)},
		},
	)
	finalized := executeEnvelopeForTest(t, executor, finalize).GetExecute().GetPutProfileContent()
	if finalized.GetState() != contractv1.PutProfileContentState_PUT_PROFILE_CONTENT_STATE_COMPLETE ||
		finalized.GetBytesReceived() != uint64(len(content)) {
		t.Fatalf("OP125 finalize = %#v", finalized)
	}

	mismatchedLease := proto.Clone(lease).(*contractv1.ProfileContentLease)
	mismatchedHash := contentBytesSHA256ForTest([]byte("different"))
	mismatchedLease.Descriptor_.ContentSha256 = &mismatchedHash
	mismatchEnvelope := coreReadEnvelopeForTest(
		base,
		"op125-import-mismatch",
		&contractv1.ExecuteRequest{Operation: &contractv1.ExecuteRequest_ImportProfile{
			ImportProfile: &contractv1.ImportProfileRequest{
				SourceName:        "op125.yaml",
				ContentDescriptor: proto.Clone(lease.GetDescriptor_()).(*contractv1.ProfileContentDescriptor),
			},
		}},
	)
	mismatchEnvelope.ProfileContentLease = mismatchedLease
	if failure := executeEnvelopeForTest(t, executor, mismatchEnvelope).GetError(); failure.GetCode() != contractv1.ErrorCode_ERROR_CODE_CONFLICT {
		t.Fatalf("OP103 descriptor mismatch error = %#v", failure)
	}

	importEnvelope := coreReadEnvelopeForTest(
		base,
		"op125-import",
		&contractv1.ExecuteRequest{Operation: &contractv1.ExecuteRequest_ImportProfile{
			ImportProfile: &contractv1.ImportProfileRequest{
				SourceName:        "op125.yaml",
				ContentDescriptor: proto.Clone(lease.GetDescriptor_()).(*contractv1.ProfileContentDescriptor),
			},
		}},
	)
	importEnvelope.ProfileContentLease = proto.Clone(lease).(*contractv1.ProfileContentLease)
	imported := executeEnvelopeForTest(t, executor, importEnvelope)
	if imported.GetError() != nil || imported.GetExecute().GetImportProfile().GetProfile().GetSourceName() != "op125.yaml" {
		t.Fatalf("OP103 staged import = %#v", imported)
	}

	release := putProfileContentEnvelopeForTest(
		base,
		"op125-release",
		&contractv1.PutProfileContentRequest_Release{
			Release: &contractv1.ReleasePutProfileContentRequest{Lease: proto.Clone(lease).(*contractv1.ProfileContentLease)},
		},
	)
	released := executeEnvelopeForTest(t, executor, release).GetExecute().GetPutProfileContent()
	if released.GetState() != contractv1.PutProfileContentState_PUT_PROFILE_CONTENT_STATE_RELEASED {
		t.Fatalf("OP125 release = %#v", released)
	}
}

func TestSaveProfileLeaseIsOutsideFingerprintAndTerminalReplayNeedsNoLease(t *testing.T) {
	service := appservice.New()
	base := time.Now().UTC().Truncate(time.Millisecond)
	executor := &Executor{Service: service, Now: func() time.Time { return base }}
	content := runtimeExecutorProfile
	firstLease := stageProfileContentForTest(t, executor, base, content, 81_001)
	secondLease := stageProfileContentForTest(t, executor, base, content, 81_002)
	payload := &contractv1.SaveProfileRequest{
		SourceName:        "lease-independent.yaml",
		ContentDescriptor: proto.Clone(firstLease.GetDescriptor_()).(*contractv1.ProfileContentDescriptor),
	}
	request := runtimeMutationEnvelopeForTest(
		t,
		base,
		"lease-independent-first",
		contractv1.Operation_OPERATION_SAVE_PROFILE,
		payload,
		81_003,
	)
	request.ProfileContentLease = proto.Clone(firstLease).(*contractv1.ProfileContentLease)
	first := executeEnvelopeForTest(t, executor, request)
	if first.GetError() != nil ||
		first.GetExecute().GetSaveProfile().GetMutation().GetState() != contractv1.MutationState_MUTATION_STATE_COMMITTED {
		t.Fatalf("first leased save = %#v", first)
	}
	profileID := first.GetExecute().GetSaveProfile().GetProfileId()

	differentLeaseReplay := proto.Clone(request).(*contractv1.RequestEnvelope)
	differentLeaseReplay.RequestId = stringPointer("lease-independent-second")
	differentLeaseReplay.ProfileContentLease = proto.Clone(secondLease).(*contractv1.ProfileContentLease)
	second := executeEnvelopeForTest(t, executor, differentLeaseReplay)
	if second.GetError() != nil || second.GetExecute().GetSaveProfile().GetProfileId() != profileID {
		t.Fatalf("terminal replay with different lease = %#v", second)
	}

	noLeaseReplay := proto.Clone(request).(*contractv1.RequestEnvelope)
	noLeaseReplay.RequestId = stringPointer("lease-independent-no-lease")
	noLeaseReplay.ProfileContentLease = nil
	third := executeEnvelopeForTest(t, executor, noLeaseReplay)
	if third.GetError() != nil || third.GetExecute().GetSaveProfile().GetProfileId() != profileID {
		t.Fatalf("terminal replay without lease = %#v", third)
	}

	newMutationWithoutLease := runtimeMutationEnvelopeForTest(
		t,
		base,
		"lease-required-for-new-save",
		contractv1.Operation_OPERATION_SAVE_PROFILE,
		proto.Clone(payload).(*contractv1.SaveProfileRequest),
		81_004,
	)
	failure := executeEnvelopeForTest(t, executor, newMutationWithoutLease).GetError()
	if failure.GetCode() != contractv1.ErrorCode_ERROR_CODE_FAILED_PRECONDITION ||
		len(failure.GetFieldViolations()) != 1 ||
		failure.GetFieldViolations()[0].GetField() != "profile_content_lease" {
		t.Fatalf("new save without lease error = %#v", failure)
	}
}

func TestSaveProfileUpdateUsesContentHashCAS(t *testing.T) {
	service := appservice.New()
	base := time.Now().UTC().Truncate(time.Millisecond)
	executor := &Executor{Service: service, Now: func() time.Time { return base }}
	create := stagedSaveMutationEnvelopeForTest(
		t,
		executor,
		base,
		"cas-create",
		"cas.yaml",
		runtimeExecutorProfile,
		nil,
		nil,
		82_001,
	)
	created := executeEnvelopeForTest(t, executor, create)
	profileID := created.GetExecute().GetSaveProfile().GetProfileId()
	if created.GetError() != nil || profileID == "" {
		t.Fatalf("CAS create = %#v", created)
	}
	staleHash := contentBytesSHA256ForTest([]byte("stale editor body"))
	update := stagedSaveMutationEnvelopeForTest(
		t,
		executor,
		base,
		"cas-stale-update",
		"cas.yaml",
		runtimeExecutorProfile+"\n# update\n",
		&profileID,
		&staleHash,
		82_002,
	)
	failure := executeEnvelopeForTest(t, executor, update).GetError()
	if failure.GetCode() != contractv1.ErrorCode_ERROR_CODE_CONFLICT {
		t.Fatalf("stale CAS update error = %#v", failure)
	}
	listed := executeEnvelopeForTest(
		t,
		executor,
		coreReadEnvelopeForTest(
			base,
			"cas-list",
			&contractv1.ExecuteRequest{Operation: &contractv1.ExecuteRequest_ListProfiles{
				ListProfiles: &contractv1.ListProfilesRequest{},
			}},
		),
	).GetExecute().GetListProfiles()
	if len(listed.GetProfiles()) != 1 ||
		listed.GetProfiles()[0].GetContentSha256() != canonicalContentSHA256(runtimeExecutorProfile) {
		t.Fatalf("stale CAS changed profile = %#v", listed)
	}
}

func TestPutProfileContentRejectsOversizedChunkAndDescriptor(t *testing.T) {
	service := appservice.New()
	base := time.Now().UTC().Truncate(time.Millisecond)
	executor := &Executor{Service: service, Now: func() time.Time { return base }}
	content := []byte("x")
	lease := profileContentLeaseMessageForTest("op125-limits", content, base)
	if failure := executeEnvelopeForTest(
		t,
		executor,
		putProfileContentEnvelopeForTest(
			base,
			"op125-limit-begin",
			&contractv1.PutProfileContentRequest_Begin{
				Begin: &contractv1.BeginPutProfileContentRequest{Lease: proto.Clone(lease).(*contractv1.ProfileContentLease)},
			},
		),
	).GetError(); failure != nil {
		t.Fatalf("limit begin error = %#v", failure)
	}
	chunk := bytes.Repeat([]byte{'x'}, appservice.MaxProfileContentChunkBytes+1)
	chunkHash := contentBytesSHA256ForTest(chunk)
	offset := uint64(0)
	oversizedChunk := putProfileContentEnvelopeForTest(
		base,
		"op125-limit-chunk",
		&contractv1.PutProfileContentRequest_Append{
			Append: &contractv1.AppendPutProfileContentRequest{
				Lease:       proto.Clone(lease).(*contractv1.ProfileContentLease),
				OffsetBytes: &offset,
				Chunk:       chunk,
				ChunkSha256: &chunkHash,
			},
		},
	)
	if failure := executeEnvelopeForTest(t, executor, oversizedChunk).GetError(); failure.GetCode() != contractv1.ErrorCode_ERROR_CODE_INVALID_ARGUMENT {
		t.Fatalf("oversized OP125 chunk error = %#v", failure)
	}

	tooLarge := proto.Clone(lease).(*contractv1.ProfileContentLease)
	size := uint64(appservice.MaxProfileTransferBytes + 1)
	tooLarge.Descriptor_.ContentSizeBytes = &size
	oversizedDescriptor := putProfileContentEnvelopeForTest(
		base,
		"op125-limit-descriptor",
		&contractv1.PutProfileContentRequest_Begin{
			Begin: &contractv1.BeginPutProfileContentRequest{Lease: tooLarge},
		},
	)
	if failure := executeEnvelopeForTest(t, executor, oversizedDescriptor).GetError(); failure.GetCode() != contractv1.ErrorCode_ERROR_CODE_INVALID_ARGUMENT {
		t.Fatalf("oversized descriptor error = %#v", failure)
	}
}

func putProfileContentEnvelopeForTest(
	base time.Time,
	requestID string,
	action any,
) *contractv1.RequestEnvelope {
	request := &contractv1.PutProfileContentRequest{}
	switch typed := action.(type) {
	case *contractv1.PutProfileContentRequest_Begin:
		request.Action = typed
	case *contractv1.PutProfileContentRequest_Append:
		request.Action = typed
	case *contractv1.PutProfileContentRequest_Query:
		request.Action = typed
	case *contractv1.PutProfileContentRequest_Finalize:
		request.Action = typed
	case *contractv1.PutProfileContentRequest_Release:
		request.Action = typed
	default:
		panic("unsupported OP125 test action")
	}
	return coreReadEnvelopeForTest(
		base,
		requestID,
		&contractv1.ExecuteRequest{
			Operation: &contractv1.ExecuteRequest_PutProfileContent{PutProfileContent: request},
		},
	)
}

func profileContentLeaseMessageForTest(
	token string,
	content []byte,
	base time.Time,
) *contractv1.ProfileContentLease {
	size := uint64(len(content))
	hash := contentBytesSHA256ForTest(content)
	created := base.UnixMilli()
	expires := base.Add(20 * time.Minute).UnixMilli()
	return &contractv1.ProfileContentLease{
		OpaqueToken: &token,
		Descriptor_: &contractv1.ProfileContentDescriptor{
			ContentSizeBytes: &size,
			ContentSha256:    &hash,
		},
		CreatedUnixMs: &created,
		ExpiresUnixMs: &expires,
	}
}

func contentBytesSHA256ForTest(content []byte) string {
	digest := sha256.Sum256(content)
	return "sha256:" + hex.EncodeToString(digest[:])
}
