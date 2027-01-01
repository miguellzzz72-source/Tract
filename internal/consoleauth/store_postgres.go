package consoleauth

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"

	"github.com/lib/pq"
)

// PostgresStore is the durable Store. It shares the API's connection pool.
type PostgresStore struct {
	db *sql.DB
}

// NewPostgresStore wraps an existing pool.
func NewPostgresStore(db *sql.DB) *PostgresStore { return &PostgresStore{db: db} }

const userColumns = `u.user_id, u.email, u.name, u.password_hash, u.role, u.owner_id,
	u.disabled_at, u.verified_at, u.second_factor_at, u.factor_secret, u.factor_pending, u.factor_step,
	EXISTS (SELECT 1 FROM tract.console_sso_identities i WHERE i.user_id = u.user_id),
	u.created_at, u.updated_at`

func userFields(u *User) []any {
	return []any{&u.ID, &u.Email, &u.Name, &u.PasswordHash, &u.Role, &u.OwnerID,
		&u.DisabledAt, &u.VerifiedAt, &u.SecondFactorAt, &u.factorSecret, &u.factorPending, &u.factorStep, &u.SSOLinked,
		&u.CreatedAt, &u.UpdatedAt}
}

const insertUser = `
	INSERT INTO tract.console_users
		(user_id, email, name, password_hash, role, owner_id, created_at, updated_at)
	VALUES ($1, $2, $3, $4, $5, $6, $7, $7)`

func insertArgs(u *User) []any {
	return []any{u.ID, u.Email, u.Name, u.PasswordHash, string(u.Role), u.OwnerID, u.CreatedAt}
}

func (s *PostgresStore) HasUsers(ctx context.Context) (bool, error) {
	var exists bool
	if err := s.db.QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM tract.console_users)`).Scan(&exists); err != nil {
		return false, fmt.Errorf("console: look for users: %w", err)
	}
	return exists, nil
}

// serialized runs fn in a transaction that no other one of these overlaps. "The first
// user" and "the last owner" are facts about the whole table, so checking them and
// acting on them has to happen with nobody in between. READ COMMITTED gives each
// statement after the lock a view that includes whoever held it before.
func (s *PostgresStore) serialized(ctx context.Context, fn func(tx *sql.Tx) error) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("console: %w", err)
	}
	defer func() { _ = tx.Rollback() }()
	if _, err := tx.ExecContext(ctx, `SELECT pg_advisory_xact_lock(hashtext('tract.console_users'))`); err != nil {
		return fmt.Errorf("console: lock users: %w", err)
	}
	if err := fn(tx); err != nil {
		return err
	}
	if err := tx.Commit(); err != nil {
		return fmt.Errorf("console: %w", err)
	}
	return nil
}

func (s *PostgresStore) CreateFirstUser(ctx context.Context, user *User) error {
	return s.serialized(ctx, func(tx *sql.Tx) error {
		var exists bool
		if err := tx.QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM tract.console_users)`).Scan(&exists); err != nil {
			return fmt.Errorf("console: look for users: %w", err)
		}
		if exists {
			return ErrAlreadySetUp
		}
		if _, err := tx.ExecContext(ctx, insertUser, insertArgs(user)...); err != nil {
			return fmt.Errorf("console: create the first user: %w", err)
		}
		return nil
	})
}

func (s *PostgresStore) CreateUser(ctx context.Context, user *User) error {
	_, err := s.db.ExecContext(ctx, insertUser, insertArgs(user)...)
	var pqErr *pq.Error
	if errors.As(err, &pqErr) && pqErr.Code == "23505" {
		return ErrEmailTaken
	}
	if err != nil {
		return fmt.Errorf("console: create user: %w", err)
	}
	return nil
}

func (s *PostgresStore) DeleteUser(ctx context.Context, ownerID, userID string) error {
	if _, err := s.db.ExecContext(ctx,
		`DELETE FROM tract.console_users WHERE owner_id = $1 AND user_id = $2`, ownerID, userID); err != nil {
		return fmt.Errorf("console: delete user: %w", err)
	}
	return nil
}

