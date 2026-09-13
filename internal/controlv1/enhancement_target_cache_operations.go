package controlv1

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/seanbao/netpilot/internal/appservice"
	pb "github.com/seanbao/netpilot/internal/contract/gen/netpilot/v1"
	"google.golang.org/protobuf/proto"
)

func validateEnhancementTargetCacheClear(q *pb.ClearRuntimeEnhancementTargetCacheRequest) error {
	const field = "clear_runtime_enhancement_target_cache"
	if q == nil || !enhancementGrantProfileReference(q.ProfileId) || !contentSHA256Pattern.MatchString(q.ExpectedCacheRevision) {
		return invalidRuntimeHostArgument("profile and exact cache revision are required", field)
	}
	switch scope := q.Scope.(type) {
	case *pb.ClearRuntimeEnhancementTargetCacheRequest_All:
		if scope.All != nil {
			return nil
		}
	case *pb.ClearRuntimeEnhancementTargetCacheRequest_Target:
		if _, err := modelRuntimeTargetIdentity(scope.Target); err == nil {
			return nil
		}
	}
	return invalidRuntimeHostArgument("one explicit all or exact target scope is required", field+".scope")
}

func validateEnhancementTargetCacheRestore(q *pb.RestoreRuntimeEnhancementTargetCacheRequest) error {
	if q == nil || !enhancementGrantProfileReference(q.ProfileId) || !contentSHA256Pattern.MatchString(q.ExpectedCacheRevision) || !contentSHA256Pattern.MatchString(q.SnapshotId) {
		return invalidRuntimeHostArgument("profile, current cache revision and recorded snapshot are required", "restore_runtime_enhancement_target_cache")
	}
	return nil
}

func (e *Executor) executeReadRuntimeEnhancementTargetCache(ctx context.Context, q *pb.ReadRuntimeEnhancementTargetCacheRequest, now time.Time) (*pb.ExecuteResponse, error) {
	const field = "read_runtime_enhancement_target_cache"
	if q == nil {
		return nil, invalidRuntimeHostArgument("one first-page or cursor selector is required", field)
	}
	req := appservice.RuntimeEnhancementTargetCachePageRequest{}
	switch selector := q.Selector.(type) {
	case *pb.ReadRuntimeEnhancementTargetCacheRequest_First:
		first := selector.First
		if first == nil || !enhancementGrantProfileReference(first.ProfileId) {
			return nil, invalidRuntimeHostArgument("profile and bounded first page are required", field+".first")
		}
		address, err := modelRuntimeTargetAddressFilter(first.Address)
		if err != nil || address != nil && first.Target != nil {
			return nil, invalidRuntimeHostArgument("address filter is invalid or combined with a target", field+".first.address")
		}
		req.First = &appservice.RuntimeEnhancementTargetCachePageFirst{ProfileID: first.ProfileId, PageSize: first.PageSize, Address: address}
		if first.Target != nil {
			target, err := modelRuntimeTargetIdentity(first.Target)
			if err != nil {
				return nil, invalidRuntimeHostArgument("target identity is invalid", field+".first.target")
			}
			req.First.Target = &target
		}
		if first.MinimumStateVersion != nil {
			version, err := modelStateVersion(first.MinimumStateVersion)
			if err != nil {
				return nil, invalidRuntimeHostArgument("minimum state version is invalid", field+".first.minimum_state_version")
			}
			req.First.MinimumStateVersion = &version
		}
	case *pb.ReadRuntimeEnhancementTargetCacheRequest_PageToken:
		req.PageToken = selector.PageToken
	default:
		return nil, invalidRuntimeHostArgument("one first-page or cursor selector is required", field+".selector")
	}
	page, err := e.Service.ListRuntimeEnhancementTargetCachePage(ctx, req, now)
	if err != nil {
		switch {
		case errors.Is(err, appservice.ErrRuntimeEnhancementTargetCachePageRequest):
			return nil, invalidRuntimeHostArgument("scoped cache selector or page size is invalid", field)
		case errors.Is(err, appservice.ErrRuntimeEnhancementTargetCachePageToken):
			return nil, executionError{code: pb.ErrorCode_ERROR_CODE_FAILED_PRECONDITION, message: "scoped cache snapshot cursor is invalid or expired", field: field + ".page_token"}
		case errors.Is(err, appservice.ErrRuntimeEnhancementTargetCachePageCapacity):
			return nil, executionError{code: pb.ErrorCode_ERROR_CODE_UNAVAILABLE, message: "scoped cache snapshot capacity is exhausted", retryable: true, field: field}
		case errors.Is(err, appservice.ErrRuntimeEnhancementTargetCachePageMinimumVersion):
			return nil, executionError{code: pb.ErrorCode_ERROR_CODE_CONFLICT, message: "scoped cache snapshot does not cover the required state", retryable: true, field: field + ".first.minimum_state_version"}
		}
		return nil, runtimeTargetExecutionError(err, field)
	}
	read := page.Read
	readRevision, err := enhancementTargetCacheSnapshotRevision(page, read)
	if err != nil {
		return nil, err
	}
	version, err := stateVersionMessage(read.SourceStateVersion)
	if err != nil {
		return nil, err
	}
	out := &pb.ReadRuntimeEnhancementTargetCacheResponse{ProfileId: page.ProfileID, SourceStateVersion: version, CacheRevision: read.CacheRevision,
		TotalEntries: page.TotalRetainedEntries, Offset: page.Offset, NextOffset: page.Offset + uint32(len(read.Entries)),
		SavedSnapshotId: read.SavedSnapshotID, RestoreValidUntilUnixMs: read.RestoreValidUntilUnixMS, ReadRevision: readRevision,
		SnapshotId: page.SnapshotID, SnapshotUnixMs: page.SnapshotUnixMS, NextPageToken: page.NextPageToken, Complete: page.Complete,
		SelectedAddress: runtimeTargetAddressFilterMessage(page.SelectedAddress)}
	if page.SelectedTarget != nil {
		out.SelectedTarget = runtimeTargetIdentityMessage(*page.SelectedTarget)
	}
	for _, target := range read.SavedTargets {
		out.SavedTargets = append(out.SavedTargets, runtimeTargetIdentityMessage(target))
	}
	for _, entry := range read.Entries {
		out.Entries = append(out.Entries, enhancementTargetCacheEntryMessage(entry))
	}
	if proto.Size(out) > 60*1024 {
		return nil, executionError{code: pb.ErrorCode_ERROR_CODE_UNAVAILABLE, message: "cache page exceeds the response bound; request a smaller page", field: field}
	}
	return &pb.ExecuteResponse{Result: &pb.ExecuteResponse_ReadRuntimeEnhancementTargetCache{ReadRuntimeEnhancementTargetCache: out}}, nil
}

