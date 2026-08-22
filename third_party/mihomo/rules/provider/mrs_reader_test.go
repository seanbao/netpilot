package provider

import (
	"bytes"
	"crypto/sha256"
	"encoding/binary"
	"fmt"
	"math"
	"net/netip"
	"strconv"
	"testing"

	"github.com/klauspost/compress/zstd"
	C "github.com/metacubex/mihomo/constant"
	P "github.com/metacubex/mihomo/constant/provider"
)

func compressedMRSFixture(t *testing.T, raw []byte) []byte {
	t.Helper()
	encoder, err := zstd.NewWriter(nil, zstd.WithEncoderConcurrency(1))
	if err != nil {
		t.Fatal(err)
	}
	defer encoder.Close()
	return encoder.EncodeAll(raw, nil)
}

func mrsLengthFixture(t *testing.T, behavior P.RuleBehavior, count, extra int64, payload []byte) []byte {
	t.Helper()
	var raw bytes.Buffer
	raw.Write(MrsMagicBytes[:])
	raw.WriteByte(behavior.Byte())
	for _, value := range []int64{count, extra} {
		if err := binary.Write(&raw, binary.BigEndian, value); err != nil {
			t.Fatal(err)
		}
	}
	raw.Write(payload)
	return compressedMRSFixture(t, raw.Bytes())
}

func malformedMRSSetLength(t *testing.T, section string, length int64) []byte {
	t.Helper()
	var raw bytes.Buffer
	raw.WriteByte(1)
	write := func(value any) {
		if err := binary.Write(&raw, binary.BigEndian, value); err != nil {
			t.Fatal(err)
		}
	}
	if section == "domain-bitmap" || section == "domain-labels" {
		write(int64(1))
		write(uint64(0))
	}
	if section == "domain-labels" {
		write(int64(1))
		write(uint64(1))
	}
	write(length)
	return raw.Bytes()
}

// These are real compressed provider inputs, not injected panics. Previously
// their declared lengths reached make before the missing body could be read.
func TestMRSRejectsTruncatedAndInvalidLengthsWithoutPanicking(t *testing.T) {
	for _, section := range []string{"extra", "domain-leaves", "domain-bitmap", "domain-labels", "ipcidr-ranges"} {
		for _, size := range []struct {
			name string
			n    int64
		}{{"maximum", math.MaxInt64}, {"negative", -1}, {"short", 2}} {
			t.Run(section+"/"+size.name, func(t *testing.T) {
				behavior := P.Domain
				if section == "ipcidr-ranges" {
					behavior = P.IPCIDR
				}
				extra := int64(0)
				var body []byte
				if section == "extra" {
					extra = size.n
				} else {
					body = malformedMRSSetLength(t, section, size.n)
				}
				input := mrsLengthFixture(t, behavior, 1, extra, body)
				if _, err := rulesParse(input, newStrategy(behavior, nil), P.MrsRule); err == nil {
					t.Fatal("malformed MRS input was accepted")
				}
			})
		}
	}
	for _, count := range []int64{-1, math.MinInt64} {
		if _, err := rulesParse(mrsLengthFixture(t, P.Domain, count, 0, nil), NewDomainStrategy(), P.MrsRule); err == nil {
			t.Fatalf("negative rule count %d was accepted", count)
		}
	}
	for _, raw := range [][]byte{nil, MrsMagicBytes[:2], append(MrsMagicBytes[:], P.Domain.Byte())} {
		if _, err := rulesParse(compressedMRSFixture(t, raw), NewDomainStrategy(), P.MrsRule); err == nil {
			t.Fatal("short MRS header was accepted")
		}
	}
}

