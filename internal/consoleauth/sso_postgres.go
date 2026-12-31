package consoleauth

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"

	"github.com/lib/pq"
)

const ssoColumns = `owner_id, issuer, client_id, client_secret, domain, domain_token,
	domain_verified_at, default_role, required, tested_at, revision, created_at, updated_at`

func (s *PostgresStore) loadSSO(ctx context.Context, where string, arg any) (*SSO, error) {
	var c SSO
	err := s.db.QueryRowContext(ctx, `SELECT `+ssoColumns+` FROM tract.console_sso WHERE `+where, arg).Scan(
		&c.OwnerID, &c.Issuer, &c.ClientID, &c.clientSecret, &c.Domain, &c.domainToken,
		&c.DomainVerifiedAt, &c.DefaultRole, &c.Required, &c.TestedAt, &c.revision, &c.CreatedAt, &c.UpdatedAt)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrNoSSO
	}
	if err != nil {
		return nil, fmt.Errorf("console: load corporate sign-in: %w", err)
	}
	return &c, nil
}

func (s *PostgresStore) SSO(ctx context.Context, ownerID string) (*SSO, error) {
	return s.loadSSO(ctx, `owner_id = $1`, ownerID)
}

func (s *PostgresStore) SSOByDomain(ctx context.Context, domain string) (*SSO, error) {
	return s.loadSSO(ctx, `domain = $1 AND domain_verified_at IS NOT NULL`, domain)
}

func (s *PostgresStore) HasSSO(ctx context.Context) (exists bool, err error) {
	if err = s.db.QueryRowContext(ctx,
		`SELECT EXISTS (SELECT 1 FROM tract.console_sso WHERE domain_verified_at IS NOT NULL)`).Scan(&exists); err != nil {
		return false, fmt.Errorf("console: look for corporate sign-in: %w", err)
	}
	return exists, nil
}

func (s *PostgresStore) SaveSSO(ctx context.Context, c *SSO, relink bool) error {
	return s.serialized(ctx, func(tx *sql.Tx) error {
		// The first configuration inserts; the others change the revision they read.
		res, err := tx.ExecContext(ctx, `
			INSERT INTO tract.console_sso (`+ssoColumns+`)
			SELECT $1, $2, $3, $4, $5, $6, $7, $8, $9, $10, 1, $12, $13
			WHERE $11::bigint = 0 OR EXISTS (SELECT 1 FROM tract.console_sso WHERE owner_id = $1)
			ON CONFLICT (owner_id) DO UPDATE SET
				issuer = EXCLUDED.issuer, client_id = EXCLUDED.client_id, client_secret = EXCLUDED.client_secret,
				domain = EXCLUDED.domain, domain_token = EXCLUDED.domain_token, domain_verified_at = EXCLUDED.domain_verified_at,
				default_role = EXCLUDED.default_role, required = EXCLUDED.required, tested_at = EXCLUDED.tested_at,
				revision = console_sso.revision + 1, updated_at = EXCLUDED.updated_at
			WHERE console_sso.revision = $11`,
			c.OwnerID, c.Issuer, c.ClientID, c.clientSecret, c.Domain, c.domainToken, c.DomainVerifiedAt,
			string(c.DefaultRole), c.Required, c.TestedAt, c.revision, c.CreatedAt, c.UpdatedAt)
		if err != nil {
			return fmt.Errorf("console: save corporate sign-in: %w", err)
		}
		if n, err := res.RowsAffected(); err != nil || n == 0 {
			return errorOr(err, ErrSSOChanged)
		}
		if _, err := tx.ExecContext(ctx, `DELETE FROM tract.console_sso_logins WHERE owner_id = $1`, c.OwnerID); err != nil {
			return fmt.Errorf("console: end corporate sign-ins: %w", err)
		}
		if !relink {
			return nil
		}
		if _, err := tx.ExecContext(ctx, `DELETE FROM tract.console_sso_identities WHERE owner_id = $1`, c.OwnerID); err != nil {
			return fmt.Errorf("console: unlink people: %w", err)
		}
		return endSSOSessions(ctx, tx, c.OwnerID)
	})
}