func enhancementTargetCacheSnapshotRevision(q *appservice.RuntimeEnhancementTargetCachePageResult, read appservice.RuntimeEnhancementTargetCacheReadResult) (string, error) {
	// Opaque snapshot identity binds the immutable whole read. A page slice
	// or a current clock/read must never change a continuation's revision.
	version, err := stateVersionMessage(read.SourceStateVersion)
	if err != nil {
		return "", err
	}
	visible := &pb.ReadRuntimeEnhancementTargetCacheResponse{ProfileId: q.ProfileID, SourceStateVersion: version, CacheRevision: read.CacheRevision,
		TotalEntries: q.TotalRetainedEntries, SnapshotId: q.SnapshotID, SnapshotUnixMs: q.SnapshotUnixMS,
		SavedSnapshotId: read.SavedSnapshotID, RestoreValidUntilUnixMs: read.RestoreValidUntilUnixMS,
		SelectedAddress: runtimeTargetAddressFilterMessage(q.SelectedAddress)}
	for _, target := range read.SavedTargets {
		visible.SavedTargets = append(visible.SavedTargets, runtimeTargetIdentityMessage(target))
	}
	// Do not hash the reducer's evaluation timestamp or invisible raw facts:
	// reducing an unchanged summary at a later millisecond is still the same
	// read. Hash precisely what can affect pagination or the displayed scope.
	encoded, err := json.Marshal(struct {
		Target *pb.RuntimeTargetIdentity
		Read   *pb.ReadRuntimeEnhancementTargetCacheResponse
	}{func() *pb.RuntimeTargetIdentity {
		if q.SelectedTarget == nil {
			return nil
		}
		return runtimeTargetIdentityMessage(*q.SelectedTarget)
	}(), visible})
	if err != nil {
		return "", err
	}
	return fmt.Sprintf("sha256:%x", sha256.Sum256(append([]byte("netpilot/enhancement-cache-read/v1\x00"), encoded...))), nil
}

