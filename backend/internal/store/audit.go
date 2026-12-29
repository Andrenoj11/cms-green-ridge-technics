package store

import (
	"context"
	"database/sql"
)

type AuditEntry struct {
	ID        int64  `json:"id"`
	UserID    *int64 `json:"userId"`
	UserName  string `json:"userName"`
	Action    string `json:"action"`
	Target    string `json:"target"`
	Detail    string `json:"detail"`
	CreatedAt string `json:"createdAt"`
}

func (s *Store) Audit(ctx context.Context, user *User, action, target, detail string) {
	var id any
	name := "system"
	if user != nil {
		id, name = user.ID, user.Name
	}
	// Audit failures must not block the user's action.
	_, _ = s.DB.ExecContext(ctx, `INSERT INTO audit_log (user_id, user_name, action, target, detail, created_at) VALUES (?, ?, ?, ?, ?, ?)`,
		id, name, action, truncate(target, 300), truncate(detail, 1000), now())
}

// ListAudit returns entries older than before (0 = newest), newest first.
func (s *Store) ListAudit(ctx context.Context, before int64, limit int) ([]AuditEntry, error) {
	if before <= 0 {
		before = 1<<62 - 1
	}
	rows, err := s.DB.QueryContext(ctx, `SELECT id, user_id, user_name, action, target, detail, created_at FROM audit_log WHERE id < ? ORDER BY id DESC LIMIT ?`, before, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []AuditEntry{}
	for rows.Next() {
		var a AuditEntry
		var uid sql.NullInt64
		if err := rows.Scan(&a.ID, &uid, &a.UserName, &a.Action, &a.Target, &a.Detail, &a.CreatedAt); err != nil {
			return nil, err
		}
		a.UserID = nullInt(uid)
		out = append(out, a)
	}
	return out, rows.Err()
}

// LastAuditID changes whenever something is logged, including by CLI commands.
func (s *Store) LastAuditID(ctx context.Context) (int64, error) {
	var id int64
	err := s.DB.QueryRowContext(ctx, `SELECT COALESCE(MAX(id), 0) FROM audit_log`).Scan(&id)
	return id, err
}

// HasAudit reports whether the action was logged for the target.
func (s *Store) HasAudit(ctx context.Context, action, target string) (bool, error) {
	var n int
	err := s.DB.QueryRowContext(ctx, `SELECT COUNT(*) FROM audit_log WHERE action = ? AND target = ?`, action, target).Scan(&n)
	return n > 0, err
}