func (s *PostgresStore) UserByEmail(ctx context.Context, email string) (*User, error) {
	var user User
	err := s.db.QueryRowContext(ctx, `
		SELECT `+userColumns+`
		FROM tract.console_users u
		WHERE lower(u.email) = $1`, email).Scan(userFields(&user)...)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrNoUser
	}
	if err != nil {
		return nil, fmt.Errorf("console: load user: %w", err)
	}
	return &user, nil
}

func (s *PostgresStore) Users(ctx context.Context, ownerID string) ([]*User, error) {
	rows, err := s.db.QueryContext(ctx, `
		SELECT `+userColumns+`
		FROM tract.console_users u
		WHERE u.owner_id = $1
		ORDER BY u.created_at, u.user_id`, ownerID)
	if err != nil {
		return nil, fmt.Errorf("console: list users: %w", err)
	}
	defer func() { _ = rows.Close() }()
	out := []*User{}
	for rows.Next() {
		var user User
		if err := rows.Scan(userFields(&user)...); err != nil {
			return nil, fmt.Errorf("console: list users: %w", err)
		}
		out = append(out, &user)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("console: list users: %w", err)
	}
	return out, nil
}

func (s *PostgresStore) UpdateUser(ctx context.Context, ownerID, userID string, change Update) (*Updated, error) {
	var user User
	updated := &Updated{User: &user}
	err := s.serialized(ctx, func(tx *sql.Tx) error {
		err := tx.QueryRowContext(ctx, `
			SELECT `+userColumns+`
			FROM tract.console_users u
			WHERE u.owner_id = $1 AND u.user_id = $2
			FOR UPDATE`, ownerID, userID).Scan(userFields(&user)...)
		if errors.Is(err, sql.ErrNoRows) {
			return ErrNoUser
		}
		if err != nil {
			return fmt.Errorf("console: load user: %w", err)
		}
		return updateLocked(ctx, tx, updated, change)
	})
	if err != nil {
		return nil, err
	}
	return updated, nil
}

// updateLocked changes a user whose row this transaction already holds.
func updateLocked(ctx context.Context, tx *sql.Tx, updated *Updated, change Update) (err error) {
	user := updated.User
	if change.ExpectHash != "" && change.ExpectHash != user.PasswordHash {
		return ErrWrongPassword
	}
	if change.removesOwner(user) {
		var owners int
		if err := tx.QueryRowContext(ctx, `
			SELECT COUNT(*) FROM tract.console_users
			WHERE owner_id = $1 AND role = 'owner' AND disabled_at IS NULL`, user.OwnerID).Scan(&owners); err != nil {
			return fmt.Errorf("console: count owners: %w", err)
		}
		if owners < 2 {
			return ErrLastOwner
		}
	}
	change.apply(user)
	if _, err := tx.ExecContext(ctx, `
		UPDATE tract.console_users
		SET name = $2, role = $3, password_hash = $4, disabled_at = $5, verified_at = $6, updated_at = $7
		WHERE user_id = $1`,
		user.ID, user.Name, string(user.Role), user.PasswordHash, user.DisabledAt, user.VerifiedAt, user.UpdatedAt); err != nil {
		return fmt.Errorf("console: update user: %w", err)
	}
	if change.endsSessions() {
		if _, err := tx.ExecContext(ctx, `DELETE FROM tract.console_sessions WHERE user_id = $1`, user.ID); err != nil {
			return fmt.Errorf("console: end sessions: %w", err)
		}
		// A link still in the mailbox would undo the new password.
		if _, err := tx.ExecContext(ctx,
			`DELETE FROM tract.console_links WHERE user_id = $1 AND purpose = 'reset'`, user.ID); err != nil {
			return fmt.Errorf("console: end links: %w", err)
		}
	}
	if change.endsAssistants() {
		if _, err := tx.ExecContext(ctx, `DELETE FROM tract.console_assistants WHERE user_id = $1`, user.ID); err != nil {
			return fmt.Errorf("console: end assistants: %w", err)
		}
	}
	if change.revokesKeys() {
		if updated.RevokedKeys, err = revokeKeys(ctx, tx, user.ID, change.At); err != nil {
			return fmt.Errorf("console: revoke keys: %w", err)
		}
	}
	return nil
}

