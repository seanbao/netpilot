package appservice

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"
)

// Portable documents can pass through other JSON readers. Duplicate keys must
// not give those readers a different configuration from Core's last-key-wins
// decoder. Errors deliberately omit keys/values from credentials-bearing data.
func validateProfileBackupJSON(body []byte) error {
	decoder := json.NewDecoder(bytes.NewReader(body))
	decoder.UseNumber()
	invalid := errors.New("profile backup contains ambiguous or invalid JSON")
	var value func(int) error
	value = func(depth int) error {
		if depth > 64 {
			return invalid
		}
		token, err := decoder.Token()
		if err != nil {
			return invalid
		}
		delim, composite := token.(json.Delim)
		if !composite {
			return nil
		}
		switch delim {
		case '{':
			seen := map[string]bool{}
			for decoder.More() {
				key, err := decoder.Token()
				name, ok := key.(string)
				if err != nil || !ok || seen[name] {
					return invalid
				}
				seen[name] = true
				if err := value(depth + 1); err != nil {
					return err
				}
			}
		case '[':
			for decoder.More() {
				if err := value(depth + 1); err != nil {
					return err
				}
			}
		default:
			return invalid
		}
		end, err := decoder.Token()
		if err != nil || (delim == '{' && end != json.Delim('}')) || (delim == '[' && end != json.Delim(']')) {
			return invalid
		}
		return nil
	}
	if err := value(0); err != nil {
		return err
	}
	if _, err := decoder.Token(); !errors.Is(err, io.EOF) {
		return invalid
	}
	return nil
}
