package appservice

import "errors"

// ErrRuntimeEnhancementControlBusy identifies only contention on the trusted
// composition's control lane. It says nothing about source validity and never
// grants execution or extends an existing collection's authority or deadline.
var ErrRuntimeEnhancementControlBusy = errors.New("runtime enhancement: control lane is busy")

// A native observation still owns its finite acknowledgement window. Catalog
// re-admission must wait for the original receipt to settle or expire.
var ErrRuntimeEnhancementObservationPending = errors.New("runtime enhancement: native observation awaiting acknowledgement")
