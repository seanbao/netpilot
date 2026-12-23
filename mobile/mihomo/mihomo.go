// Package mihomo exposes the narrow mobile runtime boundary used by the
// Android VpnService. Imported profiles stay in native Mihomo YAML; Android
// owns the original TUN descriptor and this package owns only a duplicate.
//
// When the system TUN stack is selected, the hosting application UID must stay
// inside the VPN. sing-tun's kernel TCP forwarder sends its internal return
// traffic through the TUN before translating it back to the original flow.
// Android must protect the real outbound sockets individually; excluding the
// entire hosting package breaks that return path.
package mihomo

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/netip"
	"os"
	"path/filepath"
	"runtime"
	"runtime/debug"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"syscall"
	"time"

	"github.com/metacubex/mihomo/component/dialer"
	"github.com/metacubex/mihomo/config"
	C "github.com/metacubex/mihomo/constant"
	"github.com/metacubex/mihomo/hub"
	"github.com/metacubex/mihomo/hub/executor"
	LC "github.com/metacubex/mihomo/listener/config"
	"github.com/metacubex/mihomo/listener/sing_tun"
	"github.com/metacubex/mihomo/tunnel"
	"github.com/metacubex/mihomo/tunnel/statistic"
)

// Platform is implemented by the Android VpnService boundary.
//
// ProtectSocket must synchronously call VpnService.protect for the supplied
// outbound socket. Returning false fails the outbound connection closed. This
// callback is the loop-prevention boundary; the VpnService must not replace it
// by excluding NetPilot's whole UID from the VPN.
type Platform interface {
	ProtectSocket(fd int32) bool
	// Confirms the current physical network and device state for a
	// separately reviewed synthetic TLS pair. Never grants a route.
	BackgroundHandshakeAllowed(networkGeneration, revision int64) bool
	ResolveConnectionOwner(protocol int32, sourceAddress string, sourcePort int32, destinationAddress string, destinationPort int32) *ConnectionOwner
}

// ConnectionOwner carries an Android framework UID and, when verifiable, its
// unique installed application package. It never carries a process path.
type ConnectionOwner struct {
	UID         int32
	PackageName string
}

type runtimeState struct {
	mu sync.RWMutex

	initialized  bool
	configLoaded bool
	homeDir      string
	tempDir      string
	platform     Platform
	owners       *androidOwnerCache
	tun          io.Closer
	underlay     *underlaySession
	controller   controllerIdentity
	routeConfig  string
}

var (
	// Lifecycle, source publication and retention changes are exclusive.
	// Identity checks only take a shared, non-blocking read. They release it
	// before entering Core or validating an external capability.
	operations       sync.RWMutex
	retiringTrackers *statistic.TrackerCloseBatch // guarded by operations
	socketHookOnce   sync.Once
	state            runtimeState

	// Keep the native FD ownership decision explicit at this seam. Mihomo
	// v1.19.28 owns FileDescriptor once sing_tun.New is entered for NetPilot's
	// prevalidated, non-auto-route options, including its post-allocation error
	// cleanup. A dependency upgrade must re-audit this adapter contract.
	newTunListener = func(options LC.Tun) (tunListenerStartResult, error) {
		listener, err := sing_tun.New(options, tunnel.Tunnel)
		return tunListenerStartResult{
			listener:                       listener,
			descriptorOwnershipTransferred: true,
		}, err
	}
	applyRouteAndEngine = hub.ApplyConfig
	applyEngineOnly     = func(cfg *config.Config) error {
		return executor.ApplyConfig(cfg, true)
	}
	applySystemDNSUpdate   = applySystemDNS
	parseEmbeddedYAML      = config.ParseWithContext
	parseResetConfig       = func() (*config.Config, error) { return config.Parse(nil) }
	awaitControllerReady   = waitControllerReady
	awaitControllerStopped = waitControllerStopped
	reclaimStartupMemory   = debug.FreeOSMemory
)

const (
	controllerTransitionTimeout    = 5 * time.Second
	controllerProbeInterval        = 20 * time.Millisecond
	controllerRequestTimeout       = 250 * time.Millisecond
	connectionObservationRetention = 5 * time.Second
)

type controllerIdentity struct {
	address string
	secret  string
}

type tunListenerStartResult struct {
	listener                       io.Closer
	descriptorOwnershipTransferred bool
}

