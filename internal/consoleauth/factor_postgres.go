package consoleauth

import (
	"context"
	"database/sql"
	"fmt"
	"time"

	"github.com/lib/pq"
)

func (s *PostgresStore) SavePendingFactor(ctx context.Context, userID, sealed string) error {
	if _, err := s.db.ExecContext(ctx,
		`UPDATE tract.console_users SET factor_pending = $2 WHERE user_id = $1 AND second_factor_at IS NULL`, userID, sealed); err != nil {
		return fmt.Errorf("console: save second factor: %w", err)
	}
	return nil
}

func (s *PostgresStore) EnableFactor(ctx context.Context, user *User, step int64, codeHashes []string, keepSession string, at time.Time) error {
	return s.serialized(ctx, func(tx *sql.Tx) error {
		// Only the secret the code was checked against: another tab may have begun again.
		res, err := tx.ExecContext(ctx, `
			UPDATE tract.console_users
			SET factor_secret = factor_pending, factor_pending = '', factor_step = $3, second_factor_at = $4, updated_at = $4
			WHERE user_id = $1 AND factor_pending = $2 AND second_factor_at IS NULL AND disabled_at IS NULL`,
			user.ID, user.factorPending, step, at)
		if err != nil {
			return fmt.Errorf("console: enable second factor: %w", err)
		}
		if n, err := res.RowsAffected(); err != nil || n == 0 {
			return errorOr(err, ErrCodeInvalid)
		}
		if _, err := tx.ExecContext(ctx, `
			INSERT INTO tract.console_recovery_codes (user_id, code_hash) SELECT $1, unnest($2::text[])`,
			user.ID, pq.Array(codeHashes)); err != nil {
			return fmt.Errorf("console: save recovery codes: %w", err)
		}
		if _, err := tx.ExecContext(ctx,
			`DELETE FROM tract.console_sessions WHERE user_id = $1 AND token_hash <> $2`, user.ID, keepSession); err != nil {
			return fmt.Errorf("console: end sessions: %w", err)
		}
		return nil
	})
}

func (s *PostgresStore) RemoveFactor(ctx context.Context, ownerID, userID string, at time.Time) error {
	return s.serialized(ctx, func(tx *sql.Tx) error {
		res, err := tx.ExecContext(ctx, `
			UPDATE tract.console_users
			SET factor_secret = '', factor_pending = '', factor_step = 0, second_factor_at = NULL, updated_at = $3
			WHERE owner_id = $1 AND user_id = $2`, ownerID, userID, at)
		if err != nil {
			return fmt.Errorf("console: remove second factor: %w", err)
		}
		if n, err := res.RowsAffected(); err != nil || n == 0 {
			return errorOr(err, ErrNoUser)
		}
		if _, err := tx.ExecContext(ctx, `DELETE FROM tract.console_recovery_codes WHERE user_id = $1`, userID); err != nil {
			return fmt.Errorf("console: remove recovery codes: %w", err)
		}
		return nil
	})
}

func (s *PostgresStore) SpendStep(ctx context.Context, userID string, step int64) error {
	return s.spend(ctx, `UPDATE tract.console_users SET factor_step = $2 WHERE user_id = $1 AND factor_step < $2`, userID, step)
}

func (s *PostgresStore) SpendRecoveryCode(ctx context.Context, userID, codeHash string) error {
	return s.spend(ctx, `DELETE FROM tract.console_recovery_codes WHERE user_id = $1 AND code_hash = $2`, userID, codeHash)
}

// spend runs a statement that changes one row the first time and none after that.
func (s *PostgresStore) spend(ctx context.Context, query string, args ...any) error {
	res, err := s.db.ExecContext(ctx, query, args...)
	if err != nil {
		return fmt.Errorf("console: use a code: %w", err)
	}
	if n, err := res.RowsAffected(); err != nil || n == 0 {
		return errorOr(err, ErrCodeInvalid)
	}
	return nil
}

func errorOr(err, otherwise error) error {
	if err != nil {
		return fmt.Errorf("console: %w", err)
	}
	return otherwise
}
