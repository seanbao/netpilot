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
	desktopNetworkSample
	lastWake         time.Time
	verification     *pb.RuntimeTargetVerificationContext
	nextAttempt      time.Time
	generation       uint64
	source           *pb.RuntimeDNSCaptureSource
	observationBound bool
}

type defaultRoute struct {
	link    int
	gateway netip.Addr
	metric  uint64
}

type desktopNetworkSample struct {
	signature   string
	uplinkFacts []string // Sorted source addresses and default next hops.
	v4, v6      bool
}

// An additional address or default route can change the next dial without
// invalidating any path an established connection was already using.
func (s desktopNetworkSample) retainsUplink(previous desktopNetworkSample) bool {
	for _, fact := range previous.uplinkFacts {
		if _, present := slices.BinarySearch(s.uplinkFacts, fact); !present {
			return false
		}
	}
	return true
}

type underlayAddress struct {
	link   int
	name   string
	prefix netip.Prefix
}

// Keep all equal-cost next hops in each family. A backup taking precedence
// changes the identity even if the local addresses and DNS stay the same.
func preferredDesktopRoutes(routes []defaultRoute) []defaultRoute {
	best := map[bool]uint64{}
	for _, route := range routes {
		v4 := route.gateway.Is4()
		if metric, found := best[v4]; !found || route.metric < metric {
			best[v4] = route.metric
		}
	}
	var preferred []defaultRoute
	for _, route := range routes {
		if route.metric == best[route.gateway.Is4()] {
			preferred = append(preferred, route)
		}
	}
	return preferred
}

func desktopNetworkIdentity(addresses []underlayAddress, preferred []defaultRoute, servers []string) (desktopNetworkSample, error) {
	var facts []string
	type linkFamily struct {
		link int
		v4   bool
	}
	usable := make(map[linkFamily]bool)
	for _, route := range preferred {
		usable[linkFamily{route.link, route.gateway.Is4()}] = false
	}
	var v4, v6 bool
	for _, addr := range addresses {
		is4 := addr.prefix.Addr().Is4()
		key := linkFamily{addr.link, is4}
		if _, preferred := usable[key]; !preferred {
			continue
		}
		usable[key] = true
		v4 = v4 || is4
		v6 = v6 || !is4
		facts = append(facts, fmt.Sprintf("%d/%s/%s", addr.link, addr.name, addr.prefix))
	}
	if !v4 && !v6 {
		return desktopNetworkSample{}, errors.New("no addresses on observed desktop uplinks")
	}
	for _, route := range preferred {
		if usable[linkFamily{route.link, route.gateway.Is4()}] {
			facts = append(facts, fmt.Sprintf("default %d %s", route.link, route.gateway))
		}
	}
	slices.Sort(facts)
	facts = slices.Compact(facts)
	return desktopNetworkSample{
		signature:   digest([]byte(strings.Join(facts, "\n") + "\ndns\n" + strings.Join(servers, "\n"))),
		uplinkFacts: facts, v4: v4, v6: v6,
	}, nil
}

func observeNetwork() (desktopNetworkSample, error) {
	interfaces, err := net.Interfaces()
	if err != nil {
		return desktopNetworkSample{}, err
	}
	var observations []underlayAddress
	links := make(map[int]bool)
	for _, i := range interfaces {
		if i.Flags&net.FlagUp == 0 || i.Flags&net.FlagLoopback != 0 || i.Name == "NetPilot" {
			continue
		}
		links[i.Index] = true
	}
	routes, err := platformDefaultRoutes(links)
	if err != nil {
		return desktopNetworkSample{}, err
	}
	preferred := preferredDesktopRoutes(routes)
	clear(links)
	for _, route := range preferred {
		links[route.link] = true
	}
	for _, i := range interfaces {
		if !links[i.Index] {
			continue
		}
		addresses, err := i.Addrs()
		if err != nil {
			return desktopNetworkSample{}, err
		}
		for _, addr := range addresses {
			p, err := netip.ParsePrefix(addr.String())
			if err != nil || !p.Addr().IsGlobalUnicast() {
				continue
			}
			observations = append(observations, underlayAddress{i.Index, i.Name, p})
		}
	}
	servers, err := dns.DesktopSystemServers()
	if err != nil || len(servers) == 0 || len(observations) == 0 {
		return desktopNetworkSample{}, errors.New("no observed desktop underlay")
	}
	servers, err = platformDNSFacts(servers)
	if err != nil {
		return desktopNetworkSample{}, err
	}
	return desktopNetworkIdentity(observations, preferred, servers)
}

// Changes to the observed underlay revoke outstanding native work. The v1
// field android_network_generation carries this desktop observation counter.
func (e *engine) syncNetwork() error {
	return e.syncObservedNetwork(observeNetwork())
}

