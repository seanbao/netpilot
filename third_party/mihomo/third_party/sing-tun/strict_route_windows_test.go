package tun

import (
	"testing"
	"unsafe"

	"github.com/metacubex/sing-tun/internal/winsys"
	"golang.org/x/sys/windows"
)

func TestDaemonDNSPermit(t *testing.T) {
	app := &winsys.FWP_BYTE_BLOB{}
	subLayer := windows.GUID{Data1: 123}
	for _, layer := range []windows.GUID{winsys.FWPM_LAYER_ALE_AUTH_CONNECT_V4, winsys.FWPM_LAYER_ALE_AUTH_CONNECT_V6} {
		for _, protocol := range []uint8{windows.IPPROTO_UDP, windows.IPPROTO_TCP} {
			f := daemonDNSPermit(subLayer, layer, app, protocol)
			if f.Action.Type != winsys.FWP_ACTION_PERMIT || f.Flags&winsys.FWPM_FILTER_FLAG_CLEAR_ACTION_RIGHT != 0 ||
				f.LayerKey != layer || f.SubLayerKey != subLayer || f.NumFilterConditions != 3 {
				t.Fatal("expected a soft, scoped permit", f)
			}
			want := map[windows.GUID]winsys.FWP_CONDITION_VALUE0{
				winsys.FWPM_CONDITION_ALE_APP_ID:     {Type: winsys.FWP_BYTE_BLOB_TYPE, Value: uintptr(unsafe.Pointer(app))},
				winsys.FWPM_CONDITION_IP_REMOTE_PORT: {Type: winsys.FWP_UINT16, Value: 53},
				winsys.FWPM_CONDITION_IP_PROTOCOL:    {Type: winsys.FWP_UINT8, Value: uintptr(protocol)},
			}
			for _, condition := range unsafe.Slice(f.FilterCondition, f.NumFilterConditions) {
				value, ok := want[condition.FieldKey]
				if !ok || condition.MatchType != winsys.FWP_MATCH_EQUAL || condition.ConditionValue != value {
					t.Fatal("incorrect daemon DNS condition", condition)
				}
				delete(want, condition.FieldKey)
			}
		}
	}
}
