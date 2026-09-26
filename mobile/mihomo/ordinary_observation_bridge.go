package mihomo

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"sync"
	"time"

	"github.com/metacubex/mihomo/common/ruleauthority"
	"github.com/metacubex/mihomo/tunnel"
	"github.com/seanbao/netpilot/internal/appservice"
	"github.com/seanbao/netpilot/internal/model"
	"github.com/seanbao/netpilot/internal/routing"
)

type ordinaryObservationInstall struct {
	Profile               routing.ProfileIdentity                `json:"profile"`
	ConfigurationRevision string                                 `json:"configuration_revision"`
	ArtifactSHA256        string                                 `json:"artifact_sha256"`
	OwnerEpoch            string                                 `json:"owner_epoch"`
	MinimumStateVersion   model.StateVersion                     `json:"minimum_state_version"`
	Network               model.RuntimeNetworkContextObservation `json:"network"`
	OriginalApply         bool                                   `json:"original_apply,omitempty"`
}

type ordinaryObservationBridge struct{ mu sync.Mutex }

var productionOrdinaryObservationBridge ordinaryObservationBridge

// This primitive JNI input is original Host apply/network context, not packet
// facts or a serialized witness. Core validates compilation independently;
// Native retains actual owner/DNS pointers before subsequent traffic.
func BindOrdinaryRouteObservationJSON(encoded string) (string, error) {
	return productionOrdinaryObservationBridge.bind(appservice.DefaultService(), encoded)
}

func (c *ordinaryObservationBridge) bind(service *appservice.Service, encoded string) (string, error) {
	if c == nil || service == nil || !c.mu.TryLock() {
		return "", appservice.ErrRuntimeOrdinaryTargetObservation
	}
	defer c.mu.Unlock()
	if len(encoded) == 0 || len(encoded) > 8192 {
		return "", appservice.ErrRuntimeOrdinaryTargetObservation
	}
	var input ordinaryObservationInstall
	decoder := json.NewDecoder(bytes.NewBufferString(encoded))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&input); err != nil {
		return "", err
	}
	if err := decoder.Decode(new(any)); err != io.EOF {
		return "", appservice.ErrRuntimeOrdinaryTargetObservation
	}
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	validate := service.ValidateRuntimeOrdinaryObservationBinding
	if input.OriginalApply {
		validate = service.ValidateRuntimeOriginalAppliedObservationBinding
	}
	if err := validate(ctx, input.Profile, input.ConfigurationRevision, input.ArtifactSHA256, input.MinimumStateVersion); err != nil {
		return "", err
	}
	if prior := currentOrdinaryCoreObservationBinding.Load(); prior != nil && prior.service != nil && prior.service != service {
		currentOrdinaryCoreObservationBinding.CompareAndSwap(prior, nil)
	}
	owner := currentRouteAuthorityOwner.Load()
	if owner == nil || owner.OwnerEpoch != input.OwnerEpoch || owner.ArtifactSHA256 != input.ArtifactSHA256 {
		return "", appservice.ErrRuntimeOrdinaryTargetObservation
	}
	b, err := bindOrdinaryCoreObservationForService(input.Profile, input.ConfigurationRevision, input.Network, service)
	if err != nil {
		return "", err
	}
	if b.owner != owner || !b.current() {
		return "", appservice.ErrRuntimeOrdinaryTargetObservation
	}
	if err := validate(ctx, input.Profile, input.ConfigurationRevision, input.ArtifactSHA256, input.MinimumStateVersion); err != nil {
		currentOrdinaryCoreObservationBinding.CompareAndSwap(b, nil)
		return "", err
	}
	output, err := json.Marshal(struct {
		OwnerEpoch            string `json:"owner_epoch"`
		ArtifactSHA256        string `json:"artifact_sha256"`
		ConfigurationRevision string `json:"configuration_revision"`
	}{input.OwnerEpoch, input.ArtifactSHA256, input.ConfigurationRevision})
	return string(output), err
}

// Persist never ACKs. The existing Host pump remains the single exact ACK
// owner after it also settles scoped/manual/legacy rows in this pending batch.
func PersistOrdinaryRouteObservationsJSON(bufferEpoch, batchToken string, lastSequence int64) (string, error) {
	return productionOrdinaryObservationBridge.persistForHost(appservice.DefaultService(), routeAttemptObservations, bufferEpoch, batchToken, uint64(lastSequence))
}

type ordinaryObservationBridgeRow struct {
	Sequence    uint64 `json:"sequence"`
	Disposition string `json:"disposition"`
	ReasonCode  string `json:"reason_code"`
}
type ordinaryObservationBridgeResult struct {
	BufferEpoch  string                         `json:"buffer_epoch"`
	BatchToken   string                         `json:"batch_token"`
	LastSequence uint64                         `json:"last_sequence"`
	Rows         []ordinaryObservationBridgeRow `json:"rows,omitempty"`
	Retry        bool                           `json:"retry,omitempty"`
}

// A busy read produces no receipts. Bind the retry to the same frozen batch
// even when contention occurred before the private witnesses could be read.
func (c *ordinaryObservationBridge) persistForHost(service *appservice.Service, buffer *routeAttemptObservationBuffer, epoch, token string, last uint64) (string, error) {
	encoded, err := c.persist(service, buffer, epoch, token, last)
	if !errors.Is(err, appservice.ErrRuntimeOrdinaryObservationBusy) {
		return encoded, err
	}
	buffer.mu.Lock()
	pending := buffer.pending
	buffer.mu.Unlock()
	if pending == nil || pending.BufferEpoch != epoch || pending.BatchToken != token || pending.LastSequence != last {
		return "", appservice.ErrRuntimeOrdinaryTargetObservation
	}
	retry, err := json.Marshal(ordinaryObservationBridgeResult{BufferEpoch: epoch, BatchToken: token, LastSequence: last, Retry: true})
	return string(retry), err
}

