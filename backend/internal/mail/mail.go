// Package mail sends the password-reset e-mail.
package mail

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"html"
	"log/slog"
	"mime"
	netmail "net/mail"
	"net/smtp"
	"strconv"
	"strings"
	"time"
)

// Mailer sends the password-reset link to one address.
type Mailer interface {
	SendPasswordReset(ctx context.Context, to, link string) error
}

// SMTP sends mail through an SMTP server (Mailtrap by default). The
// connection is upgraded with STARTTLS when the server offers it, which
// net/smtp requires before it sends a password to a remote host.
type SMTP struct {
	Host, User, Password, From string
	Port                       int
}

func (s SMTP) SendPasswordReset(_ context.Context, to, link string) error {
	addr, err := netmail.ParseAddress(to)
	if err != nil || strings.ContainsAny(to, "\r\n") {
		return errors.New("invalid recipient address")
	}
	from, err := netmail.ParseAddress(s.From)
	if err != nil {
		return fmt.Errorf("invalid MAIL_FROM: %w", err)
	}

	body := "<p>You requested to change your password. If this request was not made by you please contact us. " +
		"Access <a href=\"" + html.EscapeString(link) + "\">this link</a> to reset your password. " +
		"The link works once and expires soon.</p>"

	var b strings.Builder
	b.WriteString("From: " + from.String() + "\r\n")
	b.WriteString("To: " + addr.String() + "\r\n")
	b.WriteString("Subject: " + mime.QEncoding.Encode("utf-8", "Reset Password") + "\r\n")
	b.WriteString("Date: " + time.Now().Format(time.RFC1123Z) + "\r\n")
	b.WriteString("Message-ID: <" + randomID() + "@" + domainOf(from.Address) + ">\r\n")
	b.WriteString("MIME-Version: 1.0\r\n")
	b.WriteString("Content-Type: text/html; charset=UTF-8\r\n")
	b.WriteString("\r\n")
	b.WriteString(body + "\r\n")

	var auth smtp.Auth
	if s.User != "" {
		auth = smtp.PlainAuth("", s.User, s.Password, s.Host)
	}
	return smtp.SendMail(s.Host+":"+strconv.Itoa(s.Port), auth, from.Address, []string{addr.Address}, []byte(b.String()))
}

// Log is used when no SMTP server is configured. It never sends anything.
// The link is only written to the log when ShowLinks is true (development),
// because whoever can read the log could otherwise reset the password.
type Log struct{ ShowLinks bool }

func (l Log) SendPasswordReset(_ context.Context, to, link string) error {
	if l.ShowLinks {
		slog.Info("password reset e-mail (not sent, no SMTP configured)", "to", to, "link", link)
	} else {
		slog.Info("password reset e-mail (not sent, no SMTP configured)", "to", to)
	}
	return nil
}

func randomID() string {
	b := make([]byte, 12)
	_, _ = rand.Read(b)
	return hex.EncodeToString(b)
}

func domainOf(addr string) string {
	if i := strings.LastIndex(addr, "@"); i >= 0 {
		return addr[i+1:]
	}
	return "localhost"
}
