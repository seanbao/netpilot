package mmdb

import (
	"bytes"
	"errors"
	"fmt"
	"math/big"
	"regexp"
	"unicode/utf8"

	"github.com/oschwald/maxminddb-golang"
)

const (
	maxMMDBFieldDepth       = 512
	maxMMDBFields           = 1 << 20
	maxMMDBVerificationWork = 1 << 24
	maxMMDBExpandedValues   = 1 << 16
	maxMMDBExpandedPayload  = 8 << 20
	maxMMDBDecodedPayload   = 64 << 20
)

// This is the final error from the pinned reader's Verify, after its metadata,
// tree, separator, complete data decoding, and top-level coverage checks passed.
// A changed upstream error fails closed; this match only enables more checks.
var unmatchedMMDBFields = regexp.MustCompile(`^found [1-9][0-9]* pointers \(of [1-9][0-9]*\) in the search tree that we did not see in the data section$`)

func verifyReader(reader *maxminddb.Reader, data []byte) error {
	// Description is optional in the format. Change only this private reader's
	// metadata for the stricter upstream verifier; preserve all file bytes.
	// https://maxmind.github.io/MaxMind-DB/#description
	description := reader.Metadata.Description
	if len(description) == 0 {
		reader.Metadata.Description = map[string]string{"en": "MMDB verification"}
		defer func() { reader.Metadata.Description = description }()
	}
	err := reader.Verify()
	if err == nil {
		return nil
	}
	var invalid maxminddb.InvalidDatabaseError
	if !errors.As(err, &invalid) || !unmatchedMMDBFields.MatchString(invalid.Error()) {
		return err
	}
	if err := verifyMMDBFieldReferences(reader, data); err != nil {
		return fmt.Errorf("verify MMDB field references: %w", err)
	}
	return nil
}

type mmdbField struct {
	kind     byte
	next     int
	payload  uint64
	children []int
	target   int
	state    byte
	stats    mmdbExpansion
}

type mmdbExpansion struct {
	values, payload uint64
	depth           int
}

type mmdbFieldWalker struct {
	data           []byte
	fields         map[int]*mmdbField
	work           uint64
	decodedPayload uint64
}

func (w *mmdbFieldWalker) spend(amount uint64) error {
	if amount > maxMMDBVerificationWork-w.work {
		return errors.New("MMDB field verification work limit exceeded")
	}
	w.work += amount
	return nil
}

func verifyMMDBFieldReferences(reader *maxminddb.Reader, data []byte) error {
	metadataStart := bytes.LastIndex(data, []byte("\xab\xcd\xefMaxMind.com"))
	treeSize := uint64(reader.Metadata.NodeCount) * uint64(reader.Metadata.RecordSize) / 4
	if metadataStart < 16 || treeSize > uint64(metadataStart-16) {
		return errors.New("invalid MMDB data section bounds")
	}
	w := mmdbFieldWalker{
		data:   data[int(treeSize)+16 : metadataStart],
		fields: make(map[int]*mmdbField),
	}
	for offset := 0; offset < len(w.data); {
		next, err := w.walk(offset, 1)
		if err != nil {
			return err
		}
		if next <= offset || next > len(w.data) {
			return errors.New("invalid MMDB field end")
		}
		offset = next
	}
	// Validate every encoded pointer and its entire expansion, including cycles,
	// field boundaries, key types, and resource bounds, before canonical decoding.
	targets := make(map[int]struct{})
	for offset, field := range w.fields {
		if _, err := w.expansion(offset); err != nil {
			return err
		}
		if field.kind == 1 {
			targets[field.target] = struct{}{}
		}
	}
	iterator := reader.Networks()
	for iterator.Next() {
		if err := w.spend(1); err != nil {
			return err
		}
		var capture mmdbTreeOffset
		if _, err := iterator.Network(&capture); err != nil {
			return err
		}
		if !capture.seen || capture.offset >= uintptr(len(w.data)) {
			return errors.New("MMDB tree target is outside the data section")
		}
		offset := int(capture.offset)
		if w.fields[offset] == nil {
			return fmt.Errorf("MMDB tree target %d is not a field boundary", offset)
		}
		targets[offset] = struct{}{}
	}
	if err := iterator.Err(); err != nil {
		return err
	}
	for offset := range targets {
		stats, err := w.expansion(offset)
		if err != nil {
			return err
		}
		if err := w.spend(stats.values); err != nil {
			return err
		}
		if stats.payload > maxMMDBDecodedPayload-w.decodedPayload {
			return errors.New("MMDB decoded payload work limit exceeded")
		}
		w.decodedPayload += stats.payload
		var value any
		if err := reader.Decode(uintptr(offset), &value); err != nil {
			return fmt.Errorf("decode MMDB field %d: %w", offset, err)
		}
	}
	return nil
}

