package outboundgroup

import (
	"strconv"
	"unicode/utf8"

	C "github.com/metacubex/mihomo/constant"
)

// appendRouteGroupJSONString preserves encoding/json's default string bytes,
// including HTML escaping, replacement of invalid UTF-8 and U+2028/U+2029.
// This is only a local encoding operation, never a native-current cache.
func appendRouteGroupJSONString(dst []byte, value string) []byte {
	const hex = "0123456789abcdef"
	dst = append(dst, '"')
	start := 0
	for i := 0; i < len(value); {
		c := value[i]
		if c < utf8.RuneSelf {
			if c >= 0x20 && c != '\\' && c != '"' && c != '<' && c != '>' && c != '&' {
				i++
				continue
			}
			dst = append(dst, value[start:i]...)
			switch c {
			case '\\', '"':
				dst = append(dst, '\\', c)
			case '\n':
				dst = append(dst, '\\', 'n')
			case '\r':
				dst = append(dst, '\\', 'r')
			case '\t':
				dst = append(dst, '\\', 't')
			case '\b':
				dst = append(dst, '\\', 'b')
			case '\f':
				dst = append(dst, '\\', 'f')
			default:
				dst = append(dst, '\\', 'u', '0', '0', hex[c>>4], hex[c&0xf])
			}
			i++
			start = i
			continue
		}
		r, size := utf8.DecodeRuneInString(value[i:])
		if r == utf8.RuneError && size == 1 {
			dst = append(dst, value[start:i]...)
			dst = append(dst, `\ufffd`...)
			i++
			start = i
			continue
		}
		if r == '\u2028' || r == '\u2029' {
			dst = append(dst, value[start:i]...)
			dst = append(dst, '\\', 'u', '2', '0', '2', hex[byte(r)&0xf])
			i += size
			start = i
			continue
		}
		i += size
	}
	dst = append(dst, value[start:]...)
	return append(dst, '"')
}

// appendRouteGroupSettingsJSON encodes exactly the original fixed JSON schema.
// All inputs are fresh facts already obtained by inspectRouteGroup; no getter,
// provider/version check, source fence or algorithm state is bypassed or stored.
func appendRouteGroupSettingsJSON(dst []byte, gb *GroupBase, out C.RouteNativeGroupInspection, strategy, mode, selected string, disableUDP bool, algorithm routeGroupAlgorithm, empty routeMemberIdentity) []byte {
	dst = append(dst, `{"Domain":"mihomo-route-native-group-settings-v1","Name":`...)
	dst = appendRouteGroupJSONString(dst, out.Name)
	dst = append(dst, `,"Kind":`...)
	dst = appendRouteGroupJSONString(dst, out.Kind.String())
	dst = append(dst, `,"Strategy":`...)
	dst = appendRouteGroupJSONString(dst, strategy)
	dst = append(dst, `,"Mode":`...)
	dst = appendRouteGroupJSONString(dst, mode)
	dst = append(dst, `,"Selected":`...)
	dst = appendRouteGroupJSONString(dst, selected)
	dst = append(dst, `,"DisableUDP":`...)
	dst = strconv.AppendBool(dst, disableUDP)
	dst = append(dst, `,"Filter":`...)
	dst = appendRouteGroupJSONString(dst, gb.routeFilter)
	dst = append(dst, `,"Exclude":`...)
	dst = appendRouteGroupJSONString(dst, gb.routeExcludeFilter)
	dst = append(dst, `,"Types":`...)
	dst = appendRouteGroupJSONString(dst, gb.routeExcludeType)
	dst = append(dst, `,"TestTimeout":`...)
	dst = strconv.AppendInt(dst, int64(gb.testTimeout), 10)
	dst = append(dst, `,"MaxFailures":`...)
	dst = strconv.AppendInt(dst, int64(gb.maxFailedTimes), 10)
	dst = append(dst, `,"Interval":`...)
	dst = strconv.AppendInt(dst, int64(gb.routeInterval), 10)
	dst = append(dst, `,"Lazy":`...)
	dst = strconv.AppendBool(dst, gb.routeLazy)
	dst = append(dst, `,"Algorithm":{"TestURL":`...)
	dst = appendRouteGroupJSONString(dst, algorithm.TestURL)
	dst = append(dst, `,"ExpectedStatus":`...)
	dst = appendRouteGroupJSONString(dst, algorithm.ExpectedStatus)
	dst = append(dst, `,"Tolerance":`...)
	dst = strconv.AppendUint(dst, uint64(algorithm.Tolerance), 10)
	dst = append(dst, `,"DefaultSelected":`...)
	dst = appendRouteGroupJSONString(dst, algorithm.DefaultSelected)
	dst = append(dst, `},"Providers":[`...)
	for i, provider := range out.Providers {
		if i != 0 {
			dst = append(dst, ',')
		}
		dst = append(dst, `{"Name":`...)
		dst = appendRouteGroupJSONString(dst, provider.Name)
		dst = append(dst, `,"Type":`...)
		dst = appendRouteGroupJSONString(dst, provider.Type)
		dst = append(dst, `,"Vehicle":`...)
		dst = appendRouteGroupJSONString(dst, provider.Vehicle)
		dst = append(dst, '}')
	}
	dst = append(dst, `],"EmptyName":`...)
	dst = appendRouteGroupJSONString(dst, empty.name)
	dst = append(dst, `,"EmptyKind":`...)
	dst = appendRouteGroupJSONString(dst, empty.kind.String())
	return append(dst, '}')
}
