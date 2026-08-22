// targetlab is a standalone lab launcher, never an Android or product verifier.
package main

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"os"
	"os/signal"
	"path/filepath"
	"syscall"
	"time"

	"github.com/seanbao/netpilot/internal/acceptance/targetlab"
)

func main() {
	if err := run(); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

func run() (runErr error) {
	listen := flag.String("listen-ip", "127.0.0.1", "IPv4 listen address; use a LAN interface for physical devices")
	advertise := flag.String("advertise-ip", "127.0.0.1", "IPv4 address reachable by both calibration and device")
	extended := flag.Bool("extended", true, "enable independent IPv6, UDP association and HTTP/3 protocol fixtures")
	downloads := flag.Bool("downloads", true, "enable bounded 1 MiB downloads, a partial-body proxy stall and a same-address healthy control")
	listenIPv6 := flag.String("ipv6-listen-ip", "::1", "IPv6 listen address; loopback proves host support only")
	advertiseIPv6 := flag.String("ipv6-advertise-ip", "::1", "IPv6 destination address; device/LAN validation remains not_run")
	proxyAlias := flag.String("protocol-proxy-alias-ipv4", "", "optional documentation-address alias for business beta UDP/QUIC at the controlled SOCKS relay; no public reachability claim")
	out := flag.String("out", "", "new output directory; existing directory is refused")
	calibrateOnly := flag.Bool("calibrate-only", false, "run independent host calibration then close")
	lifetime := flag.Duration("lifetime", 15*time.Minute, "maximum server lifetime")
	flag.Parse()
	if *out == "" || *lifetime <= 0 || *lifetime > time.Hour {
		return fmt.Errorf("provide -out and lifetime in (0,1h]")
	}
	if err := os.Mkdir(*out, 0700); err != nil {
		return err
	}
	lab, err := targetlab.Start(targetlab.Config{ListenIP: *listen, AdvertiseIP: *advertise, EnableExtended: *extended, EnableDownloads: *downloads, ListenIPv6: *listenIPv6, AdvertiseIPv6: *advertiseIPv6, ProtocolProxyAliasIPv4: *proxyAlias})
	if err != nil {
		return err
	}
	defer lab.Close()
	write := func(name string, value any) error {
		data, err := json.MarshalIndent(value, "", "  ")
		if err != nil {
			return err
		}
		return os.WriteFile(filepath.Join(*out, name), append(data, '\n'), 0600)
	}
	defer func() {
		closeErr := lab.Close()
		receipts, proxies := lab.Receipts()
		runErr = errors.Join(runErr, closeErr, write("server-receipts.json", receipts), write("proxy-receipts.json", proxies),
			write("download-receipts.json", lab.DownloadReceipts()),
			write("protocol-evidence.json", lab.ProtocolEvidence()),
			write("proxy-setup-evidence.json", lab.ProxySetupEvidence()),
			write("cleanup.json", map[string]any{"run_id": lab.Manifest().RunID, "fixture_closed": closeErr == nil, "android_acceptance": false}))
	}()
	if err = write("manifest.json", lab.Manifest()); err != nil {
		return err
	}
	if err = write("protocol-calibration.json", targetlab.ProtocolCalibrationReport{RunID: lab.Manifest().RunID, Status: "not_run", Capabilities: lab.Manifest().Capabilities, DeviceValidation: "not_run"}); err != nil {
		return err
	}
	ctx, cancel := context.WithTimeout(context.Background(), *lifetime)
	defer cancel()
	ctx, stop := signal.NotifyContext(ctx, os.Interrupt, syscall.SIGTERM)
	defer stop()
	calibration, err := targetlab.Calibrate(ctx, lab)
	if err != nil {
		return err
	}
	if err = write("calibration.json", calibration); err != nil {
		return err
	}
	if !calibration.Passed {
		return fmt.Errorf("calibration conditions failed; see calibration.json")
	}
	downloadCalibration, downloadErr := targetlab.CalibrateDownloads(ctx, lab)
	if err = write("download-calibration.json", downloadCalibration); err != nil {
		return err
	}
	if downloadErr != nil {
		return downloadErr
	}
	if *downloads && !downloadCalibration.Passed {
		return fmt.Errorf("download calibration conditions failed; see download-calibration.json")
	}
	protocolCalibration, protocolErr := targetlab.CalibrateProtocols(ctx, lab)
	if err = write("protocol-calibration.json", protocolCalibration); err != nil {
		return err
	}
	if protocolErr != nil {
		return protocolErr
	}
	if *extended && !protocolCalibration.Passed {
		return fmt.Errorf("protocol calibration conditions failed; see protocol-calibration.json")
	}
	fmt.Printf("targetlab run=%s host_calibration=passed protocol_calibration=%s android=not_run manifest=%s\n", lab.Manifest().RunID, protocolCalibration.Status, filepath.Join(*out, "manifest.json"))
	if !*calibrateOnly {
		<-ctx.Done()
	}
	return nil
}
