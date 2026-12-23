//go:build !windows

package mihomo

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/metacubex/mihomo/common/utils"
	"github.com/metacubex/mihomo/component/dialer"
	"github.com/metacubex/mihomo/config"
	"github.com/metacubex/mihomo/hub/executor"
	LC "github.com/metacubex/mihomo/listener/config"
	"github.com/metacubex/mihomo/tunnel/statistic"
	"golang.org/x/sys/unix"
)

type descriptorCloser struct{ fd int }

func (c descriptorCloser) Close() error { return closeFileDescriptor(c.fd) }

func TestStartTunBorrowsOriginalDescriptorAndStopIsIdempotent(t *testing.T) {
	readEnd, writeEnd, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	defer readEnd.Close()
	defer writeEnd.Close()

	originalFactory := newTunListener
	originalReclaim := reclaimStartupMemory
	defer func() {
		newTunListener = originalFactory
		reclaimStartupMemory = originalReclaim
	}()
	var duplicate int
	reclaimCalls := 0
	newTunListener = func(options LC.Tun) (tunListenerStartResult, error) {
		duplicate = options.FileDescriptor
		return tunListenerStartResult{
			listener:                       descriptorCloser{fd: duplicate},
			descriptorOwnershipTransferred: true,
		}, nil
	}
	reclaimStartupMemory = func() {
		reclaimCalls++
		state.mu.RLock()
		defer state.mu.RUnlock()
		if state.tun == nil {
			t.Fatal("startup memory reclaim ran before the TUN was published")
		}
	}

	state.mu.Lock()
	state.initialized = true
	state.configLoaded = true
	state.platform = testPlatform{}
	state.tun = nil
	state.mu.Unlock()
	defer func() {
		state.mu.Lock()
		state.initialized = false
		state.configLoaded = false
		state.homeDir = ""
		state.tempDir = ""
		state.platform = nil
		state.tun = nil
		state.mu.Unlock()
	}()

	original := int32(readEnd.Fd())
	if err := StartTun(original, "system", "172.19.0.1/30", "172.19.0.2", 9000); err != nil {
		t.Fatalf("StartTun: %v", err)
	}
	if duplicate == int(original) || duplicate < 0 {
		t.Fatalf("StartTun passed non-duplicate descriptor %d for original %d", duplicate, original)
	}
	if reclaimCalls != 1 {
		t.Fatalf("successful StartTun reclaim calls = %d, want 1", reclaimCalls)
	}
	if err := StartTun(original, "system", "172.19.0.1/30", "172.19.0.2", 9000); err == nil {
		t.Fatal("second StartTun succeeded while the first TUN is active")
	}
	if reclaimCalls != 1 {
		t.Fatalf("rejected repeated StartTun reclaim calls = %d, want 1", reclaimCalls)
	}
	StopTun()
	StopTun()

	if _, err := unix.FcntlInt(uintptr(original), unix.F_GETFD, 0); err != nil {
		t.Fatalf("StopTun closed borrowed original descriptor: %v", err)
	}
	if _, err := unix.FcntlInt(uintptr(duplicate), unix.F_GETFD, 0); err == nil {
		t.Fatal("StopTun did not close Mihomo's duplicate descriptor")
	}
}

