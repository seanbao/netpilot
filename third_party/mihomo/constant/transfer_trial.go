package constant

// TransferTrialAdmission is an immutable per-flow capability supplied by the
// Core-plan adapter. Begin reserves at most once, before any adapter call or
// application write. The returned release is held until connection close.
// Implementations must use bounded, nonblocking local work only.
type TransferTrialAdmission interface {
	Begin(metadata *Metadata) TransferTrialReservation
	Allows(metadata *Metadata, candidate string) bool
}

type TransferTrialReservation struct {
	IdentitySHA256 string
	Candidate      string
	DialTimeoutMS  uint32
	Release        func()
	// Retire prevents further reservations from this trial after a failed
	// pre-write adapter attempt. It neither closes existing connections nor
	// declares a target or path globally unavailable. It is idempotent.
	Retire func()
}
