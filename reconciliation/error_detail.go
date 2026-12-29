package reconciliation

// What an account may read about a failure.
//
// An account chooses the host of an http source, and the error of a failed connection
// names resolvers, resolved addresses and the guard that refused them. Sent back, it
// would answer questions about the network the server runs in. The answer an account
// gets is the same for a name that does not exist and for one that is internal.

import (
	"context"
	"errors"
	"net"
	"net/url"

	"github.com/miguellzzz72-source/tract/internal/netguard"
)

// hiddenError says one thing and still is the error behind it for errors.Is.
type hiddenError struct {
	text  string
	cause error
}

func (e *hiddenError) Error() string { return e.text }
func (e *hiddenError) Unwrap() error { return e.cause }

// ErrorDetail is the full text of an error that was shortened for an account. It is for
// the operator's log, never for a response.
func ErrorDetail(err error) string {
	var hidden *hiddenError
	if errors.As(err, &hidden) {
		return hidden.cause.Error()
	}
	return err.Error()
}

// fetchError prepares the error of a request to a provider for whoever will read it.
func (s *Service) fetchError(err error) error {
	if !s.HideErrorDetail || !describesNetwork(err) {
		return err
	}
	if errors.Is(err, netguard.ErrRedirectRefused) {
		return &hiddenError{"reconciliation: the host answered with a redirect that is not allowed", err}
	}
	return &hiddenError{"reconciliation: the host could not be reached or did not answer in time", err}
}

// storeError is the same for a failure of our own database.
func (s *Service) storeError(err error) error {
	if !s.HideErrorDetail {
		return err
	}
	return &hiddenError{"reconciliation: the records could not be stored; try again", err}
}

// describesNetwork reports whether an error came from the connection rather than from
// what the provider answered.
func describesNetwork(err error) bool {
	var (
		request *url.Error
		network net.Error
	)
	return errors.As(err, &request) || errors.As(err, &network) ||
		errors.Is(err, netguard.ErrBlockedAddress) ||
		errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded)
}
