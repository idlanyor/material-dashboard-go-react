package httpapi

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"log/slog"
	"net/http"
	"net/url"
	"strings"
	"time"

	"go.mongodb.org/mongo-driver/v2/bson"
	"golang.org/x/crypto/bcrypt"

	"github.com/material-dashboard/backend/internal/store"
)

type tokenResponse struct {
	TokenType    string `json:"token_type"`
	ExpiresIn    string `json:"expires_in"`
	AccessToken  string `json:"access_token"`
	RefreshToken string `json:"refresh_token"`
}

func (s *Server) writeTokens(w http.ResponseWriter, u *store.User) {
	tok, err := s.tokens.Issue(u.ID.Hex(), u.Email)
	if err != nil {
		slog.Error("sign token", "err", err)
		writeJSON(w, http.StatusInternalServerError, errorList("Could not sign in."))
		return
	}
	// The original API returned the same token as refresh_token and has no
	// refresh endpoint; the field is kept so existing clients keep working.
	writeJSON(w, http.StatusOK, tokenResponse{
		TokenType:    "Bearer",
		ExpiresIn:    s.tokens.TTL().String(),
		AccessToken:  tok,
		RefreshToken: tok,
	})
}

// POST /login
func (s *Server) login(w http.ResponseWriter, r *http.Request) {
	in, ok := readAttributes[struct {
		Email    string `json:"email"`
		Password string `json:"password"`
	}](w, r)
	if !ok {
		return
	}
	email := normalizeEmail(in.Email)
	if email == "" || in.Password == "" {
		writeJSON(w, http.StatusBadRequest, errorList("Email and password are required."))
		return
	}

	u, err := s.store.UserByEmail(r.Context(), email)
	if err != nil && !errors.Is(err, store.ErrNotFound) {
		s.serverError(w, "find user", err)
		return
	}
	// One message for "no such user" and "wrong password" so the endpoint
	// does not reveal which e-mail addresses have an account.
	if u == nil {
		_ = bcrypt.CompareHashAndPassword(s.dummyHash, []byte(in.Password))
		writeJSON(w, http.StatusBadRequest, errorList("These credentials do not match our records."))
		return
	}
	if bcrypt.CompareHashAndPassword([]byte(u.Password), []byte(in.Password)) != nil {
		writeJSON(w, http.StatusBadRequest, errorList("These credentials do not match our records."))
		return
	}
	s.writeTokens(w, u)
}

// POST /logout. Tokens are stateless, so the client just forgets its token.
func (s *Server) logout(w http.ResponseWriter, _ *http.Request) {
	w.WriteHeader(http.StatusNoContent)
}

// POST /register
func (s *Server) register(w http.ResponseWriter, r *http.Request) {
	in, ok := readAttributes[struct {
		Name     string `json:"name"`
		Email    string `json:"email"`
		Password string `json:"password"`
	}](w, r)
	if !ok {
		return
	}
	name := strings.TrimSpace(in.Name)
	email := normalizeEmail(in.Email)
	switch {
	case name == "" || len(name) > 255:
		writeJSON(w, http.StatusBadRequest, map[string]string{"message": "The name is required."})
		return
	case !validEmail(email):
		writeJSON(w, http.StatusBadRequest, map[string]string{"message": "The email must be valid."})
		return
	}
	if msg := checkPassword(in.Password); msg != "" {
		writeJSON(w, http.StatusBadRequest, map[string]string{"message": msg})
		return
	}

	hash, err := bcrypt.GenerateFromPassword([]byte(in.Password), bcrypt.DefaultCost)
	if err != nil {
		s.serverError(w, "hash password", err)
		return
	}
	now := s.now().UTC()
	u := &store.User{Name: name, Email: email, Password: string(hash), CreatedAt: &now, UpdatedAt: &now}
	if err := s.store.CreateUser(r.Context(), u); err != nil {
		if errors.Is(err, store.ErrDuplicateEmail) {
			writeJSON(w, http.StatusBadRequest, map[string]string{"message": "Email is already in use"})
			return
		}
		s.serverError(w, "create user", err)
		return
	}
	s.writeTokens(w, u)
}

