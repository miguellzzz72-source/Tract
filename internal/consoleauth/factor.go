package consoleauth

import (
	"context"
	"errors"
	"fmt"
)

// The second factor is the person's own choice. Once on, the password alone opens no
// session.

var (
	// ErrCodeRequired is answered only when the password was right.
	ErrCodeRequired = errors.New("enter the code from your authenticator app")
	ErrCodeInvalid  = errors.New("the code is wrong or was already used")
	ErrFactorOn     = errors.New("the second factor is already on; turn it off first")
)

// Factor is a second factor waiting to be confirmed. The secret is shown once.
type Factor struct {
	Secret string
	// URL is what the QR code carries.
	URL string
}

// BeginSecondFactor makes a secret for the person to add to their app. Nothing changes
// until EnableSecondFactor proves that they did.
func (s *Service) BeginSecondFactor(ctx context.Context, user *User, password string) (*Factor, error) {
	stored, err := s.confirmPassword(ctx, user, password)
	if err != nil {
		return nil, err
	}
	if stored.SecondFactorAt != nil {
		return nil, ErrFactorOn
	}
	secret := newTOTPSecret()
	sealed, err := s.seal(secret)
	if err != nil {
		return nil, fmt.Errorf("console: %w", err)
	}
	if err := s.store.SavePendingFactor(ctx, stored.ID, sealed); err != nil {
		return nil, err
	}
	return &Factor{Secret: secret, URL: totpURL(stored.Email, secret)}, nil
}

// EnableSecondFactor turns the factor on and returns the recovery codes, which are shown
// once. Every other session of the person ends: they were opened with the password alone.
func (s *Service) EnableSecondFactor(ctx context.Context, user *User, sessionToken, code string) ([]string, error) {
	stored, err := s.store.UserByEmail(ctx, user.Email)
	if err != nil {
		return nil, err
	}
	if stored.SecondFactorAt != nil {
		return nil, ErrFactorOn
	}
	if stored.factorPending == "" {
		return nil, ErrCodeInvalid
	}
	step, err := s.stepOf(stored.factorPending, code)
	if err != nil {
		return nil, err
	}
	codes, hashes := make([]string, recoveryCodes), make([]string, recoveryCodes)
	for i := range codes {
		codes[i] = newRecoveryCode()
		hashes[i] = hashToken(plainCode(codes[i]))
	}
	if err := s.store.EnableFactor(ctx, stored, step, hashes, hashToken(sessionToken), s.now().UTC()); err != nil {
		return nil, err
	}
	return codes, nil
}

// DisableSecondFactor turns the person's own factor off. It asks for both factors, so that
// a browser left open is not enough.
func (s *Service) DisableSecondFactor(ctx context.Context, user *User, password, code string) error {
	stored, err := s.confirmPassword(ctx, user, password)
	if err != nil {
		return err
	}
	if stored.SecondFactorAt == nil {
		return nil
	}
	if err := s.spendCode(ctx, stored, code); err != nil {
		return err
	}
	return s.store.RemoveFactor(ctx, stored.OwnerID, stored.ID, s.now().UTC())
}

// ResetSecondFactor turns off the factor of a person who lost their phone and their
// recovery codes. The caller must have checked that whoever asks manages the account.
func (s *Service) ResetSecondFactor(ctx context.Context, ownerID, userID string) error {
	return s.store.RemoveFactor(ctx, ownerID, userID, s.now().UTC())
}

func (s *Service) confirmPassword(ctx context.Context, user *User, password string) (*User, error) {
	stored, err := s.store.UserByEmail(ctx, user.Email)
	if err != nil {
		return nil, err
	}
	if ok, err := s.matches(ctx, []byte(stored.PasswordHash), password); err != nil {
		return nil, err
	} else if !ok {
		return nil, ErrWrongPassword
	}
	return stored, nil
}

// checkSecondFactor lets a sign-in through if the person has no factor, or the code is good.
func (s *Service) checkSecondFactor(ctx context.Context, user *User, code string) error {
	if user.SecondFactorAt == nil {
		return nil
	}
	if plainCode(code) == "" {
		return ErrCodeRequired
	}
	return s.spendCode(ctx, user, code)
}

// spendCode accepts a code from the app or a recovery code, and makes sure that it does not
// work again.
func (s *Service) spendCode(ctx context.Context, user *User, code string) error {
	if len(plainCode(code)) == recoveryCodeLen {
		return s.store.SpendRecoveryCode(ctx, user.ID, hashToken(plainCode(code)))
	}
	step, err := s.stepOf(user.factorSecret, code)
	if err != nil {
		return err
	}
	return s.store.SpendStep(ctx, user.ID, step)
}

func (s *Service) stepOf(sealed, code string) (int64, error) {
	secret, err := s.open(sealed)
	if err != nil {
		return 0, fmt.Errorf("console: open the second factor: %w", err)
	}
	step, ok, err := matchTOTP(secret, plainCode(code), s.now())
	if err != nil {
		return 0, err
	}
	if !ok {
		return 0, ErrCodeInvalid
	}
	return step, nil
}
