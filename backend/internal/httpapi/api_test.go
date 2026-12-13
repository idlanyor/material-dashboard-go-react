package httpapi

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/material-dashboard/backend/internal/auth"
	"github.com/material-dashboard/backend/internal/config"
	"github.com/material-dashboard/backend/internal/seed"
	"github.com/material-dashboard/backend/internal/store"
)

type captureMailer struct {
	mu    sync.Mutex
	links map[string]string
}

func (c *captureMailer) SendPasswordReset(_ context.Context, to, link string) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.links[to] = link
	return nil
}

type harness struct {
	t      *testing.T
	srv    *httptest.Server
	api    *Server
	mailer *captureMailer
	clock  time.Time
}

func newHarness(t *testing.T) *harness {
	t.Helper()
	cfg := &config.Config{
		AppURLClient:   "http://localhost:5173",
		AppURLAPI:      "http://localhost:8080",
		AllowedOrigins: []string{"http://localhost:5173"},
		ResetTokenTTL:  time.Hour,
	}
	st := store.NewMemory()
	if err := seed.Admin(context.Background(), st); err != nil {
		t.Fatal(err)
	}
	h := &harness{t: t, mailer: &captureMailer{links: map[string]string{}}, clock: time.Now()}
	h.api = New(cfg, st, auth.NewTokens("test-secret-test-secret-test-secret", 24*time.Hour), h.mailer)
	h.api.now = func() time.Time { return h.clock }
	h.api.tokens.SetClock(func() time.Time { return h.clock })
	h.api.limiter = newLimiter(1000, time.Minute)
	h.srv = httptest.NewServer(h.api.Handler())
	t.Cleanup(h.srv.Close)
	return h
}

func attrs(kind string, a map[string]any) string {
	b, _ := json.Marshal(map[string]any{"data": map[string]any{"type": kind, "attributes": a}})
	return string(b)
}

func (h *harness) do(method, path, token, body string) (int, map[string]any, http.Header) {
	h.t.Helper()
	req, _ := http.NewRequest(method, h.srv.URL+path, strings.NewReader(body))
	req.Header.Set("Content-Type", "application/vnd.api+json")
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		h.t.Fatal(err)
	}
	defer res.Body.Close()
	raw, _ := io.ReadAll(res.Body)
	var out map[string]any
	_ = json.Unmarshal(raw, &out)
	return res.StatusCode, out, res.Header
}

func (h *harness) login(email, password string) string {
	h.t.Helper()
	code, body, _ := h.do("POST", "/login", "", attrs("token", map[string]any{"email": email, "password": password}))
	if code != 200 {
		h.t.Fatalf("login %s: status %d body %v", email, code, body)
	}
	return body["access_token"].(string)
}

func TestLoginAndProfile(t *testing.T) {
	h := newHarness(t)

	tok := h.login("admin@jsonapi.com", "secret")
	code, body, _ := h.do("GET", "/me", tok, "")
	if code != 200 {
		t.Fatalf("GET /me: %d %v", code, body)
	}
	data := body["data"].(map[string]any)
	if data["id"].(float64) != 1 {
		t.Errorf("seeded admin should keep id 1, got %v", data["id"])
	}
	if data["attributes"].(map[string]any)["email"] != "admin@jsonapi.com" {
		t.Errorf("unexpected profile %v", data)
	}
	if code, _, _ := h.do("GET", "/me/", tok, ""); code != 200 {
		t.Errorf("GET /me/ should also work, got %d", code)
	}
}

func TestLoginErrorsDoNotRevealAccounts(t *testing.T) {
	h := newHarness(t)
	_, unknown, _ := h.do("POST", "/login", "", attrs("token", map[string]any{"email": "nobody@example.com", "password": "whatever1"}))
	_, wrong, _ := h.do("POST", "/login", "", attrs("token", map[string]any{"email": "admin@jsonapi.com", "password": "wrong-pass"}))
	if unknown["errors"].([]any)[0].(map[string]any)["detail"] != wrong["errors"].([]any)[0].(map[string]any)["detail"] {
		t.Errorf("messages differ: %v vs %v", unknown, wrong)
	}
}

func TestMalformedBodiesDoNotCrash(t *testing.T) {
	h := newHarness(t)
	for _, body := range []string{"", "null", "{}", `{"data":null}`, "not json", `{"data":{"attributes":[]}}`} {
		for _, p := range []string{"/login", "/register", "/password-forgot", "/password-reset"} {
			code, _, _ := h.do("POST", p, "", body)
			if code != 400 {
				t.Errorf("POST %s with %q: status %d, want 400", p, body, code)
			}
		}
	}
	tok := h.login("admin@jsonapi.com", "secret")
	if code, _, _ := h.do("PATCH", "/me", tok, "garbage"); code != 400 {
		t.Errorf("PATCH /me garbage: %d", code)
	}
}

