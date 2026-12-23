//go:build (linux && !android) || windows

package desktophost

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net"
	"net/netip"
	"path/filepath"
	"strconv"
	"sync"
	"time"

	"github.com/metacubex/mihomo/config"
	C "github.com/metacubex/mihomo/constant"
	"github.com/metacubex/mihomo/hub/executor"
	LC "github.com/metacubex/mihomo/listener/config"
	"github.com/metacubex/mihomo/listener/sing_tun"
	"github.com/metacubex/mihomo/tunnel"
	"github.com/metacubex/mihomo/tunnel/statistic"
	"github.com/seanbao/netpilot/internal/appservice"
	pb "github.com/seanbao/netpilot/internal/contract/gen/netpilot/v1"
	"github.com/seanbao/netpilot/internal/model"
	native "github.com/seanbao/netpilot/mobile/mihomo"
	"google.golang.org/protobuf/encoding/protojson"
	"google.golang.org/protobuf/proto"
)

type tunAdapter interface {
	Readiness() tunCapability
	Open(context.Context, LC.Tun) (*tunDevice, error)
}

type tunDNSStatus struct {
	TUNDNSConfigured *bool  `json:"tun_dns_configured,omitempty"`
	TUNDNSWarning    string `json:"tun_dns_warning,omitempty"`
}

type tunDevice struct {
	io.Closer
	dnsMu   sync.RWMutex
	dns     tunDNSStatus
	stopDNS func()
}

func (d *tunDevice) dnsStatus() tunDNSStatus {
	d.dnsMu.RLock()
	defer d.dnsMu.RUnlock()
	return d.dns
}

func (d *tunDevice) Close() error {
	if d.stopDNS != nil {
		d.stopDNS()
	}
	return d.Closer.Close()
}

type tunCapability struct {
	TUNAvailable bool   `json:"tun_available"`
	TUNReason    string `json:"tun_reason"`
}

func newWindowsTUNProbe(checkDLL func() error) func(uint32, bool) tunCapability {
	// Snapshots arrive every second. A rejected load of the same embedded
	// DLL must not repeatedly map the image in the daemon process.
	probe := sync.OnceValue(checkDLL)
	return func(majorVersion uint32, elevated bool) tunCapability {
		switch {
		case majorVersion < 10:
			return tunCapability{TUNReason: "unsupported_platform"}
		case !elevated:
			return tunCapability{TUNReason: "requires_elevation"}
		case probe() != nil:
			return tunCapability{TUNReason: "driver_unavailable"}
		default:
			return tunCapability{TUNAvailable: true, TUNReason: "ready"}
		}
	}
}

type nativeTun struct{ signal func() }

func (adapter nativeTun) Open(ctx context.Context, t LC.Tun) (*tunDevice, error) {
	l, err := sing_tun.New(t, tunnel.Tunnel)
	if err != nil {
		return nil, err
	}
	device := &tunDevice{Closer: l}
	platformWatchTunDNS(ctx, device, l.InterfaceIndex(), l.SystemdResolvedError(), adapter.signal)
	return device, nil
}

type engine struct {
	options                     Options
	tunAdapter                  tunAdapter
	proxy                       systemProxy
	in                          *ingress
	tun                         *tunDevice
	loaded                      bool
	profile, epoch              string
	applied                     *pb.TunnelArtifactIdentity
	started                     time.Time
	selectorRevision            uint64
	network                     networkObservation
	monitor                     desktopMonitor
	profileHash, configRevision string
	probeCancel                 context.CancelFunc
	probeStartup                bool
	lanEnabled                  bool
	lanInterface, lanIPv4       string
	lanLastReason               string
	lanInterfaces               func() []lanInterface
}

var (
	desktopTunIPv4 = netip.MustParsePrefix("198.18.0.1/30")
	desktopTunIPv6 = netip.MustParsePrefix("fdfe:dcba:9876::1/126")
)

func buildCapability() *pb.TunnelArtifactHostExecutionCapability {
	return buildCapabilityFor(platformID())
}

