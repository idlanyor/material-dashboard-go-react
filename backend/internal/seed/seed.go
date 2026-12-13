// Package seed fills the database with the demo admin account, like the
// original "npm run seed" script.
package seed

import (
	"context"
	"time"

	"golang.org/x/crypto/bcrypt"

	"github.com/material-dashboard/backend/internal/store"
)

const (
	AdminEmail    = "admin@jsonapi.com"
	AdminPassword = "secret"
)

// Admin creates the demo admin (admin@jsonapi.com / secret). It returns
// store.ErrDuplicateEmail when the account already exists.
func Admin(ctx context.Context, s store.Store) error {
	hash, err := bcrypt.GenerateFromPassword([]byte(AdminPassword), bcrypt.DefaultCost)
	if err != nil {
		return err
	}
	now := time.Now().UTC()
	img := "../../images/admin.jpg"
	return s.CreateUser(ctx, &store.User{
		ID:           store.AdminID,
		Name:         "Admin",
		Email:        AdminEmail,
		Password:     string(hash),
		ProfileImage: &img,
		CreatedAt:    &now,
		UpdatedAt:    &now,
	})
}

// Reseed clears every collection and creates the demo admin again.
func Reseed(ctx context.Context, s store.Store) error {
	if err := s.Clear(ctx); err != nil {
		return err
	}
	return Admin(ctx, s)
}