// endSSOSessions signs out who came in through the provider, if an owner can still get in
// without it.
func endSSOSessions(ctx context.Context, tx *sql.Tx, ownerID string) error {
	var wayIn bool
	if err := tx.QueryRowContext(ctx, `
		SELECT EXISTS (
			SELECT 1 FROM tract.console_users
			WHERE owner_id = $1 AND role = 'owner' AND disabled_at IS NULL AND left(password_hash, 1) <> $2)`,
		ownerID, noPasswordTag).Scan(&wayIn); err != nil {
		return fmt.Errorf("console: look for an owner: %w", err)
	}
	if !wayIn {
		return ErrSSOLastWay
	}
	if _, err := tx.ExecContext(ctx, `
		DELETE FROM tract.console_sessions s USING tract.console_users u
		WHERE u.user_id = s.user_id AND u.owner_id = $1 AND s.via_sso`, ownerID); err != nil {
		return fmt.Errorf("console: end sessions: %w", err)
	}
	return nil
}

func (s *PostgresStore) VerifySSODomain(ctx context.Context, c *SSO, at time.Time) error {
	res, err := s.db.ExecContext(ctx, `
		UPDATE tract.console_sso SET domain_verified_at = $3, revision = revision + 1, updated_at = $3
		WHERE owner_id = $1 AND revision = $2`, c.OwnerID, c.revision, at)
	var pqErr *pq.Error
	if errors.As(err, &pqErr) && pqErr.Code == "23505" {
		return ErrDomainTaken
	}
	if err != nil {
		return fmt.Errorf("console: verify domain: %w", err)
	}
	if n, err := res.RowsAffected(); err != nil || n == 0 {
		return errorOr(err, ErrSSOChanged)
	}
	return nil
}

func (s *PostgresStore) DeleteSSO(ctx context.Context, ownerID string) error {
	return s.serialized(ctx, func(tx *sql.Tx) error {
		res, err := tx.ExecContext(ctx, `DELETE FROM tract.console_sso WHERE owner_id = $1`, ownerID)
		if err != nil {
			return fmt.Errorf("console: remove corporate sign-in: %w", err)
		}
		if n, err := res.RowsAffected(); err != nil || n == 0 {
			return errorOr(err, ErrNoSSO)
		}
		return endSSOSessions(ctx, tx, ownerID)
	})
}

func (s *PostgresStore) SaveSSOLogin(ctx context.Context, l *SSOLogin, now time.Time) error {
	if _, err := s.db.ExecContext(ctx, `DELETE FROM tract.console_sso_logins WHERE expires_at <= $1`, now); err != nil {
		return fmt.Errorf("console: forget corporate sign-ins: %w", err)
	}
	if _, err := s.db.ExecContext(ctx, `
		INSERT INTO tract.console_sso_logins (state_hash, browser_hash, owner_id, nonce, verifier, expires_at)
		VALUES ($1, $2, $3, $4, $5, $6)`, l.StateHash, l.BrowserHash, l.OwnerID, l.Nonce, l.Verifier, l.ExpiresAt); err != nil {
		return fmt.Errorf("console: start corporate sign-in: %w", err)
	}
	return nil
}

func (s *PostgresStore) TakeSSOLogin(ctx context.Context, stateHash, browserHash string, now time.Time) (*SSOLogin, error) {
	l := SSOLogin{StateHash: stateHash, BrowserHash: browserHash}
	err := s.db.QueryRowContext(ctx, `
		DELETE FROM tract.console_sso_logins WHERE state_hash = $1 AND browser_hash = $2 AND expires_at > $3
		RETURNING owner_id, nonce, verifier, expires_at`, stateHash, browserHash, now).
		Scan(&l.OwnerID, &l.Nonce, &l.Verifier, &l.ExpiresAt)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrSSOExpired
	}
	if err != nil {
		return nil, fmt.Errorf("console: finish corporate sign-in: %w", err)
	}
	return &l, nil
}

