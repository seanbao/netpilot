package resource

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"net"
	stdhttp "net/http"
	"net/http/httptest"
	"net/netip"
	"os"
	"os/exec"
	"path/filepath"
	"sync/atomic"
	"testing"
	"time"

	"github.com/metacubex/http"
	"github.com/metacubex/mihomo/common/utils"
	mihomoHttp "github.com/metacubex/mihomo/component/http"
	"github.com/metacubex/mihomo/component/profile/cachefile"
	C "github.com/metacubex/mihomo/constant"
)

type httpDefaultsLoopbackDialer struct{}

func (httpDefaultsLoopbackDialer) DialContext(ctx context.Context, network, address string) (net.Conn, error) {
	host, _, err := net.SplitHostPort(address)
	if err != nil || net.ParseIP(host) == nil || !net.ParseIP(host).IsLoopback() {
		return nil, fmt.Errorf("test dialer rejects non-loopback address %q", address)
	}
	return (&net.Dialer{}).DialContext(ctx, network, address)
}

func (httpDefaultsLoopbackDialer) ListenPacket(context.Context, string, string, netip.AddrPort) (net.PacketConn, error) {
	return nil, fmt.Errorf("UDP is not part of the loopback HTTP fixture")
}

// The cache singleton has no reset API. A fresh test process sets its temporary
// C.Path before the singleton is opened; no user's cache/config is ever opened.
func TestHTTPVehicleConfigurationDefaultsRealLoopback(t *testing.T) {
	const marker = "NETPILOT_RESOURCE_HTTP_DEFAULTS_CHILD"
	if os.Getenv(marker) != "1" {
		executable, err := os.Executable()
		if err != nil {
			t.Fatal(err)
		}
		ctx, cancel := context.WithTimeout(t.Context(), 30*time.Second)
		defer cancel()
		command := exec.CommandContext(ctx, executable, "-test.run=^TestHTTPVehicleConfigurationDefaultsRealLoopback$", "-test.v", "-test.timeout=25s")
		command.Env = append(os.Environ(), marker+"=1")
		output, err := command.CombinedOutput()
		if err != nil {
			t.Fatalf("isolated real HTTPVehicle test: %v\n%s", err, output)
		}
		t.Logf("isolated real HTTPVehicle child:\n%s", output)
		return
	}
	oldHome, oldUA, oldETag := C.Path.HomeDir(), mihomoHttp.UA(), ETag()
	C.SetHomeDir(t.TempDir())
	cache := cachefile.Cache()
	if cache.DB == nil || filepath.Clean(cache.DB.Path()) != filepath.Clean(C.Path.Cache()) {
		t.Fatal("fixture cache did not open at the temporary C.Path")
	}
	t.Cleanup(func() {
		if err := cache.Close(); err != nil {
			t.Error("temporary cache close", err)
		}
		C.SetHomeDir(oldHome)
		mihomoHttp.SetUA(oldUA)
		SetETag(oldETag)
	})

	t.Run("private-enabled-copy-does-not-borrow-global", func(t *testing.T) {
		body, etag := []byte("real-private-enabled-provider-body"), `"private-enabled-etag"`
		seen := make(chan stdhttp.Header, 2)
		server := httptest.NewServer(stdhttp.HandlerFunc(func(w stdhttp.ResponseWriter, r *stdhttp.Request) {
			seen <- r.Header.Clone()
			w.Header().Set("ETag", etag)
			if r.Header.Get("If-None-Match") == etag {
				w.WriteHeader(stdhttp.StatusNotModified)
				return
			}
			_, _ = w.Write(body)
		}))
		defer server.Close()
		defaults := []HTTPDefaults{{UserAgent: "candidate-private-agent", ETag: true}}
		vehicle := NewHTTPVehicle(server.URL, filepath.Join(C.Path.HomeDir(), "enabled.yaml"), "", nil, 5*time.Second, 0, defaults...)
		vehicle.SetProxyDialer(httpDefaultsLoopbackDialer{})
		defaults[0] = HTTPDefaults{UserAgent: "mutated-caller-slice", ETag: false}
		var status atomic.Int32
		vehicle.SetInRead(func(response *http.Response) { status.Store(int32(response.StatusCode)) })
		mihomoHttp.SetUA("formal-global-one")
		SetETag(false)
		buf, hash, err := vehicle.Read(t.Context(), utils.HashType{})
		if err != nil || !bytes.Equal(buf, body) || !hash.Equal(utils.MakeHash(body)) || status.Load() != stdhttp.StatusOK {
			t.Fatalf("actual initial private enabled read: status=%d body=%q hash=%s error=%v", status.Load(), buf, hash, err)
		}
		first := <-seen
		if first.Get("User-Agent") != "candidate-private-agent" || first.Get("If-None-Match") != "" {
			t.Fatal("initial request borrowed global/caller slice", first)
		}
		cached := cache.GetETagWithHash(server.URL)
		if !cached.Hash.Equal(hash) || cached.ETag != etag {
			t.Fatal("actual 200 response did not cache its ETag and payload hash", cached)
		}
		mihomoHttp.SetUA("formal-global-two")
		SetETag(false)
		buf, nextHash, err := vehicle.Read(t.Context(), hash)
		second := <-seen
		if err != nil || buf != nil || !nextHash.Equal(hash) || status.Load() != stdhttp.StatusNotModified || second.Get("If-None-Match") != etag || second.Get("User-Agent") != "candidate-private-agent" {
			t.Fatalf("actual private conditional 304: status=%d body=%q same_hash=%t request=%v error=%v", status.Load(), buf, nextHash.Equal(hash), second, err)
		}
	})

	t.Run("private-off-ignores-existing-cache-and-global-on", func(t *testing.T) {
		firstBody, secondBody := []byte("real-seed-cache-body"), []byte("real-uncached-new-body")
		firstETag, secondETag := `"seed-etag"`, `"uncached-etag"`
		seen := make(chan stdhttp.Header, 2)
		var calls atomic.Int32
		server := httptest.NewServer(stdhttp.HandlerFunc(func(w stdhttp.ResponseWriter, r *stdhttp.Request) {
			seen <- r.Header.Clone()
			if calls.Add(1) == 1 {
				w.Header().Set("ETag", firstETag)
				_, _ = w.Write(firstBody)
				return
			}
			w.Header().Set("ETag", secondETag)
			_, _ = w.Write(secondBody)
		}))
		defer server.Close()
		seed := NewHTTPVehicle(server.URL, filepath.Join(C.Path.HomeDir(), "seed.yaml"), "", nil, 5*time.Second, 0, HTTPDefaults{UserAgent: "seed-private", ETag: true})
		seed.SetProxyDialer(httpDefaultsLoopbackDialer{})
		SetETag(false)
		_, oldHash, err := seed.Read(t.Context(), utils.HashType{})
		if err != nil || !oldHash.Equal(utils.MakeHash(firstBody)) || (<-seen).Get("If-None-Match") != "" {
			t.Fatal("actual seed cache read", err, oldHash)
		}
		vehicle := NewHTTPVehicle(server.URL, filepath.Join(C.Path.HomeDir(), "off.yaml"), "", nil, 5*time.Second, 0, HTTPDefaults{UserAgent: "off-private", ETag: false})
		vehicle.SetProxyDialer(httpDefaultsLoopbackDialer{})
		mihomoHttp.SetUA("opposite-global-agent")
		SetETag(true)
		var status atomic.Int32
		vehicle.SetInRead(func(response *http.Response) { status.Store(int32(response.StatusCode)) })
		buf, hash, err := vehicle.Read(t.Context(), oldHash)
		actual := <-seen
		cached := cache.GetETagWithHash(server.URL)
		if err != nil || status.Load() != stdhttp.StatusOK || !bytes.Equal(buf, secondBody) || !hash.Equal(utils.MakeHash(secondBody)) || actual.Get("If-None-Match") != "" || actual.Get("User-Agent") != "off-private" || !cached.Hash.Equal(oldHash) || cached.ETag != firstETag {
			t.Fatalf("private off borrowed global/modified actual cache: status=%d body=%q request=%v cache=%+v error=%v", status.Load(), buf, actual, cached, err)
		}
	})

	t.Run("vehicle-custom-header-and-empty-private-UA", func(t *testing.T) {
		for _, tc := range []struct {
			name, userAgent, want string
			header                http.Header
		}{
			{name: "custom", userAgent: "candidate-private", want: "custom-header-agent", header: http.Header{"User-Agent": {"custom-header-agent"}}},
			{name: "empty", userAgent: "", want: ""},
		} {
			t.Run(tc.name, func(t *testing.T) {
				seen := make(chan string, 1)
				server := httptest.NewServer(stdhttp.HandlerFunc(func(w stdhttp.ResponseWriter, r *stdhttp.Request) {
					seen <- r.Header.Get("User-Agent")
					_, _ = io.WriteString(w, "actual-vehicle-UA-body")
				}))
				defer server.Close()
				vehicle := NewHTTPVehicle(server.URL, filepath.Join(C.Path.HomeDir(), tc.name+".yaml"), "", tc.header, 5*time.Second, 0, HTTPDefaults{UserAgent: tc.userAgent})
				vehicle.SetProxyDialer(httpDefaultsLoopbackDialer{})
				mihomoHttp.SetUA("nonempty-formal-global-agent")
				buf, hash, err := vehicle.Read(t.Context(), utils.HashType{})
				if err != nil || string(buf) != "actual-vehicle-UA-body" || !hash.Equal(utils.MakeHash(buf)) || (<-seen) != tc.want {
					t.Fatal("real vehicle private/custom UA result", err, string(buf), hash)
				}
			})
		}
	})

	t.Run("no-defaults-continues-current-global-apply-behavior", func(t *testing.T) {
		body, etag := []byte("actual-formal-default-provider-body"), `"formal-etag"`
		seen := make(chan stdhttp.Header, 3)
		server := httptest.NewServer(stdhttp.HandlerFunc(func(w stdhttp.ResponseWriter, r *stdhttp.Request) {
			seen <- r.Header.Clone()
			w.Header().Set("ETag", etag)
			if r.Header.Get("If-None-Match") == etag {
				w.WriteHeader(stdhttp.StatusNotModified)
				return
			}
			_, _ = w.Write(body)
		}))
		defer server.Close()
		vehicle := NewHTTPVehicle(server.URL, filepath.Join(C.Path.HomeDir(), "formal.yaml"), "", nil, 5*time.Second, 0)
		vehicle.SetProxyDialer(httpDefaultsLoopbackDialer{})
		var status atomic.Int32
		vehicle.SetInRead(func(response *http.Response) { status.Store(int32(response.StatusCode)) })
		mihomoHttp.SetUA("formal-default-one")
		SetETag(true)
		buf, hash, err := vehicle.Read(t.Context(), utils.HashType{})
		first := <-seen
		if err != nil || !bytes.Equal(buf, body) || !hash.Equal(utils.MakeHash(body)) || first.Get("User-Agent") != "formal-default-one" || first.Get("If-None-Match") != "" || status.Load() != stdhttp.StatusOK {
			t.Fatal("initial ordinary global read", err, first, status.Load())
		}
		mihomoHttp.SetUA("formal-default-two")
		SetETag(false)
		buf, nextHash, err := vehicle.Read(t.Context(), hash)
		second := <-seen
		if err != nil || !bytes.Equal(buf, body) || !nextHash.Equal(hash) || second.Get("User-Agent") != "formal-default-two" || second.Get("If-None-Match") != "" || status.Load() != stdhttp.StatusOK {
			t.Fatal("existing ordinary vehicle did not follow updated global-off settings", err, second, status.Load())
		}
		mihomoHttp.SetUA("formal-default-three")
		SetETag(true)
		buf, nextHash, err = vehicle.Read(t.Context(), hash)
		third := <-seen
		if err != nil || buf != nil || !nextHash.Equal(hash) || third.Get("User-Agent") != "formal-default-three" || third.Get("If-None-Match") != etag || status.Load() != stdhttp.StatusNotModified {
			t.Fatal("existing ordinary vehicle did not follow updated global-on settings", err, third, status.Load())
		}
	})

	t.Run("ordinary-read-snapshots-global-before-real-response", func(t *testing.T) {
		firstBody, secondBody := []byte("snapshot-enabled-body"), []byte("snapshot-disabled-new-body")
		firstETag, secondETag := `"snapshot-enabled-etag"`, `"snapshot-disabled-etag"`
		seen := make(chan stdhttp.Header, 2)
		var calls atomic.Int32
		server := httptest.NewServer(stdhttp.HandlerFunc(func(w stdhttp.ResponseWriter, r *stdhttp.Request) {
			seen <- r.Header.Clone()
			if calls.Add(1) == 1 {
				// A real response overlaps a formal global update. The read must
				// finish under the defaults it captured before starting I/O.
				SetETag(false)
				mihomoHttp.SetUA("formal-after-first-request-start")
				w.Header().Set("ETag", firstETag)
				_, _ = w.Write(firstBody)
				return
			}
			SetETag(true)
			mihomoHttp.SetUA("formal-after-second-request-start")
			w.Header().Set("ETag", secondETag)
			_, _ = w.Write(secondBody)
		}))
		defer server.Close()
		vehicle := NewHTTPVehicle(server.URL, filepath.Join(C.Path.HomeDir(), "snapshot.yaml"), "", nil, 5*time.Second, 0)
		vehicle.SetProxyDialer(httpDefaultsLoopbackDialer{})
		mihomoHttp.SetUA("formal-before-first-request")
		SetETag(true)
		buf, firstHash, err := vehicle.Read(t.Context(), utils.HashType{})
		first := <-seen
		cached := cache.GetETagWithHash(server.URL)
		if err != nil || !bytes.Equal(buf, firstBody) || !firstHash.Equal(utils.MakeHash(firstBody)) || first.Get("User-Agent") != "formal-before-first-request" || first.Get("If-None-Match") != "" || cached.ETag != firstETag || !cached.Hash.Equal(firstHash) || ETag() {
			t.Fatalf("global-off update during actual 200 changed initial enabled read: request=%v cache=%+v error=%v", first, cached, err)
		}
		mihomoHttp.SetUA("formal-before-second-request")
		SetETag(false)
		buf, secondHash, err := vehicle.Read(t.Context(), firstHash)
		second := <-seen
		cached = cache.GetETagWithHash(server.URL)
		if err != nil || !bytes.Equal(buf, secondBody) || !secondHash.Equal(utils.MakeHash(secondBody)) || second.Get("User-Agent") != "formal-before-second-request" || second.Get("If-None-Match") != "" || cached.ETag != firstETag || !cached.Hash.Equal(firstHash) || !ETag() {
			t.Fatalf("global-on update during actual 200 changed initial disabled read: request=%v cache=%+v error=%v", second, cached, err)
		}
	})
}
