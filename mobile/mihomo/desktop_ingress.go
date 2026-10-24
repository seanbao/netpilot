//go:build (linux && !android) || windows

package mihomo

import (
	"errors"
	"io"

	"github.com/metacubex/mihomo/component/resolver"
	"github.com/metacubex/mihomo/config"
	"github.com/metacubex/mihomo/hub/executor"
	"github.com/metacubex/mihomo/tunnel"
	"github.com/metacubex/mihomo/tunnel/statistic"
)

// Invalidate old verification tickets in the same critical section as native
// configuration publication. A failed preflight preserves the previous owner.
func ApplyDesktopConfig(cfg *config.Config) error {
	operations.Lock()
	defer operations.Unlock()
	err := executor.ApplyConfig(cfg, true)
	if err == nil || executor.IsPostPublishError(err) {
		lanProxy.closeSession()
		revokeDesktopOwner()
	}
	return err
}

func revokeDesktopOwner() {
	if job := targetVerifications.active; job != nil {
		job.cancel()
	}
	clearInstalledRoutePlanSnapshot()
	invalidateDNSCaptureLocked()
	currentRouteAuthorityOwner.Store(nil)
	currentOrdinaryCoreObservationBinding.Store(nil)
}

// BindDesktopIngress binds the shared catalog, verifier and selector machinery
// to the actual desktop listener. The coordinator owns its Close and OS routes.
func BindDesktopIngress(ingress io.Closer, yaml, epoch, hash string) error {
	operations.Lock()
	defer operations.Unlock()
	noteDNSLoadedArtifact(yaml)
	if ingress == nil || dnsLoadedArtifactSHA256 != hash {
		return errors.New("desktop ingress artifact mismatch")
	}
	lanProxy.closeSession()
	state.mu.Lock()
	state.initialized, state.configLoaded, state.tun = true, true, ingress
	if state.underlay == nil {
		state.underlay = &underlaySession{first: statistic.AdvanceUnderlayGeneration()}
	}
	state.mu.Unlock()
	tunnel.SetRouteResolutionSelector(selectInstalledRoutePlan)
	_, err := bindRouteAuthorityOwnerLocked(epoch, hash)
	if err != nil {
		return err
	}
	lanProxy.openSession()
	return nil
}

func RetireDesktopIngress() {
	operations.Lock()
	defer operations.Unlock()
	lanProxy.closeSession()
	revokeDesktopOwner()
	state.mu.Lock()
	retireUnderlayLocked()
	state.initialized, state.configLoaded, state.tun = false, false, nil
	state.mu.Unlock()
	dnsLoadedArtifactSHA256 = ""
	dnsSystemDNSPublicationToken = ""
	tunnel.ClearRouteResolutionSelector()
}

// Desktop DNS uses the OS resolver directly. The caller supplies the generation
// of an observed interface/DNS configuration, never values from an IPC ticket.
func PublishDesktopDNS(epoch, artifact string, generation uint64) (resolver.DNSObservationSource, error) {
	operations.Lock()
	defer operations.Unlock()
	owner := currentRouteAuthorityOwner.Load()
	if !owner.currentLocked() || owner.OwnerEpoch != epoch || owner.ArtifactSHA256 != artifact {
		return resolver.DNSObservationSource{}, errRouteAuthorityReadStale
	}
	network, dns, err := resolver.DNSObservationContextIDs(generation, generation, generation)
	if err != nil {
		return resolver.DNSObservationSource{}, err
	}
	dnsSystemDNSPublicationToken = freshDNSRuntimeToken()
	_, err = installDNSCaptureContextLocked(dnsCaptureInstall{ExpectedRuntimeToken: dnsRuntimeToken, ExpectedSystemDNSPublicationToken: dnsSystemDNSPublicationToken, Source: resolver.DNSObservationSource{
		OwnerEpoch: epoch, ArtifactSHA256: artifact, AndroidNetworkGeneration: generation, NetworkGeneration: generation, DNSEpoch: generation, NetworkContextID: network, DNSContextID: dns,
	}})
	if err != nil {
		return resolver.DNSObservationSource{}, err
	}
	return dnsCapture.source, nil
}
