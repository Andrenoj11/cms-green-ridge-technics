package store

import (
	"context"
	"encoding/json"
	"strings"
)

type Media struct {
	ID         int64             `json:"id"`
	StorageKey string            `json:"-"`
	URL        string            `json:"url"`
	Filename   string            `json:"filename"`
	Mime       string            `json:"mime"`
	Size       int64             `json:"size"`
	Width      int               `json:"width"`
	Height     int               `json:"height"`
	Alt        map[string]string `json:"alt"`
	CreatedAt  string            `json:"createdAt"`
	CreatedBy  string            `json:"createdBy"`
}

const mediaCols = `m.id, m.storage_key, m.url, m.filename, m.mime, m.size, m.width, m.height, m.alt, m.created_at, COALESCE(u.name, '')`
const mediaFrom = ` FROM media m LEFT JOIN users u ON u.id = m.created_by `

func scanMedia(row interface{ Scan(...any) error }) (Media, error) {
	var m Media
	var alt string
	err := row.Scan(&m.ID, &m.StorageKey, &m.URL, &m.Filename, &m.Mime, &m.Size, &m.Width, &m.Height, &alt, &m.CreatedAt, &m.CreatedBy)
	if err != nil {
		return m, err
	}
	m.Alt = map[string]string{}
	_ = json.Unmarshal([]byte(alt), &m.Alt)
	return m, nil
}

type MediaPage struct {
	Items []Media `json:"items"`
	Total int     `json:"total"`
}

// ListMedia returns the newest media first. kind is "image", "pdf" or "" for both.
func (s *Store) ListMedia(ctx context.Context, query, kind string, limit, offset int) (MediaPage, error) {
	where, args := ` WHERE 1`, []any{}
	switch kind {
	case "image":
		where += ` AND m.mime LIKE 'image/%'`
	case "pdf":
		where += ` AND m.mime = 'application/pdf'`
	}
	if q := strings.TrimSpace(query); q != "" {
		where += ` AND (m.filename LIKE ? ESCAPE '\' OR m.alt LIKE ? ESCAPE '\')`
		like := "%" + likeEscape(q) + "%"
		args = append(args, like, like)
	}
	page := MediaPage{Items: []Media{}}
	if err := s.DB.QueryRowContext(ctx, `SELECT COUNT(*) FROM media m`+where, args...).Scan(&page.Total); err != nil {
		return page, err
	}
	rows, err := s.DB.QueryContext(ctx, `SELECT `+mediaCols+mediaFrom+where+` ORDER BY m.id DESC LIMIT ? OFFSET ?`, append(args, limit, offset)...)
	if err != nil {
		return page, err
	}
	defer rows.Close()
	for rows.Next() {
		m, err := scanMedia(rows)
		if err != nil {
			return page, err
		}
		page.Items = append(page.Items, m)
	}
	return page, rows.Err()
}

func (s *Store) AllMedia(ctx context.Context) ([]Media, error) {
	rows, err := s.DB.QueryContext(ctx, `SELECT `+mediaCols+mediaFrom+` ORDER BY m.id`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Media{}
	for rows.Next() {
		m, err := scanMedia(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, m)
	}
	return out, rows.Err()
}

func (s *Store) MediaByID(ctx context.Context, id int64) (Media, error) {
	m, err := scanMedia(s.DB.QueryRowContext(ctx, `SELECT `+mediaCols+mediaFrom+`WHERE m.id = ?`, id))
	return m, notFound(err)
}

func (s *Store) CreateMedia(ctx context.Context, m Media, userID int64) (Media, error) {
	alt, _ := json.Marshal(m.Alt)
	res, err := s.DB.ExecContext(ctx, `INSERT INTO media (storage_key, url, filename, mime, size, width, height, alt, created_at, created_by)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		m.StorageKey, m.URL, m.Filename, m.Mime, m.Size, m.Width, m.Height, string(alt), now(), nullUser(userID))
	if err != nil {
		return Media{}, err
	}
	id, _ := res.LastInsertId()
	return s.MediaByID(ctx, id)
}

func (s *Store) UpdateMediaAlt(ctx context.Context, id int64, alt map[string]string) error {
	raw, _ := json.Marshal(alt)
	res, err := s.DB.ExecContext(ctx, `UPDATE media SET alt = ? WHERE id = ?`, string(raw), id)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return ErrNotFound
	}
	return nil
}

func (s *Store) DeleteMedia(ctx context.Context, id int64) error {
	_, err := s.DB.ExecContext(ctx, `DELETE FROM media WHERE id = ?`, id)
	return err
}

// RebaseMediaURL replaces the URL prefix from with to in every media row and in
// every draft, development and production entry, for moving images to a new address (for
// example from https://<ip>/files/ to https://cms.<domain>/files/). Both
// prefixes should end in "/" so that only whole path segments match.
func (s *Store) RebaseMediaURL(ctx context.Context, from, to string) (media, entries int64, err error) {
	tx, err := s.DB.BeginTx(ctx, nil)
	if err != nil {
		return 0, 0, err
	}
	defer tx.Rollback()
	res, err := tx.ExecContext(ctx,
		`UPDATE media SET url = ? || substr(url, ?) WHERE substr(url, 1, ?) = ?`,
		to, len(from)+1, len(from), from)
	if err != nil {
		return 0, 0, err
	}
	media, _ = res.RowsAffected()
	pattern := "%" + likeEscape(from) + "%"
	res, err = tx.ExecContext(ctx,
		`UPDATE entries SET draft = replace(draft, ?1, ?2), published = replace(published, ?1, ?2), dev = replace(dev, ?1, ?2)
		 WHERE draft LIKE ?3 ESCAPE '\' OR published LIKE ?3 ESCAPE '\' OR dev LIKE ?3 ESCAPE '\'`,
		from, to, pattern)
	if err != nil {
		return 0, 0, err
	}
	entries, _ = res.RowsAffected()
	return media, entries, tx.Commit()
}

// likeEscape escapes the LIKE wildcards in s, for use with ESCAPE '\'.
func likeEscape(s string) string {
	return strings.NewReplacer(`\`, `\\`, `%`, `\%`, `_`, `\_`).Replace(s)
}
