package appservice

import (
	"context"
	"crypto/sha256"
	"encoding"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"reflect"
	"sort"
	"strings"
	"testing"
	"time"
)

// Kept only as a differential oracle/benchmark. Production does not use JSON
// to copy a valid stored cache; this is its exact former implementation.
func scopedCacheJSONOracle(v *runtimeEnhancementTargetCacheState) *runtimeEnhancementTargetCacheState {
	if v == nil {
		return nil
	}
	b, err := json.Marshal(v)
	if err != nil {
		panic(err)
	}
	var out runtimeEnhancementTargetCacheState
	if err := json.Unmarshal(b, &out); err != nil {
		panic(err)
	}
	return &out
}

func TestScopedCacheCloneReviewedJSONTypeGraph(t *testing.T) {
	methods := []reflect.Type{
		reflect.TypeFor[json.Marshaler](), reflect.TypeFor[json.Unmarshaler](),
		reflect.TypeFor[encoding.TextMarshaler](), reflect.TypeFor[encoding.TextUnmarshaler](),
	}
	seen := map[reflect.Type]bool{}
	var graph []string
	var visit func(reflect.Type)
	visit = func(typ reflect.Type) {
		if seen[typ] {
			return
		}
		seen[typ] = true
		for _, method := range methods {
			if typ.Implements(method) || reflect.PointerTo(typ).Implements(method) {
				t.Fatalf("custom JSON/text method requires a fresh clone review: %s implements %s", typ, method)
			}
		}
		name := typ.PkgPath() + ":" + typ.String()
		switch typ.Kind() {
		case reflect.Pointer, reflect.Slice:
			graph = append(graph, name+" -> "+typ.Elem().PkgPath()+":"+typ.Elem().String())
			visit(typ.Elem())
		case reflect.Struct:
			for i := 0; i < typ.NumField(); i++ {
				f := typ.Field(i)
				if !f.IsExported() || f.Anonymous || f.Tag.Get("json") == "-" {
					t.Fatalf("ignored/embedded/runtime authority field requires a fresh clone review: %s.%s", typ, f.Name)
				}
				graph = append(graph, fmt.Sprintf("%s.%s %s %q", name, f.Name, f.Type, string(f.Tag)))
				visit(f.Type)
			}
		case reflect.String, reflect.Bool, reflect.Int64, reflect.Uint64, reflect.Uint32, reflect.Uint16:
			graph = append(graph, name+" "+typ.Kind().String())
		default:
			t.Fatalf("unsupported mutable/fallible JSON kind in reviewed stored graph: %s (%s)", typ, typ.Kind())
		}
	}
	visit(reflect.TypeFor[runtimeEnhancementTargetCacheState]())
	sort.Strings(graph)
	digest := sha256.Sum256([]byte(strings.Join(graph, "\n")))
	actual := hex.EncodeToString(digest[:])
	// runtimeShortExplorationBudget.Rechecks is an optional uint16 debit,
	// copied by value. A live shortRecheck and its receipts stay out of storage.
	const expected = "474d868f71d76da80f5c413c49a023ab1989d5e72972bea5df3241fc39b1cee7"
	if actual != expected {
		t.Fatalf("stored cache JSON type graph changed: got %s (%d types, %d graph rows); review every new field before updating", actual, len(seen), len(graph))
	}
}

// A structural fixture populates EVERY reachable optional field, not merely
// fields reached by today's normal cohort. It is not an admitted source or a
// claim that mutually exclusive retirement histories are semantically valid.
func scopedCacheFullGraphFixture() *runtimeEnhancementTargetCacheState {
	return fullStoredGraph[*runtimeEnhancementTargetCacheState]()
}

