package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"testing"
	"time"

	"github.com/seanbao/netpilot/internal/acceptance/targetlab"
)

func TestCloseCommandTerminatesReaderWithPipeWriterStillOpen(t *testing.T) {
	reader, writer, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	defer reader.Close()
	defer writer.Close()
	commands := make(chan inputCommand, 1)
	done := make(chan struct{})
	go readCommands(context.Background(), reader, commands, done)
	if _, err := io.WriteString(writer, "{\"command\":\"close\",\"request_id\":\"pipe-close\"}\n"); err != nil {
		t.Fatal(err)
	}
	// Neither EOF, cancellation nor input.Close assists the reader. It must
	// terminate itself after publishing close, even before the consumer runs.
	select {
	case <-done:
	case <-time.After(time.Second):
		t.Fatal("valid close left reader waiting for another pipe line")
	}
	input, ok := <-commands
	if !ok || input.err != nil || input.command.Command != "close" || input.command.RequestID != "pipe-close" {
		t.Fatal("exact close command was lost or rewritten", input, ok)
	}
	if _, ok := <-commands; ok {
		t.Fatal("reader published input after terminal close")
	}
}

func TestInvalidCloseDoesNotTerminateReaderBeforeValidClose(t *testing.T) {
	reader, writer, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	defer reader.Close()
	defer writer.Close()
	commands := make(chan inputCommand, 1)
	done := make(chan struct{})
	go readCommands(context.Background(), reader, commands, done)
	if _, err := io.WriteString(writer, "{\"command\":\"close\",\"name\":\"invalid\"}\n"); err != nil {
		t.Fatal(err)
	}
	select {
	case input, ok := <-commands:
		if !ok || input.err == nil {
			t.Fatal("invalid close was accepted or silently terminated the reader")
		}
	case <-time.After(time.Second):
		t.Fatal("invalid close was not reported")
	}
	if _, err := io.WriteString(writer, "{\"command\":\"close\",\"request_id\":\"valid-after-rejection\"}\n"); err != nil {
		t.Fatal(err)
	}
	select {
	case <-done:
	case <-time.After(time.Second):
		t.Fatal("reader did not accept terminal close after rejecting invalid input")
	}
	input, ok := <-commands
	if !ok || input.err != nil || input.command.RequestID != "valid-after-rejection" {
		t.Fatal("valid close following rejected input was lost", input, ok)
	}
}