// POST /password-forgot. It answers 204 whether or not the e-mail has an
// account, so it cannot be used to find out who is registered.
func (s *Server) forgotPassword(w http.ResponseWriter, r *http.Request) {
	in, ok := readAttributes[struct {
		Email string `json:"email"`
	}](w, r)
	if !ok {
		return
	}
	email := normalizeEmail(in.Email)
	if !validEmail(email) {
		writeJSON(w, http.StatusBadRequest, fieldErrors("email", "The email must be valid."))
		return
	}

	u, err := s.store.UserByEmail(r.Context(), email)
	switch {
	case errors.Is(err, store.ErrNotFound):
		w.WriteHeader(http.StatusNoContent)
		return
	case err != nil:
		s.serverError(w, "find user", err)
		return
	}

	token, hash, err := newResetToken()
	if err != nil {
		s.serverError(w, "make reset token", err)
		return
	}
	if err := s.store.SavePasswordReset(r.Context(), &store.PasswordReset{
		Email: u.Email, TokenHash: hash, CreatedAt: s.now().UTC(),
	}); err != nil {
		s.serverError(w, "save reset token", err)
		return
	}

	q := url.Values{"token": {token}, "email": {u.Email}}
	link := s.cfg.AppURLClient + "/auth/reset-password?" + q.Encode()
	if err := s.mailer.SendPasswordReset(r.Context(), u.Email, link); err != nil {
		// Still 204: an error here would tell the caller that the account exists.
		slog.Error("send password reset e-mail", "err", err)
	}
	w.WriteHeader(http.StatusNoContent)
}

// POST /password-reset. The original handler referenced an undefined
// variable and crashed on every call; this one checks the token, its age,
// and uses it only once.
func (s *Server) resetPassword(w http.ResponseWriter, r *http.Request) {
	in, ok := readAttributes[struct {
		Email                string `json:"email"`
		Token                string `json:"token"`
		Password             string `json:"password"`
		PasswordConfirmation string `json:"password_confirmation"`
	}](w, r)
	if !ok {
		return
	}
	email := normalizeEmail(in.Email)
	invalid := func() {
		writeJSON(w, http.StatusBadRequest, fieldErrors("email", "The reset link is invalid or has expired."))
	}
	if email == "" || in.Token == "" {
		invalid()
		return
	}

	pr, err := s.store.PasswordReset(r.Context(), email, hashToken(in.Token))
	if errors.Is(err, store.ErrNotFound) {
		invalid()
		return
	}
	if err != nil {
		s.serverError(w, "find reset token", err)
		return
	}
	if s.now().Sub(pr.CreatedAt) > s.cfg.ResetTokenTTL {
		_ = s.store.DeletePasswordResets(r.Context(), email)
		invalid()
		return
	}

	if msg := checkPassword(in.Password); msg != "" {
		writeJSON(w, http.StatusBadRequest, fieldErrors("password", msg))
		return
	}
	if in.Password != in.PasswordConfirmation {
		writeJSON(w, http.StatusBadRequest, fieldErrors("password", "The password and password confirmation must match."))
		return
	}

	u, err := s.store.UserByEmail(r.Context(), email)
	if errors.Is(err, store.ErrNotFound) {
		invalid()
		return
	}
	if err != nil {
		s.serverError(w, "find user", err)
		return
	}
	hash, err := bcrypt.GenerateFromPassword([]byte(in.Password), bcrypt.DefaultCost)
	if err != nil {
		s.serverError(w, "hash password", err)
		return
	}
	h := string(hash)
	changed := s.now().UTC()
	if err := s.store.UpdateUser(r.Context(), u.ID, store.UserUpdate{PasswordHash: &h, PasswordChangedAt: &changed}); err != nil {
		s.serverError(w, "update password", err)
		return
	}
	if err := s.store.DeletePasswordResets(r.Context(), email); err != nil {
		slog.Error("delete reset tokens", "err", err)
	}
	w.WriteHeader(http.StatusNoContent)
}

