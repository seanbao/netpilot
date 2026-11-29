package executor

import (
	"context"
	"errors"
	"fmt"
	"net"
	"net/netip"
	"os"
	"reflect"
	"runtime"
	"strconv"
	"sync"
	"time"

	"github.com/metacubex/mihomo/adapter"
	"github.com/metacubex/mihomo/adapter/inbound"
	"github.com/metacubex/mihomo/adapter/outboundgroup"
	"github.com/metacubex/mihomo/common/ruleauthority"
	"github.com/metacubex/mihomo/component/auth"
	"github.com/metacubex/mihomo/component/ca"
	"github.com/metacubex/mihomo/component/dialer"
	"github.com/metacubex/mihomo/component/geodata"
	mihomoHttp "github.com/metacubex/mihomo/component/http"
	"github.com/metacubex/mihomo/component/iface"
	"github.com/metacubex/mihomo/component/keepalive"
	"github.com/metacubex/mihomo/component/profile"
	"github.com/metacubex/mihomo/component/profile/cachefile"
	"github.com/metacubex/mihomo/component/proxydialer"
	"github.com/metacubex/mihomo/component/resolver"
	"github.com/metacubex/mihomo/component/resource"
	"github.com/metacubex/mihomo/component/sniffer"
	"github.com/metacubex/mihomo/component/trie"
	"github.com/metacubex/mihomo/component/updater"
	"github.com/metacubex/mihomo/config"
	C "github.com/metacubex/mihomo/constant"
	P "github.com/metacubex/mihomo/constant/provider"
	"github.com/metacubex/mihomo/dns"
	"github.com/metacubex/mihomo/listener"
	authStore "github.com/metacubex/mihomo/listener/auth"
	LC "github.com/metacubex/mihomo/listener/config"
	"github.com/metacubex/mihomo/listener/inner"
	"github.com/metacubex/mihomo/listener/tproxy"
	"github.com/metacubex/mihomo/log"
	"github.com/metacubex/mihomo/ntp/ntp"
	"github.com/metacubex/mihomo/tunnel"
)

var mux sync.Mutex

type PostPublishError struct {
	cause error
}

func (e *PostPublishError) Error() string {
	return e.cause.Error()
}

func (e *PostPublishError) Unwrap() error {
	return e.cause
}

func NewPostPublishError(cause error) error {
	if cause == nil {
		return nil
	}
	return &PostPublishError{cause: cause}
}

func IsPostPublishError(err error) bool {
	var target *PostPublishError
	return errors.As(err, &target)
}

func readConfig(path string) ([]byte, error) {
	if _, err := os.Stat(path); os.IsNotExist(err) {
		return nil, err
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}

	if len(data) == 0 {
		return nil, fmt.Errorf("configuration file %s is empty", path)
	}

	return data, err
}

// Parse config with default config path
func Parse() (*config.Config, error) {
	return ParseWithPath(C.Path.Config())
}

// ParseWithPath parse config with custom config path
func ParseWithPath(path string) (*config.Config, error) {
	buf, err := readConfig(path)
	if err != nil {
		return nil, err
	}

	return ParseWithBytes(buf)
}

// ParseWithBytes config with buffer
func ParseWithBytes(buf []byte) (*config.Config, error) {
	return config.Parse(buf)
}

