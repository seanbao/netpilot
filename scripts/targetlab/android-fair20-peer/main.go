// android-fair20-peer owns one explicitly addressed test peer. Its control is
// stdin only: no control listener, routing changes, calibration or Android calls.
package main

import (
	"bufio"
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"os/signal"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"syscall"
	"time"

	"github.com/seanbao/netpilot/internal/acceptance/targetlab"
)

const exportLimit = 64 * 1024 * 1024

var safeName = regexp.MustCompile(`^[a-z][a-z0-9-]{0,95}$`)
var safeRequest = regexp.MustCompile(`^[A-Za-z0-9._-]{1,64}$`)

type options struct {
	spec                targetlab.PhysicalPairSpec
	out                 string
	lifetime            time.Duration
	prepareOnly         bool
	plan                string
	privateKey          string
	expectedManifestSHA string
}

type command struct{ Command, Name, RequestID string }
type inputCommand struct {
	command command
	err     error
}

type receiptBundle struct {
	SchemaVersion           int                         `json:"schema_version"`
	PairID                  string                      `json:"pair_id"`
	ManifestSHA256          string                      `json:"manifest_sha256"`
	SnapshotName            string                      `json:"snapshot_name"`
	SnapshotStartedUnixMS   int64                       `json:"snapshot_started_unix_ms"`
	SnapshotCompletedUnixMS int64                       `json:"snapshot_completed_unix_ms"`
	SourceReceipts          []targetlab.Receipt         `json:"source_receipts"`
	ProxyReceipts           []targetlab.ProxyReceipt    `json:"proxy_receipts"`
	Resources               map[string]any              `json:"resources"`
	DownloadReceipts        []targetlab.DownloadReceipt `json:"download_receipts,omitempty"`
}

func main() {
	if err := run(os.Args[1:], os.Stdin, os.Stdout, os.Stderr); err != nil {
		fmt.Fprintln(os.Stderr, "owned physical peer failed:", err)
		os.Exit(1)
	}
}

