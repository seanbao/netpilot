//go:build (linux && !android) || windows

package desktophost

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strconv"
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
	now := time.Now()
	m := event.Metadata
	r := &pb.RuntimeObservation{Id: event.UUID.String(), ProfileId: profile, State: event.State,
		Network: m.NetWork.String(), Host: m.RuleHost(), Destination: m.RemoteAddress(), Rule: event.Rule,
		Chain: event.Chain, UploadBytes: event.UploadTotal.Load(), DownloadBytes: event.DownloadTotal.Load(),
		CreatedUnixSeconds: event.Start.Unix(), ObservedUnixSeconds: now.Unix()}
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
	end := now
	if event.ClosedAt != nil {
		end = *event.ClosedAt
		r.ClosedUnixSeconds = end.Unix()
	}
	rejected := slices.ContainsFunc(event.Chain, func(adapter string) bool {
		return strings.EqualFold(adapter, "REJECT") || strings.EqualFold(adapter, "REJECT-DROP")
	})
	fallback := event.ClosedAt != nil && event.StallFallbackRecorded && end.Sub(event.Start) >= 5*time.Second
	r.Suspect = !rejected && r.Host != "" && r.Network == "tcp" && r.UploadBytes > 0 && r.DownloadBytes == 0 &&
		!event.Start.IsZero() && (fallback || end.Sub(event.Start) >= 6*time.Second &&
		sustainedNoReply(event.TransferWindows, r.UploadBytes))
	if r.Suspect {
		r.Reason = "sustained_without_downstream_traffic"
		if fallback {
			r.Reason = "zero_download_stall_fallback_recorded"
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
			SelectionBasis: pb.RuntimeRouteSelectionBasis(pb.RuntimeRouteSelectionBasis_value["RUNTIME_ROUTE_SELECTION_BASIS_"+strings.ToUpper(m.RouteSelectionBasis)]),
			CandidateCount: uint32(m.RouteCandidateCount), DirectCandidate: m.RouteDirectCandidate,
			DirectRaced: m.RouteDirectRaced, ServerHelloUs: uint64(m.RouteServerHelloUS),
			DirectMissingIpVersion: uint32(m.RouteDirectMissingIPVersion),
			TlsRaceSkip:            pb.RuntimeTLSRaceSkip(pb.RuntimeTLSRaceSkip_value["RUNTIME_TLS_RACE_SKIP_"+strings.ToUpper(m.RouteTLSRaceSkip)]),
			SelectionDetail:        pb.RuntimeSelectionDetail(pb.RuntimeSelectionDetail_value["RUNTIME_SELECTION_DETAIL_"+strings.ToUpper(m.RouteSelectionDetail)]),
			PriorDeliveryGapMs:     m.RoutePriorDeliveryGapMS,
			GrantSha256:            m.RouteGrantSHA256, Reason: pb.RuntimeRouteChangeReason(pb.RuntimeRouteChangeReason_value["RUNTIME_ROUTE_CHANGE_REASON_"+strings.ToUpper(m.RouteChangeReason)])}
	}
	return r
}

// A connection can sit unused before its first write. Count only complete,
// contiguous windows after the last observed upload. This is a review clue,
// never an assertion that the peer was expected to send an application reply.
func sustainedNoReply(windows []statistic.TransferWindow, sent int64) bool {
	remaining := int64(6 * time.Second)
	for i := len(windows) - 1; i >= 0; i-- {
		w := windows[i]
		if w.Sequence <= 0 || w.ElapsedNS <= 0 || w.UploadStartBytes != sent ||
			w.UploadEndBytes != sent || w.DownloadStartBytes != 0 || w.DownloadEndBytes != 0 {
			return false
		}
		if i+1 < len(windows) && (w.Terminal || w.Sequence != windows[i+1].Sequence-1 ||
			w.ObservedUnixNS != windows[i+1].StartedUnixNS) {
			return false
		}
		if w.ElapsedNS >= remaining {
			return true
		}
		remaining -= w.ElapsedNS
	}
	return false
}

// Reports retain their original batch boundaries and owner across Stop, retry
// and restart. Only reports still awaiting a receipt at retirement need disk.
type connectionReport struct {
	request  *pb.ReportRuntimeObservationsRequest
	sequence uint64
	stored   bool
}

func (h *Coordinator) reportDir() string {
	return filepath.Join(h.engine.options.DataDir, "desktop-connection-reports")
}
func (h *Coordinator) reportPath(sequence uint64) string {
	return filepath.Join(h.reportDir(), fmt.Sprintf("%020d.pb", sequence))
}

