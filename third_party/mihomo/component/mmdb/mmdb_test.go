package mmdb

import (
	"bytes"
	"encoding/binary"
	"net"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"testing"

	"github.com/oschwald/maxminddb-golang"
)

func TestVerifyAcceptsOptionalDescription(t *testing.T) {
	for _, databaseType := range []string{"Meta-geoip0", "sing-geoip", "GeoLite2-Country", "GeoLite2-ASN"} {
		t.Run(databaseType, func(t *testing.T) {
			for _, description := range []string{"missing", "empty", "described"} {
				t.Run(description, func(t *testing.T) {
					metadata := minimalMMDBMetadata(databaseType, description)
					data := minimalMMDBFixture(t, metadata)
					reader, err := maxminddb.FromBytes(data)
					if err != nil {
						t.Fatalf("fixture must be readable before validation: %v", err)
					}
					defer reader.Close()
					if reader.Metadata.DatabaseType != databaseType {
						t.Fatalf("fixture database type = %q, want %q", reader.Metadata.DatabaseType, databaseType)
					}
					assertMMDBValidation(t, data, true)
				})
			}
		})
	}
}

func TestVerifyAcceptsTreePointerToInteriorField(t *testing.T) {
	data := minimalMMDBFixtureWithRecord(t,
		minimalMMDBMetadata("Meta-geoip0", "described"), []string{"CN", "US"})
	// The array begins at offset 0; its first string field begins at offset 2.
	// Search-tree pointers address data fields, including fields inside arrays.
	// https://maxmind.github.io/MaxMind-DB/#search-lookup-algorithm
	data[5] = 19
	reader, err := maxminddb.FromBytes(data)
	if err != nil {
		t.Fatal(err)
	}
	defer reader.Close()
	var array []string
	if err := reader.Lookup(net.ParseIP("1.1.1.1"), &array); err != nil {
		t.Fatalf("array lookup: %v", err)
	}
	if len(array) != 2 || array[0] != "CN" || array[1] != "US" {
		t.Fatalf("array lookup = %v, want [CN US]", array)
	}
	var code string
	if err := reader.Lookup(net.ParseIP("128.0.0.1"), &code); err != nil || code != "CN" {
		t.Fatalf("interior field lookup = %q, %v, want CN", code, err)
	}
	assertMMDBValidation(t, data, true)
}

func TestVerifyRejectsTreePointerInsideFieldPayload(t *testing.T) {
	data := minimalMMDBFixtureWithRecord(t,
		minimalMMDBMetadata("Meta-geoip0", "described"), []string{"CN", "US"})
	// Offset 3 is inside the first string, not at a typed field boundary. Its
	// payload byte happens to decode as another string control byte, so merely
	// decoding each tree pointer does not establish structural validity.
	data[5] = 20
	assertMMDBValidation(t, data, false)
}

func TestVerifyAcceptsTreePointerToMapValue(t *testing.T) {
	data := minimalMMDBFixtureWithRecord(t,
		minimalMMDBMetadata("GeoLite2-Country", "described"), map[string]any{"code": "CN"})
	// Map offset 0 contains key "code" at 1 and value "CN" at 6.
	data[5] = 23
	assertMMDBValidation(t, data, true)
}

func TestVerifyEncodedDataPointers(t *testing.T) {
	for _, test := range []struct {
		name   string
		target byte
		valid  bool
	}{
		{name: "field_boundary", target: 2, valid: true},
		{name: "inside_string_payload", target: 3},
		{name: "outside_data_section", target: 255},
		{name: "pointer_to_pointer", target: 5},
		{name: "pointer_cycle", target: 0},
	} {
		t.Run(test.name, func(t *testing.T) {
			// Array ["CN", pointer, "US"], with the tree also targeting CN.
			record := encodedMMDBRecord{3, 4, 0x42, 'C', 'N', 0x20, test.target, 0x42, 'U', 'S'}
			data := minimalMMDBFixtureWithRecord(t,
				minimalMMDBMetadata("Meta-geoip0", "described"), record)
			data[5] = 19
			assertMMDBValidation(t, data, test.valid)
		})
	}
}

func TestVerifyTreeOffsetCapturePrecedesDataPointer(t *testing.T) {
	record := encodedMMDBRecord{3, 4, 0x42, 'C', 'N', 0x20, 2, 0x42, 'U', 'S'}
	data := minimalMMDBFixtureWithRecord(t,
		minimalMMDBMetadata("Meta-geoip0", "described"), record)
	data[5] = 22 // The tree targets the encoded pointer at offset 5.
	reader, err := maxminddb.FromBytes(data)
	if err != nil {
		t.Fatal(err)
	}
	defer reader.Close()
	iterator := reader.Networks()
	var rightCaptured bool
	for iterator.Next() {
		var capture mmdbTreeOffset
		network, err := iterator.Network(&capture)
		if err != nil {
			t.Fatal(err)
		}
		if network.IP[0] == 128 {
			rightCaptured = capture.seen && capture.offset == 5
		}
	}
	if err := iterator.Err(); err != nil {
		t.Fatal(err)
	}
	if !rightCaptured {
		t.Fatal("tree offset capture followed the encoded pointer instead of preserving offset 5")
	}
	assertMMDBValidation(t, data, true)
}

