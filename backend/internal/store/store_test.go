package store

import (
	"context"
	"errors"
	"os"
	"testing"
	"time"
)

// The same checks run against the in-memory store always, and against a real
// MongoDB when MONGODB_TEST_URI is set, for example:
//
//	MONGODB_TEST_URI=mongodb://localhost:27017/md_test go test ./internal/store
func stores(t *testing.T) map[string]Store {
	t.Helper()
	out := map[string]Store{"memory": NewMemory()}
	if uri := os.Getenv("MONGODB_TEST_URI"); uri != "" {
		ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
		defer cancel()
		m, err := NewMongo(ctx, uri, "md_store_test")
		if err != nil {
			t.Fatal(err)
		}
		_ = m.Clear(ctx)
		t.Cleanup(func() { _ = m.Clear(context.Background()); _ = m.Close(context.Background()) })
		out["mongo"] = m
	}
	return out
}

func TestStoreContract(t *testing.T) {
	for name, s := range stores(t) {
		t.Run(name, func(t *testing.T) {
			ctx := context.Background()
			a := &User{Name: "A", Email: "a@example.com", Password: "h"}
			b := &User{Name: "B", Email: "b@example.com", Password: "h"}
			if err := s.CreateUser(ctx, a); err != nil {
				t.Fatal(err)
			}
			if err := s.CreateUser(ctx, b); err != nil {
				t.Fatal(err)
			}
			if err := s.CreateUser(ctx, &User{Name: "dup", Email: "a@example.com"}); !errors.Is(err, ErrDuplicateEmail) {
				t.Errorf("duplicate insert: %v", err)
			}
			if err := s.UpdateUser(ctx, b.ID, UserUpdate{Email: &a.Email}); !errors.Is(err, ErrDuplicateEmail) {
				t.Errorf("duplicate update: %v", err)
			}
			name := "A2"
			if err := s.UpdateUser(ctx, a.ID, UserUpdate{Name: &name}); err != nil {
				t.Fatal(err)
			}
			got, err := s.UserByEmail(ctx, "a@example.com")
			if err != nil || got.Name != "A2" || got.ID != a.ID {
				t.Fatalf("UserByEmail: %+v %v", got, err)
			}
			if _, err := s.UserByEmail(ctx, "none@example.com"); !errors.Is(err, ErrNotFound) {
				t.Errorf("missing user: %v", err)
			}

			if err := s.SavePasswordReset(ctx, &PasswordReset{Email: "a@example.com", TokenHash: "one", CreatedAt: time.Now()}); err != nil {
				t.Fatal(err)
			}
			if err := s.SavePasswordReset(ctx, &PasswordReset{Email: "a@example.com", TokenHash: "two", CreatedAt: time.Now()}); err != nil {
				t.Fatal(err)
			}
			if _, err := s.PasswordReset(ctx, "a@example.com", "one"); !errors.Is(err, ErrNotFound) {
				t.Errorf("older reset token should be replaced: %v", err)
			}
			if _, err := s.PasswordReset(ctx, "a@example.com", "two"); err != nil {
				t.Errorf("newest reset token: %v", err)
			}
			if err := s.DeletePasswordResets(ctx, "a@example.com"); err != nil {
				t.Fatal(err)
			}
			if _, err := s.PasswordReset(ctx, "a@example.com", "two"); !errors.Is(err, ErrNotFound) {
				t.Errorf("deleted reset token: %v", err)
			}
			if err := s.Clear(ctx); err != nil {
				t.Fatal(err)
			}
			if _, err := s.UserByID(ctx, a.ID); !errors.Is(err, ErrNotFound) {
				t.Errorf("after clear: %v", err)
			}
		})
	}
}
