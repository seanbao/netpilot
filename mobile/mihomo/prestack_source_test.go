//go:build !windows

package mihomo

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"os"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	LC "github.com/metacubex/mihomo/listener/config"
	"github.com/metacubex/mihomo/listener/sing_tun"
	"github.com/seanbao/netpilot/internal/model"
	"golang.org/x/sys/unix"
)

type prestackTestResource struct {
	fd          int
	gate        *sing_tun.StartupDispatchGate
	calls       atomic.Int32
	once        sync.Once
	beforeClose func()
}

func (r *prestackTestResource) AbortStartupDispatch() { r.gate.Abort() }

func (r *prestackTestResource) Close() error {
	var err error
	r.once.Do(func() {
		if r.beforeClose != nil {
			r.beforeClose()
		}
		r.calls.Add(1)
		r.gate.Abort()
		err = closeFileDescriptor(r.fd)
	})
	return err
}

func prestackTestSubject(t *testing.T) (enhancementGrantNativeFixture, prestackObservationInput, int32) {
	t.Helper()
	f := newEnhancementGrantNativeFixtureWithYAML(t, strings.Replace(enhancementGrantNativeYAML, "direct.example", "prestack.example", 1))
	planning := scopedEnhancementDNSPlanning(t, f)
	config := enhancementGrantNativeConfig(t, f.service, f.profile.ID)
	operations.Lock()
	state.mu.Lock()
	priorTun := state.tun
	state.tun = nil
	state.mu.Unlock()
	if priorTun != nil {
		_ = priorTun.Close()
	}
	token := dnsSystemDNSPublicationToken
	priorBinding := currentOrdinaryCoreObservationBinding.Load()
	operations.Unlock()
	t.Cleanup(func() { currentOrdinaryCoreObservationBinding.Store(priorBinding) })
	network := model.RuntimeNetworkContextObservation{AndroidNetworkGeneration: planning.Network.AndroidNetworkGeneration, Revision: planning.Network.Generation, Transport: string(planning.Network.Transport), Metered: planning.Network.Metered,
		IPv4Available: planning.Network.IPv4Available, IPv6Available: planning.Network.IPv6Available, DNSEpoch: planning.Network.DNSEpoch, RouteEpoch: planning.Network.RouteEpoch}
	input := prestackObservationInput{Observation: ordinaryObservationInstall{Profile: planning.Profile, ConfigurationRevision: config.ConfigurationRevision, ArtifactSHA256: f.catalog.Catalog.Source.ArtifactSHA256,
		OwnerEpoch: f.catalog.Catalog.Source.OwnerEpoch, MinimumStateVersion: config.StateVersion, Network: network, OriginalApply: true}, ExpectedSystemDNSPublicationToken: token}
	// Existing compiled artifact and actual loaded Native publication, not a
	// fabricated binding or permission. Fixture only replaces TUN lifecycle.
	if err := f.service.ValidateRuntimeOriginalAppliedObservationBinding(t.Context(), input.Observation.Profile, input.Observation.ConfigurationRevision, input.Observation.ArtifactSHA256, input.Observation.MinimumStateVersion); err != nil {
		t.Fatal("actual original compiler tuple unavailable", err)
	}
	read, write, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = read.Close(); _ = write.Close() })
	oldFactory, oldGC, oldSeam, oldGateSeam := newPrestackTunListener, reclaimStartupMemory, beforePrestackDispatchRelease, beforePrestackGateRelease
	t.Cleanup(func() {
		StopTun()
		newPrestackTunListener, reclaimStartupMemory, beforePrestackDispatchRelease = oldFactory, oldGC, oldSeam
		beforePrestackGateRelease = oldGateSeam
	})
	reclaimStartupMemory = func() {}
	return f, input, int32(read.Fd())
}

func prestackInputJSON(t *testing.T, input prestackObservationInput) string {
	t.Helper()
	b, err := json.Marshal(input)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}
func prestackWait(t *testing.T, ch <-chan error) error {
	t.Helper()
	select {
	case err := <-ch:
		return err
	case <-time.After(3 * time.Second):
		t.Fatal("startup waiter did not settle")
		return nil
	}
}
func prestackBorrowedAlive(t *testing.T, fd int32) {
	t.Helper()
	if _, err := unix.FcntlInt(uintptr(fd), unix.F_GETFD, 0); err != nil {
		t.Fatal("borrowed original descriptor closed", err)
	}
}

