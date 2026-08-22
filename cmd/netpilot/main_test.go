package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func TestImportCommandReturnsNormalizedJSON(t *testing.T) {
	stdout, err := executeForTest("import", fixturePath(t), "--pretty=false")
	if err != nil {
		t.Fatalf("import command: %v", err)
	}
	var profile struct {
		Engine string `json:"engine"`
		Nodes  []struct {
			DisplayName string `json:"display_name"`
		} `json:"nodes"`
	}
	if err := json.Unmarshal([]byte(stdout), &profile); err != nil {
		t.Fatalf("import output is not JSON: %v\n%s", err, stdout)
	}
	if profile.Engine != "mihomo" || len(profile.Nodes) != 2 {
		t.Fatalf("imported profile = %#v", profile)
	}
	if strings.Contains(stdout, "fake-password") || strings.Contains(stdout, "00000000-0000-4000-8000-000000000000") {
		t.Fatalf("normalized import leaked source secrets: %s", stdout)
	}
}

func TestProfileCommandsRejectWrongSourceWithoutReplacingOutput(t *testing.T) {
	dir := t.TempDir()
	input, output := filepath.Join(dir, "download.yaml"), filepath.Join(dir, "compiled.yaml")
	const previous = "previous compiled configuration"
	if err := os.WriteFile(output, []byte(previous), 0o600); err != nil {
		t.Fatal(err)
	}
	for _, document := range []struct{ body, diagnostic string }{
		{`{"format":"netpilot-profile-backup","source_name":"private","content":"private"}`, "Restore backup"},
		{`{"error":{"code":401,"detail":"private-token"},"request_id":"private"}`, "API response"},
		{`{"status":403,"type":"about:blank","title":"Forbidden","instance":"private"}`, "API response"},
	} {
		if err := os.WriteFile(input, []byte(document.body), 0o600); err != nil {
			t.Fatal(err)
		}
		for _, args := range [][]string{{"import", input}, {"compile", input, "--out", output}} {
			stdout, err := executeForTest(args...)
			if err == nil || !strings.Contains(err.Error(), document.diagnostic) || strings.Contains(err.Error(), "private") || stdout != "" {
				t.Fatalf("wrong source diagnostic for %s: %v, stdout %q", args[0], err, stdout)
			}
		}
		if content, err := os.ReadFile(output); err != nil || string(content) != previous {
			t.Fatal("failed compile replaced previous output")
		}
	}
}

func TestCompileCommandRequiresExplicitSensitiveOutputChoice(t *testing.T) {
	stdout, err := executeForTest("compile", fixturePath(t), "--target=mihomo")
	if err == nil || !strings.Contains(err.Error(), "may contain node secrets") {
		t.Fatalf("compile error = %v, want sensitive-output guard", err)
	}
	if stdout != "" {
		t.Fatalf("compile wrote guarded config to stdout: %q", stdout)
	}
}

func TestCompileCommandWritesPrivateFileAndSafeSummary(t *testing.T) {
	outputPath := filepath.Join(t.TempDir(), "compiled.yaml")
	hostCapabilityPath := hostExecutionCapabilityFixture(t)
	if err := os.WriteFile(outputPath, []byte("old secret"), 0o644); err != nil {
		t.Fatalf("seed existing output: %v", err)
	}
	stdout, err := executeForTest(
		"compile",
		fixturePath(t),
		"--target=mihomo",
		"--host-execution-capability="+hostCapabilityPath,
		"--out="+outputPath,
	)
	if err != nil {
		t.Fatalf("compile command: %v", err)
	}
	compiled, err := os.ReadFile(outputPath)
	if err != nil {
		t.Fatalf("read compiled output: %v", err)
	}
	if !bytes.Contains(compiled, []byte("fake-password")) {
		t.Fatal("compiled execution config unexpectedly removed required secret")
	}
	if strings.Contains(stdout, "fake-password") {
		t.Fatalf("compile summary leaked config secret: %s", stdout)
	}
	var summary struct {
		Target string `json:"target"`
		Output string `json:"output"`
		Hash   string `json:"config_hash"`
	}
	if err := json.Unmarshal([]byte(stdout), &summary); err != nil {
		t.Fatalf("compile summary is not JSON: %v\n%s", err, stdout)
	}
	if summary.Target != "mihomo" || summary.Output != outputPath || summary.Hash == "" {
		t.Fatalf("compile summary = %#v", summary)
	}
	if runtime.GOOS != "windows" {
		info, err := os.Stat(outputPath)
		if err != nil {
			t.Fatalf("stat compiled output: %v", err)
		}
		if got := info.Mode().Perm(); got != 0o600 {
			t.Fatalf("compiled output mode = %#o, want 0600", got)
		}
	}
}

