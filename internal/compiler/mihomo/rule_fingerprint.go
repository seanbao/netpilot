package mihomo

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"strings"

	"github.com/seanbao/netpilot/internal/model"
)

// RuntimeRuleFingerprint mirrors Mihomo's post-match fingerprint vocabulary
// without importing the data plane into Core. Golden vectors on both sides
// prevent either implementation from drifting independently.
func RuntimeRuleFingerprint(kind string, value string, path model.PathRef) (string, error) {
	normalizedKind := strings.ToUpper(strings.TrimSpace(kind))
	value = strings.TrimSpace(value)
	var resolutionKind string
	var ruleType string
	switch normalizedKind {
	case "MATCH":
		if value != "" {
			return "", fmt.Errorf("runtime rule fingerprint: MATCH value must be empty")
		}
		resolutionKind = "profile_fallback"
		ruleType = "Match"
	case "DOMAIN":
		resolutionKind, ruleType = "concrete_rule", "Domain"
	case "DOMAIN-SUFFIX":
		resolutionKind, ruleType = "concrete_rule", "DomainSuffix"
	case "DOMAIN-KEYWORD":
		resolutionKind, ruleType = "concrete_rule", "DomainKeyword"
	case "IP-CIDR", "IP-CIDR6":
		resolutionKind, ruleType = "concrete_rule", "IPCIDR"
	default:
		return "", fmt.Errorf("runtime rule fingerprint: unsupported kind %q", kind)
	}
	if normalizedKind != "MATCH" && value == "" {
		return "", fmt.Errorf("runtime rule fingerprint: value is empty")
	}
	target, err := runtimeRulePathTag(path)
	if err != nil {
		return "", err
	}
	digest := sha256.New()
	for _, part := range []string{
		resolutionKind,
		"rule",
		ruleType,
		value,
		target,
		target,
		"",
	} {
		_, _ = digest.Write([]byte(part))
		_, _ = digest.Write([]byte{0})
	}
	return "sha256:" + hex.EncodeToString(digest.Sum(nil)), nil
}

func runtimeRulePathTag(path model.PathRef) (string, error) {
	switch path.Type {
	case "direct":
		if path.Name != "" {
			return "", fmt.Errorf("runtime rule fingerprint: direct path carries a name")
		}
		return "DIRECT", nil
	case "proxy_group", "node":
		if path.Name == "" || path.Name != strings.TrimSpace(path.Name) {
			return "", fmt.Errorf("runtime rule fingerprint: named path is invalid")
		}
		return path.Name, nil
	default:
		return "", fmt.Errorf("runtime rule fingerprint: path type %q is unsupported", path.Type)
	}
}
