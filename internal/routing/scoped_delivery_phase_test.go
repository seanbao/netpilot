package routing

import (
	"reflect"
	"slices"
	"testing"
)

func TestRecentDeliveryProjectsOnlyComparableMeasuredTimes(t *testing.T) {
	paths := []BoundPathRef{{Type: PathTypeDirect}, {Type: PathTypeNode, Name: "peer"}}
	for _, payload := range []bool{true, false} {
		short, blocks := uint32(3), uint32(13)
		if payload {
			short, blocks = 8, 8
		}
		rows := []ScopedNativeRankHealth{
			{"one", deliveryHealth(20, 45, 110, 1350, short, blocks, blocks)},
			{"two", deliveryHealth(90, 188, 260, 310, short, blocks, blocks)},
		}
		original := slices.Clone(rows)
		in := ScopedNativeRankInput{Health: rows}
		if !in.PreferRecentDelivery(payload) || !reflect.DeepEqual(rows, original) {
			t.Fatal("detached phase projection missing")
		}
		f := normalizeRankFeaturesWithHealth(paths, map[pathIdentity]PathHealth{pathIdentityOf(paths[0]): in.Health[0].Health, pathIdentityOf(paths[1]): in.Health[1].Health}, false)
		if (f[1].connectLatency > f[0].connectLatency) != payload || f[1].throughput != f[0].throughput {
			t.Fatal("phase did not reverse cost", f)
		}
		rows[0].Health.Initial512KiBSampleCount = 2
		in.Health = rows
		if in.PreferRecentDelivery(payload) {
			t.Fatal("compared a partial phase")
		}
	}
}
