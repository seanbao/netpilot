//go:build (linux && !android) || windows

package desktophost

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"net/netip"
	"slices"
	"strings"
	"time"

	"github.com/metacubex/mihomo/dns"
	"github.com/seanbao/netpilot/internal/appservice"
	pb "github.com/seanbao/netpilot/internal/contract/gen/netpilot/v1"
	"github.com/seanbao/netpilot/internal/dnsevidence"
	"github.com/seanbao/netpilot/internal/model"
	"github.com/seanbao/netpilot/internal/routing"
	native "github.com/seanbao/netpilot/mobile/mihomo"
	"google.golang.org/protobuf/encoding/protojson"
)

type networkObservation struct {
	lastWake         time.Time
	verification     *pb.RuntimeTargetVerificationContext
	nextAttempt      time.Time
	signature        string
	generation       uint64
	source           *pb.RuntimeDNSCaptureSource
	v4, v6           bool
	observationBound bool
}

type defaultRoute struct {
	link    int
	gateway netip.Addr
	metric  uint64
}

// Keep all equal-cost next hops in each family. A backup taking precedence
// changes the identity even if the local addresses and DNS stay the same.
func networkSignature(addresses []string, routes []defaultRoute, servers []string) string {
	best := map[bool]uint64{}
	for _, route := range routes {
		v4 := route.gateway.Is4()
		if metric, found := best[v4]; !found || route.metric < metric {
			best[v4] = route.metric
		}
	}
	facts := slices.Clone(addresses)
	for _, route := range routes {
		if route.metric == best[route.gateway.Is4()] {
			facts = append(facts, fmt.Sprintf("default %d %s", route.link, route.gateway))
		}
	}
	slices.Sort(facts)
	return digest([]byte(strings.Join(facts, "\n") + "\ndns\n" + strings.Join(servers, "\n")))
}

func observeNetwork() (string, bool, bool, error) {
	interfaces, err := net.Interfaces()
	if err != nil {
		return "", false, false, err
	}
	var facts []string
	links := make(map[int]bool)
	var v4, v6 bool
	for _, i := range interfaces {
		if i.Flags&net.FlagUp == 0 || i.Flags&net.FlagLoopback != 0 || i.Name == "NetPilot" {
			continue
		}
		addresses, err := i.Addrs()
		if err != nil {
			continue
		}
		links[i.Index] = true
		for _, addr := range addresses {
			p, err := netip.ParsePrefix(addr.String())
			if err != nil || !p.Addr().IsGlobalUnicast() {
				continue
			}
			v4 = v4 || p.Addr().Is4()
			v6 = v6 || p.Addr().Is6()
			facts = append(facts, fmt.Sprintf("%d/%s/%s", i.Index, i.Name, p))
		}
	}
	servers, err := dns.DesktopSystemServers()
	if err != nil || len(servers) == 0 || (!v4 && !v6) {
		return "", false, false, errors.New("no observed desktop underlay")
	}
	routes, err := platformDefaultRoutes(links)
	if err != nil {
		return "", false, false, err
	}
	servers, err = platformDNSFacts(servers)
	if err != nil {
		return "", false, false, err
	}
	return networkSignature(facts, routes, servers), v4, v6, nil
}

// Changes to the observed underlay revoke outstanding native work. The v1
// field android_network_generation carries this desktop observation counter.
func (e *engine) syncNetwork() error {
	return e.syncObservedNetwork(observeNetwork())
}

func (e *engine) syncObservedNetwork(sig string, v4, v6 bool, err error) error {
	n := &e.network
	if err != nil {
		sig = ""
	}
	if e.lanEnabled {
		e.validateLanSharing(e.lanInterfaces())
	}
	if sig != n.signature || err != nil {
		if e.in != nil && e.epoch != "" {
			if n.signature != "" && sig != n.signature {
				if cutoff := native.CaptureUnderlayConnectionCutoff(); cutoff != nil {
					// Native cleanup owns the captured generation and survives this poll.
					go cutoff.CloseStaleConnections()
				}
			}
			if e.probeCancel != nil {
				e.probeCancel()
			}
		}
		_ = native.ClearDNSCaptureContext(e.epoch)
		native.ClearRoutePlanSnapshot()
		n.verification = nil
		n.nextAttempt = time.Time{}
		n.signature = sig
		n.generation++
		n.source = nil
		n.observationBound = false
	}
	if err != nil {
		return err
	}
	if n.source != nil {
		return nil
	}
	source, err := native.PublishDesktopDNS(e.epoch, "sha256:"+e.applied.ConfigSha256, n.generation)
	if err != nil {
		return err
	}
	n.source = &pb.RuntimeDNSCaptureSource{CaptureId: source.CaptureID, OwnerEpoch: source.OwnerEpoch, ArtifactSha256: source.ArtifactSHA256, AndroidNetworkGeneration: source.AndroidNetworkGeneration, NetworkGeneration: source.NetworkGeneration, DnsEpoch: source.DNSEpoch, NetworkContextId: source.NetworkContextID, DnsContextId: source.DNSContextID}
	n.v4, n.v6 = v4, v6
	return nil
}