// ApplyConfig dispatch configure to all parts without ExternalController.
//
// Provider initialization is part of applying a usable configuration. Returning
// success while an initial proxy or rule provider failed leaves the controller
// reachable but the data plane incomplete, so propagate those failures to the
// embedding Host instead of only logging them.
func ApplyConfig(cfg *config.Config, force bool) error {
	mux.Lock()
	defer mux.Unlock()

	previousProxyProviders := tunnel.Providers()
	previousRuleProviders := tunnel.RuleProviders()

	// Provider initialization may read a local cache or synchronously fetch its first payload.
	// Complete that fallible work before suspending traffic or publishing any part of cfg into the
	// process-wide engine. Otherwise a failed reload leaves the Host on the old artifact while
	// Mihomo has already installed part of the replacement configuration.
	if err := initializeProvidersReplacing(
		context.Background(), cfg,
		previousProxyProviders,
		previousRuleProviders,
	); err != nil {
		return err
	}
	geoPublication, err := cfg.Geodata.PreparePublish()
	if err != nil {
		return errors.Join(err,
			closeProviders(providersWithoutOwners(cfg.RuleProviders, previousRuleProviders)),
			closeProviders(providersWithoutOwners(cfg.Providers, previousProxyProviders)),
		)
	}
	defer geoPublication.Close()
	for _, provider := range cfg.Providers {
		if err = geoPublication.PrepareProviderEffects(provider); err != nil {
			break
		}
	}
	if err == nil {
		for _, provider := range cfg.RuleProviders {
			if err = geoPublication.PrepareProviderEffects(provider); err != nil {
				break
			}
		}
	}
	if err != nil {
		return errors.Join(err, closeProviders(providersWithoutOwners(cfg.RuleProviders, previousRuleProviders)), closeProviders(providersWithoutOwners(cfg.Providers, previousProxyProviders)))
	}

	// Keep the independently published tables/mode under one unstable epoch.
	var endAuthorityChange func()
	defer func() {
		if endAuthorityChange != nil {
			endAuthorityChange()
		}
	}()
	ruleauthority.ControlWriter.Lock()
	err = geoPublication.CommitWithHooksLocked(resource.PublicationHooks{
		BeforeVisible: func() (func(), error) {
			endAuthorityChange = ruleauthority.Begin(ruleauthority.Configuration)
			// Files/KV/owner serialization ends before native Close/setup work.
			// The clock itself holds no lock and stays unstable until that setup
			// has really completed, rather than issuing an early ready source.
			return nil, nil
		},
		Finalize: func() {
			log.SetLevel(cfg.General.LogLevel)
			tunnel.OnSuspend()
			tunnel.SetAndroidOwnerRulesEnabled(cfg.General.AndroidOwnerRules)
			updateExperimental(cfg.Experimental)
			updateUsers(cfg.Users)
			tunnel.UpdateProxiesLocked(cfg.Proxies, cfg.Providers)
			tunnel.UpdateRulesLocked(cfg.Rules, cfg.SubRules, cfg.RuleProviders)
			updateSniffer(cfg.Sniffer)
			updateHosts(cfg.Hosts)
			updateGeneral(cfg.General, true)
		},
	})
	ruleauthority.ControlWriter.Unlock()
	if err != nil {
		if endAuthorityChange != nil {
			endAuthorityChange()
		}
		// Visible file publication began under a new epoch. Rollback restores
		// the files/tables, but cannot resurrect the withdrawn old authority.
		return errors.Join(err,
			closeProviders(providersWithoutOwners(cfg.RuleProviders, previousRuleProviders)),
			closeProviders(providersWithoutOwners(cfg.Providers, previousProxyProviders)),
		)
	}
	// Listener/Tun/DNS/NTP setup may close native services or perform I/O. The
	// resource writer is released before that work; its source remains unstable
	// new admission remains suspended until setup is complete.
	ca.ResetCertificate()
	for _, c := range cfg.TLS.CustomTrustCert {
		if err := ca.AddCertificate(c); err != nil {
			log.Warnln("%s\nadd error: %s", c, err.Error())
		}
	}
	updateNTP(cfg.NTP)
	updateDNS(cfg.DNS, cfg.General.IPv6)
	updateListeners(cfg.General, cfg.Listeners, force)
	updateTun(cfg.General)
	updateIPTables(cfg)
	updateTunnels(cfg.Tunnels)
	tunnel.OnInnerLoading()
	initInnerTcp()
	updateProfile(cfg)
	resolver.ResetConnection()
	tunnel.OnRunning()
	if endAuthorityChange != nil {
		endAuthorityChange()
	}
	updateUpdater(cfg)
	// The replacement owns reused provider instances. Every other previous
	// owner must synchronously stop its fetch and health-check producers before
	// ApplyConfig can report completion to an embedding shutdown sequence.
	retirementErr := errors.Join(
		closeRetiredProviders(previousRuleProviders, cfg.RuleProviders),
		closeRetiredProviders(previousProxyProviders, cfg.Providers),
	)
	retirementErr = errors.Join(retirementErr,
		startPublishedProviders(providersWithoutOwners(cfg.Providers, previousProxyProviders)),
		startPublishedProviders(providersWithoutOwners(cfg.RuleProviders, previousRuleProviders)),
	)
	runtime.GC()
	return NewPostPublishError(retirementErr)
}