func buildCapabilityFor(platform pb.Platform) *pb.TunnelArtifactHostExecutionCapability {
	return &pb.TunnelArtifactHostExecutionCapability{
		CapabilityId: "netpilot.desktop.mihomo", Revision: 2, Platform: platform,
		IngressMode: pb.TunnelArtifactIngressMode_TUNNEL_ARTIFACT_INGRESS_MODE_TUN,
		Tun: &pb.TunnelArtifactTunExecutionCapability{
			Addresses: []string{desktopTunIPv4.String(), desktopTunIPv6.String()}, Mtu: 1500, Stack: "system",
			DnsCaptureMode: pb.TunnelArtifactDNSCaptureMode_TUNNEL_ARTIFACT_DNS_CAPTURE_MODE_HIJACK,
			DnsAddresses:   []string{desktopTunIPv4.Addr().Next().String(), desktopTunIPv6.Addr().Next().String()},
			AutoRoute:      proto.Bool(true), StrictRoute: proto.Bool(platform == pb.Platform_PLATFORM_WINDOWS),
		},
		RouteAutoDetectInterface: proto.Bool(true),
		RuleSetPolicy:            pb.TunnelArtifactRuleSetPolicy_TUNNEL_ARTIFACT_RULE_SET_POLICY_ENGINE_MANAGED_REMOTE,
		OwnerRuleResolution:      pb.TunnelArtifactOwnerRuleResolution_TUNNEL_ARTIFACT_OWNER_RULE_RESOLUTION_UNAVAILABLE,
	}
}

// The version-one artifact contains a disabled, Host-owned TUN. Only the
// explicitly requested OS adapter may acquire it. YAML cannot add listeners,
// enable forwarding/iptables, expose a controller, or change OS proxy settings.
func parseDesktopConfig(yaml string) (*config.Config, error) {
	return parseDesktopConfigContext(context.Background(), yaml)
}

func parseDesktopConfigContext(ctx context.Context, yaml string) (*config.Config, error) {
	raw, err := config.UnmarshalRawConfig([]byte(yaml))
	if err != nil {
		return nil, err
	}
	if raw.Profile.StoreSelected {
		return nil, errors.New("Mihomo selector cache must be disabled")
	}
	raw.Port, raw.SocksPort, raw.MixedPort, raw.RedirPort, raw.TProxyPort = 0, 0, 0, 0, 0
	raw.AllowLan = false
	raw.BindAddress = "127.0.0.1"
	raw.Listeners, raw.Tunnels = nil, nil
	raw.ShadowSocksConfig, raw.VmessConfig = "", ""
	raw.TuicServer = config.RawTuicServer{}
	raw.IPTables = config.RawIPTables{}
	raw.Tun = config.RawTun{}
	raw.DNS.Listen = ""
	raw.NTP.Enable = false
	raw.GeoAutoUpdate = false
	return config.ParseRawConfigWithContext(ctx, raw)
}

func (h *Coordinator) load(ctx context.Context, id string, smart *bool, policy string, epoch string) error {
	e := &h.engine
	if e.options.TUN && !e.tunAdapter.Readiness().TUNAvailable {
		return failure(pb.ErrorCode_ERROR_CODE_PERMISSION_DENIED, "TUN requires a supported driver and network administration privileges")
	}
	h.mu.Unlock()
	candidate, err := prepareDesktopLoad(ctx, id, smart, policy)
	h.mu.Lock()
	if ctx.Err() != nil {
		return ctx.Err()
	}
	if err != nil {
		return err
	}
	return h.applyDesktopArtifact(ctx, id, candidate.smart, candidate.policy, epoch, candidate.runtime, candidate.artifact)
}

type desktopLoad struct {
	smart    *bool
	policy   string
	runtime  *model.RuntimeConfig
	artifact *pb.PrepareTunnelArtifactResponse
}

func prepareDesktopLoad(ctx context.Context, id string, smart *bool, policy string) (*desktopLoad, error) {
	list, err := appservice.DefaultService().ListProfiles(ctx)
	if err != nil {
		return nil, err
	}
	if id == "" || list.ActiveProfileID != id {
		return nil, errors.New("start requires the active Core profile")
	}
	st, err := appservice.DefaultService().RuntimeConfig(ctx, model.ListRuntimeConfigRequest{ProfileID: id})
	if err != nil {
		return nil, err
	}
	// OP212 can carry both an original preference and a policy expectation.
	// OP109 takes exactly the fence belonging to the current Core authority.
	if bundle := st.RoutingPolicy; bundle != nil && bundle.MigrationState == model.RoutingPolicyMigrationAdopted {
		if policy != "" && policy != bundle.PolicySHA256 {
			return nil, conflict("the expected routing policy changed")
		}
		policy, smart = bundle.PolicySHA256, nil
	} else if policy != "" {
		return nil, conflict("this profile has no adopted routing policy")
	}
	artifact := &pb.PrepareTunnelArtifactRequest{
		ProfileId: id, MinimumStateVersion: &pb.StateVersion{Lineage: st.StateVersion.Lineage, Generation: st.StateVersion.Generation},
		Target: pb.TunnelArtifactTarget_TUNNEL_ARTIFACT_TARGET_MIHOMO, HostExecutionCapability: buildCapability(),
		SmartRouting: smart, ExpectedPolicySha256: policy,
	}
	r := callCore(ctx, &pb.ExecuteRequest{Operation: &pb.ExecuteRequest_PrepareTunnelArtifact{PrepareTunnelArtifact: artifact}})
	if r.GetError() != nil {
		return nil, wireFailure{r.GetError()}
	}
	a := r.GetExecute().GetPrepareTunnelArtifact()
	if a == nil {
		return nil, errors.New("missing Core artifact")
	}
	return &desktopLoad{smart, policy, st, a}, nil
}