func parseOptions(args []string, stderr io.Writer) (options, error) {
	var o options
	f := flag.NewFlagSet("android-fair20-peer", flag.ContinueOnError)
	f.SetOutput(stderr)
	f.StringVar(&o.spec.PairID, "pair-id", "", "exact deterministic16hex pair identity")
	f.StringVar(&o.spec.ListenIP, "listen-ip", "", "explicit local IPv4 listener;0.0.0.0 requires -origin-ip")
	f.StringVar(&o.spec.AdvertiseIP, "advertise-ip", "", "nonlocal IPv4 returned to device DNS; not a reachability claim")
	f.StringVar(&o.spec.OriginIPv4, "origin-ip", "", "actual receiving local IPv4; may be private behind explicit NAT")
	f.StringVar(&o.spec.ProxyAdvertiseIP, "proxy-advertise-ip", "", "device-reachable CONNECT address; LAN allowed; default advertise-ip")
	f.StringVar(&o.spec.DNSAdvertiseIP, "dns-advertise-ip", "", "device-reachable DNS address; LAN allowed; default advertise-ip")
	f.IntVar(&o.spec.Ports.BusinessPublic, "business-public-port", 0, "frozen public business HTTPS listener; required behind NAT")
	f.IntVar(&o.spec.Ports.BusinessPrivate, "business-private-port", 0, "loopback business proxy-only backend;0 chooses an ephemeral port")
	f.IntVar(&o.spec.Ports.BusinessRefusal, "business-refusal-port", 0, "owned non-listening business TCP port; required behind NAT")
	f.IntVar(&o.spec.Ports.CalibrationPublic, "calibration-public-port", 0, "separate calibration HTTPS listener; required behind NAT")
	f.IntVar(&o.spec.Ports.CalibrationPrivate, "calibration-private-port", 0, "loopback calibration proxy-only backend;0 chooses an ephemeral port")
	f.IntVar(&o.spec.Ports.CalibrationRefusal, "calibration-refusal-port", 0, "owned non-listening calibration TCP port; required behind NAT")
	f.IntVar(&o.spec.Ports.Proxy, "proxy-port", 0, "frozen CONNECT listener; required when its address is translated")
	f.IntVar(&o.spec.Ports.DNS, "dns-port", 0, "frozen UDP DNS listener; required when its address is translated")
	f.IntVar(&o.spec.DNSAnswerTTLSeconds, "dns-answer-ttl-seconds", 0, "optional frozen physical DNS answer TTL in1..60seconds; omitted retains legacy1second")
	f.StringVar(&o.spec.DownloadScenario, "download-scenario", "", "optional closed physical download scene: proxy_slow_direct_fast_v1, direct_slow_proxy_fast_v1, origin_limited_v1 or early_progress_budget_v1")
	f.StringVar(&o.out, "out", "", "fresh exact owned output directory; existing directories refused")
	f.DurationVar(&o.lifetime, "lifetime", 15*time.Minute, "maximum owned lifetime in(0,5h]; stdin EOF also closes")
	f.BoolVar(&o.prepareOnly, "prepare-only", false, "offline material/manifest export only; all8 ports must be nonzero")
	f.StringVar(&o.plan, "plan", "", "exact prior0600 public plan.json; never regenerate its CA/leaf")
	f.StringVar(&o.privateKey, "private-key", "", "separate0600 owned-leaf-key.pem beside the prepared plan")
	f.StringVar(&o.expectedManifestSHA, "expected-manifest-sha256", "", "required frozen manifest hash when reusing prepared material")
	if err := f.Parse(args); err != nil {
		return o, err
	}
	dnsTTLChosen, downloadChosen := false, false
	f.Visit(func(value *flag.Flag) {
		dnsTTLChosen = dnsTTLChosen || value.Name == "dns-answer-ttl-seconds"
		downloadChosen = downloadChosen || value.Name == "download-scenario"
	})
	if downloadChosen && !targetlab.PhysicalDownloadScenarioSupported(o.spec.DownloadScenario) {
		return o, errors.New("explicit physical download scenario is invalid")
	}
	if dnsTTLChosen && (o.spec.DNSAnswerTTLSeconds < 1 || o.spec.DNSAnswerTTLSeconds > 60) {
		return o, errors.New("explicit DNS answer TTL must be within1..60seconds")
	}
	if f.NArg() != 0 || o.out == "" || !filepath.IsAbs(o.out) || filepath.Clean(o.out) != o.out ||
		o.lifetime <= 0 || o.lifetime > 5*time.Hour {
		return o, errors.New("explicit pair/listen/advertise/fresh absolute output and bounded lifetime required")
	}
	if o.plan != "" {
		if o.prepareOnly || o.privateKey == "" || !regexp.MustCompile(`^[0-9a-f]{64}$`).MatchString(o.expectedManifestSHA) ||
			o.spec != (targetlab.PhysicalPairSpec{}) {
			return o, errors.New("prepared start requires plan/key/frozen manifest hash without address, port or DNS TTL overrides")
		}
	} else if o.spec.ListenIP == "" || o.spec.AdvertiseIP == "" || o.spec.PairID == "" || o.privateKey != "" || o.expectedManifestSHA != "" {
		return o, errors.New("new physical material requires explicit pair/listen/advertise; prepared options cannot be mixed")
	}
	return o, nil
}

