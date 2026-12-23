package http

import (
	"context"
	"io"
	"net"
	URL "net/url"
	"runtime"
	"strings"
	"sync/atomic"
	"time"

	"github.com/metacubex/mihomo/component/ca"
	"github.com/metacubex/mihomo/component/dialer"
	"github.com/metacubex/mihomo/component/proxydialer"
	"github.com/metacubex/mihomo/component/resolver"
	C "github.com/metacubex/mihomo/constant"
	"github.com/metacubex/mihomo/listener/inner"

	"github.com/metacubex/http"
)

var (
	ua atomic.Value // Immutable string; formal apply may overlap a resource read.
)

func UA() string {
	if value := ua.Load(); value != nil {
		return value.(string)
	}
	return ""
}

func SetUA(UA string) {
	ua.Store(UA)
}

func HttpRequest(ctx context.Context, url, method string, header map[string][]string, body io.Reader, options ...Option) (*http.Response, error) {
	opt := option{}
	for _, o := range options {
		o(&opt)
	}
	method = strings.ToUpper(method)
	urlRes, err := URL.Parse(url)
	if err != nil {
		return nil, redactHTTPError(err)
	}

	req, err := http.NewRequest(method, urlRes.String(), body)
	if err != nil {
		return nil, redactHTTPError(err)
	}

	for k, v := range header {
		// An explicitly empty/null UA list suppresses the default just like
		// an explicit empty UA value. Add's zero-iteration path loses that key.
		if len(v) == 0 && strings.EqualFold(k, "User-Agent") {
			req.Header["User-Agent"] = nil
		}
		for _, v := range v {
			req.Header.Add(k, v)
		}
	}

	if _, supplied := req.Header["User-Agent"]; !supplied {
		var userAgent string
		if opt.userAgent != nil {
			userAgent = *opt.userAgent
		} else {
			userAgent = UA()
		}
		req.Header.Set("User-Agent", userAgent)
	}

	if user := urlRes.User; user != nil {
		password, _ := user.Password()
		req.SetBasicAuth(user.Username(), password)
	}

	req = req.WithContext(ctx)

	tlsConfig, err := ca.GetTLSConfigForContext(ctx, opt.caOption)
	if err != nil {
		return nil, err
	}

	bootstrap := resolver.BootstrapFromContext(ctx)
	requestCtx := ctx
	transport := &http.Transport{
		// from http.DefaultTransport
		DisableKeepAlives:     runtime.GOOS == "android" || bootstrap != nil,
		MaxIdleConns:          100,
		IdleConnTimeout:       30 * time.Second,
		TLSHandshakeTimeout:   10 * time.Second,
		ExpectContinueTimeout: 1 * time.Second,
		DialContext: func(ctx context.Context, network, address string) (net.Conn, error) {
			if bootstrap != nil {
				// A private transport has just one request. Tie even its pending dial to it.
				ctx = requestCtx
				if opt.dialer == nil {
					return dialer.DialContext(ctx, network, address, dialer.WithResolver(bootstrap.Direct))
				}
			}
			if opt.dialer != nil {
				return opt.dialer.DialContext(ctx, network, address)
			}
			if conn, err := inner.HandleTcp(inner.GetTunnel(), address, opt.specialProxy); err == nil {
				return conn, nil
			}
			return dialer.DialContext(ctx, network, address)
		},
		TLSClientConfig: tlsConfig,
	}

	if bootstrap != nil && opt.dialer != nil && method == http.MethodGet && body == nil && urlRes.Scheme == "https" {
		proxydialer.BindBootstrapHTTPS(requestCtx, transport, opt.dialer)
	}
	client := http.Client{Transport: transport}
	response, err := client.Do(req)
	return response, redactHTTPError(err)
}

// redactHTTPError keeps network error classification while preventing provider credentials and
// signed URL material from entering GoLog or the gomobile error returned to Android.
func redactHTTPError(err error) error {
	if err == nil {
		return nil
	}
	urlErr, ok := err.(*URL.Error)
	if !ok {
		return err
	}
	sanitized := *urlErr
	sanitized.URL = redactHTTPURL(urlErr.URL)
	return &sanitized
}

func redactHTTPURL(raw string) string {
	parsed, err := URL.Parse(raw)
	if err != nil {
		return "<redacted-http-url>"
	}
	parsed.User = nil
	parsed.RawQuery = ""
	parsed.ForceQuery = false
	parsed.Fragment = ""
	parsed.RawFragment = ""
	return parsed.String()
}

type Option func(opt *option)

type option struct {
	specialProxy string
	dialer       C.Dialer
	caOption     ca.Option
	userAgent    *string // nil uses the live default; an explicit empty value does not.
}

// WithUserAgent binds one configuration's HTTP default without publishing it
// globally. A caller-supplied User-Agent header, even empty, is authoritative.
func WithUserAgent(userAgent string) Option {
	return func(opt *option) { opt.userAgent = &userAgent }
}

func WithSpecialProxy(name string) Option {
	return func(opt *option) {
		opt.specialProxy = name
	}
}

func WithDialer(dialer C.Dialer) Option {
	return func(opt *option) {
		opt.dialer = dialer
	}
}

func WithCAOption(caOption ca.Option) Option {
	return func(opt *option) {
		opt.caOption = caOption
	}
}