// Init initializes Mihomo's filesystem paths and Android socket-protection
// callback. Repeating Init with the same paths is idempotent and refreshes the
// Platform callback. Changing either path requires Shutdown first.
func Init(homeDir string, tempDir string, platform Platform) error {
	operations.Lock()
	defer operations.Unlock()

	homeDir = filepath.Clean(strings.TrimSpace(homeDir))
	tempDir = filepath.Clean(strings.TrimSpace(tempDir))
	if homeDir == "." || homeDir == "" {
		return errors.New("mihomo home directory is empty")
	}
	if tempDir == "." || tempDir == "" {
		return errors.New("mihomo temporary directory is empty")
	}
	if platform == nil {
		return errors.New("mihomo platform is nil")
	}

	state.mu.RLock()
	alreadyInitialized := state.initialized
	currentHomeDir := state.homeDir
	currentTempDir := state.tempDir
	state.mu.RUnlock()
	if alreadyInitialized {
		if currentHomeDir != homeDir || currentTempDir != tempDir {
			return errors.New("mihomo is already initialized with different paths; call Shutdown first")
		}
		state.mu.Lock()
		state.platform = platform
		clearConnectionOwnerCacheLocked()
		state.mu.Unlock()
		tunnel.SetRouteResolutionSelector(selectInstalledRoutePlan)
		return nil
	}
	clearInstalledRoutePlanSnapshot()
	invalidateDNSCaptureLocked()
	dnsLoadedArtifactSHA256 = ""
	dnsSystemDNSPublicationToken = ""

	if err := os.MkdirAll(homeDir, 0o700); err != nil {
		return fmt.Errorf("create mihomo home directory: %w", err)
	}
	if err := os.MkdirAll(tempDir, 0o700); err != nil {
		return fmt.Errorf("create mihomo temporary directory: %w", err)
	}
	C.SetHomeDir(homeDir)
	C.SetConfig(filepath.Join(homeDir, "config.yaml"))
	if err := config.Init(homeDir); err != nil {
		return fmt.Errorf("initialize mihomo configuration directory: %w", err)
	}

	state.mu.Lock()
	state.initialized = true
	state.configLoaded = false
	state.homeDir = homeDir
	state.tempDir = tempDir
	state.platform = platform
	clearConnectionOwnerCacheLocked()
	state.controller = controllerIdentity{}
	state.routeConfig = ""
	state.mu.Unlock()
	tunnel.SetRouteResolutionSelector(selectInstalledRoutePlan)
	// Mihomo reads DefaultSocketHook from arbitrary dial goroutines without its
	// own synchronization. Install one stable function for the process lifetime;
	// the lock-protected Platform value below is the only mutable part.
	socketHookOnce.Do(func() {
		dialer.DefaultSocketHook = protectSocket
		if runtime.GOOS == "android" {
			tunnel.SetAndroidConnectionOwnerResolver(resolveAndroidConnectionOwner)
		}
	})
	return nil
}

// ValidateConfig parses native Mihomo YAML without applying it.
func ValidateConfig(yaml string) error {
	ctx, finish := beginConfigPreparation()
	defer finish()
	operations.Lock()
	defer operations.Unlock()

	if err := requireInitialized(); err != nil {
		return err
	}
	_, err := embeddedConfigWithContext(ctx, yaml)
	return err
}

// LoadConfig parses and applies native Mihomo YAML. The profile's embedded TUN
// is disabled because Android VpnService remains its sole owner. The
// Core-injected loopback controller and its secret are preserved for NetPilot's
// delay probes. All DNS, proxy, group and rule semantics are parsed and applied
// by Mihomo itself.
func LoadConfig(yaml string) error {
	ctx, finish := beginConfigPreparation()
	defer finish()
	operations.Lock()
	defer operations.Unlock()
	return applyConfig(ctx, yaml, false, nil)
}

// ReloadConfig atomically applies a replacement native Mihomo configuration to
// an initialized runtime. It preserves the independently owned Android TUN.
func ReloadConfig(yaml string) error {
	ctx, finish := beginConfigPreparation()
	defer finish()
	operations.Lock()
	defer operations.Unlock()
	if err := applyConfig(ctx, yaml, true, nil); err != nil {
		return err
	}
	reclaimStartupMemory()
	return nil
}

