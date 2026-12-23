package outboundgroup

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"math/rand"
	"reflect"
	"strings"
	"testing"

	C "github.com/metacubex/mihomo/constant"
	P "github.com/metacubex/mihomo/constant/provider"
)

type routeGroupProviderSemantic struct {
	Name, Type, Vehicle string
}

func TestRouteGroupSettingsCodecSchemaShape(t *testing.T) {
	for _, test := range []struct {
		value  any
		fields []string
	}{
		{routeGroupAlgorithm{}, []string{"TestURL:string", "ExpectedStatus:string", "Tolerance:uint16", "DefaultSelected:string"}},
		{C.RouteNativeProviderInspection{}, []string{"Name:string", "Type:string", "Vehicle:string", "Version:uint32", "AuthorityTracked:bool"}},
	} {
		typeOf := reflect.TypeOf(test.value)
		if typeOf.NumField() != len(test.fields) {
			t.Fatalf("%s changed: review fixed codec settings/publication field classification", typeOf)
		}
		for i, expected := range test.fields {
			field := typeOf.Field(i)
			if actual := field.Name + ":" + field.Type.String(); actual != expected || field.Tag != "" {
				t.Fatalf("%s field %d changed: %s", typeOf, i, actual)
			}
		}
	}
}

// This independent oracle deliberately retains the original reflection-based
// JSON schema, including field order, HTML escaping and nil versus empty lists.
func routeGroupSettingsJSONOracle(gb *GroupBase, out C.RouteNativeGroupInspection, strategy, mode, selected string, disableUDP bool, algorithm routeGroupAlgorithm, empty routeMemberIdentity) []byte {
	providers := make([]routeGroupProviderSemantic, len(out.Providers))
	for i, provider := range out.Providers {
		providers[i] = routeGroupProviderSemantic{provider.Name, provider.Type, provider.Vehicle}
	}
	encoded, err := json.Marshal(struct {
		Domain                   string
		Name, Kind               string
		Strategy, Mode, Selected string
		DisableUDP               bool
		Filter, Exclude, Types   string
		TestTimeout, MaxFailures int
		Interval                 int
		Lazy                     bool
		Algorithm                routeGroupAlgorithm
		Providers                []routeGroupProviderSemantic
		EmptyName, EmptyKind     string
	}{"mihomo-route-native-group-settings-v1", out.Name, out.Kind.String(), strategy, mode, selected, disableUDP,
		gb.routeFilter, gb.routeExcludeFilter, gb.routeExcludeType, gb.testTimeout, gb.maxFailedTimes, gb.routeInterval, gb.routeLazy, algorithm, providers, empty.name, empty.kind.String()})
	if err != nil {
		panic(err)
	}
	return encoded
}

func TestRouteGroupSettingsJSONStringOracle(t *testing.T) {
	values := []string{"", "plain", "\"\\\n\r\t\b\f", "<script>&</script>", "中文🎉\u2028\u2029", string([]byte{0xff, 0xfe, 0xc0, 0x80}), strings.Repeat("large<&\\", 2048)}
	for i := 0; i < 256; i++ {
		values = append(values, string([]byte{byte(i)}))
	}
	rng := rand.New(rand.NewSource(730104))
	for i := 0; i < 512; i++ {
		value := make([]byte, rng.Intn(200))
		_, _ = rng.Read(value)
		values = append(values, string(value))
	}
	for i, value := range values {
		want, err := json.Marshal(value)
		if err != nil {
			t.Fatal(err)
		}
		prefix := []byte("prefix:")
		got := appendRouteGroupJSONString(append([]byte(nil), prefix...), value)
		if !bytes.Equal(got, append(prefix, want...)) {
			t.Fatalf("JSON string case %d differs: got %q want %q", i, got, append(prefix, want...))
		}
	}
}

func TestRouteGroupSettingsCodecMatchesOriginalJSON(t *testing.T) {
	gb := &GroupBase{}
	out := C.RouteNativeGroupInspection{Kind: C.Selector}
	empty := routeMemberIdentity{kind: C.Direct}
	rng := rand.New(rand.NewSource(730105))
	for i := 0; i < 400; i++ {
		value := make([]byte, rng.Intn(100))
		_, _ = rng.Read(value)
		text := string(value)
		out.Name, gb.routeFilter, gb.routeExcludeFilter, gb.routeExcludeType, empty.name = text, text, text, text, text
		gb.testTimeout, gb.maxFailedTimes, gb.routeInterval = i-200, 200-i, int(rng.Int63())
		gb.routeLazy = i%2 == 0
		algorithm := routeGroupAlgorithm{text, text, uint16(i * 163), text}
		count := i % 5
		out.Providers = make([]C.RouteNativeProviderInspection, count)
		for j := range out.Providers {
			out.Providers[j] = C.RouteNativeProviderInspection{Name: text, Type: "Proxy", Vehicle: "Inline", Version: uint32(i), AuthorityTracked: true}
		}
		if i%7 == 0 {
			out.Providers = nil // The old make(..., len(nil)) encoded [] not null.
		}
		want := routeGroupSettingsJSONOracle(gb, out, text, text, text, i%3 == 0, algorithm, empty)
		settings := groupSettings(gb, out, text, text, text, i%3 == 0, algorithm, empty)
		got := settings.appendJSON(nil, out.Providers)
		if !bytes.Equal(got, want) {
			t.Fatalf("settings JSON case %d differs", i)
		}
		if sha256.Sum256(got) != sha256.Sum256(want) {
			t.Fatalf("settings hash case %d differs", i)
		}
	}
}

