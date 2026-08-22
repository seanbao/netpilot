package trie

import (
	"encoding/binary"
	"errors"
	"io"
	"math"
)

func (ss *DomainSet) WriteBin(w io.Writer) (err error) {
	// version
	_, err = w.Write([]byte{1})
	if err != nil {
		return err
	}

	// leaves
	err = binary.Write(w, binary.BigEndian, int64(len(ss.leaves)))
	if err != nil {
		return err
	}
	for _, d := range ss.leaves {
		err = binary.Write(w, binary.BigEndian, d)
		if err != nil {
			return err
		}
	}

	// labelBitmap
	err = binary.Write(w, binary.BigEndian, int64(len(ss.labelBitmap)))
	if err != nil {
		return err
	}
	for _, d := range ss.labelBitmap {
		err = binary.Write(w, binary.BigEndian, d)
		if err != nil {
			return err
		}
	}

	// labels
	err = binary.Write(w, binary.BigEndian, int64(len(ss.labels)))
	if err != nil {
		return err
	}
	_, err = w.Write(ss.labels)
	if err != nil {
		return err
	}

	return nil
}

func ReadDomainSetBin(r io.Reader) (ds *DomainSet, err error) {
	// version
	version := make([]byte, 1)
	_, err = io.ReadFull(r, version)
	if err != nil {
		return nil, err
	}
	if version[0] != 1 {
		return nil, errors.New("version is invalid")
	}

	ds = &DomainSet{}
	var length int64

	// leaves
	err = binary.Read(r, binary.BigEndian, &length)
	if err != nil {
		return nil, err
	}
	if length < 1 {
		return nil, errors.New("length is invalid")
	}
	ds.leaves, err = readDomainSetWords(r, length)
	if err != nil {
		return nil, err
	}

	// labelBitmap
	err = binary.Read(r, binary.BigEndian, &length)
	if err != nil {
		return nil, err
	}
	if length < 1 {
		return nil, errors.New("length is invalid")
	}
	ds.labelBitmap, err = readDomainSetWords(r, length)
	if err != nil {
		return nil, err
	}

	// labels
	err = binary.Read(r, binary.BigEndian, &length)
	if err != nil {
		return nil, err
	}
	if length < 1 {
		return nil, errors.New("length is invalid")
	}
	// Grow only after a complete block was actually read. Lengths come from
	// downloaded MRS data and can exceed the available payload by many orders.
	var block [8192]byte
	for remaining := length; remaining > 0; {
		n := remaining
		if n > int64(len(block)) {
			n = int64(len(block))
		}
		if _, err = io.ReadFull(r, block[:n]); err != nil {
			return nil, err
		}
		ds.labels = append(ds.labels, block[:n]...)
		remaining -= n
	}

	if err = ds.validateBinaryLayout(); err != nil {
		return nil, err
	}
	ds.init()
	return ds, nil
}

// Read bounded blocks before growing the retained set. In particular, a short
// file claiming MaxInt64 words must fail as input, not panic in make or exhaust
// the process heap before the first underlying read.
func readDomainSetWords(r io.Reader, length int64) ([]uint64, error) {
	var result []uint64
	var block [1024]uint64
	for remaining := length; remaining > 0; {
		n := remaining
		if n > int64(len(block)) {
			n = int64(len(block))
		}
		if err := binary.Read(r, binary.BigEndian, block[:n]); err != nil {
			return nil, err
		}
		result = append(result, block[:n]...)
		remaining -= n
	}
	return result, nil
}

// The LOUDS bitmap contains one zero for each edge/label and one terminating
// one for each node (including the root). Match/Foreach index these vectors
// directly, so successful reads alone do not establish a usable tree.
func (ss *DomainSet) validateBinaryLayout() error {
	labels := len(ss.labels)
	// The rank/select implementation accepts int32 bit positions.
	if labels > (math.MaxInt32-1)/2 {
		return errors.New("domain set bit positions exceed int32")
	}
	nodes := labels + 1
	bits := labels + nodes
	if len(ss.leaves) != (nodes-1)/64+1 || len(ss.labelBitmap) != (bits-1)/64+1 {
		return errors.New("domain set vector lengths are inconsistent")
	}
	if n := uint(nodes % 64); n != 0 && ss.leaves[len(ss.leaves)-1]>>n != 0 {
		return errors.New("domain set leaf padding is invalid")
	}
	if n := uint(bits % 64); n != 0 && ss.labelBitmap[len(ss.labelBitmap)-1]>>n != 0 {
		return errors.New("domain set bitmap padding is invalid")
	}
	pending := 1 // Root is the first node waiting to be described.
	for i := 0; i < bits; i++ {
		if getBit(ss.labelBitmap, i) == 0 {
			pending++ // One child and its corresponding label.
		} else {
			pending-- // This node's child list has ended.
			if pending == 0 && i != bits-1 {
				return errors.New("domain set contains disconnected nodes")
			}
		}
	}
	if pending != 0 {
		return errors.New("domain set child lists are incomplete")
	}
	return nil
}
