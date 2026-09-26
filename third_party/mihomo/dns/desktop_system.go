//go:build (linux && !android) || windows

package dns

// DesktopSystemServers reads the same OS resolver configuration as Mihomo's
// system upstream, so a desktop verification ticket can fence DNS changes.
func DesktopSystemServers() ([]string, error) { return dnsReadConfig() }
