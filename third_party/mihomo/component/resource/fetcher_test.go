package resource

import (
	"context"
	"errors"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/metacubex/mihomo/common/utils"
	P "github.com/metacubex/mihomo/constant/provider"
)

type blockingFetcherVehicle struct {
	entered       chan struct{}
	cancelled     chan struct{}
	release       chan struct{}
	enteredOnce   sync.Once
	cancelledOnce sync.Once
	readCalls     atomic.Int32
}

func newBlockingFetcherVehicle() *blockingFetcherVehicle {
	return &blockingFetcherVehicle{
		entered:   make(chan struct{}),
		cancelled: make(chan struct{}),
		release:   make(chan struct{}),
	}
}

func (v *blockingFetcherVehicle) Read(
	ctx context.Context,
	_ utils.HashType,
) ([]byte, utils.HashType, error) {
	v.readCalls.Add(1)
	v.enteredOnce.Do(func() {
		close(v.entered)
	})

	<-ctx.Done()
	v.cancelledOnce.Do(func() {
		close(v.cancelled)
	})
	<-v.release
	return nil, utils.HashType{}, ctx.Err()
}

func (*blockingFetcherVehicle) Write([]byte) error {
	return nil
}

func (*blockingFetcherVehicle) Path() string {
	return "/path/that/does/not/exist"
}

func (*blockingFetcherVehicle) Url() string {
	return "https://example.invalid/provider"
}

func (*blockingFetcherVehicle) Proxy() string {
	return ""
}

func (*blockingFetcherVehicle) Type() P.VehicleType {
	return P.HTTP
}

type immediateFetcherVehicle struct {
	payload   []byte
	readCalls atomic.Int32
}

func (v *immediateFetcherVehicle) Read(
	context.Context,
	utils.HashType,
) ([]byte, utils.HashType, error) {
	v.readCalls.Add(1)
	return v.payload, utils.MakeHash(v.payload), nil
}

func (*immediateFetcherVehicle) Write([]byte) error {
	return nil
}

func (*immediateFetcherVehicle) Path() string {
	return "/path/that/does/not/exist"
}

func (*immediateFetcherVehicle) Url() string {
	return "https://example.invalid/provider"
}

func (*immediateFetcherVehicle) Proxy() string {
	return ""
}

func (*immediateFetcherVehicle) Type() P.VehicleType {
	return P.HTTP
}

func TestFetcherCloseCancelsAndWaitsForInFlightUpdate(t *testing.T) {
	vehicle := newBlockingFetcherVehicle()
	fetcher := NewFetcher(
		"blocking",
		time.Hour,
		vehicle,
		nil,
		func(buf []byte) (string, error) {
			return string(buf), nil
		},
		nil,
	)

	updateReturned := make(chan error, 1)
	go func() {
		_, _, err := fetcher.Update()
		updateReturned <- err
	}()

	waitForFetcherSignal(t, vehicle.entered, "vehicle read entry")

	closeReturned := make(chan error, 1)
	go func() {
		closeReturned <- fetcher.Close()
	}()

	waitForFetcherSignal(t, vehicle.cancelled, "vehicle read cancellation")
	select {
	case err := <-closeReturned:
		t.Fatalf("Close returned while the admitted vehicle read was still running: %v", err)
	case <-time.After(50 * time.Millisecond):
	}

	close(vehicle.release)
	if err := waitForFetcherError(t, updateReturned, "Update return"); !errors.Is(err, context.Canceled) {
		t.Fatalf("Update error = %v, want context.Canceled", err)
	}
	if err := waitForFetcherError(t, closeReturned, "Close return"); err != nil {
		t.Fatalf("Close error: %v", err)
	}
}

func TestFetcherCloseWaitsForPullLoopAndRejectsLaterUpdates(t *testing.T) {
	vehicle := newBlockingFetcherVehicle()
	fetcher := NewFetcher(
		"pull-loop",
		time.Hour,
		vehicle,
		nil,
		func(buf []byte) (string, error) {
			return string(buf), nil
		},
		nil,
	)
	if err := fetcher.startPullLoop(true); err != nil {
		t.Fatalf("startPullLoop: %v", err)
	}
	waitForFetcherSignal(t, vehicle.entered, "pull-loop vehicle read entry")

	closeReturned := make(chan error, 1)
	go func() {
		closeReturned <- fetcher.Close()
	}()
	waitForFetcherSignal(t, vehicle.cancelled, "pull-loop vehicle read cancellation")

	select {
	case err := <-closeReturned:
		t.Fatalf("Close returned while the pull loop was still running: %v", err)
	case <-time.After(50 * time.Millisecond):
	}

	close(vehicle.release)
	if err := waitForFetcherError(t, closeReturned, "Close return"); err != nil {
		t.Fatalf("Close error: %v", err)
	}

	_, _, err := fetcher.Update()
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("Update after Close error = %v, want context.Canceled", err)
	}
	if got := vehicle.readCalls.Load(); got != 1 {
		t.Fatalf("vehicle read calls after rejected Update = %d, want 1", got)
	}
}

func TestFetcherCloseWaitsForInFlightOnUpdate(t *testing.T) {
	vehicle := &immediateFetcherVehicle{payload: []byte("replacement")}
	onUpdateEntered := make(chan struct{})
	releaseOnUpdate := make(chan struct{})
	fetcher := NewFetcher(
		"on-update",
		time.Hour,
		vehicle,
		nil,
		func(buf []byte) (string, error) {
			return string(buf), nil
		},
		func(string) {
			close(onUpdateEntered)
			<-releaseOnUpdate
		},
	)

	updateReturned := make(chan error, 1)
	go func() {
		_, _, err := fetcher.Update()
		updateReturned <- err
	}()
	waitForFetcherSignal(t, onUpdateEntered, "onUpdate entry")

	closeReturned := make(chan error, 1)
	go func() {
		closeReturned <- fetcher.Close()
	}()
	select {
	case err := <-closeReturned:
		t.Fatalf("Close returned while onUpdate was still running: %v", err)
	case <-time.After(50 * time.Millisecond):
	}

	close(releaseOnUpdate)
	if err := waitForFetcherError(t, updateReturned, "Update return"); err != nil {
		t.Fatalf("Update error: %v", err)
	}
	if err := waitForFetcherError(t, closeReturned, "Close return"); err != nil {
		t.Fatalf("Close error: %v", err)
	}

	_, _, err := fetcher.Update()
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("Update after Close error = %v, want context.Canceled", err)
	}
	if got := vehicle.readCalls.Load(); got != 1 {
		t.Fatalf("vehicle read calls after rejected Update = %d, want 1", got)
	}
}

func waitForFetcherSignal(t *testing.T, signal <-chan struct{}, name string) {
	t.Helper()

	select {
	case <-signal:
	case <-time.After(5 * time.Second):
		t.Fatalf("timed out waiting for %s", name)
	}
}

func waitForFetcherError(t *testing.T, result <-chan error, name string) error {
	t.Helper()

	select {
	case err := <-result:
		return err
	case <-time.After(5 * time.Second):
		t.Fatalf("timed out waiting for %s", name)
		return nil
	}
}
