package consoleauth

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"fmt"
	"runtime"
	"time"

	"github.com/miguellzzz72-source/tract/billing"
	"github.com/miguellzzz72-source/tract/reconciliation"
	"golang.org/x/crypto/bcrypt"
)

// defaultHashCost takes about a quarter of a second, which a person does not notice
// and a list of guesses does.
const defaultHashCost = 12

// maxWorkWait is how long a password waits for its turn to be checked.
const maxWorkWait = 5 * time.Second

// Config adjusts the service. The zero value is what production uses.
type Config struct {
	Now      func() time.Time
	HashCost int
	// Seal and Open protect the second factors at rest. By default they are what protects
	// the provider credentials.
	Seal, Open func(string) (string, error)
	// SSO is what corporate sign-in needs. The zero value leaves it off.
	SSO SSOConfig
}

// Service signs people in and manages who they are.
type Service struct {
	store Store
	now   func() time.Time
	cost  int
	// decoy is the hash an unknown email is checked against, so that the answer takes
	// as long as it does for a known one.
	decoy   []byte
	compare func(hash, password []byte) error
	seal    func(string) (string, error)
	open    func(string) (string, error)
	sso     SSOConfig
	// maxUsers says how many active people an account may have. Nil, or a negative answer,
	// is no limit.
	maxUsers func(ctx context.Context, ownerID string) (int, error)
	// work has one place for each password hashed at the same time. Anybody can ask for
	// that without being signed in, so all of them together get half the processors.
	work     chan struct{}
	workWait time.Duration
}

// NewService builds the service on a store.
func NewService(store Store, cfg Config) (*Service, error) {
	s := &Service{store: store, now: cfg.Now, cost: cfg.HashCost, sso: cfg.SSO, compare: bcrypt.CompareHashAndPassword,
		work: make(chan struct{}, max(1, runtime.GOMAXPROCS(0)/2)), workWait: maxWorkWait}
	if s.now == nil {
		s.now = time.Now
	}
	if s.seal, s.open = cfg.Seal, cfg.Open; s.seal == nil || s.open == nil {
		s.seal, s.open = reconciliation.SealForStorage, reconciliation.OpenFromStorage
	}
	if s.cost == 0 {
		s.cost = defaultHashCost
	}
	decoy, err := bcrypt.GenerateFromPassword([]byte(rand.Text()), s.cost)
	if err != nil {
		return nil, fmt.Errorf("console: %w", err)
	}
	s.decoy = decoy
	return s, nil
}

// Active is a session in use, with who it belongs to.
type Active struct {
	// Token is the cookie's value. It is set by a login only.
	Token     string
	CSRFToken string
	ExpiresAt time.Time
	// Renewed says that ExpiresAt moved, so the cookie has to follow it.
	Renewed bool
	// ViaSSO says that the company's provider opened the session.
	ViaSSO bool
	User   *User
}

// SetupRequired reports whether the first user is still to be created.
func (s *Service) SetupRequired(ctx context.Context) (bool, error) {
	exists, err := s.store.HasUsers(ctx)
	return !exists && err == nil, err
}

// Bootstrap creates the first user, who is an owner of the operator's account. Whoever
// calls it must have checked the master key.
func (s *Service) Bootstrap(ctx context.Context, req NewUser) (*User, error) {
	// Checked before the password is hashed: this refusal must stay cheap.
	if pending, err := s.SetupRequired(ctx); err != nil {
		return nil, err
	} else if !pending {
		return nil, ErrAlreadySetUp
	}
	req.Role = RoleOwner
	user, err := s.newUser(ctx, DefaultOwner, req)
	if err != nil {
		return nil, err
	}
	if err := s.store.CreateFirstUser(ctx, user); err != nil {
		return nil, err
	}
	return user, nil
}

// Login opens a session for somebody without a second factor.
func (s *Service) Login(ctx context.Context, email, password string) (*Active, error) {
	return s.LoginWithCode(ctx, email, password, "")
}

