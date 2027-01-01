package pdftext

import (
	"bytes"
	"crypto/aes"
	"crypto/cipher"
	"crypto/md5" // #nosec G501 -- the format asks for it
	"crypto/rc4" // #nosec G503 -- the format asks for it
	"crypto/sha256"
	"crypto/sha512"
	"encoding/binary"
)

// Many banks lock their statements against copying and printing. Such a file is encrypted
// with an empty password, and every reader opens it without asking. Only that password is
// tried here: a file with a real one is the customer's to unlock.

type crypt struct {
	key []byte
	aes bool
	// whole is set when every stream uses the same key, as in the newest version.
	whole bool
	none  bool
}

var padding = []byte("\x28\xBF\x4E\x5E\x4E\x75\x8A\x41\x64\x00\x4E\x56\xFF\xFA\x01\x08\x2E\x2E\x00\xB6\xD0\x68\x3E\x80\x2F\x0C\xA9\xFE\x64\x53\x69\x7A")

func newCrypt(d *document, enc dict) (*crypt, error) {
	version, revision := d.integer(enc["V"]), d.integer(enc["R"])
	owner, _ := d.resolve(enc["O"]).(string)
	user, _ := d.resolve(enc["U"]).(string)
	if d.resolve(enc["Filter"]) != name("Standard") || len(owner) < 32 || len(user) < 32 {
		return nil, ErrPassword
	}
	c := &crypt{}
	size := 5
	switch version {
	case 1:
	case 2, 3:
		if n := d.integer(enc["Length"]); n >= 40 && n <= 128 {
			size = n / 8
		}
	case 4, 5:
		size = 16
		filter := d.resolve(enc["StmF"])
		if filter == nil || filter == name("Identity") {
			c.none = true
			return c, nil
		}
		how, _ := filter.(name)
		switch d.resolve(d.dict(d.dict(enc["CF"])[how])["CFM"]) {
		case name("AESV2"), name("AESV3"):
			c.aes = true
		case name("V2"):
		default:
			return nil, ErrPassword
		}
	default:
		return nil, ErrPassword
	}
	if version == 5 {
		return c, c.unlockNew(d, enc, user, revision)
	}

	hash := md5.New() // #nosec G401
	hash.Write(padding)
	hash.Write([]byte(owner[:32]))
	permissions := make([]byte, 4)
	binary.LittleEndian.PutUint32(permissions, uint32(int64(d.number(enc["P"], 0)))) // #nosec G115 -- a bit field
	hash.Write(permissions)
	id := ""
	if ids := d.list(d.trailer["ID"]); len(ids) > 0 {
		id, _ = d.resolve(ids[0]).(string)
	}
	hash.Write([]byte(id))
	if open, isSet := d.resolve(enc["EncryptMetadata"]).(bool); revision >= 4 && isSet && !open {
		hash.Write([]byte{0xFF, 0xFF, 0xFF, 0xFF})
	}
	key := hash.Sum(nil)
	if revision >= 3 {
		for range 50 {
			sum := md5.Sum(key[:size]) // #nosec G401
			key = sum[:]
		}
	}
	c.key = key[:size]

	// The file says what the right key makes of a known text.
	want, got := []byte(user[:32]), bytes.Clone(padding)
	if revision >= 3 {
		sum := md5.Sum(append(bytes.Clone(padding), id...)) // #nosec G401
		got, want = sum[:], want[:16]
		for i := range 20 {
			step := bytes.Clone(c.key)
			for j := range step {
				step[j] ^= byte(i)
			}
			rc4Apply(step, got)
		}
	} else {
		rc4Apply(c.key, got)
	}
	if !bytes.Equal(got, want) {
		return nil, ErrPassword
	}
	return c, nil
}

func rc4Apply(key, data []byte) {
	if r, err := rc4.NewCipher(key); err == nil { // #nosec G405
		r.XORKeyStream(data, data)
	}
}

// unlockNew is for version 5, where the key is in the file, locked with the password.
func (c *crypt) unlockNew(d *document, enc dict, user string, revision int) error {
	locked, _ := d.resolve(enc["UE"]).(string)
	if len(user) < 48 || len(locked) < 32 {
		return ErrPassword
	}
	hash := func(salt string) []byte {
		sum := sha256.Sum256([]byte(salt))
		if revision < 6 {
			return sum[:]
		}
		return hardHash(sum[:])
	}
	if !bytes.Equal(hash(user[32:40]), []byte(user[:32])) {
		return ErrPassword
	}
	block, err := aes.NewCipher(hash(user[40:48]))
	if err != nil {
		return ErrPassword
	}
	c.key, c.whole = []byte(locked[:32]), true
	cipher.NewCBCDecrypter(block, make([]byte, aes.BlockSize)).CryptBlocks(c.key, c.key)
	return nil
}

// hardHash is algorithm 2.B of ISO 32000-2, for an empty password.
func hardHash(key []byte) []byte {
	for round := 0; ; round++ {
		data := bytes.Repeat(key, 64)
		block, err := aes.NewCipher(key[:16])
		if err != nil {
			return nil
		}
		cipher.NewCBCEncrypter(block, key[16:32]).CryptBlocks(data, data)
		rest := 0
		for _, b := range data[:16] {
			rest += int(b)
		}
		switch rest % 3 {
		case 0:
			sum := sha256.Sum256(data)
			key = sum[:]
		case 1:
			sum := sha512.Sum384(data)
			key = sum[:]
		default:
			sum := sha512.Sum512(data)
			key = sum[:]
		}
		if round >= 63 && int(data[len(data)-1]) <= round-32 {
			return key[:32]
		}
	}
}

func (c *crypt) open(id ref, data []byte) ([]byte, error) {
	if c.none {
		return data, nil
	}
	key := c.key
	if !c.whole {
		salted := append(bytes.Clone(key), byte(id.num), byte(id.num>>8), byte(id.num>>16), byte(id.gen), byte(id.gen>>8))
		if c.aes {
			salted = append(salted, "sAlT"...)
		}
		sum := md5.Sum(salted) // #nosec G401
		key = sum[:min(16, len(c.key)+5)]
	}
	if !c.aes {
		out := bytes.Clone(data)
		rc4Apply(key, out)
		return out, nil
	}
	if len(data) < 2*aes.BlockSize {
		return nil, nil
	}
	block, err := aes.NewCipher(key)
	if err != nil {
		return nil, ErrInvalid
	}
	body := bytes.Clone(data[aes.BlockSize : len(data)-len(data)%aes.BlockSize])
	cipher.NewCBCDecrypter(block, data[:aes.BlockSize]).CryptBlocks(body, body)
	if pad := int(body[len(body)-1]); pad > 0 && pad <= aes.BlockSize {
		body = body[:len(body)-pad]
	}
	return body, nil
}
