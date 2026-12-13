package auth

import (
	"strings"
	"testing"
	"time"

	"github.com/golang-jwt/jwt/v5"
)

const testSecret = "0123456789abcdef0123456789abcdef"

func TestIssueAndParse(t *testing.T) {
	tk := NewTokens(testSecret, time.Hour)
	raw, err := tk.Issue("abc123", "a@b.co")
	if err != nil {
		t.Fatal(err)
	}
	c, err := tk.Parse(raw)
	if err != nil {
		t.Fatalf("parse: %v", err)
	}
	if c.ID != "abc123" || c.Email != "a@b.co" || c.Subject != "abc123" {
		t.Fatalf("unexpected claims: %+v", c)
	}
	if c.ExpiresAt == nil || c.IssuedAt == nil {
		t.Fatal("exp and iat must be set")
	}
}

// Audit finding: the Node API signed with the hard-coded string "token".
// A token made that way must not be accepted.
func TestRejectsTokenSignedWithOtherSecret(t *testing.T) {
	forged, err := NewTokens("token", time.Hour).Issue("abc123", "a@b.co")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := NewTokens(testSecret, time.Hour).Parse(forged); err == nil {
		t.Fatal("token signed with another secret was accepted")
	}
}

func TestRejectsExpiredToken(t *testing.T) {
	tk := NewTokens(testSecret, time.Hour)
	start := time.Now()
	tk.SetClock(func() time.Time { return start })
	raw, _ := tk.Issue("abc123", "a@b.co")
	tk.SetClock(func() time.Time { return start.Add(2 * time.Hour) })
	if _, err := tk.Parse(raw); err == nil {
		t.Fatal("expired token was accepted")
	}
}

func TestRejectsOtherAlgorithms(t *testing.T) {
	claims := Claims{ID: "abc123", RegisteredClaims: jwt.RegisteredClaims{
		ExpiresAt: jwt.NewNumericDate(time.Now().Add(time.Hour)),
		IssuedAt:  jwt.NewNumericDate(time.Now()),
	}}
	hs512, _ := jwt.NewWithClaims(jwt.SigningMethodHS512, claims).SignedString([]byte(testSecret))
	none, _ := jwt.NewWithClaims(jwt.SigningMethodNone, claims).SignedString(jwt.UnsafeAllowNoneSignatureType)
	tk := NewTokens(testSecret, time.Hour)
	for name, raw := range map[string]string{"HS512": hs512, "none": none} {
		if _, err := tk.Parse(raw); err == nil {
			t.Errorf("%s token was accepted", name)
		}
	}
}

func TestRejectsMissingExpiryAndID(t *testing.T) {
	tk := NewTokens(testSecret, time.Hour)
	noExp, _ := jwt.NewWithClaims(jwt.SigningMethodHS256, Claims{ID: "abc123"}).SignedString([]byte(testSecret))
	if _, err := tk.Parse(noExp); err == nil {
		t.Error("token without exp was accepted")
	}
	noID, _ := jwt.NewWithClaims(jwt.SigningMethodHS256, Claims{RegisteredClaims: jwt.RegisteredClaims{
		ExpiresAt: jwt.NewNumericDate(time.Now().Add(time.Hour)),
	}}).SignedString([]byte(testSecret))
	if _, err := tk.Parse(noID); err == nil || !strings.Contains(err.Error(), "user id") {
		t.Errorf("token without id: got %v", err)
	}
	if _, err := tk.Parse("not-a-token"); err == nil {
		t.Error("garbage was accepted")
	}
}