func TestStartTunDoesNotDoubleCloseDescriptorTransferredToFailingFactory(t *testing.T) {
	readEnd, writeEnd, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	defer readEnd.Close()
	defer writeEnd.Close()

	originalFactory := newTunListener
	originalReclaim := reclaimStartupMemory
	defer func() {
		newTunListener = originalFactory
		reclaimStartupMemory = originalReclaim
	}()
	reclaimCalls := 0
	reclaimStartupMemory = func() { reclaimCalls++ }
	transferred := -1
	var replacementRead *os.File
	var replacementWrite *os.File
	newTunListener = func(options LC.Tun) (tunListenerStartResult, error) {
		transferred = options.FileDescriptor
		if err := closeFileDescriptor(transferred); err != nil {
			t.Fatalf("factory close transferred descriptor: %v", err)
		}
		replacementRead, replacementWrite, err = os.Pipe()
		if err != nil {
			t.Fatalf("factory replacement pipe: %v", err)
		}
		if int(replacementRead.Fd()) != transferred {
			if err := unix.Dup2(int(replacementRead.Fd()), transferred); err != nil {
				t.Fatalf("reuse transferred descriptor number: %v", err)
			}
		}
		return tunListenerStartResult{descriptorOwnershipTransferred: true},
			errors.New("listener start failed after taking descriptor ownership")
	}
	defer func() {
		if replacementRead != nil {
			_ = replacementRead.Close()
		}
		if replacementWrite != nil {
			_ = replacementWrite.Close()
		}
		if transferred >= 0 {
			_ = closeFileDescriptor(transferred)
		}
	}()

	state.mu.Lock()
	state.initialized = true
	state.configLoaded = true
	state.platform = testPlatform{}
	state.tun = nil
	state.mu.Unlock()
	defer func() {
		state.mu.Lock()
		state.initialized = false
		state.configLoaded = false
		state.platform = nil
		state.tun = nil
		state.mu.Unlock()
	}()

	if err := StartTun(int32(readEnd.Fd()), "system", "172.19.0.1/30", "172.19.0.2", 9000); err == nil {
		t.Fatal("StartTun succeeded with failing listener factory")
	}
	if reclaimCalls != 0 {
		t.Fatalf("failed StartTun reclaim calls = %d, want 0", reclaimCalls)
	}
	if _, err := unix.FcntlInt(uintptr(transferred), unix.F_GETFD, 0); err != nil {
		t.Fatalf("StartTun double-closed a descriptor reused after factory cleanup: %v", err)
	}
}

func TestStartTunClosesDescriptorRejectedBeforeOwnershipTransfer(t *testing.T) {
	readEnd, writeEnd, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	defer readEnd.Close()
	defer writeEnd.Close()

	originalFactory := newTunListener
	originalReclaim := reclaimStartupMemory
	defer func() {
		newTunListener = originalFactory
		reclaimStartupMemory = originalReclaim
	}()
	reclaimCalls := 0
	reclaimStartupMemory = func() { reclaimCalls++ }
	rejected := -1
	newTunListener = func(options LC.Tun) (tunListenerStartResult, error) {
		rejected = options.FileDescriptor
		return tunListenerStartResult{}, errors.New("listener rejected options before taking ownership")
	}

	state.mu.Lock()
	state.initialized = true
	state.configLoaded = true
	state.platform = testPlatform{}
	state.tun = nil
	state.mu.Unlock()
	defer resetRuntimeStateForTest()

	original := int32(readEnd.Fd())
	if err := StartTun(original, "system", "172.19.0.1/30", "172.19.0.2", 9000); err == nil {
		t.Fatal("StartTun succeeded with a factory that rejected descriptor ownership")
	}
	if reclaimCalls != 0 {
		t.Fatalf("rejected StartTun reclaim calls = %d, want 0", reclaimCalls)
	}
	if rejected < 0 {
		t.Fatal("listener factory did not receive the duplicate descriptor")
	}
	if _, err := unix.FcntlInt(uintptr(rejected), unix.F_GETFD, 0); err == nil {
		t.Fatal("StartTun leaked a duplicate rejected before ownership transfer")
	}
	if _, err := unix.FcntlInt(uintptr(original), unix.F_GETFD, 0); err != nil {
		t.Fatalf("StartTun closed borrowed original descriptor: %v", err)
	}
}

func TestDuplicateTunDescriptorIsNeverMihomoZeroSentinel(t *testing.T) {
	readEnd, writeEnd, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	defer readEnd.Close()
	defer writeEnd.Close()

	duplicate, err := duplicateTunFileDescriptor(int32(readEnd.Fd()))
	if err != nil {
		t.Fatal(err)
	}
	defer closeFileDescriptor(duplicate)
	if duplicate < 3 {
		t.Fatalf("duplicate descriptor = %d, want >= 3", duplicate)
	}
}

