package push

import (
	"context"
	"crypto/aes"
	"crypto/cipher"
	"crypto/ecdh"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/hkdf"
	"crypto/rand"
	"crypto/sha256"
	"database/sql"
	"encoding/json"
	"io"
	"math/big"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func raw(t *testing.T, text string) []byte {
	t.Helper()
	out, err := b64.DecodeString(text)
	require.NoError(t, err)
	return out
}

// The example of RFC 8291, appendix A. A browser takes nothing that differs from it in one byte.
func TestSealIsTheStandard(t *testing.T) {
	once, err := ecdh.P256().NewPrivateKey(raw(t, "yfWPiYE-n46HLnH0KqZOF1fJJU3MYrct3AELtAQ-oRw"))
	require.NoError(t, err)
	got, err := sealWith([]byte("When I grow up, I want to be a watermelon"),
		"BCVxsr7N_eNgVRqvHtD0zTZsEc6-VV-JvLexhqUzORcxaOzi6-AYWXvTBHm4bjyPjs7Vd8pZGH6SRpkNtoIAiw4", "BTBZMqHH6r4Tts7J_aSIgg",
		once, raw(t, "DGv6ra1nlYgDCS1FRnbzlw"))
	require.NoError(t, err)
	assert.Equal(t, "DGv6ra1nlYgDCS1FRnbzlwAAEABBBP4z9KsN6nGRTbVYI_c7VJSPQTBtkgcy27mlmlMoZIIgDll6e3vCYLocInmYWAmS6TlzAC8wEqKK6PBru3jl7A_yl95bQpu6cVPTpK4Mqgkf1CXztLVBSt2Ks3oZwbuwXPXLWyouBWLVWGNWQexSgSxsj_Qulcy4a-fN", b64.EncodeToString(got))
}

// browser is somebody's phone: it has the keys, and opens what arrives.
type browser struct {
	key    *ecdh.PrivateKey
	secret []byte
	got    []Message
	heads  []http.Header
	status int
}

func newBrowser(t *testing.T) *browser {
	t.Helper()
	key, err := ecdh.P256().GenerateKey(rand.Reader)
	require.NoError(t, err)
	b := &browser{key: key, secret: make([]byte, 16), status: http.StatusCreated}
	_, _ = rand.Read(b.secret)
	return b
}

func (b *browser) at(endpoint string) (s Subscription) {
	s.Endpoint, s.Keys.P256dh, s.Keys.Auth = endpoint, b64.EncodeToString(b.key.PublicKey().Bytes()), b64.EncodeToString(b.secret)
	return s
}

func (b *browser) open(t *testing.T, body []byte) Message {
	t.Helper()
	salt, n := body[:16], int(body[20])
	theirs, err := ecdh.P256().NewPublicKey(body[21 : 21+n])
	require.NoError(t, err)
	shared, err := b.key.ECDH(theirs)
	require.NoError(t, err)
	ikm, _ := hkdf.Key(sha256.New, shared, b.secret, "WebPush: info\x00"+string(b.key.PublicKey().Bytes())+string(theirs.Bytes()), 32)
	key, _ := hkdf.Key(sha256.New, ikm, salt, "Content-Encoding: aes128gcm\x00", 16)
	nonce, _ := hkdf.Key(sha256.New, ikm, salt, "Content-Encoding: nonce\x00", 12)
	block, _ := aes.NewCipher(key)
	gcm, _ := cipher.NewGCM(block)
	plain, err := gcm.Open(nil, nonce, body[21+n:], nil)
	require.NoError(t, err)
	var m Message
	require.NoError(t, json.Unmarshal(plain[:len(plain)-1], &m))
	return m
}

func (b *browser) serve(t *testing.T) *httptest.Server {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		b.got, b.heads = append(b.got, b.open(t, body)), append(b.heads, r.Header.Clone())
		w.WriteHeader(b.status)
	}))
	t.Cleanup(srv.Close)
	return srv
}

func serviceFor(store Store, srv *httptest.Server) *Service {
	return NewService(store, Config{Contact: "https://tract.test/app/", Host: strings.TrimPrefix(srv.URL, "http://"), Client: srv.Client()})
}

func hello(money bool) Message {
	if money {
		return Message{Title: "2 casos", Body: "R$ 10,00", URL: "#/achados"}
	}
	return Message{Title: "2 casos", URL: "#/achados"}
}