func (e *engine) networkFingerprint() string {
	if e.in == nil || e.network.signature == "" {
		return ""
	}
	return fmt.Sprintf("desktop:%d:%s", e.network.generation, e.network.signature)
}

// The background lifecycle owner installs Core's plan. OP226 Context only
// reads an already installed source and never changes Core or native state.
func (e *engine) refreshPlan(ctx context.Context) {
	e.refreshNetworkPlan(ctx, false, observeNetwork)
}

type suspendDetector struct {
	read        func() (boot, monotonic time.Duration, ok bool)
	offset      time.Duration
	initialized bool
}

func (s *suspendDetector) woke() bool {
	boot, monotonic, ok := s.read()
	if !ok {
		return false
	}
	offset := boot - monotonic
	wake := s.initialized && offset-s.offset >= 15*time.Second
	s.offset, s.initialized = offset, true
	return wake
}

func (e *engine) refreshAfterPowerResume(ctx context.Context, observe func() (string, bool, bool, error)) {
	// Windows can deliver multiple notifications for one resume.
	e.refreshNetworkPlan(ctx, time.Since(e.network.lastWake) >= 5*time.Second, observe)
}

func (e *engine) refreshNetworkPlan(ctx context.Context, wake bool, observe func() (string, bool, bool, error)) {
	if wake {
		e.network.lastWake = time.Now()
		// Detach DNS transports and flush their caches before publishing the
		// new generation. Slow tracker closes stay bound to the old ingress.
		if cutoff := native.PrepareWakeRecoveryCutoff(); cutoff != nil {
			go cutoff.CloseStaleConnections()
		}
		// Force a new capture and plan even if the same gateway came back.
		// The wake cutoff already covers a simultaneous change of gateway.
		e.network.signature = ""
	}
	if err := e.syncObservedNetwork(observe()); err != nil {
		return
	}
	n := &e.network
	if !n.observationBound {
		v := e.applied.SourceStateVersion
		err := native.BindDesktopObservation(routing.ProfileIdentity{ID: e.profile, ContentSHA256: e.profileHash}, e.configRevision,
			e.epoch, n.source.ArtifactSha256, model.StateVersion{Lineage: v.Lineage, Generation: v.Generation}, n.context())
		n.observationBound = err == nil
	}
	now := time.Now()
	if n.verification != nil && now.Add(time.Second).UnixMilli() < n.verification.ValidUntilUnixMs {
		return
	}
	if now.Before(n.nextAttempt) {
		return
	}
	n.nextAttempt = now.Add(5 * time.Second)
	v, err := e.buildVerificationContext(ctx, e.profile)
	if err != nil {
		n.verification = nil
		return
	}
	n.verification = v
}
func (n *networkObservation) wireContext() *pb.RuntimeNetworkContextSnapshot {
	g := n.generation
	return &pb.RuntimeNetworkContextSnapshot{AndroidNetworkGeneration: g, Revision: g, DnsEpoch: g, RouteEpoch: g,
		Transport: pb.RuntimeNetworkTransport_RUNTIME_NETWORK_TRANSPORT_OTHER, Ipv4Available: n.v4, Ipv6Available: n.v6}
}

func (n *networkObservation) context() model.RuntimeNetworkContextObservation {
	g := n.generation
	return model.RuntimeNetworkContextObservation{AndroidNetworkGeneration: g, Revision: g, DNSEpoch: g, RouteEpoch: g,
		Transport: "other", IPv4Available: n.v4, IPv6Available: n.v6}
}

func (h *Coordinator) reportNativeObservations(ctx context.Context) {
	e := &h.engine
	source := e.network.source
	if source == nil {
		return
	}
	network := e.network.context()
	err := native.ReportDesktopTargetObservations(ctx, appservice.RuntimeTargetReportRequest{
		ProfileID: e.profile, ArtifactSHA256: source.ArtifactSha256, ExpectedOwnerEpoch: e.epoch, NetworkContext: &network, NowUnixMS: time.Now().UnixMilli()})
	if err != nil {
		e.monitor.status.ReportFailures++
		e.monitor.status.LastError = "target_observation_report_failed"
	}
	if native.HasPendingDNSObservations() {
		err = native.ReportDesktopDNSObservations(ctx, dnsevidence.Scope{ProfileID: e.profile, ConfigurationRevision: e.configRevision,
			Capture: dnsevidence.Capture{CaptureID: source.CaptureId, OwnerEpoch: e.epoch, ArtifactSHA256: source.ArtifactSha256,
				AndroidNetworkGeneration: source.AndroidNetworkGeneration, NetworkGeneration: source.NetworkGeneration,
				DNSEpoch: source.DnsEpoch, NetworkContextID: source.NetworkContextId, DNSContextID: source.DnsContextId}})
		if err != nil {
			e.monitor.status.ReportFailures++
			e.monitor.status.LastError = "dns_observation_report_failed"
		}
	}
}