func (h *Coordinator) loadConnectionReports() error {
	dir, err := openPrivateDir(h.reportDir(), false)
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	defer dir.Close()
	entries, err := dir.entries()
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	slices.SortFunc(entries, func(a, b os.DirEntry) int { return strings.Compare(a.Name(), b.Name()) })
	for _, entry := range entries {
		if filepath.Ext(entry.Name()) != ".pb" {
			continue // An interrupted private write can leave a staging file.
		}
		seq, err := strconv.ParseUint(strings.TrimSuffix(entry.Name(), ".pb"), 10, 64)
		if err != nil || seq <= h.lastReportSequence || entry.Name() != filepath.Base(h.reportPath(seq)) {
			return errors.New("invalid desktop connection report sequence")
		}
		f, err := dir.openPrivate(entry.Name(), false)
		if err != nil {
			return err
		}
		data, err := readLimited(f, maxRequest)
		f.Close()
		if err != nil {
			return err
		}
		q := new(pb.ReportRuntimeObservationsRequest)
		if err := proto.Unmarshal(data, q); err != nil || q.Provenance == nil || q.EvidenceBatchId == "" || len(q.Observations) == 0 {
			return errors.New("invalid pending desktop connection report")
		}
		h.connectionReports = append(h.connectionReports, connectionReport{q, seq, true})
		h.lastReportSequence = seq
	}
	return nil
}

func (h *Coordinator) preserveConnectionReports() error {
	first := slices.IndexFunc(h.connectionReports, func(r connectionReport) bool { return !r.stored })
	if first < 0 {
		return nil
	}
	dir, err := openPrivateDir(h.reportDir(), true)
	if err != nil {
		return err
	}
	defer dir.Close()
	if err := syncDirectory(h.engine.options.DataDir); err != nil {
		return err
	}
	for i := first; i < len(h.connectionReports); i++ {
		report := &h.connectionReports[i]
		data, err := proto.Marshal(report.request)
		if err != nil {
			return err
		}
		if _, err := dir.publish(filepath.Base(h.reportPath(report.sequence)), data); err != nil {
			return err
		}
		report.stored = true
	}
	return nil
}

func (h *Coordinator) reportConnections(ctx context.Context) {
	if len(h.connectionReports) == 0 {
		h.captureConnections()
	}
	h.flushConnectionReports(ctx)
}

func (h *Coordinator) captureConnections() {
	e := &h.engine
	m := &e.monitor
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
	var rows []*pb.RuntimeObservation
	for _, event := range delta.Connections {
		if event.Metadata != nil && !event.Start.Before(m.started) {
			rows = append(rows, connectionObservation(e.profile, event))
		}
	}
	m.status.EventCount += uint64(len(rows))
	for len(rows) > 0 {
		n := min(len(rows), 32)
		q := &pb.ReportRuntimeObservationsRequest{ProfileId: e.profile, EvidenceBatchId: randomHex(16), Observations: rows[:n],
			Provenance: h.monitorProvenance(), ReceiptOnly: proto.Bool(true)}
		for n > 1 && proto.Size(q) > maxRequest-512 {
			n /= 2
			q.Observations = rows[:n]
		}
		h.lastReportSequence++
		h.connectionReports = append(h.connectionReports, connectionReport{q, h.lastReportSequence, false})
		rows = rows[n:]
	}
}

func (h *Coordinator) flushConnectionReports(ctx context.Context) {
	m := &h.engine.monitor
	for len(h.connectionReports) > 0 {
		report := h.connectionReports[0]
		q := report.request
		reply := callCore(ctx, &pb.ExecuteRequest{Operation: &pb.ExecuteRequest_ReportRuntimeObservations{ReportRuntimeObservations: q}})
		r := reply.GetExecute().GetReportRuntimeObservations()
		if r.GetReceipt().GetCommittedStateVersion() == nil || r.GetEvidenceBatchId() != q.EvidenceBatchId || !proto.Equal(r.Provenance, q.Provenance) {
			m.status.ReportFailures++
			m.status.LastError = "connection_observation_report_failed"
			return
		}
		if report.stored {
			if err := removePrivateRecord(h.reportPath(report.sequence)); err != nil {
				m.status.LastError = "connection_receipt_cleanup_failed"
				return
			}
		}
		m.status.ObservationReports++
		m.status.ObservationsReported += uint64(r.AcceptedCount)
		h.connectionReports[0] = connectionReport{}
		h.connectionReports = h.connectionReports[1:]
	}
	h.connectionReports = nil
}

func (h *Coordinator) monitorStatus() *pb.RuntimeMonitorStatus {
	e := &h.engine
	status := proto.CloneOf(&e.monitor.status)
	status.ConnectionState = pb.RuntimeMonitorConnectionState_RUNTIME_MONITOR_CONNECTION_STATE_CONNECTED
	status.RouteAuthoritySource = &pb.RouteAuthoritySource{OwnerEpoch: e.epoch, ProfileId: e.profile, ArtifactSha256: "sha256:" + e.applied.ConfigSha256}
	status.SessionNodeTraffic = &pb.RuntimeSessionNodeTraffic{Nodes: e.monitor.nodes}
	status.PendingEventBatches = uint64(len(h.connectionReports))
	if data, err := native.ScopedEnhancementExecutionStatusJSON(); err == nil {
		var scoped pb.ScopedEnhancementExecutionStatus
		if json.Unmarshal([]byte(data), &scoped) == nil {
			status.ScopedEnhancement = &scoped
		}
	}
	return status
}