func fullStoredGraph[T any]() T {
	var fill func(reflect.Type) reflect.Value
	fill = func(typ reflect.Type) reflect.Value {
		v := reflect.New(typ).Elem()
		switch typ.Kind() {
		case reflect.Pointer:
			v.Set(reflect.New(typ.Elem()))
			v.Elem().Set(fill(typ.Elem()))
		case reflect.Slice:
			v.Set(reflect.MakeSlice(typ, 1, 1))
			v.Index(0).Set(fill(typ.Elem()))
		case reflect.Struct:
			for i := 0; i < v.NumField(); i++ {
				v.Field(i).Set(fill(typ.Field(i).Type))
			}
		case reflect.String:
			v.SetString("reviewed-value")
		case reflect.Bool:
			v.SetBool(true)
		case reflect.Int, reflect.Int64:
			v.SetInt(17)
		case reflect.Uint64, reflect.Uint32, reflect.Uint16, reflect.Uint8:
			v.SetUint(19)
		default:
			panic("unreviewed clone fixture kind: " + typ.String())
		}
		return v
	}
	return fill(reflect.TypeFor[T]()).Interface().(T)
}

type scopedCacheFieldPath []int

func scopedCachePaths(v reflect.Value, kind reflect.Kind) []scopedCacheFieldPath {
	var out []scopedCacheFieldPath
	var walk func(reflect.Value, scopedCacheFieldPath)
	walk = func(v reflect.Value, path scopedCacheFieldPath) {
		if v.Kind() == kind {
			out = append(out, append(scopedCacheFieldPath{}, path...))
		}
		switch v.Kind() {
		case reflect.Pointer:
			if !v.IsNil() {
				walk(v.Elem(), append(path, -1))
			}
		case reflect.Struct:
			for i := 0; i < v.NumField(); i++ {
				walk(v.Field(i), append(append(scopedCacheFieldPath{}, path...), i))
			}
		case reflect.Slice:
			for i := 0; i < v.Len(); i++ {
				walk(v.Index(i), append(append(scopedCacheFieldPath{}, path...), -2-i))
			}
		}
	}
	walk(v, nil)
	return out
}
func scopedCacheAt(v reflect.Value, path scopedCacheFieldPath) reflect.Value {
	for _, step := range path {
		if step == -1 {
			v = v.Elem()
		} else if step < -1 {
			v = v.Index(-2 - step)
		} else {
			v = v.Field(step)
		}
	}
	return v
}
func assertScopedCacheOracle(t *testing.T, v *runtimeEnhancementTargetCacheState) {
	t.Helper()
	want := scopedCacheJSONOracle(v)
	got := cloneRuntimeEnhancementTargetCacheState(v)
	if !reflect.DeepEqual(got, want) {
		a, _ := json.Marshal(got)
		b, _ := json.Marshal(want)
		t.Fatalf("typed clone differs from original JSON projection (including nil/empty):\ngot=%s\nwant=%s", a, b)
	}
}

func TestScopedCacheCloneDifferentialEveryStringAndCollection(t *testing.T) {
	assertScopedCacheOracle(t, nil)
	assertScopedCacheOracle(t, &runtimeEnhancementTargetCacheState{})
	full := scopedCacheFullGraphFixture()
	assertScopedCacheOracle(t, full)
	for _, path := range scopedCachePaths(reflect.ValueOf(full), reflect.String) {
		for _, text := range []string{"", "valid <>&\u2028\u2029\x00\"\\", string([]byte{0xff, 0xfe, 0xed, 0xa0, 0x80})} {
			x := scopedCacheJSONOracle(full)
			scopedCacheAt(reflect.ValueOf(x), path).SetString(text)
			assertScopedCacheOracle(t, x)
		}
	}
	for _, kind := range []reflect.Kind{reflect.Slice, reflect.Pointer} {
		for _, path := range scopedCachePaths(reflect.ValueOf(full), kind) {
			if len(path) == 0 {
				continue
			} // nil root is covered separately.
			x := scopedCacheJSONOracle(full)
			field := scopedCacheAt(reflect.ValueOf(x), path)
			field.SetZero()
			assertScopedCacheOracle(t, x)
			if kind == reflect.Slice {
				x = scopedCacheJSONOracle(full)
				field = scopedCacheAt(reflect.ValueOf(x), path)
				field.Set(reflect.MakeSlice(field.Type(), 0, 0))
				assertScopedCacheOracle(t, x)
			}
		}
	}
}