func TestMRSValidDomainAndIPCidrRoundTripWithReservedBytes(t *testing.T) {
	for _, tc := range []struct {
		name     string
		behavior P.RuleBehavior
		content  string
		hit      *C.Metadata
		miss     *C.Metadata
	}{
		{"domain", P.Domain, "example.test\n+.example.org\n", &C.Metadata{Host: "sub.example.org"}, &C.Metadata{Host: "other.test"}},
		{"ipcidr", P.IPCIDR, "192.0.2.0/24\n2001:db8::/32\n", &C.Metadata{DstIP: netip.MustParseAddr("2001:db8::1")}, &C.Metadata{DstIP: netip.MustParseAddr("198.51.100.1")}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			original, err := rulesParse([]byte(tc.content), newStrategy(tc.behavior, nil), P.TextRule)
			if err != nil {
				t.Fatal(err)
			}
			var body bytes.Buffer
			if err := original.(mrsRuleStrategy).WriteMrs(&body); err != nil {
				t.Fatal(err)
			}
			for _, reserved := range [][]byte{nil, []byte("future-extension")} {
				payload := append(append([]byte(nil), reserved...), body.Bytes()...)
				input := mrsLengthFixture(t, tc.behavior, int64(original.Count()), int64(len(reserved)), payload)
				got, err := rulesParse(input, newStrategy(tc.behavior, nil), P.MrsRule)
				if err != nil || got.Count() != original.Count() || !got.Match(tc.hit, C.RuleMatchHelper{}) || got.Match(tc.miss, C.RuleMatchHelper{}) {
					t.Fatalf("MRS round trip changed rules: %v", err)
				}
			}
			if tc.behavior == P.Domain {
				input := mrsLengthFixture(t, tc.behavior, math.MaxInt64, 0, body.Bytes())
				got, err := rulesParse(input, NewDomainStrategy(), P.MrsRule)
				if strconv.IntSize == 32 {
					if err == nil {
						t.Fatal("rule count overflowed the native int")
					}
				} else if err != nil || int64(got.Count()) != math.MaxInt64 {
					t.Fatalf("representable count was truncated: %v", err)
				}
			}
		})
	}
}

func TestMRSRejectsInconsistentDomainVectorsBeforePublication(t *testing.T) {
	for _, tc := range []struct {
		name   string
		leaves []uint64
		bitmap []uint64
		labels []byte
	}{
		{"unterminated-child-list", []uint64{2}, []uint64{0}, []byte("x")},
		{"disconnected-child", []uint64{2}, []uint64{5}, []byte("x")},
		{"missing-leaf-word", []uint64{2}, []uint64{0, math.MaxUint64, 1}, bytes.Repeat([]byte("x"), 64)},
		{"short-bitmap", []uint64{2}, []uint64{0}, bytes.Repeat([]byte("x"), 32)},
		{"leaf-padding", []uint64{8}, []uint64{6}, []byte("x")},
		{"bitmap-padding", []uint64{2}, []uint64{22}, []byte("x")},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var body bytes.Buffer
			body.WriteByte(1)
			for _, vector := range [][]uint64{tc.leaves, tc.bitmap} {
				if err := binary.Write(&body, binary.BigEndian, int64(len(vector))); err != nil {
					t.Fatal(err)
				}
				if err := binary.Write(&body, binary.BigEndian, vector); err != nil {
					t.Fatal(err)
				}
			}
			if err := binary.Write(&body, binary.BigEndian, int64(len(tc.labels))); err != nil {
				t.Fatal(err)
			}
			body.Write(tc.labels)
			input := mrsLengthFixture(t, P.Domain, 1, 0, body.Bytes())
			if _, err := rulesParse(input, NewDomainStrategy(), P.MrsRule); err == nil {
				t.Fatal("inconsistent domain vectors were accepted")
			}
		})
	}
}

func TestMRSDomainRoundTripAcrossReadBlocks(t *testing.T) {
	original := NewDomainStrategy()
	original.Reset()
	var first, last string
	for i := 0; i < 1200; i++ {
		sum := sha256.Sum256([]byte(strconv.Itoa(i)))
		rule := fmt.Sprintf("%x.example.test", sum[:30])
		if i == 0 {
			first = rule
		}
		last = rule
		original.Insert(rule)
	}
	original.FinishInsert()
	var body bytes.Buffer
	if err := original.WriteMrs(&body); err != nil {
		t.Fatal(err)
	}
	input := mrsLengthFixture(t, P.Domain, int64(original.Count()), 0, body.Bytes())
	got, err := rulesParse(input, NewDomainStrategy(), P.MrsRule)
	if err != nil || got.Count() != 1200 {
		t.Fatalf("large MRS round trip failed: %v", err)
	}
	for _, host := range []string{first, last} {
		if !got.Match(&C.Metadata{Host: host}, C.RuleMatchHelper{}) {
			t.Fatal("large MRS round trip lost a boundary rule")
		}
	}
	if got.Match(&C.Metadata{Host: "missing.example.test"}, C.RuleMatchHelper{}) {
		t.Fatal("large MRS round trip gained a rule")
	}
}