func applyConfig(ctx context.Context, yaml string, requireExisting bool, owner *ConfigPreparation) error {
	state.mu.RLock()
	initialized := state.initialized
	configLoaded := state.configLoaded
	state.mu.RUnlock()
	if !initialized {
		return errors.New("mihomo is not initialized")
	}
	if requireExisting && !configLoaded {
		return errors.New("mihomo configuration is not loaded")
	}

	cfg, err := candidateForApply(ctx, yaml, owner)
	if err != nil {
		return err
	}
	controller := controllerIdentity{
		address: cfg.Controller.ExternalController,
		secret:  cfg.Controller.Secret,
	}
	routeConfig, err := routeConfigFingerprint(cfg)
	if err != nil {
		return errors.Join(err, executor.DiscardConfig(cfg))
	}

	state.mu.RLock()
	previousRouteConfig := state.routeConfig
	state.mu.RUnlock()
	if err := ctx.Err(); err != nil {
		return errors.Join(err, executor.DiscardConfig(cfg))
	}
	var postPublishErr error
	if requireExisting && previousRouteConfig == routeConfig {
		// hub.ApplyConfig always restarts the controller asynchronously. Keep an
		// unchanged Host-owned controller alive and apply only the engine state.
		if err := applyEngineOnly(cfg); err != nil {
			wrappedErr := fmt.Errorf("apply Mihomo engine configuration: %w", err)
			if !executor.IsPostPublishError(err) {
				return wrappedErr
			}
			postPublishErr = wrappedErr
		}
		invalidateDNSCaptureLocked()
		clearInstalledRoutePlanSnapshot()
		noteDNSLoadedArtifact(yaml)
	} else {
		if err := applyRouteAndEngine(cfg); err != nil {
			wrappedErr := fmt.Errorf("apply Mihomo route configuration: %w", err)
			if !executor.IsPostPublishError(err) {
				return wrappedErr
			}
			postPublishErr = wrappedErr
		}
		invalidateDNSCaptureLocked()
		clearInstalledRoutePlanSnapshot()
		noteDNSLoadedArtifact(yaml)
		// Provider preparation and engine publication have succeeded, and hub.ApplyConfig has now
		// requested the controller replacement. Publish that attempted route before readiness
		// polling so Shutdown can still stop a controller whose asynchronous bind later fails.
		// A provider/engine rejection above deliberately leaves the previous route identity intact.
		state.mu.Lock()
		state.controller = controller
		state.routeConfig = routeConfig
		state.mu.Unlock()
		if err := awaitControllerReady(controller, controllerTransitionTimeout); err != nil {
			return errors.Join(postPublishErr, err)
		}
	}
	state.mu.Lock()
	state.configLoaded = true
	clearConnectionOwnerCacheLocked()
	state.controller = controller
	state.routeConfig = routeConfig
	state.mu.Unlock()
	return postPublishErr
}

func embeddedConfig(yaml string) (*config.Config, error) {
	return embeddedConfigWithContext(context.Background(), yaml)
}

func embeddedConfigWithContext(ctx context.Context, yaml string) (*config.Config, error) {
	return parseHostConfig(ctx, yaml, runtime.GOOS == "android")
}

func parseHostConfig(ctx context.Context, yaml string, androidVPN bool) (*config.Config, error) {
	if strings.TrimSpace(yaml) == "" {
		return nil, errors.New("mihomo configuration is empty")
	}
	cfg, err := parseEmbeddedYAML(ctx, []byte(yaml))
	if err != nil {
		return nil, err
	}
	if err := validateEmbeddedController(cfg); err != nil {
		return nil, err
	}

	// Android creates and routes the TUN. Loading or reloading YAML must never
	// create a competing device or steal the borrowed descriptor lifecycle.
	cfg.General.Tun.Enable = false
	cfg.General.Tun.AutoRoute = false
	cfg.General.Tun.AutoDetectInterface = false
	cfg.General.Tun.FileDescriptor = 0

	// The Host owns LAN ingress. These profile features can bind independently
	// of allow-lan, so keep them out of the embedded runtime.
	cfg.General.AllowLan = false
	if androidVPN {
		cfg.General.RedirPort = 0
	}
	cfg.General.ShadowSocksConfig = ""
	cfg.General.VmessConfig = ""
	cfg.General.TuicServer = LC.TuicServer{}
	cfg.Listeners = nil
	cfg.Tunnels = nil
	cfg.DNS.Listen = ""

	// The controller is Host-owned configuration. Core rejects user-supplied or
	// non-loopback listeners before OP109 and injects the exact loopback address
	// consumed by Android's MihomoDelayProbeClient, so preserve it here.
	return cfg, nil
}

func validateEmbeddedController(cfg *config.Config) error {
	controller := strings.TrimSpace(cfg.Controller.ExternalController)
	if controller == "" {
		return errors.New("Host-owned Mihomo external controller is required")
	}
	if cfg.Controller.ExternalControllerTLS != "" ||
		cfg.Controller.ExternalControllerUnix != "" ||
		cfg.Controller.ExternalControllerPipe != "" {
		return errors.New("embedded Mihomo supports only the Host-owned TCP controller")
	}
	host, port, err := net.SplitHostPort(controller)
	if err != nil {
		return fmt.Errorf("parse Host-owned Mihomo external controller: %w", err)
	}
	parsedPort, err := strconv.ParseUint(port, 10, 16)
	if err != nil || parsedPort == 0 {
		return errors.New("Host-owned Mihomo external controller port must be positive")
	}
	parsedHost := net.ParseIP(strings.Trim(host, "[]"))
	if !strings.EqualFold(host, "localhost") && (parsedHost == nil || !parsedHost.IsLoopback()) {
		return errors.New("Host-owned Mihomo external controller must be loopback-only")
	}
	return nil
}

