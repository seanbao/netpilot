package log

import (
	"strings"
	"testing"
)

func TestNewLogRedactsHTTPURLSecretsAndPreservesDiagnosticRoute(t *testing.T) {
	event := newLog(
		ERROR,
		`provider failed: %s`,
		"https://alice:secret@rules.example:8443/catalog/cn.mrs?token=private#signed",
	)

	if got, want := event.Payload,
		"provider failed: https://rules.example:8443/catalog/cn.mrs"; got != want {
		t.Fatalf("log payload = %q, want %q", got, want)
	}
	for _, secret := range []string{"alice", "secret", "token", "private", "signed"} {
		if strings.Contains(event.Payload, secret) {
			t.Fatalf("log payload leaked %q: %q", secret, event.Payload)
		}
	}
}

func TestNewLogPreservesOrdinaryText(t *testing.T) {
	const message = "provider payload is invalid: context deadline exceeded"
	if got := newLog(ERROR, "%s", message).Payload; got != message {
		t.Fatalf("ordinary log payload = %q, want %q", got, message)
	}
}
