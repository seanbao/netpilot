package resolver

import (
	"errors"
	"net"
)

// A lookup may fail with a socket error from the DNS upstream. Keep its
// cause for cancellation and diagnostics, but never report that socket as
// the TCP/UDP destination or include its address in the outer error.
type lookupError struct{ cause error }

func (e *lookupError) Error() string { return "DNS lookup failed (" + DNSFailureKind(e.cause) + ")" }
func (e *lookupError) Unwrap() error { return e.cause }

func LookupError(err error) error {
	if err == nil {
		return nil
	}
	return &lookupError{cause: err}
}

func IsLookupError(err error) bool {
	if err == nil {
		return false
	}
	var lookup *lookupError
	var dns *net.DNSError
	return errors.As(err, &lookup) || errors.As(err, &dns) || errors.Is(err, ErrIPNotFound) ||
		errors.Is(err, ErrIPVersion) || errors.Is(err, ErrIPv6Disabled)
}