// StartTun starts Mihomo on a duplicate of fd. The supplied fd is borrowed:
// ownership stays with Kotlin's AndroidVpnTunDevice. Mihomo closes only its
// duplicate during StopTun, Shutdown or a failed start.
func StartTun(fd int32, stack string, gateway string, dnsHijack string, mtu int32) error {
	operations.Lock()
	defer operations.Unlock()
	if err := startTunLocked(fd, stack, gateway, dnsHijack, mtu, newTunListener); err != nil {
		return err
	}
	lanProxy.openSession()
	return nil
}

func startTunLocked(fd int32, stack, gateway, dnsHijack string, mtu int32, create func(LC.Tun) (tunListenerStartResult, error)) error {

	state.mu.RLock()
	initialized := state.initialized
	configLoaded := state.configLoaded
	active := state.tun != nil
	state.mu.RUnlock()
	if !initialized {
		return errors.New("mihomo is not initialized")
	}
	if !configLoaded {
		return errors.New("mihomo configuration is not loaded")
	}
	if active {
		return errors.New("mihomo TUN is already active")
	}
	if fd < 0 {
		return errors.New("invalid borrowed TUN file descriptor")
	}

	options, err := tunOptions(stack, gateway, dnsHijack, mtu)
	if err != nil {
		return err
	}
	ownedFD, err := duplicateTunFileDescriptor(fd)
	if err != nil {
		return fmt.Errorf("duplicate borrowed TUN file descriptor: %w", err)
	}
	options.FileDescriptor = ownedFD
	statistic.DefaultManager.ResetNodeTraffic()
	// A plain TUN listener may dispatch as soon as its factory starts.
	state.mu.Lock()
	state.underlay = &underlaySession{first: statistic.AdvanceUnderlayGeneration()}
	clearConnectionOwnerCacheLocked()
	state.mu.Unlock()
	started := false
	defer func() {
		if !started {
			state.mu.Lock()
			retireUnderlayLocked()
			state.mu.Unlock()
		}
	}()
	continuity := startContinuity()
	result, err := create(options)
	if !result.descriptorOwnershipTransferred {
		closeErr := closeFileDescriptor(ownedFD)
		if err != nil {
			if closeErr != nil {
				return errors.Join(err, fmt.Errorf("close untransferred TUN descriptor: %w", closeErr))
			}
			return err
		}
		if result.listener != nil {
			_ = result.listener.Close()
		}
		if closeErr != nil {
			return fmt.Errorf("listener did not take TUN descriptor ownership; close duplicate: %w", closeErr)
		}
		return errors.New("listener did not take TUN descriptor ownership")
	}
	if err != nil {
		return err
	}
	if result.listener == nil {
		return errors.New("Mihomo TUN listener is nil after successful start")
	}

	// sing-tun wraps FileDescriptor in an os.File and owns it after New returns.
	state.mu.Lock()
	state.tun = result.listener
	state.underlay.continuity = continuity
	started = true
	state.mu.Unlock()
	// Config parsing and sing-tun startup create sizeable short-lived native
	// allocations on Android. Reclaim them before StartTun returns and the Host
	// publishes the running session, so ordinary traffic never pays a later
	// asynchronous GC/reclaim race and repeated idle polling adds no work.
	reclaimStartupMemory()
	return nil
}

func tunOptions(stack string, gateway string, dnsHijackTargets string, mtu int32) (LC.Tun, error) {
	var prefix4 []netip.Prefix
	var prefix6 []netip.Prefix
	for _, raw := range strings.Split(gateway, ",") {
		raw = strings.TrimSpace(raw)
		if raw == "" {
			continue
		}
		prefix, err := netip.ParsePrefix(raw)
		if err != nil {
			return LC.Tun{}, fmt.Errorf("parse TUN gateway %q: %w", raw, err)
		}
		if prefix.Addr().Is4In6() {
			return LC.Tun{}, fmt.Errorf("TUN gateway %q uses an IPv4-mapped IPv6 address", raw)
		}
		if prefix.Addr().IsUnspecified() || prefix.Addr().IsMulticast() {
			return LC.Tun{}, fmt.Errorf("TUN gateway %q is not a unicast interface address", raw)
		}
		if prefix.Addr().Is4() {
			prefix4 = append(prefix4, prefix)
		} else {
			prefix6 = append(prefix6, prefix)
		}
	}
	if len(prefix4) == 0 && len(prefix6) == 0 {
		return LC.Tun{}, errors.New("at least one TUN gateway prefix is required")
	}

	var dnsHijack []string
	seenDNS := make(map[netip.Addr]struct{})
	for _, raw := range strings.Split(dnsHijackTargets, ",") {
		raw = strings.TrimSpace(raw)
		if raw == "" {
			continue
		}
		address, err := netip.ParseAddr(raw)
		if err != nil {
			return LC.Tun{}, fmt.Errorf("parse TUN DNS address %q: %w", raw, err)
		}
		address = address.Unmap()
		if address.IsMulticast() {
			return LC.Tun{}, fmt.Errorf("TUN DNS hijack address %q is multicast", raw)
		}
		if _, duplicate := seenDNS[address]; duplicate {
			continue
		}
		seenDNS[address] = struct{}{}
		dnsHijack = append(dnsHijack, netip.AddrPortFrom(address, 53).String())
	}
	if len(dnsHijack) == 0 {
		return LC.Tun{}, errors.New("at least one TUN DNS address is required")
	}

	tunStack, ok := C.StackTypeMapping[strings.ToLower(strings.TrimSpace(stack))]
	if !ok {
		return LC.Tun{}, fmt.Errorf("unsupported TUN stack %q", stack)
	}
	if mtu < 576 || mtu > 65535 {
		return LC.Tun{}, fmt.Errorf("TUN MTU %d is outside the supported range 576..65535", mtu)
	}
	if len(prefix6) > 0 && mtu < 1280 {
		return LC.Tun{}, fmt.Errorf("TUN MTU %d is below the IPv6 minimum 1280", mtu)
	}
	return LC.Tun{
		Enable:              true,
		Device:              sing_tun.InterfaceName,
		Stack:               tunStack,
		DNSHijack:           dnsHijack,
		AutoRoute:           false,
		AutoDetectInterface: false,
		Inet4Address:        prefix4,
		Inet6Address:        prefix6,
		MTU:                 uint32(mtu),
	}, nil
}

