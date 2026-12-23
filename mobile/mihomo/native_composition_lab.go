//go:build netpilot_native_composition

package mihomo

import (
	"crypto/sha256"
	"crypto/x509"
	"encoding/json"
	"fmt"
	"sync"
	"sync/atomic"
	"time"

	"github.com/metacubex/mihomo/component/resolver"
	nativeconfig "github.com/metacubex/mihomo/config"
	"github.com/metacubex/mihomo/tunnel"
	"github.com/seanbao/netpilot/internal/targetverify"
)

// This explicit host-test build tag supplies only a TUN lifecycle/platform
// fixture. The loaded configuration, parser, owner, DNS capture, original
// occurrences, Core permissions and every socket remain production objects.
// Android/AAR builds never enable netpilot_native_composition.
type nativeCompositionTun struct{ closed atomic.Bool }

func (t *nativeCompositionTun) Close() error { t.closed.Store(true); return nil }

type nativeCompositionPlatform struct{}

func (nativeCompositionPlatform) ProtectSocket(int32) bool                     { return true }
func (nativeCompositionPlatform) BackgroundHandshakeAllowed(int64, int64) bool { return false }

func (nativeCompositionPlatform) ResolveConnectionOwner(int32, string, int32, string, int32) *ConnectionOwner {
	return nil
}

// Only this explicit host-test tag can isolate the original observer's queue.
// The buffer/observer objects never change; original pending custody is saved
// by pointer, without copying mutexes/atomics or acknowledging any old row.
type nativeCompositionQueueState struct {
	epoch                                            string
	ring                                             []routeAttemptBufferEntry
	head, size                                       int
	nextSequence, acknowledgedThrough                uint64
	pending                                          *routeAttemptBatch
	pendingWitnessEntries                            []routeAttemptBufferEntry
	lastAck                                          *routeAttemptAcknowledgement
	offered, capacity, contended, invalid, exhausted uint64
}

func nativeCompositionSaveQueue(b *routeAttemptObservationBuffer) nativeCompositionQueueState {
	return nativeCompositionQueueState{b.epoch, b.ring, b.head, b.size, b.nextSequence, b.acknowledgedThrough,
		b.pending.Load(), b.pendingWitnessEntries, b.lastAck, b.offered.Load(), b.droppedCapacity.Load(), b.droppedContended.Load(), b.droppedInvalid.Load(), b.droppedExhausted.Load()}
}

func nativeCompositionRestoreQueue(b *routeAttemptObservationBuffer, v nativeCompositionQueueState) {
	b.epoch, b.ring, b.head, b.size = v.epoch, v.ring, v.head, v.size
	b.nextSequence, b.acknowledgedThrough, b.lastAck = v.nextSequence, v.acknowledgedThrough, v.lastAck
	b.pendingWitnessEntries = v.pendingWitnessEntries
	b.pending.Store(v.pending)
	b.retained.Store(int32(v.size))
	// Offers increment these counters outside b.mu. Preserve both the old
	// values and every increment on either side of the restore boundary.
	b.offered.Add(v.offered)
	b.droppedCapacity.Add(v.capacity)
	b.droppedContended.Add(v.contended)
	b.droppedInvalid.Add(v.invalid)
	b.droppedExhausted.Add(v.exhausted)
}

// Caller holds b.mu. Swap provides each counter's exact isolation boundary;
// a concurrent increment is either in old or remains in b, never overwritten.
func nativeCompositionTakeQueue(b, fresh *routeAttemptObservationBuffer) nativeCompositionQueueState {
	old := nativeCompositionSaveQueue(b)
	old.offered = b.offered.Swap(0)
	old.capacity = b.droppedCapacity.Swap(0)
	old.contended = b.droppedContended.Swap(0)
	old.invalid = b.droppedInvalid.Swap(0)
	old.exhausted = b.droppedExhausted.Swap(0)
	nativeCompositionRestoreQueue(b, nativeCompositionSaveQueue(fresh))
	return old
}

