package appservice

import (
	"context"
	"sync"
	"testing"
)

func TestZeroValueServicePublishesOneStoreUnderConcurrentFirstUse(t *testing.T) {
	const workers = 512

	var service Service
	start := make(chan struct{})
	stores := make(chan *stateStore, workers)
	errs := make(chan error, workers)
	var wait sync.WaitGroup
	wait.Add(workers)
	for worker := 0; worker < workers; worker++ {
		worker := worker
		go func() {
			defer wait.Done()
			<-start
			if worker%2 == 0 {
				_, err := service.ListProfiles(context.Background())
				errs <- err
			}
			stores <- service.stateStore()
		}()
	}

	close(start)
	wait.Wait()
	close(stores)
	close(errs)

	for err := range errs {
		if err != nil {
			t.Fatalf("concurrent first use: %v", err)
		}
	}
	var owner *stateStore
	for store := range stores {
		if store == nil {
			t.Fatal("concurrent first use returned a nil store")
		}
		if owner == nil {
			owner = store
			continue
		}
		if store != owner {
			t.Fatalf("concurrent first use published multiple stores: %p and %p", owner, store)
		}
	}
	if published := service.store.Load(); published != owner {
		t.Fatalf("published store = %p, want owner %p", published, owner)
	}
}
