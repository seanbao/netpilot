package mihomo

import (
	"context"
	"errors"
	"sync"
	"testing"
	"time"

	"github.com/seanbao/netpilot/internal/appservice"
)

func TestScopedSharedReadExcludesPublicationButNotOtherReaders(t *testing.T) {
	f := newEnhancementGrantNativeFixture(t)
	planning := scopedEnhancementDNSPlanning(t, f)
	_ = scopedEnhancementIssue(t, f, enhancementGrantNativePreview(t, f), 50982)
	core := scopedCollectionCore(t, f, planning)
	collection := scopedCollectionPrepare(t, core)
	if err := InstallScopedEnhancementExecutionCollection(t.Context(), collection, nil); err != nil {
		t.Fatal(err)
	}
	s := collection.private.set.sessions[0]
	func() {
		operations.RLock()
		defer operations.RUnlock()
		if operations.TryLock() {
			operations.Unlock()
			t.Fatal("writer overlapped a reader")
		}
		if !s.Current() || !collection.Current() || !core.Current() || !s.observationNativeCurrent() {
			t.Fatal("one reader excluded another")
		}
		if _, err := ValidateRouteNativeInspectionReadJSON(s.binding.CaptureID, s.binding.CatalogCaptureID); err != nil {
			t.Fatal(err)
		}
		if _, err := ValidateRouteAuthorityCatalogReadJSON(s.binding.CatalogCaptureID); err != nil {
			t.Fatal(err)
		}
	}()
	func() {
		operations.Lock()
		defer operations.Unlock()
		if s.Current() || !errors.Is(validateScopedEnhancementCollection(t.Context(), collection.private), appservice.ErrRuntimeEnhancementControlBusy) {
			t.Fatal("publication must block a read and identify control contention")
		}
	}()
	if !s.Current() || !collection.Current() {
		t.Fatal("transient contention retired an otherwise valid execution")
	}
	original := s.lease
	detached := *s.lease
	s.lease = &detached
	if s.Current() || collection.Current() {
		t.Fatal("copied handle borrowed an unrelated cohort check")
	}
	s.lease = original
	if !s.Current() {
		t.Fatal("original lease was lost")
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if ok, _ := s.CurrentWithContextFor(ctx, s); ok {
		t.Fatal("caller cancellation was ignored")
	}
	s.native.revoked.Store(true)
	if err := validateScopedEnhancementCollection(t.Context(), collection.private); !errors.Is(err, ErrScopedEnhancementUnavailable) || errors.Is(err, appservice.ErrRuntimeEnhancementControlBusy) {
		t.Fatal("revocation classified as contention", err)
	}
}

func TestScopedConcurrentClockFloorAndPublication(t *testing.T) {
	_, s := scopedCurrentDiagnosticFixture(t)
	start := make(chan struct{})
	var wg sync.WaitGroup
	for range 12 {
		wg.Go(func() {
			<-start
			previous := s.lastUnixMS.Load()
			for range 160 {
				// A scheduling delay may consume a real deadline. No reader
				// may rewind another one's sample or retire a healthy actor.
				_ = s.Current()
				next := s.lastUnixMS.Load()
				if next < previous {
					t.Error("clock floor rewound")
					return
				}
				previous = next
			}
		})
	}
	close(start)
	wg.Wait()
	if s.retired.Load() || !s.Current() {
		t.Fatal("overlapping clock samples retired the actor")
	}
	s.lastUnixMS.Store(time.Now().Add(time.Hour).UnixMilli())
	if s.Current() || !s.retired.Load() {
		t.Fatal("genuine rollback must permanently retire the actor")
	}
}

func TestScopedNativeReadOnlyReportsDoNotExcludeAnExecutionReader(t *testing.T) {
	f, ref := nativeExecutionSourceFixture(t)
	config := enhancementGrantNativeConfig(t, f.service, f.profile.ID)
	for name, read := range map[string]func() (string, error){
		"native-owner": RouteAuthorityOwnerJSON,
		"retirements":  ReadRuntimeTransferPathRetirementsJSON,
		"repair-binding": func() (string, error) {
			return ReadRuntimePersistentRepairBinding(ref.CatalogCaptureID, f.profile.ID, config.ConfigurationRevision)
		},
		"repair-inspection": func() (string, error) {
			return ReadRuntimePersistentRepairInspectionJSON(ref.CatalogCaptureID, f.profile.ID, config.ConfigurationRevision)
		},
	} {
		t.Run(name, func(t *testing.T) {
			expected, err := read()
			if err != nil || expected == "" {
				t.Fatal("unavailable fixture", err)
			}
			operations.RLock()
			result := make(chan bool, 1)
			go func() { got, err := read(); result <- err == nil && got == expected }()
			select {
			case ok := <-result:
				operations.RUnlock()
				if !ok {
					t.Fatal("read changed ownership or bytes")
				}
			case <-time.After(250 * time.Millisecond):
				operations.RUnlock()
				<-result
				t.Fatal("read-only report blocked concurrent native readers")
			}
		})
	}
}