func (s *PostgresStore) SaveLink(ctx context.Context, link *Link, now time.Time) error {
	return s.serialized(ctx, func(tx *sql.Tx) error {
		if _, err := tx.ExecContext(ctx, `
			DELETE FROM tract.console_links WHERE expires_at <= $1 OR (user_id = $2 AND purpose = $3)`,
			now, link.UserID, string(link.Purpose)); err != nil {
			return fmt.Errorf("console: replace link: %w", err)
		}
		if _, err := tx.ExecContext(ctx, `
			INSERT INTO tract.console_links (token_hash, user_id, purpose, expires_at)
			VALUES ($1, $2, $3, $4)`, link.TokenHash, link.UserID, string(link.Purpose), link.ExpiresAt); err != nil {
			return fmt.Errorf("console: save link: %w", err)
		}
		return nil
	})
}

func (s *PostgresStore) LinkExists(ctx context.Context, tokenHash string, purpose Purpose, now time.Time) error {
	var exists bool
	if err := s.db.QueryRowContext(ctx, `
		SELECT EXISTS (SELECT 1 FROM tract.console_links WHERE token_hash = $1 AND purpose = $2 AND expires_at > $3)`,
		tokenHash, string(purpose), now).Scan(&exists); err != nil {
		return fmt.Errorf("console: look for link: %w", err)
	}
	if !exists {
		return ErrLinkInvalid
	}
	return nil
}

func (s *PostgresStore) UseLink(ctx context.Context, tokenHash string, purpose Purpose, change Update) (*Updated, error) {
	var user User
	updated := &Updated{User: &user}
	err := s.serialized(ctx, func(tx *sql.Tx) error {
		err := tx.QueryRowContext(ctx, `
			WITH spent AS (
				DELETE FROM tract.console_links
				WHERE token_hash = $1 AND purpose = $2 AND expires_at > $3
				RETURNING user_id
			)
			SELECT `+userColumns+`
			FROM tract.console_users u
			JOIN spent ON spent.user_id = u.user_id
			WHERE u.disabled_at IS NULL
			FOR UPDATE OF u`, tokenHash, string(purpose), change.At).Scan(userFields(&user)...)
		if errors.Is(err, sql.ErrNoRows) {
			return ErrLinkInvalid
		}
		if err != nil {
			return fmt.Errorf("console: use link: %w", err)
		}
		change.provenOwner = user.VerifiedAt != nil
		return updateLocked(ctx, tx, updated, change)
	})
	if err != nil {
		return nil, err
	}
	return updated, nil
}

func revokeKeys(ctx context.Context, tx *sql.Tx, userID string, at time.Time) ([]string, error) {
	rows, err := tx.QueryContext(ctx, `
		UPDATE tract.api_keys SET is_revoked = TRUE, revoked_at = $2
		WHERE created_by = $1 AND NOT is_revoked
		RETURNING api_key_id`, userID, at)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	var ids []string
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			return nil, err
		}
		ids = append(ids, id)
	}
	return ids, rows.Err()
}