func mutateScopedCacheLeaves(v reflect.Value) {
	switch v.Kind() {
	case reflect.Pointer:
		if !v.IsNil() {
			mutateScopedCacheLeaves(v.Elem())
		}
	case reflect.Slice:
		for i := 0; i < v.Len(); i++ {
			mutateScopedCacheLeaves(v.Index(i))
		}
	case reflect.Struct:
		for i := 0; i < v.NumField(); i++ {
			mutateScopedCacheLeaves(v.Field(i))
		}
	case reflect.String:
		v.SetString(v.String() + ":changed")
	case reflect.Int, reflect.Int64:
		v.SetInt(v.Int() + 1)
	case reflect.Uint64, reflect.Uint32, reflect.Uint16, reflect.Uint8:
		v.SetUint(v.Uint() + 1)
	case reflect.Bool:
		v.SetBool(!v.Bool())
	}
}
func TestScopedCacheCloneDeepBidirectionalIsolationAndSavedSeparation(t *testing.T) {
	for _, reverse := range []bool{false, true} {
		source := scopedCacheFullGraphFixture()
		// Deliberately share input entries. The old JSON copy detaches Saved from
		// active Entries even when the input used one backing array/pointer graph.
		source.Saved.Entries = source.Entries
		original := scopedCacheJSONOracle(source)
		cloned := cloneRuntimeEnhancementTargetCacheState(source)
		before := scopedCacheJSONOracle(cloned)
		if reverse {
			mutateScopedCacheLeaves(reflect.ValueOf(source))
			if !reflect.DeepEqual(cloned, before) {
				t.Fatal("source mutation changed detached clone")
			}
		} else {
			mutateScopedCacheLeaves(reflect.ValueOf(cloned))
			if !reflect.DeepEqual(source, original) {
				t.Fatal("clone mutation changed source")
			}
		}
	}
	source := scopedCacheFullGraphFixture()
	source.Saved.Entries = source.Entries
	cloned := cloneRuntimeEnhancementTargetCacheState(source)
	active := scopedCacheJSONOracle(cloned).Entries
	mutateScopedCacheLeaves(reflect.ValueOf(cloned.Saved.Entries))
	if !reflect.DeepEqual(cloned.Entries, active) {
		t.Fatal("Saved and active Entries retained shared mutable fields")
	}
}

