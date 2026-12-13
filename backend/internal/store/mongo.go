package store

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"time"

	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo"
	"go.mongodb.org/mongo-driver/v2/mongo/options"
)

// Mongo stores data in the same collections Mongoose used: "users" and
// "passwordresets".
type Mongo struct {
	client *mongo.Client
	users  *mongo.Collection
	resets *mongo.Collection
}

// NewMongo connects, pings the server and makes sure the indexes exist.
func NewMongo(ctx context.Context, uri, database string) (*Mongo, error) {
	client, err := mongo.Connect(options.Client().ApplyURI(uri).SetServerSelectionTimeout(10 * time.Second))
	if err != nil {
		return nil, fmt.Errorf("connect to MongoDB: %w", err)
	}
	if err := client.Ping(ctx, nil); err != nil {
		_ = client.Disconnect(context.Background())
		return nil, fmt.Errorf("ping MongoDB: %w", err)
	}
	db := client.Database(database)
	m := &Mongo{client: client, users: db.Collection("users"), resets: db.Collection("passwordresets")}

	// A unique index stops two accounts from sharing an e-mail address.
	if _, err := m.users.Indexes().CreateOne(ctx, mongo.IndexModel{
		Keys:    bson.D{{Key: "email", Value: 1}},
		Options: options.Index().SetUnique(true).SetName("email_unique"),
	}); err != nil {
		slog.Warn("could not create the unique e-mail index; check for duplicate e-mails in users", "err", err)
	}
	// Reset requests are removed automatically a day after they were made.
	if _, err := m.resets.Indexes().CreateOne(ctx, mongo.IndexModel{
		Keys:    bson.D{{Key: "created_at", Value: 1}},
		Options: options.Index().SetExpireAfterSeconds(24 * 60 * 60).SetName("created_at_ttl"),
	}); err != nil {
		slog.Warn("could not create the passwordresets TTL index", "err", err)
	}
	return m, nil
}

func (m *Mongo) findUser(ctx context.Context, filter bson.D) (*User, error) {
	var u User
	err := m.users.FindOne(ctx, filter).Decode(&u)
	if errors.Is(err, mongo.ErrNoDocuments) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	return &u, nil
}

func (m *Mongo) UserByEmail(ctx context.Context, email string) (*User, error) {
	return m.findUser(ctx, bson.D{{Key: "email", Value: email}})
}

func (m *Mongo) UserByID(ctx context.Context, id bson.ObjectID) (*User, error) {
	return m.findUser(ctx, bson.D{{Key: "_id", Value: id}})
}

func (m *Mongo) CreateUser(ctx context.Context, u *User) error {
	if u.ID.IsZero() {
		u.ID = bson.NewObjectID()
	}
	_, err := m.users.InsertOne(ctx, u)
	if mongo.IsDuplicateKeyError(err) {
		return ErrDuplicateEmail
	}
	return err
}

func (m *Mongo) UpdateUser(ctx context.Context, id bson.ObjectID, upd UserUpdate) error {
	set := bson.D{{Key: "updated_at", Value: time.Now().UTC()}}
	if upd.Name != nil {
		set = append(set, bson.E{Key: "name", Value: *upd.Name})
	}
	if upd.Email != nil {
		set = append(set, bson.E{Key: "email", Value: *upd.Email})
	}
	if upd.PasswordHash != nil {
		set = append(set, bson.E{Key: "password", Value: *upd.PasswordHash})
	}
	if upd.PasswordChangedAt != nil {
		set = append(set, bson.E{Key: "password_changed_at", Value: *upd.PasswordChangedAt})
	}
	res, err := m.users.UpdateByID(ctx, id, bson.D{{Key: "$set", Value: set}})
	if mongo.IsDuplicateKeyError(err) {
		return ErrDuplicateEmail
	}
	if err != nil {
		return err
	}
	if res.MatchedCount == 0 {
		return ErrNotFound
	}
	return nil
}

func (m *Mongo) SavePasswordReset(ctx context.Context, pr *PasswordReset) error {
	if _, err := m.resets.DeleteMany(ctx, bson.D{{Key: "email", Value: pr.Email}}); err != nil {
		return err
	}
	if pr.ID.IsZero() {
		pr.ID = bson.NewObjectID()
	}
	_, err := m.resets.InsertOne(ctx, pr)
	return err
}

func (m *Mongo) PasswordReset(ctx context.Context, email, tokenHash string) (*PasswordReset, error) {
	var pr PasswordReset
	err := m.resets.FindOne(ctx, bson.D{{Key: "email", Value: email}, {Key: "token", Value: tokenHash}}).Decode(&pr)
	if errors.Is(err, mongo.ErrNoDocuments) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	return &pr, nil
}

func (m *Mongo) DeletePasswordResets(ctx context.Context, email string) error {
	_, err := m.resets.DeleteMany(ctx, bson.D{{Key: "email", Value: email}})
	return err
}

func (m *Mongo) Clear(ctx context.Context) error {
	if _, err := m.users.DeleteMany(ctx, bson.D{}); err != nil {
		return err
	}
	_, err := m.resets.DeleteMany(ctx, bson.D{})
	return err
}

func (m *Mongo) Close(ctx context.Context) error { return m.client.Disconnect(ctx) }