func startPublishedProviders[T P.Provider](providers map[string]T) error {
	var failures []error
	for _, provider := range providers {
		if starter, ok := any(provider).(interface{ StartPublished() error }); ok {
			if err := starter.StartPublished(); err != nil {
				failures = append(failures, fmt.Errorf("start published provider %q: %w", provider.Name(), err))
			}
		}
	}
	return errors.Join(failures...)
}

func initInnerTcp() {
	inner.New(tunnel.Tunnel)
}

func GetGeneral() *config.General {
	ports := listener.GetPorts()
	var authenticator []string
	if auth := authStore.Default.Authenticator(); auth != nil {
		authenticator = auth.Users()
	}

	general := &config.General{
		Inbound: config.Inbound{
			Port:              ports.Port,
			SocksPort:         ports.SocksPort,
			RedirPort:         ports.RedirPort,
			TProxyPort:        ports.TProxyPort,
			MixedPort:         ports.MixedPort,
			Tun:               listener.GetTunConf(),
			TuicServer:        listener.GetTuicConf(),
			ShadowSocksConfig: ports.ShadowSocksConfig,
			VmessConfig:       ports.VmessConfig,
			Authentication:    authenticator,
			SkipAuthPrefixes:  inbound.SkipAuthPrefixes(),
			LanAllowedIPs:     inbound.AllowedIPs(),
			LanDisAllowedIPs:  inbound.DisAllowedIPs(),
			AllowLan:          listener.AllowLan(),
			BindAddress:       listener.BindAddress(),
			InboundTfo:        inbound.Tfo(),
			InboundMPTCP:      inbound.MPTCP(),
		},
		Mode:         tunnel.Mode(),
		UnifiedDelay: adapter.UnifiedDelay.Load(),
		LogLevel:     log.Level(),
		IPv6:         !resolver.DisableIPv6,
		Interface:    dialer.DefaultInterface.Load(),
		RoutingMark:  int(dialer.DefaultRoutingMark.Load()),
		GeoXUrl: config.GeoXUrl{
			GeoIp:   geodata.GeoIpUrl(),
			Mmdb:    geodata.MmdbUrl(),
			ASN:     geodata.ASNUrl(),
			GeoSite: geodata.GeoSiteUrl(),
		},
		GeoAutoUpdate:     updater.GeoAutoUpdate(),
		GeoUpdateInterval: updater.GeoUpdateInterval(),
		GeodataMode:       geodata.GeodataMode(),
		GeodataLoader:     geodata.LoaderName(),
		GeositeMatcher:    geodata.SiteMatcherName(),
		TCPConcurrent:     dialer.GetTcpConcurrent(),
		FindProcessMode:   tunnel.FindProcessMode(),
		Sniffing:          tunnel.IsSniffing(),
		GlobalUA:          mihomoHttp.UA(),
		ETagSupport:       resource.ETag(),
		KeepAliveInterval: int(keepalive.KeepAliveInterval() / time.Second),
		KeepAliveIdle:     int(keepalive.KeepAliveIdle() / time.Second),
		DisableKeepAlive:  keepalive.DisableKeepAlive(),
	}

	return general
}

func updateListeners(general *config.General, listeners map[string]C.InboundListener, force bool) {
	listener.PatchInboundListeners(listeners, tunnel.Tunnel, true)
	if !force {
		return
	}

	allowLan := general.AllowLan
	listener.SetAllowLan(allowLan)
	inbound.SetSkipAuthPrefixes(general.SkipAuthPrefixes)
	inbound.SetAllowedIPs(general.LanAllowedIPs)
	inbound.SetDisAllowedIPs(general.LanDisAllowedIPs)

	bindAddress := general.BindAddress
	listener.SetBindAddress(bindAddress)
	listener.ReCreateHTTP(general.Port, tunnel.Tunnel)
	listener.ReCreateSocks(general.SocksPort, tunnel.Tunnel)
	listener.ReCreateRedir(general.RedirPort, tunnel.Tunnel)
	listener.ReCreateTProxy(general.TProxyPort, tunnel.Tunnel)
	listener.ReCreateMixed(general.MixedPort, tunnel.Tunnel)
	listener.ReCreateShadowSocks(general.ShadowSocksConfig, tunnel.Tunnel)
	listener.ReCreateVmess(general.VmessConfig, tunnel.Tunnel)
	listener.ReCreateTuic(general.TuicServer, tunnel.Tunnel)
}