func TestTunOptionsFailClosedAndNormalizeAddresses(t *testing.T) {
	options, err := tunOptions(
		" MIXED ",
		"172.19.0.1/30,fdfe:dcba:9876::1/126",
		"0.0.0.0,172.19.0.2,::ffff:172.19.0.2,fdfe:dcba:9876::2",
		1280,
	)
	if err != nil {
		t.Fatalf("tunOptions valid dual-stack options: %v", err)
	}
	if options.Stack.String() != "Mixed" {
		t.Fatalf("TUN stack = %s, want Mixed", options.Stack)
	}
	if len(options.Inet4Address) != 1 || len(options.Inet6Address) != 1 {
		t.Fatalf("TUN gateways = (%v, %v), want one per family", options.Inet4Address, options.Inet6Address)
	}
	wantDNS := []string{"0.0.0.0:53", "172.19.0.2:53", "[fdfe:dcba:9876::2]:53"}
	if !reflect.DeepEqual(options.DNSHijack, wantDNS) {
		t.Fatalf("TUN DNS hijack = %#v, want %#v", options.DNSHijack, wantDNS)
	}
	if options.MTU != 1280 {
		t.Fatalf("TUN MTU = %d, want 1280", options.MTU)
	}

	tests := []struct {
		name    string
		stack   string
		gateway string
		dns     string
		mtu     int32
	}{
		{name: "unknown stack", stack: "auto", gateway: "172.19.0.1/30", dns: "172.19.0.2", mtu: 9000},
		{name: "empty gateway", stack: "system", dns: "172.19.0.2", mtu: 9000},
		{name: "invalid gateway", stack: "system", gateway: "172.19.0.1", dns: "172.19.0.2", mtu: 9000},
		{name: "unspecified gateway", stack: "system", gateway: "0.0.0.0/30", dns: "172.19.0.2", mtu: 9000},
		{name: "empty dns", stack: "system", gateway: "172.19.0.1/30", mtu: 9000},
		{name: "hostname dns", stack: "system", gateway: "172.19.0.1/30", dns: "dns.example", mtu: 9000},
		{name: "multicast dns", stack: "system", gateway: "172.19.0.1/30", dns: "224.0.0.251", mtu: 9000},
		{name: "low mtu", stack: "system", gateway: "172.19.0.1/30", dns: "172.19.0.2", mtu: 575},
		{name: "high mtu", stack: "system", gateway: "172.19.0.1/30", dns: "172.19.0.2", mtu: 65536},
		{name: "ipv6 low mtu", stack: "system", gateway: "fdfe:dcba:9876::1/126", dns: "fdfe:dcba:9876::2", mtu: 1279},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			if _, err := tunOptions(test.stack, test.gateway, test.dns, test.mtu); err == nil {
				t.Fatal("tunOptions accepted invalid input")
			}
		})
	}
}

func TestEmbeddedConfigDisablesCompetingTunAndPreservesHostController(t *testing.T) {
	const yaml = `
mixed-port: 0
redir-port: 7892
proxies:
  - name: direct-node
    type: direct
proxy-groups:
  - name: select
    type: select
    proxies: [direct-node]
rules:
  - MATCH,select
tun:
  enable: true
  auto-route: true
  auto-detect-interface: true
  file-descriptor: 99
external-controller: 127.0.0.1:9090
secret: netpilot-host-secret
`
	cfg, err := parseHostConfig(t.Context(), yaml, true)
	if err != nil {
		t.Fatalf("embeddedConfig: %v", err)
	}
	if cfg.General.RedirPort != 0 {
		t.Fatalf("embedded runtime retained legacy redirect listener on port %d", cfg.General.RedirPort)
	}
	desktop, err := parseHostConfig(t.Context(), yaml, false)
	if err != nil || desktop.General.RedirPort != 7892 {
		t.Fatalf("desktop redirect listener changed: %v", err)
	}
	if cfg.General.Tun.Enable || cfg.General.Tun.AutoRoute || cfg.General.Tun.AutoDetectInterface {
		t.Fatalf("embedded config retained competing TUN ownership: %+v", cfg.General.Tun)
	}
	if cfg.General.Tun.FileDescriptor != 0 {
		t.Fatalf("embedded config retained source descriptor: %d", cfg.General.Tun.FileDescriptor)
	}
	if cfg.Controller.ExternalController != "127.0.0.1:9090" {
		t.Fatalf("embedded config changed Host controller: %q", cfg.Controller.ExternalController)
	}
	if cfg.Controller.Secret != "netpilot-host-secret" {
		t.Fatalf("embedded config changed Host controller secret: %q", cfg.Controller.Secret)
	}
}

