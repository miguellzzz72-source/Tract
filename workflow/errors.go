package workflow

import "errors"

// PermanentError marks a failure that must not be retried.
//
// Retrying is the right default for infrastructure failures: a timeout, a
// dropped connection, a 503. It is the wrong response to a business refusal.
// A declined card, an account that does not exist, an amount above the
// overdraft limit — retrying those three times only delays the compensation
// that should already be running, and in the worst case turns one declined
// payment into three declined payments at the provider.
//
// Activities therefore classify their own errors. The executor does not try to
// guess from an error string.
type PermanentError struct {
	Err error
}

func (e *PermanentError) Error() string { return e.Err.Error() }

func (e *PermanentError) Unwrap() error { return e.Err }

// Permanent wraps err so the executor stops retrying immediately. A nil error
// stays nil, so it is safe to write `return nil, Permanent(err)`.
func Permanent(err error) error {
	if err == nil {
		return nil
	}
	return &PermanentError{Err: err}
}

// IsPermanent reports whether err, or anything it wraps, is permanent.
func IsPermanent(err error) bool {
	var p *PermanentError
	return errors.As(err, &p)
}