// OwnKey holds the user's row like CreateSession does. A change to the user waits for it
// and then finds the key; one that came first leaves nobody to own it.
func (s *PostgresStore) OwnKey(ctx context.Context, user *User, keyID string) error {
	res, err := s.db.ExecContext(ctx, `
		WITH creator AS (
			SELECT user_id FROM tract.console_users
			WHERE user_id = $1 AND role = $2 AND password_hash = $3 AND disabled_at IS NULL
			FOR SHARE
		)
		UPDATE tract.api_keys SET created_by = creator.user_id
		FROM creator
		WHERE api_key_id = $4`, user.ID, string(user.Role), user.PasswordHash, keyID)
	if err != nil {
		return fmt.Errorf("console: record who created a key: %w", err)
	}
	if n, err := res.RowsAffected(); err != nil {
		return fmt.Errorf("console: record who created a key: %w", err)
	} else if n == 0 {
		return ErrNoSession
	}
	return nil
}

// CreateSession holds the user's row while it inserts. A password change waits for it
// and then deletes the session; one that came first leaves nothing to insert from.
func (s *PostgresStore) CreateSession(ctx context.Context, session *Session, passwordHash string) error {
	res, err := s.db.ExecContext(ctx, `
		INSERT INTO tract.console_sessions (token_hash, user_id, csrf_token, created_at, expires_at)
		SELECT $1, u.user_id, $3, $4, $5
		FROM tract.console_users u
		WHERE u.user_id = $2 AND u.password_hash = $6 AND u.disabled_at IS NULL
		FOR SHARE`,
		session.TokenHash, session.UserID, session.CSRFToken, session.CreatedAt, session.ExpiresAt, passwordHash)
	if err != nil {
		return fmt.Errorf("console: create session: %w", err)
	}
	if n, err := res.RowsAffected(); err != nil {
		return fmt.Errorf("console: create session: %w", err)
	} else if n == 0 {
		return ErrInvalidCredentials
	}
	return nil
}

func (s *PostgresStore) Session(ctx context.Context, tokenHash string, now time.Time) (*Session, *User, error) {
	session, user := Session{TokenHash: tokenHash}, User{}
	fields := append([]any{&session.UserID, &session.CSRFToken, &session.ViaSSO, &session.CreatedAt, &session.ExpiresAt}, userFields(&user)...)
	err := s.db.QueryRowContext(ctx, `
		SELECT s.user_id, s.csrf_token, s.via_sso, s.created_at, s.expires_at, `+userColumns+`
		FROM tract.console_sessions s
		JOIN tract.console_users u ON u.user_id = s.user_id
		LEFT JOIN tract.console_sso c ON c.owner_id = u.owner_id
		WHERE s.token_hash = $1 AND s.expires_at > $2 AND u.disabled_at IS NULL
			AND (s.via_sso OR u.role = 'owner' OR c.required IS NOT TRUE)`, tokenHash, now).Scan(fields...)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil, ErrNoSession
	}
	if err != nil {
		return nil, nil, fmt.Errorf("console: load session: %w", err)
	}
	return &session, &user, nil
}

func (s *PostgresStore) RenewSession(ctx context.Context, tokenHash string, expiresAt time.Time) error {
	res, err := s.db.ExecContext(ctx,
		`UPDATE tract.console_sessions SET expires_at = $2 WHERE token_hash = $1`, tokenHash, expiresAt)
	if err != nil {
		return fmt.Errorf("console: renew session: %w", err)
	}
	if n, err := res.RowsAffected(); err != nil {
		return fmt.Errorf("console: renew session: %w", err)
	} else if n == 0 {
		return ErrNoSession
	}
	return nil
}

func (s *PostgresStore) DeleteSession(ctx context.Context, tokenHash string) error {
	if _, err := s.db.ExecContext(ctx, `DELETE FROM tract.console_sessions WHERE token_hash = $1`, tokenHash); err != nil {
		return fmt.Errorf("console: end session: %w", err)
	}
	return nil
}

func (s *PostgresStore) DeleteExpiredSessions(ctx context.Context, now time.Time) error {
	if _, err := s.db.ExecContext(ctx, `DELETE FROM tract.console_sessions WHERE expires_at <= $1`, now); err != nil {
		return fmt.Errorf("console: delete expired sessions: %w", err)
	}
	return nil
}