func TestEmbeddedConfigRequiresOneLoopbackTCPController(t *testing.T) {
	base := `
proxies:
  - name: direct-node
    type: direct
proxy-groups:
  - name: select
    type: select
    proxies: [direct-node]
rules:
  - MATCH,select
`
	tests := []struct {
		name   string
		extra  string
		needle string
	}{
		{name: "missing", needle: "controller is required"},
		{name: "non loopback", extra: "external-controller: 0.0.0.0:9090\n", needle: "loopback-only"},
		{name: "zero port", extra: "external-controller: 127.0.0.1:0\n", needle: "port must be positive"},
		{
			name:   "alternate controller",
			extra:  "external-controller: 127.0.0.1:9090\nexternal-controller-unix: controller.sock\n",
			needle: "only the Host-owned TCP controller",
		},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			_, err := embeddedConfig(base + test.extra)
			if err == nil || !strings.Contains(err.Error(), test.needle) {
				t.Fatalf("embeddedConfig error = %v, want containing %q", err, test.needle)
			}
		})
	}
}

func TestControllerApplyLifecycleOrdering(t *testing.T) {
	originalApplyRouteAndEngine := applyRouteAndEngine
	originalApplyEngineOnly := applyEngineOnly
	originalParseResetConfig := parseResetConfig
	originalAwaitControllerReady := awaitControllerReady
	originalAwaitControllerStopped := awaitControllerStopped
	defer func() {
		applyRouteAndEngine = originalApplyRouteAndEngine
		applyEngineOnly = originalApplyEngineOnly
		parseResetConfig = originalParseResetConfig
		awaitControllerReady = originalAwaitControllerReady
		awaitControllerStopped = originalAwaitControllerStopped
		resetRuntimeStateForTest()
	}()

	var events []string
	applyRouteAndEngine = func(cfg *config.Config) error {
		events = append(events, "full:"+cfg.Controller.ExternalController)
		return nil
	}
	applyEngineOnly = func(cfg *config.Config) error {
		events = append(events, "engine:"+cfg.Controller.ExternalController)
		return nil
	}
	parseResetConfig = func() (*config.Config, error) {
		events = append(events, "parse-reset")
		return &config.Config{
			General:    &config.General{},
			Controller: &config.Controller{},
			TLS:        &config.TLS{},
		}, nil
	}
	awaitControllerReady = func(controller controllerIdentity, _ time.Duration) error {
		events = append(events, "ready:"+controller.address)
		return nil
	}
	awaitControllerStopped = func(controller controllerIdentity, _ time.Duration) error {
		events = append(events, "stopped:"+controller.address)
		return nil
	}

	const controllerA = "127.0.0.1:19090"
	const controllerB = "127.0.0.1:19091"

	t.Run("first load waits for the controller", func(t *testing.T) {
		resetRuntimeStateForTest()
		setInitializedRuntimeStateForTest()
		events = nil
		if err := LoadConfig(testConfigWithController(controllerA, "info")); err != nil {
			t.Fatalf("LoadConfig: %v", err)
		}
		want := []string{"full:" + controllerA, "ready:" + controllerA}
		if !reflect.DeepEqual(events, want) {
			t.Fatalf("first load events = %#v, want %#v", events, want)
		}
	})

	t.Run("same controller reload applies only engine state", func(t *testing.T) {
		previousReclaim := reclaimStartupMemory
		reclaimStartupMemory = func() { events = append(events, "reclaim") }
		t.Cleanup(func() { reclaimStartupMemory = previousReclaim })
		resetRuntimeStateForTest()
		setInitializedRuntimeStateForTest()
		events = nil
		if err := LoadConfig(testConfigWithController(controllerA, "info")); err != nil {
			t.Fatalf("LoadConfig: %v", err)
		}
		events = nil
		// Log level is engine state and must not churn the Host-owned controller.
		if err := ReloadConfig(testConfigWithController(controllerA, "debug")); err != nil {
			t.Fatalf("ReloadConfig: %v", err)
		}
		if err := ReloadConfig(""); err == nil {
			t.Fatal("invalid reload succeeded")
		}
		want := []string{"engine:" + controllerA, "reclaim"}
		if !reflect.DeepEqual(events, want) {
			t.Fatalf("same-controller reload events = %#v, want %#v", events, want)
		}
	})

	t.Run("changed controller reload waits for replacement", func(t *testing.T) {
		resetRuntimeStateForTest()
		setInitializedRuntimeStateForTest()
		events = nil
		if err := LoadConfig(testConfigWithController(controllerA, "info")); err != nil {
			t.Fatalf("LoadConfig: %v", err)
		}
		events = nil
		if err := ReloadConfig(testConfigWithController(controllerB, "info")); err != nil {
			t.Fatalf("ReloadConfig: %v", err)
		}
		want := []string{"full:" + controllerB, "ready:" + controllerB}
		if !reflect.DeepEqual(events, want) {
			t.Fatalf("changed-controller reload events = %#v, want %#v", events, want)
		}
	})

	t.Run("failed startup remains stoppable", func(t *testing.T) {
		resetRuntimeStateForTest()
		setInitializedRuntimeStateForTest()
		events = nil
		awaitControllerReady = func(controller controllerIdentity, _ time.Duration) error {
			events = append(events, "ready:"+controller.address)
			return errors.New("controller bind failed")
		}
		if err := LoadConfig(testConfigWithController(controllerA, "info")); err == nil {
			t.Fatal("LoadConfig succeeded despite controller readiness failure")
		}
		if err := Shutdown(); err != nil {
			t.Fatalf("Shutdown after failed startup: %v", err)
		}
		want := []string{
			"full:" + controllerA,
			"ready:" + controllerA,
			"parse-reset",
			"full:",
			"stopped:" + controllerA,
		}
		if !reflect.DeepEqual(events, want) {
			t.Fatalf("failed-start shutdown events = %#v, want %#v", events, want)
		}
	})

	t.Run("provider initialization failure rejects the applied runtime", func(t *testing.T) {
		resetRuntimeStateForTest()
		setInitializedRuntimeStateForTest()
		events = nil
		applyRouteAndEngine = func(cfg *config.Config) error {
			events = append(events, "full:"+cfg.Controller.ExternalController)
			return errors.New("initial provider \"missing\": open provider file: no such file")
		}
		awaitControllerReady = func(controller controllerIdentity, _ time.Duration) error {
			events = append(events, "ready:"+controller.address)
			return nil
		}

		err := LoadConfig(testConfigWithController(controllerA, "info"))
		if err == nil || !strings.Contains(err.Error(), "initial provider") {
			t.Fatalf("LoadConfig error = %v, want provider initialization failure", err)
		}
		state.mu.RLock()
		configLoaded := state.configLoaded
		appliedController := state.controller
		appliedRouteConfig := state.routeConfig
		state.mu.RUnlock()
		if configLoaded {
			t.Fatal("provider initialization failure published configLoaded")
		}
		if appliedController != (controllerIdentity{}) || appliedRouteConfig != "" {
			t.Fatalf(
				"provider initialization failure published route state = (%#v, %q)",
				appliedController,
				appliedRouteConfig,
			)
		}
		if !reflect.DeepEqual(events, []string{"full:" + controllerA}) {
			t.Fatalf("provider failure events = %#v", events)
		}
	})

	t.Run("post-publication retirement failure records the applied route", func(t *testing.T) {
		resetRuntimeStateForTest()
		setInitializedRuntimeStateForTest()
		events = nil
		retirementErr := errors.New("retired provider close failed")
		applyRouteAndEngine = func(cfg *config.Config) error {
			events = append(events, "full:"+cfg.Controller.ExternalController)
			if cfg.Controller.ExternalController != "" {
				return executor.NewPostPublishError(retirementErr)
			}
			return nil
		}
		awaitControllerReady = func(controller controllerIdentity, _ time.Duration) error {
			events = append(events, "ready:"+controller.address)
			return nil
		}

		err := LoadConfig(testConfigWithController(controllerA, "info"))
		if !errors.Is(err, retirementErr) || !executor.IsPostPublishError(err) {
			t.Fatalf("LoadConfig error = %v, want post-publication retirement failure", err)
		}
		state.mu.RLock()
		configLoaded := state.configLoaded
		appliedController := state.controller
		appliedRouteConfig := state.routeConfig
		state.mu.RUnlock()
		if !configLoaded {
			t.Fatal("post-publication failure did not record configLoaded")
		}
		if appliedController.address != controllerA || appliedRouteConfig == "" {
			t.Fatalf(
				"post-publication route state = (%#v, %q), want controller %q",
				appliedController,
				appliedRouteConfig,
				controllerA,
			)
		}
		if err := Shutdown(); err != nil {
			t.Fatalf("Shutdown after post-publication failure: %v", err)
		}
		want := []string{
			"full:" + controllerA,
			"ready:" + controllerA,
			"parse-reset",
			"full:",
			"stopped:" + controllerA,
		}
		if !reflect.DeepEqual(events, want) {
			t.Fatalf("post-publication shutdown events = %#v, want %#v", events, want)
		}
	})

	t.Run("shutdown clears the route and returns reset retirement failure", func(t *testing.T) {
		resetRuntimeStateForTest()
		setInitializedRuntimeStateForTest()
		events = nil
		resetRetirementErr := errors.New("reset retired provider close failed")
		applyRouteAndEngine = func(cfg *config.Config) error {
			events = append(events, "full:"+cfg.Controller.ExternalController)
			if cfg.Controller.ExternalController == "" {
				return executor.NewPostPublishError(resetRetirementErr)
			}
			return nil
		}
		awaitControllerReady = func(controller controllerIdentity, _ time.Duration) error {
			events = append(events, "ready:"+controller.address)
			return nil
		}

		if err := LoadConfig(testConfigWithController(controllerA, "info")); err != nil {
			t.Fatalf("LoadConfig: %v", err)
		}
		events = nil
		err := Shutdown()
		if !errors.Is(err, resetRetirementErr) || !executor.IsPostPublishError(err) {
			t.Fatalf("Shutdown error = %v, want reset retirement failure", err)
		}
		want := []string{
			"parse-reset",
			"full:",
			"stopped:" + controllerA,
		}
		if !reflect.DeepEqual(events, want) {
			t.Fatalf("shutdown reset events = %#v, want %#v", events, want)
		}
		state.mu.RLock()
		initialized := state.initialized
		configLoaded := state.configLoaded
		appliedController := state.controller
		appliedRouteConfig := state.routeConfig
		state.mu.RUnlock()
		if initialized || configLoaded || appliedController != (controllerIdentity{}) || appliedRouteConfig != "" {
			t.Fatalf(
				"Shutdown retained runtime state = initialized:%t loaded:%t controller:%#v route:%q",
				initialized,
				configLoaded,
				appliedController,
				appliedRouteConfig,
			)
		}
	})
}