func (e *engine) syncObservedNetwork(sample desktopNetworkSample, err error) error {
	n := &e.network
	// A failed observation revokes new routing decisions, but cannot prove
	// that live streams lost their underlay. Retain the last confirmed
	// signature so recovery can distinguish the same uplink from a replacement.
	changed := err == nil && sample.signature != n.signature
	if e.lanEnabled {
		e.validateLanSharing(e.lanInterfaces())
	}
	if changed || err != nil && n.source != nil {
		_ = native.ClearDNSCaptureContext(e.epoch)
		native.ClearRoutePlanSnapshot()
		if e.in != nil && e.epoch != "" {
			if changed && n.signature != "" {
				if sample.retainsUplink(n.desktopNetworkSample) {
					dns.FlushCacheWithDefaultResolver()
				} else if cutoff := native.PrepareWakeRecoveryCutoff(); cutoff != nil {
					// Detach old pools before publishing the new routing context.
					go cutoff.CloseStaleConnections()
				}
			}
			if e.probeCancel != nil {
				e.probeCancel()
			}
		}
		n.verification = nil
		n.nextAttempt = time.Time{}
		if changed {
			n.desktopNetworkSample = sample
		}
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
	return nil
}

func (e *engine) networkFingerprint() string {
	if e.in == nil || e.network.source == nil || e.network.signature == "" {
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

func (e *engine) refreshAfterPowerResume(ctx context.Context, observe func() (desktopNetworkSample, error)) {
	// Windows can deliver multiple notifications for one resume.
	e.refreshNetworkPlan(ctx, time.Since(e.network.lastWake) >= 5*time.Second, observe)
}

func (e *engine) refreshNetworkPlan(ctx context.Context, wake bool, observe func() (desktopNetworkSample, error)) {
	if wake {
		e.network.lastWake = time.Now()
		// Detach DNS transports and flush their caches before publishing the
		// new generation. Slow tracker closes stay bound to the old ingress.
		if cutoff := native.PrepareWakeRecoveryCutoff(); cutoff != nil {
			go cutoff.CloseStaleConnections()
		}
		// Force a new capture and plan even if the same gateway came back.
		// The wake cutoff already covers a simultaneous change of gateway.
		e.network.desktopNetworkSample = desktopNetworkSample{}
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

// Only a retired reference or a retryable read fence can trigger a
// fresh request. Never retry an installation, profile change or denial.
func staleDesktopPlanRead(failure *pb.StructuredError) bool {
	fields := failure.GetFieldViolations()
	if !failure.GetRetryable() || len(fields) != 1 {
		return false
	}
	switch fields[0].GetField() {
	case "build_route_plan_snapshot.catalog_reference":
		return failure.GetCode() == pb.ErrorCode_ERROR_CODE_UNAVAILABLE
	case "build_route_plan_snapshot.context":
		return failure.GetCode() == pb.ErrorCode_ERROR_CODE_CONFLICT
	}
	return false
}

func (e *engine) readDesktopPlan(ctx context.Context, id string) (*pb.BuildRoutePlanSnapshotResponse, error) {
	for read := 0; ; read++ {
		cfg, err := appservice.DefaultService().RuntimeConfig(ctx, model.ListRuntimeConfigRequest{ProfileID: id})
		if err != nil {
			return nil, err
		}
		if cfg.ProfileID != e.profile || cfg.Profile.ContentSHA256 != e.profileHash || cfg.ConfigurationRevision != e.configRevision {
			return nil, errors.New("applied desktop profile is no longer current")
		}
		request := &pb.BuildRoutePlanSnapshotRequest{
			ArtifactSha256: "sha256:" + e.applied.ConfigSha256,
			Context: &pb.RuntimePathPlanningContext{
				ProfileId: id, NetworkContext: e.network.wireContext(),
				ExpectedStateVersion: &pb.StateVersion{Lineage: cfg.StateVersion.Lineage, Generation: cfg.StateVersion.Generation},
			},
		}
		r := callCore(ctx, &pb.ExecuteRequest{Operation: &pb.ExecuteRequest_BuildRoutePlanSnapshot{BuildRoutePlanSnapshot: request}})
		if failure := r.GetError(); failure != nil {
			if read == 0 && ctx.Err() == nil && staleDesktopPlanRead(failure) {
				continue
			}
			return nil, wireFailure{failure}
		}
		return r.GetExecute().GetBuildRoutePlanSnapshot(), nil
	}
}

func (e *engine) buildVerificationContext(ctx context.Context, id string) (*pb.RuntimeTargetVerificationContext, error) {
	plan, err := e.readDesktopPlan(ctx, id)
	if err != nil {
		return nil, err
	}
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