// LoginWithCode opens a session. A wrong email or password is ErrInvalidCredentials. Only
// whoever has the right password learns that a code is missing or wrong.
func (s *Service) LoginWithCode(ctx context.Context, email, password, code string) (*Active, error) {
	hash := s.decoy
	var user *User
	if email = billing.NormalizeEmail(email); billing.ValidEmail(email) {
		found, err := s.store.UserByEmail(ctx, email)
		if err != nil && !errors.Is(err, ErrNoUser) {
			return nil, err
		}
		if found != nil {
			user = found
			// Without a password the decoy is compared, so that this takes as long too.
			if found.HasPassword() {
				hash = []byte(found.PasswordHash)
			}
		}
	}
	matches, err := s.matches(ctx, hash, password)
	if err != nil {
		return nil, err
	}
	if user == nil || user.DisabledAt != nil || !matches {
		return nil, ErrInvalidCredentials
	}
	if refused, err := s.refusesPassword(ctx, user); err != nil {
		return nil, err
	} else if refused {
		return nil, ErrSSORequired
	}
	if err := s.checkSecondFactor(ctx, user, code); err != nil {
		return nil, err
	}

	now := s.now().UTC()
	if err := s.store.DeleteExpiredSessions(ctx, now); err != nil {
		return nil, err
	}
	token := newToken()
	session := &Session{
		TokenHash: hashToken(token), UserID: user.ID, CSRFToken: newToken(),
		CreatedAt: now, ExpiresAt: now.Add(SessionIdle),
	}
	if err := s.store.CreateSession(ctx, session, user.PasswordHash); err != nil {
		return nil, err
	}
	return &Active{Token: token, CSRFToken: session.CSRFToken, ExpiresAt: session.ExpiresAt, User: user}, nil
}

// Resolve finds the session a cookie stands for and keeps it alive.
func (s *Service) Resolve(ctx context.Context, token string) (*Active, error) {
	now := s.now().UTC()
	hash := hashToken(token)
	session, user, err := s.store.Session(ctx, hash, now)
	if err != nil {
		return nil, err
	}
	active := &Active{CSRFToken: session.CSRFToken, ExpiresAt: session.ExpiresAt, ViaSSO: session.ViaSSO, User: user}
	expires, longest := now.Add(SessionIdle), SessionMax
	if session.ViaSSO {
		longest = SSOSessionMax
	}
	if limit := session.CreatedAt.Add(longest); expires.After(limit) {
		expires = limit
	}
	if expires.Sub(session.ExpiresAt) >= renewAfter {
		if err := s.store.RenewSession(ctx, hash, expires); err != nil {
			return nil, err
		}
		active.ExpiresAt, active.Renewed = expires, true
	}
	return active, nil
}

// Logout ends one session. A session that is already gone is not an error.
func (s *Service) Logout(ctx context.Context, token string) error {
	return s.store.DeleteSession(ctx, hashToken(token))
}

// ChangePassword replaces a person's own password and ends all their sessions.
func (s *Service) ChangePassword(ctx context.Context, user *User, current, next string) error {
	stored, err := s.confirmPassword(ctx, user, current)
	if err != nil {
		return err
	}
	hash, err := s.hash(ctx, next)
	if err != nil {
		return err
	}
	_, err = s.store.UpdateUser(ctx, stored.OwnerID, stored.ID,
		Update{PasswordHash: &hash, ExpectHash: stored.PasswordHash, At: s.now().UTC()})
	return err
}

// Users lists the people of one account.
func (s *Service) Users(ctx context.Context, ownerID string) ([]*User, error) {
	return s.store.Users(ctx, ownerID)
}

// LimitUsers sets how many active people an account may have. Whoever is there stays.
func (s *Service) LimitUsers(most func(ctx context.Context, ownerID string) (int, error)) {
	s.maxUsers = most
}

// hasRoom answers ErrUserLimit when the account has all the active people it may have.
// returning is who is being let in again, if anybody.
func (s *Service) hasRoom(ctx context.Context, ownerID, returning string) error {
	if s.maxUsers == nil {
		return nil
	}
	most, err := s.maxUsers(ctx, ownerID)
	if err != nil || most < 0 {
		return err
	}
	people, err := s.store.Users(ctx, ownerID)
	if err != nil {
		return err
	}
	active := 0
	for _, person := range people {
		if person.DisabledAt == nil {
			if person.ID == returning {
				return nil
			}
			active++
		}
	}
	if active >= most {
		return fmt.Errorf("%w: users: %d", ErrUserLimit, most)
	}
	return nil
}