func TestRouteGroupSettingsCodecDistinctFieldsAndBounds(t *testing.T) {
	gb := &GroupBase{routeFilter: "filter<", routeExcludeFilter: "exclude>", routeExcludeType: "types&", testTimeout: -17, maxFailedTimes: 23, routeInterval: 31, routeLazy: true}
	out := C.RouteNativeGroupInspection{Name: "name中文", Kind: C.URLTest, Providers: []C.RouteNativeProviderInspection{
		{Name: "provider-one", Type: "type-one", Vehicle: "vehicle-one", Version: 7, AuthorityTracked: true},
		{Name: "provider-two", Type: "type-two", Vehicle: "vehicle-two", Version: 9, AuthorityTracked: true},
	}}
	algorithm := routeGroupAlgorithm{TestURL: "url/\\", ExpectedStatus: "status\"", Tolerance: 65535, DefaultSelected: "default🎉"}
	empty := routeMemberIdentity{name: "empty\u2028", kind: C.Shadowsocks}
	check := func(label string) []byte {
		t.Helper()
		want := routeGroupSettingsJSONOracle(gb, out, "strategy", "mode", "selected", true, algorithm, empty)
		var scratch [1024]byte
		settings := groupSettings(gb, out, "strategy", "mode", "selected", true, algorithm, empty)
		got := settings.appendJSON(scratch[:0], out.Providers)
		if !bytes.Equal(got, want) {
			t.Fatalf("distinct fields %s differ: got %s want %s", label, got, want)
		}
		return append([]byte(nil), got...)
	}
	original := check("original")
	out.Providers[0], out.Providers[1] = out.Providers[1], out.Providers[0]
	if bytes.Equal(original, check("provider order")) {
		t.Fatal("ordered provider settings were lost")
	}
	ordered := check("ordered")
	out.Providers[0].Version++
	out.Providers[0].AuthorityTracked = false
	if !bytes.Equal(ordered, check("publication-only facts")) {
		t.Fatal("publication freshness entered the settings digest")
	}
	maxInt := int(^uint(0) >> 1)
	gb.testTimeout, gb.maxFailedTimes, gb.routeInterval = -maxInt-1, maxInt, 0
	check("signed integer limits")
	gb.routeFilter = strings.Repeat("<&\\\b\f中文\u2029", 4096)
	check("scratch overflow")
	out.Providers = make([]C.RouteNativeProviderInspection, C.MaxRouteNativeGroupProviders)
	for i := range out.Providers {
		out.Providers[i] = C.RouteNativeProviderInspection{Name: strings.Repeat("provider<&", 25), Type: "Proxy", Vehicle: "HTTP"}
	}
	check("maximum provider count")
}

func FuzzRouteGroupJSONStringOracle(f *testing.F) {
	for _, seed := range []string{"", "<>&\b\f", "中文\u2028\u2029", string([]byte{0xff, 0xc0, 0x80})} {
		f.Add(seed)
	}
	f.Fuzz(func(t *testing.T, value string) {
		want, err := json.Marshal(value)
		if err != nil {
			t.Fatal(err)
		}
		if got := appendRouteGroupJSONString(nil, value); !bytes.Equal(got, want) {
			t.Fatalf("string encoding differs: got %q want %q", got, want)
		}
	})
}