func TestVerifyRejectsMalformedContainersAndTrailingData(t *testing.T) {
	for name, record := range map[string]encodedMMDBRecord{
		"truncated_array":   {0x1d, 4, 255},
		"non_string_key":    {0xe1, 0xa1, 1, 0x42, 'C', 'N'},
		"truncated_pointer": {1, 4, 0x20},
		"unreferenced_tail": {0x42, 'C', 'N', 0x40},
	} {
		t.Run(name, func(t *testing.T) {
			data := minimalMMDBFixtureWithRecord(t,
				minimalMMDBMetadata("Meta-geoip0", "described"), record)
			assertMMDBValidation(t, data, false)
		})
	}
}

func TestVerifyFieldReferencesBoundsSharedPointerExpansion(t *testing.T) {
	// A compact acyclic array graph doubles the expanded record at each level.
	// Validate bounds without first materializing the exponential decoded value.
	record := encodedMMDBRecord{0x42, 'C', 'N'}
	previous := byte(0)
	for level := 0; level < 17; level++ {
		current := byte(len(record))
		record = append(record, 2, 4, 0x20, previous, 0x20, previous)
		previous = current
	}
	data := minimalMMDBFixtureWithRecord(t,
		minimalMMDBMetadata("Meta-geoip0", "described"), record)
	reader, err := maxminddb.FromBytes(data)
	if err != nil {
		t.Fatal(err)
	}
	defer reader.Close()
	if err := verifyMMDBFieldReferences(reader, data); err == nil || !strings.Contains(err.Error(), "limit exceeded") {
		t.Fatalf("shared pointer expansion must fail at its bound, got %v", err)
	}
}

func TestVerifyFieldReferencesRejectsCyclesAndDeepFields(t *testing.T) {
	deep := encodedMMDBRecord{}
	for level := 0; level <= maxMMDBFieldDepth; level++ {
		deep = append(deep, 1, 4)
	}
	deep = append(deep, 0x40)
	for name, record := range map[string]encodedMMDBRecord{
		"cycle": {1, 4, 0x20, 0},
		"depth": deep,
	} {
		t.Run(name, func(t *testing.T) {
			data := minimalMMDBFixtureWithRecord(t,
				minimalMMDBMetadata("Meta-geoip0", "described"), record)
			reader, err := maxminddb.FromBytes(data)
			if err != nil {
				t.Fatal(err)
			}
			defer reader.Close()
			if err := verifyMMDBFieldReferences(reader, data); err == nil || !strings.Contains(err.Error(), name) {
				t.Fatalf("supplemental verification must reject %s, got %v", name, err)
			}
		})
	}
}

func TestVerifyRejectsMalformedDatabaseWithOptionalDescription(t *testing.T) {
	tests := []struct {
		name   string
		mutate func(map[string]any, []byte) []byte
	}{
		{
			name: "invalid_data_pointer",
			mutate: func(_ map[string]any, data []byte) []byte {
				data[2], data[5] = 255, 255
				return data
			},
		},
		{
			name: "invalid_separator",
			mutate: func(_ map[string]any, data []byte) []byte {
				data[6] = 1
				return data
			},
		},
		{
			name: "truncated_data_record",
			mutate: func(_ map[string]any, data []byte) []byte {
				// The record contains two bytes, but now declares five.
				data[22] = 2<<5 | 5
				return data
			},
		},
		{
			name: "invalid_data_record",
			mutate: func(_ map[string]any, data []byte) []byte {
				// Extended type 16 is undefined and cannot encode a record.
				data[22], data[23] = 0, 9
				return data
			},
		},
		{
			name: "truncated_file",
			mutate: func(_ map[string]any, data []byte) []byte {
				return data[:len(data)-1]
			},
		},
		{name: "missing_database_type", mutate: func(metadata map[string]any, _ []byte) []byte {
			delete(metadata, "database_type")
			return nil
		}},
		{name: "invalid_format_major", mutate: func(metadata map[string]any, _ []byte) []byte {
			metadata["binary_format_major_version"] = uint16(1)
			return nil
		}},
		{name: "invalid_format_minor", mutate: func(metadata map[string]any, _ []byte) []byte {
			metadata["binary_format_minor_version"] = uint16(1)
			return nil
		}},
		{name: "invalid_ip_version", mutate: func(metadata map[string]any, _ []byte) []byte {
			metadata["ip_version"] = uint16(3)
			return nil
		}},
		{name: "invalid_record_size", mutate: func(metadata map[string]any, _ []byte) []byte {
			metadata["record_size"] = uint16(0)
			return nil
		}},
		{name: "invalid_node_count", mutate: func(metadata map[string]any, _ []byte) []byte {
			metadata["node_count"] = uint32(0)
			return nil
		}},
		{name: "invalid_description_type", mutate: func(metadata map[string]any, _ []byte) []byte {
			metadata["description"] = map[string]any{"en": uint16(1)}
			return nil
		}},
	}
	for _, description := range []string{"missing", "empty", "described"} {
		t.Run(description, func(t *testing.T) {
			for _, test := range tests {
				t.Run(test.name, func(t *testing.T) {
					metadata := minimalMMDBMetadata("Meta-geoip0", description)
					data := test.mutate(metadata, minimalMMDBFixture(t, metadata))
					if data == nil {
						data = minimalMMDBFixture(t, metadata)
					}
					assertMMDBValidation(t, data, false)
				})
			}
		})
	}
}

