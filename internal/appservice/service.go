package appservice

import (
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"sync/atomic"
)

type profileIDGenerator func() (string, error)

// Service coordinates profile, compilation, and runtime state use cases.
// Its collaborators are package-owned so transport adapters cannot bypass
// the state transaction and lifecycle boundaries.
// A Service must not be copied after first use.
type Service struct {
	// A Service owns exactly one store for its lifetime. Store replacement is
	// modeled by publishing a new Service, never by mutating this pointer.
	store                   atomic.Pointer[stateStore]
	newProfileID            profileIDGenerator
	profileCatalogSnapshots profileCatalogSnapshotStore
	runtimePages            runtimePageSnapshotStore
}

func New() *Service {
	return newServiceWithStore(newMemoryStore())
}

func newServiceWithStore(store *stateStore) *Service {
	return newServiceWithStoreAndProfileIDGenerator(store, generateOpaqueProfileID)
}

func newServiceWithStoreAndProfileIDGenerator(
	store *stateStore,
	generator profileIDGenerator,
) *Service {
	if store == nil {
		panic("appservice: nil state store")
	}
	if generator == nil {
		panic("appservice: nil profile ID generator")
	}
	if store.profileContentStaging == nil {
		store.profileContentStaging = newMemoryProfileContentStagingStore()
	}
	if store.profileContentBlobs == nil {
		store.profileContentBlobs = newMemoryProfileContentBlobStore()
	}
	service := &Service{newProfileID: generator}
	service.store.Store(store)
	return service
}

func generateOpaqueProfileID() (string, error) {
	var identity [16]byte
	if _, err := rand.Read(identity[:]); err != nil {
		return "", fmt.Errorf("generate profile identity: %w", err)
	}
	return "profile_" + hex.EncodeToString(identity[:]), nil
}

func (s *Service) stateStore() *stateStore {
	if store := s.store.Load(); store != nil {
		return store
	}
	store := newMemoryStore()
	if s.store.CompareAndSwap(nil, store) {
		return store
	}
	return s.store.Load()
}