func TestScopedCacheCloneActualTransferQualificationDatagramAndSavedRemainInert(t *testing.T) {
	t.Run("actual public cohort and saved clear", func(t *testing.T) {
		c := newCurrentScopedReviewFixture(t, nil, 1)
		store := c.f.svc.stateStore()
		raw := store.state.RuntimeScopedTargetCache
		if c.trial == nil || !c.trial.Current() || raw.Entries[0].Transfer == nil {
			t.Fatal("actual original trial prerequisite missing")
		}
		assertScopedCacheOracle(t, raw)
		assertScopedCacheLoadedInert(t, cloneRuntimeEnhancementTargetCacheState(raw))
		read, err := c.f.svc.ReadRuntimeEnhancementTargetCache(t.Context(), RuntimeEnhancementTargetCacheRequest{ProfileID: c.f.lease.Binding().ProfileID, NowUnixMS: c.f.clock.Load()})
		if err != nil {
			t.Fatal(err)
		}
		request := mutationRequestForTest(t, time.UnixMilli(c.f.clock.Add(10)), 863101, CoreMutationClearEnhancementTargetCache, ClearRuntimeEnhancementTargetCacheMutationRequest{All: &struct{}{}, ExpectedCacheRevision: read.CacheRevision, ProfileID: c.f.lease.Binding().ProfileID})
		out, err := c.f.svc.executeCoreMutationAt(t.Context(), request, time.UnixMilli(c.f.clock.Load()))
		if err != nil || out.State != MutationStateCommitted {
			t.Fatal(out, err)
		}
		raw = store.state.RuntimeScopedTargetCache
		if raw.Saved == nil || len(raw.Saved.Entries) == 0 {
			t.Fatal("real committed clear omitted Saved history")
		}
		assertScopedCacheOracle(t, raw)
		assertScopedCacheLoadedInert(t, cloneRuntimeEnhancementTargetCacheState(raw))
	})
	t.Run("actual qualified passive SQLite record", func(t *testing.T) {
		svc, l, lease, q, _, clock, _ := enhancementQualifiedFixture(t)
		defer svc.Close()
		w := &enhancementNonFlowSettlementWitness{enhancementLearningTestWitness: &enhancementLearningTestWitness{lease: lease, current: true, facts: enhancementNonFlowSettlementFacts(lease, q, clock.Add(10), "clone:qualified")}}
		if result, err := l.Ingest(t.Context(), []RuntimeEnhancementTargetOutcomeWitness{w}); err != nil || result.Accepted != 1 {
			t.Fatal(result, err)
		}
		raw := svc.stateStore().state.RuntimeScopedTargetCache
		if raw.Entries[0].PassiveQualification == nil || len(raw.Entries[0].Adoptions) == 0 {
			t.Fatal("actual qualification/adoption absent")
		}
		assertScopedCacheOracle(t, raw)
		assertScopedCacheLoadedInert(t, cloneRuntimeEnhancementTargetCacheState(raw))
	})
	t.Run("actual matched datagram", func(t *testing.T) {
		f, w := scopedDatagramTest(t, false)
		w.facts.AdapterChain = []string{"DIRECT"}
		if result, err := f.learner.Ingest(context.Background(), []RuntimeEnhancementTargetOutcomeWitness{w}); err != nil || result.Accepted != 1 {
			t.Fatal(result, err)
		}
		raw := f.svc.stateStore().state.RuntimeScopedTargetCache
		if len(raw.Entries[0].DatagramAttempts) != 1 {
			t.Fatal("actual matched datagram absent")
		}
		assertScopedCacheOracle(t, raw)
		assertScopedCacheLoadedInert(t, cloneRuntimeEnhancementTargetCacheState(raw))
	})
}
func assertScopedCacheLoadedInert(t *testing.T, raw *runtimeEnhancementTargetCacheState) {
	t.Helper()
	loaded := newRuntimeEnhancementTargetLearningStore(raw)
	for _, entry := range loaded.view.Load().entries {
		if entry.nativeAuthenticated || entry.transferAuthenticated || entry.trial != nil || entry.completedPassive != nil || len(entry.chainCaptures) != 0 || entry.chainFence != nil || entry.comparisonFence != nil || entry.comparisonEpoch != 0 {
			t.Fatal("stored clone/load revived runtime authority or a private capability")
		}
	}
}

func BenchmarkScopedCacheCloneJSONProjection(b *testing.B) {
	v := scopedCacheFullGraphFixture()
	// Enough independent entries to expose serialization and allocation costs
	// without changing any production capacity or mixing commit/I/O timings.
	entry := v.Entries[0]
	v.Entries = make([]runtimeEnhancementTargetCacheStoredEntry, 16)
	for i := range v.Entries {
		v.Entries[i] = entry
	}
	v.Saved.Entries = v.Entries
	for _, item := range []struct {
		name  string
		clone func(*runtimeEnhancementTargetCacheState) *runtimeEnhancementTargetCacheState
	}{{"json_reference", scopedCacheJSONOracle}, {"typed", cloneRuntimeEnhancementTargetCacheState}} {
		b.Run(item.name, func(b *testing.B) {
			b.ReportAllocs()
			for i := 0; i < b.N; i++ {
				out := item.clone(v)
				if len(out.Entries) != 16 {
					b.Fatal("clone lost entries")
				}
			}
		})
	}
}
