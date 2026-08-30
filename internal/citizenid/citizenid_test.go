package citizenid

import "testing"

func TestNormalize(t *testing.T) {
	got := Normalize(" ๑๒๓๔๕๖๗๘๙๐๑๒๓ ")
	want := "1234567890123"
	if got != want {
		t.Errorf("Normalize() = %q, want %q", got, want)
	}
}

func TestValidateFormat(t *testing.T) {
	cases := []struct {
		id   string
		want bool
	}{
		{"1101700207366", true},
		{"1101700207367", true},  // 13 digits is enough; the check digit is intentionally not verified
		{"12345", false},         // wrong length
		{"110170020736a", false}, // non-numeric
	}
	for _, c := range cases {
		if got := ValidateFormat(c.id); got != c.want {
			t.Errorf("ValidateFormat(%q) = %v, want %v", c.id, got, c.want)
		}
	}
}

func TestHashAndLast4(t *testing.T) {
	h1 := Hash("1101700207366", "pepper")
	h2 := Hash("1101700207366", "pepper")
	if h1 != h2 {
		t.Error("Hash must be deterministic for same input+pepper")
	}
	if Hash("1101700207366", "other-pepper") == h1 {
		t.Error("Hash must differ with different pepper")
	}
	if Last4("1101700207366") != "7366" {
		t.Errorf("Last4() = %q, want 7366", Last4("1101700207366"))
	}
}