type profileAttributes struct {
	Name         string     `json:"name"`
	Email        string     `json:"email"`
	ProfileImage *string    `json:"profile_image"`
	CreatedAt    *time.Time `json:"created_at,omitempty"`
	UpdatedAt    *time.Time `json:"updated_at,omitempty"`
}

type profileResource struct {
	Type       string            `json:"type"`
	ID         any               `json:"id"`
	Attributes profileAttributes `json:"attributes"`
	Links      map[string]string `json:"links,omitempty"`
}

// publicID keeps the original quirk that the seeded demo admin is reported
// with id 1; the frontend uses it to switch the profile page to demo mode.
func publicID(id bson.ObjectID) any {
	if id == store.AdminID {
		return 1
	}
	return id.Hex()
}

// GET /me
func (s *Server) getProfile(w http.ResponseWriter, _ *http.Request, u *store.User) {
	writeJSON(w, http.StatusOK, map[string]any{"data": profileResource{
		Type: "users",
		ID:   publicID(u.ID),
		Attributes: profileAttributes{
			Name: u.Name, Email: u.Email, ProfileImage: nil,
			CreatedAt: u.CreatedAt, UpdatedAt: u.UpdatedAt,
		},
		Links: map[string]string{"self": s.cfg.AppURLAPI + "/users/" + u.ID.Hex()},
	}})
}

// PATCH /me
func (s *Server) patchProfile(w http.ResponseWriter, r *http.Request, u *store.User) {
	in, ok := readAttributes[struct {
		Name            *string `json:"name"`
		Email           *string `json:"email"`
		NewPassword     string  `json:"newPassword"`
		ConfirmPassword string  `json:"confirmPassword"`
	}](w, r)
	if !ok {
		return
	}

	var upd store.UserUpdate
	name, email := u.Name, u.Email
	if in.Name != nil {
		name = strings.TrimSpace(*in.Name)
		if name == "" || len(name) > 255 {
			writeJSON(w, http.StatusBadRequest, fieldErrors("name", "The name is required."))
			return
		}
		upd.Name = &name
	}
	if in.Email != nil {
		email = normalizeEmail(*in.Email)
		if !validEmail(email) {
			writeJSON(w, http.StatusBadRequest, fieldErrors("email", "The email must be valid."))
			return
		}
		upd.Email = &email
	}
	if in.NewPassword != "" || in.ConfirmPassword != "" {
		if msg := checkPassword(in.NewPassword); msg != "" || in.NewPassword != in.ConfirmPassword {
			writeJSON(w, http.StatusBadRequest, fieldErrors("password",
				"The password should have at least 8 characters and match the password confirmation."))
			return
		}
		hash, err := bcrypt.GenerateFromPassword([]byte(in.NewPassword), bcrypt.DefaultCost)
		if err != nil {
			s.serverError(w, "hash password", err)
			return
		}
		h := string(hash)
		upd.PasswordHash = &h
	}

	if err := s.store.UpdateUser(r.Context(), u.ID, upd); err != nil {
		if errors.Is(err, store.ErrDuplicateEmail) {
			writeJSON(w, http.StatusBadRequest, fieldErrors("email", "The email has already been taken."))
			return
		}
		s.serverError(w, "update profile", err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"data": profileResource{
		Type:       "users",
		ID:         publicID(u.ID),
		Attributes: profileAttributes{Name: name, Email: email, ProfileImage: nil},
	}})
}

func (s *Server) serverError(w http.ResponseWriter, what string, err error) {
	slog.Error(what, "err", err)
	writeJSON(w, http.StatusInternalServerError, errorList("Something went wrong. Please try again."))
}

// newResetToken returns a 256-bit random token for the e-mail link and the
// SHA-256 hash that is stored in the database.
func newResetToken() (token, hash string, err error) {
	b := make([]byte, 32)
	if _, err = rand.Read(b); err != nil {
		return "", "", err
	}
	token = base64.RawURLEncoding.EncodeToString(b)
	return token, hashToken(token), nil
}

func hashToken(t string) string {
	sum := sha256.Sum256([]byte(t))
	return hex.EncodeToString(sum[:])
}

func parseObjectID(s string) (bson.ObjectID, error) { return bson.ObjectIDFromHex(s) }
