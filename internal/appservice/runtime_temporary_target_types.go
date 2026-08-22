package appservice

import (
	"context"
	"errors"

	"github.com/seanbao/netpilot/internal/dnsevidence"
	"github.com/seanbao/netpilot/internal/model"
	"github.com/seanbao/netpilot/internal/routing"
)

var (
	ErrRuntimeTemporaryTargetRouteSource      = errors.New("temporary target route: current native authority is unavailable or changed")
	ErrRuntimeTemporaryTargetRouteObservation = errors.New("temporary target route: retained observation does not identify a current rule and target")
)

// A reference selects already admitted Core evidence. It supplies no rule,
// original path, address, native publication or network authority.
type RuntimeTemporaryTargetRouteObservationRef struct {
	ScopeIdentitySHA256 string
	ScopeEpoch          uint64
	Target              routing.TargetIdentity
	TargetEpoch         uint64
	AttemptID           string
	Stage               string
}

type RuntimeTemporaryTargetRouteContextRequest struct {
	ProfileID                     string
	ExpectedConfigurationRevision string
	Observation                   RuntimeTemporaryTargetRouteObservationRef
	Scoped                        *RuntimeTemporaryTargetScopedContextReference
}

// These are actual native publications, not fields copied from a UI request.
// DNS identifiers have their own namespace; their physical generations are
// joined to the exact Core-issued, currently installed routing snapshot.
type RuntimeTemporaryTargetRouteNativeAuthority struct {
	Publication               RuntimeCatalogPublication
	SnapshotIdentitySHA256    string
	SnapshotGeneration        uint64
	DNSRuntimeToken           string
	SystemDNSPublicationToken string
	DNSCapture                dnsevidence.Capture
}

// Implementations are installed by the in-process composition root. Read must
// inspect the actual installed snapshot and current native owner/catalog/DNS
// publication. Validate must reread or CAS those actual publications, including
// their private runtime/capture tokens; comparing caller-supplied labels is not
// validation. Neither method may perform DNS, probing or a business dial.
type RuntimeTemporaryTargetRouteAuthorityReader interface {
	ReadRuntimeTemporaryTargetRouteAuthority(context.Context) (RuntimeTemporaryTargetRouteNativeAuthority, error)
	ValidateRuntimeTemporaryTargetRouteAuthority(context.Context, RuntimeTemporaryTargetRouteNativeAuthority) error
	// The current native fake-IP pool may use publicly shaped addresses. This
	// validates the actual destination against that pool under the same source
	// fence; it must neither resolve a name nor refresh the historical mapping.
	ValidateRuntimeTemporaryTargetRouteDestination(context.Context, RuntimeTemporaryTargetRouteNativeAuthority, string) error
}

// The caller supplies only a content reference. This trusted reader must look
// up the completed job in the existing native ledger and CAS the actual source;
// it must not decode a caller's asserted verification result or start a probe.
type RuntimeTargetComparisonReader interface {
	ReadRuntimeTargetComparison(context.Context, RuntimeTemporaryTargetRouteNativeAuthority, string) (routing.FixedAddressComparison, error)
}

// A separate read/CAS observes what is installed. Desired records and retained
// use events never substitute for this current native publication.
type RuntimeTemporaryTargetExecutionPublication struct {
	Authority        RuntimeTemporaryTargetRouteNativeAuthority
	Collection       routing.TemporaryTargetRouteCollection
	LiveRecordIDs    []string
	ObservedAtUnixMS int64
}

type RuntimeTemporaryTargetExecutionReader interface {
	ReadRuntimeTemporaryTargetExecution(context.Context) (RuntimeTemporaryTargetExecutionPublication, error)
	ValidateRuntimeTemporaryTargetExecution(context.Context, RuntimeTemporaryTargetExecutionPublication) error
}

type RuntimeTemporaryTargetExecutionStatus struct {
	InstallationReference string
	State                 string
	ReasonCode            string
	ObservedAtUnixMS      int64
	SnapshotSHA256        string
	SnapshotGeneration    uint64
	CollectionEpoch       uint64
	CollectionSHA256      string
	RecordID              string
	RecordRevision        uint64
	RecordSHA256          string
	ExecutionSHA256       string
	OwnerEpoch            string
}

// ContextResult is preparation only: no slot revision, durable record, preview
// lease or execution authorization is created. AllowedCandidates describes
// permission, not current reachability or a successful native group unwrap.
type RuntimeTemporaryTargetRouteContextResult struct {
	Scoped                 *RuntimeTemporaryTargetScopedContext
	SourceStateVersion     model.StateVersion
	ConfigurationRevision  string
	Context                routing.TemporaryTargetRouteContext
	Rule                   routing.TemporaryTargetRuleBinding
	MatchScope             routing.TemporaryTargetMatchScope
	Authority              routing.TemporaryTargetRouteAuthority
	AllowedCandidates      []routing.BoundPathRef
	Observation            RuntimeTemporaryTargetRouteObservationRef
	NativeAuthority        RuntimeTemporaryTargetRouteNativeAuthority
	ResolvedAtUnixMS       int64
	SourceValidUntilUnixMS int64
}