func run(args []string, stdin io.Reader, stdout, stderr io.Writer) (runErr error) {
	o, err := parseOptions(args, stderr)
	if err != nil {
		return err
	}
	plan, expectedRaw, err := loadPlan(o)
	if err != nil {
		return err
	}
	directory, err := newOwnedDirectory(o.out)
	if err != nil {
		return err
	}
	defer directory.close()
	started := time.Now().UTC()
	if o.prepareOnly {
		process, err := processIdentity()
		if err != nil {
			return err
		}
		manifest, err := plan.ExpectedManifest()
		if err != nil {
			return err
		}
		raw, err := encodeJSON(manifest)
		if err != nil {
			return err
		}
		if err := directory.write("owned-leaf-key.pem", []byte(plan.PrivateKeyPEM)); err != nil {
			return err
		}
		if err := directory.writeJSON("plan.json", plan); err != nil {
			return err
		}
		if err := directory.write("manifest.json", raw); err != nil {
			return err
		}
		peer := peerMetadata(plan, sum(raw), plan.Spec.Ports, process, started, o.lifetime)
		peer["listener_state"], peer["material_prepared"] = "not_started", true
		if err := directory.writeJSON("peer.json", peer); err != nil {
			return err
		}
		return json.NewEncoder(stdout).Encode(map[string]any{"schema_version": 1, "event": "prepared", "pair_id": plan.Spec.PairID,
			"manifest": "manifest.json", "manifest_sha256": sum(raw), "peer": "peer.json", "plan": "plan.json", "private_key": "owned-leaf-key.pem",
			"listeners_started": false, "reachability_proved": false, "android_acceptance": false})
	}
	lab, err := targetlab.Start(targetlab.Config{Physical: plan, ListenIP: plan.Spec.ListenIP, AdvertiseIP: plan.Spec.AdvertiseIP})
	if err != nil {
		return err
	}
	manifest := lab.Manifest()
	manifestRaw, err := encodeJSON(manifest)
	if err != nil {
		_ = lab.Close()
		return err
	}
	manifestSHA := sum(manifestRaw)
	if expectedRaw != nil && !bytes.Equal(manifestRaw, expectedRaw) {
		_ = lab.Close()
		return errors.New("actual listener manifest differs from prepared exact frozen bytes")
	}
	ports, err := lab.PhysicalPorts()
	if err != nil {
		_ = lab.Close()
		return err
	}
	process, err := processIdentity()
	if err != nil {
		_ = lab.Close()
		return err
	}
	ctx, cancel := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer cancel()
	readerContext, stopInput := context.WithCancel(ctx)
	var readerDone <-chan struct{}
	readerTerminated := func() bool {
		stopInput()
		if closer, ok := stdin.(io.Closer); ok {
			_ = closer.Close()
		}
		if readerDone == nil {
			return true
		}
		select {
		case <-readerDone:
			return true
		case <-time.After(250 * time.Millisecond):
			return false
		}
	}
	finished := false
	sequence := 0
	lastRequestID := ""
	encoder := json.NewEncoder(stdout)
	finish := func(reason string) error {
		if finished {
			return nil
		}
		finished = true
		closeStarted := time.Now()
		readerClosed := readerTerminated()
		done := make(chan error, 1)
		go func() { done <- lab.Close() }()
		var closeErr error
		select {
		case closeErr = <-done:
		case <-time.After(max(0, 5*time.Second-time.Since(closeStarted))):
			closeErr = errors.New("owned lab close remains unknown after5s")
		}
		bundle := snapshot(lab, plan.Spec.PairID, manifestSHA, "final")
		finalErr := directory.writeJSON("final-receipts.json", bundle)
		resources := lab.ResourceSnapshot()
		known := closeErr == nil && readerClosed && finalErr == nil && time.Since(closeStarted) <= 5*time.Second && resources["close_completed"] == true && resources["active_connections"] == 0
		cleanup := map[string]any{"schema_version": 1, "pair_id": plan.Spec.PairID, "manifest_sha256": manifestSHA,
			"close_reason": reason, "started_unix_ms": closeStarted.UnixMilli(), "completed_unix_ms": time.Now().UnixMilli(),
			"elapsed_ms": time.Since(closeStarted).Milliseconds(), "resources": resources, "stdin_reader_terminated": readerClosed,
			"cleanup_known": known, "private_keys_exported": false, "android_acceptance": false, "reachability_proved": false}
		cleanupErr := directory.writeJSON("cleanup.json", cleanup)
		metadataErr := encoder.Encode(map[string]any{"schema_version": 1, "event": "closed", "pair_id": plan.Spec.PairID,
			"request_id": lastRequestID, "request_sequence": sequence, "final_receipts": "final-receipts.json", "cleanup": "cleanup.json", "cleanup_known": known && cleanupErr == nil})
		if !readerClosed {
			closeErr = errors.Join(closeErr, errors.New("owned stdin reader termination unknown"))
		}
		return errors.Join(closeErr, finalErr, cleanupErr, metadataErr)
	}
	defer func() {
		if !finished {
			runErr = errors.Join(runErr, finish("startup_or_control_failure"))
		}
	}()
	if err = directory.write("manifest.json", manifestRaw); err != nil {
		return err
	}
	peer := peerMetadata(plan, manifestSHA, ports, process, started, o.lifetime)
	peer["listener_state"] = "running"
	if err = directory.writeJSON("peer.json", peer); err != nil {
		return err
	}
	if err = encoder.Encode(map[string]any{"schema_version": 1, "event": "ready", "pair_id": plan.Spec.PairID,
		"manifest": "manifest.json", "peer": "peer.json", "manifest_sha256": manifestSHA, "process": process,
		"reachability_proved": false, "android_acceptance": false}); err != nil {
		return err
	}
	commands := make(chan inputCommand, 1)
	done := make(chan struct{})
	readerDone = done
	go readCommands(readerContext, stdin, commands, done, plan.Spec.DownloadScenario != "")
	timer := time.NewTimer(time.Until(started.Add(o.lifetime)))
	defer timer.Stop()
	for {
		select {
		case <-ctx.Done():
			return finish("signal")
		case <-timer.C:
			return finish("lifetime")
		case input, ok := <-commands:
			if !ok {
				return finish("stdin_eof")
			}
			sequence++
			if sequence > 512 {
				return errors.Join(errors.New("owned command limit exhausted"), finish("command_limit"))
			}
			if input.err != nil {
				if err = encoder.Encode(map[string]any{"schema_version": 1, "event": "rejected", "request_sequence": sequence, "error_code": "invalid_command"}); err != nil {
					return err
				}
				continue
			}
			c := input.command
			if c.RequestID == "" {
				c.RequestID = fmt.Sprintf("cmd-%06d", sequence)
			}
			lastRequestID = c.RequestID
			if c.Command == "close" {
				return finish("stdin_close")
			}
			if c.Command == "release-held" {
				if err := lab.ReleasePhysicalDownloadHeld(c.RequestID); err != nil {
					if err = encoder.Encode(map[string]any{"schema_version": 1, "event": "rejected", "request_id": c.RequestID, "request_sequence": sequence, "error_code": "held_release_declined"}); err != nil {
						return err
					}
				} else if err = encoder.Encode(map[string]any{"schema_version": 1, "event": "held-released", "run_id": plan.Spec.PairID, "request_id": c.RequestID, "request_sequence": sequence}); err != nil {
					return err
				}
				continue
			}
			name := "snapshot-" + c.Name + ".json"
			bundle := snapshot(lab, plan.Spec.PairID, manifestSHA, c.Name)
			if err = directory.writeJSON(name, bundle); err != nil {
				if errors.Is(err, os.ErrExist) {
					if err = encoder.Encode(map[string]any{"schema_version": 1, "event": "rejected", "request_id": c.RequestID, "request_sequence": sequence, "error_code": "snapshot_name_already_used"}); err != nil {
						return err
					}
					continue
				}
				return err
			}
			if err = encoder.Encode(map[string]any{"schema_version": 1, "event": "snapshot", "pair_id": plan.Spec.PairID,
				"request_id": c.RequestID, "request_sequence": sequence, "file": name,
				"source_receipts": len(bundle.SourceReceipts), "proxy_receipts": len(bundle.ProxyReceipts)}); err != nil {
				return err
			}
		}
	}
}

