package main

import (
	"context"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
)

// lockUsers serialises changes to users, so a last-administrator check and the change happen together.
// It blocks other writers of users; plain reads, such as sign-in, are not blocked.
const lockUsers = `LOCK TABLE users IN SHARE ROW EXCLUSIVE MODE`

const userColumns = `id, username, name, role, created_at`

// pgAuth stores users and sessions in Postgres.
type pgAuth struct {
	db *pgxpool.Pool
}

func scanUserInfo(row pgx.Row) (UserInfo, error) {
	var u UserInfo
	err := row.Scan(&u.ID, &u.Username, &u.Name, &u.Role, &u.CreatedAt)
	return u, err
}

func (p pgAuth) UserCount(ctx context.Context) (int, error) {
	var n int
	err := p.db.QueryRow(ctx, `SELECT count(*) FROM users`).Scan(&n)
	return n, err
}

func (p pgAuth) CreateUser(ctx context.Context, username, name, passwordHash, role string) (UserInfo, error) {
	u, err := scanUserInfo(p.db.QueryRow(ctx, `INSERT INTO users (username, name, password_hash, role) VALUES ($1, $2, $3, $4)
		RETURNING `+userColumns, username, name, passwordHash, role))
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) && pgErr.Code == "23505" {
		return UserInfo{}, errUsernameTaken
	}
	return u, err
}

func (p pgAuth) ListUsers(ctx context.Context) ([]UserInfo, error) {
	rows, err := p.db.Query(ctx, `SELECT `+userColumns+` FROM users ORDER BY username, id`)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, func(row pgx.CollectableRow) (UserInfo, error) {
		return scanUserInfo(row)
	})
}

// adminsExcept counts the administrators other than id. The caller holds the users lock.
func adminsExcept(ctx context.Context, tx pgx.Tx, id int64) (int, error) {
	var n int
	err := tx.QueryRow(ctx, `SELECT count(*) FROM users WHERE role = 'admin' AND id <> $1`, id).Scan(&n)
	return n, err
}

// UpdateUser changes a user's role and password in one transaction, and removes the user's sessions except
// keepSession. Demoting the last administrator returns errLastAdmin and changes nothing.
func (p pgAuth) UpdateUser(ctx context.Context, id int64, c userChange) (UserInfo, bool, error) {
	tx, err := p.db.Begin(ctx)
	if err != nil {
		return UserInfo{}, false, err
	}
	defer tx.Rollback(ctx) // no-op after a commit

	if _, err := tx.Exec(ctx, lockUsers); err != nil {
		return UserInfo{}, false, err
	}
	current, err := scanUserInfo(tx.QueryRow(ctx, `SELECT `+userColumns+` FROM users WHERE id = $1`, id))
	if errors.Is(err, pgx.ErrNoRows) {
		return UserInfo{}, false, nil
	}
	if err != nil {
		return UserInfo{}, false, err
	}
	if c.role != "" && c.role != roleAdmin && current.Role == roleAdmin {
		n, err := adminsExcept(ctx, tx, id)
		if err != nil {
			return UserInfo{}, false, err
		}
		if n == 0 {
			return UserInfo{}, false, errLastAdmin
		}
	}
	updated, err := scanUserInfo(tx.QueryRow(ctx, `UPDATE users
		SET role = CASE WHEN $2 = '' THEN role ELSE $2 END,
		    password_hash = CASE WHEN $3 = '' THEN password_hash ELSE $3 END,
		    name = COALESCE($4, name)
		WHERE id = $1 RETURNING `+userColumns, id, c.role, c.passwordHash, c.name))
	if err != nil {
		return UserInfo{}, false, err
	}
	if c.role != "" || c.passwordHash != "" {
		if _, err := tx.Exec(ctx, `DELETE FROM sessions WHERE user_id = $1 AND token_hash <> $2`,
			id, c.keepSession); err != nil {
			return UserInfo{}, false, err
		}
	}
	if err := tx.Commit(ctx); err != nil {
		return UserInfo{}, false, err
	}
	return updated, true, nil
}

// DeleteUser removes a user and, through the foreign key, the user's sessions. The last administrator
// cannot be removed: errLastAdmin.
func (p pgAuth) DeleteUser(ctx context.Context, id int64) (bool, error) {
	tx, err := p.db.Begin(ctx)
	if err != nil {
		return false, err
	}
	defer tx.Rollback(ctx) // no-op after a commit

	if _, err := tx.Exec(ctx, lockUsers); err != nil {
		return false, err
	}
	var role string
	err = tx.QueryRow(ctx, `SELECT role FROM users WHERE id = $1`, id).Scan(&role)
	if errors.Is(err, pgx.ErrNoRows) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	if role == roleAdmin {
		n, err := adminsExcept(ctx, tx, id)
		if err != nil {
			return false, err
		}
		if n == 0 {
			return false, errLastAdmin
		}
	}
	if _, err := tx.Exec(ctx, `DELETE FROM users WHERE id = $1`, id); err != nil {
		return false, err
	}
	if err := tx.Commit(ctx); err != nil {
		return false, err
	}
	return true, nil
}

func (p pgAuth) UserByName(ctx context.Context, username string) (User, bool, error) {
	var u User
	err := p.db.QueryRow(ctx, `SELECT id, username, name, password_hash, role FROM users WHERE username = $1`,
		username).Scan(&u.ID, &u.Username, &u.Name, &u.PasswordHash, &u.Role)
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

// SessionByHash reads the user's current role, so a role change applies to the next request.
func (p pgAuth) SessionByHash(ctx context.Context, tokenHash string) (Session, bool, error) {
	var s Session
	err := p.db.QueryRow(ctx, `SELECT u.id, u.username, u.name, u.role, s.expires_at FROM sessions s
		JOIN users u ON u.id = s.user_id WHERE s.token_hash = $1`, tokenHash).
		Scan(&s.UserID, &s.Username, &s.Name, &s.Role, &s.ExpiresAt)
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
