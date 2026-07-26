package model

import (
	"errors"
	"fmt"
	"regexp"
)

const StateLineagePrefix = "s1:"
const HostStateLineagePrefix = "h1:"

var (
	ErrInvalidStateVersion  = errors.New("invalid state version")
	stateLineagePattern     = regexp.MustCompile(`^s1:[0-9a-f]{32}$`)
	hostStateLineagePattern = regexp.MustCompile(`^h1:[0-9a-f]{32}$`)
)

// StateVersion identifies one durable Core snapshot. Generation is ordered
// only among versions that carry the same lineage.
type StateVersion struct {
	Lineage    string `json:"lineage"`
	Generation uint64 `json:"generation"`
}

// HostStateVersion is an opaque Android durable-state fence. Its generation
// is never compared with a Core StateVersion generation.
type HostStateVersion struct {
	Lineage    string `json:"lineage"`
	Generation uint64 `json:"generation"`
}

func (version HostStateVersion) Validate() error {
	if !hostStateLineagePattern.MatchString(version.Lineage) {
		return errors.New("invalid HostStateVersion lineage")
	}
	if version.Generation == 0 {
		return errors.New("invalid HostStateVersion generation")
	}
	return nil
}

// Validate rejects partial versions, non-canonical lineage spellings, and the
// zero generation.
func (version StateVersion) Validate() error {
	if !stateLineagePattern.MatchString(version.Lineage) {
		return fmt.Errorf("%w: lineage must be s1 followed by 32 lowercase hexadecimal characters", ErrInvalidStateVersion)
	}
	if version.Generation == 0 {
		return fmt.Errorf("%w: generation must be positive", ErrInvalidStateVersion)
	}
	return nil
}

func (version StateVersion) ValidateCommitted() error { return version.Validate() }

func (version StateVersion) IsZero() bool {
	return version.Lineage == "" && version.Generation == 0
}

func (version StateVersion) SameLineage(other StateVersion) bool {
	return version.Lineage == other.Lineage && version.Lineage != ""
}

func (version StateVersion) Covers(minimum StateVersion) bool {
	return version.SameLineage(minimum) && version.Generation >= minimum.Generation
}
