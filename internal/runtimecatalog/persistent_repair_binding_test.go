package runtimecatalog

import (
	"context"
	"encoding/json"
	"errors"
	"github.com/seanbao/netpilot/internal/rulerepair"
	"strings"
	"testing"
)

func TestPersistentBindingReaderUsesSameCaptureAndValidatesAfterRead(t *testing.T) {
	for _, kind := range []string{"current", "owner-during-read", "rules-during-read", "port-failure", "missing-port", "cancelled", "foreign-capture"} {
		t.Run(kind, func(t *testing.T) {
			r, owner, header, _, begins := readerFixture(t)
			ctx := context.Background()
			capture, err := r.ReadRuntimeRouteCatalog(ctx)
			if err != nil {
				t.Fatal(err)
			}
			calls := 0
			expected := "sha256:" + strings.Repeat("1", 64)
			r.port.PersistentRepairBinding = func(id, profile, revision string) (string, error) {
				calls++
				if id != capture.CaptureID || profile != "profile-fixture" || revision != "revision-fixture" {
					t.Fatal("source request was rebound")
				}
				switch kind {
				case "owner-during-read":
					*owner = strings.Replace(*owner, strings.Repeat("a", 32), strings.Repeat("b", 32), 1)
				case "rules-during-read":
					*header = strings.Replace(*header, `"native_epoch":2`, `"native_epoch":4`, 1)
				case "port-failure":
					return "", errors.New("source inspection failed")
				}
				return expected, nil
			}
			id := capture.CaptureID
			switch kind {
			case "missing-port":
				r.port.PersistentRepairBinding = nil
			case "cancelled":
				var cancel context.CancelFunc
				ctx, cancel = context.WithCancel(ctx)
				cancel()
			case "foreign-capture":
				id = strings.Repeat("e", 32)
			}
			got, err := r.ReadRuntimePersistentRepairBinding(ctx, id, capture.Publication, "profile-fixture", "revision-fixture")
			if kind == "current" {
				if err != nil || got != expected || calls != 1 {
					t.Fatalf("read: %s %v", got, err)
				}
			} else if err == nil {
				t.Fatal("stale or unavailable source accepted")
			}
			if *begins != 1 {
				t.Fatal("binding inspection silently acquired a new capture")
			}
			if (kind == "missing-port" || kind == "cancelled" || kind == "foreign-capture") && calls != 0 {
				t.Fatal("invalid request reached native inspection")
			}
		})
	}
}

func TestPersistentInspectionReaderChecksActualSourceAndCurrentCapture(t *testing.T) {
	for _, kind := range []string{"current", "owner-during-read", "rules-during-read", "wrong-profile", "wrong-config", "wrong-artifact", "unknown-field", "duplicate-field", "missing-port"} {
		t.Run(kind, func(t *testing.T) {
			r, owner, header, _, begins := readerFixture(t)
			capture, err := r.ReadRuntimeRouteCatalog(context.Background())
			if err != nil {
				t.Fatal(err)
			}
			expected, err := rulerepair.FreezeSnapshot(rulerepair.SnapshotInput{ProfileID: "profile-fixture", ConfigurationRevision: "sha256:" + strings.Repeat("1", 64), ArtifactSHA256: capture.Publication.ArtifactSHA256, CapturedRulesRevision: "sha256:" + strings.Repeat("2", 64), Rules: []rulerepair.Rule{{Fingerprint: "sha256:" + strings.Repeat("3", 64), Source: "actual fixture", Path: "DIRECT", Disposition: "route", Predicate: rulerepair.Predicate{Kind: "match"}}}})
			if err != nil {
				t.Fatal(err)
			}
			r.port.PersistentRepairInspection = func(id, profile, revision string) (string, error) {
				if id != capture.CaptureID || profile != expected.Input().ProfileID || revision != expected.Input().ConfigurationRevision {
					t.Fatal("request rebound")
				}
				input := expected.Input()
				switch kind {
				case "owner-during-read":
					*owner = strings.Replace(*owner, strings.Repeat("a", 32), strings.Repeat("b", 32), 1)
				case "rules-during-read":
					*header = strings.Replace(*header, `"native_epoch":2`, `"native_epoch":4`, 1)
				case "wrong-profile":
					input.ProfileID = "foreign"
				case "wrong-config":
					input.ConfigurationRevision = "sha256:" + strings.Repeat("4", 64)
				case "wrong-artifact":
					input.ArtifactSHA256 = "sha256:" + strings.Repeat("4", 64)
				}
				raw, _ := json.Marshal(input)
				if kind == "unknown-field" {
					return `{"untrusted":true,` + string(raw[1:]), nil
				}
				if kind == "duplicate-field" {
					return `{"profile_id":"profile-fixture",` + string(raw[1:]), nil
				}
				return string(raw), nil
			}
			if kind == "missing-port" {
				r.port.PersistentRepairInspection = nil
			}
			got, err := r.ReadRuntimePersistentRepairInspection(context.Background(), capture.CaptureID, capture.Publication, expected.Input().ProfileID, expected.Input().ConfigurationRevision)
			if kind == "current" {
				if err != nil || got.Identity() != expected.Identity() {
					t.Fatal("actual source lost", err)
				}
			} else if err == nil {
				t.Fatal("unbound source accepted")
			}
			if *begins != 1 {
				t.Fatal("inspection silently reacquired authority")
			}
		})
	}
}