func TestTrafficJSONHasStableCounters(t *testing.T) {
	state.mu.Lock()
	state.initialized = true
	state.mu.Unlock()
	defer func() {
		state.mu.Lock()
		state.initialized = false
		state.configLoaded = false
		state.homeDir = ""
		state.tempDir = ""
		state.platform = nil
		state.tun = nil
		state.mu.Unlock()
	}()

	payload, err := TrafficJSON()
	if err != nil {
		t.Fatal(err)
	}
	var counters map[string]int64
	if err := json.Unmarshal([]byte(payload), &counters); err != nil {
		t.Fatal(err)
	}
	rates, err := TrafficRatesJSON()
	var light map[string]int64
	if err != nil || json.Unmarshal([]byte(rates), &light) != nil || len(light) != 5 {
		t.Fatalf("display counters %q: %v", rates, err)
	}
	for _, name := range []string{"upload", "download", "activeCount", "sessionUpload", "sessionDownload"} {
		if n, ok := light[name]; !ok || n != counters[name] {
			t.Fatalf("display mismatch for %s", name)
		}
	}
	for _, key := range []string{"upload", "download", "uploadTotal", "downloadTotal", "sessionUpload", "sessionDownload"} {
		if _, ok := counters[key]; !ok {
			t.Fatalf("TrafficJSON omitted %q: %s", key, payload)
		}
	}
}

