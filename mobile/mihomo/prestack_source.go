package mihomo

import (
	"context"
	"errors"
	"io"
	"reflect"
	"strconv"
	"time"

	"github.com/metacubex/mihomo/component/resolver"
	LC "github.com/metacubex/mihomo/listener/config"
	"github.com/metacubex/mihomo/listener/sing_tun"
	"github.com/metacubex/mihomo/tunnel"
	"github.com/seanbao/netpilot/internal/appservice"
)

type prestackObservationInput struct {
	Observation                       ordinaryObservationInstall `json:"observation"`
	ExpectedSystemDNSPublicationToken string                     `json:"expected_system_dns_publication_token"`
}

var newPrestackTunListener = func(options LC.Tun, gate *sing_tun.StartupDispatchGate, initialize func(io.Closer) error) (tunListenerStartResult, error) {
	listener, err := sing_tun.NewWithStartupGate(options, tunnel.Tunnel, gate, func(real *sing_tun.Listener) error { return initialize(real) })
	return tunListenerStartResult{listener: listener, descriptorOwnershipTransferred: true}, err
}

// No-op observation seam for deterministic startup/Stop interleaving tests.
// It carries no payload/source/capability and performs no production work.
var beforePrestackDispatchRelease = func() {}

// Separates the final current-source read from gate publication in tests.
var beforePrestackGateRelease = func() {}

// StartTunWithObservationJSON accepts original trusted Host apply/underlay
// context, not business facts or permission. A real constructed listener is
// bound before stack business dispatch; dispatch opens only after startup GC
// and the operations fence have completed. No payload queue is created.
func StartTunWithObservationJSON(fd int32, stack, gateway, dnsHijack string, mtu int32, encoded string) error {
	return startTunWithObservation(appservice.DefaultService(), fd, stack, gateway, dnsHijack, mtu, encoded)
}

