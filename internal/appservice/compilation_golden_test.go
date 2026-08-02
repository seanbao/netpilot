package appservice

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"github.com/seanbao/netpilot/internal/model"
	"gopkg.in/yaml.v3"
)

func TestRealisticProfileCrossEngineGolden(t *testing.T) {
	t.Parallel()

	manifestPath := "../../fixtures/netpilot/compiler-golden.json"
	manifestContent, err := os.ReadFile(manifestPath)
	if err != nil {
		t.Fatalf("read compiler golden manifest: %v", err)
	}
	var manifest struct {
		SchemaVersion int    `json:"schema_version"`
		Source        string `json:"source"`
		ProfileID     string `json:"profile_id"`
		Targets       map[string]struct {
			Format       string `json:"format"`
			OutputSHA256 string `json:"output_sha256"`
			WarningCount int    `json:"warning_count"`
		} `json:"targets"`
	}
	if err := json.Unmarshal(manifestContent, &manifest); err != nil {
		t.Fatalf("decode compiler golden manifest: %v", err)
	}
	if manifest.SchemaVersion != 1 || manifest.Source == "" || manifest.ProfileID == "" || len(manifest.Targets) != 1 {
		t.Fatalf("invalid compiler golden manifest: %#v", manifest)
	}
	content, err := os.ReadFile(filepath.Join(filepath.Dir(manifestPath), manifest.Source))
	if err != nil {
		t.Fatalf("read realistic fixture: %v", err)
	}

	validators := map[string]func(*testing.T, string){
		"mihomo": func(t *testing.T, output string) {
			t.Helper()
			var config map[string]any
			if err := yaml.Unmarshal([]byte(output), &config); err != nil {
				t.Fatalf("parse generated mihomo YAML: %v", err)
			}
		},
	}

	for target, golden := range manifest.Targets {
		target, golden := target, golden
		if len(golden.OutputSHA256) != sha256.Size*2 {
			t.Fatalf("golden target %q has invalid SHA-256 %q", target, golden.OutputSHA256)
		}
		t.Run(target, func(t *testing.T) {
			t.Parallel()
			validate, ok := validators[target]
			if !ok {
				t.Fatalf("golden target %q has no syntax validator", target)
			}
			var hostExecutionCapability *model.TunnelArtifactHostExecutionCapability
			if target == "mihomo" {
				hostExecutionCapability = testTunnelArtifactHostExecutionCapability()
			}

			var baseline string
			for iteration := 0; iteration < 10; iteration++ {
				result, err := New().CompileProfile(context.Background(), model.CompileProfileRequest{
					SourceName:                   "realistic.yaml",
					Content:                      string(content),
					Target:                       target,
					RuntimeEvaluationUnixSeconds: testRuntimeEvaluationUnixSeconds,
					HostExecutionCapability:      hostExecutionCapability,
				})
				if err != nil {
					t.Fatalf("compile iteration %d: %v", iteration, err)
				}
				if result.ProfileID != manifest.ProfileID {
					t.Fatalf("profile ID = %q, want stable fixture ID", result.ProfileID)
				}
				if result.Target != target || result.ConfigFormat != golden.Format {
					t.Fatalf("metadata = target %q format %q, want %q/%q", result.Target, result.ConfigFormat, target, golden.Format)
				}
				if result.ConfigHash != golden.OutputSHA256[:16] {
					t.Fatalf("config hash = %q, want %q", result.ConfigHash, golden.OutputSHA256[:16])
				}
				if len(result.Warnings) != golden.WarningCount {
					t.Fatalf("warning count = %d, want %d: %#v", len(result.Warnings), golden.WarningCount, result.Warnings)
				}
				digest := sha256.Sum256([]byte(result.ConfigYAML))
				if got := hex.EncodeToString(digest[:]); got != golden.OutputSHA256 {
					t.Fatalf("output SHA-256 = %q, want %q", got, golden.OutputSHA256)
				}
				if iteration == 0 {
					baseline = result.ConfigYAML
					validate(t, baseline)
					continue
				}
				if result.ConfigYAML != baseline {
					t.Fatalf("compiled output changed at iteration %d", iteration)
				}
			}
		})
	}
}
