//go:build (linux && !android) || windows

package desktophost

import (
	"context"
	"net"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/metacubex/mihomo/common/utils"
	C "github.com/metacubex/mihomo/constant"
	"github.com/metacubex/mihomo/tunnel"
	"github.com/seanbao/netpilot/internal/appservice"
	pb "github.com/seanbao/netpilot/internal/contract/gen/netpilot/v1"
	"github.com/seanbao/netpilot/internal/model"
	"golang.org/x/sync/errgroup"
	"google.golang.org/protobuf/proto"
)

func probePath(ctx context.Context, proxy C.Proxy, path *pb.PathRef, tag, target, expected string, codes utils.IntRanges[uint16]) *pb.PathProbeResult {
	start := time.Now()
	out := &pb.PathProbeResult{Path: path, Tag: &tag, Expected: &expected, Ok: proto.Bool(false)}
	defer func() { out.ElapsedMs = proto.Uint64(uint64(time.Since(start).Milliseconds())) }()
	if proxy == nil {
		out.Error = proto.String("path_unavailable")
		return out
	}
	status, err := probeHTTP(ctx, target, proxy.DialContext)
	if err != nil {
		reason := "connection_failed"
		if ctx.Err() == context.DeadlineExceeded {
			reason = "timeout"
		}
		out.Error = &reason
		return out
	}
	out.StatusCode = proto.Uint32(uint32(status))
	if !codes.Check(status) {
		out.Error = proto.String("unexpected_status")
		return out
	}
	out.Ok, out.DelayMs = proto.Bool(true), proto.Uint64(uint64(time.Since(start).Milliseconds()))
	return out
}