func TestANoticeArrivesSealedAndSigned(t *testing.T) {
	ctx, phone := context.Background(), newBrowser(t)
	srv := phone.serve(t)
	s := serviceFor(NewMemoryStore(), srv)
	d, err := s.Add(ctx, "acct_a", "ana", "", true, phone.at(srv.URL+"/p/1"))
	require.NoError(t, err)
	assert.Equal(t, "Navegador", d.Name)
	require.NoError(t, s.Test(ctx, "ana", d.ID, hello))
	require.Len(t, phone.got, 1)
	assert.Equal(t, hello(true), phone.got[0])

	// The browser checks the signature with the key it was given when the person said yes.
	public, err := s.PublicKey(ctx)
	require.NoError(t, err)
	auth := phone.heads[0].Get("Authorization")
	token, k, ok := strings.Cut(strings.TrimPrefix(auth, "vapid t="), ", k=")
	require.True(t, ok)
	assert.Equal(t, public, k)
	parts := strings.Split(token, ".")
	require.Len(t, parts, 3)
	x, y := elliptic.Unmarshal(elliptic.P256(), raw(t, k)) //nolint:staticcheck // the plainest way to read the key back
	sum, sig := sha256.Sum256([]byte(parts[0]+"."+parts[1])), raw(t, parts[2])
	assert.True(t, ecdsa.Verify(&ecdsa.PublicKey{Curve: elliptic.P256(), X: x, Y: y}, sum[:], new(big.Int).SetBytes(sig[:32]), new(big.Int).SetBytes(sig[32:])))
	var claims map[string]any
	require.NoError(t, json.Unmarshal(raw(t, parts[1]), &claims))
	assert.Equal(t, srv.URL, claims["aud"])
	assert.Equal(t, "https://tract.test/app/", claims["sub"])
	assert.Equal(t, "aes128gcm", phone.heads[0].Get("Content-Encoding"))
	assert.Equal(t, "43200", phone.heads[0].Get("TTL"))
}

func testStore(t *testing.T, store Store, ana, bia string, disable func(user string)) {
	ctx, phone := context.Background(), newBrowser(t)
	srv := phone.serve(t)
	s := serviceFor(store, srv)
	one, err := s.Add(ctx, "acct_a", ana, "Celular", true, phone.at(srv.URL+"/p/1"))
	require.NoError(t, err)
	two, err := s.Add(ctx, "acct_b", bia, "Notebook", false, phone.at(srv.URL+"/p/2"))
	require.NoError(t, err)

	t.Run("each person has their own", func(t *testing.T) {
		mine, err := s.List(ctx, ana)
		require.NoError(t, err)
		require.Len(t, mine, 1)
		assert.Equal(t, one.ID, mine[0].ID)
		assert.ErrorIs(t, s.Remove(ctx, ana, two.ID), ErrNotFound)
		assert.ErrorIs(t, s.SetShowMoney(ctx, ana, two.ID, true), ErrNotFound)
		assert.ErrorIs(t, s.Test(ctx, ana, two.ID, hello), ErrNotFound)
	})

	t.Run("the day's notice goes once, to who is due", func(t *testing.T) {
		phone.got = nil
		for range 2 {
			_, err := s.Daily(ctx, "acct_a", "2027-01-04", hello)
			require.NoError(t, err)
		}
		assert.Equal(t, []Message{hello(true)}, phone.got)
		owners, err := s.Owners(ctx, "2027-01-04")
		require.NoError(t, err)
		assert.Contains(t, owners, "acct_b")
		assert.NotContains(t, owners, "acct_a")
		owners, err = s.Owners(ctx, "2027-01-05")
		require.NoError(t, err)
		assert.Contains(t, owners, "acct_a", "and again the next day")
	})

	t.Run("without amounts on a locked screen", func(t *testing.T) {
		phone.got = nil
		n, err := s.Daily(ctx, "acct_b", "2027-01-04", hello)
		require.NoError(t, err)
		assert.Equal(t, 1, n)
		assert.Equal(t, []Message{hello(false)}, phone.got)
		require.NoError(t, s.SetShowMoney(ctx, bia, two.ID, true))
		d, err := store.Get(ctx, bia, two.ID)
		require.NoError(t, err)
		assert.True(t, d.ShowMoney)
	})

	t.Run("what failed is tried again, and what ended is forgotten", func(t *testing.T) {
		phone.status = http.StatusServiceUnavailable
		_, err := s.Daily(ctx, "acct_a", "2027-01-05", hello)
		assert.ErrorIs(t, err, ErrRefused)
		assert.NotContains(t, err.Error(), "/p/1", "the address is a secret")
		phone.status = http.StatusCreated
		n, err := s.Daily(ctx, "acct_a", "2027-01-05", hello)
		require.NoError(t, err)
		assert.Equal(t, 1, n)
		phone.status = http.StatusGone
		assert.ErrorIs(t, s.Test(ctx, ana, one.ID, hello), ErrGone)
		mine, err := s.List(ctx, ana)
		require.NoError(t, err)
		assert.Empty(t, mine)
		phone.status = http.StatusCreated
	})

	t.Run("one browser belongs to who used it last", func(t *testing.T) {
		_, err := s.Add(ctx, "acct_a", ana, "O mesmo", true, phone.at(srv.URL+"/p/2"))
		require.NoError(t, err)
		theirs, err := s.List(ctx, bia)
		require.NoError(t, err)
		assert.Empty(t, theirs)
	})

	t.Run("who cannot sign in hears nothing", func(t *testing.T) {
		disable(ana)
		phone.got = nil
		n, err := s.Daily(ctx, "acct_a", "2027-01-09", hello)
		require.NoError(t, err)
		assert.Zero(t, n)
		assert.Empty(t, phone.got)
	})

	t.Run("a person has a limit", func(t *testing.T) {
		for i := range MaxPerPerson + 1 {
			_, err := s.Add(ctx, "acct_b", bia, "", true, phone.at(srv.URL+"/l/"+string(rune('a'+i))))
			if i < MaxPerPerson {
				require.NoError(t, err)
			} else {
				assert.ErrorIs(t, err, ErrLimit)
			}
		}
	})

	t.Run("the key is made once", func(t *testing.T) {
		first, err := s.PublicKey(ctx)
		require.NoError(t, err)
		second, err := serviceFor(store, srv).PublicKey(ctx)
		require.NoError(t, err)
		assert.Equal(t, first, second)
	})
}

