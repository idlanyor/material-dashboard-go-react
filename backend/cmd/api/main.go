// Command api runs the Material Dashboard API.
//
//	api            start the HTTP server (same as "api serve")
//	api seed       create the demo admin (admin@jsonapi.com / secret)
//	api clear      delete all users and reset requests
package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/material-dashboard/backend/internal/auth"
	"github.com/material-dashboard/backend/internal/config"
	"github.com/material-dashboard/backend/internal/httpapi"
	"github.com/material-dashboard/backend/internal/mail"
	"github.com/material-dashboard/backend/internal/seed"
	"github.com/material-dashboard/backend/internal/store"
)

func main() {
	envFile := flag.String("env", ".env", "optional KEY=VALUE file to load")
	flag.Parse()
	slog.SetDefault(slog.New(slog.NewTextHandler(os.Stdout, nil)))

	if err := run(flag.Arg(0), *envFile); err != nil {
		slog.Error("fatal", "err", err)
		os.Exit(1)
	}
}

func run(cmd, envFile string) error {
	cfg, err := config.Load(envFile)
	if err != nil {
		return err
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	switch cmd {
	case "", "serve":
		return serve(ctx, cfg)
	case "seed", "clear":
		if cfg.MongoURI == "" {
			return errors.New("set MONGODB_URI (or the legacy DB_LINK)")
		}
		st, err := store.NewMongo(ctx, cfg.MongoURI, cfg.MongoDB)
		if err != nil {
			return err
		}
		defer st.Close(context.Background())
		if cmd == "clear" {
			if err := st.Clear(ctx); err != nil {
				return err
			}
			slog.Info("DB cleared")
			return nil
		}
		if err := seed.Admin(ctx, st); err != nil {
			if errors.Is(err, store.ErrDuplicateEmail) {
				slog.Info("admin already exists")
				return nil
			}
			return err
		}
		slog.Info("DB seeded", "email", seed.AdminEmail)
		return nil
	default:
		return fmt.Errorf("unknown command %q (use serve, seed or clear)", cmd)
	}
}

func serve(ctx context.Context, cfg *config.Config) error {
	warnings, err := cfg.Validate()
	if err != nil {
		return err
	}
	for _, w := range warnings {
		slog.Warn(w)
	}

	var st store.Store
	if cfg.Store == "memory" {
		st = store.NewMemory()
		if err := seed.Admin(ctx, st); err != nil {
			return err
		}
	} else {
		m, err := store.NewMongo(ctx, cfg.MongoURI, cfg.MongoDB)
		if err != nil {
			return err
		}
		st = m
		slog.Info("DB connection", "database", cfg.MongoDB)
	}
	defer st.Close(context.Background())

	var mailer mail.Mailer = mail.Log{ShowLinks: cfg.AppEnv == "development"}
	if cfg.SMTPUser != "" && cfg.SMTPPassword != "" {
		mailer = mail.SMTP{Host: cfg.SMTPHost, Port: cfg.SMTPPort, User: cfg.SMTPUser, Password: cfg.SMTPPassword, From: cfg.MailFrom}
	}

	srv := &http.Server{
		Addr:              ":" + cfg.Port,
		Handler:           httpapi.New(cfg, st, auth.NewTokens(cfg.JWTSecret, cfg.JWTTTL), mailer).Handler(),
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       15 * time.Second,
		WriteTimeout:      30 * time.Second,
		IdleTimeout:       60 * time.Second,
	}

	if cfg.ScheduleHours > 0 {
		go reseedEvery(ctx, time.Duration(cfg.ScheduleHours)*time.Hour, st)
	}

	errCh := make(chan error, 1)
	go func() {
		slog.Info("Server listening", "port", cfg.Port)
		errCh <- srv.ListenAndServe()
	}()

	select {
	case err := <-errCh:
		if !errors.Is(err, http.ErrServerClosed) {
			return err
		}
	case <-ctx.Done():
		slog.Info("shutting down")
		shutdownCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		if err := srv.Shutdown(shutdownCtx); err != nil {
			return err
		}
	}
	return nil
}

// reseedEvery replaces the cron job of the Node API: every interval the
// database is wiped and the demo admin is created again (demo servers only).
func reseedEvery(ctx context.Context, every time.Duration, st store.Store) {
	t := time.NewTicker(every)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
			if err := seed.Reseed(ctx, st); err != nil {
				slog.Error("reseed", "err", err)
				continue
			}
			slog.Info("DB reseeded")
		}
	}
}