// Content projection fingerprint remains useful for comparing independent
// first reads; it is not an old offset-page selector or execution capability.
func enhancementTargetCacheReadRevision(q *pb.RuntimeEnhancementTargetCachePageFirst, read appservice.RuntimeEnhancementTargetCacheReadResult) (string, error) {
	version, err := stateVersionMessage(read.SourceStateVersion)
	if err != nil {
		return "", err
	}
	visible := &pb.ReadRuntimeEnhancementTargetCacheResponse{ProfileId: q.ProfileId, SourceStateVersion: version, CacheRevision: read.CacheRevision,
		TotalEntries: uint32(len(read.Entries)), SavedSnapshotId: read.SavedSnapshotID, RestoreValidUntilUnixMs: read.RestoreValidUntilUnixMS,
		SelectedAddress: q.Address}
	for _, entry := range read.Entries {
		item := enhancementTargetCacheEntryMessage(entry)
		stripEnhancementTransferReadTimestamps(item)
		visible.Entries = append(visible.Entries, item)
	}
	for _, target := range read.SavedTargets {
		visible.SavedTargets = append(visible.SavedTargets, runtimeTargetIdentityMessage(target))
	}
	encoded, err := json.Marshal(struct {
		Target *pb.RuntimeTargetIdentity
		Read   *pb.ReadRuntimeEnhancementTargetCacheResponse
	}{q.Target, visible})
	if err != nil {
		return "", err
	}
	return fmt.Sprintf("sha256:%x", sha256.Sum256(append([]byte("netpilot/enhancement-cache-content/v1\x00"), encoded...))), nil
}

func enhancementTargetCacheEntryMessage(entry appservice.RuntimeEnhancementTargetCacheEntry) *pb.RuntimeEnhancementTargetCacheEntry {
	item := &pb.RuntimeEnhancementTargetCacheEntry{Id: entry.ID, RecordId: entry.RecordID, Target: runtimeTargetIdentityMessage(entry.Target),
		ObservedAtUnixMs: entry.ObservedAtUnixMS, ValidUntilUnixMs: entry.ValidUntilUnixMS,
		Source: enhancementTargetCacheSourceMessage(entry.Source), Transfer: enhancementTargetTransferMessage(entry.Transfer),
		DatagramAttemptLimit: entry.DatagramAttemptLimit, DatagramAttemptsTruncated: entry.DatagramAttemptsTruncated}
	if r := entry.LastTLSHelloRace; r != nil {
		item.LastTlsHelloRace = &pb.RuntimeEnhancementTLSHelloRace{PrimaryCandidateIdentity: r.PrimaryCandidateIdentity, SecondaryCandidateIdentity: r.SecondaryCandidateIdentity, WinnerCandidateIdentity: r.WinnerCandidateIdentity, WinnerAttemptId: r.WinnerAttemptID, ClientHelloToServerHelloUs: r.ClientHelloToServerHelloUS, ObservedAtUnixMs: r.ObservedAtUnixMS}
	}
	for _, fact := range entry.DatagramAttempts {
		stage := fact.Stage
		if stage == "" {
			stage = "matched_bidirectional"
		}
		item.DatagramAttempts = append(item.DatagramAttempts, &pb.RuntimeEnhancementDatagramAttempt{
			IdentityKind: "scoped_branch", AttemptId: fact.AttemptID, CandidateIdentity: fact.CandidateIdentity,
			Stage: stage, PeerIp: fact.PeerIP, PeerPort: uint32(fact.PeerPort),
			SentBytes: fact.SentBytes, ReceivedBytes: fact.ReceivedBytes, StartedAtUnixMs: fact.StartedAtUnixMS,
			ObservedAtUnixMs: fact.ObservedAtUnixMS, ValidUntilUnixMs: fact.ValidUntilUnixMS,
			AdapterChain: append([]string(nil), fact.AdapterChain...), FirstReplyElapsedMs: fact.FirstReplyElapsedMS, QuicInitialState: fact.QUICInitialState,
			QuicInitialFallbackUsed: fact.QUICInitialFallbackUsed, QuicInitialAttemptCount: fact.QUICInitialAttemptCount,
		})
	}
	for _, record := range entry.Evidence.Records {
		s := record.Summary
		var candidateIdentity string
		for _, candidate := range entry.PathCandidates {
			if candidate.Path == record.Key.Path {
				candidateIdentity = candidate.CandidateIdentity
				break
			}
		}
		item.Paths = append(item.Paths, &pb.RuntimeEnhancementTargetCachePathSummary{
			Path: &pb.RuntimeTargetPath{Type: string(record.Key.Path.Type), Name: record.Key.Path.Name, GraphGeneration: record.Key.Path.GraphGeneration}, Level: string(record.Key.Level), RetainedEventCount: uint32(len(record.Events)),
			IdentityKind: "scoped_branch", CandidateIdentity: candidateIdentity,
			Summary: &pb.RuntimeTargetLayerSummary{State: string(s.State), SuccessCount: uint32(s.SuccessCount), FailureCount: uint32(s.FailureCount), UnknownCount: uint32(s.UnknownCount), CancelledCount: uint32(s.CancelledCount), ConsecutiveFailures: uint32(s.ConsecutiveFailures), ConfidenceBps: uint32(s.ConfidenceBPS), LatencyP50Ms: s.LatencyP50MS, LastObservedUnixMs: s.LastObservedUnixMS, CooldownUntilUnixMs: s.CooldownUntilUnixMS, ValidUntilUnixMs: s.ValidUntilUnixMS},
		})
	}
	for _, p := range entry.SetupPriors {
		item.SetupPriors = append(item.SetupPriors, &pb.RuntimeEnhancementProxySetupPrior{IdentityKind: p.IdentityKind, CandidateIdentity: p.CandidateIdentity,
			Protocol: p.Protocol, RequestedAddress: p.RequestedAddress, SampleCount: p.SampleCount, WaitingP50Ms: p.WaitingP50MS,
			FirstObservedUnixMs: p.FirstObservedUnixMS, LastObservedUnixMs: p.LastObservedUnixMS, ValidUntilUnixMs: p.ValidUntilUnixMS, State: p.State,
			SourceCurrent: p.SourceCurrent, PermissionCurrent: p.PermissionCurrent, EligibleForRank: p.EligibleForRank})
	}
	for _, p := range entry.ResponseStartPriors {
		item.ResponseStartPriors = append(item.ResponseStartPriors, &pb.RuntimeEnhancementResponseStartPrior{IdentityKind: p.IdentityKind, CandidateIdentity: p.CandidateIdentity,
			MeasurementKind: p.MeasurementKind, SampleCount: p.SampleCount, WaitingP50Ms: p.WaitingP50MS, FirstObservedUnixMs: p.FirstObservedUnixMS,
			LastObservedUnixMs: p.LastObservedUnixMS, ValidUntilUnixMs: p.ValidUntilUnixMS, State: p.State, SourceCurrent: p.SourceCurrent, PermissionCurrent: p.PermissionCurrent, EligibleForRank: p.EligibleForRank})
	}
	return item
}