func TestConnectionsMonitorJSONPreservesConnectionEvidenceWithoutMemory(t *testing.T) {
	state.mu.Lock()
	initialized := state.initialized
	state.initialized = false
	state.mu.Unlock()
	t.Cleanup(func() {
		state.mu.Lock()
		state.initialized = initialized
		state.mu.Unlock()
	})
	if payload, err := ConnectionsMonitorJSON(); err == nil || payload != "" {
		t.Fatalf("monitor snapshot read before initialization: %q, %v", payload, err)
	}
	state.mu.Lock()
	state.initialized = true
	state.mu.Unlock()

	read := func(snapshot func() (string, error)) map[string]json.RawMessage {
		t.Helper()
		wire, err := snapshot()
		if err != nil {
			t.Fatal(err)
		}
		var result map[string]json.RawMessage
		if err := json.Unmarshal([]byte(wire), &result); err != nil {
			t.Fatal(err)
		}
		for _, key := range []string{"downloadTotal", "uploadTotal", "connections", "nodeTraffic"} {
			if _, ok := result[key]; !ok {
				t.Fatalf("missing %s in connection snapshot", key)
			}
		}
		return result
	}
	full, monitor := read(ConnectionsJSON), read(ConnectionsMonitorJSON)
	if _, ok := full["memory"]; !ok {
		t.Fatal("public connection snapshot lost memory")
	}
	if _, ok := monitor["memory"]; ok {
		t.Fatal("monitor snapshot includes memory")
	}
}

