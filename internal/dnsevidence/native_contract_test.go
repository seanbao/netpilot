package dnsevidence_test

import (
	"encoding/json"
	"math"
	"reflect"
	"testing"

	"github.com/metacubex/mihomo/component/resolver"
	"github.com/seanbao/netpilot/internal/dnsevidence"
)

// The Core DTO intentionally has no production engine import. Exercise every
// native field (including nonzero optional provenance) across that narrow seam.
func TestDNSCoreDTOPreservesEveryNativeJSONField(t *testing.T) {
	var native resolver.DNSObservation
	var fill func(reflect.Value)
	fill = func(value reflect.Value) {
		for i := 0; i < value.NumField(); i++ {
			field := value.Field(i)
			switch field.Kind() {
			case reflect.Struct:
				fill(field)
			case reflect.String:
				field.SetString(value.Type().Field(i).Name)
			case reflect.Bool:
				field.SetBool(true)
			case reflect.Uint16, reflect.Uint32, reflect.Uint64:
				field.SetUint(17)
			case reflect.Int, reflect.Int64:
				field.SetInt(19)
			case reflect.Slice:
				field.Set(reflect.ValueOf([]string{"192.0.2.1"}))
			}
		}
	}
	fill(reflect.ValueOf(&native).Elem())
	payload, err := json.Marshal(native)
	if err != nil {
		t.Fatal(err)
	}
	var core dnsevidence.Event
	if err = json.Unmarshal(payload, &core); err != nil {
		t.Fatal(err)
	}
	reencoded, err := json.Marshal(core)
	if err != nil {
		t.Fatal(err)
	}
	var expected, actual map[string]any
	_ = json.Unmarshal(payload, &expected)
	_ = json.Unmarshal(reencoded, &actual)
	if !reflect.DeepEqual(expected, actual) {
		t.Fatalf("Core/native DNS JSON fields differ: native=%s core=%s", payload, reencoded)
	}
}

func TestDNSContextVersionedIdentityMatchesNative(t *testing.T) {
	for _, values := range [][3]uint64{{1, 2, 3}, {math.MaxInt64, math.MaxInt64, math.MaxInt64}, {0, 2, 3}, {1, math.MaxInt64 + 1, 3}, {1, 2, 0}} {
		n, d, err := dnsevidence.ContextIDs(values[0], values[1], values[2])
		nn, dd, nativeErr := resolver.DNSObservationContextIDs(values[0], values[1], values[2])
		if n != nn || d != dd || (err == nil) != (nativeErr == nil) {
			t.Fatal("native/Core DNS context identity differs")
		}
	}
	n, d, err := dnsevidence.ContextIDs(1, 2, 3)
	if err != nil || n != "dns-network-v1:1:2" || d != "dns-network-v1:1:2:dns:3" {
		t.Fatal("versioned context contract changed")
	}
}
