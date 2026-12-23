package model

import (
	"encoding/hex"
	"strings"
	"testing"
)

func TestCanonicalSHA256Forms(t *testing.T) {
	const prefix = "sha256:"
	raw := strings.Repeat("0123456789abcdef", 4)
	for _, s := range []string{"", raw[:63], raw + "0", prefix + raw, "SHA256:" + raw, " sha256:" + raw, raw[:62] + "é"} {
		if ValidSHA256Hex(s) || ValidSHA256(prefix+s) {
			t.Fatalf("accepted a noncanonical digest of length %d", len(s))
		}
	}
	if ValidSHA256(raw) || ValidSHA256("SHA256:"+raw) || ValidSHA256("sha256;"+raw) {
		t.Fatal("algorithms or forms were interchangeable")
	}
	for i := 0; i < len(raw); i++ {
		for b := 0; b < 256; b++ {
			value := raw[:i] + string([]byte{byte(b)}) + raw[i+1:]
			decoded, err := hex.DecodeString(value)
			want := err == nil && hex.EncodeToString(decoded) == value
			if ValidSHA256Hex(value) != want || ValidSHA256(prefix+value) != want {
				t.Fatalf("disagreement at byte %d replacement %d", i, b)
			}
		}
	}
}
