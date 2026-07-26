package model

import (
	"errors"
	"strings"
	"testing"
)

func TestStateVersionValidation(t *testing.T) {
	valid := StateVersion{Lineage: "s1:" + strings.Repeat("a", 32), Generation: 7}
	if err := valid.ValidateCommitted(); err != nil {
		t.Fatalf("valid version rejected: %v", err)
	}
	if !valid.Covers(StateVersion{Lineage: valid.Lineage, Generation: 6}) {
		t.Fatal("newer same-lineage version must cover its minimum")
	}
	if valid.Covers(StateVersion{Lineage: "s1:" + "1" + valid.Lineage[len(StateLineagePrefix)+1:], Generation: 1}) {
		t.Fatal("different lineage must not be ordered")
	}

	cases := []StateVersion{
		{},
		{Lineage: "s1:", Generation: 1},
		{Lineage: "S1:" + strings.Repeat("0", 32), Generation: 1},
		{Lineage: "s1:" + "0000000000000000000000000000000G", Generation: 1},
	}
	for _, version := range cases {
		if err := version.Validate(); !errors.Is(err, ErrInvalidStateVersion) {
			t.Fatalf("version %#v error = %v, want ErrInvalidStateVersion", version, err)
		}
	}
	if err := (StateVersion{Lineage: "s1:" + "00000000000000000000000000000000"}).ValidateCommitted(); !errors.Is(err, ErrInvalidStateVersion) {
		t.Fatalf("zero committed generation error = %v", err)
	}
}
