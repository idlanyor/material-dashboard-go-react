package mail

import (
	"bytes"
	"context"
	"log/slog"
	"strings"
	"testing"
)

func TestSMTPRejectsBadAddresses(t *testing.T) {
	s := SMTP{Host: "127.0.0.1", Port: 1, From: "admin@jsonapi.com"}
	for _, to := range []string{"", "not-an-address", "a@b.co\r\nBcc: x@y.z"} {
		if err := s.SendPasswordReset(context.Background(), to, "http://x"); err == nil ||
			!strings.Contains(err.Error(), "invalid recipient") {
			t.Errorf("%q: got %v", to, err)
		}
	}
	bad := SMTP{Host: "127.0.0.1", Port: 1, From: "nope"}
	if err := bad.SendPasswordReset(context.Background(), "a@b.co", "http://x"); err == nil ||
		!strings.Contains(err.Error(), "MAIL_FROM") {
		t.Errorf("bad MAIL_FROM: got %v", err)
	}
}

// The reset link lets anyone reset the password, so it may only appear in the
// log when ShowLinks is on (APP_ENV=development).
func TestLogMailerHidesLinkByDefault(t *testing.T) {
	var buf bytes.Buffer
	prev := slog.Default()
	slog.SetDefault(slog.New(slog.NewTextHandler(&buf, nil)))
	defer slog.SetDefault(prev)

	const link = "http://localhost:5173/auth/reset-password?token=SECRET123"
	_ = Log{}.SendPasswordReset(context.Background(), "a@b.co", link)
	if strings.Contains(buf.String(), "SECRET123") {
		t.Fatal("link logged while ShowLinks is false")
	}
	buf.Reset()
	_ = Log{ShowLinks: true}.SendPasswordReset(context.Background(), "a@b.co", link)
	if !strings.Contains(buf.String(), "SECRET123") {
		t.Fatal("link not logged while ShowLinks is true")
	}
}

func TestDomainOf(t *testing.T) {
	if got := domainOf("admin@jsonapi.com"); got != "jsonapi.com" {
		t.Errorf("got %q", got)
	}
	if got := domainOf("nodomain"); got != "localhost" {
		t.Errorf("got %q", got)
	}
}
