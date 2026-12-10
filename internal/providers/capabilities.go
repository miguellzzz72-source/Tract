package providers

// Operation names the money-moving verbs a workflow can ask for. They exist so
// a provider can declare what it supports without the caller guessing from
// runtime errors.
type Operation string

const (
	OperationInitiate  Operation = "initiate"
	OperationAuthorize Operation = "authorize"
	OperationCapture   Operation = "capture"
	OperationRefund    Operation = "refund"
	OperationPayout    Operation = "payout"
	OperationTransfer  Operation = "transfer"
)

// CapabilityChecker is an optional contract: a provider that implements it can
// refuse an unsupported (operation, method, currency) combination before any
// HTTP request is made. Providers that do not implement it keep the pre-flight
// silence they had before.
type CapabilityChecker interface {
	Supports(operation Operation, method, currency string) error
}

// CheckSupport runs the optional capability check for one operation.
//
// A refusal is expected to be a *UnsupportedOperationError (method/operation) or
// *InvalidRequestError (currency), both classified terminal: retrying a rail the
// provider does not have cannot succeed.
func CheckSupport(p Provider, operation Operation, method, currency string) error {
	if p == nil {
		return nil
	}
	checker, ok := p.(CapabilityChecker)
	if !ok || checker == nil {
		return nil
	}
	return checker.Supports(operation, method, currency)
}
