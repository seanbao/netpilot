package resource

import (
	"context"
	"errors"
	"io"
	"os"
	"sync/atomic"
	"time"

	"github.com/metacubex/mihomo/common/ruleauthority"
	"github.com/metacubex/mihomo/common/utils"
	mihomoHttp "github.com/metacubex/mihomo/component/http"
	"github.com/metacubex/mihomo/component/profile/cachefile"
	C "github.com/metacubex/mihomo/constant"
	P "github.com/metacubex/mihomo/constant/provider"

	"github.com/metacubex/http"
)

const (
	// Cold-start downloads within each provider class are concurrent, while proxy
	// providers and rule providers initialize in two ordered phases. Keep each
	// phase at 30 seconds so even a cache-empty two-phase start has ample margin
	// before NetPilot's 120-second native claim/process-replacement boundary.
	DefaultHttpTimeout = time.Second * 30

	fileMode os.FileMode = 0o666
	dirMode  os.FileMode = 0o755
)

var (
	etag atomic.Bool
)

func ETag() bool {
	return etag.Load()
}

func SetETag(b bool) {
	etag.Store(b)
}

func safeWrite(path string, buf []byte) error {
	target, _, err := ReadPublicationTargetWithParents(path)
	if err != nil {
		return err
	}
	p := NewPublication()
	defer p.Close()
	if err := p.Prepare(target, buf, fileMode); err != nil {
		return err
	}
	return p.CommitWithHooks(PublicationHooks{BeforeVisible: func() (func(), error) { return ruleauthority.Begin(ruleauthority.Configuration), nil }})
}

type FileVehicle struct {
	path string
}

func (f *FileVehicle) Type() P.VehicleType {
	return P.File
}

func (f *FileVehicle) Path() string {
	return f.path
}

func (f *FileVehicle) Url() string {
	return "file://" + f.path
}

func (f *FileVehicle) Read(ctx context.Context, oldHash utils.HashType) (buf []byte, hash utils.HashType, err error) {
	buf, err = os.ReadFile(f.path)
	if err != nil {
		return
	}
	hash = utils.MakeHash(buf)
	return
}

func (f *FileVehicle) Proxy() string {
	return ""
}

func (f *FileVehicle) Write(buf []byte) error {
	return safeWrite(f.path, buf)
}

func NewFileVehicle(path string) *FileVehicle {
	return &FileVehicle{path: path}
}

// HTTPDefaults are owned by a parsed configuration, including pre-publication
// provider initialization. These settings are not execution authority.
type HTTPDefaults struct {
	UserAgent string
	ETag      bool
}

type HTTPVehicle struct {
	url         string
	path        string
	proxy       string
	header      http.Header
	timeout     time.Duration
	sizeLimit   int64
	inRead      func(response *http.Response)
	provider    P.ProxyProvider
	proxyDialer C.Dialer
	defaults    *HTTPDefaults // Immutable detached constructor copy, if configured.
}

func (h *HTTPVehicle) Url() string {
	return h.url
}

func (h *HTTPVehicle) Type() P.VehicleType {
	return P.HTTP
}

func (h *HTTPVehicle) Path() string {
	return h.path
}

func (h *HTTPVehicle) Proxy() string {
	return h.proxy
}

func (h *HTTPVehicle) Write(buf []byte) error {
	return safeWrite(h.path, buf)
}

func (h *HTTPVehicle) SetInRead(fn func(response *http.Response)) {
	h.inRead = fn
}

// SetProxyDialer binds an HTTP provider vehicle to the proxy adapter parsed
// from the same candidate configuration. Provider initialization happens
// before that candidate is published into the process-wide tunnel, so using a
// dedicated dialer is the only way to honor `proxy:` without falling back to
// the old engine (or to a direct connection during cold start).
func (h *HTTPVehicle) SetProxyDialer(dialer C.Dialer) {
	h.proxyDialer = dialer
}

func (h *HTTPVehicle) Read(ctx context.Context, oldHash utils.HashType) (buf []byte, hash utils.HashType, err error) {
	buf, hash, receipt, err := h.ReadWithReceipt(ctx, oldHash, "")
	if err != nil {
		return buf, hash, err
	}
	// Direct callers historically accept the complete body themselves. Keep
	// that public API, while parsed providers and Geo use the explicit receipt
	// boundary and defer effects until their format validation has succeeded.
	if receipt.HasEffects() {
		ruleauthority.ControlWriter.Lock()
		batch := cachefile.Cache().NewResourceEffectsBatch()
		err = StageHTTPReceipt(batch, receipt)
		if err == nil {
			_, err = batch.Apply()
		}
		ruleauthority.ControlWriter.Unlock()
	}
	return buf, hash, err
}

