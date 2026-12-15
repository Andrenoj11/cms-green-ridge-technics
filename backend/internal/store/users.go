package store

import (
	"context"
	"database/sql"
	"time"
)

type User struct {
	ID           int64   `json:"id"`
	Email        string  `json:"email"`
	Name         string  `json:"name"`
	Role         string  `json:"role"`
	Active       bool    `json:"active"`
	CreatedAt    string  `json:"createdAt"`
	LastLoginAt  *string `json:"lastLoginAt"`
	PasswordHash string  `json:"-"`
}

const userCols = `id, email, name, role, active, created_at, last_login_at, password_hash`

func scanUser(row interface{ Scan(...any) error }) (User, error) {
	var u User
	var last sql.NullString
	err := row.Scan(&u.ID, &u.Email, &u.Name, &u.Role, &u.Active, &u.CreatedAt, &last, &u.PasswordHash)
	if last.Valid {
		u.LastLoginAt = &last.String
	}
	return u, err
}

func (s *Store) CountUsers(ctx context.Context) (int, error) {
	var n int
	err := s.DB.QueryRowContext(ctx, `SELECT COUNT(*) FROM users`).Scan(&n)
	return n, err
}

func (s *Store) CountActiveAdmins(ctx context.Context) (int, error) {
	var n int
	err := s.DB.QueryRowContext(ctx, `SELECT COUNT(*) FROM users WHERE role = 'admin' AND active = 1`).Scan(&n)
	return n, err
}

func (s *Store) ListUsers(ctx context.Context) ([]User, error) {
	rows, err := s.DB.QueryContext(ctx, `SELECT `+userCols+` FROM users ORDER BY name COLLATE NOCASE`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	users := []User{}
	for rows.Next() {
		u, err := scanUser(rows)
		if err != nil {
			return nil, err
		}
		users = append(users, u)
	}
	return users, rows.Err()
}

func (s *Store) UserByID(ctx context.Context, id int64) (User, error) {
	u, err := scanUser(s.DB.QueryRowContext(ctx, `SELECT `+userCols+` FROM users WHERE id = ?`, id))
	return u, notFound(err)
}

func (s *Store) UserByEmail(ctx context.Context, email string) (User, error) {
	u, err := scanUser(s.DB.QueryRowContext(ctx, `SELECT `+userCols+` FROM users WHERE email = ?`, email))
	return u, notFound(err)
}

func (s *Store) CreateUser(ctx context.Context, email, name, role, hash string) (User, error) {
	t := now()
	res, err := s.DB.ExecContext(ctx, `INSERT INTO users (email, name, role, password_hash, created_at, updated_at) VALUES (?, ?, ?, ?, ?, ?)`, email, name, role, hash, t, t)
	if isUnique(err) {
		return User{}, ErrConflict
	}
	if err != nil {
		return User{}, err
	}
	id, _ := res.LastInsertId()
	return s.UserByID(ctx, id)
}

type UserUpdate struct {
	Name   *string
	Role   *string
	Active *bool
	Hash   *string
}

func (s *Store) UpdateUser(ctx context.Context, id int64, u UserUpdate) error {
	res, err := s.DB.ExecContext(ctx, `UPDATE users SET
		name = COALESCE(?, name), role = COALESCE(?, role), active = COALESCE(?, active),
		password_hash = COALESCE(?, password_hash), updated_at = ? WHERE id = ?`,
		u.Name, u.Role, u.Active, u.Hash, now(), id)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return ErrNotFound
	}
	return nil
}

func (s *Store) DeleteUser(ctx context.Context, id int64) error {
	res, err := s.DB.ExecContext(ctx, `DELETE FROM users WHERE id = ?`, id)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return ErrNotFound
	}
	return nil
}

func (s *Store) TouchLogin(ctx context.Context, id int64) error {
	_, err := s.DB.ExecContext(ctx, `UPDATE users SET last_login_at = ? WHERE id = ?`, now(), id)
	return err
}

// Sessions

func (s *Store) CreateSession(ctx context.Context, tokenHash []byte, userID int64, ttl time.Duration, ip, ua string) error {
	t := time.Now().UTC()
	_, err := s.DB.ExecContext(ctx, `INSERT INTO sessions (token_hash, user_id, created_at, expires_at, last_seen_at, ip, user_agent) VALUES (?, ?, ?, ?, ?, ?, ?)`,
		tokenHash, userID, t.Format(time.RFC3339Nano), t.Add(ttl).Format(time.RFC3339Nano), t.Format(time.RFC3339Nano), ip, truncate(ua, 300))
	return err
}

// SessionUser returns the active user of a valid session and refreshes its last-seen time.
func (s *Store) SessionUser(ctx context.Context, tokenHash []byte, idle time.Duration) (User, error) {
	t := time.Now().UTC()
	u, err := scanUser(s.DB.QueryRowContext(ctx, `SELECT u.id, u.email, u.name, u.role, u.active, u.created_at, u.last_login_at, u.password_hash
		FROM sessions s JOIN users u ON u.id = s.user_id
		WHERE s.token_hash = ? AND s.expires_at > ? AND s.last_seen_at > ? AND u.active = 1`,
		tokenHash, t.Format(time.RFC3339Nano), t.Add(-idle).Format(time.RFC3339Nano)))
	if err != nil {
		return User{}, notFound(err)
	}
	// Refresh at most once a minute to keep writes low.
	_, _ = s.DB.ExecContext(ctx, `UPDATE sessions SET last_seen_at = ? WHERE token_hash = ? AND last_seen_at < ?`,
		t.Format(time.RFC3339Nano), tokenHash, t.Add(-time.Minute).Format(time.RFC3339Nano))
	return u, nil
}

func (s *Store) DeleteSession(ctx context.Context, tokenHash []byte) error {
	_, err := s.DB.ExecContext(ctx, `DELETE FROM sessions WHERE token_hash = ?`, tokenHash)
	return err
}

// DeleteUserSessions signs a user out everywhere, optionally keeping one session.
func (s *Store) DeleteUserSessions(ctx context.Context, userID int64, keep []byte) error {
	_, err := s.DB.ExecContext(ctx, `DELETE FROM sessions WHERE user_id = ? AND token_hash IS NOT ?`, userID, keep)
	return err
}

func (s *Store) PurgeExpiredSessions(ctx context.Context, idle time.Duration) error {
	t := time.Now().UTC()
	_, err := s.DB.ExecContext(ctx, `DELETE FROM sessions WHERE expires_at <= ? OR last_seen_at <= ?`,
		t.Format(time.RFC3339Nano), t.Add(-idle).Format(time.RFC3339Nano))
	return err
}

func truncate(s string, n int) string {
	if len(s) > n {
		return s[:n]
	}
	return s
}