func TestPrestackOriginalSourceGateOpensOnlyAfterPublicationGCAndOperationsUnlock(t *testing.T) {
	f, input, borrowed := prestackTestSubject(t)
	var real *prestackTestResource
	dispatch := make(chan error, 1)
	var published *ordinaryCoreObservationBinding
	newPrestackTunListener = func(options LC.Tun, gate *sing_tun.StartupDispatchGate, initialize func(io.Closer) error) (tunListenerStartResult, error) {
		real = &prestackTestResource{fd: options.FileDescriptor, gate: gate}
		if err := initialize(real); err != nil {
			_ = real.Close()
			return tunListenerStartResult{descriptorOwnershipTransferred: true}, err
		}
		published = currentOrdinaryCoreObservationBinding.Load()
		if published == nil || published.owner == nil || published.dns == nil || published.service != f.service {
			t.Fatal("real listener callback omitted original source publication")
		}
		if operations.TryLock() {
			operations.Unlock()
			t.Fatal("initialization escaped operations fence")
		}
		if published.current() {
			t.Fatal("Current pretended operations was unlocked during initialize")
		}
		ctx, cancel := context.WithTimeout(t.Context(), 2*time.Millisecond)
		err := gate.Wait(ctx)
		cancel()
		if !errors.Is(err, context.DeadlineExceeded) {
			t.Fatal("dispatch gate opened during factory initialization", err)
		}
		go func() {
			if err := gate.Wait(context.Background()); err != nil {
				dispatch <- err
				return
			}
			if !operations.TryLock() {
				dispatch <- errors.New("dispatch began under operations lock")
				return
			}
			operations.Unlock()
			if !published.current() {
				dispatch <- errors.New("dispatch source was not independently current")
				return
			}
			dispatch <- nil
		}()
		return tunListenerStartResult{listener: real, descriptorOwnershipTransferred: true}, nil
	}
	reclaimStartupMemory = func() {
		if currentOrdinaryCoreObservationBinding.Load() != published {
			t.Fatal("GC ran before exact source publication")
		}
		ctx, cancel := context.WithTimeout(t.Context(), time.Millisecond)
		defer cancel()
		if !errors.Is(real.gate.Wait(ctx), context.DeadlineExceeded) {
			t.Fatal("GC ran after dispatch gate opened")
		}
	}
	if err := startTunWithObservation(f.service, borrowed, "system", "172.19.0.1/30", "172.19.0.2", 9000, prestackInputJSON(t, input)); err != nil {
		t.Fatal("genuine pre-stack startup", err)
	}
	if err := prestackWait(t, dispatch); err != nil {
		t.Fatal(err)
	}
	if LanProxySessionID() <= 0 || LanProxyStatus().Active {
		t.Fatal("dispatch did not publish a VPN generation with LAN sharing off")
	}
	prestackBorrowedAlive(t, borrowed)
	StopTun()
	StopTun()
	if LanProxySessionID() != 0 {
		t.Fatal("Stop retained the LAN sharing generation")
	}
	if real.calls.Load() != 1 {
		t.Fatal("Stop double-closed actual listener", real.calls.Load())
	}
	if !errors.Is(real.gate.Wait(context.Background()), sing_tun.ErrStartupDispatchAborted) {
		t.Fatal("Stop did not retire future dispatch")
	}
	if _, err := unix.FcntlInt(uintptr(real.fd), unix.F_GETFD, 0); err == nil {
		t.Fatal("owned duplicate leaked after Stop")
	}
	prestackBorrowedAlive(t, borrowed)
}