func TestRegister(t *testing.T) {
	h := newHarness(t)
	code, body, _ := h.do("POST", "/register", "", attrs("users", map[string]any{"name": "Rina", "email": "Rina@Example.com", "password": "password1"}))
	if code != 200 || body["access_token"] == "" {
		t.Fatalf("register: %d %v", code, body)
	}
	code, body, _ = h.do("GET", "/me", body["access_token"].(string), "")
	if code != 200 || body["data"].(map[string]any)["attributes"].(map[string]any)["email"] != "rina@example.com" {
		t.Fatalf("profile after register: %d %v", code, body)
	}

	cases := []map[string]any{
		{"name": "X", "email": "rina@example.com", "password": "password1"}, // duplicate
		{"name": "X", "email": "not-an-email", "password": "password1"},
		{"name": "X", "email": "x@example.com", "password": "short"},
		{"name": "", "email": "y@example.com", "password": "password1"},
		{"name": "X", "email": "z@example.com", "password": strings.Repeat("a", 73)},
	}
	for _, c := range cases {
		if code, body, _ := h.do("POST", "/register", "", attrs("users", c)); code != 400 || body["message"] == nil {
			t.Errorf("register %v: %d %v", c, code, body)
		}
	}
}

func TestTokens(t *testing.T) {
	h := newHarness(t)
	// Signed with the old hard-coded key "token": must be rejected.
	forged, _ := auth.NewTokens("token", time.Hour).Issue(store.AdminID.Hex(), "admin@jsonapi.com")
	for _, tok := range []string{"", "abc", forged} {
		if code, _, hdr := h.do("GET", "/me", tok, ""); code != 401 || hdr.Get("WWW-Authenticate") == "" {
			t.Errorf("token %q: %d", tok, code)
		}
	}
	tok := h.login("admin@jsonapi.com", "secret")
	h.clock = h.clock.Add(25 * time.Hour)
	if code, _, _ := h.do("GET", "/me", tok, ""); code != 401 {
		t.Errorf("expired token: %d", code)
	}
	h.clock = h.clock.Add(-25 * time.Hour)
	_ = h.api.store.Clear(context.Background())
	if code, _, _ := h.do("GET", "/me", tok, ""); code != 401 {
		t.Errorf("token of deleted user: %d", code)
	}
}

func TestPasswordResetFlow(t *testing.T) {
	h := newHarness(t)
	oldTok := h.login("admin@jsonapi.com", "secret")

	// Unknown e-mail gets the same answer as a known one and no mail is sent.
	if code, _, _ := h.do("POST", "/password-forgot", "", attrs("password-forgot", map[string]any{"email": "nobody@example.com"})); code != 204 {
		t.Fatalf("forgot unknown: %d", code)
	}
	if len(h.mailer.links) != 0 {
		t.Fatal("mail sent for an unknown address")
	}
	if code, body, _ := h.do("POST", "/password-forgot", "", attrs("password-forgot", map[string]any{"email": "bad"})); code != 400 || body["errors"] == nil {
		t.Fatalf("forgot invalid e-mail: %d %v", code, body)
	}
	if code, _, _ := h.do("POST", "/password-forgot", "", attrs("password-forgot", map[string]any{"email": "admin@jsonapi.com"})); code != 204 {
		t.Fatalf("forgot: %d", code)
	}
	link := h.mailer.links["admin@jsonapi.com"]
	u, err := url.Parse(link)
	if err != nil || !strings.HasPrefix(link, "http://localhost:5173/auth/reset-password?") {
		t.Fatalf("bad link %q", link)
	}
	token := u.Query().Get("token")

	reset := func(tok, pw, confirm string) (int, map[string]any) {
		code, body, _ := h.do("POST", "/password-reset", "", attrs("password-reset", map[string]any{
			"email": "admin@jsonapi.com", "token": tok, "password": pw, "password_confirmation": confirm,
		}))
		return code, body
	}

	if code, _ := reset("wrong-token", "newpassword1", "newpassword1"); code != 400 {
		t.Errorf("wrong token accepted: %d", code)
	}
	if code, body := reset(token, "short", "short"); code != 400 || body["errors"].(map[string]any)["password"] == nil {
		t.Errorf("short password: %d %v", code, body)
	}
	if code, _ := reset(token, "newpassword1", "different1"); code != 400 {
		t.Errorf("mismatch accepted: %d", code)
	}
	h.clock = h.clock.Add(time.Second)
	if code, body := reset(token, "newpassword1", "newpassword1"); code != 204 {
		t.Fatalf("reset: %d %v", code, body)
	}
	// Single use.
	if code, _ := reset(token, "newpassword2", "newpassword2"); code != 400 {
		t.Errorf("token reused: %d", code)
	}
	// Old password and old tokens stop working.
	if code, _, _ := h.do("POST", "/login", "", attrs("token", map[string]any{"email": "admin@jsonapi.com", "password": "secret"})); code != 400 {
		t.Errorf("old password still works: %d", code)
	}
	if code, _, _ := h.do("GET", "/me", oldTok, ""); code != 401 {
		t.Errorf("token issued before reset still works: %d", code)
	}
	h.clock = h.clock.Add(time.Second)
	h.login("admin@jsonapi.com", "newpassword1")
}

