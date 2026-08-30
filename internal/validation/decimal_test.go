package validation

import (
	"encoding/json"
	"testing"
)

func numberOf(s string) json.Number { return json.Number(s) }

func TestDecimal(t *testing.T) {
	cases := []struct {
		in     json.Number
		wantOK bool
	}{
		{numberOf("0"), true},
		{numberOf("100000.50"), true},
		{numberOf("999999999.99"), true},
		{numberOf("1000000000.00"), false},
		{numberOf("-1"), false},
		{numberOf("1.005"), false},
	}
	for _, c := range cases {
		_, ok := Decimal(c.in)
		if ok != c.wantOK {
			t.Errorf("Decimal(%v) ok = %v, want %v", c.in, ok, c.wantOK)
		}
	}
}

func TestOneOf(t *testing.T) {
	allowed := []string{"A", "B"}
	if !OneOf("A", allowed) {
		t.Error("expected A to be allowed")
	}
	if OneOf("C", allowed) {
		t.Error("expected C to be rejected")
	}
}
