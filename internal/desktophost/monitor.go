//go:build (linux && !android) || windows

package desktophost

import (
	"context"
	"encoding/json"
	"strings"
	"time"

	"github.com/metacubex/mihomo/tunnel/statistic"
	pb "github.com/seanbao/netpilot/internal/contract/gen/netpilot/v1"
	native "github.com/seanbao/netpilot/mobile/mihomo"
	"google.golang.org/protobuf/proto"
)

type desktopMonitor struct {
	cursor  string
	nodes   map[string]*pb.RuntimeNodeTraffic
	status  pb.RuntimeMonitorStatus
	pending []*pb.RuntimeObservation
	batchID string
	started time.Time
}

func (h *Coordinator) provenance(producer *pb.RuntimeEvidenceProducerRef) *pb.RuntimeEvidenceProvenance {
	return &pb.RuntimeEvidenceProvenance{ProfileId: h.engine.profile, TunnelSession: h.state.Cursor,
		TunnelArtifact: h.engine.applied, Producer: producer}
}

func (h *Coordinator) monitorProvenance() *pb.RuntimeEvidenceProvenance {
	// The owner epoch was minted at native publication as producer ID:generation.
	id := h.engine.epoch[:strings.LastIndexByte(h.engine.epoch, ':')]
	return h.provenance(&pb.RuntimeEvidenceProducerRef{OpaqueId: id, Generation: h.state.Cursor.Ref.Generation,
		Kind: pb.RuntimeEvidenceProducerKind_RUNTIME_EVIDENCE_PRODUCER_KIND_CONNECTION_MONITOR})
}

func connectionObservation(profile string, event statistic.ConnectionMonitorEvent) *pb.RuntimeObservation {
	m := event.Metadata
	r := &pb.RuntimeObservation{Id: event.UUID.String(), ProfileId: profile, State: event.State,
		Network: m.NetWork.String(), Host: m.RuleHost(), Destination: m.RemoteAddress(), Rule: event.Rule,
		Chain: event.Chain, UploadBytes: event.UploadTotal.Load(), DownloadBytes: event.DownloadTotal.Load(),
		CreatedUnixSeconds: event.Start.Unix(), ObservedUnixSeconds: time.Now().Unix()}
	if r.Host == "" && m.DstIP.IsValid() {
		r.Host = m.DstIP.String()
	}
	if event.RulePayload != "" {
		r.Rule += "," + event.RulePayload
	}
	if len(event.Chain) > 0 {
		// Mihomo orders the concrete node first and the logical policy group last.
		r.Outbound = event.Chain[len(event.Chain)-1]
		r.OutboundType = "proxy"
		if strings.EqualFold(r.Outbound, "DIRECT") {
			r.OutboundType = "direct"
		}
	}
	if event.ClosedAt != nil {
		r.ClosedUnixSeconds = event.ClosedAt.Unix()
		r.Suspect = r.Network == "tcp" && r.Host != "" && r.UploadBytes > 0 && r.DownloadBytes == 0
		if r.Suspect {
			r.Reason = "closed_without_downstream_traffic"
		}
	}
	switch m.RouteSource {
	case "yaml":
		r.RouteSource = pb.RuntimeRouteSource_RUNTIME_ROUTE_SOURCE_YAML
	case "netpilot":
		r.RouteSource = pb.RuntimeRouteSource_RUNTIME_ROUTE_SOURCE_NETPILOT
	}
	if r.RouteSource != 0 && m.RouteOriginalAdapter != "" {
		r.RouteDecision = &pb.RuntimeRouteDecision{OriginalAdapter: m.RouteOriginalAdapter, OriginalLeaf: m.RouteMatchedAdapter,
			GrantSha256: m.RouteGrantSHA256, Reason: pb.RuntimeRouteChangeReason(pb.RuntimeRouteChangeReason_value["RUNTIME_ROUTE_CHANGE_REASON_"+strings.ToUpper(m.RouteChangeReason)])}
	}
	return r
}

// Advance the native delta cursor only with its detached rows in custody.
// An uncertain Core write retries the same batch before fetching another delta.
func (h *Coordinator) reportConnections(ctx context.Context) {
	e := &h.engine
	m := &e.monitor
	if len(m.pending) == 0 {
		delta := statistic.DefaultManager.SnapshotConnectionMonitor(m.cursor)
		if delta == nil {
			return
		}
		m.cursor = delta.Cursor
		if delta.NodeTraffic != nil {
			m.nodes = make(map[string]*pb.RuntimeNodeTraffic, len(*delta.NodeTraffic))
			for name, bytes := range *delta.NodeTraffic {
				m.nodes[name] = &pb.RuntimeNodeTraffic{UploadBytes: uint64(bytes.Upload), DownloadBytes: uint64(bytes.Download)}
			}
		}
		for _, event := range delta.Connections {
			if event.Metadata != nil && !event.Start.Before(m.started) {
				m.pending = append(m.pending, connectionObservation(e.profile, event))
			}
		}
		m.status.EventCount += uint64(len(m.pending))
	}
	for len(m.pending) > 0 {
		if m.batchID == "" {
			m.batchID = randomHex(16)
		}
		n := min(len(m.pending), 32)
		q := &pb.ReportRuntimeObservationsRequest{ProfileId: e.profile, EvidenceBatchId: m.batchID, Observations: m.pending[:n],
			Provenance: h.monitorProvenance(), ReceiptOnly: proto.Bool(true)}
		// Names and chains come from the imported profile. Size batches by wire
		// bytes as well as count to respect Core's per-envelope bound.
		for n > 1 && proto.Size(q) > maxRequest-512 {
			n /= 2
			q.Observations = m.pending[:n]
		}
		reply := callCore(ctx, &pb.ExecuteRequest{Operation: &pb.ExecuteRequest_ReportRuntimeObservations{ReportRuntimeObservations: q}})
		receipt := reply.GetExecute().GetReportRuntimeObservations()
		if receipt.GetReceipt() == nil {
			m.status.ReportFailures++
			m.status.LastError = "connection_observation_report_failed"
			return
		}
		m.status.ObservationReports++
		m.status.ObservationsReported += uint64(receipt.AcceptedCount)
		m.pending = m.pending[n:]
		m.batchID = ""
	}
	m.pending = nil
}

func (e *engine) monitorStatus() *pb.RuntimeMonitorStatus {
	status := proto.CloneOf(&e.monitor.status)
	status.ConnectionState = pb.RuntimeMonitorConnectionState_RUNTIME_MONITOR_CONNECTION_STATE_CONNECTED
	status.RouteAuthoritySource = &pb.RouteAuthoritySource{OwnerEpoch: e.epoch, ProfileId: e.profile, ArtifactSha256: "sha256:" + e.applied.ConfigSha256}
	status.SessionNodeTraffic = &pb.RuntimeSessionNodeTraffic{Nodes: e.monitor.nodes}
	if len(e.monitor.pending) != 0 {
		status.PendingEventBatches = 1
	}
	if data, err := native.ScopedEnhancementExecutionStatusJSON(); err == nil {
		var scoped pb.ScopedEnhancementExecutionStatus
		if json.Unmarshal([]byte(data), &scoped) == nil {
			status.ScopedEnhancement = &scoped
		}
	}
	return status
}
