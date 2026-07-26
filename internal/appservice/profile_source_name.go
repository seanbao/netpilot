package appservice

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/seanbao/netpilot/internal/model"
)

const maxProfileSourceNameBytes = 512

var errProfileSourceNameInvalid = errors.New(
	"profile source_name must be canonical bounded UTF-8 without control characters",
)

// normalizeProfileSourceName preserves the direct Core API's historical
// leading/trailing whitespace normalization while ensuring that the value
// committed to profile authority is exactly the value accepted by OP105.
// emptyDefault is "inline" for import/save and empty for rename.
func normalizeProfileSourceName(value, emptyDefault string) (string, error) {
	normalized := strings.TrimSpace(value)
	if normalized == "" {
		normalized = emptyDefault
	}
	if err := validateCanonicalProfileSourceName(normalized); err != nil {
		return "", err
	}
	return normalized, nil
}

// validateCanonicalProfileSourceName is shared by every durable write path
// and the catalogue read boundary. Mutation payloads call it before hashing so
// replay never has a second, more permissive representation.
func validateCanonicalProfileSourceName(value string) error {
	if value == "" || len(value) > maxProfileSourceNameBytes ||
		!utf8.ValidString(value) || strings.TrimSpace(value) != value {
		return errProfileSourceNameInvalid
	}
	for _, character := range value {
		if unicode.IsControl(character) {
			return errProfileSourceNameInvalid
		}
	}
	return nil
}

// migrateLegacyProfileSourceName is the one-way authority repair used only
// while decoding pre-v9 snapshots. It preserves readable text where possible,
// replaces embedded controls, and adds a digest when truncation is necessary
// so the result is deterministic, bounded, valid UTF-8, and replayable.
func migrateLegacyProfileSourceName(value string) string {
	original := value
	value = strings.TrimSpace(strings.ToValidUTF8(value, "\ufffd"))
	var repaired strings.Builder
	for _, character := range value {
		if unicode.IsControl(character) {
			repaired.WriteByte('_')
			continue
		}
		repaired.WriteRune(character)
	}
	value = strings.TrimSpace(repaired.String())
	if value == "" {
		value = "inline"
	}
	if len(value) > maxProfileSourceNameBytes {
		suffix := "~" + legacyProfileSourceNameDigest(original)
		value = strings.TrimSpace(utf8Prefix(
			value,
			maxProfileSourceNameBytes-len(suffix),
		)) + suffix
	}
	if validateCanonicalProfileSourceName(value) == nil {
		return value
	}
	return "inline-" + legacyProfileSourceNameDigest(original)
}

func legacyProfileSourceNameDigest(value string) string {
	digest := sha256.Sum256([]byte(value))
	return hex.EncodeToString(digest[:8])
}

func utf8Prefix(value string, byteLimit int) string {
	if byteLimit <= 0 {
		return ""
	}
	var prefix strings.Builder
	for _, character := range value {
		size := utf8.RuneLen(character)
		if size < 0 || prefix.Len()+size > byteLimit {
			break
		}
		prefix.WriteRune(character)
	}
	return prefix.String()
}

func migrateProfileSourceNameAuthorityState(state *stateFile) (bool, error) {
	journalChanged := false
	for profileID, stored := range state.Profiles {
		if stored.Profile == nil {
			return false, fmt.Errorf("state: profile %q source_name authority is missing", profileID)
		}
		repaired := migrateLegacyProfileSourceName(stored.Profile.SourceName)
		if repaired != stored.Profile.SourceName {
			stored.Profile.SourceName = repaired
			state.Profiles[profileID] = stored
		}
	}
	for logicalID, record := range state.MutationJournal {
		previousMarker := record.MigratedProfileSourceName
		record.MigratedProfileSourceName = ""
		if record.Operation == CoreMutationSaveProfile || record.Operation == CoreMutationRenameProfile {
			_, payload, err := canonicalCoreMutationPayloadWithSourcePolicy(
				record.Operation,
				record.Payload,
				true,
			)
			if err != nil {
				return false, fmt.Errorf(
					"state: legacy profile mutation %q source_name is invalid: %w",
					logicalID,
					err,
				)
			}
			sourceName, ok := profileSourceNameFromMutationPayload(payload)
			if !ok {
				return false, fmt.Errorf("state: legacy profile mutation %q source_name is missing", logicalID)
			}
			if validateCanonicalProfileSourceName(sourceName) != nil {
				record.MigratedProfileSourceName = migrateLegacyProfileSourceName(sourceName)
			}
		}
		if record.MigratedProfileSourceName != previousMarker {
			journalChanged = true
		}
		state.MutationJournal[logicalID] = record
	}
	return journalChanged, nil
}

// validateProfileSourceNameAuthorityState protects both current-schema loads
// and writes. Pre-v9 compatibility is accepted only through a marker that is
// recomputed from the immutable private journal payload.
func validateProfileSourceNameAuthorityState(state *stateFile) error {
	for profileID, stored := range state.Profiles {
		if stored.Profile == nil {
			return fmt.Errorf("state: profile %q source_name authority is missing", profileID)
		}
		if err := validateCanonicalProfileSourceName(stored.Profile.SourceName); err != nil {
			return fmt.Errorf("state: profile %q source_name authority is invalid: %w", profileID, err)
		}
	}
	for logicalID, record := range state.MutationJournal {
		if record.Operation != CoreMutationSaveProfile &&
			record.Operation != CoreMutationRenameProfile &&
			record.MigratedProfileSourceName == "" {
			continue
		}
		if _, _, err := canonicalReplayMutationPayload(
			record.Operation,
			record.Payload,
			record.MigratedProfileSourceName,
		); err != nil {
			return fmt.Errorf(
				"state: mutation journal %q profile source_name authority is invalid: %w",
				logicalID,
				err,
			)
		}
	}
	return nil
}

// Core SQLite has already persisted the canonical payload and its digest. A
// full typed payload decode remains mandatory for legacy migration and resume,
// while ordinary Core startup can validate the bounded authority marker
// without materializing every terminal profile request.
func validateStoredCoreProfileSourceNameAuthorityState(state *stateFile) error {
	for profileID, stored := range state.Profiles {
		if stored.Profile == nil {
			return fmt.Errorf("state: profile %q source_name authority is missing", profileID)
		}
		if err := validateCanonicalProfileSourceName(stored.Profile.SourceName); err != nil {
			return fmt.Errorf("state: profile %q source_name authority is invalid: %w", profileID, err)
		}
	}
	for logicalID, record := range state.MutationJournal {
		if record.MigratedProfileSourceName == "" {
			continue
		}
		if record.Operation != CoreMutationSaveProfile &&
			record.Operation != CoreMutationRenameProfile {
			return fmt.Errorf("state: mutation journal %q has a source_name marker on a non-profile operation", logicalID)
		}
		if err := validateCanonicalProfileSourceName(record.MigratedProfileSourceName); err != nil {
			return fmt.Errorf("state: mutation journal %q migrated source_name is invalid: %w", logicalID, err)
		}
	}
	return nil
}

func profileSourceNameFromMutationPayload(payload any) (string, bool) {
	switch typed := payload.(type) {
	case model.SaveProfileMutationRequest:
		return typed.SourceName, true
	case model.RenameProfileRequest:
		return typed.SourceName, true
	default:
		return "", false
	}
}