// walk follows physical encoding only, never data pointers. Consequently only
// real control-byte positions enter fields; scalar payload bytes never do.
func (w *mmdbFieldWalker) walk(offset, depth int) (int, error) {
	if depth > maxMMDBFieldDepth || len(w.fields) >= maxMMDBFields {
		return 0, errors.New("MMDB field depth or count limit exceeded")
	}
	if err := w.spend(1); err != nil {
		return 0, err
	}
	if offset < 0 || offset >= len(w.data) {
		return 0, errors.New("truncated MMDB field")
	}
	control := w.data[offset]
	kind, cursor := control>>5, offset+1
	if kind == 0 {
		if cursor >= len(w.data) {
			return 0, errors.New("truncated MMDB extended type")
		}
		kind = w.data[cursor] + 7
		cursor++
		if kind < 8 {
			return 0, errors.New("invalid MMDB extended type")
		}
	}
	field := &mmdbField{kind: kind, target: -1}
	w.fields[offset] = field
	if kind == 1 {
		width := int((control>>3)&3) + 1
		if width > len(w.data)-cursor {
			return 0, errors.New("truncated MMDB data pointer")
		}
		target := uint64(control & 7)
		if width == 4 {
			target = 0
		}
		for _, item := range w.data[cursor : cursor+width] {
			target = target<<8 | uint64(item)
		}
		if width == 2 {
			target += 2048
		} else if width == 3 {
			target += 526336
		}
		if target >= uint64(len(w.data)) {
			return 0, errors.New("MMDB data pointer is outside the data section")
		}
		field.target, field.next = int(target), cursor+width
		return field.next, nil
	}
	size := uint64(control & 31)
	if size >= 29 {
		width := int(size - 28)
		if width > len(w.data)-cursor {
			return 0, errors.New("truncated MMDB field size")
		}
		var additional uint64
		for _, item := range w.data[cursor : cursor+width] {
			additional = additional<<8 | uint64(item)
		}
		cursor += width
		size = []uint64{29, 285, 65821}[width-1] + additional
	}
	if kind == 7 || kind == 11 {
		children := size
		if kind == 7 {
			children *= 2
		}
		if children > uint64(len(w.data)-cursor) || children > maxMMDBFields-uint64(len(w.fields)) {
			return 0, errors.New("invalid MMDB container size")
		}
		field.children = make([]int, 0, int(children))
		for child := uint64(0); child < children; child++ {
			field.children = append(field.children, cursor)
			next, err := w.walk(cursor, depth+1)
			if err != nil {
				return 0, err
			}
			cursor = next
		}
		field.next = cursor
		return cursor, nil
	}
	validSize := true
	switch kind {
	case 2, 4:
	case 3:
		validSize = size == 8
	case 5:
		validSize = size <= 2
	case 6, 8:
		validSize = size <= 4
	case 9:
		validSize = size <= 8
	case 10:
		validSize = size <= 16
	case 14:
		validSize = size <= 1
		size = 0 // Boolean size is its value, with no payload bytes.
	case 15:
		validSize = size == 4
	default:
		validSize = false
	}
	if !validSize || size > uint64(len(w.data)-cursor) {
		return 0, errors.New("invalid MMDB scalar type, size, or payload")
	}
	field.next = cursor + int(size)
	if kind == 2 {
		if !utf8.Valid(w.data[cursor:field.next]) {
			return 0, errors.New("invalid MMDB UTF-8 string")
		}
	}
	if kind == 2 || kind == 4 {
		field.payload = size
	}
	return field.next, nil
}

func (w *mmdbFieldWalker) expansion(offset int) (mmdbExpansion, error) {
	return w.expand(offset, 1)
}

