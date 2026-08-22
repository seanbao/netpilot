package appservice

import (
	"context"

	"github.com/seanbao/netpilot/internal/routing"
	"github.com/seanbao/netpilot/internal/rulerepair"
)

// A trusted native composition port. The source must belong to the completed
// comparison and its still-current private native rule/provider capture.
// Request-supplied JSON or an explanation card cannot implement this authority.
type RuntimePersistentRepairSourceReader interface {
	ReadRuntimePersistentRepairSource(context.Context, RuntimeTemporaryTargetRouteNativeAuthority, string) (rulerepair.PersistentRepairSource, error)
}

// Bound to the current admitted native catalog, not to a previous diagnostic
// job. Returns the full original rule/provider CONTENT binding without copying
// those definitions into each compact routing snapshot.
type RuntimePersistentRepairBindingReader interface {
	ReadRuntimePersistentRepairBinding(context.Context, string, RuntimeCatalogPublication, string, string) (string, error)
}

// Issuance retains the bounded, actual native inspection for historical event
// admission. A request cannot supply this source or prove membership by hash.
type RuntimePersistentRepairInspectionReader interface {
	ReadRuntimePersistentRepairInspection(context.Context, string, RuntimeCatalogPublication, string, string) (*rulerepair.Snapshot, error)
}

type RuntimePersistentRepairExecutionPublication struct {
	Authority        RuntimeTemporaryTargetRouteNativeAuthority
	Collection       routing.PersistentTargetRouteCollection
	LiveRecordIDs    []string
	ObservedAtUnixMS int64
}

type RuntimePersistentRepairExecutionReader interface {
	ReadRuntimePersistentRepairExecution(context.Context) (RuntimePersistentRepairExecutionPublication, error)
	ValidateRuntimePersistentRepairExecution(context.Context, RuntimePersistentRepairExecutionPublication) error
}

// A native installation observation, independent of desired state and any
// historical use or comparison. Confirmed active never means access completed.
type RuntimePersistentRepairExecutionStatus struct {
	State              string
	ReasonCode         string
	ObservedAtUnixMS   int64
	SnapshotSHA256     string
	SnapshotGeneration uint64
	CollectionEpoch    uint64
	CollectionSHA256   string
	OwnerEpoch         string
	RecordID           string
	RecordRevision     uint64
	RecordSHA256       string
	ExecutionSHA256    string
}