// StopTun is idempotent. It closes Mihomo's duplicate descriptor and active
// connections but never closes the original Android ParcelFileDescriptor.
func StopTun() {
	defer beginConfigTeardown()()
	operations.Lock()
	defer finishTeardownLocked()
	stopTunLocked()
}

// Ingress is already closed. Allow fast transport closes to finish, but a
// blocked adapter must not keep Android's original TUN or the lifecycle lock.
func finishTeardownLocked() {
	batch := retiringTrackers
	operations.Unlock()
	if batch != nil {
		batch.Wait(250 * time.Millisecond)
	}
}

func stopTunLocked() {
	ClearConnectionOwnerCache()
	// Retire dispatch before withdrawing any exact source. Release and Abort
	// share the gate's linearization point; a concurrent startup can never
	// open dispatch after Stop has withdrawn its owner/DNS/binding.
	state.mu.RLock()
	startingListener := state.tun
	stopped := sampleTunLocked()
	state.mu.RUnlock()
	if gated, ok := startingListener.(interface{ AbortStartupDispatch() }); ok {
		gated.AbortStartupDispatch()
	}
	lanProxy.closeSession()
	clearInstalledRoutePlanSnapshot()
	state.mu.Lock()
	listener := state.tun
	if stopped != nil {
		lastStoppedTun = stopped
	}
	if u := state.underlay; u != nil && u.continuity != nil && u.continuity.retiring != nil {
		lastStoppedTun = u.continuity.retiring
	}
	first, cutoff := retireUnderlayLocked()
	state.tun = nil
	state.mu.Unlock()
	if listener != nil {
		if owner := currentRouteAuthorityOwner.Load(); owner != nil && owner.tun == listener {
			currentRouteAuthorityOwner.CompareAndSwap(owner, nil)
			if binding := currentOrdinaryCoreObservationBinding.Load(); binding != nil && binding.owner == owner {
				currentOrdinaryCoreObservationBinding.CompareAndSwap(binding, nil)
			}
			if dnsCapture != nil && dnsCapture.source.OwnerEpoch == owner.OwnerEpoch {
				invalidateDNSCaptureLocked()
			}
		}
	}
	tunnel.CloseRouteScopedUDPAssociations()
	if listener != nil {
		_ = listener.Close()
		retireTunTransportPools(first, cutoff)
	}
	closeTrackedConnections()
}