func TestPeerReaderSubprocessExitsWithOpenStdinPipe(t *testing.T) {
	if os.Getenv("NETPILOT_PEER_READER_TEST_CHILD") == "1" {
		commands := make(chan inputCommand, 1)
		done := make(chan struct{})
		go readCommands(context.Background(), os.Stdin, commands, done)
		input, ok := <-commands
		if !ok || input.err != nil || input.command.Command != "close" {
			t.Fatal("child did not receive exact terminal close", input, ok)
		}
		<-done
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	child := exec.CommandContext(ctx, os.Args[0], "-test.run=^TestPeerReaderSubprocessExitsWithOpenStdinPipe$")
	child.Env = append(os.Environ(), "NETPILOT_PEER_READER_TEST_CHILD=1")
	stdin, err := child.StdinPipe()
	if err != nil {
		t.Fatal(err)
	}
	defer stdin.Close()
	var output bytes.Buffer
	child.Stdout, child.Stderr = &output, &output
	if err := child.Start(); err != nil {
		t.Fatal(err)
	}
	if _, err := io.WriteString(stdin, "{\"command\":\"close\",\"request_id\":\"subprocess-close\"}\n"); err != nil {
		_ = child.Process.Kill()
		_ = child.Wait()
		t.Fatal(err)
	}
	// The parent keeps stdin open until Wait completes. Exit therefore proves
	// terminal-command handling rather than EOF or a successful Close interrupt.
	if err := child.Wait(); err != nil {
		t.Fatalf("open-pipe reader child failed: %v; %s", err, output.String())
	}
}

func TestBoundedStdinCommandsRejectTraversalDuplicatesAndHiddenFields(t *testing.T) {
	for _, raw := range []string{`{"command":"snapshot","name":"health-0123456789abcdef"}`, `{"command":"close","request_id":"exact-close-1"}`} {
		if _, err := parseCommand([]byte(raw)); err != nil {
			t.Fatal("valid bounded command rejected", err)
		}
	}
	for _, raw := range []string{`{"command":"snapshot","name":"../peer"}`, `{"command":"snapshot","name":""}`, `{"command":"close","name":"x"}`,
		`{"command":"close","command":"snapshot","name":"x"}`, `{"command":"snapshot","name":"x","native":"replacement"}`,
		`{"command":"close"}{}`, `{"command":null}`, `{"command":"close","name":null}`, `{"command":"close","request_id":"x\ny"}`} {
		if _, err := parseCommand([]byte(raw)); err == nil {
			t.Fatal("unsafe or ambiguous command accepted")
		}
	}
}

func TestOwnedExportsAreAtomicPrivateAndNeverOverwriteOldEvidence(t *testing.T) {
	directory, err := newOwnedDirectory(filepath.Join(t.TempDir(), "owned"))
	if err != nil {
		t.Fatal(err)
	}
	defer directory.close()
	if err := directory.write("snapshot-health-one.json", []byte("original\n")); err != nil {
		t.Fatal(err)
	}
	if err := directory.write("snapshot-health-one.json", []byte("replacement\n")); !errors.Is(err, os.ErrExist) {
		t.Fatal("old evidence overwritten or collision not retained", err)
	}
	raw, err := os.ReadFile(filepath.Join(directory.path, "snapshot-health-one.json"))
	info, statErr := os.Stat(filepath.Join(directory.path, "snapshot-health-one.json"))
	if err != nil || statErr != nil || string(raw) != "original\n" || info.Mode().Perm() != 0600 {
		t.Fatal("owned evidence bytes/permissions changed")
	}
	if err := directory.write("../outside.json", []byte("bad")); err == nil {
		t.Fatal("export escaped its owned directory")
	}
}

func TestOfflinePrepareAndExactRestoreDoNotStartListenersOrRegenerateMaterial(t *testing.T) {
	if runtime.GOOS != "linux" {
		t.Skip("peer records Linux process identity")
	}
	out := filepath.Join(t.TempDir(), "prepared")
	args := []string{"-prepare-only", "-pair-id", "0123456789abcdef", "-listen-ip", "127.0.0.1", "-advertise-ip", "93.184.216.34",
		"-business-public-port", "18443", "-business-private-port", "18444", "-business-refusal-port", "18445",
		"-calibration-public-port", "19443", "-calibration-private-port", "19444", "-calibration-refusal-port", "19445",
		"-proxy-port", "13128", "-dns-port", "11053", "-out", out}
	var stdout bytes.Buffer
	if err := run(args, bytes.NewReader(nil), &stdout, io.Discard); err != nil {
		t.Fatal(err)
	}
	var event map[string]any
	if err := json.Unmarshal(stdout.Bytes(), &event); err != nil || event["event"] != "prepared" || event["listeners_started"] != false {
		t.Fatal("offline prepare claimed running endpoints", err)
	}
	manifest, err := os.ReadFile(filepath.Join(out, "manifest.json"))
	if err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"plan.json", "peer.json", "manifest.json"} {
		raw, err := os.ReadFile(filepath.Join(out, name))
		if err != nil || bytes.Contains(raw, []byte("PRIVATE KEY")) {
			t.Fatal("public material contains private key or is missing")
		}
	}
	key, err := os.Stat(filepath.Join(out, "owned-leaf-key.pem"))
	if err != nil || key.Mode().Perm() != 0600 {
		t.Fatal("separate private key is not private")
	}
	o := options{plan: filepath.Join(out, "plan.json"), privateKey: filepath.Join(out, "owned-leaf-key.pem"), expectedManifestSHA: sum(manifest)}
	plan, restored, err := loadPlan(o)
	if err != nil || !bytes.Equal(restored, manifest) || plan.Spec.PairID != "0123456789abcdef" {
		t.Fatal("prepared exact material did not restore", err)
	}
	first := "0"
	if o.expectedManifestSHA[0] == '0' {
		first = "1"
	}
	o.expectedManifestSHA = first + o.expectedManifestSHA[1:]
	if _, _, err := loadPlan(o); err == nil {
		t.Fatal("changed frozen manifest hash accepted")
	}
}

