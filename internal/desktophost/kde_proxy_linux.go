//go:build linux && !android

package desktophost

import (
	"context"
	"errors"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"
)

type kdeProxy struct{ reader, writer string }

func (kdeProxy) alternateDesktop() proxyBackend { return nativeProxy{} }
func (nativeProxy) alternateDesktop() proxyBackend {
	kde, _ := findKDEProxy()
	return kde
}

func findKDEProxy() (kdeProxy, bool) {
	for _, version := range []string{"6", "5"} {
		reader, rerr := exec.LookPath("kreadconfig" + version)
		writer, werr := exec.LookPath("kwriteconfig" + version)
		if rerr == nil && werr == nil {
			return kdeProxy{reader, writer}, true
		}
	}
	return kdeProxy{}, false
}

func (kdeProxy) settings(a *net.TCPAddr) []proxyValue {
	return []proxyValue{
		{Key: "httpProxy", Value: "http://" + a.String(), Present: true},
		{Key: "httpsProxy", Value: "http://" + a.String(), Present: true},
		{Key: "socksProxy", Value: "socks://" + a.String(), Present: true},
		{Key: "NoProxyFor", Value: "localhost,127.0.0.0/8,::1", Present: true},
		{Key: "ReversedException", Value: "false", Present: true},
		{Key: "ProxyType", Value: "1", Present: true}, // Enable manual mode last.
	}
}

func kdeProxyArgs(file, key string) []string {
	return []string{"--file", file, "--group", "Proxy Settings", "--key", key}
}

func kdeUserProxyFile() (string, error) {
	dir, err := os.UserConfigDir()
	if err != nil {
		return "", err
	}
	// An absolute file selects the user's layer, including explicitly empty
	// keys. Deleting a previously absent key restores desktop inheritance.
	return filepath.Join(dir, "kioslaverc"), nil
}

func (k kdeProxy) read(ctx context.Context, key string) (proxyValue, error) {
	file, err := kdeUserProxyFile()
	if err != nil {
		return proxyValue{}, err
	}
	missing := "netpilot-absent-" + randomHex(16)
	b, err := exec.CommandContext(ctx, k.reader, append(kdeProxyArgs(file, key), "--default", missing)...).Output()
	if err != nil {
		return proxyValue{Key: key}, err
	}
	value, ok := strings.CutSuffix(string(b), "\n")
	if !ok {
		return proxyValue{}, errors.New("incomplete KDE proxy setting")
	}
	if value == missing {
		return proxyValue{Key: key}, nil
	}
	return proxyValue{Key: key, Value: value, Present: true}, nil
}

func (k kdeProxy) write(ctx context.Context, v proxyValue) error {
	if v.Present {
		// Use KConfig's cascaded view to honor administrator-locked entries.
		args := append(kdeProxyArgs("kioslaverc", v.Key), "--", v.Value)
		return exec.CommandContext(ctx, k.writer, args...).Run()
	}
	file, err := kdeUserProxyFile()
	if err != nil {
		return err
	}
	return exec.CommandContext(ctx, k.writer, append(kdeProxyArgs(file, v.Key), "--delete")...).Run()
}

func (kdeProxy) notify() error {
	ctx, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()
	return exec.CommandContext(ctx, "dbus-send", "--session", "--type=signal", "/KIO/Scheduler",
		"org.kde.KIO.Scheduler.reparseSlaveConfiguration", "string:").Run()
}
