package appservice

import (
	"context"
	"github.com/seanbao/netpilot/internal/model"
	"github.com/seanbao/netpilot/internal/routing"
	"github.com/seanbao/netpilot/internal/rulerepair"
)

type RuntimePersistentRepairScopedPermissionIntent struct {
	WithinOriginalGroup    *bool
	AllowSelectedOtherRoot *bool
	DirectToProxy          *bool
	ProxyToDirect          *bool
}

// Only trusted in-process composition receives these private witnesses. Public
// transports carry references; they cannot manufacture a recipe or actor.
type RuntimePersistentRepairScopedSourceRequest struct {
	Preparation                RuntimeTemporaryTargetScopedPreparedWitness
	Comparison                 RuntimeTemporaryTargetScopedComparisonWitness
	SelectedCandidateReference string
}
type RuntimePersistentRepairScopedSourceWitness interface {
	NativeCurrent() bool
	Preparation() RuntimeTemporaryTargetScopedPreparedWitness
	Comparison() RuntimeTemporaryTargetScopedComparisonWitness
	Facts() rulerepair.ScopedPersistentRepairSourceFacts
}
type RuntimePersistentRepairScopedSourceReader interface {
	ReadRuntimePersistentRepairScopedSource(context.Context, RuntimePersistentRepairScopedSourceRequest) (RuntimePersistentRepairScopedSourceWitness, error)
}

// Rebinding starts from a separately confirmed persistent record. It neither
// resumes the old diagnostic actors nor turns old temporary grants permanent.
type RuntimePersistentRepairScopedBindingRequest struct {
	Record                *rulerepair.ScopedPersistentRepairRecord
	ProfileID             string
	ConfigurationRevision string
	CatalogCaptureID      string
	Publication           RuntimeCatalogPublication
}
type RuntimePersistentRepairScopedBindingFacts struct {
	ProfileID, ConfigurationRevision, SourceBindingSHA256, RecipeIdentitySHA256 string
	Rule                                                                        rulerepair.ScopedPersistentRuleAnchor
	Publication                                                                 RuntimeCatalogPublication
	NetworkContextID, DNSContextID                                              string
	IssuedAtUnixMS, ValidUntilUnixMS                                            int64
	ScopeSnapshot                                                               rulerepair.SnapshotInput
}
type RuntimePersistentRepairScopedBindingWitness interface {
	NativeCurrent() bool
	Facts() RuntimePersistentRepairScopedBindingFacts
}
type RuntimePersistentRepairScopedBindingReader interface {
	PrepareRuntimePersistentRepairScopedBinding(context.Context, RuntimePersistentRepairScopedBindingRequest) (RuntimePersistentRepairScopedBindingWitness, error)
}

type RuntimePersistentRepairScopedExecutionRequest struct {
	ProfileID, RecordID, ExpectedRecordSHA256, ExpectedCollectionRevision, ExpectedConfigurationRevision, CatalogIdentitySHA256 string
	ExpectedRecordRevision                                                                                                      uint64
	ExpectedStateVersion                                                                                                        model.StateVersion
}
type RuntimePersistentRepairScopedExecutionCollectionRequest struct {
	ProfileID, ExpectedConfigurationRevision, CatalogIdentitySHA256, ExpectedCollectionRevision string
	ExpectedStateVersion                                                                        model.StateVersion
	PreparedLeases                                                                              []*RuntimePersistentRepairScopedExecutionLease
}
type RuntimePersistentRepairScopedExecutionCollectionBinding struct {
	ProfileID, ConfigurationRevision, CatalogIdentitySHA256, CollectionRevision string
	Epoch                                                                       uint64
	Publication                                                                 RuntimeCatalogPublication
	RecordIDs                                                                   []string
	IssuedAtUnixMS, ValidUntilUnixMS                                            int64
}

type RuntimePersistentRepairScopedInstallationFacts struct {
	ProfileID, CollectionRevision, CatalogIdentitySHA256 string
	Epoch                                                uint64
	Publication                                          RuntimeCatalogPublication
	RecordIDs                                            []string
	ObservedAtUnixMS, ValidUntilUnixMS                   int64
}
type RuntimePersistentRepairScopedInstallationWitness interface {
	NativeCurrent() bool
	Facts() RuntimePersistentRepairScopedInstallationFacts
	Installed() []*RuntimePersistentRepairScopedExecutionLease
}
type RuntimePersistentRepairScopedExecutionReader interface {
	ReadRuntimePersistentRepairScopedExecution(context.Context, string) (RuntimePersistentRepairScopedInstallationWitness, error)
}

type RuntimePersistentRepairScopedUseFacts struct {
	AttemptReference                                    string
	RecordID                                            string
	RecordRevision, ActivationRevision, CollectionEpoch uint64
	RecordSHA256                                        string
	Publication                                         RuntimeCatalogPublication
	Rule                                                rulerepair.ScopedPersistentRuleAnchor
	Target                                              routing.TargetIdentity
	DestinationIP                                       string
	DestinationIsFakeIP                                 bool
	AdapterChain                                        []string
	StartedAtUnixMS, EndedAtUnixMS                      int64
	UploadBytes, DownloadBytes                          uint64
	Outcome                                             string
}
type RuntimePersistentRepairScopedUseWitness interface {
	NativeCurrent() bool
	Execution() *RuntimePersistentRepairScopedExecutionLease
	Facts() RuntimePersistentRepairScopedUseFacts
}

// An actual allocated flow may outlive the bounded control-lane issuance book.
// Its native producer retains the original opaque cohort, not a reconstructed
// publication. This facet supplies historical membership only, never Current.
type RuntimePersistentRepairScopedUseCollectionWitness interface {
	ScopedUseCollection() *RuntimePersistentRepairScopedExecutionCollection
}
type RuntimePersistentRepairScopedUseReportResult struct {
	AcceptedCount, DuplicateCount uint32
	AcceptedAttemptReferences     []string
}
