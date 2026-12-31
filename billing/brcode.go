package billing

import (
	"errors"
	"fmt"
	"strings"
	"unicode"

	"golang.org/x/text/unicode/norm"
)

// PixReceiver is where the money of the plans goes: the operator's own Pix key. The payer's
// bank shows the name of the key's holder, so nothing here is a secret.
type PixReceiver struct {
	Key, Name, City string
}

// Check reports what is missing to receive.
func (p PixReceiver) Check() error {
	switch {
	case p.Key == "" || len(p.Key) > 77 || strings.ContainsFunc(p.Key, func(r rune) bool { return r <= ' ' || r > '~' }):
		return errors.New("the Pix key is missing or has characters it cannot have")
	case brText(p.Name, 25) == "" || brText(p.City, 15) == "":
		return errors.New("a Pix charge also needs the name and the city of the key's holder")
	}
	return nil
}

// BRCode is the text a bank reads as "copia e cola", or from a QR code: the key, the amount
// and an identifier of up to 25 letters and digits. It follows the Central Bank's manual for
// a static code, which needs no contract with anybody.
func (p PixReceiver) BRCode(id string, amountCents int64) string {
	code := brField("00", "01") +
		brField("26", brField("00", "br.gov.bcb.pix")+brField("01", p.Key)) +
		brField("52", "0000") + brField("53", "986") +
		brField("54", fmt.Sprintf("%d.%02d", amountCents/100, amountCents%100)) +
		brField("58", "BR") + brField("59", brText(p.Name, 25)) + brField("60", brText(p.City, 15)) +
		brField("62", brField("05", id)) + "6304"
	return code + fmt.Sprintf("%04X", crc16(code))
}

func brField(id, value string) string { return fmt.Sprintf("%s%02d%s", id, len(value), value) }

// brText leaves what every bank reads: no accents, and not longer than the field.
func brText(s string, limit int) string {
	var b strings.Builder
	for _, r := range norm.NFD.String(s) {
		if r >= ' ' && r <= '~' && !unicode.Is(unicode.Mn, r) {
			b.WriteRune(r)
		}
	}
	out := strings.Join(strings.Fields(b.String()), " ")
	return strings.TrimSpace(out[:min(len(out), limit)])
}

// crc16 is CRC-16/CCITT-FALSE, which ends every BR Code.
func crc16(s string) uint16 {
	crc := uint16(0xFFFF)
	for _, b := range []byte(s) {
		crc ^= uint16(b) << 8
		for range 8 {
			if crc&0x8000 != 0 {
				crc = crc<<1 ^ 0x1021
			} else {
				crc <<= 1
			}
		}
	}
	return crc
}
