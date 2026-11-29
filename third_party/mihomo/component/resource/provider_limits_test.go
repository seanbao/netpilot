package resource

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"testing"
	"time"

	"github.com/metacubex/mihomo/common/ruleauthority"
	"github.com/metacubex/mihomo/common/utils"
)

func TestProviderByteBudgetCoversChunkedDownloadAndParsing(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/large":
			w.Header().Set("Content-Length", fmt.Sprint(DefaultProviderSizeLimit+1))
		default:
			w.(http.Flusher).Flush()
			fmt.Fprint(w, "body")
		}
	}))
	defer server.Close()
	vehicle := func(path string, limit int64) *HTTPVehicle {
		h := NewProviderVehicle(server.URL+path, filepath.Join(t.TempDir(), "cache"), "", nil, time.Second, limit, HTTPDefaults{})
		h.SetProxyDialer(httpDefaultsLoopbackDialer{})
		return h
	}
	if _, _, _, err := vehicle("/large", 0).ReadWithReceipt(t.Context(), utils.HashType{}, ""); err == nil {
		t.Fatal("declared oversized default body accepted")
	}
	if _, _, _, err := vehicle("/", 3).ReadWithReceipt(t.Context(), utils.HashType{}, ""); err == nil {
		t.Fatal("streamed body exceeded configured limit")
	}
	if err := providerDownloads.Acquire(t.Context(), providerDownloadBudget-DefaultProviderSizeLimit); err != nil {
		t.Fatal(err)
	}
	defer providerDownloads.Release(providerDownloadBudget - DefaultProviderSizeLimit)
	entered, release := make(chan struct{}), make(chan struct{})
	f := NewFetcher("rules", 0, vehicle("/", 0), nil, func(b []byte) (string, error) { close(entered); <-release; return string(b), nil }, nil)
	f.BindEffects(new(ruleauthority.ProviderOwner), ruleauthority.Rules, "", nil)
	defer f.Close()
	done := make(chan error, 1)
	go func() { _, err := f.Initial(); done <- err }()
	defer func() {
		close(release)
		if err := <-done; err != nil {
			t.Error(err)
		}
	}()
	select {
	case <-entered:
	case <-time.After(time.Second):
		t.Fatal("first body did not reach parser")
	}
	ctx, cancel := context.WithTimeout(t.Context(), 100*time.Millisecond)
	defer cancel()
	if _, _, _, err := vehicle("/", 1).ReadWithReceipt(ctx, utils.HashType{}, ""); !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("second body passed an exhausted budget: %v", err)
	}
}