func TestConnectionsMonitorDeltaJSONCatchupAndShortTerminal(t *testing.T) {
	state.mu.Lock()
	initialized := state.initialized
	state.initialized = false
	state.mu.Unlock()
	manager := statistic.DefaultManager
	t.Cleanup(func() {
		manager.ResetRecentlyClosed()
		manager.ResetNodeTraffic()
		state.mu.Lock()
		state.initialized = initialized
		state.mu.Unlock()
	})
	if wire, err := ConnectionsMonitorDeltaJSON(""); err == nil || wire != "" {
		t.Fatalf("uninitialized monitor returned %q, %v", wire, err)
	}
	state.mu.Lock()
	state.initialized = true
	state.mu.Unlock()
	manager.ResetRecentlyClosed()
	manager.ResetNodeTraffic()
	type frame struct {
		Epoch, Cursor string
		Full          bool
		NodeTraffic   map[string]statistic.NodeTraffic
		Connections   []struct {
			ID, State string
			ClosedAt  time.Time
		}
	}
	read := func(cursor string) frame {
		t.Helper()
		wire, err := ConnectionsMonitorDeltaJSON(cursor)
		if err != nil {
			t.Fatal(err)
		}
		var result frame
		if err := json.Unmarshal([]byte(wire), &result); err != nil {
			t.Fatal(err)
		}
		return result
	}
	first := read("")
	now := time.Now()
	info := &statistic.TrackerInfo{UUID: utils.NewUUIDV4(), Start: now}
	manager.RememberClosedInfo(info, now)
	terminal := read(first.Cursor)
	if !first.Full || first.NodeTraffic == nil || terminal.Full || terminal.NodeTraffic != nil ||
		len(terminal.Connections) != 1 || terminal.Connections[0].ID != info.UUID.String() ||
		terminal.Connections[0].State != "closed" || !terminal.Connections[0].ClosedAt.Equal(now) {
		t.Fatalf("unexpected monitor frames: %#v, %#v", first, terminal)
	}
	if idle, err := ConnectionsMonitorDeltaJSON(terminal.Cursor); err != nil || idle != "" {
		t.Fatalf("steady-state payload = %q, %v", idle, err)
	}
	manager.ResetNodeTraffic()
	catchup := read(terminal.Cursor)
	if !catchup.Full || catchup.Epoch == terminal.Epoch || catchup.NodeTraffic == nil || len(catchup.Connections) != 0 {
		t.Fatalf("successor catchup = %#v", catchup)
	}
}

func TestAvailablePortReturnsTCPPort(t *testing.T) {
	port, err := AvailablePort()
	if err != nil {
		t.Fatal(err)
	}
	if port <= 0 || port > 65535 {
		t.Fatalf("AvailablePort returned %d", port)
	}
}

func TestSystemDNSAddressesNormalizesAndRejectsInvalidValues(t *testing.T) {
	addresses, err := systemDNSAddresses(" 1.1.1.1, ::ffff:8.8.8.8,1.1.1.1, 2001:db8::53, fe80::1%wlan0 ")
	if err != nil {
		t.Fatal(err)
	}
	want := []string{
		"1.1.1.1:53",
		"8.8.8.8:53",
		"[2001:db8::53]:53",
		"[fe80::1%wlan0]:53",
	}
	if !reflect.DeepEqual(addresses, want) {
		t.Fatalf("systemDNSAddresses = %#v, want %#v", addresses, want)
	}
	if addresses, err := systemDNSAddresses("   "); err != nil || addresses != nil {
		t.Fatalf("empty system DNS = (%#v, %v), want (nil, nil)", addresses, err)
	}
	for _, invalid := range []string{
		"0.0.0.0",
		"::",
		"dns.example",
		"1.1.1.1:53",
		"[2001:db8::53]:53",
		"1.1.1.1,",
	} {
		if _, err := systemDNSAddresses(invalid); err == nil {
			t.Fatalf("systemDNSAddresses(%q) succeeded", invalid)
		}
	}
}

