package citizenid

import "testing"

func TestNormalize(t *testing.T) {
	got := Normalize(" ๑๒๓๔๕๖๗๘๙๐๑๒๓ ")
	want := "1234567890123"
	if got != want {
		t.Errorf("Normalize() = %q, want %q", got, want)
	}
}

func TestValidateChecksum(t *testing.T) {
	cases := []struct {
		id   string
		want bool
	}{
		{"1101700207366", true}, // valid Thai citizen ID checksum example
		{"1101700207367", false},
		{"12345", false},
	}
	for _, c := range cases {
		if got := ValidateChecksum(c.id); got != c.want {
			t.Errorf("ValidateChecksum(%q) = %v, want %v", c.id, got, c.want)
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
