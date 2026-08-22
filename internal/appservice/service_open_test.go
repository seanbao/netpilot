package appservice

import (
	"context"
	"path/filepath"
	"testing"

	"github.com/seanbao/netpilot/internal/model"
)

func TestOpenIndependentServiceRetainsProfileAndNeverReplacesDefault(t *testing.T) {
	before := DefaultService()
	dir := t.TempDir()
	svc, err := Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	profile, err := svc.SaveProfile(context.Background(), model.ImportProfileRequest{SourceName: "independent-open.yaml", Content: "mixed-port: 7890\nrules:\n  - MATCH,DIRECT\n"})
	if err != nil {
		t.Fatal(err)
	}
	version := svc.stateStore().versionLocked()
	if svc == before || DefaultService() != before {
		t.Fatal("independent Open replaced global service")
	}
	if err := svc.Close(); err != nil {
		t.Fatal(err)
	}
	reopened, err := Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer reopened.Close()
	stored, ok := reopened.stateStore().state.Profiles[profile.ID]
	if !ok || stored.Profile == nil || stored.Profile.ContentSHA256 != profile.ContentSHA256 || reopened.stateStore().versionLocked().Lineage != version.Lineage || DefaultService() != before ||
		len(reopened.stateStore().enhancementGrantCommitted) != 0 {
		t.Fatal("reopen lost data or reconstructed private/global authority")
	}
}

func TestOpenRejectsAmbiguousDirectoryBeforeMutation(t *testing.T) {
	for _, dir := range []string{"", "relative", " " + t.TempDir(), filepath.Join(t.TempDir(), "unused") + "/../target", t.TempDir() + "\ncontrol", string([]byte{0xff})} {
		if svc, err := Open(dir); err == nil || svc != nil {
			t.Fatal("invalid path acquired a service", dir, err)
		}
	}
}