func TestPrestackOriginalSourceFailureWithdrawsOnlyOwnedStateAndPreservesDescriptorOwnership(t *testing.T) {
	for _, scenario := range []string{"reject-before-transfer", "binding-source-mismatch", "factory-omitted-source", "factory-different-owner", "factory-start-failure", "gc-panic", "post-core-failure", "unlocked-seam-panic"} {
		t.Run(scenario, func(t *testing.T) {
			f, input, borrowed := prestackTestSubject(t)
			priorOwner, priorBinding := currentRouteAuthorityOwner.Load(), currentOrdinaryCoreObservationBinding.Load()
			var real *prestackTestResource
			var different *prestackTestResource
			var ownedOwner *routeAuthorityOwner
			var ownedDNS *dnsCaptureState
			var ownedBinding *ordinaryCoreObservationBinding
			waiter := make(chan error, 1)
			duplicate := -1
			var reusedRead, reusedWrite *os.File
			t.Cleanup(func() {
				if reusedRead != nil {
					_ = reusedRead.Close()
				}
				if reusedWrite != nil {
					_ = reusedWrite.Close()
				}
				if reusedRead != nil && duplicate >= 0 {
					_ = closeFileDescriptor(duplicate)
				}
			})
			if scenario == "binding-source-mismatch" {
				input.ExpectedSystemDNSPublicationToken = strings.Repeat("a", 32)
			}
			newPrestackTunListener = func(options LC.Tun, gate *sing_tun.StartupDispatchGate, initialize func(io.Closer) error) (tunListenerStartResult, error) {
				duplicate = options.FileDescriptor
				if scenario == "reject-before-transfer" {
					go func() { waiter <- gate.Wait(context.Background()) }()
					return tunListenerStartResult{}, errors.New("rejected before transfer")
				}
				real = &prestackTestResource{fd: duplicate, gate: gate}
				go func() { waiter <- gate.Wait(context.Background()) }()
				if scenario == "factory-omitted-source" {
					return tunListenerStartResult{listener: real, descriptorOwnershipTransferred: true}, nil
				}
				if err := initialize(real); err != nil {
					_ = real.Close()
					return tunListenerStartResult{descriptorOwnershipTransferred: true}, err
				}
				ownedOwner, ownedDNS, ownedBinding = currentRouteAuthorityOwner.Load(), dnsCapture, currentOrdinaryCoreObservationBinding.Load()
				if scenario == "factory-different-owner" {
					secondFD, err := unix.Dup(duplicate)
					if err != nil {
						t.Fatal(err)
					}
					different = &prestackTestResource{fd: secondFD, gate: gate}
					return tunListenerStartResult{listener: different, descriptorOwnershipTransferred: true}, nil
				}
				if scenario == "factory-start-failure" {
					_ = real.Close()
					var err error
					reusedRead, reusedWrite, err = os.Pipe()
					if err != nil {
						t.Fatal(err)
					}
					if int(reusedRead.Fd()) != duplicate {
						if err := unix.Dup2(int(reusedRead.Fd()), duplicate); err != nil {
							t.Fatal(err)
						}
					}
					return tunListenerStartResult{descriptorOwnershipTransferred: true}, errors.New("factory failed after owned resource cleanup")
				}
				return tunListenerStartResult{listener: real, descriptorOwnershipTransferred: true}, nil
			}
			if scenario == "gc-panic" {
				reclaimStartupMemory = func() { panic("controlled GC failure") }
			}
			if scenario == "post-core-failure" {
				beforePrestackDispatchRelease = func() { _ = f.service.Close() }
			}
			if scenario == "unlocked-seam-panic" {
				beforePrestackDispatchRelease = func() { panic("controlled post-unlock failure") }
			}
			if err := startTunWithObservation(f.service, borrowed, "system", "172.19.0.1/30", "172.19.0.2", 9000, prestackInputJSON(t, input)); err == nil {
				t.Fatal("failed pre-stack startup succeeded")
			}
			if !errors.Is(prestackWait(t, waiter), sing_tun.ErrStartupDispatchAborted) {
				t.Fatal("failed startup waiter was not aborted")
			}
			state.mu.RLock()
			active := state.tun
			state.mu.RUnlock()
			if active != nil {
				t.Fatal("failed startup retained its active TUN")
			}
			if ownedOwner != nil && currentRouteAuthorityOwner.Load() == ownedOwner || ownedBinding != nil && currentOrdinaryCoreObservationBinding.Load() == ownedBinding || ownedDNS != nil && dnsCapture == ownedDNS {
				t.Fatal("failed startup retained its exact source pointers")
			}
			if ownedOwner == nil && currentRouteAuthorityOwner.Load() != priorOwner || ownedBinding == nil && currentOrdinaryCoreObservationBinding.Load() != priorBinding {
				t.Fatal("failure before ownership deleted unrelated prior source")
			}
			if real != nil && real.calls.Load() != 1 {
				t.Fatal("owned resource not closed exactly once", real.calls.Load())
			}
			if different != nil {
				if different.calls.Load() != 1 {
					t.Fatal("mismatched returned resource leaked/double released", different.calls.Load())
				}
				if _, err := unix.FcntlInt(uintptr(different.fd), unix.F_GETFD, 0); err == nil {
					t.Fatal("mismatched returned descriptor leaked")
				}
			}
			if scenario == "factory-start-failure" {
				if _, err := unix.FcntlInt(uintptr(duplicate), unix.F_GETFD, 0); err != nil {
					t.Fatal("caller double-closed descriptor reused after factory cleanup", err)
				}
			} else {
				if _, err := unix.FcntlInt(uintptr(duplicate), unix.F_GETFD, 0); err == nil {
					t.Fatal("failed startup leaked duplicate")
				}
			}
			prestackBorrowedAlive(t, borrowed)
		})
	}
}

