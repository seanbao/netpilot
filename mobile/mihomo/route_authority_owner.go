package mihomo

import (
	"encoding/json"
	"errors"
	"io"
	"reflect"
	"sync/atomic"

	"github.com/metacubex/mihomo/tunnel"
	"github.com/metacubex/mihomo/tunnel/statistic"
)

// This binding is established by the Android monitor under its lifecycle
// fence. It is tied to actual loaded bytes and the retained TUN object, not a
// profile label or an OP141 caller's claim. No routing permission is granted.
type routeAuthorityOwner struct {
	OwnerEpoch     string `json:"owner_epoch"`
	ArtifactSHA256 string `json:"artifact_sha256"`
	RuntimeToken   string `json:"native_runtime_token"`
	tun            io.Closer
	closeBatch     *statistic.TrackerCloseBatch // guarded by operations
	transferTrials *nativeTransferTrialRegistry // control-lane initialization; registry owns its synchronization
}

var currentRouteAuthorityOwner atomic.Pointer[routeAuthorityOwner]

// BindRouteAuthorityOwnerJSON joins the Host's current monitor owner to the
// actual native runtime. Host must invoke it under the same lifecycle fence as
// install and clear, before calling Core outside that fence.
func BindRouteAuthorityOwnerJSON(ownerEpoch, expectedArtifactSHA256 string) (string, error) {
	if !validRouteObservationOwnerEpoch(ownerEpoch) {
		return "", errors.New("route catalog owner is invalid")
	}
	operations.Lock()
	defer operations.Unlock()
	return bindRouteAuthorityOwnerLocked(ownerEpoch, expectedArtifactSHA256)
}

func bindRouteAuthorityOwnerLocked(ownerEpoch, expectedArtifactSHA256 string) (string, error) {
	if !validRouteObservationOwnerEpoch(ownerEpoch) {
		return "", errors.New("route catalog owner is invalid")
	}
	state.mu.RLock()
	tun := state.tun
	active := state.initialized && state.configLoaded && tun != nil
	state.mu.RUnlock()
	if !active || !reflect.TypeOf(tun).Comparable() || expectedArtifactSHA256 != dnsLoadedArtifactSHA256 || dnsLoadedArtifactSHA256 == "" || dnsRuntimeToken == "" {
		return "", errRouteAuthorityReadStale
	}
	owner := &routeAuthorityOwner{OwnerEpoch: ownerEpoch, ArtifactSHA256: dnsLoadedArtifactSHA256, RuntimeToken: dnsRuntimeToken, tun: tun}
	if prior := currentRouteAuthorityOwner.Load(); prior != nil && prior.OwnerEpoch == owner.OwnerEpoch && prior.ArtifactSHA256 == owner.ArtifactSHA256 && prior.RuntimeToken == owner.RuntimeToken && prior.tun == owner.tun {
		owner = prior
	}
	if owner.transferTrials == nil {
		owner.transferTrials = transferTrialRegistryForOwner(owner)
	}
	currentRouteAuthorityOwner.Store(owner)
	tunnel.SetRouteObservedTargetMatchObserver(recordNativeObservedTargetMatch)
	tunnel.SetRouteObservedTCPSettlementObserver(func(observed *tunnel.RouteObservedTargetMatch) {
		signalRuntimeTemporaryTargetObservation(observed)
		signalRuntimePersistentScopedObservation(observed)
	})
	encoded, err := json.Marshal(owner)
	return string(encoded), err
}

// RouteAuthorityOwnerJSON reads only a still-current native-bound Host owner.
// It does not reconstruct or acquire a replacement owner.
func RouteAuthorityOwnerJSON() (string, error) {
	operations.RLock()
	defer operations.RUnlock()
	owner := currentRouteAuthorityOwner.Load()
	if !owner.currentLocked() {
		return "", errRouteAuthorityReadStale
	}
	encoded, err := json.Marshal(owner)
	return string(encoded), err
}

// ClearRouteAuthorityOwner is an exact-owner CAS. A delayed old monitor cannot
// revoke a successor's catalog authority.
func ClearRouteAuthorityOwner(ownerEpoch string) {
	operations.Lock()
	defer operations.Unlock()
	if owner := currentRouteAuthorityOwner.Load(); owner != nil && owner.OwnerEpoch == ownerEpoch {
		currentRouteAuthorityOwner.Store(nil)
		ClearOrdinaryRouteObservation(ownerEpoch)
	}
}

func (owner *routeAuthorityOwner) currentLocked() bool {
	if owner == nil || owner.ArtifactSHA256 != dnsLoadedArtifactSHA256 || owner.RuntimeToken != dnsRuntimeToken {
		return false
	}
	state.mu.RLock()
	defer state.mu.RUnlock()
	return state.initialized && state.configLoaded && state.tun == owner.tun
}
