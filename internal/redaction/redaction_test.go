package redaction

import (
	"encoding/json"
	"strings"
	"testing"
)

func TestStringRedactsTextFormatsAndProxyURIs(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name  string
		input string
		want  string
	}{
		{name: "empty", input: "", want: ""},
		{name: "yaml", input: "password: hunter2", want: "password: <redacted>"},
		{name: "assignment", input: "token = abc123 next", want: "token = <redacted> next"},
		{name: "quoted value", input: `secret='two words'`, want: `secret="<redacted>"`},
		{name: "mixed case", input: "AlterID: 64", want: "AlterID: <redacted>"},
		{name: "proxy URI", input: "connect vless://uuid@example.com:443/path now", want: "connect <redacted-uri> now"},
		{name: "ordinary text", input: "connection closed", want: "connection closed"},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()
			if got := String(test.input); got != test.want {
				t.Fatalf("String(%q) = %q, want %q", test.input, got, test.want)
			}
		})
	}
}

func TestStringRedactsStructuredJSONWithoutLeakingNestedValues(t *testing.T) {
	t.Parallel()

	input := `{
  "name": "safe",
  "password": "two words",
  "nested": {"api_token": "abc123", "count": 7},
  "items": [{"url": "https://user:pass@example.com/path"}],
  "endpoint": "trojan://secret@example.com:443"
}`
	redacted := String(input)
	for _, secret := range []string{"two words", "abc123", "user:pass", "trojan://secret"} {
		if strings.Contains(redacted, secret) {
			t.Fatalf("redacted JSON leaked %q: %s", secret, redacted)
		}
	}
	var decoded map[string]any
	if err := json.Unmarshal([]byte(redacted), &decoded); err != nil {
		t.Fatalf("redacted output is not valid JSON: %v\n%s", err, redacted)
	}
	if decoded["password"] != "<redacted>" {
		t.Fatalf("password = %#v, want redacted", decoded["password"])
	}
	nested := decoded["nested"].(map[string]any)
	if nested["api_token"] != "<redacted>" || nested["count"] != float64(7) {
		t.Fatalf("nested JSON changed unexpectedly: %#v", nested)
	}
	if decoded["endpoint"] != "<redacted-uri>" {
		t.Fatalf("endpoint = %#v, want redacted URI", decoded["endpoint"])
	}
}

func TestMapAndValueAreRecursiveAndDoNotMutateInput(t *testing.T) {
	t.Parallel()

	input := map[string]any{
		"name":     "safe",
		"password": "hunter2",
		"nested": map[string]any{
			"url":  "https://secret.example",
			"note": "token=abc123",
		},
		"list": []any{"vless://secret@example.com", map[string]any{"uuid": "node-id"}},
	}
	output := Map(input)

	if output["password"] != "<redacted>" || input["password"] != "hunter2" {
		t.Fatalf("top-level redaction mutated input: input=%#v output=%#v", input, output)
	}
	nestedOutput := output["nested"].(map[string]any)
	nestedInput := input["nested"].(map[string]any)
	if nestedOutput["url"] != "<redacted>" || nestedOutput["note"] != "token=<redacted>" {
		t.Fatalf("nested output = %#v", nestedOutput)
	}
	if nestedInput["url"] != "https://secret.example" {
		t.Fatalf("nested input mutated: %#v", nestedInput)
	}
	list := output["list"].([]any)
	if list[0] != "<redacted-uri>" || list[1].(map[string]any)["uuid"] != "<redacted>" {
		t.Fatalf("list output = %#v", list)
	}
}

func TestDisplayValueHandlesNilWhitespaceAndSensitiveText(t *testing.T) {
	t.Parallel()

	if got := DisplayValue(nil); got != "" {
		t.Fatalf("DisplayValue(nil) = %q", got)
	}
	if got := DisplayValue("  \n"); got != "" {
		t.Fatalf("DisplayValue(whitespace) = %q", got)
	}
	if got := DisplayValue("password=secret"); got != "password=<redacted>" {
		t.Fatalf("DisplayValue(secret) = %q", got)
	}
	if got := DisplayValue(42); got != "42" {
		t.Fatalf("DisplayValue(42) = %q", got)
	}
}

func TestStringCanonicalizesMalformedJSONAfterSensitiveReplacement(t *testing.T) {
	t.Parallel()

	input := "{\"token\":\"\x00\"}"
	first := String(input)
	if first != `{"token":"\u003credacted\u003e"}` {
		t.Fatalf("first redaction = %q", first)
	}
	if second := String(first); second != first {
		t.Fatalf("redaction is not idempotent: first=%q second=%q", first, second)
	}
}

func FuzzString(f *testing.F) {
	for _, seed := range []string{
		"",
		"plain text",
		"password=secret",
		`{"token":"secret"}`,
		"vless://uuid@example.com:443",
		"{broken",
	} {
		f.Add(seed)
	}
	f.Fuzz(func(t *testing.T, input string) {
		first := String(input)
		second := String(first)
		if first != second {
			t.Fatalf("redaction must be idempotent: first=%q second=%q", first, second)
		}
	})
}
