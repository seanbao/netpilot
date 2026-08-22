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

The only upstream production change is in `System.acceptLoop`: an accepted
connection whose source port has no TCP NAT session is closed before the loop
continues. The accept loop owns this rejected connection and has not handed it to
the handler. Successful session handoff, handler errors, existing close ordering,
half-close semantics and splice behavior are unchanged.

`stack_system_netpilot_test.go` checks real local socket-pair descriptor closure,
continued rejection after a close error, and successful handoff ownership through
handler completion. These host checks do not attribute or resolve the observed
Android pipe FD budget failure.
