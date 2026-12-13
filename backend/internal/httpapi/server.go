// Package httpapi is the HTTP layer: the same routes and JSON:API shapes as
// the original Express API.
package httpapi

import (
	"context"
	_ "embed"
	"log/slog"
	"net/http"
	"runtime/debug"
	"slices"
	"strconv"
	"strings"
	"time"

	"golang.org/x/crypto/bcrypt"

	"github.com/material-dashboard/backend/internal/auth"
	"github.com/material-dashboard/backend/internal/config"
	"github.com/material-dashboard/backend/internal/mail"
	"github.com/material-dashboard/backend/internal/store"
)

//go:embed landing.html
var landingPage []byte

type Server struct {
	cfg     *config.Config
	store   store.Store
	tokens  *auth.Tokens
	mailer  mail.Mailer
	limiter *limiter
	now     func() time.Time

	// dummyHash is compared against when a login e-mail is unknown, so the
	// response takes as long as for a wrong password.
	dummyHash []byte
}

func New(cfg *config.Config, st store.Store, tokens *auth.Tokens, mailer mail.Mailer) *Server {
	dummy, _ := bcrypt.GenerateFromPassword([]byte("not-a-real-password"), bcrypt.DefaultCost)
	return &Server{
		cfg:       cfg,
		store:     st,
		tokens:    tokens,
		mailer:    mailer,
		limiter:   newLimiter(10, time.Minute),
		now:       time.Now,
		dummyHash: dummy,
	}
}

// Handler returns the router wrapped in the middleware chain.
func (s *Server) Handler() http.Handler {
	mux := http.NewServeMux()

	mux.HandleFunc("GET /{$}", s.landing)
	mux.HandleFunc("GET /healthz", func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusNoContent) })

	mux.HandleFunc("POST /login", s.rateLimited(s.login))
	mux.HandleFunc("POST /logout", s.logout)
	mux.HandleFunc("POST /register", s.rateLimited(s.register))
	mux.HandleFunc("POST /password-forgot", s.rateLimited(s.forgotPassword))
	mux.HandleFunc("POST /password-reset", s.rateLimited(s.resetPassword))

	for _, p := range []string{"/me", "/me/{$}"} {
		mux.HandleFunc("GET "+p, s.requireUser(s.getProfile))
		mux.HandleFunc("PATCH "+p, s.requireUser(s.patchProfile))
	}

	return s.recoverer(s.logRequests(s.securityHeaders(s.cors(mux))))
}

func (s *Server) landing(w http.ResponseWriter, _ *http.Request) {
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	_, _ = w.Write(landingPage)
}

// cors allows only the configured frontend origins. Unlike the Express
// version, a request from another origin is not turned into a 500 error; it
// simply gets no CORS headers, so the browser blocks it.
func (s *Server) cors(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		origin := strings.TrimRight(r.Header.Get("Origin"), "/")
		allowed := origin != "" && slices.Contains(s.cfg.AllowedOrigins, origin)
		if allowed {
			h := w.Header()
			h.Set("Access-Control-Allow-Origin", origin)
			h.Set("Access-Control-Allow-Credentials", "true")
			h.Add("Vary", "Origin")
		}
		if r.Method == http.MethodOptions && r.Header.Get("Access-Control-Request-Method") != "" {
			if allowed {
				h := w.Header()
				h.Set("Access-Control-Allow-Methods", "GET, POST, PATCH, OPTIONS")
				h.Set("Access-Control-Allow-Headers", "Content-Type, Accept, Authorization")
				h.Set("Access-Control-Max-Age", "600")
			}
			w.WriteHeader(http.StatusNoContent)
			return
		}
		next.ServeHTTP(w, r)
	})
}

func (s *Server) securityHeaders(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		h := w.Header()
		h.Set("X-Content-Type-Options", "nosniff")
		h.Set("X-Frame-Options", "DENY")
		h.Set("Referrer-Policy", "no-referrer")
		h.Set("Cache-Control", "no-store")
		next.ServeHTTP(w, r)
	})
}

type statusRecorder struct {
	http.ResponseWriter
	status int
}

func (r *statusRecorder) WriteHeader(code int) {
	r.status = code
	r.ResponseWriter.WriteHeader(code)
}

func (s *Server) logRequests(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		start := time.Now()
		rec := &statusRecorder{ResponseWriter: w, status: http.StatusOK}
		next.ServeHTTP(rec, r)
		slog.Info("request", "method", r.Method, "path", r.URL.Path, "status", rec.status,
			"duration", time.Since(start).Round(time.Millisecond).String())
	})
}

// recoverer turns a panic into a 500 instead of killing the process (the
// Express API crashed on any unhandled promise rejection).
func (s *Server) recoverer(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		defer func() {
			if v := recover(); v != nil {
				if v == http.ErrAbortHandler {
					panic(v)
				}
				slog.Error("panic", "err", v, "stack", string(debug.Stack()))
				writeJSON(w, http.StatusInternalServerError, errorList("Internal server error."))
			}
		}()
		next.ServeHTTP(w, r)
	})
}

type ctxKey struct{}

// requireUser is the replacement for passport.authenticate("jwt").
func (s *Server) requireUser(next func(http.ResponseWriter, *http.Request, *store.User)) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		raw, ok := strings.CutPrefix(r.Header.Get("Authorization"), "Bearer ")
		if !ok || strings.TrimSpace(raw) == "" {
			unauthorized(w)
			return
		}
		claims, err := s.tokens.Parse(strings.TrimSpace(raw))
		if err != nil {
			unauthorized(w)
			return
		}
		id, err := parseObjectID(claims.ID)
		if err != nil {
			unauthorized(w)
			return
		}
		u, err := s.store.UserByID(r.Context(), id)
		if err != nil {
			if err != store.ErrNotFound {
				slog.Error("load user", "err", err)
			}
			unauthorized(w)
			return
		}
		// Tokens issued before the last password reset no longer work. JWT
		// times have whole seconds, so a token from the same second is refused too.
		if u.PasswordChangedAt != nil && claims.IssuedAt != nil &&
			!claims.IssuedAt.Time.After(u.PasswordChangedAt.Truncate(time.Second)) {
			unauthorized(w)
			return
		}
		next(w, r.WithContext(context.WithValue(r.Context(), ctxKey{}, u)), u)
	}
}

func unauthorized(w http.ResponseWriter) {
	w.Header().Set("WWW-Authenticate", "Bearer")
	http.Error(w, "Unauthorized", http.StatusUnauthorized)
}

func itoa(n int) string { return strconv.Itoa(n) }