func startTunWithObservation(service *appservice.Service, fd int32, stack, gateway, dnsHijack string, mtu int32, encoded string) (err error) {
	if service == nil || len(encoded) == 0 || len(encoded) > 12288 {
		return appservice.ErrRuntimeOrdinaryTargetObservation
	}
	var input prestackObservationInput
	if e := decodeDNSRecovery(encoded, &input); e != nil {
		return e
	}
	o := input.Observation
	if !o.OriginalApply || !validRouteObservationOwnerEpoch(o.OwnerEpoch) || len(input.ExpectedSystemDNSPublicationToken) != 32 {
		return appservice.ErrRuntimeOrdinaryTargetObservation
	}
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	if e := service.ValidateRuntimeOriginalAppliedObservationBinding(ctx, o.Profile, o.ConfigurationRevision, o.ArtifactSHA256, o.MinimumStateVersion); e != nil {
		return e
	}
	gate := sing_tun.NewStartupDispatchGate()
	operations.Lock()
	locked := true
	var ownedTun io.Closer
	var ownedOwner *routeAuthorityOwner
	var ownedDNS *dnsCaptureState
	var ownedBinding *ordinaryCoreObservationBinding
	factorySucceeded := false
	defer func() {
		if recovered := recover(); recovered != nil {
			err = errors.New("pre-stack startup initialization panicked")
			gate.Abort()
			if factorySucceeded && ownedTun != nil {
				_ = ownedTun.Close()
			}
		}
		if err != nil {
			gate.Abort()
			if !locked {
				operations.Lock()
				locked = true
			}
			if currentOrdinaryCoreObservationBinding.Load() == ownedBinding && ownedBinding != nil {
				currentOrdinaryCoreObservationBinding.CompareAndSwap(ownedBinding, nil)
			}
			if ownedOwner != nil {
				currentRouteAuthorityOwner.CompareAndSwap(ownedOwner, nil)
			}
			if ownedDNS != nil && dnsCapture == ownedDNS {
				invalidateDNSCaptureLocked()
			}
			state.mu.Lock()
			if ownedTun != nil && reflect.TypeOf(ownedTun).Comparable() && state.tun == ownedTun {
				state.tun = nil
			}
			state.mu.Unlock()
		}
		if locked {
			operations.Unlock()
		}
	}()
	initialize := func(real io.Closer) error {
		if real == nil || !reflect.TypeOf(real).Comparable() || dnsLoadedArtifactSHA256 != o.ArtifactSHA256 || dnsSystemDNSPublicationToken != input.ExpectedSystemDNSPublicationToken {
			return appservice.ErrRuntimeOrdinaryTargetObservation
		}
		state.mu.Lock()
		if state.tun != nil {
			state.mu.Unlock()
			return errors.New("pre-stack TUN owner already exists")
		}
		state.tun = real
		state.mu.Unlock()
		ownedTun = real
		if _, e := bindRouteAuthorityOwnerLocked(o.OwnerEpoch, o.ArtifactSHA256); e != nil {
			return e
		}
		ownedOwner = currentRouteAuthorityOwner.Load()
		networkID := "dns-network-v1:" + strconv.FormatUint(o.Network.AndroidNetworkGeneration, 10) + ":" + strconv.FormatUint(o.Network.Revision, 10)
		source := resolver.DNSObservationSource{OwnerEpoch: o.OwnerEpoch, ArtifactSHA256: o.ArtifactSHA256, AndroidNetworkGeneration: o.Network.AndroidNetworkGeneration,
			NetworkGeneration: o.Network.Revision, DNSEpoch: o.Network.DNSEpoch, NetworkContextID: networkID, DNSContextID: networkID + ":dns:" + strconv.FormatUint(o.Network.DNSEpoch, 10)}
		if _, e := installDNSCaptureContextLocked(dnsCaptureInstall{ExpectedRuntimeToken: dnsRuntimeToken, ExpectedSystemDNSPublicationToken: input.ExpectedSystemDNSPublicationToken, Source: source}); e != nil {
			return e
		}
		ownedDNS = dnsCapture
		b, e := bindOrdinaryCoreObservationLocked(o.Profile, o.ConfigurationRevision, o.Network, service)
		if e != nil {
			return e
		}
		ownedBinding = b
		return nil
	}
	err = startTunLocked(fd, stack, gateway, dnsHijack, mtu, func(options LC.Tun) (tunListenerStartResult, error) {
		result, e := newPrestackTunListener(options, gate, initialize)
		factorySucceeded = e == nil && result.descriptorOwnershipTransferred && result.listener != nil
		if factorySucceeded && (ownedTun == nil || !reflect.TypeOf(result.listener).Comparable() || result.listener != ownedTun) {
			gate.Abort()
			_ = result.listener.Close()
			if ownedTun != nil {
				_ = ownedTun.Close()
			}
			e = errors.New("pre-stack initialized listener differs from returned owner")
			factorySucceeded = false
		}
		return result, e
	})
	if err != nil {
		return err
	}
	if ownedTun == nil || ownedOwner == nil || ownedDNS == nil || ownedBinding == nil {
		return errors.New("pre-stack factory omitted source initialization")
	}
	operations.Unlock()
	locked = false
	beforePrestackDispatchRelease()
	cancel()
	ctx, cancel = context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	// Revalidate the original Core compilation after Native construction. A
	// config/source race remains closed at the same gate; no old source renews.
	if e := service.ValidateRuntimeOriginalAppliedObservationBinding(ctx, o.Profile, o.ConfigurationRevision, o.ArtifactSHA256, o.MinimumStateVersion); e != nil {
		err = e
		gate.Abort()
		_ = ownedTun.Close()
		return err
	}
	if !ownedBinding.current() {
		err = appservice.ErrRuntimeOrdinaryTargetObservation
		gate.Abort()
		_ = ownedTun.Close()
		return err
	}
	beforePrestackGateRelease()
	operations.Lock()
	locked = true
	if !gate.Release() {
		err = errors.New("pre-stack dispatch retired before release")
		gate.Abort()
		_ = ownedTun.Close()
		return err
	}
	lanProxy.openSession()
	return nil
}
