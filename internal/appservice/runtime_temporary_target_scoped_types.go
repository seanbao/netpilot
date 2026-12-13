package appservice

import (
	"context"

	"github.com/seanbao/netpilot/internal/model"
	"github.com/seanbao/netpilot/internal/routing"
)

// References only. None of these fields asserts a rule match, DNS fact, native
// adapter or permission. The confirmed grant and actual occurrence must both
// be recovered through their current process-local custody.
type RuntimeTemporaryTargetScopedContextReference struct {
	ExpectedStateVersion  model.StateVersion
	CatalogIdentitySHA256 string
	ObservationReference  string
	Target                routing.TargetIdentity
	GrantRecordID         string
	GrantRecordRevision   uint64
	GrantRecordSHA256     string
	GrantSlotRevision     string
}

// Display metadata of one actually prepared native branch. CandidateReference
// is not a node name or adapter lookup key. Chain contains actual retained edge
// identities and monotonic generations; JSON cannot reconstruct those actors.
type RuntimeTemporaryTargetScopedCandidate struct {
	CandidateReference  string
	Direction           string
	RootName            string
	RootRuntimeIdentity string
	LeafName            string
	NativeChain         RuntimeEnhancementTargetNativeChainMetadata
}

// A trusted native settled source, not a caller's diagnostic event. Actual
// destination and fake-pool classification are retained from the original
// business attempt. Merely supplying public IP strings proves nothing.
type RuntimeTemporaryTargetScopedObservation struct {
	AttemptReference                     string
	StartedAtUnixMS, SettledAtUnixMS     int64
	DialOutcome                          string
	OriginalDestinationIP, DestinationIP string
	DestinationIsFakeIP                  bool
}

type RuntimeTemporaryTargetScopedPrepareRequest struct {
	ObservationReference string
	Target               routing.TargetIdentity
	Grant                *RuntimeEnhancementExecutionLease
	// Set only when preparing execution for a committed preference. The
	// producer still derives and checks both exact branches from live actors.
	CommittedCandidateReference string
}

// Detached source facts, never a capability. A trusted witness retains the
// actual first-match occurrence, branch actors and native publication. A read
// must not manufacture these facts by rematching caller-supplied metadata.
type RuntimeTemporaryTargetScopedPreparedFacts struct {
	SchemaVersion                                         uint32
	CaptureReference                                      string
	ObservationReference                                  string
	Target                                                routing.TargetDescriptor
	Rule                                                  RuntimeCatalogNativeRule
	Publication                                           RuntimeCatalogPublication
	CatalogCaptureID, EnhancementCaptureID                string
	NetworkContextID, DNSContextID                        string
	IssuedAtUnixMS, ValidUntilUnixMS                      int64
	OriginalObservedAtUnixMS, ObservationValidUntilUnixMS int64
	Candidates                                            []RuntimeTemporaryTargetScopedCandidate
	Observation                                           RuntimeTemporaryTargetScopedObservation
	OriginalCandidateReference                            string
	OriginalDirection                                     string
}

// NativeCurrent is bounded and native-only: no Core callback, DNS, probe,
// process lookup, choice refresh, platform call or business dial. Prepare runs
// outside the Core lock. Only the trusted composition can return such a private
// witness; the detached Facts alone can never authorize preview or execution.
type RuntimeTemporaryTargetScopedPreparedWitness interface {
	NativeCurrent() bool
	Grant() *RuntimeEnhancementExecutionLease
	Facts() RuntimeTemporaryTargetScopedPreparedFacts
}

type RuntimeTemporaryTargetScopedPrepareReader interface {
	PrepareRuntimeTemporaryTargetScoped(context.Context, RuntimeTemporaryTargetScopedPrepareRequest) (RuntimeTemporaryTargetScopedPreparedWitness, error)
}

// Only an actual completed comparison in the trusted reader's private ledger
// can back a new preparation. These references are consistency constraints;
// neither detached proof facts nor a caller's old observation can mint actors.
type RuntimeTemporaryTargetScopedComparisonPrepareRequest struct {
	ComparisonReference, SelectedCandidateReference, ObservationReference string
	Target                                                                routing.TargetIdentity
	Grant                                                                 *RuntimeEnhancementExecutionLease
}

type RuntimeTemporaryTargetScopedComparisonPrepareReader interface {
	PrepareRuntimeTemporaryTargetScopedComparison(context.Context, RuntimeTemporaryTargetScopedComparisonPrepareRequest) (RuntimeTemporaryTargetScopedPreparedWitness, error)
}

type RuntimeTemporaryTargetScopedRecordPrepareRequest struct {
	Record *RuntimeTemporaryTargetScopedRecordAuthority
	Grant  *RuntimeEnhancementExecutionLease
}

type RuntimeTemporaryTargetScopedRecordPrepareReader interface {
	PrepareRuntimeTemporaryTargetScopedRecord(context.Context, RuntimeTemporaryTargetScopedRecordPrepareRequest) (RuntimeTemporaryTargetScopedPreparedWitness, error)
}

type RuntimeTemporaryTargetScopedContext struct {
	Grant             RuntimeEnhancementBinding
	Source            RuntimeTemporaryTargetScopedPreparedFacts
	Candidates        []RuntimeTemporaryTargetScopedCandidate
	SelectedCandidate *RuntimeTemporaryTargetScopedCandidate
	VerifiedAddresses []routing.TemporaryTargetVerifiedAddress
}

// This durable record is inert desired metadata. It contains no graph/policy,
// old learning epochs, execution lease or private native handle. Its directive
// expiry is independent of the preparation capture's original <=30s deadline.
type RuntimeTemporaryTargetScopedRecord struct {
	SchemaVersion   uint32                              `json:"schema_version"`
	RecordID        string                              `json:"record_id"`
	Revision        uint64                              `json:"revision"`
	IdentitySHA256  string                              `json:"identity_sha256"`
	ProfileID       string                              `json:"profile_id"`
	CreatedAtUnixMS int64                               `json:"created_at_unix_ms"`
	ExpiresAtUnixMS int64                               `json:"expires_at_unix_ms"`
	Source          RuntimeTemporaryTargetScopedContext `json:"source"`
}

type runtimeTemporaryTargetScopedPreviewLease struct {
	Witness         RuntimeTemporaryTargetScopedPreparedWitness
	Grant           *RuntimeEnhancementExecutionLease
	Request         RuntimeTemporaryTargetRouteContextRequest
	Comparison      RuntimeTemporaryTargetScopedComparisonWitness
	ComparisonFacts *RuntimeTemporaryTargetScopedComparisonFacts
}
