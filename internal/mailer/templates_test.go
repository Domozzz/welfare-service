package mailer

import (
	"regexp"
	"strings"
	"testing"
)

var sixDigits = regexp.MustCompile(`\d{6}`)

// The OTP email is scraped by tests (and, in spirit, by mail clients) via a
// plain \d{6} search. If the branded shell ever reintroduces a color or size
// that happens to render as six bare digits (e.g. a hex color like #172033),
// that scrape would silently grab the wrong "code". Guard against it here.
func TestOTPEmail_OnlyCodeMatchesSixDigits(t *testing.T) {
	code := "483920"
	subject, body := OTPEmail(code)

	if subject == "" {
		t.Fatal("expected non-empty subject")
	}
	if !strings.Contains(body, code) {
		t.Fatalf("body does not contain the OTP code: %s", body)
	}
	for _, match := range sixDigits.FindAllString(body, -1) {
		if match != code {
			t.Fatalf("found an unrelated 6-digit run %q that a naive scrape would confuse for the OTP code %q", match, code)
		}
	}
}

func TestApprovedEmail_ContainsNameAndApplicationNo(t *testing.T) {
	subject, body := ApprovedEmail("สมชาย", "WF2026ABCD")

	if subject == "" {
		t.Fatal("expected non-empty subject")
	}
	if !strings.Contains(body, "สมชาย") || !strings.Contains(body, "WF2026ABCD") {
		t.Fatalf("body missing name or application number: %s", body)
	}
}

// User-controlled fields must be escaped before landing in HTML: a citizen's
// name field is exactly the kind of place someone could try to plant markup.
func TestApprovedEmail_EscapesUserInput(t *testing.T) {
	_, body := ApprovedEmail(`<script>alert(1)</script>`, "WF1")
	if strings.Contains(body, "<script>") {
		t.Fatalf("expected firstName to be HTML-escaped, got: %s", body)
	}
}

func TestRejectedEmail_IncludesNoteWhenPresent(t *testing.T) {
	subject, body := RejectedEmail("สมชาย", "WF2026ABCD", "เอกสารไม่ครบ")
	if subject == "" {
		t.Fatal("expected non-empty subject")
	}
	if !strings.Contains(body, "เอกสารไม่ครบ") {
		t.Fatalf("expected body to include the review note, got: %s", body)
	}
}

func TestRejectedEmail_OmitsNoteBlockWhenEmpty(t *testing.T) {
	_, withNote := RejectedEmail("สมชาย", "WF1", "some note")
	_, withoutNote := RejectedEmail("สมชาย", "WF1", "")
	if len(withoutNote) >= len(withNote) {
		t.Fatalf("expected empty-note email to be shorter (no note block) than the one with a note")
	}
}

// Same scrape-safety concern as the OTP email: the note is admin-authored
// free text, so make sure a note that happens to contain 6 digits (e.g. a
// citizen ID) can't be mistaken for anything the worker parses back out.
func TestRejectedEmail_EscapesUserInput(t *testing.T) {
	_, body := RejectedEmail(`<b>x</b>`, "WF1", `<script>alert(1)</script>`)
	if strings.Contains(body, "<script>") || strings.Contains(body, "<b>x</b>") {
		t.Fatalf("expected firstName and note to be HTML-escaped, got: %s", body)
	}
}