func TestRouteGroupSettingsDigestActualInspectionOracle(t *testing.T) {
	first, _, pd := routeInspectionFixture(t)
	option := GroupCommonOption{Name: "settings<&中文", Interval: 300, Lazy: true, DisableUDP: true, URL: "https://inspection.invalid/a?<>&", ExpectedStatus: "200-299"}
	providers := []P.ProxyProvider{pd}
	s, err := NewSelector(option, SelectorOption{}, first, providers)
	if err != nil {
		t.Fatal(err)
	}
	f, err := NewFallback(option, FallbackOption{}, first, providers)
	if err != nil {
		t.Fatal(err)
	}
	u, err := NewURLTest(option, URLTestOption{Tolerance: 65535}, first, providers)
	if err != nil {
		t.Fatal(err)
	}
	type actualGroup struct {
		inspector C.RouteNativeGroupInspector
		base      *GroupBase
		algorithm routeGroupAlgorithm
	}
	groups := []actualGroup{
		{s, s.GroupBase, routeGroupAlgorithm{TestURL: s.testUrl, DefaultSelected: s.routeDefaultSelected}},
		{f, f.GroupBase, routeGroupAlgorithm{TestURL: f.testUrl, ExpectedStatus: f.expectedStatus}},
		{u, u.GroupBase, routeGroupAlgorithm{TestURL: u.testUrl, ExpectedStatus: u.expectedStatus, Tolerance: u.tolerance}},
	}
	for _, strategy := range []string{"consistent-hashing", "round-robin", "sticky-sessions"} {
		lb, err := NewLoadBalance(option, LoadBalanceOption{Strategy: strategy}, first, providers)
		if err != nil {
			t.Fatal(err)
		}
		groups = append(groups, actualGroup{lb, lb.GroupBase, routeGroupAlgorithm{TestURL: lb.testUrl, ExpectedStatus: lb.expectedStatus}})
	}
	for _, selected := range []string{"", "first"} {
		s.selected.Store(selected)
		f.selected.Store(selected)
		u.selected.Store(selected)
		for _, group := range groups {
			out, err := group.inspector.RouteNativeGroupInspection()
			if err != nil {
				t.Fatal(err)
			}
			empty, err := routeInspectionMemberIdentity(group.base.emptyFallback)
			if err != nil {
				t.Fatal(err)
			}
			settingsSelection := out.RawSelected
			if out.Kind == C.Selector {
				settingsSelection = group.algorithm.DefaultSelected
			}
			encoded := routeGroupSettingsJSONOracle(group.base, out, out.Strategy, out.SelectionMode, settingsSelection, out.DisableUDP, group.algorithm, empty)
			sum := sha256.Sum256(encoded)
			if out.SemanticsSHA256 != "sha256:"+hex.EncodeToString(sum[:]) {
				t.Fatalf("actual %s/%s changed its original JSON digest", out.Strategy, out.SelectionMode)
			}
		}
	}
}

func BenchmarkRouteGroupSettingsCodec(b *testing.B) {
	gb := &GroupBase{testTimeout: 5000, maxFailedTimes: 5, routeInterval: 300, routeLazy: true}
	out := C.RouteNativeGroupInspection{Name: "fixture-group", Kind: C.Selector, Providers: []C.RouteNativeProviderInspection{{Name: "fixture", Type: "Proxy", Vehicle: "Inline"}}}
	algorithm := routeGroupAlgorithm{TestURL: "https://inspection.invalid/check"}
	empty := routeMemberIdentity{name: "DIRECT", kind: C.Direct}
	b.Run("original", func(b *testing.B) {
		b.ReportAllocs()
		for i := 0; i < b.N; i++ {
			encoded := routeGroupSettingsJSONOracle(gb, out, "manual-select", "selector", "DIRECT", true, algorithm, empty)
			_ = sha256.Sum256(encoded)
		}
	})
	b.Run("fixed-schema", func(b *testing.B) {
		b.ReportAllocs()
		for i := 0; i < b.N; i++ {
			var scratch [1024]byte
			settings := groupSettings(gb, out, "manual-select", "selector", "DIRECT", true, algorithm, empty)
			encoded := settings.appendJSON(scratch[:0], out.Providers)
			_ = sha256.Sum256(encoded)
		}
	})
}

func TestRouteSelectorDigestMatchesOnlyExactSettingsAndOrderedProviderKeys(t *testing.T) {
	settings := routeGroupSettings{name: "g", kind: C.Selector, mode: "selector", selected: "one", empty: routeMemberIdentity{"DIRECT", C.Direct}}
	providers := []C.RouteNativeProviderInspection{{Name: "a", Type: "inline", Vehicle: "local"}, {Name: "b", Type: "set", Vehicle: "http"}}
	m := &routeSettingsDigest{settings: settings, providers: []routeProviderSettings{{"a", "inline", "local"}, {"b", "set", "http"}}}
	if !m.matches(&settings, providers) || m.matches(&settings, providers[:1]) {
		t.Fatal("provider key length")
	}
	for _, change := range []func(*routeGroupSettings){
		func(k *routeGroupSettings) { k.disableUDP = true }, func(k *routeGroupSettings) { k.selected = "two" },
		func(k *routeGroupSettings) { k.algorithm.Tolerance++ }, func(k *routeGroupSettings) { k.empty.name = "different" },
		func(k *routeGroupSettings) { k.lazy = true }, func(k *routeGroupSettings) { k.interval++ },
	} {
		copy := settings
		change(&copy)
		if m.matches(&copy, providers) {
			t.Fatal("changed group reused a digest")
		}
	}
	for _, change := range []func([]C.RouteNativeProviderInspection){
		func(p []C.RouteNativeProviderInspection) { p[0], p[1] = p[1], p[0] },
		func(p []C.RouteNativeProviderInspection) { p[0].Name = "b" },
		func(p []C.RouteNativeProviderInspection) { p[1].Type = "inline" },
		func(p []C.RouteNativeProviderInspection) { p[1].Vehicle = "file" },
	} {
		copy := append([]C.RouteNativeProviderInspection{}, providers...)
		change(copy)
		if m.matches(&settings, copy) {
			t.Fatal("changed provider reused a digest")
		}
	}
	providers[1].Version++
	providers[1].AuthorityTracked = true
	if !m.matches(&settings, providers) {
		t.Fatal("live provider revision entered immutable settings")
	}
}
