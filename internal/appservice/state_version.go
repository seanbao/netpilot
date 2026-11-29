package appservice

import (
	"crypto/rand"
	"encoding/hex"
	"fmt"

	"github.com/seanbao/netpilot/internal/model"
)

func newStateLineage() (string, error) {
	var value [16]byte
	if _, err := rand.Read(value[:]); err != nil {
		return "", fmt.Errorf("state: generate lineage: %w", err)
	}
	return model.StateLineagePrefix + hex.EncodeToString(value[:]), nil
}

func mustNewStateVersion() model.StateVersion {
	lineage, err := newStateLineage()
	if err != nil {
		panic(err)
	}
	return model.StateVersion{Lineage: lineage, Generation: 1}
}

func (s *stateStore) versionLocked() model.StateVersion {
	return s.version
}

func (s *stateStore) setVersionLocked(next model.StateVersion) {
	if s.version != next {
		s.clearProfileExportLocked()
	}
	s.version = next
}

func (s *stateStore) advanceCommittedVersionLocked(next model.StateVersion, before *stateFile) {
	if next.Lineage != s.version.Lineage || before == nil || !sameRuntimeConfigInputs(*before, s.state) {
		s.configProjectionVersion++
	}
	s.setVersionLocked(next)
}

func (s *stateStore) nextVersionLocked() (model.StateVersion, error) {
	validationVersion := s.version
	if validationVersion.Generation == 0 {
		validationVersion.Generation = 1
	}
	if err := validationVersion.Validate(); err != nil {
		return model.StateVersion{}, fmt.Errorf("state: %w", err)
	}
	if s.version.Generation == ^uint64(0) {
		return model.StateVersion{}, fmt.Errorf("state: generation exhausted")
	}
	next := s.version
	next.Generation++
	return next, nil
}