func TestReadOnlyEmptySnapshotContainsArraysAndNoInventedClientOrCalibration(t *testing.T) {
	bundle := snapshot(&targetlab.Lab{}, "0123456789abcdef", "frozen-manifest", "empty")
	if bundle.SourceReceipts == nil || bundle.ProxyReceipts == nil || len(bundle.SourceReceipts) != 0 || len(bundle.ProxyReceipts) != 0 {
		t.Fatal("snapshot invented or omitted receipt arrays")
	}
	if bundle.Resources["close_completed"] != false || bundle.Resources["active_connections"] != 0 {
		t.Fatal("snapshot minted completed lifecycle")
	}
}

func TestPhysicalDNSAnswerTTLCLIRequiresExplicitBoundedChoiceAndNoPreparedOverride(t *testing.T) {
	base := []string{"-pair-id", "0123456789abcdef", "-listen-ip", "127.0.0.1", "-advertise-ip", "93.184.216.34", "-out", filepath.Join(t.TempDir(), "new")}
	for _, chosen := range []string{"1", "60"} {
		o, err := parseOptions(append(append([]string(nil), base...), "-dns-answer-ttl-seconds", chosen), io.Discard)
		if err != nil || o.spec.DNSAnswerTTLSeconds == 0 {
			t.Fatal("valid explicit physical DNS TTL rejected", chosen, err)
		}
	}
	o, err := parseOptions(base, io.Discard)
	if err != nil || o.spec.DNSAnswerTTLSeconds != 0 {
		t.Fatal("omitted legacy TTL became an explicit choice", err)
	}
	for _, invalid := range []string{"0", "-1", "61", "1.5", "unbounded"} {
		if _, err := parseOptions(append(append([]string(nil), base...), "-dns-answer-ttl-seconds", invalid), io.Discard); err == nil {
			t.Fatal("invalid explicit DNS TTL accepted", invalid)
		}
	}
	prepared := []string{"-plan", "/tmp/exact-prepared/plan.json", "-private-key", "/tmp/exact-prepared/owned-leaf-key.pem",
		"-expected-manifest-sha256", "0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef", "-out", filepath.Join(t.TempDir(), "started")}
	if _, err := parseOptions(prepared, io.Discard); err != nil {
		t.Fatal("prepared start without overrides rejected", err)
	}
	for _, override := range []string{"0", "1", "60"} {
		if _, err := parseOptions(append(append([]string(nil), prepared...), "-dns-answer-ttl-seconds", override), io.Discard); err == nil {
			t.Fatal("prepared TTL override accepted, including same-value or omitted-value disguise", override)
		}
	}
}

func TestOfflinePhysicalDNSAnswerTTLIsBoundToPlanManifestAndRestoreHash(t *testing.T) {
	if runtime.GOOS != "linux" {
		t.Skip("peer records Linux process identity")
	}
	out := filepath.Join(t.TempDir(), "prepared")
	args := []string{"-prepare-only", "-pair-id", "0123456789abcdef", "-listen-ip", "127.0.0.1", "-advertise-ip", "93.184.216.34",
		"-business-public-port", "18443", "-business-private-port", "18444", "-business-refusal-port", "18445",
		"-calibration-public-port", "19443", "-calibration-private-port", "19444", "-calibration-refusal-port", "19445",
		"-proxy-port", "13128", "-dns-port", "11053", "-dns-answer-ttl-seconds", "60", "-out", out}
	var stdout bytes.Buffer
	if err := run(args, bytes.NewReader(nil), &stdout, io.Discard); err != nil {
		t.Fatal(err)
	}
	manifestRaw, err := os.ReadFile(filepath.Join(out, "manifest.json"))
	if err != nil {
		t.Fatal(err)
	}
	var manifest targetlab.Manifest
	if err := json.Unmarshal(manifestRaw, &manifest); err != nil || manifest.DNSAnswerTTLSeconds != 60 {
		t.Fatal("explicit physical TTL absent from frozen manifest", err)
	}
	o := options{plan: filepath.Join(out, "plan.json"), privateKey: filepath.Join(out, "owned-leaf-key.pem"), expectedManifestSHA: sum(manifestRaw)}
	plan, restored, err := loadPlan(o)
	if err != nil || plan.Spec.DNSAnswerTTLSeconds != 60 || !bytes.Equal(restored, manifestRaw) {
		t.Fatal("prepared TTL/manifest changed on exact restore", err)
	}
	plan.Spec.DNSAnswerTTLSeconds = 59
	tampered, err := encodeJSON(plan)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(o.plan, tampered, 0600); err != nil {
		t.Fatal(err)
	}
	if _, _, err := loadPlan(o); err == nil {
		t.Fatal("changed DNS TTL accepted against the original frozen manifest hash")
	}
}

