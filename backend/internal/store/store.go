// Package store defines the data the API keeps and two implementations:
// MongoDB (production, same collections as the original Node API) and an
// in-memory store used by tests.
package store

import (
	"context"
	"errors"
	"time"

	"go.mongodb.org/mongo-driver/v2/bson"
)

var (
	ErrNotFound       = errors.New("not found")
	ErrDuplicateEmail = errors.New("email already in use")
)

// AdminID is the fixed id of the seeded demo admin. The original seed used
// mongoose.Types.ObjectId(1), which produces this value; the frontend treats
// the user whose id is reported as 1 as the read-only demo account.
var AdminID = must(bson.ObjectIDFromHex("000000010000000000000000"))

// User is a document in the "users" collection.
type User struct {
	ID                bson.ObjectID `bson:"_id"`
	Name              string        `bson:"name"`
	Email             string        `bson:"email"`
	EmailVerifiedAt   *time.Time    `bson:"email_verified_at,omitempty"`
	Password          string        `bson:"password"` // bcrypt hash
	ProfileImage      *string       `bson:"profile_image,omitempty"`
	CreatedAt         *time.Time    `bson:"created_at,omitempty"`
	UpdatedAt         *time.Time    `bson:"updated_at,omitempty"`
	PasswordChangedAt *time.Time    `bson:"password_changed_at,omitempty"`
}

// UserUpdate lists the fields to change; nil fields are left alone.
type UserUpdate struct {
	Name              *string
	Email             *string
	PasswordHash      *string
	PasswordChangedAt *time.Time
}

// PasswordReset is a document in the "passwordresets" collection. Only a
// SHA-256 hash of the token is stored, never the token itself.
type PasswordReset struct {
	ID        bson.ObjectID `bson:"_id"`
	Email     string        `bson:"email"`
	TokenHash string        `bson:"token"`
	CreatedAt time.Time     `bson:"created_at"`
}

// Store is everything the HTTP layer needs from the database.
type Store interface {
	UserByEmail(ctx context.Context, email string) (*User, error)
	UserByID(ctx context.Context, id bson.ObjectID) (*User, error)
	CreateUser(ctx context.Context, u *User) error
	UpdateUser(ctx context.Context, id bson.ObjectID, upd UserUpdate) error

	// SavePasswordReset replaces any earlier reset request for the same e-mail.
	SavePasswordReset(ctx context.Context, pr *PasswordReset) error
	PasswordReset(ctx context.Context, email, tokenHash string) (*PasswordReset, error)
	DeletePasswordResets(ctx context.Context, email string) error

	// Clear removes all users and reset requests (used by "clear" and reseeding).
	Clear(ctx context.Context) error
	Close(ctx context.Context) error
}

func must[T any](v T, err error) T {
	if err != nil {
		panic(err)
	}
	return v
}
