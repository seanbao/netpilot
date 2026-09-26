//go:build (linux && !android) || windows

package mihomo

import (
	"context"
	"encoding/json"
	"errors"
	"time"

	"github.com/seanbao/netpilot/internal/appservice"
	"github.com/seanbao/netpilot/internal/dnsevidence"
	"github.com/seanbao/netpilot/internal/model"
	"github.com/seanbao/netpilot/internal/routing"
)

// Desktop binds the exact OP109 receipt before opening the mixed ingress gate.
func BindDesktopObservation(profile routing.ProfileIdentity, revision, epoch, artifact string, version model.StateVersion, network model.RuntimeNetworkContextObservation) error {
	input := ordinaryObservationInstall{Profile: profile, ConfigurationRevision: revision, OwnerEpoch: epoch,
		ArtifactSHA256: artifact, MinimumStateVersion: version, Network: network, OriginalApply: true}
	data, err := json.Marshal(input)
	if err != nil {
		return err
	}
	_, err = BindOrdinaryRouteObservationJSON(string(data))
	return err
}

// The desktop monitor is the only consumer of these queues. A pending batch
// retains private native witnesses through Core settlement and exact ACK.
func ReportDesktopTargetObservations(ctx context.Context, request appservice.RuntimeTargetReportRequest) error {
	if !HasPendingRouteAttemptObservations() {
		return nil
	}
	batch, err := routeAttemptObservations.read(32)
	if err != nil || len(batch.Entries) == 0 {
		return err
	}
	_, err = productionOrdinaryObservationBridge.persist(appservice.DefaultService(), routeAttemptObservations,
		batch.BufferEpoch, batch.BatchToken, batch.LastSequence)
	if err != nil {
		return err
	}
	for _, entry := range batch.Entries {
		if !ordinaryObservationIsNative(entry.Observation) {
			request.Events = append(request.Events, runtimeTargetEventFromDetachedAttempt(entry.Observation))
		}
	}
	if len(request.Events) != 0 {
		result, err := appservice.DefaultService().ReportRuntimeTargetEvidence(ctx, request)
		if err != nil {
			return err
		}
		if len(result.Receipts) != len(request.Events) {
			return errors.New("incomplete target observation receipt")
		}
	}
	_, err = routeAttemptObservations.ack(routeAttemptAcknowledgement{batch.BufferEpoch, batch.BatchToken, batch.LastSequence})
	return err
}

func ReportDesktopDNSObservations(ctx context.Context, scope dnsevidence.Scope) error {
	if !HasPendingDNSObservations() {
		return nil
	}
	b, err := dnsObservations.read(appservice.MaxRuntimeDNSEntries)
	if err != nil || len(b.Entries) == 0 {
		return err
	}
	s := b.Status
	req := appservice.RuntimeDNSReportRequest{ReportScope: scope, NowUnixMS: time.Now().UnixMilli(),
		BufferSnapshot: appservice.RuntimeDNSBufferSnapshot{BufferEpoch: b.BufferEpoch, BatchToken: b.BatchToken,
			FirstSequence: b.FirstSequence, LastSequence: b.LastSequence, Offered: s.Offered, DroppedCapacity: s.Dropped.Capacity,
			DroppedContended: s.Dropped.Contended, DroppedInvalid: s.Dropped.Invalid, DroppedSequenceExhausted: s.Dropped.SequenceExhausted,
			AcknowledgedThrough: s.AcknowledgedThrough, BufferLastSequence: s.LastSequence, Retained: uint32(s.Retained), Capacity: uint32(s.Capacity),
			MaxBatchBytes: uint32(s.MaxBatchBytes), PendingBatch: s.PendingBatch, EvidenceKind: s.EvidenceKind}}
	for _, entry := range b.Entries {
		// Both types implement the existing flat native DNS observation wire format.
		data, err := json.Marshal(entry.Observation)
		if err != nil {
			return err
		}
		var event dnsevidence.Event
		if err := json.Unmarshal(data, &event); err != nil {
			return err
		}
		req.Entries = append(req.Entries, appservice.RuntimeDNSBufferedEvent{Sequence: entry.Sequence, Event: event})
	}
	result, err := appservice.DefaultService().ReportRuntimeDNSEvidence(ctx, req)
	if err != nil {
		return err
	}
	if len(result.Receipts) != len(req.Entries) {
		return errors.New("incomplete DNS observation receipt")
	}
	_, err = dnsObservations.ack(dnsAcknowledgement{b.BufferEpoch, b.BatchToken, b.LastSequence})
	return err
}