func TestPrestackOriginalSourceStopWinsBeforeDispatchRelease(t *testing.T) {
	f, input, borrowed := prestackTestSubject(t)
	var real *prestackTestResource
	waiter := make(chan error, 1)
	newPrestackTunListener = func(options LC.Tun, gate *sing_tun.StartupDispatchGate, initialize func(io.Closer) error) (tunListenerStartResult, error) {
		real = &prestackTestResource{fd: options.FileDescriptor, gate: gate}
		if err := initialize(real); err != nil {
			_ = real.Close()
			return tunListenerStartResult{descriptorOwnershipTransferred: true}, err
		}
		go func() { waiter <- gate.Wait(context.Background()) }()
		return tunListenerStartResult{listener: real, descriptorOwnershipTransferred: true}, nil
	}
	beforePrestackDispatchRelease = func() {
		if !operations.TryLock() {
			t.Fatal("post-start seam still held operations")
		}
		operations.Unlock()
		StopTun()
	}
	if err := startTunWithObservation(f.service, borrowed, "system", "172.19.0.1/30", "172.19.0.2", 9000, prestackInputJSON(t, input)); err == nil {
		t.Fatal("Stop-retired source reopened dispatch")
	}
	if !errors.Is(prestackWait(t, waiter), sing_tun.ErrStartupDispatchAborted) {
		t.Fatal("Stop waiter escaped retired gate")
	}
	if real.calls.Load() != 1 {
		t.Fatal("Stop/start-failure double-closed listener", real.calls.Load())
	}
	state.mu.RLock()
	active := state.tun
	state.mu.RUnlock()
	if active != nil {
		t.Fatal("Stop/source failure republished TUN")
	}
	prestackBorrowedAlive(t, borrowed)
}