func TestMemoryStore(t *testing.T) {
	gone := map[string]bool{}
	store := NewMemoryStore()
	store.Active = func(user string) bool { return !gone[user] }
	testStore(t, store, "ana", "bia", func(user string) { gone[user] = true })
}

func TestPostgresStore(t *testing.T) {
	dsn := os.Getenv("TRACT_TEST_POSTGRES_DSN")
	if dsn == "" {
		t.Skip("TRACT_TEST_POSTGRES_DSN is not set")
	}
	db, err := sql.Open("postgres", dsn)
	require.NoError(t, err)
	tag := time.Now().Format("150405.000000")
	ana, bia := "usr_ana"+tag, "usr_bia"+tag
	t.Cleanup(func() {
		defer func() { _ = db.Close() }()
		_, err := db.Exec(`DELETE FROM tract.console_users WHERE user_id IN ($1, $2)`, ana, bia)
		assert.NoError(t, err)
	})
	for user, owner := range map[string]string{ana: "acct_a", bia: "acct_b"} {
		_, err := db.Exec(`INSERT INTO tract.console_users (user_id, email, password_hash, role, owner_id) VALUES ($1, $1, 'x', 'viewer', $2)`, user, owner)
		require.NoError(t, err)
	}
	testStore(t, NewPostgresStore(db), ana, bia, func(user string) {
		_, err := db.Exec(`UPDATE tract.console_users SET disabled_at = now() WHERE user_id = $1`, user)
		require.NoError(t, err)
	})
}

// The address comes from a browser and this server calls it.
func TestOnlyTheCompaniesBehindTheBrowsers(t *testing.T) {
	s, phone := NewService(NewMemoryStore(), Config{}), newBrowser(t)
	for _, good := range []string{"https://fcm.googleapis.com/fcm/send/abc:def", "https://updates.push.services.mozilla.com/wpush/v2/x",
		"https://wns2-par02p.notify.windows.com/w/?token=x", "https://web.push.apple.com/Qx"} {
		_, err := s.Add(context.Background(), "acct_a", "ana", "", true, phone.at(good))
		assert.NoError(t, err, good)
	}
	for _, bad := range []string{"", "http://fcm.googleapis.com/x", "https://fcm.googleapis.com.evil.com/x", "https://evil.com/fcm.googleapis.com", "https://127.0.0.1/x",
		"https://push.apple.com.evil.com/", "https://evilpush.apple.com/", "https://fcm.googleapis.com:8443/x", "https://a@fcm.googleapis.com/x", "file:///etc/passwd"} {
		_, err := s.Add(context.Background(), "acct_a", "ana", "", true, phone.at(bad))
		assert.ErrorIs(t, err, ErrInvalid, bad)
	}
	broken := phone.at("https://fcm.googleapis.com/x")
	broken.Keys.P256dh = "AAAA"
	_, err := s.Add(context.Background(), "acct_a", "ana", "", true, broken)
	assert.ErrorIs(t, err, ErrInvalid)
}