func TestPasswordResetExpires(t *testing.T) {
	h := newHarness(t)
	h.do("POST", "/password-forgot", "", attrs("password-forgot", map[string]any{"email": "admin@jsonapi.com"}))
	u, _ := url.Parse(h.mailer.links["admin@jsonapi.com"])
	h.clock = h.clock.Add(61 * time.Minute)
	code, _, _ := h.do("POST", "/password-reset", "", attrs("password-reset", map[string]any{
		"email": "admin@jsonapi.com", "token": u.Query().Get("token"), "password": "newpassword1", "password_confirmation": "newpassword1",
	}))
	if code != 400 {
		t.Errorf("expired token accepted: %d", code)
	}
}

func TestPatchProfile(t *testing.T) {
	h := newHarness(t)
	_, reg, _ := h.do("POST", "/register", "", attrs("users", map[string]any{"name": "Budi", "email": "budi@example.com", "password": "password1"}))
	tok := reg["access_token"].(string)

	code, body, _ := h.do("PATCH", "/me", tok, attrs("profile", map[string]any{"name": "Budi S", "email": "budi.s@example.com"}))
	if code != 200 || body["data"].(map[string]any)["attributes"].(map[string]any)["name"] != "Budi S" {
		t.Fatalf("patch: %d %v", code, body)
	}
	// Taking another account's e-mail is refused.
	if code, body, _ := h.do("PATCH", "/me", tok, attrs("profile", map[string]any{"name": "B", "email": "admin@jsonapi.com"})); code != 400 || body["errors"].(map[string]any)["email"] == nil {
		t.Errorf("duplicate e-mail: %d %v", code, body)
	}
	// Password rules (the Node version compared a string with a number).
	for _, pw := range [][2]string{{"short", "short"}, {"longenough1", "different1"}} {
		if code, _, _ := h.do("PATCH", "/me", tok, attrs("profile", map[string]any{"name": "B", "email": "budi.s@example.com", "newPassword": pw[0], "confirmPassword": pw[1]})); code != 400 {
			t.Errorf("password %v accepted: %d", pw, code)
		}
	}
	if code, _, _ := h.do("PATCH", "/me", tok, attrs("profile", map[string]any{"name": "B", "email": "budi.s@example.com", "newPassword": "brandnew123", "confirmPassword": "brandnew123"})); code != 200 {
		t.Fatalf("password change: %d", code)
	}
	h.login("budi.s@example.com", "brandnew123")
}

func TestCORS(t *testing.T) {
	h := newHarness(t)
	preflight := func(origin string) http.Header {
		req, _ := http.NewRequest("OPTIONS", h.srv.URL+"/login", nil)
		req.Header.Set("Origin", origin)
		req.Header.Set("Access-Control-Request-Method", "POST")
		res, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		res.Body.Close()
		return res.Header
	}
	if got := preflight("http://localhost:5173").Get("Access-Control-Allow-Origin"); got != "http://localhost:5173" {
		t.Errorf("allowed origin not echoed: %q", got)
	}
	if got := preflight("https://evil.example").Get("Access-Control-Allow-Origin"); got != "" {
		t.Errorf("foreign origin allowed: %q", got)
	}
}

func TestRateLimit(t *testing.T) {
	h := newHarness(t)
	h.api.limiter = newLimiter(3, time.Minute)
	var last int
	for range 4 {
		last, _, _ = h.do("POST", "/login", "", attrs("token", map[string]any{"email": "a@b.co", "password": "x"}))
	}
	if last != http.StatusTooManyRequests {
		t.Errorf("4th attempt: %d, want 429", last)
	}
}

func TestLandingAndLogout(t *testing.T) {
	h := newHarness(t)
	res, err := http.Get(h.srv.URL + "/")
	if err != nil {
		t.Fatal(err)
	}
	res.Body.Close()
	if res.StatusCode != 200 || !strings.HasPrefix(res.Header.Get("Content-Type"), "text/html") {
		t.Errorf("landing: %d %s", res.StatusCode, res.Header.Get("Content-Type"))
	}
	if code, _, _ := h.do("POST", "/logout", "", ""); code != 204 {
		t.Errorf("logout: %d", code)
	}
	if code, _, _ := h.do("GET", "/nope", "", ""); code != 404 {
		t.Errorf("unknown route: %d", code)
	}
}