func peerMetadata(plan *targetlab.PhysicalPairPlan, manifestSHA string, ports targetlab.PhysicalPairPorts, process map[string]any, started time.Time, lifetime time.Duration) map[string]any {
	return map[string]any{"schema_version": 1, "pair_id": plan.Spec.PairID, "manifest_sha256": manifestSHA,
		"direct_ipv4": plan.Spec.AdvertiseIP, "origin_ipv4": plan.Spec.OriginIPv4, "listen_ip": plan.Spec.ListenIP,
		"proxy_advertise_ip": plan.Spec.ProxyAdvertiseIP, "dns_advertise_ip": plan.Spec.DNSAdvertiseIP,
		"ca_sha256": plan.CASHA256, "tls_leaf_sha256": plan.LeafSHA256, "leaf_certificate_pem": plan.CertificatePEM,
		"ports": ports, "process": process, "started_unix_ms": started.UnixMilli(), "lifetime_ms": lifetime.Milliseconds(),
		"deadline_unix_ms": started.Add(lifetime).UnixMilli(), "reachability_proved": false, "android_acceptance": false,
		"material_scope": "one_frozen_pair_all_arms_no_restart_or_regeneration", "private_keys_in_public_exports": false}
}

func loadPlan(o options) (*targetlab.PhysicalPairPlan, []byte, error) {
	if o.plan == "" {
		plan, err := targetlab.NewPhysicalPairPlan(o.spec)
		return plan, nil, err
	}
	if filepath.Dir(o.plan) != filepath.Dir(o.privateKey) {
		return nil, nil, errors.New("prepared plan and key must share their exact owned directory")
	}
	read := func(path string, maximum int64) ([]byte, error) {
		info, err := os.Lstat(path)
		if err != nil || !info.Mode().IsRegular() || info.Mode().Perm()&0077 != 0 || info.Size() <= 0 || info.Size() > maximum {
			return nil, errors.New("prepared material must be a bounded private regular file")
		}
		return os.ReadFile(path)
	}
	public, err := read(o.plan, 64*1024)
	if err != nil {
		return nil, nil, err
	}
	key, err := read(o.privateKey, 16*1024)
	if err != nil {
		return nil, nil, err
	}
	plan, err := targetlab.RestorePhysicalPairPlan(public, key)
	if err != nil {
		return nil, nil, err
	}
	manifest, err := plan.ExpectedManifest()
	if err != nil {
		return nil, nil, err
	}
	raw, err := encodeJSON(manifest)
	if err != nil || sum(raw) != o.expectedManifestSHA {
		return nil, nil, errors.New("prepared expected manifest hash differs from frozen input")
	}
	return plan, raw, nil
}