func TestPhysicalDownloadCommandsRemainOptInAndExactRequestOnly(t *testing.T) {
	raw := []byte(`{"command":"release-held","request_id":"req-0123456789abcdef0123456789abcdef"}`)
	if _, err := parseCommand(raw); err == nil {
		t.Fatal("default M2 protocol gained held mutation")
	}
	if _, err := parseCommand(raw, true); err != nil {
		t.Fatal("exact original held release declined", err)
	}
	for _, raw := range []string{`{"command":"release-held"}`, `{"command":"release-held","request_id":"replacement"}`, `{"command":"release-held","request_id":"req-0123456789abcdef0123456789abcdef","name":"x"}`} {
		if _, err := parseCommand([]byte(raw), true); err == nil {
			t.Fatal("unbound held control accepted")
		}
	}
	args := []string{"-pair-id", "0123456789abcdef", "-listen-ip", "127.0.0.1", "-advertise-ip", "93.184.216.34", "-out", filepath.Join(t.TempDir(), "new"), "-download-scenario", targetlab.PhysicalDownloadProxySlowDirectFast}
	o, err := parseOptions(args, io.Discard)
	if err != nil || o.spec.DownloadScenario != targetlab.PhysicalDownloadProxySlowDirectFast {
		t.Fatal("selected scene missing", err)
	}
	args[len(args)-1] = "unknown"
	if _, err := parseOptions(args, io.Discard); err == nil {
		t.Fatal("unknown scene accepted")
	}
	prepared := []string{"-plan", "/tmp/exact/plan.json", "-private-key", "/tmp/exact/owned-leaf-key.pem", "-expected-manifest-sha256", "0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef", "-out", filepath.Join(t.TempDir(), "started"), "-download-scenario", targetlab.PhysicalDownloadProxySlowDirectFast}
	if _, err := parseOptions(prepared, io.Discard); err == nil {
		t.Fatal("prepared scene override accepted")
	}
}

func TestPhysicalDownloadClosedSceneCLIChoices(t *testing.T) {
	for _, scene := range []string{targetlab.PhysicalDownloadProxySlowDirectFast, targetlab.PhysicalDownloadDirectSlowProxyFast, targetlab.PhysicalDownloadOriginLimited, targetlab.PhysicalDownloadEarlyProgressBudget} {
		args := []string{"-pair-id", "0123456789abcdef", "-listen-ip", "127.0.0.1", "-advertise-ip", "93.184.216.34", "-out", filepath.Join(t.TempDir(), "new"), "-download-scenario", scene}
		parsed, err := parseOptions(args, io.Discard)
		if err != nil || parsed.spec.DownloadScenario != scene {
			t.Fatal("closed CLI scene rejected", scene, err)
		}
		for _, bad := range []string{"", "unknown", scene + "_suffix", scene + "=1"} {
			args[len(args)-1] = bad
			if _, err := parseOptions(args, io.Discard); err == nil {
				t.Fatal("arbitrary or empty explicit scene accepted", bad)
			}
		}
	}
}
