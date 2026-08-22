//go:build linux

package targetlab

import (
	"context"
	"crypto/tls"
	"crypto/x509"
	"encoding/json"
	"errors"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"syscall"
	"testing"
	"time"
)

func TestStablePairClosedNamespaceManifestTLSCalibrationAndRefusal(t *testing.T) {
	if input := os.Getenv("NETPILOT_STABLE_PAIR_TEST_INPUT"); input != "" {
		bytes, err := os.ReadFile(input)
		if err != nil {
			t.Fatal(err)
		}
		var payload struct {
			Plan       StablePairPlan
			PrivateKey string
			ParentNS   string
		}
		if err := json.Unmarshal(bytes, &payload); err != nil {
			t.Fatal(err)
		}
		payload.Plan.PrivateKeyPEM = payload.PrivateKey
		namespace, err := os.Readlink("/proc/self/ns/net")
		if err != nil || namespace == payload.ParentNS {
			t.Fatal("not an independent network namespace", err)
		}
		config := Config{Stable: &payload.Plan, ListenIP: payload.Plan.Address, AdvertiseIP: payload.Plan.Address}
		for _, change := range []func(*Config){
			func(c *Config) { c.ListenIP = "127.0.0.1" },
			func(c *Config) { c.AdvertiseIP = "127.0.0.1" },
			func(c *Config) { c.EnableExtended = true },
			func(c *Config) { c.EnableDownloads = true },
		} {
			bad := config
			change(&bad)
			if lab, err := Start(bad); err == nil || lab != nil {
				if lab != nil {
					_ = lab.Close()
				}
				t.Fatal("partial/mixed stable fixture accepted")
			}
		}
		var original Manifest
		for arm := 0; arm < 3; arm++ {
			lab, err := Start(config)
			if err != nil {
				t.Fatal(err)
			}
			t.Cleanup(func() { _ = lab.Close() })
			manifest := lab.Manifest()
			if arm == 0 {
				original = manifest
			} else if !reflect.DeepEqual(manifest, original) {
				t.Fatal("three identical plans produced different actual manifests")
			}
			if manifest.RunID != payload.Plan.PairID || manifest.ProxyAddress != "198.51.100.20:3128" || manifest.DNSAddress != "198.51.100.20:1053" {
				t.Fatal("actual endpoint identity changed")
			}
			roots := x509.NewCertPool()
			if !roots.AppendCertsFromPEM([]byte(manifest.CA)) {
				t.Fatal("run CA")
			}
			conn, err := tls.DialWithDialer(&net.Dialer{Timeout: time.Second}, "tcp4", "198.51.100.20:8443", &tls.Config{RootCAs: roots, ServerName: "alpha.business." + manifest.RunID + ".targetlab.test", MinVersion: tls.VersionTLS12})
			if err != nil {
				t.Fatal("actual listener TLS verification", err)
			}
			state := conn.ConnectionState()
			_ = conn.Close()
			if len(state.VerifiedChains) != 1 || len(state.PeerCertificates) != 2 || hash(state.PeerCertificates[0].Raw) != payload.Plan.LeafSHA256 || hash(state.PeerCertificates[1].Raw) != payload.Plan.CASHA256 {
				t.Fatal("actual server material differs from frozen plan")
			}
			refused, err := net.DialTimeout("tcp4", "198.51.100.20:8445", time.Second)
			if refused != nil {
				_ = refused.Close()
				t.Fatal("reserved refusal port accepted a socket")
			}
			if !errors.Is(err, syscall.ECONNREFUSED) {
				t.Fatal("expected actual SYN refusal", err)
			}
			ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
			report, err := Calibrate(ctx, lab)
			cancel()
			if err != nil || !report.Passed || len(report.Attempts) != 10 {
				t.Fatal("real full-body/socket calibration", err, report.Passed)
			}
			if err := lab.Close(); err != nil {
				t.Fatal(err)
			}
			resources := lab.ResourceSnapshot()
			if resources["close_requested"] != true || resources["close_completed"] != true || resources["active_connections"] != 0 {
				t.Fatal("known worker/connection cleanup absent", resources)
			}
			for _, endpoint := range []string{"198.51.100.20:8443", "198.51.100.20:8445", "198.51.100.20:9443", "198.51.100.20:9445", "198.51.100.20:3128"} {
				conn, err := net.DialTimeout("tcp4", endpoint, time.Second)
				if conn != nil {
					_ = conn.Close()
					t.Fatal("owned endpoint remained after Close", endpoint)
				}
				if !errors.Is(err, syscall.ECONNREFUSED) {
					t.Fatal("closed endpoint not refused", endpoint, err)
				}
			}
		}
		return
	}
	pair, err := StablePairID("7301047301050001", "E3", 1)
	if err != nil {
		t.Fatal(err)
	}
	plan, err := NewStablePairPlan(pair)
	if err != nil {
		t.Fatal(err)
	}
	parent, err := os.Readlink("/proc/self/ns/net")
	if err != nil {
		t.Fatal(err)
	}
	payload := struct {
		Plan       *StablePairPlan
		PrivateKey string
		ParentNS   string
	}{plan, plan.PrivateKeyPEM, parent}
	encoded, err := json.Marshal(payload)
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	if err := os.Chmod(dir, 0700); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(dir, "owned-fixture-key.json")
	if err := os.WriteFile(path, encoded, 0600); err != nil {
		t.Fatal(err)
	}
	binary, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 45*time.Second)
	defer cancel()
	command := exec.CommandContext(ctx, "unshare", "-Urn", "sh", "-eu", "-c", `ip link set lo up
ip addr add 198.51.100.20/32 dev lo
exec "$@"`, "stable-pair", binary, "-test.run=^TestStablePairClosedNamespaceManifestTLSCalibrationAndRefusal$", "-test.timeout=40s", "-test.v")
	command.Env = append(os.Environ(), "NETPILOT_STABLE_PAIR_TEST_INPUT="+path)
	output, err := command.CombinedOutput()
	if err != nil {
		t.Fatalf("actual stable closed-namespace service: %v\n%s", err, output)
	}
	t.Logf("%s", output)
}