func TestClearSystemDNSIsIdempotentAfterRuntimeShutdown(t *testing.T) {
	resetRuntimeStateForTest()
	original := applySystemDNSUpdate
	defer func() { applySystemDNSUpdate = original }()

	var calls int
	var applied []string
	applySystemDNSUpdate = func(addresses []string) error {
		calls++
		applied = append([]string(nil), addresses...)
		return nil
	}

	if err := UpdateSystemDNS("   "); err != nil {
		t.Fatalf("clear system DNS after shutdown: %v", err)
	}
	if calls != 1 || applied != nil {
		t.Fatalf("clear system DNS calls=%d addresses=%#v, want one nil update", calls, applied)
	}
	if err := UpdateSystemDNS("1.1.1.1"); err == nil {
		t.Fatal("non-empty system DNS update succeeded without an initialized runtime")
	}
	if calls != 1 {
		t.Fatalf("non-empty rejected update reached resolver: calls=%d", calls)
	}
}

func TestControllerReadinessRequiresTheConfiguredSecret(t *testing.T) {
	const secret = "host-secret"
	server := httptest.NewServer(http.HandlerFunc(func(response http.ResponseWriter, request *http.Request) {
		if request.URL.Path != "/version" || request.Header.Get("Authorization") != "Bearer "+secret {
			http.Error(response, "unauthorized", http.StatusUnauthorized)
			return
		}
		response.WriteHeader(http.StatusOK)
	}))
	defer server.Close()
	address := strings.TrimPrefix(server.URL, "http://")

	if err := waitControllerReady(controllerIdentity{address: address, secret: secret}, time.Second); err != nil {
		t.Fatalf("waitControllerReady: %v", err)
	}
	if err := waitControllerReady(
		controllerIdentity{address: address, secret: "wrong"},
		50*time.Millisecond,
	); err == nil {
		t.Fatal("waitControllerReady accepted a controller with the wrong secret")
	}
}

func TestSocketHookRemainsStableAcrossShutdown(t *testing.T) {
	root := t.TempDir()
	if err := Init(root, root, testPlatform{}); err != nil {
		t.Fatalf("Init: %v", err)
	}
	if dialer.DefaultSocketHook == nil {
		t.Fatal("Init did not install Mihomo socket hook")
	}
	before := reflect.ValueOf(dialer.DefaultSocketHook).Pointer()
	if err := Shutdown(); err != nil {
		t.Fatalf("Shutdown: %v", err)
	}
	if dialer.DefaultSocketHook == nil {
		t.Fatal("Shutdown removed process-stable Mihomo socket hook")
	}
	after := reflect.ValueOf(dialer.DefaultSocketHook).Pointer()
	if after != before {
		t.Fatalf("Shutdown replaced Mihomo socket hook: before=%#x after=%#x", before, after)
	}
}

func TestSocketHookCancelsLateDialAfterRuntimeRetirement(t *testing.T) {
	resetRuntimeStateForTest()

	err := protectSocket("tcp", "example.invalid:443", nil)
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("late socket hook error = %v, want context.Canceled", err)
	}
}

var (
	_ func(string, string, Platform) error             = Init
	_ func(string) error                               = ValidateConfig
	_ func(string) error                               = LoadConfig
	_ func(string) error                               = ReloadConfig
	_ func(int32, string, string, string, int32) error = StartTun
	_ func()                                           = StopTun
	_ func() error                                     = Shutdown
	_ func(string) error                               = UpdateSystemDNS
	_ func() (string, error)                           = ConnectionsJSON
	_ func() (string, error)                           = TrafficJSON
	_ func() (int32, error)                            = AvailablePort
)

// Both entry points serve Android. Keep the periodic one independent of
// the number of opt-in diagnostic fields added over time.
func BenchmarkTrafficDisplaySample(b *testing.B) {
	state.mu.Lock()
	previous := state.initialized
	state.initialized = true
	state.mu.Unlock()
	b.Cleanup(func() { state.mu.Lock(); state.initialized = previous; state.mu.Unlock() })
	for _, entry := range []struct {
		name string
		call func() (string, error)
	}{{"diagnostics", TrafficJSON}, {"display", TrafficRatesJSON}} {
		b.Run(entry.name, func(b *testing.B) {
			b.ReportAllocs()
			for b.Loop() {
				payload, err := entry.call()
				if err != nil || payload == "" {
					b.Fatal(err)
				}
			}
		})
	}
}