func (h *Coordinator) applyDesktopArtifact(ctx context.Context, id string, smart *bool, policy, epoch string,
	st *model.RuntimeConfig, a *pb.PrepareTunnelArtifactResponse) (err error) {
	e := &h.engine
	h.mu.Unlock()
	cfg, err := prepareDesktopConfig(ctx, a.ConfigYaml)
	h.mu.Lock()
	if err != nil {
		return err
	}
	// Closing the cancellation window and testing the context under the same
	// lock keeps an accepted cancellation ahead of native publication.
	h.endLoadCancellation()
	if err := ctx.Err(); err != nil {
		return errors.Join(err, executor.DiscardConfig(cfg))
	}
	reloading := e.in != nil
	if !reloading {
		e.in, err = newIngress(net.JoinHostPort("127.0.0.1", strconv.Itoa(e.options.MixedPort)))
		if err != nil {
			return errors.Join(err, executor.DiscardConfig(cfg))
		}
	}
	// Any failure after publication retires every owned resource. A failed
	// pre-publication reload retains the old engine, listener and selectors.
	published := false
	defer func() {
		if err != nil && (!reloading || published) {
			err = errors.Join(err, h.stop(ctx))
		}
	}()
	if err = native.ApplyDesktopConfig(cfg); err != nil {
		if executor.IsPostPublishError(err) {
			e.loaded = true
			published = true
		}
		return errors.New("Mihomo configuration apply failed")
	}
	if reloading {
		e.stopLanSharing()
		if e.probeCancel != nil {
			e.probeCancel()
		}
	}
	published = true
	e.loaded = true
	overrides := map[string]string{}
	if st.SelectorOverrides != nil {
		for _, s := range st.SelectorOverrides.Selections {
			overrides[s.GroupName] = s.SelectedMember
		}
		e.selectorRevision = st.SelectorOverrides.ControlRevision
	} else {
		e.selectorRevision = 0
	}
	b, _ := json.Marshal(overrides)
	if _, err = native.ApplyInitialSelectorOverridesJSON(string(b)); err != nil {
		return err
	}
	if _, err = tunnel.CaptureRouteAuthorityCatalog(); err != nil {
		return err
	}
	if e.options.TUN && e.tun == nil {
		if err = e.openTUN(ctx); err != nil {
			return errors.New("could not open desktop TUN")
		}
	}
	if err = native.BindDesktopIngress(e.in, a.ConfigYaml, epoch, "sha256:"+a.ConfigHash); err != nil {
		return err
	}
	if !reloading {
		if err = e.in.openUDP(); err != nil {
			return err
		}
	}
	e.epoch, e.profile = epoch, id
	e.profileHash, e.configRevision = a.ProfileContentSha256, a.ConfigurationRevision
	e.monitor = desktopMonitor{started: time.Now()}
	if evidence := a.GetRoutingPolicyEvidence(); evidence != nil {
		smart = evidence.DynamicRulesEnabled
	}
	e.applied = &pb.TunnelArtifactIdentity{ConfigSha256: a.ConfigHash, SourceStateVersion: a.SourceStateVersion, SmartRouting: smart, RoutingPolicySha256: policy}
	e.network = networkObservation{}
	e.refreshPlan(ctx)
	if !reloading {
		e.started = time.Now()
		close(e.in.ready)
		if e.options.SystemProxy {
			// The OS can send requests as soon as the first setting is
			// published, including during an elevated session restart.
			addr, err := net.ResolveTCPAddr("tcp4", e.in.listener.Address())
			if err != nil {
				return err
			}
			return h.enableSessionProxy(ctx, addr)
		}
	}
	return nil
}

func prepareDesktopConfig(ctx context.Context, yaml string) (*config.Config, error) {
	cfg, err := parseDesktopConfigContext(ctx, yaml)
	if err != nil {
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		return nil, errors.New("Mihomo could not parse the Core artifact")
	}
	if _, err := tunnel.CountRouteAuthorityRules(cfg.Rules, cfg.SubRules); err != nil {
		return nil, errors.Join(err, executor.DiscardConfig(cfg))
	}
	if err := executor.PrepareConfig(ctx, cfg); err != nil {
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		return nil, errors.New("Mihomo provider preparation failed")
	}
	return cfg, nil
}

