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

// ValidateFormat requires exactly 13 digits. It deliberately does not verify
// the Thai citizen-ID check digit: admins cross-check the number against the
// uploaded ID card document during review, so a checksum gate here would
// only add friction without adding real fraud protection.
func ValidateFormat(digits string) bool {
	if len(digits) != 13 {
		return false
	}
	for i := 0; i < len(digits); i++ {
		if digits[i] < '0' || digits[i] > '9' {
			return false
		}
	}
	return true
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
