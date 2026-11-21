//go:build linux && !android

package desktophost

import (
	"context"
	"errors"
	"os/exec"
	"slices"
	"strconv"
	"strings"
	"time"

	tun "github.com/metacubex/sing-tun"
)

func platformTunDNS(ctx context.Context, link string, setupErr error) tunDNSStatus {
	return verifyResolvedDNS(ctx, tun.SystemdResolvedActive(), link, setupErr, func(ctx context.Context, verb, link string) ([]byte, error) {
		cmd := exec.CommandContext(ctx, "/usr/bin/resolvectl", "--no-pager", verb, link)
		cmd.Env = []string{"LC_ALL=C", "SYSTEMD_COLORS=0"}
		return cmd.Output()
	})
}

// Read only this link, once per open, after sing-tun has finished all writes.
// Missing fields and unexpected servers are evidence of an incomplete setup.
func verifyResolvedDNS(ctx context.Context, active bool, link string, setupErr error, run func(context.Context, string, string) ([]byte, error)) tunDNSStatus {
	if !active {
		return tunDNSStatus{}
	}
	configured := false
	status := tunDNSStatus{TUNDNSConfigured: &configured}
	if setupErr != nil {
		status.TUNDNSWarning = setupErr.Error()
		return status
	}
	ctx, cancel := context.WithTimeout(ctx, 2*time.Second)
	defer cancel()
	for _, check := range []struct {
		verb string
		want []string
	}{
		{"dns", buildCapability().Tun.DnsAddresses},
		{"domain", []string{"~."}},
		{"default-route", []string{"yes"}},
	} {
		output, err := run(ctx, check.verb, link)
		if err != nil {
			var exit *exec.ExitError
			detail := err.Error()
			if errors.As(err, &exit) && len(exit.Stderr) > 0 {
				detail = strings.TrimSpace(string(exit.Stderr))
			}
			status.TUNDNSWarning = "resolvectl " + check.verb + ": " + detail
			return status
		}
		if !resolvedLinkMatches(string(output), link, check.want) {
			status.TUNDNSWarning = "systemd-resolved did not confirm " + check.verb + " on " + link
			return status
		}
	}
	configured = true
	return status
}

func resolvedLinkMatches(output, link string, want []string) bool {
	label, values, ok := strings.Cut(output, ":")
	fields := strings.Fields(label)
	if !ok || len(fields) != 3 || fields[0] != "Link" || fields[2] != "("+link+")" {
		return false
	}
	index, err := strconv.Atoi(fields[1])
	actual := strings.Fields(values)
	slices.Sort(actual)
	slices.Sort(want)
	return err == nil && index > 0 && slices.Equal(actual, want)
}
