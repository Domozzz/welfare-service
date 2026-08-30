package validation

import (
	"encoding/json"
	"regexp"
)

var decimalPattern = regexp.MustCompile(`^\d{1,9}(\.\d{1,2})?$`)

// Decimal validates a non-negative amount, max 999999999.99, at most 2 decimal places.
func Decimal(raw json.Number) (string, bool) {
	s := string(raw)
	if !decimalPattern.MatchString(s) {
		return "", false
	}
	return s, true
}

func OneOf(value string, allowed []string) bool {
	for _, a := range allowed {
		if value == a {
			return true
		}
	}
	return false
}
