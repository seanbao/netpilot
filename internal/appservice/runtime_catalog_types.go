package appservice

import (
	"context"
	"errors"

	"github.com/seanbao/netpilot/internal/model"
	"github.com/seanbao/netpilot/internal/routing"
)

var (
	ErrRuntimeCatalogSource   = errors.New("runtime catalog: trusted native source is unavailable or changed")
	ErrRuntimeCatalogFence    = errors.New("runtime catalog: committed state or issued authority differs")
	ErrRuntimeCatalogCapacity = errors.New("runtime catalog: bounded capacity exceeded")
	// The original bounded read slot is unavailable. This rejects that read,
	// but is not proof that its independently confirmed parent changed.
	ErrRuntimeCatalogReadUnavailable = errors.New("runtime catalog: original read slot is unavailable")
)

// RuntimeCatalogPublication contains facts independently read from the live
// native runtime and its actual Host owner. It contains no caller-selected Core
// Profile, graph path, candidate collection or fingerprint approximation.
type RuntimeCatalogPublication struct {
	OwnerEpoch     string
	ArtifactSHA256 string
	NativeEpoch    uint64
	RuleRevision   string
	ProxyRevision  string
}

type RuntimeCatalogNativeRule struct {
	BindingOrdinal             uint32
	RuleKind                   string
	RuleValue                  string
	RuleDescriptorKnown        bool
	RuleProviderSemanticSHA256 string
	RuleSpace                  string
	RuleIndex                  uint32
	RuleFingerprint            string
	ResolutionKind             routing.RuleResolutionKind
	OriginalAdapter            string
	AdapterKind                string
	AdapterIsGroup             bool
	Disposition                routing.RouteCatalogDisposition
	Disabled                   bool
	Dependencies               []routing.RouteCatalogDependency
}

type RuntimeCatalogCapture struct {
	CaptureID       string
	Publication     RuntimeCatalogPublication
	RuleObjectCount uint32
	Rules           []RuntimeCatalogNativeRule
	Complete        bool
}

// RuntimeCatalogReader is a trusted composition port, not a request body or a
// transport-supplied boolean verifier. Production implementations read native
// Begin/Read/Validate directly and join the actual Host owner/apply receipt.
// Validate must verify the private native capture, current runtime/structural
// tokens, loaded artifact and owner; comparing two supplied labels is invalid.
type RuntimeCatalogReader interface {
	ReadRuntimeRouteCatalog(context.Context) (RuntimeCatalogCapture, error)
	ValidateRuntimeRouteCatalog(context.Context, string, RuntimeCatalogPublication) error
}

type RuntimeCatalogAdmissionRequest struct {
	ProfileID                     string
	ExpectedStateVersion          model.StateVersion
	ExpectedConfigurationRevision string
	ExpectedOwnerEpoch            string
	ExpectedArtifactSHA256        string
	NowUnixMS                     int64
}

type RuntimeCatalogAdmissionResult struct {
	Catalog            routing.RouteCatalog
	SourceStateVersion model.StateVersion
}

type RuntimeCatalogPlanRequest struct {
	ProfileID             string
	ExpectedStateVersion  model.StateVersion
	CatalogIdentitySHA256 string
	NetworkContext        *model.RuntimeNetworkContextObservation
	NowUnixMS             int64
}

// RuntimeCatalogTargetPlan binds a hot decision to one actually admitted pair.
// Its identity includes the exact catalog/space/index/target/lease, rather than
// reusing an older MATCH entry or generating all rules across all target leases.
type RuntimeCatalogTargetPlan = routing.RouteCatalogTargetPlan

// Exclusions are actual positions, never inferred domain predicates. Ordinary
// templates cannot borrow the authority of a Core-owned overlay at this row.
type RuntimeCatalogExcludedBinding = routing.RouteCatalogExcludedBinding

type RuntimeCatalogPlanResult struct {
	ProfileID             string                          `json:"profile_id"`
	SourceStateVersion    model.StateVersion              `json:"source_state_version"`
	CatalogIdentitySHA256 string                          `json:"catalog_identity_sha256"`
	Catalog               routing.RouteCatalog            `json:"catalog"`
	BaselineSnapshot      routing.RoutePlanSnapshot       `json:"baseline_snapshot"`
	ExcludedBindings      []RuntimeCatalogExcludedBinding `json:"excluded_bindings"`
	LearningScope         routing.RoutePlanLearningScope  `json:"learning_scope"`
	Templates             []routing.RouteColdTemplate     `json:"templates"`
	TargetPlans           []RuntimeCatalogTargetPlan      `json:"target_plans"`
}

type runtimeCatalogAccepted struct {
	// Set only by a successful trusted admission, never by deserialized metadata.
	admittedStore *stateStore
	Catalog       routing.RouteCatalog
	// Exact native descriptor rows; never reconstructed from caller/Profile text.
	NativeRules []RuntimeCatalogNativeRule
	CaptureID   string
	Publication RuntimeCatalogPublication
	Reader      RuntimeCatalogReader
}

type runtimeCatalogIssued struct {
	Result              RuntimeCatalogPlanResult
	Context             routing.RouteColdTemplateContext
	IssuedAtUnixMS      int64
	ValidUntilUnixMS    int64
	ColdPlans           map[string]routing.RoutePlan
	HotPrimaryAvailable map[string]bool
}