func snapshot(lab *targetlab.Lab, pair, manifestSHA, name string) receiptBundle {
	started := time.Now().UnixMilli()
	origins, proxies := lab.Receipts()
	if origins == nil {
		origins = []targetlab.Receipt{}
	}
	if proxies == nil {
		proxies = []targetlab.ProxyReceipt{}
	}
	resources := lab.ResourceSnapshot()
	return receiptBundle{SchemaVersion: 1, PairID: pair, ManifestSHA256: manifestSHA, SnapshotName: name,
		SnapshotStartedUnixMS: started, SnapshotCompletedUnixMS: time.Now().UnixMilli(), SourceReceipts: origins, ProxyReceipts: proxies, Resources: resources, DownloadReceipts: lab.DownloadReceipts()}
}

func readCommands(ctx context.Context, input io.Reader, output chan<- inputCommand, done chan<- struct{}, physicalDownload ...bool) {
	defer close(done)
	defer close(output)
	scanner := bufio.NewScanner(input)
	scanner.Buffer(make([]byte, 4096), 4096)
	for scanner.Scan() {
		c, err := parseCommand(scanner.Bytes(), physicalDownload...)
		select {
		case output <- inputCommand{c, err}:
		case <-ctx.Done():
			return
		}
		// A valid close is terminal control input. Do not scan another line:
		// closing an SSH stdin pipe does not reliably interrupt a blocked Scan.
		if err == nil && c.Command == "close" {
			return
		}
	}
	if scanner.Err() != nil {
		select {
		case output <- inputCommand{err: errors.New("bounded stdin line unreadable")}:
		case <-ctx.Done():
		}
	}
}

func parseCommand(raw []byte, physicalDownload ...bool) (command, error) {
	var c command
	bad := errors.New("invalid bounded peer command")
	if len(raw) == 0 || len(raw) > 4096 {
		return c, bad
	}
	decoder := json.NewDecoder(bytes.NewReader(raw))
	first, err := decoder.Token()
	if err != nil || first != json.Delim('{') {
		return c, bad
	}
	seen := map[string]bool{}
	for decoder.More() {
		token, err := decoder.Token()
		key, ok := token.(string)
		if err != nil || !ok || seen[key] {
			return c, bad
		}
		seen[key] = true
		valueToken, err := decoder.Token()
		value, valueOK := valueToken.(string)
		if err != nil || !valueOK {
			return c, bad
		}
		switch key {
		case "command":
			c.Command = value
		case "name":
			c.Name = value
		case "request_id":
			c.RequestID = value
		default:
			return c, bad
		}
	}
	last, err := decoder.Token()
	if err != nil || last != json.Delim('}') {
		return c, bad
	}
	var extra any
	if decoder.Decode(&extra) != io.EOF {
		return c, bad
	}
	if c.RequestID != "" && !safeRequest.MatchString(c.RequestID) {
		return c, bad
	}
	if c.Command == "release-held" && len(physicalDownload) == 1 && physicalDownload[0] && c.Name == "" && regexp.MustCompile(`^req-[0-9a-f]{32}$`).MatchString(c.RequestID) {
		return c, nil
	}
	if c.Command == "snapshot" && safeName.MatchString(c.Name) || c.Command == "close" && c.Name == "" {
		return c, nil
	}
	return c, bad
}