// Stop must abort dispatch before entering potentially blocking Close. Unlike
// the earlier pre-validation Stop control, startup has already validated this
// exact binding and is paused immediately before the one-shot gate release.
func TestPrestackOriginalSourceStopAbortsBeforeBlockingCloseAfterLastCurrentCheck(t *testing.T) {
	f, input, borrowed := prestackTestSubject(t)
	var real *prestackTestResource
	var ownedBinding *ordinaryCoreObservationBinding
	var ownedOwner *routeAuthorityOwner
	var ownedDNS *dnsCaptureState
	waiter := make(chan error, 1)
	startDone := make(chan error, 1)
	stopDone := make(chan error, 1)
	lastCurrent := make(chan struct{})
	continueStart := make(chan struct{})
	closeEntered := make(chan struct{})
	continueClose := make(chan struct{})
	var startOnce, closeOnce sync.Once
	releaseStart := func() { startOnce.Do(func() { close(continueStart) }) }
	releaseClose := func() { closeOnce.Do(func() { close(continueClose) }) }
	t.Cleanup(func() { releaseStart(); releaseClose() })
	newPrestackTunListener = func(options LC.Tun, gate *sing_tun.StartupDispatchGate, initialize func(io.Closer) error) (tunListenerStartResult, error) {
		real = &prestackTestResource{fd: options.FileDescriptor, gate: gate, beforeClose: func() {
			close(closeEntered)
			<-continueClose
		}}
		if err := initialize(real); err != nil {
			// Do not block fixture construction cleanup if actual source binding
			// failed before the controlled Stop/Close interval was reached.
			releaseClose()
			_ = real.Close()
			return tunListenerStartResult{descriptorOwnershipTransferred: true}, err
		}
		ownedBinding, ownedOwner, ownedDNS = currentOrdinaryCoreObservationBinding.Load(), currentRouteAuthorityOwner.Load(), dnsCapture
		go func() { waiter <- gate.Wait(context.Background()) }()
		return tunListenerStartResult{listener: real, descriptorOwnershipTransferred: true}, nil
	}
	beforePrestackGateRelease = func() {
		close(lastCurrent)
		<-continueStart
	}
	encoded := prestackInputJSON(t, input)
	go func() {
		startDone <- startTunWithObservation(f.service, borrowed, "system", "172.19.0.1/30", "172.19.0.2", 9000, encoded)
	}()
	select {
	case <-lastCurrent:
	case err := <-startDone:
		t.Fatal("startup did not reach the post-Current release seam", err)
	case <-time.After(3 * time.Second):
		t.Fatal("startup never reached the post-Current release seam")
	}
	if ownedBinding == nil || ownedOwner == nil || ownedDNS == nil || !ownedBinding.current() {
		t.Fatal("actual original source was not current immediately before Stop")
	}
	go func() { StopTun(); stopDone <- nil }()
	select {
	case <-closeEntered:
	case <-time.After(3 * time.Second):
		t.Fatal("Stop did not reach the real listener Close hook")
	}
	// Close has deliberately not called Abort or released the FD yet. The
	// actual Stop interface call must already have settled the gated waiter.
	if err := prestackWait(t, waiter); !errors.Is(err, sing_tun.ErrStartupDispatchAborted) {
		t.Fatal("Stop relied on eventual Close instead of pre-cleanup gate abort", err)
	}
	state.mu.RLock()
	active := state.tun
	state.mu.RUnlock()
	if active != nil || currentOrdinaryCoreObservationBinding.Load() == ownedBinding || currentRouteAuthorityOwner.Load() == ownedOwner || dnsCapture == ownedDNS {
		t.Fatal("blocking Close retained the exact stopped TUN/source publication")
	}
	if ownedBinding.current() || real.gate.Release() {
		t.Fatal("last successful Current allowed an aborted gate/source to revive")
	}
	if real.calls.Load() != 0 {
		t.Fatal("controlled Close interval had already released the actual resource")
	}
	if _, err := unix.FcntlInt(uintptr(real.fd), unix.F_GETFD, 0); err != nil {
		t.Fatal("owned descriptor closed before the controlled release", err)
	}
	prestackBorrowedAlive(t, borrowed)
	releaseStart()
	releaseClose()
	if err := prestackWait(t, startDone); err == nil {
		t.Fatal("startup succeeded after Stop won the last-Current/release interval")
	}
	if err := prestackWait(t, stopDone); err != nil {
		t.Fatal("actual Stop did not settle", err)
	}
	if real.calls.Load() != 1 {
		t.Fatal("Stop and failed startup did not release the actual resource exactly once", real.calls.Load())
	}
	if LanProxySessionID() != 0 {
		t.Fatal("failed startup published a retired LAN sharing generation")
	}
	if _, err := unix.FcntlInt(uintptr(real.fd), unix.F_GETFD, 0); err == nil {
		t.Fatal("stopped startup leaked its owned descriptor")
	}
	state.mu.RLock()
	active = state.tun
	state.mu.RUnlock()
	if active != nil || currentOrdinaryCoreObservationBinding.Load() == ownedBinding || currentRouteAuthorityOwner.Load() == ownedOwner {
		t.Fatal("failed release republished the exact stopped source")
	}
	prestackBorrowedAlive(t, borrowed)
}
