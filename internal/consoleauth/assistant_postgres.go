package consoleauth

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"
)

const assistantColumns = `a.assistant_id, a.user_id, a.client_id, a.client_name, a.via_sso, a.connected_at, a.last_used_at, a.created_at, a.expires_at`

func assistantFields(a *Assistant) []any {
	return []any{&a.ID, &a.UserID, &a.ClientID, &a.Name, &a.ViaSSO, &a.ConnectedAt, &a.LastUsedAt, &a.CreatedAt, &a.ExpiresAt}
}

// mayUseAssistant is the rule a session follows: an active person, who came in through the
// company's provider where the account requires it.
const mayUseAssistant = ` u.disabled_at IS NULL AND (a.via_sso OR u.role = 'owner'
	OR NOT EXISTS (SELECT 1 FROM tract.console_sso c WHERE c.owner_id = u.owner_id AND c.required))`

const insertAssistantSecret = `
	INSERT INTO tract.console_assistant_secrets (secret_hash, assistant_id, kind, redirect_uri, challenge, expires_at)
	VALUES ($1, $2, $3, $4, $5, $6)`

func assistantSecretArgs(s AssistantSecret) []any {
	return []any{s.Hash, s.AssistantID, s.Kind, s.RedirectURI, s.Challenge, s.ExpiresAt}
}

func (s *PostgresStore) inTx(ctx context.Context, what string, fn func(tx *sql.Tx) error) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("console: %s: %w", what, err)
	}
	defer func() { _ = tx.Rollback() }()
	if err := fn(tx); err != nil {
		if errors.Is(err, ErrAssistantGrant) || errors.Is(err, ErrNoSession) {
			return err
		}
		return fmt.Errorf("console: %s: %w", what, err)
	}
	if err := tx.Commit(); err != nil {
		return fmt.Errorf("console: %s: %w", what, err)
	}
	return nil
}

// SaveAssistant holds the user's row like CreateSession does, for the same reason.
func (s *PostgresStore) SaveAssistant(ctx context.Context, a *Assistant, code AssistantSecret, passwordHash string, now time.Time) error {
	return s.inTx(ctx, "connect an assistant", func(tx *sql.Tx) error {
		if _, err := tx.ExecContext(ctx, `DELETE FROM tract.console_assistants WHERE expires_at <= $1`, now); err != nil {
			return err
		}
		res, err := tx.ExecContext(ctx, `
			INSERT INTO tract.console_assistants (assistant_id, user_id, client_id, client_name, via_sso, created_at, expires_at)
			SELECT $1, u.user_id, $3, $4, $5, $6, $7
			FROM tract.console_users u
			WHERE u.user_id = $2 AND u.password_hash = $8 AND u.disabled_at IS NULL
			FOR SHARE`, a.ID, a.UserID, a.ClientID, a.Name, a.ViaSSO, a.CreatedAt, a.ExpiresAt, passwordHash)
		if err != nil {
			return err
		}
		if n, err := res.RowsAffected(); err != nil {
			return err
		} else if n == 0 {
			return ErrNoSession
		}
		_, err = tx.ExecContext(ctx, insertAssistantSecret, assistantSecretArgs(code)...)
		return err
	})
}