func processIdentity() (map[string]any, error) {
	raw, err := os.ReadFile("/proc/self/stat")
	if err != nil {
		return nil, errors.New("Linux owned process identity unavailable")
	}
	close := strings.LastIndexByte(string(raw), ')')
	if close < 0 {
		return nil, errors.New("Linux process stat malformed")
	}
	fields := strings.Fields(string(raw[close+1:]))
	if len(fields) < 20 {
		return nil, errors.New("Linux process start identity missing")
	}
	ticks, err := strconv.ParseUint(fields[19], 10, 64)
	if err != nil || ticks == 0 {
		return nil, errors.New("Linux process start identity malformed")
	}
	boot, err := os.ReadFile("/proc/sys/kernel/random/boot_id")
	if err != nil {
		return nil, errors.New("Linux boot identity unavailable")
	}
	return map[string]any{"pid": os.Getpid(), "start_ticks": ticks, "boot_id": strings.TrimSpace(string(boot))}, nil
}

type ownedDirectory struct {
	path     string
	identity os.FileInfo
	handle   *os.File
}

func newOwnedDirectory(path string) (*ownedDirectory, error) {
	parent, err := filepath.EvalSymlinks(filepath.Dir(path))
	if err != nil || parent != filepath.Dir(path) {
		return nil, errors.New("owned output parent must already exist without symlink aliases")
	}
	if err = os.Mkdir(path, 0700); err != nil {
		return nil, err
	}
	identity, err := os.Lstat(path)
	if err != nil {
		return nil, err
	}
	handle, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	return &ownedDirectory{path: path, identity: identity, handle: handle}, nil
}

func (d *ownedDirectory) close() { _ = d.handle.Close() }

func (d *ownedDirectory) writeJSON(name string, value any) error {
	raw, err := encodeJSON(value)
	if err != nil {
		return err
	}
	return d.write(name, raw)
}

func (d *ownedDirectory) write(name string, raw []byte) error {
	if name == "" || filepath.Base(name) != name || len(raw) > exportLimit {
		return errors.New("bounded owned export rejected")
	}
	now, err := os.Lstat(d.path)
	if err != nil || !now.IsDir() || now.Mode()&os.ModeSymlink != 0 || !os.SameFile(d.identity, now) {
		return errors.New("owned output directory identity changed")
	}
	temporary, err := os.CreateTemp(d.path, ".peer-export-")
	if err != nil {
		return err
	}
	defer os.Remove(temporary.Name()) // Only this call's exact new temporary file.
	if err = temporary.Chmod(0600); err != nil {
		_ = temporary.Close()
		return err
	}
	_, writeErr := temporary.Write(raw)
	err = errors.Join(writeErr, temporary.Sync(), temporary.Close())
	if err != nil {
		return err
	}
	// Same-directory hard-link publication is atomic and refuses existing names.
	if err = os.Link(temporary.Name(), filepath.Join(d.path, name)); err != nil {
		return err
	}
	return d.handle.Sync()
}

func encodeJSON(value any) ([]byte, error) {
	raw, err := json.MarshalIndent(value, "", "  ")
	if err != nil {
		return nil, err
	}
	raw = append(raw, '\n')
	if len(raw) > exportLimit {
		return nil, errors.New("owned export exceeds64MiB; retain original peer state")
	}
	return raw, nil
}

func sum(raw []byte) string { return fmt.Sprintf("%x", sha256.Sum256(raw)) }