func updateTun(general *config.General) {
	listener.ReCreateTun(general.Tun, tunnel.Tunnel)
}

func updateExperimental(c *config.Experimental) {
	if c.QUICGoDisableGSO {
		_ = os.Setenv("QUIC_GO_DISABLE_GSO", strconv.FormatBool(true))
	}
	if c.QUICGoDisableECN {
		_ = os.Setenv("QUIC_GO_DISABLE_ECN", strconv.FormatBool(true))
	}
	resolver.SetIP4PEnable(c.IP4PEnable)
}

func updateNTP(c *config.NTP) {
	if c.Enable {
		ntp.ReCreateNTPService(
			net.JoinHostPort(c.Server, strconv.Itoa(c.Port)),
			time.Duration(c.Interval),
			c.DialerProxy,
			tunnel.Tunnel,
			c.WriteToSystem,
		)
	} else {
		ntp.ReCreateNTPService("", 0, "", nil, false)
	}
}

func configuredResolvers(c *config.DNS, ipv6 bool) dns.Resolvers {
	return dns.NewResolver(dns.Config{
		Main:                 c.NameServer,
		Fallback:             c.Fallback,
		IPv6:                 ipv6,
		IPv6Timeout:          c.IPv6Timeout,
		FallbackIPFilter:     c.FallbackIPFilter,
		FallbackDomainFilter: c.FallbackDomainFilter,
		FallbackLazyQuery:    c.FallbackLazyQuery,
		Default:              c.DefaultNameserver,
		Policy:               c.NameServerPolicy,
		ProxyServer:          c.ProxyServerNameserver,
		ProxyServerPolicy:    c.ProxyServerPolicy,
		DirectServer:         c.DirectNameServer,
		DirectFollowPolicy:   c.DirectFollowPolicy,
		CacheAlgorithm:       c.CacheAlgorithm,
		CacheMaxSize:         c.CacheMaxSize,
	})
}

func updateDNS(c *config.DNS, generalIPv6 bool) {
	if !c.Enable {
		resolver.DefaultResolver = nil
		resolver.DefaultHostMapper = nil
		resolver.DefaultService = nil
		resolver.ProxyServerHostResolver = nil
		resolver.DirectHostResolver = nil
		dns.ReCreateServer("", nil, nil)
		return
	}

	ipv6 := c.IPv6 && generalIPv6
	r := configuredResolvers(c, ipv6)
	m := dns.NewEnhancer(dns.EnhancerConfig{
		IPv6:          ipv6,
		EnhancedMode:  c.EnhancedMode,
		FakeIPPool:    c.FakeIPPool,
		FakeIPPool6:   c.FakeIPPool6,
		FakeIPSkipper: c.FakeIPSkipper,
		FakeIPTTL:     c.FakeIPTTL,
		UseHosts:      c.UseHosts,
	})

	// reuse cache of old host mapper
	if old := resolver.DefaultHostMapper; old != nil {
		m.PatchFrom(old.(*dns.ResolverEnhancer))
	}

	s := dns.NewService(r, m)

	resolver.DefaultResolver = r
	resolver.DefaultHostMapper = m
	resolver.DefaultService = s
	resolver.UseSystemHosts = c.UseSystemHosts

	if r.ProxyResolver.Invalid() {
		resolver.ProxyServerHostResolver = r.ProxyResolver
	} else {
		resolver.ProxyServerHostResolver = r.Resolver
	}

	if r.DirectResolver.Invalid() {
		resolver.DirectHostResolver = r.DirectResolver
	} else {
		resolver.DirectHostResolver = r.Resolver
	}

	lc := inbound.NewListenConfig()
	lc.SetRouteMark(c.ListenRoutingMark)
	dns.ReCreateServer(c.Listen, lc, s)
}

func updateHosts(tree *trie.DomainTrie[resolver.HostValue]) {
	resolver.DefaultHosts = resolver.NewHosts(tree)
}

func updateProxies(proxies map[string]C.Proxy, providers map[string]P.ProxyProvider) {
	tunnel.UpdateProxies(proxies, providers)
}