func ordinaryObservationIsNative(o tunnel.RouteAttemptObservation) bool {
	return o.PlanIdentity == "" && o.PlanGeneration == 0 && o.TargetScopeIdentity == "" && o.TargetScopeEpoch == 0 && o.TargetEpoch == 0 &&
		o.RouteSelectionKind == "" && o.TemporaryRecordID == "" && o.PersistentRecordID == "" && o.TransferTrialIdentitySHA256 == ""
}

func (c *ordinaryObservationBridge) persist(service *appservice.Service, buffer *routeAttemptObservationBuffer, epoch, token string, last uint64) (string, error) {
	if c == nil || service == nil || buffer == nil {
		return "", appservice.ErrRuntimeOrdinaryTargetObservation
	}
	if !c.mu.TryLock() {
		return "", appservice.ErrRuntimeOrdinaryObservationBusy
	}
	defer c.mu.Unlock()
	batch, err := buffer.readWitness(128)
	if errors.Is(err, context.DeadlineExceeded) {
		return "", err // Keep the original pending batch until its source is readable.
	}
	if err != nil || batch == nil {
		return "", appservice.ErrRuntimeOrdinaryTargetObservation
	}
	facts := batch.Facts()
	if facts.BufferEpoch != epoch || facts.BatchToken != token || facts.LastSequence != last || token == "" {
		return "", appservice.ErrRuntimeOrdinaryTargetObservation
	}
	result := ordinaryObservationBridgeResult{BufferEpoch: epoch, BatchToken: token, LastSequence: last, Rows: make([]ordinaryObservationBridgeRow, 0, len(facts.Entries))}
	var witnesses []appservice.RuntimeOrdinaryTargetObservationWitness
	var indices []int
	binding := currentOrdinaryCoreObservationBinding.Load()
	if binding != nil && binding.service != service {
		currentOrdinaryCoreObservationBinding.CompareAndSwap(binding, nil)
		binding = nil
	}
	for i, entry := range facts.Entries {
		row := ordinaryObservationBridgeRow{Sequence: entry.Sequence, Disposition: "other", ReasonCode: "separate_reporter"}
		if ordinaryObservationIsNative(entry.Observation) {
			row.Disposition, row.ReasonCode = "rejected", "ordinary_source_unavailable"
			if witness, e := prepareOrdinaryCoreObservation(batch, i, binding); e == nil {
				witnesses = append(witnesses, witness)
				indices = append(indices, i)
			} else if entry.witness != nil && entry.witness.Authentic() && ordinaryObservationSourceReplaced(entry.witness.SourceFacts().Authority) {
				// A stable, newer structural publication permanently retired
				// this captured occurrence. Classify only this row; it cannot
				// hold up fresh rows in the same consumer's pending queue.
			} else if binding != nil && binding.self == binding && currentOrdinaryCoreObservationBinding.Load() == binding &&
				entry.owner == binding.owner && entry.dns == binding.dns && entry.witness != nil && entry.witness.Authentic() &&
				entry.Observation.StartedUnixNS >= binding.createdUnixNS && time.Now().UnixMilli() < entry.witness.SourceFacts().ValidUntilUnixMS {
				// Current can fail because a TryLock/source fence is busy. A live
				// retained original row is retried without ACK or rebasing until
				// its original window ends; it is not silently discarded.
				if errors.Is(e, appservice.ErrRuntimeOrdinaryObservationBusy) {
					return "", e
				}
				return "", context.DeadlineExceeded
			}
		}
		result.Rows = append(result.Rows, row)
	}
	if len(witnesses) > 0 {
		ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
		report, e := service.ReportRuntimeOrdinaryTargetObservations(ctx, witnesses, time.Now())
		cancel()
		if e != nil {
			return "", e
		} // Unknown persistence retains the exact pending batch.
		if len(report.Receipts) != len(indices) {
			return "", errors.New("ordinary receipt count differs")
		}
		for i, receipt := range report.Receipts {
			row := &result.Rows[indices[i]]
			row.Disposition, row.ReasonCode = receipt.Disposition, receipt.ReasonCode
			if receipt.Disposition == "ignored" {
				return "", errors.New("ordinary retained history unavailable")
			}
		}
	}
	// A stale/unknown original source is an explicit rejected diagnostic, not
	// learned failure. Existing native metadata remains available to the Host.
	buffer.mu.Lock()
	exact := buffer.pending == batch.pending && buffer.epoch == epoch
	buffer.mu.Unlock()
	if !exact {
		return "", appservice.ErrRuntimeOrdinaryTargetObservation
	}
	encoded, e := json.Marshal(result)
	return string(encoded), e
}

func ordinaryObservationSourceReplaced(original ruleauthority.Source) bool {
	token := ruleauthority.Read()
	current := token.Source()
	// Unknown/in-progress publication is not proof of retirement. Preserve
	// the original busy-source retry contract without rebinding or ACK here.
	return original.NativeEpoch != 0 && current.NativeEpoch != 0 && current != original && ruleauthority.Current(token)
}

// Exact monitor teardown cannot revoke a successor binding or close streams.
func ClearOrdinaryRouteObservation(ownerEpoch string) {
	if b := currentOrdinaryCoreObservationBinding.Load(); b != nil && b.owner.OwnerEpoch == ownerEpoch {
		currentOrdinaryCoreObservationBinding.CompareAndSwap(b, nil)
	}
}
