// Package config loads the API settings from environment variables (and an
// optional .env file), keeping the variable names of the original Node API.
package config

import (
	"bufio"
	"errors"
	"fmt"
	"os"
	"strconv"
	"strings"
	"time"
)

// Config holds every runtime setting of the API.
type Config struct {
	Port string

	// MongoURI is the full connection string. When empty it is built from the
	// legacy DB_LINK variable as mongodb+srv://<DB_LINK>, like the Node API did.
	MongoURI string
	MongoDB  string
	// Store is "mongo" (default) or "memory" (data is lost on restart; for
	// trying the app without a database).
	Store string

	JWTSecret string
	JWTTTL    time.Duration

	AppURLClient   string   // used in the reset-password e-mail link
	AppURLAPI      string   // used in JSON:API "links.self"
	AllowedOrigins []string // CORS whitelist (defaults to AppURLClient)

	SMTPHost     string
	SMTPPort     int
	SMTPUser     string
	SMTPPassword string
	MailFrom     string

	ResetTokenTTL time.Duration
	ScheduleHours int // reseed the database every N hours (0 = off)

	TrustProxy bool   // read the client IP from X-Forwarded-For (only behind a proxy you control)
	AppEnv     string // "development" logs reset links when no SMTP server is set
}

// Load reads the configuration. envFile may be empty.
func Load(envFile string) (*Config, error) {
	if envFile != "" {
		if err := loadDotEnv(envFile); err != nil && !errors.Is(err, os.ErrNotExist) {
			return nil, fmt.Errorf("read %s: %w", envFile, err)
		}
	}

	c := &Config{
		Port:          get("PORT", "8080"),
		MongoURI:      get("MONGODB_URI", ""),
		MongoDB:       get("MONGODB_DB", ""),
		Store:         get("STORE", "mongo"),
		JWTSecret:     os.Getenv("JWT_SECRET"),
		AppURLClient:  strings.TrimRight(get("APP_URL_CLIENT", "http://localhost:5173"), "/"),
		AppURLAPI:     strings.TrimRight(get("APP_URL_API", "http://localhost:8080"), "/"),
		SMTPHost:      get("SMTP_HOST", "smtp.mailtrap.io"),
		SMTPUser:      firstNonEmpty(os.Getenv("SMTP_USER"), os.Getenv("MAILTRAP_USER")),
		SMTPPassword:  firstNonEmpty(os.Getenv("SMTP_PASSWORD"), os.Getenv("MAILTRAP_PASSWORD")),
		MailFrom:      get("MAIL_FROM", "admin@jsonapi.com"),
		TrustProxy:    get("TRUST_PROXY", "false") == "true",
		AppEnv:        get("APP_ENV", "production"),
		JWTTTL:        24 * time.Hour,
		ResetTokenTTL: 60 * time.Minute,
	}

	var err error
	if c.SMTPPort, err = atoi("SMTP_PORT", "2525"); err != nil {
		return nil, err
	}
	if c.ScheduleHours, err = atoi("SCHEDULE_HOUR", "0"); err != nil {
		return nil, err
	}
	if v := os.Getenv("RESET_TOKEN_TTL"); v != "" {
		if c.ResetTokenTTL, err = time.ParseDuration(v); err != nil {
			return nil, fmt.Errorf("RESET_TOKEN_TTL: %w", err)
		}
	}

	if c.MongoURI == "" {
		if link := os.Getenv("DB_LINK"); link != "" {
			c.MongoURI = "mongodb+srv://" + link + "?retryWrites=true&w=majority"
		}
	}
	if c.MongoDB == "" {
		c.MongoDB = DatabaseFromURI(c.MongoURI)
	}

	origins := get("CORS_ALLOWED_ORIGINS", c.AppURLClient)
	for _, o := range strings.Split(origins, ",") {
		if o = strings.TrimRight(strings.TrimSpace(o), "/"); o != "" {
			c.AllowedOrigins = append(c.AllowedOrigins, o)
		}
	}
	return c, nil
}

// Validate reports settings that make the server unsafe or unable to start.
// It returns warnings for settings that work but are weak.
func (c *Config) Validate() (warnings []string, err error) {
	switch {
	case c.Store == "memory":
		warnings = append(warnings, "STORE=memory: data is kept in memory and lost on restart")
	case c.Store != "mongo":
		return nil, errors.New(`STORE must be "mongo" or "memory"`)
	case c.MongoURI == "":
		return nil, errors.New("set MONGODB_URI (or the legacy DB_LINK)")
	}
	if c.JWTSecret == "" {
		return nil, errors.New("set JWT_SECRET to a long random value (for example: openssl rand -hex 32)")
	}
	if c.JWTSecret == "token" || c.JWTSecret == "secret" {
		return nil, errors.New("JWT_SECRET still has the sample value; set a long random value")
	}
	if len(c.JWTSecret) < 32 {
		warnings = append(warnings, "JWT_SECRET is shorter than 32 characters")
	}
	if c.SMTPUser == "" || c.SMTPPassword == "" {
		warnings = append(warnings, "no SMTP credentials: password-reset e-mails are only logged")
	}
	return warnings, nil
}

// DatabaseFromURI returns the database named in a MongoDB connection string,
// or "test" (the driver default Mongoose used) when none is given.
func DatabaseFromURI(uri string) string {
	rest := uri
	if i := strings.Index(rest, "://"); i >= 0 {
		rest = rest[i+3:]
	}
	if i := strings.IndexAny(rest, "?"); i >= 0 {
		rest = rest[:i]
	}
	if i := strings.Index(rest, "/"); i >= 0 {
		if db := rest[i+1:]; db != "" {
			return db
		}
	}
	return "test"
}

func get(key, def string) string {
	if v, ok := os.LookupEnv(key); ok && v != "" {
		return v
	}
	return def
}

func atoi(key, def string) (int, error) {
	n, err := strconv.Atoi(get(key, def))
	if err != nil || n < 0 {
		return 0, fmt.Errorf("%s must be a positive whole number", key)
	}
	return n, nil
}

func firstNonEmpty(v ...string) string {
	for _, s := range v {
		if s != "" {
			return s
		}
	}
	return ""
}

// loadDotEnv sets variables from a KEY=VALUE file without overriding
// variables that are already set in the environment.
func loadDotEnv(path string) error {
	f, err := os.Open(path)
	if err != nil {
		return err
	}
	defer f.Close()
	sc := bufio.NewScanner(f)
	for sc.Scan() {
		line := strings.TrimSpace(sc.Text())
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		line = strings.TrimPrefix(line, "export ")
		k, v, ok := strings.Cut(line, "=")
		if !ok {
			continue
		}
		k = strings.TrimSpace(k)
		v = strings.TrimSpace(v)
		if len(v) >= 2 && (v[0] == '"' && v[len(v)-1] == '"' || v[0] == '\'' && v[len(v)-1] == '\'') {
			v = v[1 : len(v)-1]
		}
		if _, set := os.LookupEnv(k); !set {
			os.Setenv(k, v)
		}
	}
	return sc.Err()
}
