//go:build linux && !android

package tun

import (
	"fmt"
	"net/netip"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/metacubex/sing/common/logger"
)

type resolvedTestLog struct {
	logger.Logger
	warnings []string
}

func (l *resolvedTestLog) Warn(args ...any) { l.warnings = append(l.warnings, fmt.Sprint(args...)) }
func (*resolvedTestLog) Debug(...any)       {}

// Exercise the actual command line, including the flags understood by Ubuntu's
// resolvectl, without touching the host's TUN interfaces or system bus.
func TestResolvedLinkCommands(t *testing.T) {
	const ctl = `#!/bin/sh
printf '%s\n' "$*" >> "$RESOLVED_TEST_CALLS"
case "$*" in
  'dns NetPilot 198.18.0.2 fdfe:dcba:9876::2'|'domain NetPilot ~.'|'default-route NetPilot true'|'revert NetPilot') ;;
  *) exit 2 ;;
esac
if [ "$1" = "$RESOLVED_TEST_REJECT" ]; then
  echo 'Interactive authentication required' >&2
  exit 1
fi
`
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "resolvectl"), []byte(ctl), 0700); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", dir)
	commands := []string{"dns NetPilot 198.18.0.2 fdfe:dcba:9876::2", "domain NetPilot ~.", "default-route NetPilot true"}
	for _, rejected := range []string{"", "dns", "domain", "default-route", "revert"} {
		t.Run("reject_"+rejected, func(t *testing.T) {
			log := new(resolvedTestLog)
			link := &NativeTun{options: Options{Name: "NetPilot", Logger: log,
				Inet4Address: []netip.Prefix{netip.MustParsePrefix("198.18.0.1/30")},
				Inet6Address: []netip.Prefix{netip.MustParsePrefix("fdfe:dcba:9876::1/126")}}}
			calls := filepath.Join(t.TempDir(), "calls")
			t.Setenv("RESOLVED_TEST_CALLS", calls)
			t.Setenv("RESOLVED_TEST_REJECT", rejected)
			err := link.setSearchDomainForSystemdResolved()
			want := slices.Clone(commands)
			if rejected != "" && rejected != "revert" {
				if err == nil || !strings.Contains(err.Error(), "Interactive authentication required") {
					t.Fatalf("missing resolver error: %v", err)
				}
				index := slices.IndexFunc(want, func(s string) bool { return strings.HasPrefix(s, rejected+" ") })
				want = want[:index+1]
			} else if err != nil {
				t.Fatal(err)
			}
			link.unsetSearchDomainForSystemdResolved()
			data, err := os.ReadFile(calls)
			if err != nil || !slices.Equal(strings.Split(strings.TrimSpace(string(data)), "\n"), append(want, "revert NetPilot")) {
				t.Fatalf("resolvectl calls: %q, %v", data, err)
			}
			if rejected == "" && len(log.warnings) != 0 || rejected != "" && (len(log.warnings) != 1 ||
				!strings.Contains(log.warnings[0], "resolvectl "+rejected+" NetPilot") || !strings.Contains(log.warnings[0], "Interactive authentication required")) {
				t.Fatalf("logged warnings: %v", log.warnings)
			}
		})
	}
}
