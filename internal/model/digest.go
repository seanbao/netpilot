package model

import "crypto/sha256"

// ValidSHA256Hex checks the canonical, unprefixed form used by the mutation
// journal. The original bytes still have to be hashed and compared by the
// owning protocol. Parsing a digest does not authenticate its contents.
func ValidSHA256Hex(s string) bool {
	if len(s) != 2*sha256.Size {
		return false
	}
	for i := 0; i < len(s); i++ {
		b := s[i]
		if (b < '0' || b > '9') && (b < 'a' || b > 'f') {
			return false
		}
	}
	return true
}

// ValidSHA256 checks the algorithm-qualified profile and routing identities.
func ValidSHA256(s string) bool {
	const prefix = "sha256:"
	return len(s) == len(prefix)+2*sha256.Size && s[:len(prefix)] == prefix && ValidSHA256Hex(s[len(prefix):])
}