// Route authority is bound to e.in and the loaded artifact. The optional OS
// listener uses that same tunnel and owns only its device, routes and monitors.
func (e *engine) openTUN(ctx context.Context) error {
	c := buildCapability()
	device, err := e.tunAdapter.Open(ctx, LC.Tun{
		Enable: true, Stack: C.TunSystem, Device: "NetPilot", MTU: c.Tun.Mtu,
		AutoRoute: c.Tun.GetAutoRoute(), StrictRoute: c.Tun.GetStrictRoute(),
		AutoDetectInterface: c.GetRouteAutoDetectInterface(),
		Inet4Address:        []netip.Prefix{desktopTunIPv4},
		Inet6Address:        []netip.Prefix{desktopTunIPv6},
		DNSHijack:           []string{"any:53"},
	})
	if err != nil {
		return errors.New("open_failed")
	}
	// Open owns the routes until this commit point under Coordinator.mu.
	if err := ctx.Err(); err != nil {
		return errors.Join(err, device.Close())
	}
	e.tun = device
	return nil
}

func (h *Coordinator) stop(ctx context.Context) error {
	proxyErr := h.restoreSystemProxy(false)
	return errors.Join(proxyErr, h.retireSession(ctx))
}

func (h *Coordinator) retireSession(ctx context.Context) error {
	e := &h.engine
	e.stopLanSharing()
	if e.probeCancel != nil {
		e.probeCancel()
	}
	if e.in == nil && !e.loaded {
		h.flushConnectionReports(ctx)
		return h.preserveConnectionReports()
	}
	var cleanup error
	if e.in != nil {
		cleanup = e.in.Close()
		e.in = nil
	}
	if e.tun != nil {
		cleanup = errors.Join(cleanup, e.tun.Close())
		e.tun = nil
	}
	tunnel.CloseRouteScopedUDPAssociations()
	statistic.DefaultManager.Range(func(t statistic.Tracker) bool { _ = t.Close(); return true })
	// Trackers have now published their terminal counters. Capture even when an
	// earlier batch is still awaiting its receipt, before retiring its owner.
	if e.applied != nil && h.state.Cursor != nil {
		h.captureConnections()
		h.flushConnectionReports(ctx)
		h.reportNativeObservations(ctx)
	}
	cleanup = errors.Join(cleanup, h.preserveConnectionReports())
	native.RetireDesktopIngress()
	if e.loaded {
		cfg, err := config.Parse(nil)
		if err == nil {
			err = executor.ApplyConfig(cfg, true)
		}
		cleanup = errors.Join(cleanup, err)
		e.loaded = err != nil
	}
	statistic.DefaultManager.ResetStatistic()
	statistic.DefaultManager.ResetNodeTraffic()
	statistic.DefaultManager.ResetRecentlyClosed()
	e.applied = nil
	e.epoch, e.profile = "", ""
	e.network = networkObservation{}
	return cleanup
}

func (e *engine) readSelectors(q *pb.ReadLiveSelectorGroupsRequest) (*pb.ReadLiveSelectorGroupsResponse, error) {
	if e.in == nil {
		return &pb.ReadLiveSelectorGroupsResponse{}, nil
	}
	if q.GetProfileId() != "" && q.GetProfileId() != e.profile {
		return nil, errors.New("profile does not own the running listener")
	}
	data, err := native.ReadLiveSelectorGroupsJSON(e.epoch)
	if err != nil {
		return nil, err
	}
	result := new(pb.ReadLiveSelectorGroupsResponse)
	err = protojson.Unmarshal([]byte(data), result)
	return result, err
}

func (e *engine) selectGroup(q *pb.SetSelectorGroupSelectionRequest, receipt *pb.SetSelectorGroupSelectionResponse) error {
	if e.in == nil || e.profile != q.ProfileId || receipt.ControlRevision <= e.selectorRevision {
		return nil
	}
	var group, member string
	if s := q.GetSelect(); s != nil {
		group, member = s.GroupName, s.MemberName
	} else if reset := q.GetResetGroup(); reset != nil {
		group = reset.GroupName
	}
	_, err := native.ApplySelectorGroupSelectionJSON(e.epoch, group, member, q.GetResetGroup() != nil, q.GetResetAll() != nil, q.GetCloseExistingConnections())
	if err == nil {
		e.selectorRevision = receipt.ControlRevision
		e.network.verification = nil
		e.network.nextAttempt = time.Time{}
	}
	return err
}

func configureEngine(dataDir string) error {
	home := filepath.Join(dataDir, "mihomo")
	if err := privateDirectory(home); err != nil {
		return err
	}
	C.SetHomeDir(home)
	C.SetConfig(filepath.Join(home, "config.yaml"))
	return nil
}