var nativeCompositionQueueCustody struct {
	sync.Mutex
	active bool
	failed []struct {
		buffer       *routeAttemptObservationBuffer
		old, fixture nativeCompositionQueueState
	}
}

func nativeCompositionRestoreIsolatedQueue(b *routeAttemptObservationBuffer, old nativeCompositionQueueState, oldBinding *ordinaryCoreObservationBinding) error {
	b.mu.Lock()
	fixture := nativeCompositionSaveQueue(b)
	nativeCompositionRestoreQueue(b, old)
	b.mu.Unlock()
	currentOrdinaryCoreObservationBinding.Store(oldBinding)
	nativeCompositionQueueCustody.Lock()
	defer nativeCompositionQueueCustody.Unlock()
	nativeCompositionQueueCustody.active = false
	if fixture.size != 0 || fixture.pending != nil {
		nativeCompositionQueueCustody.failed = append(nativeCompositionQueueCustody.failed, struct {
			buffer       *routeAttemptObservationBuffer
			old, fixture nativeCompositionQueueState
		}{b, old, fixture})
		return fmt.Errorf("native fixture retained %d unacknowledged rows and both queue custodies; old queue restored", fixture.size)
	}
	return nil
}

// This tag-only helper is opt-in; existing lab callers keep their semantics.
// On error, bounded private retention preserves both old and fixture custody,
// while restoring the old queue and returning an explicit cleanup failure.
func BeginNativeCompositionLabWithIsolatedOrdinaryQueue(yaml, ownerEpoch string, roots ...*x509.CertPool) (func() error, error) {
	fresh, err := newRouteAttemptObservationBuffer(routeAttemptBufferCapacity)
	if err != nil || routeAttemptObservationInitializationError != nil {
		return nil, fmt.Errorf("native fixture queue unavailable: %v / %v", err, routeAttemptObservationInitializationError)
	}
	nativeCompositionQueueCustody.Lock()
	if nativeCompositionQueueCustody.active || len(nativeCompositionQueueCustody.failed) >= 4 {
		nativeCompositionQueueCustody.Unlock()
		return nil, fmt.Errorf("native fixture queue custody busy or retention full")
	}
	nativeCompositionQueueCustody.active = true
	nativeCompositionQueueCustody.Unlock()
	b := routeAttemptObservations
	b.mu.Lock()
	old := nativeCompositionTakeQueue(b, fresh)
	b.mu.Unlock()
	oldBinding := currentOrdinaryCoreObservationBinding.Load()
	var once sync.Once
	var restoreError error
	restore := func() error {
		once.Do(func() {
			restoreError = nativeCompositionRestoreIsolatedQueue(b, old, oldBinding)
		})
		return restoreError
	}
	cleanup, err := BeginNativeCompositionLab(yaml, ownerEpoch, roots...)
	if err != nil {
		if retained := restore(); retained != nil {
			return nil, fmt.Errorf("%w; %v", err, retained)
		}
		return nil, err
	}
	return func() error { cleanup(); return restore() }, nil
}

