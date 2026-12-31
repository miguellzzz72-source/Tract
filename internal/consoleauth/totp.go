package consoleauth

import (
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha1" //nolint:gosec // RFC 6238: what every authenticator app computes.
	"crypto/subtle"
	"encoding/base32"
	"encoding/binary"
	"fmt"
	"net/url"
	"strings"
	"time"
)

// Time-based codes as in RFC 6238, with the parameters every authenticator app supports.
const (
	totpPeriod = 30 * time.Second
	totpDigits = 6
	// totpSkew accepts the code before and after the current one, for a phone whose clock
	// is off and for the seconds it takes to type.
	totpSkew = 1
)

var base32Plain = base32.StdEncoding.WithPadding(base32.NoPadding)

// newTOTPSecret returns 160 random bits, the size the RFC recommends.
func newTOTPSecret() string {
	var b [20]byte
	_, _ = rand.Read(b[:])
	return base32Plain.EncodeToString(b[:])
}

func totpURL(email, secret string) string {
	q := url.Values{"secret": {secret}, "issuer": {"Tract"}}
	return "otpauth://totp/" + url.PathEscape("Tract:"+email) + "?" + q.Encode()
}

func totpCode(key []byte, step int64) string {
	var counter [8]byte
	binary.BigEndian.PutUint64(counter[:], uint64(step)) //nolint:gosec // a step is never negative
	mac := hmac.New(sha1.New, key)
	mac.Write(counter[:])
	sum := mac.Sum(nil)
	at := sum[len(sum)-1] & 0x0f
	n := binary.BigEndian.Uint32(sum[at:at+4]) & 0x7fffffff
	return fmt.Sprintf("%0*d", totpDigits, n%1_000_000)
}

// matchTOTP finds the step a code belongs to. Every accepted step is compared, so the time
// it takes says nothing about the code.
func matchTOTP(secret, code string, now time.Time) (step int64, ok bool, err error) {
	key, err := base32Plain.DecodeString(secret)
	if err != nil {
		return 0, false, fmt.Errorf("console: the stored second factor is unreadable: %w", err)
	}
	current := now.Unix() / int64(totpPeriod/time.Second)
	for s := current - totpSkew; s <= current+totpSkew; s++ {
		if subtle.ConstantTimeCompare([]byte(totpCode(key, s)), []byte(code)) == 1 {
			step, ok = s, true
		}
	}
	return step, ok, nil
}

const (
	recoveryCodes   = 10
	recoveryCodeLen = 16 // 80 bits, so that a copy of the hashes gives nothing away
)

func newRecoveryCode() string {
	var b [10]byte
	_, _ = rand.Read(b[:])
	s := strings.ToLower(base32Plain.EncodeToString(b[:]))
	return s[:4] + "-" + s[4:8] + "-" + s[8:12] + "-" + s[12:]
}

// plainCode takes out what people and apps put in to make a code readable.
func plainCode(code string) string {
	return strings.ToLower(strings.Map(func(r rune) rune {
		if r == '-' || r == ' ' {
			return -1
		}
		return r
	}, code))
}