func (h *HTTPVehicle) ReadWithReceipt(ctx context.Context, oldHash utils.HashType, subscriptionName string) (buf []byte, hash utils.HashType, receipt *HTTPReceipt, err error) {
	ctx, cancel := context.WithTimeout(ctx, h.timeout)
	defer cancel()
	var defaults HTTPDefaults
	if h.defaults != nil {
		defaults = *h.defaults
	} else {
		defaults = HTTPDefaults{UserAgent: mihomoHttp.UA(), ETag: ETag()}
	}
	header := h.header
	setIfNoneMatch := false
	receipt = &HTTPReceipt{url: h.url, subscriptionName: subscriptionName, etagEnabled: defaults.ETag}
	var etagWithHash cachefile.EtagWithHash
	if defaults.ETag {
		etagWithHash, receipt.etagExpected, err = cachefile.Cache().CaptureETagWithHash(h.url)
		if err != nil && !errors.Is(err, cachefile.ErrResourceEffectsUnavailable) {
			return
		}
		receipt.etagCaptured = err == nil
		err = nil
	}
	if subscriptionName != "" {
		_, receipt.subscriptionExpected, err = cachefile.Cache().CaptureSubscriptionInfo(subscriptionName)
		if err != nil && !errors.Is(err, cachefile.ErrResourceEffectsUnavailable) {
			return
		}
		receipt.subscriptionCaptured = err == nil
		err = nil
	}
	if defaults.ETag && oldHash.IsValid() {
		if oldHash.Equal(etagWithHash.Hash) && etagWithHash.ETag != "" {
			if header == nil {
				header = http.Header{}
			} else {
				header = header.Clone()
			}
			header.Set("If-None-Match", etagWithHash.ETag)
			setIfNoneMatch = true
		}
	}
	requestOptions := []mihomoHttp.Option{mihomoHttp.WithSpecialProxy(h.proxy)}
	if h.proxyDialer != nil {
		requestOptions = []mihomoHttp.Option{mihomoHttp.WithDialer(h.proxyDialer)}
	}
	requestOptions = append(requestOptions, mihomoHttp.WithUserAgent(defaults.UserAgent))
	resp, err := mihomoHttp.HttpRequest(ctx, h.url, http.MethodGet, header, nil, requestOptions...)
	if err != nil {
		return
	}
	defer resp.Body.Close()

	receipt.status = resp.StatusCode
	receipt.etag = resp.Header.Get("ETag")
	receipt.subscriptionInfo = resp.Header.Get("subscription-userinfo")

	if resp.StatusCode < 200 || resp.StatusCode > 299 {
		if setIfNoneMatch && resp.StatusCode == http.StatusNotModified {
			receipt.hash, receipt.at = oldHash, time.Now()
			if h.inRead != nil {
				h.inRead(resp)
			}
			return nil, oldHash, receipt, nil
		}
		err = errors.New(resp.Status)
		return
	}
	var reader io.Reader = resp.Body
	if h.sizeLimit > 0 && h.sizeLimit < int64(^uint64(0)>>1) {
		reader = io.LimitReader(reader, h.sizeLimit+1)
	}
	buf, err = io.ReadAll(reader)
	if err != nil {
		return
	}
	if h.sizeLimit > 0 && int64(len(buf)) > h.sizeLimit {
		err = errors.New("HTTP resource body exceeds size limit")
		return
	}
	hash = utils.MakeHash(buf)
	receipt.hash, receipt.at = hash, time.Now()
	if h.inRead != nil {
		h.inRead(resp)
	}
	return
}

func NewHTTPVehicle(url string, path string, proxy string, header http.Header, timeout time.Duration, sizeLimit int64, defaults ...HTTPDefaults) *HTTPVehicle {
	vehicle := &HTTPVehicle{
		url:       url,
		path:      path,
		proxy:     proxy,
		header:    header,
		timeout:   timeout,
		sizeLimit: sizeLimit,
	}
	if len(defaults) > 0 {
		value := defaults[0]
		vehicle.defaults = &value
	}
	return vehicle
}
