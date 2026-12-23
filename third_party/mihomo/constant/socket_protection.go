package constant

import "errors"

// ErrSocketProtection means the host declined a socket before any dial.
// Neither the remote destination nor the selected proxy has been tested.
var ErrSocketProtection = errors.New("VpnService.protect rejected socket")