func TestCompileCommandRejectsUnsupportedTarget(t *testing.T) {
	_, err := executeForTest(
		"compile",
		fixturePath(t),
		"--target=unsupported-engine",
		"--allow-sensitive-stdout",
	)
	if err == nil || !strings.Contains(err.Error(), "unsupported target") {
		t.Fatalf("compile error = %v, want unsupported target rejection", err)
	}
}

func TestCompileCommandAllowsExplicitSensitiveStdout(t *testing.T) {
	stdout, err := executeForTest(
		"compile",
		fixturePath(t),
		"--target=mihomo",
		"--allow-sensitive-stdout",
	)
	if err != nil {
		t.Fatalf("compile command: %v", err)
	}
	if !strings.Contains(stdout, "fake-password") || !strings.Contains(stdout, "proxies:") {
		t.Fatalf("explicit compiled stdout is incomplete: %s", stdout)
	}
}

func TestRedactCommandUsesInjectedWriterAndRedactsStructuredText(t *testing.T) {
	stdout, err := executeForTest("redact", `{"password":"two words","endpoint":"vless://secret@example.com"}`)
	if err != nil {
		t.Fatalf("redact command: %v", err)
	}
	if strings.Contains(stdout, "two words") || strings.Contains(stdout, "vless://secret") {
		t.Fatalf("redact command leaked secret: %s", stdout)
	}
	if !strings.Contains(stdout, `"password":"\u003credacted\u003e"`) {
		t.Fatalf("redact output missing structured replacement: %s", stdout)
	}
}

func TestCommandValidationAndWriterErrorsAreReturned(t *testing.T) {
	if _, err := executeForTest("import"); err == nil {
		t.Fatal("import without path error = nil")
	}
	if _, err := executeForTest("compile", fixturePath(t), "--target=unknown", "--allow-sensitive-stdout"); err == nil || !strings.Contains(err.Error(), "unsupported target") {
		t.Fatalf("unsupported target error = %v", err)
	}

	command := redactCommand()
	command.SetOut(errorWriter{})
	command.SetArgs([]string{"password=secret"})
	if err := command.Execute(); err == nil || !strings.Contains(err.Error(), "injected writer failure") {
		t.Fatalf("writer error = %v", err)
	}

	if err := writeJSON(errorWriter{}, map[string]string{"status": "ok"}, false); err == nil {
		t.Fatal("writeJSON writer error = nil")
	}
}

func executeForTest(args ...string) (string, error) {
	var stdout bytes.Buffer
	command := rootCommand()
	command.SetOut(&stdout)
	command.SetErr(&bytes.Buffer{})
	command.SetArgs(args)
	err := command.Execute()
	return stdout.String(), err
}

func fixturePath(t *testing.T) string {
	t.Helper()
	path := filepath.Join("..", "..", "fixtures", "mihomo", "basic.yaml")
	if _, err := os.Stat(path); err != nil {
		t.Fatalf("stat fixture: %v", err)
	}
	return path
}

func hostExecutionCapabilityFixture(t *testing.T) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "host-execution-capability.json")
	payload := []byte(`{
  "capability_id": "netpilot.cli.test",
  "revision": 1,
  "platform": "linux",
  "ingress_mode": "tun",
  "tun": {
    "addresses": ["10.44.0.1/30"],
    "mtu": 1500,
    "dns_capture_mode": "hijack",
    "dns_addresses": ["10.44.0.2"],
    "auto_route": true,
    "strict_route": true,
    "stack": "system"
  },
  "route_auto_detect_interface": true,
  "rule_set_policy": "engine-managed-remote",
  "owner_rule_resolution": "unavailable"
}`)
	if err := os.WriteFile(path, payload, 0o600); err != nil {
		t.Fatalf("write Host capability fixture: %v", err)
	}
	return path
}

type errorWriter struct{}

func (errorWriter) Write([]byte) (int, error) {
	return 0, errors.New("injected writer failure")
}
