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

func (s *Store) ListMedia(ctx context.Context, query string, limit, offset int) (MediaPage, error) {
	where, args := "", []any{}
	if q := strings.TrimSpace(query); q != "" {
		where = ` WHERE m.filename LIKE ? ESCAPE '\' OR m.alt LIKE ? ESCAPE '\'`
		like := "%" + strings.NewReplacer(`\`, `\\`, `%`, `\%`, `_`, `\_`).Replace(q) + "%"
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