func enhancementTargetCacheMutationMessage(raw json.RawMessage) (*pb.RuntimeEnhancementTargetCacheMutationResult, error) {
	r, err := appservice.DecodeRuntimeEnhancementTargetCacheMutationResult(raw)
	if err != nil {
		return nil, fmt.Errorf("decode scoped cache receipt: %w", err)
	}
	return &pb.RuntimeEnhancementTargetCacheMutationResult{ProfileId: r.ProfileID, SnapshotId: r.SnapshotID, AffectedTargets: r.AffectedTargets}, nil
}

func enhancementTargetCacheMutationResponse(ref *pb.MutationRef, outcome *appservice.CoreMutationOutcome, profileID string) (*pb.ExecuteResponse, error) {
	r, err := enhancementTargetCacheMutationMessage(outcome.Result)
	if err != nil || r.ProfileId != profileID {
		return nil, fmt.Errorf("Core scoped cache receipt is missing or mismatched: %v", err)
	}
	receipt, err := mutationReceipt(ref, outcome)
	if err != nil {
		return nil, err
	}
	out := &pb.RuntimeEnhancementTargetCacheMutationResponse{Mutation: receipt, Result: r}
	if ref.Operation == pb.Operation_OPERATION_CLEAR_RUNTIME_ENHANCEMENT_TARGET_CACHE {
		return &pb.ExecuteResponse{Result: &pb.ExecuteResponse_ClearRuntimeEnhancementTargetCache{ClearRuntimeEnhancementTargetCache: out}}, nil
	}
	return &pb.ExecuteResponse{Result: &pb.ExecuteResponse_RestoreRuntimeEnhancementTargetCache{RestoreRuntimeEnhancementTargetCache: out}}, nil
}