func (s *PostgresStore) OpenSSOSession(ctx context.Context, conn *SSO, who SSOIdentity, fresh *User, session *Session) (*User, error) {
	var user *User
	err := s.serialized(ctx, func(tx *sql.Tx) (err error) {
		// Every change to the configuration waits for this row, or was already made.
		res, err := tx.ExecContext(ctx, `
			UPDATE tract.console_sso SET tested_at = COALESCE(tested_at, $3)
			WHERE owner_id = $1 AND revision = $2 AND domain_verified_at IS NOT NULL`,
			conn.OwnerID, conn.revision, session.CreatedAt)
		if err != nil {
			return fmt.Errorf("console: check corporate sign-in: %w", err)
		}
		if n, err := res.RowsAffected(); err != nil || n == 0 {
			return errorOr(err, ErrSSOExpired)
		}
		if user, err = ssoUser(ctx, tx, conn, who, fresh, session.CreatedAt); err != nil {
			return err
		}
		session.UserID = user.ID
		if _, err := tx.ExecContext(ctx, `
			INSERT INTO tract.console_sessions (token_hash, user_id, csrf_token, via_sso, created_at, expires_at)
			VALUES ($1, $2, $3, TRUE, $4, $5)`,
			session.TokenHash, session.UserID, session.CSRFToken, session.CreatedAt, session.ExpiresAt); err != nil {
			return fmt.Errorf("console: create session: %w", err)
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return user, nil
}

func ssoUser(ctx context.Context, tx *sql.Tx, conn *SSO, who SSOIdentity, fresh *User, at time.Time) (*User, error) {
	find := func(where string, args ...any) (*User, error) {
		var user User
		err := tx.QueryRowContext(ctx, `
			SELECT `+userColumns+` FROM tract.console_users u WHERE `+where+` FOR UPDATE OF u`, args...).Scan(userFields(&user)...)
		if errors.Is(err, sql.ErrNoRows) {
			return nil, nil
		}
		if err != nil {
			return nil, fmt.Errorf("console: load user: %w", err)
		}
		return &user, nil
	}
	user, err := find(`u.user_id = (
		SELECT user_id FROM tract.console_sso_identities WHERE owner_id = $1 AND subject = $2)`, conn.OwnerID, who.Subject)
	if err != nil {
		return nil, err
	}
	linked := user != nil
	if !linked {
		if user, err = find(`lower(u.email) = $1`, who.Email); err != nil {
			return nil, err
		}
	}
	if err := mayEnter(conn, user, linked); err != nil || linked {
		return user, err
	}
	if user == nil {
		user = fresh
		if _, err := tx.ExecContext(ctx, insertUser, insertArgs(user)...); err != nil {
			return nil, fmt.Errorf("console: create user: %w", err)
		}
	}
	if _, err := tx.ExecContext(ctx, `
		INSERT INTO tract.console_sso_identities (owner_id, subject, user_id, created_at) VALUES ($1, $2, $3, $4)`,
		conn.OwnerID, who.Subject, user.ID, at); err != nil {
		return nil, fmt.Errorf("console: link user: %w", err)
	}
	// The provider vouched for the address, as opening a link sent to it would.
	if err := tx.QueryRowContext(ctx, `
		UPDATE tract.console_users SET verified_at = COALESCE(verified_at, $2) WHERE user_id = $1
		RETURNING verified_at`, user.ID, at).Scan(&user.VerifiedAt); err != nil {
		return nil, fmt.Errorf("console: confirm address: %w", err)
	}
	user.SSOLinked = true
	return user, nil
}

// mayEnter decides on who was found: by the provider's identifier when linked, otherwise by
// email, or nobody.
func mayEnter(conn *SSO, user *User, linked bool) error {
	switch {
	case user == nil && conn.DefaultRole == "":
		return ErrSSOUnknown
	case user == nil:
		return nil
	case user.OwnerID != conn.OwnerID:
		return ErrSSOOtherOwner
	case user.DisabledAt != nil:
		return ErrSSODisabled
	case !linked && user.SSOLinked:
		return ErrSSOMismatch
	}
	return nil
}

func (s *PostgresStore) UnlinkSSO(ctx context.Context, ownerID, userID string) error {
	return s.serialized(ctx, func(tx *sql.Tx) error {
		var found bool
		if err := tx.QueryRowContext(ctx, `
			SELECT EXISTS (SELECT 1 FROM tract.console_users WHERE owner_id = $1 AND user_id = $2)`,
			ownerID, userID).Scan(&found); err != nil || !found {
			return errorOr(err, ErrNoUser)
		}
		for _, query := range []string{
			`DELETE FROM tract.console_sso_identities WHERE user_id = $1`,
			`DELETE FROM tract.console_sessions WHERE user_id = $1 AND via_sso`,
		} {
			if _, err := tx.ExecContext(ctx, query, userID); err != nil {
				return fmt.Errorf("console: unlink user: %w", err)
			}
		}
		return nil
	})
}