func (w *mmdbFieldWalker) expand(offset, depth int) (mmdbExpansion, error) {
	if depth > maxMMDBFieldDepth {
		return mmdbExpansion{}, errors.New("MMDB pointer expansion depth limit exceeded")
	}
	if err := w.spend(1); err != nil {
		return mmdbExpansion{}, err
	}
	field := w.fields[offset]
	if field == nil {
		return mmdbExpansion{}, fmt.Errorf("MMDB data target %d is not a field boundary", offset)
	}
	if field.state == 1 {
		return mmdbExpansion{}, errors.New("MMDB data pointer cycle")
	}
	if field.state == 2 {
		if field.stats.depth+depth-1 > maxMMDBFieldDepth {
			return mmdbExpansion{}, errors.New("MMDB pointer expansion depth limit exceeded")
		}
		return field.stats, nil
	}
	field.state = 1
	stats := mmdbExpansion{values: 1, payload: field.payload, depth: 1}
	if stats.payload > maxMMDBExpandedPayload {
		return mmdbExpansion{}, errors.New("MMDB field payload limit exceeded")
	}
	children := field.children
	if field.kind == 1 {
		target := w.fields[field.target]
		if target == nil || target.kind == 1 {
			return mmdbExpansion{}, errors.New("MMDB data pointer must target a non-pointer field boundary")
		}
		stats.values = 0
		children = []int{field.target}
	}
	for index, child := range children {
		if field.kind == 7 && index%2 == 0 {
			key := w.fields[child]
			if key != nil && key.kind == 1 {
				key = w.fields[key.target]
			}
			if key == nil || key.kind != 2 {
				return mmdbExpansion{}, errors.New("MMDB map key must be a string")
			}
		}
		childStats, err := w.expand(child, depth+1)
		if err != nil {
			return mmdbExpansion{}, err
		}
		stats.values += childStats.values
		stats.payload += childStats.payload
		if childStats.depth+1 > stats.depth {
			stats.depth = childStats.depth + 1
		}
		if stats.values > maxMMDBExpandedValues || stats.payload > maxMMDBExpandedPayload || stats.depth > maxMMDBFieldDepth {
			return mmdbExpansion{}, errors.New("MMDB field expansion limit exceeded")
		}
	}
	field.stats, field.state = stats, 2
	return stats, nil
}

// The pinned decoder invokes ShouldSkip with the original tree-to-data offset
// before reading its control byte or following a data pointer. Capturing there
// avoids both uintptr pointer indirection and IPv6-to-IPv4 lookup remapping.
// Unexpected callbacks fail closed if that experimental interface changes.
type mmdbTreeOffset struct {
	offset uintptr
	seen   bool
}

var errMMDBOffsetCapture = errors.New("unexpected MMDB tree offset capture callback")

func (c *mmdbTreeOffset) ShouldSkip(offset uintptr) (bool, error) {
	if c.seen {
		return false, errMMDBOffsetCapture
	}
	c.offset, c.seen = offset, true
	return true, nil
}

func (*mmdbTreeOffset) StartSlice(uint) error  { return errMMDBOffsetCapture }
func (*mmdbTreeOffset) StartMap(uint) error    { return errMMDBOffsetCapture }
func (*mmdbTreeOffset) End() error             { return errMMDBOffsetCapture }
func (*mmdbTreeOffset) String(string) error    { return errMMDBOffsetCapture }
func (*mmdbTreeOffset) Float64(float64) error  { return errMMDBOffsetCapture }
func (*mmdbTreeOffset) Bytes([]byte) error     { return errMMDBOffsetCapture }
func (*mmdbTreeOffset) Uint16(uint16) error    { return errMMDBOffsetCapture }
func (*mmdbTreeOffset) Uint32(uint32) error    { return errMMDBOffsetCapture }
func (*mmdbTreeOffset) Int32(int32) error      { return errMMDBOffsetCapture }
func (*mmdbTreeOffset) Uint64(uint64) error    { return errMMDBOffsetCapture }
func (*mmdbTreeOffset) Uint128(*big.Int) error { return errMMDBOffsetCapture }
func (*mmdbTreeOffset) Bool(bool) error        { return errMMDBOffsetCapture }
func (*mmdbTreeOffset) Float32(float32) error  { return errMMDBOffsetCapture }
