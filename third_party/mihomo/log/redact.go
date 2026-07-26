package log

import (
	URL "net/url"
	"regexp"
)

var httpURLPattern = regexp.MustCompile(`(?i)https?://[^\s"'<>)}\]]+`)

func redactHTTPURLSecrets(value string) string {
	return httpURLPattern.ReplaceAllStringFunc(value, func(raw string) string {
		parsed, err := URL.Parse(raw)
		if err != nil {
			return "<redacted-http-url>"
		}
		parsed.User = nil
		parsed.RawQuery = ""
		parsed.ForceQuery = false
		parsed.Fragment = ""
		parsed.RawFragment = ""
		return parsed.String()
	})
}
