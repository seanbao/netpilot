package ca

import (
	"context"
	"crypto/x509"
	_ "embed"
	"errors"
	"fmt"
	"os"
	"strconv"
	"sync"

	"github.com/metacubex/mihomo/common/once"
	"github.com/metacubex/mihomo/ntp"

	"github.com/metacubex/tls"
)

var globalCertPool *x509.CertPool
var mutex sync.RWMutex
var errNotMatch = errors.New("certificate fingerprints do not match")

//go:embed ca-certificates.crt
var _CaCertificates []byte
var DisableEmbedCa, _ = strconv.ParseBool(os.Getenv("DISABLE_EMBED_CA"))
var DisableSystemCa, _ = strconv.ParseBool(os.Getenv("DISABLE_SYSTEM_CA"))

func AddCertificate(certificate string) error {
	mutex.Lock()
	defer mutex.Unlock()

	pool := getCertPoolLocked().Clone()
	if err := appendCertificate(pool, certificate); err != nil {
		return err
	}
	globalCertPool = pool
	return nil
}

func appendCertificate(pool *x509.CertPool, certificate string) error {
	if certificate == "" {
		return fmt.Errorf("certificate is empty")
	}
	if pool.AppendCertsFromPEM([]byte(certificate)) {
		return nil
	} else if cert, err := x509.ParseCertificate([]byte(certificate)); err == nil {
		pool.AddCert(cert)
		return nil
	} else {
		return fmt.Errorf("add certificate failed")
	}
}

func newCertPool() *x509.CertPool {
	var pool *x509.CertPool
	var err error
	if DisableSystemCa {
		pool = x509.NewCertPool()
	} else {
		pool, err = x509.SystemCertPool()
		if err != nil {
			pool = x509.NewCertPool()
		}
	}
	if !DisableEmbedCa {
		pool.AppendCertsFromPEM(_CaCertificates)
	}
	return pool
}

func ResetCertificate() {
	mutex.Lock()
	defer mutex.Unlock()
	globalCertPool = newCertPool()
}

func GetCertPool() *x509.CertPool {
	mutex.Lock()
	defer mutex.Unlock()
	return getCertPoolLocked()
}

func getCertPoolLocked() *x509.CertPool {
	if globalCertPool == nil {
		globalCertPool = newCertPool()
	}
	return globalCertPool
}

// WithCertificates builds a detached trust store from the same base roots as a
// newly applied configuration. Readers never observe a partially updated pool.
func WithCertificates(ctx context.Context, certificates []string) (context.Context, error) {
	pool := newCertPool()
	for _, certificate := range certificates {
		if err := appendCertificate(pool, certificate); err != nil {
			return nil, err
		}
	}
	return context.WithValue(ctx, certPoolKey{}, pool), nil
}

type certPoolKey struct{}

// TLSConfigForDial preserves the adapter's SNI and client authentication.
// A candidate TLS proxy hop verifies its peer with the same private roots as
// the HTTPS request carried through it.
func TLSConfigForDial(ctx context.Context, cfg *tls.Config) *tls.Config {
	if pool, ok := ctx.Value(certPoolKey{}).(*x509.CertPool); ok {
		cfg = cfg.Clone()
		cfg.RootCAs = pool
	}
	return cfg
}

type Option struct {
	TLSConfig   *tls.Config
	Fingerprint string
	ZeroTrust   bool
	Certificate string
	PrivateKey  string
}

func GetTLSConfig(opt Option) (tlsConfig *tls.Config, err error) {
	return GetTLSConfigForContext(context.Background(), opt)
}

func GetTLSConfigForContext(ctx context.Context, opt Option) (tlsConfig *tls.Config, err error) {
	tlsConfig = opt.TLSConfig
	if tlsConfig == nil {
		tlsConfig = &tls.Config{}
	}
	tlsConfig.Time = ntp.Now

	if opt.ZeroTrust {
		tlsConfig.RootCAs = zeroTrustCertPool()
	} else if pool, ok := ctx.Value(certPoolKey{}).(*x509.CertPool); ok {
		tlsConfig.RootCAs = pool
	} else {
		tlsConfig.RootCAs = GetCertPool()
	}

	if len(opt.Fingerprint) > 0 {
		verifier, err := NewFingerprintVerifier(opt.Fingerprint, tlsConfig.Time)
		if err != nil {
			return nil, err
		}
		tlsConfig.VerifyConnection = func(state tls.ConnectionState) error {
			// [ConnectionState.ServerName] can return the actual ServerName needed for verification,
			// avoiding inconsistencies caused by [tlsConfig.ServerName] being modified after the [NewFingerprintVerifier] call.
			// https://github.com/golang/go/issues/36736#issuecomment-587925536
			return verifier(state.PeerCertificates, state.ServerName)
		}
		tlsConfig.InsecureSkipVerify = true
	}

	if len(opt.Certificate) > 0 || len(opt.PrivateKey) > 0 {
		certLoader, err := NewTLSKeyPairLoader(opt.Certificate, opt.PrivateKey)
		if err != nil {
			return nil, err
		}
		tlsConfig.GetClientCertificate = func(*tls.CertificateRequestInfo) (*tls.Certificate, error) {
			return certLoader()
		}
	}
	return tlsConfig, nil
}

var zeroTrustCertPool = once.OnceValue(func() *x509.CertPool {
	if len(_CaCertificates) != 0 { // always using embed cert first
		zeroTrustCertPool := x509.NewCertPool()
		if zeroTrustCertPool.AppendCertsFromPEM(_CaCertificates) {
			return zeroTrustCertPool
		}
	}
	return nil // fallback to system pool
})
