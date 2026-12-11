package connectordocs

import (
	"strings"
	"testing"
)

func TestIdentitySummaryNamesOnlyIdentityFields(t *testing.T) {
	dir := t.TempDir()
	// A whole HR profile: only the identity keys may ever be named.
	write(t, dir, "_identity.json", `{
		"id": 1234567,
		"email": " alice@example.com ",
		"name": "Alice",
		"salary": 90000,
		"iban": "SE4550000000058398257466",
		"bank_account": "5000-123",
		"user_id": "",
		"username": "two\nlines",
		"login": "`+strings.Repeat("x", 121)+`",
		"handle": ["alice"],
		"uuid": null,
		"display_name": true,
		"employee": {"employee_id": "E-9", "full_name": "Alice Andersson", "pay_rate": 400, "bank": {"iban": "SE00"}},
		"nested": {"deep": {"id": "too-deep"}}
	}`)
	want := "id=1234567, employee.employee_id=E-9, email=alice@example.com, name=Alice, employee.full_name=Alice Andersson"
	got := IdentitySummary(dir)
	if got != want {
		t.Fatalf("summary = %q, want %q", got, want)
	}
	for _, secret := range []string{"salary", "90000", "iban", "SE45", "SE00", "bank", "5000-123", "pay", "400", "too-deep", "two", "xxx"} {
		if strings.Contains(got, secret) {
			t.Errorf("summary leaks %q: %s", secret, got)
		}
	}
}

func TestIdentitySummaryRanksCapsAndFormats(t *testing.T) {
	dir := t.TempDir()
	// Keys match case-insensitively; a long id keeps its digits; exactly 120
	// characters is still a value.
	write(t, dir, "_identity.json", `{"ID": 12345678901234567890, "Email": "a@b.c", "member_id": 12.5, "Login": "`+strings.Repeat("l", 120)+`"}`)
	if got, want := IdentitySummary(dir), "ID=12345678901234567890, member_id=12.5, Email=a@b.c, Login="+strings.Repeat("l", 120); got != want {
		t.Errorf("summary = %q, want %q", got, want)
	}
	// At most 8, the most identifying first.
	write(t, dir, "_identity.json", `{"first_name": "A", "last_name": "B", "name": "AB", "full_name": "A B", "display_name": "ab",
		"handle": "ab", "login": "ab1", "username": "ab2", "email": "a@b.c", "account_id": 7, "uuid": "u-1"}`)
	got := IdentitySummary(dir)
	if want := "account_id=7, uuid=u-1, email=a@b.c, handle=ab, login=ab1, username=ab2, display_name=ab, first_name=A"; got != want {
		t.Errorf("capped = %q, want %q", got, want)
	}
}

func TestIdentitySummaryEmpty(t *testing.T) {
	dir := t.TempDir()
	if got := IdentitySummary(dir); got != "" {
		t.Errorf("no file = %q", got)
	}
	for _, body := range []string{"not json", `["id", 1]`, `{"salary": 1, "team": {"lead": "x"}}`, `{"id": "", "email": "  "}`} {
		write(t, dir, "_identity.json", body)
		if got := IdentitySummary(dir); got != "" {
			t.Errorf("%s = %q", body, got)
		}
	}
}
