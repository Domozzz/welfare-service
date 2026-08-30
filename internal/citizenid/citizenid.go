package citizenid

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"strings"
)

var thaiDigits = map[rune]rune{
	'๐': '0', '๑': '1', '๒': '2', '๓': '3', '๔': '4',
	'๕': '5', '๖': '6', '๗': '7', '๘': '8', '๙': '9',
}

// Normalize converts Thai numerals to ASCII and strips whitespace.
func Normalize(raw string) string {
	var b strings.Builder
	for _, r := range raw {
		if ascii, ok := thaiDigits[r]; ok {
			b.WriteRune(ascii)
			continue
		}
		if r >= '0' && r <= '9' {
			b.WriteRune(r)
		}
	}
	return b.String()
}

// ValidateChecksum requires exactly 13 digits and a valid Thai citizen-ID checksum.
func ValidateChecksum(digits string) bool {
	if len(digits) != 13 {
		return false
	}
	sum := 0
	for i := 0; i < 12; i++ {
		d := int(digits[i] - '0')
		if d < 0 || d > 9 {
			return false
		}
		sum += d * (13 - i)
	}
	checkDigit := (11 - (sum % 11)) % 10
	last := int(digits[12] - '0')
	return checkDigit == last
}

func Hash(digits, pepper string) string {
	mac := hmac.New(sha256.New, []byte(pepper))
	mac.Write([]byte(digits))
	return hex.EncodeToString(mac.Sum(nil))
}

func Last4(digits string) string {
	if len(digits) < 4 {
		return digits
	}
	return digits[len(digits)-4:]
}