// CreateUser adds a person to an account.
func (s *Service) CreateUser(ctx context.Context, ownerID string, req NewUser) (*User, error) {
	if err := s.hasRoom(ctx, ownerID, ""); err != nil {
		return nil, err
	}
	user, err := s.newUser(ctx, ownerID, req)
	if err != nil {
		return nil, err
	}
	if err := s.store.CreateUser(ctx, user); err != nil {
		return nil, err
	}
	return user, nil
}

// UndoCreate removes a user that was just created, when the rest of a signup failed.
func (s *Service) UndoCreate(ctx context.Context, user *User) error {
	return s.store.DeleteUser(ctx, user.OwnerID, user.ID)
}

// OwnKey records that a signed-in person created an API key, so that the key is revoked
// when they lose their access. On any error the key must not be handed out: ErrNoSession
// means the access was lost while the key was being created.
func (s *Service) OwnKey(ctx context.Context, user *User, keyID string) error {
	return s.store.OwnKey(ctx, user, keyID)
}

// UpdateUser changes a person of an account.
func (s *Service) UpdateUser(ctx context.Context, ownerID, userID string, change UserChange) (*Updated, error) {
	update := Update{Role: change.Role, Disabled: change.Disabled, At: s.now().UTC()}
	if change.Role != nil && !change.Role.valid() {
		return nil, errUnknownRole
	}
	if change.Disabled != nil && !*change.Disabled {
		if err := s.hasRoom(ctx, ownerID, userID); err != nil {
			return nil, err
		}
	}
	if change.Name != nil {
		name, err := validateName(*change.Name)
		if err != nil {
			return nil, err
		}
		update.Name = &name
	}
	if change.Password != nil {
		hash, err := s.hash(ctx, *change.Password)
		if err != nil {
			return nil, err
		}
		update.PasswordHash = &hash
	}
	return s.store.UpdateUser(ctx, ownerID, userID, update)
}

var errUnknownRole = fmt.Errorf("%w: role must be owner, finance or viewer", ErrInvalidUser)

func (s *Service) newUser(ctx context.Context, ownerID string, req NewUser) (*User, error) {
	email, err := validateEmail(req.Email)
	if err != nil {
		return nil, err
	}
	name, err := validateName(req.Name)
	if err != nil {
		return nil, err
	}
	if !req.Role.valid() {
		return nil, errUnknownRole
	}
	hash := noPasswordTag + newToken()
	if req.Password != "" || !s.takesNoPassword(ctx, ownerID) {
		if hash, err = s.hash(ctx, req.Password); err != nil {
			return nil, err
		}
	}
	now := s.now().UTC()
	return &User{
		ID: "usr_" + rand.Text(), Email: email, Name: name, Role: req.Role, OwnerID: ownerID,
		PasswordHash: hash, CreatedAt: now, UpdatedAt: now,
	}, nil
}

// startWork waits for a place to hash a password in, and returns what frees it.
func (s *Service) startWork(ctx context.Context) (func(), error) {
	ctx, cancel := context.WithTimeout(ctx, s.workWait)
	defer cancel()
	select {
	case s.work <- struct{}{}:
		return func() { <-s.work }, nil
	case <-ctx.Done():
		return nil, ErrBusy
	}
}

func (s *Service) hash(ctx context.Context, password string) (string, error) {
	if err := validatePassword(password); err != nil {
		return "", err
	}
	done, err := s.startWork(ctx)
	if err != nil {
		return "", err
	}
	defer done()
	hash, err := bcrypt.GenerateFromPassword([]byte(password), s.cost)
	if err != nil {
		return "", fmt.Errorf("console: hash password: %w", err)
	}
	return string(hash), nil
}

// matches always pays for the comparison. bcrypt ignores what comes after its limit, so
// a longer password is refused afterwards.
func (s *Service) matches(ctx context.Context, hash []byte, password string) (bool, error) {
	done, err := s.startWork(ctx)
	if err != nil {
		return false, err
	}
	defer done()
	err = s.compare(hash, []byte(password))
	return err == nil && len(password) <= MaxPasswordBytes, nil
}

// newToken returns 256 random bits. crypto/rand does not fail: it stops the process.
func newToken() string {
	var b [32]byte
	_, _ = rand.Read(b[:])
	return base64.RawURLEncoding.EncodeToString(b[:])
}

// hashToken is a plain SHA-256: the token is random, so there is nothing to guess.
func hashToken(token string) string {
	sum := sha256.Sum256([]byte(token))
	return hex.EncodeToString(sum[:])
}