func updateRules(rules []C.Rule, subRules map[string][]C.Rule, ruleProviders map[string]P.RuleProvider) {
	tunnel.UpdateRules(rules, subRules, ruleProviders)
}

func loadProvider[T P.Provider](ctx context.Context, providers map[string]T) error {
	var (
		failuresMu sync.Mutex
		failures   []error
	)
	load := func(pv T) {
		name := pv.Name()
		if pv.VehicleType() == P.Compatible {
			log.Infoln("Start initial compatible provider %s", name)
		} else {
			log.Infoln("Start initial provider %s", name)
		}

		err := ctx.Err()
		if err == nil {
			if candidate, ok := any(pv).(interface{ InitialContext(context.Context) error }); ok {
				err = candidate.InitialContext(ctx)
			} else {
				err = pv.Initial()
			}
		}
		if err != nil {
			failuresMu.Lock()
			failures = append(failures, fmt.Errorf("initial provider %q: %w", name, err))
			failuresMu.Unlock()
			switch pv.Type() {
			case P.Proxy:
				{
					log.Errorln("initial proxy provider %s error: %v", name, err)
				}
			case P.Rule:
				{
					log.Errorln("initial rule provider %s error: %v", name, err)
				}
			}
		}
	}

	wg := sync.WaitGroup{}
	ch := make(chan struct{}, concurrentCount)
	for _, pv := range providers {
		if p, ok := any(pv).(interface{ Initialized() bool }); ok && p.Initialized() {
			continue
		}
		pv := pv
		select {
		case <-ctx.Done():
			wg.Wait()
			return errors.Join(ctx.Err(), errors.Join(failures...))
		case ch <- struct{}{}:
		}
		wg.Add(1)
		go func() {
			defer func() { <-ch; wg.Done() }()
			load(pv)
		}()
	}
	wg.Wait()
	return errors.Join(failures...)
}

// PrepareConfig warms a freshly parsed candidate without publishing listeners,
// providers or resource effects. Its fetchers retain the accepted bytes and
// parsed contents for the normal ApplyConfig publication path.
func PrepareConfig(ctx context.Context, cfg *config.Config) error {
	return initializeProvidersReplacing(ctx, cfg, tunnel.Providers(), tunnel.RuleProviders())
}

// DiscardConfig releases the resources of an unpublished candidate.
func DiscardConfig(cfg *config.Config) error {
	return errors.Join(closeProviders(providersWithoutOwners(cfg.RuleProviders, tunnel.RuleProviders())),
		closeProviders(providersWithoutOwners(cfg.Providers, tunnel.Providers())))
}

func initializeProvidersReplacing(ctx context.Context, cfg *config.Config,
	retainedProxyProviders map[string]P.ProxyProvider, retainedRuleProviders map[string]P.RuleProvider,
) error {
	proxies, proxyProviders, ruleProviders := cfg.Proxies, cfg.Providers, cfg.RuleProviders
	ownedProxyProviders := providersWithoutOwners(proxyProviders, retainedProxyProviders)
	ownedRuleProviders := providersWithoutOwners(ruleProviders, retainedRuleProviders)
	initializationErr := errors.Join(
		bindProviderProxyDialers(proxies, ownedProxyProviders),
		bindProviderProxyDialers(proxies, ownedRuleProviders),
	)
	if initializationErr == nil && (needsHTTPBootstrap(ownedProxyProviders) || needsHTTPBootstrap(ownedRuleProviders)) {
		var release func()
		ctx, release, initializationErr = bootstrapContext(ctx, cfg)
		if initializationErr == nil {
			defer release()
		}
	}
	var waves []map[string]P.ProxyProvider
	if initializationErr == nil {
		waves, initializationErr = providerWaves(proxies, ownedProxyProviders)
	}
	for _, wave := range waves {
		if initializationErr = loadProvider(ctx, wave); initializationErr != nil {
			break
		}
	}
	if initializationErr == nil {
		initializationErr = loadProvider(ctx, ownedRuleProviders)
	}
	if initializationErr == nil {
		initializationErr = ctx.Err()
	}
	if initializationErr == nil {
		return nil
	}
	return errors.Join(
		initializationErr,
		closeProviders(ownedRuleProviders),
		closeProviders(ownedProxyProviders),
	)
}

type providerWithVehicle interface {
	Vehicle() P.Vehicle
}

