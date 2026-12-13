package seed

import (
	"context"
	"errors"
	"testing"

	"golang.org/x/crypto/bcrypt"

	"github.com/material-dashboard/backend/internal/store"
)

func TestAdminAndReseed(t *testing.T) {
	ctx := context.Background()
	s := store.NewMemory()
	if err := Admin(ctx, s); err != nil {
		t.Fatal(err)
	}
	u, err := s.UserByEmail(ctx, AdminEmail)
	if err != nil {
		t.Fatal(err)
	}
	if u.ID != store.AdminID {
		t.Errorf("admin id = %v", u.ID)
	}
	if bcrypt.CompareHashAndPassword([]byte(u.Password), []byte(AdminPassword)) != nil {
		t.Error("admin password is not the bcrypt hash of the demo password")
	}
	if err := Admin(ctx, s); !errors.Is(err, store.ErrDuplicateEmail) {
		t.Errorf("second Admin: got %v, want ErrDuplicateEmail", err)
	}

	if err := s.CreateUser(ctx, &store.User{Name: "X", Email: "x@y.z", Password: "h"}); err != nil {
		t.Fatal(err)
	}
	if err := Reseed(ctx, s); err != nil {
		t.Fatal(err)
	}
	if _, err := s.UserByEmail(ctx, "x@y.z"); !errors.Is(err, store.ErrNotFound) {
		t.Errorf("reseed kept other users: %v", err)
	}
	if _, err := s.UserByEmail(ctx, AdminEmail); err != nil {
		t.Errorf("reseed lost admin: %v", err)
	}
}
