package appservice

import (
	"bytes"
	"encoding/json"
	"reflect"
	"testing"
)

// Populate every optional branch, including both historical and scoped
// formats. The fixture checks copying, never the validity of an authority.
func checkRouteStateClone[T any](t *testing.T, clone func(*T) *T) {
	t.Helper()
	assert := func(v *T) {
		t.Helper()
		wire, err := json.Marshal(v)
		if err != nil {
			t.Fatal(err)
		}
		var fromDisk *T
		if err := json.Unmarshal(wire, &fromDisk); err != nil {
			t.Fatal(err)
		}
		got := clone(v)
		also, err := json.Marshal(got)
		if err != nil || !bytes.Equal(also, wire) {
			t.Fatal("clone changed committed bytes", err)
		}
		if !reflect.DeepEqual(got, fromDisk) {
			t.Fatal("clone changed optional-field semantics")
		}
		if v == nil {
			return
		}
		source, copy := reflect.ValueOf(v).Elem(), reflect.ValueOf(got).Elem()
		for _, kind := range []reflect.Kind{reflect.Pointer, reflect.Slice} {
			for _, path := range scopedCachePaths(source, kind) {
				a, b := scopedCacheAt(source, path), scopedCacheAt(copy, path)
				if !a.IsNil() && (kind != reflect.Slice || a.Len() > 0) && a.Pointer() == b.Pointer() {
					t.Fatalf("clone still shares %s field %v", kind, path)
				}
			}
		}
		mutateScopedCacheLeaves(reflect.ValueOf(got))
		check, err := json.Marshal(v)
		if err != nil || !bytes.Equal(check, wire) {
			t.Fatal("editing clone changed original", err)
		}
	}
	assert(nil)
	// Build-only fields are intentionally absent in the published value.
	graph := fullStoredGraph[*T]()
	encoded, err := json.Marshal(graph)
	if err != nil {
		t.Fatal(err)
	}
	var v *T
	if err := json.Unmarshal(encoded, &v); err != nil {
		t.Fatal(err)
	}
	assert(v)
	for _, kind := range []reflect.Kind{reflect.Pointer, reflect.Slice} {
		for _, path := range scopedCachePaths(reflect.ValueOf(v).Elem(), kind) {
			field := scopedCacheAt(reflect.ValueOf(v).Elem(), path)
			saved := reflect.ValueOf(field.Interface())
			field.SetZero()
			assert(v)
			if kind == reflect.Slice {
				field.Set(reflect.MakeSlice(field.Type(), 0, 0))
				assert(v)
			}
			field.Set(saved)
		}
	}
}
func TestTemporaryRouteStateCloneMatchesDurableAndDetachesEveryField(t *testing.T) {
	checkRouteStateClone(t, cloneRuntimeTemporaryTargetRoutes)
}

func TestPersistentRouteStateCloneMatchesDurableAndDetachesEveryField(t *testing.T) {
	checkRouteStateClone(t, cloneRuntimePersistentRepairs)
}

func TestCatalogPlanCloneMatchesDurableAndDetachesEveryField(t *testing.T) {
	checkRouteStateClone(t, func(value *RuntimeCatalogPlanResult) *RuntimeCatalogPlanResult {
		if value == nil {
			return nil
		}
		got := cloneRuntimeCatalogPlans(*value)
		return &got
	})
	// An originally shared set of results must not allow editing a
	// diagnostic row to mutate the baseline actually used for routing.
	v := fullStoredGraph[RuntimeCatalogPlanResult]()
	x := v.BaselineSnapshot.CatalogExecution
	x.Templates, x.ExcludedBindings, x.TargetPlans = v.Templates, v.ExcludedBindings, v.TargetPlans
	got := cloneRuntimeCatalogPlans(v)
	if got.BaselineSnapshot.DefaultEntry.BuildPolicy != nil || got.BaselineSnapshot.Entries[0].BuildPolicy != nil {
		t.Fatal("build-only policy entered a publication")
	}
	before, _ := json.Marshal(got.BaselineSnapshot)
	mutateScopedCacheLeaves(reflect.ValueOf(&got.Templates))
	mutateScopedCacheLeaves(reflect.ValueOf(&got.TargetPlans))
	mutateScopedCacheLeaves(reflect.ValueOf(&got.ExcludedBindings))
	if after, _ := json.Marshal(got.BaselineSnapshot); !bytes.Equal(before, after) {
		t.Fatal("diagnostic rows and execution still alias")
	}
}