type proxyDialerVehicle interface {
	SetProxyDialer(C.Dialer)
}

func bindProviderProxyDialers[T P.Provider](
	proxies map[string]C.Proxy,
	providers map[string]T,
) error {
	var failures []error
	for name, provider := range providers {
		withVehicle, ok := any(provider).(providerWithVehicle)
		if !ok {
			continue
		}
		vehicle := withVehicle.Vehicle()
		proxyName := vehicle.Proxy()
		if proxyName == "" {
			continue
		}
		proxy, ok := proxies[proxyName]
		if !ok {
			failures = append(
				failures,
				fmt.Errorf("provider %q references unavailable candidate proxy %q", name, proxyName),
			)
			continue
		}
		dialerVehicle, ok := vehicle.(proxyDialerVehicle)
		if !ok {
			failures = append(
				failures,
				fmt.Errorf("provider %q vehicle does not support candidate proxy bootstrap", name),
			)
			continue
		}
		dialerVehicle.SetProxyDialer(proxydialer.New(proxy, true))
	}
	return errors.Join(failures...)
}

func closeProviders[T P.Provider](providers map[string]T) error {
	var failures []error
	for _, provider := range providersWithoutOwners(providers, nil) {
		closer, ok := any(provider).(interface{ Close() error })
		if !ok {
			continue
		}
		if err := closer.Close(); err != nil {
			failures = append(
				failures,
				fmt.Errorf("close rejected provider %q: %w", provider.Name(), err),
			)
		}
	}
	return errors.Join(failures...)
}

func closeRetiredProviders[T P.Provider](published, replacement map[string]T) error {
	return closeProviders(providersWithoutOwners(published, replacement))
}

func providersWithoutOwners[T P.Provider](providers, retained map[string]T) map[string]T {
	result := make(map[string]T, len(providers))
	for name, provider := range providers {
		if containsProviderOwner(retained, provider) || containsProviderOwner(result, provider) {
			continue
		}
		result[name] = provider
	}
	return result
}

func containsProviderOwner[T P.Provider](providers map[string]T, target T) bool {
	for _, provider := range providers {
		if sameProviderOwner(provider, target) {
			return true
		}
	}
	return false
}

func sameProviderOwner(left, right any) bool {
	if left == nil || right == nil {
		return left == nil && right == nil
	}

	leftValue := reflect.ValueOf(left)
	rightValue := reflect.ValueOf(right)
	if leftValue.Type() != rightValue.Type() {
		return false
	}
	if leftValue.Kind() == reflect.Pointer {
		return leftValue.Pointer() == rightValue.Pointer()
	}
	if leftValue.Type().Comparable() {
		return leftValue.Interface() == rightValue.Interface()
	}
	return false
}

func updateSniffer(snifferConfig *sniffer.Config) {
	dispatcher, err := sniffer.NewDispatcher(snifferConfig)
	if err != nil {
		log.Warnln("initial sniffer failed, err:%v", err)
	}

	tunnel.UpdateSniffer(dispatcher)

	if snifferConfig.Enable {
		log.Infoln("Sniffer is loaded and working")
	} else {
		log.Infoln("Sniffer is closed")
	}
}

func updateTunnels(tunnels []LC.Tunnel) {
	listener.PatchTunnel(tunnels, tunnel.Tunnel)
}

func updateUpdater(cfg *config.Config) {
	general := cfg.General
	updater.SetGeoAutoUpdate(general.GeoAutoUpdate)
	updater.SetGeoUpdateInterval(general.GeoUpdateInterval)

	controller := cfg.Controller
	updater.DefaultUiUpdater = updater.NewUiUpdater(controller.ExternalUI, controller.ExternalUIURL, controller.ExternalUIName)
	updater.DefaultUiUpdater.AutoDownloadUI()
}