// Shutdown is idempotent. It releases Mihomo runtime resources and clears the
// Platform callback. The process-stable socket hook remains installed and
// fails closed until Init supplies a new Platform. Init must be called again
// before loading or starting.
func Shutdown() error {
	defer beginConfigTeardown()()
	operations.Lock()
	defer finishTeardownLocked()
	ClearConnectionOwnerCache()
	invalidateDNSCaptureLocked()
	dnsLoadedArtifactSHA256 = ""
	dnsSystemDNSPublicationToken = ""

	state.mu.RLock()
	initialized := state.initialized
	configLoaded := state.configLoaded
	controller := state.controller
	activeTun := state.tun != nil
	state.mu.RUnlock()
	if !initialized && !configLoaded && controller.address == "" && !activeTun {
		tunnel.ClearRouteResolutionSelector()
		clearInstalledRoutePlanSnapshot()
		return nil
	}

	stopTunLocked()
	var shutdownErr error
	if !configLoaded && controller.address == "" {
		// Init without LoadConfig has not installed engine resources. Avoid an
		// unnecessary asynchronous route reset that could overtake the next Init.
	} else if cfg, err := parseResetConfig(); err == nil {
		cfg.General.Tun.Enable = false
		cfg.Controller.ExternalController = ""
		cfg.Controller.ExternalControllerTLS = ""
		cfg.Controller.ExternalControllerUnix = ""
		cfg.Controller.ExternalControllerPipe = ""
		if err := applyRouteAndEngine(cfg); err != nil {
			shutdownErr = fmt.Errorf("reset mihomo runtime: %w", err)
		}
		if err := awaitControllerStopped(controller, controllerTransitionTimeout); err != nil {
			shutdownErr = errors.Join(shutdownErr, err)
		}
	} else {
		shutdownErr = fmt.Errorf("reset mihomo configuration: %w", err)
	}
	closeAllConnections()
	state.mu.Lock()
	state.initialized = false
	state.configLoaded = false
	state.homeDir = ""
	state.tempDir = ""
	state.platform = nil
	state.controller = controllerIdentity{}
	state.routeConfig = ""
	state.mu.Unlock()
	statistic.DefaultManager.ResetRecentlyClosed()
	statistic.DefaultManager.ResetNodeTraffic()
	tunnel.ClearRouteResolutionSelector()
	runtime.GC()
	debug.FreeOSMemory()
	return shutdownErr
}

// ConfigureMemoryBudget sets the Android host's soft Go heap budget in MiB.
func ConfigureMemoryBudget(softLimitMiB int32) {
	if softLimitMiB <= 0 {
		return
	}
	debug.SetMemoryLimit(int64(min(max(softLimitMiB, 32), 192)) << 20)
	debug.SetGCPercent(60)
}

var lastMemoryTrim atomic.Pointer[time.Time]

// TrimMemory schedules a GC and page release without blocking Android's callback.
func TrimMemory() {
	if claimMemoryTrim(&lastMemoryTrim, time.Now()) {
		go debug.FreeOSMemory() // Includes a full GC.
	}
}

func claimMemoryTrim(last *atomic.Pointer[time.Time], now time.Time) bool {
	previous := last.Load()
	return (previous == nil || now.Sub(*previous) >= 5*time.Second) && last.CompareAndSwap(previous, &now)
}

// UpdateSystemDNS replaces Mihomo's CMFA system resolver with the DNS servers
// observed on Android's current underlying network. An empty value clears the
// resolver. The comma-separated boundary keeps the gomobile API narrow.
func UpdateSystemDNS(servers string) error {
	operations.Lock()
	defer operations.Unlock()
	return updateSystemDNSLocked(servers)
}

// UpdateSystemDNSForObservation returns the exact successful DNS publication
// token while still holding the native lifecycle lock. The Host associates it
// with the applied underlay key; merely observing a network is insufficient.
func UpdateSystemDNSForObservation(servers string) (string, error) {
	operations.Lock()
	defer operations.Unlock()
	if err := updateSystemDNSLocked(servers); err != nil {
		return "", err
	}
	return dnsSystemDNSPublicationToken, nil
}

func updateSystemDNSLocked(servers string) error {
	addresses, err := systemDNSAddresses(servers)
	if err != nil {
		return err
	}
	if len(addresses) != 0 {
		if err := requireInitialized(); err != nil {
			return err
		}
	}
	// Retire the old DNS/network capture, not the unchanged TUN/configuration
	// parent. Old flows still fail their revoked capture and network fences.
	revokeDNSObservationCaptureLocked()
	// An uncertain/failed publication has no usable source receipt.
	dnsSystemDNSPublicationToken = ""
	err = applySystemDNSUpdate(addresses)
	if err == nil {
		clearInstalledRoutePlanSnapshot()
		if len(addresses) != 0 {
			dnsSystemDNSPublicationToken = freshDNSRuntimeToken()
		}
	}
	return err
}

func systemDNSAddresses(servers string) ([]string, error) {
	if strings.TrimSpace(servers) == "" {
		return nil, nil
	}
	parts := strings.Split(servers, ",")
	addresses := make([]string, 0, len(parts))
	seen := make(map[netip.Addr]struct{}, len(parts))
	for _, raw := range parts {
		raw = strings.TrimSpace(raw)
		address, err := netip.ParseAddr(raw)
		if err != nil {
			return nil, fmt.Errorf("parse Android system DNS address %q: %w", raw, err)
		}
		address = address.Unmap()
		if address.IsUnspecified() {
			return nil, fmt.Errorf("Android system DNS address %q is unspecified", raw)
		}
		if _, duplicate := seen[address]; duplicate {
			continue
		}
		seen[address] = struct{}{}
		// Mihomo's Android CMFA resolver consumes nameserver endpoints rather
		// than bare IP addresses. Parse only netip.Addr values at this boundary
		// so callers cannot supply a port, then add the DNS port exactly once.
		addresses = append(addresses, netip.AddrPortFrom(address, 53).String())
	}
	return addresses, nil
}