func (e *engine) buildVerificationContext(ctx context.Context, id string) (*pb.RuntimeTargetVerificationContext, error) {
	cfg, err := appservice.DefaultService().RuntimeConfig(ctx, model.ListRuntimeConfigRequest{ProfileID: id})
	if err != nil {
		return nil, err
	}
	network := e.network.wireContext()
	r := callCore(ctx, &pb.ExecuteRequest{Operation: &pb.ExecuteRequest_BuildRoutePlanSnapshot{BuildRoutePlanSnapshot: &pb.BuildRoutePlanSnapshotRequest{ArtifactSha256: "sha256:" + e.applied.ConfigSha256, Context: &pb.RuntimePathPlanningContext{ProfileId: id, ExpectedStateVersion: &pb.StateVersion{Lineage: cfg.StateVersion.Lineage, Generation: cfg.StateVersion.Generation}, NetworkContext: network}}}})
	if r.GetError() != nil {
		return nil, wireFailure{r.GetError()}
	}
	plan := r.GetExecute().GetBuildRoutePlanSnapshot()
	if plan == nil {
		return nil, errors.New("Core did not issue a route snapshot")
	}
	if _, err = native.InstallRoutePlanSnapshotForOwnerJSON(string(plan.CanonicalSnapshotJson), e.epoch); err != nil {
		return nil, err
	}
	b, err := native.RoutePlanSnapshotStatusJSON()
	var state native.RoutePlanSnapshotStatus
	if err != nil || json.Unmarshal([]byte(b), &state) != nil || !state.Installed || state.ContentSHA256 != plan.ContentSha256 || state.OwnerEpoch != e.epoch || state.ValidUntilUnixMS <= time.Now().UnixMilli() {
		return nil, errors.New("route snapshot is no longer current")
	}
	return &pb.RuntimeTargetVerificationContext{ProfileId: id, Source: e.network.source, RouteSnapshotSha256: plan.ContentSha256, RouteSnapshotGeneration: plan.Generation, ValidUntilUnixMs: state.ValidUntilUnixMS}, nil
}

func (e *engine) verify(ctx context.Context, q *pb.VerifyRuntimeTargetRequest) (*pb.VerifyRuntimeTargetResponse, error) {
	if c := q.GetContext(); c != nil {
		if !requestID.MatchString(c.ProfileId) {
			return nil, invalid("invalid verification profile")
		}
		out := &pb.VerifyRuntimeTargetResponse{ProfileId: c.ProfileId, ManualScope: "manual_target_no_app_identity", Disposition: "unavailable", ReasonCode: "context_unavailable"}
		if v := e.network.verification; v != nil && v.ProfileId == c.ProfileId && time.Now().UnixMilli() < v.ValidUntilUnixMs {
			out.Context = v
			out.Disposition = "ready"
			out.ReasonCode = "context_observed"
		}
		return out, nil
	}
	var input any
	var fn func(string) (string, error)
	switch {
	case q.GetBegin() != nil:
		if e.in == nil || q.GetBegin().ProfileId != e.profile {
			return nil, conflict("target verification requires the running profile")
		}
		if err := e.syncNetwork(); err != nil {
			return nil, unavailable("verification underlay unavailable")
		}
		input = q.GetBegin()
		fn = native.BeginTargetVerificationJSON
	case q.GetQuery() != nil:
		input = q.GetQuery()
		fn = native.TargetVerificationStatusJSON
	case q.GetCancel() != nil:
		input = q.GetCancel()
		fn = native.CancelTargetVerificationJSON
	default:
		return nil, invalid("missing verification action")
	}
	// Native's in-process DTO uses protobuf source names and numeric uint64s.
	b, err := json.Marshal(input)
	if err != nil {
		return nil, err
	}
	reply, err := fn(string(b))
	if err != nil {
		return nil, invalid("native verifier rejected the request")
	}
	out := new(pb.VerifyRuntimeTargetResponse)
	if err = protojson.Unmarshal([]byte(reply), out); err != nil {
		return nil, err
	}
	return out, nil
}
