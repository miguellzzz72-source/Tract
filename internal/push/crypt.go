package push

// The two standards a browser asks for. RFC 8291 seals the message, so that the company that
// carries it to the phone cannot read it. RFC 8292 signs who sent it.

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/ecdh"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/hkdf"
	"crypto/rand"
	"crypto/sha256"
	"crypto/x509"
	"encoding/base64"
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"time"
)

var b64 = base64.RawURLEncoding

// recordSize is what the header declares. A message has to fit in one record.
const recordSize = 4096

// seal encrypts a message for one browser, with a key and a salt used once.
func seal(message []byte, browserKey, auth string) ([]byte, error) {
	once, err := ecdh.P256().GenerateKey(rand.Reader)
	if err != nil {
		return nil, err
	}
	salt := make([]byte, 16)
	if _, err := rand.Read(salt); err != nil {
		return nil, err
	}
	return sealWith(message, browserKey, auth, once, salt)
}

func sealWith(message []byte, browserKey, auth string, once *ecdh.PrivateKey, salt []byte) ([]byte, error) {
	theirs, secret, err := readKeys(browserKey, auth)
	if err != nil {
		return nil, err
	}
	if len(message) > recordSize-17 {
		return nil, errors.New("the message does not fit in a notice")
	}
	shared, err := once.ECDH(theirs)
	if err != nil {
		return nil, err
	}
	mine := once.PublicKey().Bytes()
	ikm, err := hkdf.Key(sha256.New, shared, secret, "WebPush: info\x00"+string(theirs.Bytes())+string(mine), 32)
	if err != nil {
		return nil, err
	}
	key, err := hkdf.Key(sha256.New, ikm, salt, "Content-Encoding: aes128gcm\x00", 16)
	if err != nil {
		return nil, err
	}
	nonce, err := hkdf.Key(sha256.New, ikm, salt, "Content-Encoding: nonce\x00", 12)
	if err != nil {
		return nil, err
	}
	block, err := aes.NewCipher(key)
	if err != nil {
		return nil, err
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return nil, err
	}
	out := append([]byte{}, salt...)
	out = binary.BigEndian.AppendUint32(out, recordSize)
	out = append(append(out, byte(len(mine))), mine...)
	// 2 marks the last record.
	return gcm.Seal(out, nonce, append(append([]byte{}, message...), 2), nil), nil
}

// readKeys checks what the browser gave: its public key and a secret of 16 bytes.
func readKeys(browserKey, auth string) (*ecdh.PublicKey, []byte, error) {
	point, err := b64.DecodeString(browserKey)
	if err != nil {
		return nil, nil, fmt.Errorf("%w: p256dh", ErrInvalid)
	}
	theirs, err := ecdh.P256().NewPublicKey(point)
	if err != nil {
		return nil, nil, fmt.Errorf("%w: p256dh", ErrInvalid)
	}
	secret, err := b64.DecodeString(auth)
	if err != nil || len(secret) != 16 {
		return nil, nil, fmt.Errorf("%w: auth", ErrInvalid)
	}
	return theirs, secret, nil
}

// newKey makes the key that says who sends, as text to keep.
func newKey() (string, error) {
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		return "", err
	}
	der, err := x509.MarshalPKCS8PrivateKey(key)
	return b64.EncodeToString(der), err
}

// signer is that key, ready to use.
type signer struct {
	key    *ecdsa.PrivateKey
	public string // as the browser wants it
}

func openKey(text string) (*signer, error) {
	der, err := b64.DecodeString(text)
	if err != nil {
		return nil, err
	}
	any, err := x509.ParsePKCS8PrivateKey(der)
	if err != nil {
		return nil, err
	}
	key, ok := any.(*ecdsa.PrivateKey)
	if !ok {
		return nil, errors.New("the key is of another kind")
	}
	public, err := key.PublicKey.ECDH()
	if err != nil {
		return nil, err
	}
	return &signer{key, b64.EncodeToString(public.Bytes())}, nil
}

// header is the Authorization of a request to one of the companies, good for 12 hours.
func (s *signer) header(audience, contact string, now time.Time) (string, error) {
	claims, err := json.Marshal(map[string]any{"aud": audience, "exp": now.Add(12 * time.Hour).Unix(), "sub": contact})
	if err != nil {
		return "", err
	}
	token := b64.EncodeToString([]byte(`{"typ":"JWT","alg":"ES256"}`)) + "." + b64.EncodeToString(claims)
	sum := sha256.Sum256([]byte(token))
	r, v, err := ecdsa.Sign(rand.Reader, s.key, sum[:])
	if err != nil {
		return "", err
	}
	signature := make([]byte, 64)
	r.FillBytes(signature[:32])
	v.FillBytes(signature[32:])
	return "vapid t=" + token + "." + b64.EncodeToString(signature) + ", k=" + s.public, nil
}