func routeConfigFingerprint(cfg *config.Config) (string, error) {
	payload, err := json.Marshal(struct {
		Address        string   `json:"address"`
		TLSAddress     string   `json:"tls_address"`
		UnixAddress    string   `json:"unix_address"`
		PipeAddress    string   `json:"pipe_address"`
		RoutingMark    int      `json:"routing_mark"`
		Secret         string   `json:"secret"`
		ExternalUI     string   `json:"external_ui"`
		DohServer      string   `json:"doh_server"`
		AllowedOrigins []string `json:"allowed_origins"`
		AllowPrivate   bool     `json:"allow_private"`
		Certificate    string   `json:"certificate"`
		PrivateKey     string   `json:"private_key"`
		ClientAuthType string   `json:"client_auth_type"`
		ClientAuthCert string   `json:"client_auth_cert"`
		EchKey         string   `json:"ech_key"`
	}{
		Address:        cfg.Controller.ExternalController,
		TLSAddress:     cfg.Controller.ExternalControllerTLS,
		UnixAddress:    cfg.Controller.ExternalControllerUnix,
		PipeAddress:    cfg.Controller.ExternalControllerPipe,
		RoutingMark:    cfg.Controller.ExternalControllerRoutingMark,
		Secret:         cfg.Controller.Secret,
		ExternalUI:     cfg.Controller.ExternalUI,
		DohServer:      cfg.Controller.ExternalDohServer,
		AllowedOrigins: cfg.Controller.Cors.AllowOrigins,
		AllowPrivate:   cfg.Controller.Cors.AllowPrivateNetwork,
		Certificate:    cfg.TLS.Certificate,
		PrivateKey:     cfg.TLS.PrivateKey,
		ClientAuthType: cfg.TLS.ClientAuthType,
		ClientAuthCert: cfg.TLS.ClientAuthCert,
		EchKey:         cfg.TLS.EchKey,
	})
	if err != nil {
		return "", fmt.Errorf("encode Mihomo controller configuration: %w", err)
	}
	return string(payload), nil
}

func waitControllerReady(controller controllerIdentity, timeout time.Duration) error {
	if strings.TrimSpace(controller.address) == "" {
		return nil
	}
	deadline := time.Now().Add(timeout)
	var lastErr error
	for {
		lastErr = probeController(controller)
		if lastErr == nil {
			return nil
		}
		if !time.Now().Before(deadline) {
			return fmt.Errorf("Mihomo external controller %q did not become ready: %w", controller.address, lastErr)
		}
		time.Sleep(controllerProbeInterval)
	}
}

func probeController(controller controllerIdentity) error {
	dialer := &net.Dialer{Timeout: controllerRequestTimeout}
	client := &http.Client{
		Transport: &http.Transport{
			Proxy:             nil,
			DialContext:       dialer.DialContext,
			DisableKeepAlives: true,
		},
		Timeout: controllerRequestTimeout,
	}
	request, err := http.NewRequestWithContext(
		context.Background(),
		http.MethodGet,
		"http://"+controller.address+"/version",
		nil,
	)
	if err != nil {
		return err
	}
	if controller.secret != "" {
		request.Header.Set("Authorization", "Bearer "+controller.secret)
	}
	response, err := client.Do(request)
	if err != nil {
		return err
	}
	defer response.Body.Close()
	if response.StatusCode != http.StatusOK {
		return fmt.Errorf("unexpected readiness status %s", response.Status)
	}
	return nil
}

func waitControllerStopped(controller controllerIdentity, timeout time.Duration) error {
	if strings.TrimSpace(controller.address) == "" {
		return nil
	}
	deadline := time.Now().Add(timeout)
	for {
		connection, err := net.DialTimeout("tcp", controller.address, controllerRequestTimeout)
		if err != nil {
			return nil
		}
		_ = connection.Close()
		if !time.Now().Before(deadline) {
			return fmt.Errorf("Mihomo external controller %q did not stop", controller.address)
		}
		time.Sleep(controllerProbeInterval)
	}
}

func closeAllConnections() {
	tunnel.CloseRouteScopedUDPAssociations()
	closeTrackedConnections()
}

func closeTrackedConnections() {
	retiringTrackers = statistic.DefaultManager.RetireActiveTrackers(retiringTrackers)
}

func protectSocket(_ string, _ string, conn syscall.RawConn) error {
	state.mu.RLock()
	initialized := state.initialized
	platform := state.platform
	state.mu.RUnlock()
	if !initialized || platform == nil {
		// DefaultSocketHook is process-stable, so a connection accepted just before
		// Shutdown may reach the hook after the runtime owner has been retired. That
		// is a cancellation boundary, not a missing live owner: fail the late dial
		// closed without reporting a teardown fault.
		return context.Canceled
	}
	var protected bool
	if err := conn.Control(func(fd uintptr) {
		protected = platform.ProtectSocket(int32(fd))
	}); err != nil {
		return err
	}
	if !protected {
		return C.ErrSocketProtection
	}
	return nil
}

