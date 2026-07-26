package redaction

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"regexp"
	"strings"
)

const sensitiveKeyExpression = `password|passwd|psk|token|secret|uuid|alterId|private-key|public-key|ws-opts|grpc-opts|tls-opts|reality-opts|subscription|url`

var (
	sensitiveKeyPattern = regexp.MustCompile(`(?i)(` + sensitiveKeyExpression + `)`)
	quotedValuePattern  = regexp.MustCompile(`(?i)((?:["']?(?:` + sensitiveKeyExpression + `)["']?)\s*[:=]\s*)("(?:\\.|[^"\\])*"|'(?:\\.|[^'\\])*')`)
	bareValuePattern    = regexp.MustCompile(`(?i)((?:["']?(?:` + sensitiveKeyExpression + `)["']?)\s*[:=]\s*)([^"',\s}\]]+)`)
	uriPattern          = regexp.MustCompile(`(?i)(ss|ssr|vmess|vless|trojan)://[^\s]+`)
)

func String(value string) string {
	if value == "" {
		return value
	}
	if redacted, ok := structuredJSON(value); ok {
		return redacted
	}

	redacted := quotedValuePattern.ReplaceAllString(value, `${1}"<redacted>"`)
	redacted = bareValuePattern.ReplaceAllString(redacted, `${1}<redacted>`)
	redacted = uriPattern.ReplaceAllString(redacted, `<redacted-uri>`)
	// A malformed JSON value can become valid after its sensitive field is
	// replaced (for example, a raw control byte inside a token string). Run the
	// structured encoder once more so the first and subsequent redaction passes
	// use the same canonical JSON escaping.
	if structured, ok := structuredJSON(redacted); ok {
		return structured
	}
	return redacted
}

func structuredJSON(value string) (string, bool) {
	trimmed := strings.TrimSpace(value)
	if len(trimmed) < 2 || (trimmed[0] != '{' && trimmed[0] != '[') {
		return "", false
	}
	decoder := json.NewDecoder(bytes.NewBufferString(value))
	decoder.UseNumber()
	var decoded any
	if err := decoder.Decode(&decoded); err != nil {
		return "", false
	}
	var extra any
	if err := decoder.Decode(&extra); err != io.EOF {
		return "", false
	}
	encoded, err := json.Marshal(Value(decoded))
	if err != nil {
		return "", false
	}
	return string(encoded), true
}

func Map(input map[string]any) map[string]any {
	output := make(map[string]any, len(input))
	for key, value := range input {
		if sensitiveKeyPattern.MatchString(key) {
			output[key] = "<redacted>"
			continue
		}
		output[key] = Value(value)
	}
	return output
}

func Value(value any) any {
	switch typed := value.(type) {
	case map[string]any:
		return Map(typed)
	case []any:
		out := make([]any, 0, len(typed))
		for _, item := range typed {
			out = append(out, Value(item))
		}
		return out
	case string:
		return String(typed)
	default:
		return typed
	}
}

func DisplayValue(value any) string {
	if value == nil {
		return ""
	}
	text := fmt.Sprint(value)
	if strings.TrimSpace(text) == "" {
		return ""
	}
	return String(text)
}