func assertMMDBValidation(t *testing.T, data []byte, wantValid bool) {
	t.Helper()
	t.Run("VerifyBytes", func(t *testing.T) {
		err := VerifyBytes(data)
		if (err == nil) != wantValid {
			t.Fatalf("VerifyBytes valid = %v, want %v (error: %v)", err == nil, wantValid, err)
		}
	})
	t.Run("VerifyFile", func(t *testing.T) {
		path := filepath.Join(t.TempDir(), "fixture.mmdb")
		if err := os.WriteFile(path, data, 0o600); err != nil {
			t.Fatal(err)
		}
		if valid := Verify(path); valid != wantValid {
			t.Fatalf("Verify valid = %v, want %v", valid, wantValid)
		}
	})
}

func minimalMMDBMetadata(databaseType, description string) map[string]any {
	metadata := map[string]any{
		"binary_format_major_version": uint16(2),
		"binary_format_minor_version": uint16(0),
		"build_epoch":                 uint64(1),
		"database_type":               databaseType,
		"ip_version":                  uint16(4),
		"languages":                   []string{"en"},
		"node_count":                  uint32(1),
		"record_size":                 uint16(24),
	}
	switch description {
	case "empty":
		metadata["description"] = map[string]any{}
	case "described":
		metadata["description"] = map[string]any{"en": "fixture"}
	}
	return metadata
}

// One IPv4 search node points both halves to the same typed string record.
// Pointer 17 is node_count + the 16-byte separator, hence data offset zero.
// The fixture encoder uses only standard-library primitives and sorted maps.
func minimalMMDBFixture(t *testing.T, metadata map[string]any) []byte {
	t.Helper()
	return minimalMMDBFixtureWithRecord(t, metadata, "CN")
}

type encodedMMDBRecord []byte

func minimalMMDBFixtureWithRecord(t *testing.T, metadata map[string]any, record any) []byte {
	t.Helper()
	var encode func(any) []byte
	encode = func(value any) []byte {
		switch item := value.(type) {
		case encodedMMDBRecord:
			return append([]byte(nil), item...)
		case string:
			if len(item) >= 29 {
				t.Fatal("fixture string exceeds the small-value encoding")
			}
			return append([]byte{byte(2<<5 | len(item))}, item...)
		case uint16:
			var number [2]byte
			binary.BigEndian.PutUint16(number[:], item)
			data := bytes.TrimLeft(number[:], "\x00")
			return append([]byte{byte(5<<5 | len(data))}, data...)
		case uint32:
			var number [4]byte
			binary.BigEndian.PutUint32(number[:], item)
			data := bytes.TrimLeft(number[:], "\x00")
			return append([]byte{byte(6<<5 | len(data))}, data...)
		case uint64:
			var number [8]byte
			binary.BigEndian.PutUint64(number[:], item)
			data := bytes.TrimLeft(number[:], "\x00")
			return append([]byte{byte(len(data)), 2}, data...)
		case []string:
			data := []byte{byte(len(item)), 4}
			for _, value := range item {
				data = append(data, encode(value)...)
			}
			return data
		case map[string]any:
			data := []byte{byte(7<<5 | len(item))}
			keys := make([]string, 0, len(item))
			for key := range item {
				keys = append(keys, key)
			}
			sort.Strings(keys)
			for _, key := range keys {
				data = append(data, encode(key)...)
				data = append(data, encode(item[key])...)
			}
			return data
		default:
			t.Fatalf("unsupported fixture value %T", item)
			return nil
		}
	}
	data := append([]byte{0, 0, 17, 0, 0, 17}, make([]byte, 16)...)
	data = append(data, encode(record)...)
	data = append(data, []byte("\xab\xcd\xefMaxMind.com")...)
	return append(data, encode(metadata)...)
}