func requireInitialized() error {
	state.mu.RLock()
	initialized := state.initialized
	state.mu.RUnlock()
	if !initialized {
		return errors.New("mihomo is not initialized")
	}
	return nil
}

// ConnectionsJSON returns Mihomo's current connection snapshot, including
// metadata, selected chains, matched rule, and the embedded session's node totals.
func ConnectionsJSON() (string, error) {
	return connectionsJSON(true)
}

// ConnectionsMonitorJSON returns the connection and node evidence consumed by
// the periodic Android monitor without sampling process RSS.
func ConnectionsMonitorJSON() (string, error) {
	return connectionsJSON(false)
}

// ConnectionMonitorWaiter carries wakeups only. The cursor-bound delta remains
// the sole source of data and session identity.
type ConnectionMonitorWaiter struct {
	waiter *statistic.ConnectionMonitorWaiter
}

func NewConnectionMonitorWaiter() *ConnectionMonitorWaiter {
	return &ConnectionMonitorWaiter{waiter: statistic.DefaultManager.NewConnectionMonitorWaiter()}
}

func (w *ConnectionMonitorWaiter) Arm() bool        { return w.waiter.Arm() }
func (w *ConnectionMonitorWaiter) WaitForActivity() { w.waiter.Wait() }
func (w *ConnectionMonitorWaiter) Disarm()          { w.waiter.Disarm() }
func (w *ConnectionMonitorWaiter) Close()           { w.waiter.Close() }

// ConnectionsMonitorDeltaJSON returns a cursor-bound connection delta for the
// Android monitor. An empty result leaves the cursor unchanged.
func ConnectionsMonitorDeltaJSON(cursor string) (string, error) {
	if err := requireInitialized(); err != nil {
		return "", err
	}
	snapshot := statistic.DefaultManager.SnapshotConnectionMonitor(cursor)
	if snapshot == nil {
		return "", nil
	}
	payload, err := json.Marshal(snapshot)
	return string(payload), err
}

func connectionsJSON(sampleMemory bool) (string, error) {
	if err := requireInitialized(); err != nil {
		return "", err
	}
	var memory *uint64
	if sampleMemory {
		rss := statistic.DefaultManager.Memory()
		memory = &rss
	}
	snapshot := statistic.DefaultManager.SnapshotWithRecentlyClosed(connectionObservationRetention)
	payload, err := json.Marshal(struct {
		*statistic.Snapshot
		Memory      *uint64                          `json:"memory,omitempty"`
		NodeTraffic map[string]statistic.NodeTraffic `json:"nodeTraffic"`
	}{Snapshot: snapshot, Memory: memory, NodeTraffic: snapshot.NodeTraffic})
	return string(payload), err
}

// TrafficRatesJSON is the display path. Keep the full diagnostics map
// and its captured history out of periodic callers, especially when idle.
func TrafficRatesJSON() (string, error) {
	if err := requireInitialized(); err != nil {
		return "", err
	}
	upload, download := statistic.DefaultManager.Now()
	session := statistic.DefaultManager.SessionTraffic()
	payload, err := json.Marshal(struct {
		Upload          int64 `json:"upload"`
		Download        int64 `json:"download"`
		ActiveCount     int64 `json:"activeCount"`
		SessionUpload   int64 `json:"sessionUpload"`
		SessionDownload int64 `json:"sessionDownload"`
	}{upload, download, int64(statistic.DefaultManager.ActiveCount()), session.Upload, session.Download})
	return string(payload), err
}

// TrafficJSON returns one-second rates, lifetime totals and current TUN totals.
func TrafficJSON() (string, error) {
	if err := requireInitialized(); err != nil {
		return "", err
	}
	upload, download := statistic.DefaultManager.Now()
	uploadTotal, downloadTotal := statistic.DefaultManager.Total()
	session := statistic.DefaultManager.SessionTraffic()
	stats := map[string]int64{
		"upload":          upload,
		"download":        download,
		"activeCount":     int64(statistic.DefaultManager.ActiveCount()),
		"uploadTotal":     uploadTotal,
		"downloadTotal":   downloadTotal,
		"sessionUpload":   session.Upload,
		"sessionDownload": session.Download,
	}
	observedRoutes.addTo(stats)
	payload, err := json.Marshal(stats)
	return string(payload), err
}

// AvailablePort reserves an ephemeral loopback TCP port long enough to return
// its number. Callers must still handle the normal close-to-bind race.
func AvailablePort() (int32, error) {
	listener, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		return 0, err
	}
	port := listener.Addr().(*net.TCPAddr).Port
	if err := listener.Close(); err != nil {
		return 0, err
	}
	return int32(port), nil
}