func updateGeneral(general *config.General, logging bool) {
	tunnel.SetMode(general.Mode)
	tunnel.SetFindProcessMode(general.FindProcessMode)
	resolver.DisableIPv6 = !general.IPv6

	dialer.SetTcpConcurrent(general.TCPConcurrent)
	if logging && general.TCPConcurrent {
		log.Infoln("Use tcp concurrent")
	}

	inbound.SetTfo(general.InboundTfo)
	inbound.SetMPTCP(general.InboundMPTCP)

	keepalive.SetKeepAliveIdle(time.Duration(general.KeepAliveIdle) * time.Second)
	keepalive.SetKeepAliveInterval(time.Duration(general.KeepAliveInterval) * time.Second)
	keepalive.SetDisableKeepAlive(general.DisableKeepAlive)

	adapter.UnifiedDelay.Store(general.UnifiedDelay)

	dialer.DefaultInterface.Store(general.Interface)
	dialer.DefaultRoutingMark.Store(int32(general.RoutingMark))
	if logging && general.RoutingMark > 0 {
		log.Infoln("Use routing mark: %#x", general.RoutingMark)
	}

	iface.FlushCache()
	updateGeneralParsingResources(general)
}

// Called only by actual general application, never candidate parsing.
func updateGeneralParsingResources(general *config.General) {
	geodata.SetGeodataMode(general.GeodataMode)
	geodata.SetLoader(general.GeodataLoader)
	geodata.SetSiteMatcher(general.GeositeMatcher)
	geodata.SetGeoIpUrl(general.GeoXUrl.GeoIp)
	geodata.SetGeoSiteUrl(general.GeoXUrl.GeoSite)
	geodata.SetMmdbUrl(general.GeoXUrl.Mmdb)
	geodata.SetASNUrl(general.GeoXUrl.ASN)
	updateGeneralHTTPResources(general)
}

func updateGeneralHTTPResources(general *config.General) {
	mihomoHttp.SetUA(general.GlobalUA)
	resource.SetETag(general.ETagSupport)
}

func updateUsers(users []auth.AuthUser) {
	authenticator := auth.NewAuthenticator(users)
	authStore.Default.SetAuthenticator(authenticator)
	if authenticator != nil {
		log.Infoln("Authentication of local server updated")
	}
}

func updateProfile(cfg *config.Config) {
	profileCfg := cfg.Profile

	profile.StoreSelected.Store(profileCfg.StoreSelected)
	if profileCfg.StoreSelected {
		patchSelectGroup(cfg.Proxies)
	}
}

func patchSelectGroup(proxies map[string]C.Proxy) {
	mapping := cachefile.Cache().SelectedMap()
	if mapping == nil {
		return
	}

	for name, outbound := range proxies {
		selector, ok := outbound.Adapter().(outboundgroup.SelectAble)
		if !ok {
			continue
		}

		selected, exist := mapping[name]
		if !exist {
			continue
		}

		selector.ForceSet(selected)
	}
}

func updateIPTables(cfg *config.Config) {
	tproxy.CleanupTProxyIPTables()

	iptables := cfg.IPTables
	if runtime.GOOS != "linux" || !iptables.Enable {
		return
	}

	var err error
	defer func() {
		if err != nil {
			log.Errorln("[IPTABLES] setting iptables failed: %s", err.Error())
			os.Exit(2)
		}
	}()

	if cfg.General.Tun.Enable {
		err = fmt.Errorf("when tun is enabled, iptables cannot be set automatically")
		return
	}

	var (
		inboundInterface = "lo"
		bypass           = iptables.Bypass
		tProxyPort       = cfg.General.TProxyPort
		dnsCfg           = cfg.DNS
		DnsRedirect      = iptables.DnsRedirect

		dnsPort netip.AddrPort
	)

	if tProxyPort == 0 {
		err = fmt.Errorf("tproxy-port must be greater than zero")
		return
	}

	if DnsRedirect {
		if !dnsCfg.Enable {
			err = fmt.Errorf("DNS server must be enable")
			return
		}

		dnsPort, err = netip.ParseAddrPort(dnsCfg.Listen)
		if err != nil {
			err = fmt.Errorf("DNS server must be correct")
			return
		}
	}

	if iptables.InboundInterface != "" {
		inboundInterface = iptables.InboundInterface
	}

	dialer.DefaultRoutingMark.CompareAndSwap(0, 2158)

	err = tproxy.SetTProxyIPTables(inboundInterface, bypass, uint16(tProxyPort), DnsRedirect, dnsPort.Port())
	if err != nil {
		return
	}

	log.Infoln("[IPTABLES] Setting iptables completed")
}

func Shutdown() {
	listener.Cleanup()
	tproxy.CleanupTProxyIPTables()
	resolver.StoreFakePoolState()

	log.Warnln("Mihomo shutting down")
}
