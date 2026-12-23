package desktophost

import (
	"runtime"
	"unsafe"

	"golang.org/x/sys/windows"
)

// The default (LAN) connection. A nil connection name leaves dial-up and VPN
// profiles untouched. The option union includes an eight-byte FILETIME even
// on 32-bit Windows and is pointer-aligned on 64-bit Windows.
type winInetOption struct {
	kind  uint32
	value [8 / unsafe.Sizeof(uintptr(0))]uintptr
}

type winInetOptionList struct {
	size       uint32
	connection *uint16
	count      uint32
	failed     uint32
	options    *winInetOption
}

const (
	internetOptionPerConnection = 75
	perConnFlags                = 1
	perConnProxyServer          = 2
	perConnProxyBypass          = 3
	perConnAutoConfigURL        = 4
	perConnFlagsUI              = 10
)

type winInetConnection interface {
	flags() (uint32, error)
	set(flags uint32, server, bypass, pac string) error
}

type systemWinInet struct{}

var internetQueryOption = winInetDLL.NewProc("InternetQueryOptionW")

func connectionOptions(options []winInetOption) winInetOptionList {
	return winInetOptionList{size: uint32(unsafe.Sizeof(winInetOptionList{})), count: uint32(len(options)), options: &options[0]}
}

func (systemWinInet) flags() (uint32, error) {
	if err := internetQueryOption.Find(); err != nil {
		return 0, err
	}
	var err error
	for _, kind := range [...]uint32{perConnFlagsUI, perConnFlags} {
		options := []winInetOption{{kind: kind}}
		list := connectionOptions(options)
		size := list.size
		var ok uintptr
		ok, _, err = internetQueryOption.Call(0, internetOptionPerConnection, uintptr(unsafe.Pointer(&list)), uintptr(unsafe.Pointer(&size)))
		if ok != 0 {
			return uint32(options[0].value[0]), nil
		}
	}
	return 0, err
}

func (systemWinInet) set(flags uint32, server, bypass, pac string) error {
	if err := internetSetOption.Find(); err != nil {
		return err
	}
	options := []winInetOption{{kind: perConnFlags}, {kind: perConnProxyServer}, {kind: perConnProxyBypass}, {kind: perConnAutoConfigURL}}
	options[0].value[0] = uintptr(flags)
	var strings [3]*uint16
	for i, value := range [...]string{server, bypass, pac} {
		ptr, err := windows.UTF16PtrFromString(value)
		if err != nil {
			return err
		}
		strings[i] = ptr
		options[i+1].value[0] = uintptr(unsafe.Pointer(ptr))
	}
	list := connectionOptions(options)
	ok, _, err := internetSetOption.Call(0, internetOptionPerConnection, uintptr(unsafe.Pointer(&list)), uintptr(list.size))
	runtime.KeepAlive(strings)
	if ok == 0 {
		return err
	}
	return nil
}