func BeginNativeCompositionLab(yaml, ownerEpoch string, roots ...*x509.CertPool) (func(), error) {
	parsed, err := nativeconfig.Parse([]byte(yaml))
	if err != nil {
		return nil, err
	}
	oldRules, oldRPs, oldProxies, oldProviders, oldMode, oldStatus := tunnel.Rules(), tunnel.RuleProviders(), tunnel.Proxies(), tunnel.Providers(), tunnel.Mode(), tunnel.Status()
	operations.Lock()
	state.mu.Lock()
	oldInitialized, oldLoaded, oldTun, oldPlatform := state.initialized, state.configLoaded, state.tun, state.platform
	state.initialized, state.configLoaded, state.tun, state.platform = true, true, &nativeCompositionTun{}, nativeCompositionPlatform{}
	state.mu.Unlock()
	oldOwner, oldCatalog, oldNative, oldDNS, oldPublication, oldArtifact, oldRuntime := currentRouteAuthorityOwner.Load(), currentRouteAuthorityRead, currentRouteNativeInspection, dnsCapture, dnsSystemDNSPublicationToken, dnsLoadedArtifactSHA256, dnsRuntimeToken
	oldLedger := targetVerifications
	if len(roots) != 0 {
		targetVerifications = &targetVerificationLedger{engine: targetverify.New(roots[0]), jobs: map[string]*targetVerificationJob{}}
	}
	currentRouteAuthorityRead, currentRouteNativeInspection, dnsCapture = nil, nil, nil
	dnsSystemDNSPublicationToken = freshDNSRuntimeToken()
	noteDNSLoadedArtifact(yaml)
	operations.Unlock()
	cleanup := func() {
		if len(roots) != 0 {
			operations.Lock()
			active := targetVerifications.active
			if active != nil {
				active.cancel()
			}
			operations.Unlock()
			until := time.Now().Add(2 * time.Second)
			for active != nil && time.Now().Before(until) {
				operations.Lock()
				active = targetVerifications.active
				operations.Unlock()
				if active != nil {
					time.Sleep(time.Millisecond)
				}
			}
		}
		clearInstalledRoutePlanSnapshot()
		operations.Lock()
		invalidateDNSCaptureLocked()
		state.mu.Lock()
		state.initialized, state.configLoaded, state.tun, state.platform = oldInitialized, oldLoaded, oldTun, oldPlatform
		state.mu.Unlock()
		currentRouteAuthorityOwner.Store(oldOwner)
		targetVerifications = oldLedger
		currentRouteAuthorityRead, currentRouteNativeInspection, dnsCapture = oldCatalog, oldNative, oldDNS
		dnsSystemDNSPublicationToken, dnsLoadedArtifactSHA256, dnsRuntimeToken = oldPublication, oldArtifact, oldRuntime
		operations.Unlock()
		if oldDNS != nil {
			_ = resolver.SetDNSObservationSource(oldDNS.source)
		} else {
			resolver.ClearDNSObservationSource()
		}
		tunnel.UpdateProxies(oldProxies, oldProviders)
		tunnel.UpdateRules(oldRules, nil, oldRPs)
		tunnel.SetMode(oldMode)
		tunnel.ClearRouteResolutionSelector()
		if oldStatus == tunnel.Running {
			tunnel.OnRunning()
		} else if oldStatus == tunnel.Inner {
			tunnel.OnInnerLoading()
		} else {
			tunnel.OnSuspend()
		}
		for _, p := range parsed.Proxies {
			_ = p.Close()
		}
		for _, pd := range parsed.Providers {
			if closer, ok := pd.(interface{ Close() error }); ok {
				_ = closer.Close()
			}
		}
	}
	tunnel.UpdateProxies(parsed.Proxies, parsed.Providers)
	tunnel.UpdateRules(parsed.Rules, parsed.SubRules, parsed.RuleProviders)
	tunnel.SetMode(tunnel.Rule)
	tunnel.OnInnerLoading()
	tunnel.SetRouteResolutionSelector(selectInstalledRoutePlan)
	artifact := fmt.Sprintf("sha256:%x", sha256.Sum256([]byte(yaml)))
	if _, err := BindRouteAuthorityOwnerJSON(ownerEpoch, artifact); err != nil {
		cleanup()
		return nil, err
	}
	operations.Lock()
	request := dnsCaptureInstall{ExpectedRuntimeToken: dnsRuntimeToken, ExpectedSystemDNSPublicationToken: dnsSystemDNSPublicationToken, Source: resolver.DNSObservationSource{OwnerEpoch: ownerEpoch, ArtifactSHA256: artifact, AndroidNetworkGeneration: 7, NetworkGeneration: 3, DNSEpoch: 2, NetworkContextID: "dns-network-v1:7:3", DNSContextID: "dns-network-v1:7:3:dns:2"}}
	operations.Unlock()
	encoded, _ := json.Marshal(request)
	if _, err := InstallDNSCaptureContextJSON(string(encoded)); err != nil {
		cleanup()
		return nil, err
	}
	return cleanup, nil
}
