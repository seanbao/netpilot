package mihomo

import (
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"strings"
)

func validTargetVerificationHash(value string) bool {
	if !strings.HasPrefix(value, "sha256:") || value != strings.ToLower(value) {
		return false
	}
	decoded, err := hex.DecodeString(strings.TrimPrefix(value, "sha256:"))
	return err == nil && len(decoded) == 32
}

// Verification requests contain candidate arrays. Keep their boundary separate
// from the object-only DNS request codec, while preserving duplicate-key,
// unknown-field, depth, size and integer checks before any work is admitted.
func decodeTargetVerification(encoded string, out any) error {
	if len(encoded) == 0 || len(encoded) > 8192 || !strings.HasPrefix(strings.TrimSpace(encoded), "{") {
		return errors.New("target verification JSON boundary invalid")
	}
	tokens := json.NewDecoder(strings.NewReader(encoded))
	var walk func(int) error
	walk = func(depth int) error {
		if depth > 8 {
			return errors.New("target verification JSON depth invalid")
		}
		token, err := tokens.Token()
		if err != nil {
			return err
		}
		delim, container := token.(json.Delim)
		if !container {
			return nil
		}
		switch delim {
		case '{':
			seen := make(map[string]bool)
			for tokens.More() {
				key, err := tokens.Token()
				if err != nil {
					return err
				}
				name, ok := key.(string)
				if !ok || seen[name] {
					return errors.New("target verification duplicate JSON key")
				}
				seen[name] = true
				if err := walk(depth + 1); err != nil {
					return err
				}
			}
		case '[':
			for tokens.More() {
				if err := walk(depth + 1); err != nil {
					return err
				}
			}
		default:
			return errors.New("target verification JSON shape invalid")
		}
		_, err = tokens.Token()
		return err
	}
	if err := walk(0); err != nil {
		return err
	}
	if _, err := tokens.Token(); err != io.EOF {
		return errors.New("target verification trailing JSON")
	}
	decoder := json.NewDecoder(strings.NewReader(encoded))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(out); err != nil {
		return errors.New("target verification JSON fields invalid")
	}
	return nil
}
