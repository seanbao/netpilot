package mihomo

import (
	"context"
	"hash/maphash"
	"net/netip"
	"strings"
	"time"

	"github.com/metacubex/mihomo/component/resolver"
	"github.com/seanbao/netpilot/internal/appservice"
	"github.com/seanbao/netpilot/internal/routing"
)

// A short-lived, read-only answer. It cannot keep the mapping reserved,
// mint a permit or dial. Retain no service, flow, packet or DNS message.
type backgroundResolvedPeer struct {
	observation resolver.FakeIPMappingObservation
	captureID   string
	address     netip.Addr
	until       time.Time
}

func (p *backgroundResolvedPeer) CurrentBackgroundPeer(admission appservice.RuntimeEnhancementTargetSelectionAdmissionWitness) (string, int64) {
	a, ok := admission.(*scopedEnhancementSelectionAdmission)
	if p == nil || !ok || a == nil || a.session == nil || len(a.selections) == 0 || p.observation == nil ||
		!time.Now().Before(p.until) || !a.selections[0].BackgroundMappingMatches(p.observation.IP()) ||
		!strings.EqualFold(strings.TrimSuffix(p.observation.Host(), "."), a.facts.Query.Target.Identity.Value) || !operations.TryRLock() {
		return "", 0
	}
	defer operations.RUnlock()
	if dnsCapture == nil || dnsCapture != a.session.dns || dnsCapture.revoked.Load() || dnsCapture.source.CaptureID != p.captureID ||
		resolver.DirectHostResolver != dnsCapture.direct || !p.observation.Current() || resolver.IsFakeIP(p.address) {
		return "", 0
	}
	return p.address.String(), p.until.UnixMilli()
}

func (j *scopedBackgroundJob) pinMapping() resolver.FakeIPMappingPin {
	if !j.original.BackgroundMappingMatches(j.address) || !operations.TryRLock() {
		return nil
	}
	defer operations.RUnlock()
	if dnsCapture == nil || j.session.dns != dnsCapture || dnsCapture.revoked.Load() || dnsCapture.direct == nil || resolver.DirectHostResolver != dnsCapture.direct {
		return nil
	}
	mapped, err := resolver.ObserveFakeIPMapping(j.address)
	if err != nil || mapped == nil || mapped.IP() != j.address || !strings.EqualFold(strings.TrimSuffix(mapped.Host(), "."), j.targetName) {
		return nil
	}
	pin, err := mapped.AcquirePin()
	if err != nil || pin == nil {
		return nil
	}
	j.mapping = mapped
	return pin
}

// Debit the name before DNS. If another hostname produced the same real
// endpoint, consume that lookup but never send another TLS pair to the IP.
func (b *backgroundBudget) recordResolved(now time.Time, name string, address netip.Addr) bool {
	id, ip := maphash.String(b.seed, name), maphash.String(b.seed, address.String())
	slot := -1
	for i, d := range b.recent {
		if d.at.IsZero() || now.Sub(d.at) >= 5*time.Minute {
			continue
		}
		if d.address == ip {
			return false
		}
		if d.name == id {
			slot = i
		}
	}
	if slot < 0 {
		return false
	}
	b.recent[slot].address = ip
	return true
}

func (j *scopedBackgroundJob) resolveMapped(ctx context.Context) bool {
	if !j.BackgroundCurrent(ctx) {
		return false
	}
	// Only the installed direct DNS owner can supply a real address.
	// The lookup consumes part of the pair's deadline, never extra time.
	deadline, cancel := context.WithTimeout(ctx, 800*time.Millisecond)
	defer cancel()
	source := j.session.dns
	observedRoutes.backgroundDNSChecks.Add(1)
	ips, expiry, err := source.direct.BackgroundAddresses(deadline, j.mapping)
	if err != nil || deadline.Err() != nil || len(ips) == 0 || !time.Now().Before(expiry) || !j.BackgroundCurrent(ctx) {
		return false
	}
	for _, ip := range ips {
		if _, ok := routing.PublicTargetAddress(ip.String()); !ok || ip.Is4() != j.address.Is4() || ip == j.address {
			return false
		}
	}
	answer := &backgroundResolvedPeer{observation: j.mapping, captureID: source.source.CaptureID, address: ips[0], until: expiry}
	if !j.scheduler.budget.recordResolved(time.Now(), j.targetName, answer.address) {
		observedRoutes.backgroundLimited.Add(1)
		return false
	}
	j.peer.Store(answer)
	if !j.BackgroundCurrent(ctx) {
		return false
	}
	observedRoutes.backgroundDNSReady.Add(1)
	return true
}

func (j *scopedBackgroundJob) BackgroundDestination() netip.Addr {
	if !j.started.Load() {
		return netip.Addr{}
	}
	if j.mapping == nil {
		return j.address
	}
	if p := j.peer.Load(); p != nil && time.Now().Before(p.until) {
		return p.address
	}
	return netip.Addr{}
}
