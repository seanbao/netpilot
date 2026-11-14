//go:build (linux && !android) || windows

package desktophost

import (
	"context"
	"errors"
	"net"
	"path/filepath"
	"testing"
)

type manualProxyFixture struct{ memoryProxy }

func (manualProxyFixture) settings(a *net.TCPAddr) []proxyValue {
	return []proxyValue{
		{Key: "ProxyServer", Value: a.String(), Kind: 1, Present: true},
		{Key: "ProxyOverride", Value: "<local>", Kind: 1, Present: true},
		{Key: "ProxyEnable", Value: "1", Kind: 4, Present: true},
		{Key: "AutoConfigURL"},
		{Key: connectionFlagsKey, Value: "3", Kind: 4, Present: true},
	}
}

func (b manualProxyFixture) writeManualConnection(ctx context.Context, flags, server, enabled proxyValue) error {
	for _, value := range []proxyValue{flags, server, enabled} {
		if err := b.write(ctx, value); err != nil {
			return err
		}
	}
	return nil
}

type unavailableConnection struct{ manualProxyFixture }

func (unavailableConnection) writeManualConnection(context.Context, proxyValue, proxyValue, proxyValue) error {
	return errors.New("connection unavailable")
}

func TestManualProxyRestoreRetriesAtomicModeAndEndpoint(t *testing.T) {
	b := manualProxyFixture{memoryProxy{map[string]proxyValue{
		connectionFlagsKey: {Key: connectionFlagsKey, Value: "9", Kind: 4, Present: true},
	}}}
	p := systemProxy{backend: b, journal: filepath.Join(privateTestDir(t), "journal")}
	a := &net.TCPAddr{IP: net.IPv4(127, 0, 0, 1), Port: 8001}
	if err := p.enable(t.Context(), a); err != nil {
		t.Fatal(err)
	}
	p.backend = unavailableConnection{b}
	if err := p.restore(); err == nil {
		t.Fatal("missing write failure")
	}
	if b.values["ProxyServer"].Value != a.String() || b.values["ProxyEnable"].Value != "1" {
		t.Fatal("lost recovery ownership", b.values)
	}
	p.backend = b
	if err := p.restore(); err != nil {
		t.Fatal(err)
	}
	if b.values[connectionFlagsKey].Value != "9" || b.values["ProxyServer"].Present || b.values["ProxyEnable"].Present {
		t.Fatal(b.values)
	}
}

func TestRestorePreservesReplacementManualProxy(t *testing.T) {
	for _, reenable := range []bool{false, true} {
		b := manualProxyFixture{memoryProxy{map[string]proxyValue{
			connectionFlagsKey: {Key: connectionFlagsKey, Value: "9", Kind: 4, Present: true},
			"ProxyEnable":      {Key: "ProxyEnable", Value: "0", Kind: 4, Present: true},
		}}}
		p := systemProxy{backend: b, journal: filepath.Join(privateTestDir(t), "proxy.json")}
		a := &net.TCPAddr{IP: net.IPv4(127, 0, 0, 1), Port: 7831}
		if err := p.enable(t.Context(), a); err != nil {
			t.Fatal(err)
		}
		replacement := proxyValue{Key: "ProxyServer", Value: "replacement.example:3128", Kind: 1, Present: true}
		b.values["ProxyServer"] = replacement
		if reenable {
			a.Port++
			if err := p.enable(t.Context(), a); err != nil {
				t.Fatal(err)
			}
		}
		if err := p.restore(); err != nil {
			t.Fatal(err)
		}
		if b.values["ProxyServer"] != replacement || b.values[connectionFlagsKey].Value != "3" || b.values["ProxyEnable"].Value != "1" {
			t.Fatal("replacement proxy lost during restoration", b.values)
		}
	}
}
