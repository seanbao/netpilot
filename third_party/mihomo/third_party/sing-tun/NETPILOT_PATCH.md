# NetPilot embedded sing-tun lifecycle patch

- Module: `github.com/metacubex/sing-tun`
- Upstream version: `v0.4.21` (cached version timestamp `2026-06-20T07:37:28Z`)
- Upstream module sum: `h1:MjbPYytM240VH70lO182v2Sg/JthMmx6R6z6E2fCR2I=`
- Upstream go.mod sum: `h1:g4I/JNplDBhXLF+aQWgFbhNeJPSXQOWS9HvLeNvkgeA=`
- Upstream module ZIP SHA-256: `b5be84547fef5f0480ccf09a234d57b7312a12ea0a886b3834b656b0dd0689f9`
- Original license and copyright notice: `LICENSE`; additional upstream notices
  and required cross-platform runtime assets remain in their original paths.

Root NetPilot and standalone Mihomo builds replace this exact module with this
directory. Its sources are covered by the existing recursive Mihomo source
fingerprints and source archive. The upstream CI files, formatter configuration,
gitignore, and independent project Makefile are excluded, matching the enclosing
embedded fork's repository boundary. All Go sources, existing tests, assembly,
runtime assets, module files, README and notices are retained.

The embedded `internal/gtcpip.Address` formats IPv4 and IPv6 values with
`net/netip`. Prefix, subnet and IPv6 recursive DNS server diagnostics use
this text representation. The zero address value formats as an empty string.

On 2026-11-25 NetPilot changed `System.acceptLoop`. An accepted
connection whose source port has no TCP NAT session is closed before the loop
continues. The accept loop owns this rejected connection and has not handed it to
the handler. Successful session handoff, handler errors, existing close ordering,
half-close semantics and splice behavior are unchanged.

`stack_system_netpilot_test.go` checks real local socket-pair descriptor closure,
continued rejection after a close error, and successful handoff ownership through
handler completion. These host checks do not attribute or resolve the observed
Android pipe FD budget failure.

NetPilot changes recorded through 2026-12-07:

- Linux opens `/dev/net/tun` with `O_CLOEXEC` so a child cannot inherit the TUN descriptor. The `resolved` package shares D-Bus service names, link types and the non-activating `NameHasOwner` check with the desktop host.
- Linux bounds its D-Bus calls and checks authorization without an interactive prompt where older systemd versions require it. It sets link DNS with `SetLinkDNS`, the route-only root domain `~.` with `SetLinkDomains`, and the default route with `SetLinkDefaultRoute`. It reports configuration errors and calls `RevertLink` during link cleanup. Android supplies a stub because `VpnService` owns its DNS settings. The fork adds `github.com/godbus/dbus/v5` for these calls.
- Windows probes the embedded Wintun entry points for readiness without creating an adapter. StrictRoute’s Windows Filtering Platform DNS permits apply to the daemon process. The `internal/wintun/prebuilt-binaries-license.txt` notice accompanies the tracked 0.14.1 DLLs.
- Regression tests run the Linux link operations against a private D-Bus service, exercise rejection, partial failure and cleanup, and check the descriptor’s close-on-exec flag. The Windows regression checks the process and DNS conditions of the StrictRoute permits.

## TCP session ownership and batched forwarding, 2026-12-14

- `stack_system_nat.go` publishes a single association per TCP tuple. The
  reverse index uses lazy pages. Allocating and retiring an association requires
  a short critical section. Accepted traffic looks up its existing association
  without the allocator, a per-packet mutex or a time read. Wraparound skips
  occupied ports. Exhaustion leaves all existing sessions intact.
- `stack_system.go` starts both accept loops after NAT initialization, checks
  the synthetic peer and address family, and retains the NAT association until
  socket handling and close finish. Idle expiration still applies before accept
  and after close. Both system and mixed Linux loops start with an empty batch.
- The `TestNetpilotTCPNat` and `TestNetpilotSystemAccept` tests cover both IP
  families, checksums and payloads, first-packet contention, wrap and exhaustion,
  concurrent expiry, listener handoff, and cleanup. They run on the host.
