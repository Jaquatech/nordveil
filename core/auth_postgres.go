package main

import (
	"context"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// pgAuth stores users and sessions in Postgres.
type pgAuth struct {
	db *pgxpool.Pool
}

func (p pgAuth) UserCount(ctx context.Context) (int, error) {
	var n int
	err := p.db.QueryRow(ctx, `SELECT count(*) FROM users`).Scan(&n)
	return n, err
}

func (p pgAuth) CreateUser(ctx context.Context, username, passwordHash string) error {
	_, err := p.db.Exec(ctx, `INSERT INTO users (username, password_hash) VALUES ($1, $2)`, username, passwordHash)
	return err
}

func (p pgAuth) UserByName(ctx context.Context, username string) (User, bool, error) {
	var u User
	err := p.db.QueryRow(ctx, `SELECT id, username, password_hash FROM users WHERE username = $1`,
		username).Scan(&u.ID, &u.Username, &u.PasswordHash)
	if errors.Is(err, pgx.ErrNoRows) {
		return User{}, false, nil
	}
	if err != nil {
		return User{}, false, err
	}
	return u, true, nil
}

func (p pgAuth) CreateSession(ctx context.Context, tokenHash string, userID int64, expiresAt time.Time) error {
	_, err := p.db.Exec(ctx, `INSERT INTO sessions (token_hash, user_id, expires_at) VALUES ($1, $2, $3)`,
		tokenHash, userID, expiresAt)
	return err
}

func (p pgAuth) SessionByHash(ctx context.Context, tokenHash string) (Session, bool, error) {
	var s Session
	err := p.db.QueryRow(ctx, `SELECT u.username, s.expires_at FROM sessions s
		JOIN users u ON u.id = s.user_id WHERE s.token_hash = $1`, tokenHash).Scan(&s.Username, &s.ExpiresAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return Session{}, false, nil
	}
	if err != nil {
		return Session{}, false, err
	}
	return s, true, nil
}

func (p pgAuth) DeleteSession(ctx context.Context, tokenHash string) error {
	_, err := p.db.Exec(ctx, `DELETE FROM sessions WHERE token_hash = $1`, tokenHash)
	return err
}
