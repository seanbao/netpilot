package http

import (
	"context"
	"errors"
	URL "net/url"
	"strings"
	"testing"
)

func TestRedactHTTPErrorRemovesSecretsAndPreservesNetworkClassification(t *testing.T) {
	original := &URL.Error{
		Op:  "Get",
		URL: "https://alice:secret@rules.example:8443/catalog/cn.mrs?token=private#signed",
		Err: context.DeadlineExceeded,
	}

	sanitized := redactHTTPError(original)
	if got, want := sanitized.Error(),
		`Get "https://rules.example:8443/catalog/cn.mrs": context deadline exceeded`; got != want {
		t.Fatalf("sanitized error = %q, want %q", got, want)
	}
	for _, secret := range []string{"alice", "secret", "token", "private", "signed"} {
		if strings.Contains(sanitized.Error(), secret) {
			t.Fatalf("sanitized error leaked %q: %q", secret, sanitized)
		}
	}
	if !errors.Is(sanitized, context.DeadlineExceeded) {
		t.Fatalf("sanitized error lost context deadline classification: %v", sanitized)
	}
	if original.URL !=
		"https://alice:secret@rules.example:8443/catalog/cn.mrs?token=private#signed" {
		t.Fatalf("redaction mutated original error URL: %q", original.URL)
	}
}

func TestRedactHTTPErrorPreservesOrdinaryErrors(t *testing.T) {
	ordinary := errors.New("provider payload is invalid")
	if got := redactHTTPError(ordinary); got != ordinary {
		t.Fatalf("ordinary error identity changed: %v", got)
	}
}
