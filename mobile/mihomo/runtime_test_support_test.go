package mihomo

// Shared state helpers also support cross-platform snapshot tests. OS-specific
// descriptor and listener tests remain in their platform-constrained file.
type testPlatform struct{}

func (testPlatform) ProtectSocket(int32) bool                     { return true }
func (testPlatform) BackgroundHandshakeAllowed(int64, int64) bool { return false }

func (testPlatform) ResolveConnectionOwner(int32, string, int32, string, int32) *ConnectionOwner {
	return nil
}

func testConfigWithController(address string, logLevel string) string {
	return `
mixed-port: 0
log-level: ` + logLevel + `
proxies:
  - name: direct-node
    type: direct
proxy-groups:
  - name: select
    type: select
    proxies: [direct-node]
rules:
  - MATCH,select
external-controller: ` + address + `
secret: netpilot-host-secret
`
}

func setInitializedRuntimeStateForTest() {
	state.mu.Lock()
	state.initialized = true
	state.configLoaded = false
	state.platform = testPlatform{}
	state.mu.Unlock()
}

func resetRuntimeStateForTest() {
	state.mu.Lock()
	listener := state.tun
	state.initialized = false
	state.configLoaded = false
	state.homeDir = ""
	state.tempDir = ""
	state.platform = nil
	state.tun = nil
	state.controller = controllerIdentity{}
	state.routeConfig = ""
	state.mu.Unlock()
	if listener != nil {
		_ = listener.Close()
	}
}