func probeHTTP(ctx context.Context, target string, dial func(context.Context, *C.Metadata) (C.Conn, error)) (uint16, error) {
	// This transport serves a single request. Tie its dial to the operation
	// even if net/http detaches a pending dial from the request context.
	transport := &http.Transport{DisableKeepAlives: true, IdleConnTimeout: 4 * time.Second, DialContext: func(_ context.Context, _, address string) (net.Conn, error) {
		m := C.Metadata{NetWork: C.TCP}
		if err := m.SetRemoteAddress(address); err != nil {
			return nil, err
		}
		return dial(ctx, &m)
	}}
	client := http.Client{Transport: transport, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	req, err := http.NewRequestWithContext(ctx, http.MethodHead, target, nil)
	if err != nil {
		return 0, err
	}
	res, err := client.Do(req)
	if err != nil {
		return 0, err
	}
	res.Body.Close()
	return uint16(res.StatusCode), nil
}

func expectedProbeStatus(expected string, u *url.URL) string {
	if expected == "" || strings.EqualFold(expected, "auto") {
		if strings.HasSuffix(u.Path, "/generate_204") {
			return "204"
		}
		return "200-599"
	}
	return expected
}

// Execute holds the lifecycle mutex on entry and exit. Slow network I/O
// uses captured adapters outside it. Stop/reload cancels in-flight dials.
func (h *Coordinator) probe(ctx context.Context, q *pb.ProbePathsRequest) (*pb.ProbePathsResponse, error) {
	e := &h.engine
	record := q.RecordSamples == nil || q.GetRecordSamples()
	if !record && (h.state.Prefs == nil || h.state.Prefs.GetStartupSelfTestDisabled()) {
		return nil, conflict("automatic startup checks are disabled")
	}
	target := q.GetUrl()
	if q.Url == nil {
		target = "https://cp.cloudflare.com/generate_204"
	}
	u, err := url.ParseRequestURI(target)
	timeout := q.GetTimeoutMs()
	if q.TimeoutMs == nil {
		timeout = 5000
	}
	if err != nil || u.Hostname() == "" || (u.Scheme != "http" && u.Scheme != "https") || u.User != nil ||
		q.GetMaxPaths() < 1 || q.GetMaxPaths() > 64 || timeout < 1000 || timeout > 30000 ||
		q.ProfileId != nil && strings.TrimSpace(q.GetProfileId()) == "" || q.Expected != nil && strings.TrimSpace(q.GetExpected()) == "" {
		return nil, invalid("invalid path probe target or budget")
	}
	if e.in == nil || q.ProfileId != nil && q.GetProfileId() != e.profile {
		return nil, conflict("probe requires the running profile")
	}
	if e.probeCancel != nil {
		return nil, conflict("a desktop probe is already running")
	}
	if err := e.syncNetwork(); err != nil {
		return nil, unavailable("probe underlay unavailable")
	}
	cfg, err := appservice.DefaultService().RuntimeConfig(ctx, model.ListRuntimeConfigRequest{ProfileID: e.profile})
	if err != nil {
		return nil, err
	}
	reply := callCore(ctx, &pb.ExecuteRequest{Operation: &pb.ExecuteRequest_PlanRuntimePaths{PlanRuntimePaths: &pb.PlanRuntimePathsRequest{
		Host: u.Hostname(), Context: &pb.RuntimePathPlanningContext{ProfileId: e.profile, ExpectedStateVersion: &pb.StateVersion{Lineage: cfg.StateVersion.Lineage, Generation: cfg.StateVersion.Generation}, NetworkContext: e.network.wireContext()}}}})
	if reply.GetError() != nil {
		return nil, wireFailure{reply.GetError()}
	}
	plan := reply.GetExecute().GetPlanRuntimePaths()
	expected := q.GetExpected()
	if q.Expected == nil {
		expected = plan.GetProbePolicy().GetProbeExpected()
	}
	expected = expectedProbeStatus(expected, u)
	codes, err := utils.NewUnsignedRanges[uint16](expected)
	if err != nil || len(codes) == 0 {
		return nil, invalid("invalid expected HTTP status")
	}
	kind, mode, prefix := pb.RuntimeEvidenceProducerKind_RUNTIME_EVIDENCE_PRODUCER_KIND_MANUAL_PROBE, pb.PathProbeSampleMode_PATH_PROBE_SAMPLE_MODE_MANUAL, "mp1:"
	if !record {
		kind, mode, prefix = pb.RuntimeEvidenceProducerKind_RUNTIME_EVIDENCE_PRODUCER_KIND_STARTUP_SELF_TEST, pb.PathProbeSampleMode_PATH_PROBE_SAMPLE_MODE_STARTUP_SELF_TEST, "sp1:"
	}
	source := pb.PathProbeSource_value["PATH_PROBE_SOURCE_"+strings.TrimPrefix(plan.Source.String(), "RUNTIME_PATH_PLAN_SOURCE_")]
	total := uint32(len(plan.Paths))
	count := min(total, q.GetMaxPaths())
	out := &pb.ProbePathsResponse{ProfileId: proto.String(e.profile), Url: &target, TimeoutMs: &timeout, Expected: &expected, PathSource: pb.PathProbeSource(source).Enum(),
		PathCount: &count, PathCountTotal: &total, MaxPaths: q.MaxPaths, PathsTruncated: proto.Bool(count < total), RecordSamples: &record, SampleMode: mode.Enum(),
		SampleCount: proto.Uint32(0), SamplesRecorded: proto.Bool(false), SampleError: proto.String(""), CacheUpdated: proto.Bool(false), ReloadRequested: proto.Bool(false),
		Provenance: h.provenance(&pb.RuntimeEvidenceProducerRef{OpaqueId: prefix + randomHex(16), Generation: 1, Kind: kind}), Results: make([]*pb.PathProbeResult, count)}
	epoch, generation := e.epoch, e.network.generation
	proxies := tunnel.Proxies()
	probeCtx, cancel := context.WithCancel(ctx)
	e.probeCancel = cancel
	e.probeStartup = !record
	e.monitor.status.ProbeRun++
	h.mu.Unlock()
	var workers errgroup.Group
	workers.SetLimit(4)
	for i, path := range plan.Paths[:count] {
		tag := path.Name
		if path.Type == pb.PathType_PATH_TYPE_DIRECT {
			tag = "DIRECT"
		}
		proxy := proxies[tag]
		workers.Go(func() error {
			child, done := context.WithTimeout(probeCtx, time.Duration(timeout)*time.Millisecond)
			defer done()
			out.Results[i] = probePath(child, proxy, path, tag, target, expected, codes)
			return nil
		})
	}
	_ = workers.Wait()
	h.mu.Lock()
	interrupted := probeCtx.Err() != nil && ctx.Err() == nil
	cancel()
	e.probeCancel = nil
	e.probeStartup = false
	if !record && (h.state.Prefs.GetStartupSelfTestDisabled() || interrupted) {
		return nil, conflict("startup check interrupted")
	}
	if ctx.Err() != nil {
		return nil, failure(pb.ErrorCode_ERROR_CODE_DEADLINE_EXCEEDED, "probe deadline elapsed")
	}
	if h.closed || e.epoch != epoch || e.syncNetwork() != nil || e.network.generation != generation {
		return nil, conflict("probe source changed")
	}
	if !record || count == 0 {
		return out, nil
	}
	samples := make([]*pb.MetricSample, 0, count)
	for _, r := range out.Results {
		samples = append(samples, &pb.MetricSample{Id: randomHex(16), ProfileId: e.profile, Path: r.Path, Success: r.GetOk(), LatencyMs: int64(r.GetDelayMs()), FailureReason: r.GetError(),
			RecordedUnixSeconds: time.Now().Unix(), NetworkContextId: plan.NetworkContextId, RoutePlanGeneration: plan.RoutePlanGeneration,
			MatchKind: strings.ReplaceAll(strings.TrimPrefix(plan.MatchKey.Kind.String(), "RUNTIME_MATCH_KIND_"), "_", "-"), MatchValue: plan.MatchKey.Value, AttemptSource: pb.FlowAttemptSource_FLOW_ATTEMPT_SOURCE_WARM_PROBE})
	}
	out.SampleCount = &count
	receipt := callCore(ctx, &pb.ExecuteRequest{Operation: &pb.ExecuteRequest_ReportMetricSamples{ReportMetricSamples: &pb.ReportMetricSamplesRequest{
		ProfileId: e.profile, EvidenceBatchId: randomHex(16), Provenance: out.Provenance, Samples: samples}}})
	report := receipt.GetExecute().GetReportMetricSamples()
	if failure := receipt.GetError(); failure != nil {
		out.SampleError = proto.String(failure.GetMessage())
	} else if report == nil || report.AcceptedCount+report.DuplicateCount != count {
		out.SampleError = proto.String("metric_samples_not_accepted")
	} else {
		out.SamplesRecorded, out.CacheUpdated = proto.Bool(true), proto.Bool(true)
		e.monitor.status.MetricReports++
		e.monitor.status.MetricSamplesReported += uint64(report.AcceptedCount)
		// Accepted metrics feed the lightweight plan. Core deliberately leaves
		// ExecutableRouteChanged false when the compiled YAML is unchanged.
		if report.AcceptedCount > 0 {
			e.network.verification = nil
			e.network.nextAttempt = time.Time{}
			e.refreshPlan(ctx)
		}
	}
	return out, nil
}