// TradeAssistant holds the connection's row, so two trades of one secret wait for each other
// and the second sees that the first spent it.
func (s *PostgresStore) TradeAssistant(ctx context.Context, hash string, now time.Time, decide func(*AssistantSecret, *Assistant) AssistantTrade) error {
	return s.inTx(ctx, "trade an assistant's authorization", func(tx *sql.Tx) error {
		var assistant Assistant
		err := tx.QueryRowContext(ctx, `
			SELECT `+assistantColumns+`
			FROM tract.console_assistants a
			JOIN tract.console_users u ON u.user_id = a.user_id
			WHERE a.assistant_id = (SELECT assistant_id FROM tract.console_assistant_secrets WHERE secret_hash = $1)
				AND`+mayUseAssistant+`
			FOR UPDATE OF a`, hash).Scan(assistantFields(&assistant)...)
		secret := AssistantSecret{Hash: hash}
		if err == nil {
			// Read after the lock: whoever had it may have spent this one.
			err = tx.QueryRowContext(ctx, `
				SELECT assistant_id, kind, redirect_uri, challenge, expires_at, spent_at
				FROM tract.console_assistant_secrets WHERE secret_hash = $1 AND expires_at > $2`, hash, now).
				Scan(&secret.AssistantID, &secret.Kind, &secret.RedirectURI, &secret.Challenge, &secret.ExpiresAt, &secret.SpentAt)
		}
		if errors.Is(err, sql.ErrNoRows) {
			return ErrAssistantGrant
		}
		if err != nil {
			return err
		}
		trade := decide(&secret, &assistant)
		if trade.Withdraw {
			_, err := tx.ExecContext(ctx, `DELETE FROM tract.console_assistants WHERE assistant_id = $1`, assistant.ID)
			return err
		}
		if len(trade.Issue) == 0 {
			return nil
		}
		for _, step := range []struct {
			query string
			args  []any
		}{
			{`UPDATE tract.console_assistant_secrets SET spent_at = COALESCE(spent_at, $2) WHERE secret_hash = $1`, []any{hash, now}},
			{`DELETE FROM tract.console_assistant_secrets WHERE assistant_id = $1 AND expires_at <= $2`, []any{assistant.ID, now}},
			{`UPDATE tract.console_assistants SET connected_at = $2, expires_at = $3 WHERE assistant_id = $1`,
				[]any{assistant.ID, assistant.ConnectedAt, assistant.ExpiresAt}},
		} {
			if _, err := tx.ExecContext(ctx, step.query, step.args...); err != nil {
				return err
			}
		}
		for _, issued := range trade.Issue {
			if _, err := tx.ExecContext(ctx, insertAssistantSecret, assistantSecretArgs(issued)...); err != nil {
				return err
			}
		}
		return nil
	})
}

func (s *PostgresStore) AssistantByAccess(ctx context.Context, hash string, now time.Time) (*Assistant, *User, error) {
	var assistant Assistant
	var user User
	err := s.db.QueryRowContext(ctx, `
		SELECT `+assistantColumns+`, `+userColumns+`
		FROM tract.console_assistant_secrets t
		JOIN tract.console_assistants a ON a.assistant_id = t.assistant_id
		JOIN tract.console_users u ON u.user_id = a.user_id
		WHERE t.secret_hash = $1 AND t.kind = 'access' AND t.expires_at > $2 AND`+mayUseAssistant, hash, now).
		Scan(append(assistantFields(&assistant), userFields(&user)...)...)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil, ErrAssistantGrant
	}
	if err != nil {
		return nil, nil, fmt.Errorf("console: load an assistant: %w", err)
	}
	return &assistant, &user, nil
}

func (s *PostgresStore) SeeAssistant(ctx context.Context, assistantID string, now time.Time) error {
	if _, err := s.db.ExecContext(ctx, `UPDATE tract.console_assistants SET last_used_at = $2 WHERE assistant_id = $1`, assistantID, now); err != nil {
		return fmt.Errorf("console: see an assistant: %w", err)
	}
	return nil
}

func (s *PostgresStore) Assistants(ctx context.Context, ownerID, userID string, now time.Time) ([]*Assistant, error) {
	rows, err := s.db.QueryContext(ctx, `
		SELECT `+assistantColumns+`, u.email
		FROM tract.console_assistants a
		JOIN tract.console_users u ON u.user_id = a.user_id
		WHERE u.owner_id = $1 AND ($2 = '' OR u.user_id = $2) AND a.connected_at IS NOT NULL AND a.expires_at > $3
		ORDER BY a.created_at DESC, a.assistant_id`, ownerID, userID, now)
	if err != nil {
		return nil, fmt.Errorf("console: list assistants: %w", err)
	}
	defer func() { _ = rows.Close() }()
	out := []*Assistant{}
	for rows.Next() {
		var assistant Assistant
		if err := rows.Scan(append(assistantFields(&assistant), &assistant.Person)...); err != nil {
			return nil, fmt.Errorf("console: list assistants: %w", err)
		}
		out = append(out, &assistant)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("console: list assistants: %w", err)
	}
	return out, nil
}

func (s *PostgresStore) DeleteAssistant(ctx context.Context, ownerID, userID, assistantID string) (*Assistant, error) {
	var assistant Assistant
	err := s.db.QueryRowContext(ctx, `
		DELETE FROM tract.console_assistants a
		USING tract.console_users u
		WHERE u.user_id = a.user_id AND a.assistant_id = $1 AND u.owner_id = $2 AND ($3 = '' OR u.user_id = $3)
		RETURNING `+assistantColumns+`, u.email`, assistantID, ownerID, userID).
		Scan(append(assistantFields(&assistant), &assistant.Person)...)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrNoAssistant
	}
	if err != nil {
		return nil, fmt.Errorf("console: disconnect an assistant: %w", err)
	}
	return &assistant, nil
}
