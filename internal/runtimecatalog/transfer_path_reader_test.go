package runtimecatalog

import (
	"context"
	"encoding/json"
	"strings"
	"testing"
)

func TestTransferPathReaderRejectsForeignSourceOwnerAndReadRace(t *testing.T) {
	for _, mode := range []string{"valid", "source", "owner", "race", "oversize", "unknown"} {
		t.Run(mode, func(t *testing.T) {
			r, owner, header, _, _ := readerFixture(t)
			capture, err := r.ReadRuntimeRouteCatalog(context.Background())
			if err != nil {
				t.Fatal(err)
			}
			wire := map[string]any{"owner": json.RawMessage(*owner), "source": map[string]any{"native_epoch": capture.Publication.NativeEpoch, "rule_revision": capture.Publication.RuleRevision, "proxy_revision": capture.Publication.ProxyRevision}, "retirements": []any{}}
			if mode == "unknown" {
				wire["verified"] = true
			}
			data, _ := json.Marshal(wire)
			r.port.TransferPathRetirements = func() (string, error) {
				text := string(data)
				switch mode {
				case "source":
					text = strings.Replace(text, `"native_epoch":2`, `"native_epoch":3`, 1)
				case "owner":
					text = strings.Replace(text, strings.Repeat("a", 32), strings.Repeat("b", 32), 1)
				case "race":
					*header = strings.Replace(*header, `"native_epoch":2`, `"native_epoch":3`, 1)
				case "oversize":
					text = strings.Repeat(" ", 2*1024*1024+1)
				}
				return text, nil
			}
			_, err = r.ReadRuntimeTransferPathRetirements(context.Background(), capture.Publication)
			if mode == "valid" && err != nil || mode != "valid" && err == nil {
				t.Fatal("read authority outcome", err)
			}
		})
	}
}
