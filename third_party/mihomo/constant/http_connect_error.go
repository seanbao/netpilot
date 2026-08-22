package constant

import "fmt"

// HTTPConnectError is a proxy's non-success response to a CONNECT handshake.
// It is not an HTTP response received through an established tunnel. Consumers
// must inspect StatusCode rather than infer a cause from the display text.
type HTTPConnectError struct {
	StatusCode int
	Status     string
}

// Error preserves the HTTP adapter's existing user-facing error messages.
func (e *HTTPConnectError) Error() string {
	switch {
	case e.StatusCode == 407:
		return "HTTP need auth"
	case e.StatusCode == 405:
		return "CONNECT method not allowed by proxy"
	case e.StatusCode >= 500:
		return e.Status
	default:
		return fmt.Sprintf("can not connect remote err code: %d", e.StatusCode)
	}
}
