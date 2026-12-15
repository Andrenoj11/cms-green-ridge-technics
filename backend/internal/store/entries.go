package store

import (
	"context"
	"database/sql"
	"encoding/json"
)

type Entry struct {
	ID            int64          `json:"id"`
	Collection    string         `json:"collection"`
	Slug          string         `json:"slug"`
	Position      int            `json:"position"`
	Data          map[string]any `json:"data"`
	Status        string         `json:"status"` // draft | published | changed
	CreatedAt     string         `json:"createdAt"`
	UpdatedAt     string         `json:"updatedAt"`
	PublishedAt   *string        `json:"publishedAt"`
	UpdatedBy     string         `json:"updatedBy"`
	PublishedBy   string         `json:"publishedBy"`
	draftRaw      string
	publishedRaw  sql.NullString
	publishedSlug sql.NullString
}

// PublishedData returns the live data and slug, or ok=false if the entry is not published.
func (e Entry) PublishedData() (map[string]any, string, bool) {
	if !e.publishedRaw.Valid {
		return nil, "", false
	}
	var m map[string]any
	if err := json.Unmarshal([]byte(e.publishedRaw.String), &m); err != nil {
		return nil, "", false
	}
	return m, e.publishedSlug.String, true
}

const entryCols = `e.id, e.collection, e.slug, e.position, e.draft, e.published, e.published_slug,
	e.created_at, e.updated_at, e.published_at, COALESCE(uu.name, ''), COALESCE(pu.name, '')`
const entryFrom = ` FROM entries e LEFT JOIN users uu ON uu.id = e.updated_by LEFT JOIN users pu ON pu.id = e.published_by `

func scanEntry(row interface{ Scan(...any) error }) (Entry, error) {
	var e Entry
	var pubAt sql.NullString
	err := row.Scan(&e.ID, &e.Collection, &e.Slug, &e.Position, &e.draftRaw, &e.publishedRaw, &e.publishedSlug,
		&e.CreatedAt, &e.UpdatedAt, &pubAt, &e.UpdatedBy, &e.PublishedBy)
	if err != nil {
		return e, err
	}
	if pubAt.Valid {
		e.PublishedAt = &pubAt.String
	}
	if err := json.Unmarshal([]byte(e.draftRaw), &e.Data); err != nil {
		return e, err
	}
	switch {
	case !e.publishedRaw.Valid:
		e.Status = "draft"
	case e.publishedRaw.String == e.draftRaw && e.publishedSlug.String == e.Slug:
		e.Status = "published"
	default:
		e.Status = "changed"
	}
	return e, nil
}

func (s *Store) ListEntries(ctx context.Context, collection string) ([]Entry, error) {
	rows, err := s.DB.QueryContext(ctx, `SELECT `+entryCols+entryFrom+`WHERE e.collection = ? ORDER BY e.position, e.id`, collection)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Entry{}
	for rows.Next() {
		e, err := scanEntry(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, e)
	}
	return out, rows.Err()
}

// AllEntries returns every entry, ordered for the public bundle.
func (s *Store) AllEntries(ctx context.Context) ([]Entry, error) {
	rows, err := s.DB.QueryContext(ctx, `SELECT `+entryCols+entryFrom+`ORDER BY e.collection, e.position, e.id`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Entry{}
	for rows.Next() {
		e, err := scanEntry(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, e)
	}
	return out, rows.Err()
}

func (s *Store) Entry(ctx context.Context, id int64) (Entry, error) {
	e, err := scanEntry(s.DB.QueryRowContext(ctx, `SELECT `+entryCols+entryFrom+`WHERE e.id = ?`, id))
	return e, notFound(err)
}

func (s *Store) Singleton(ctx context.Context, collection string) (Entry, error) {
	e, err := scanEntry(s.DB.QueryRowContext(ctx, `SELECT `+entryCols+entryFrom+`WHERE e.collection = ? ORDER BY e.id LIMIT 1`, collection))
	return e, notFound(err)
}

func (s *Store) CreateEntry(ctx context.Context, collection, slug string, data map[string]any, userID int64) (Entry, error) {
	raw, err := json.Marshal(data)
	if err != nil {
		return Entry{}, err
	}
	t := now()
	res, err := s.DB.ExecContext(ctx, `INSERT INTO entries (collection, slug, position, draft, created_at, updated_at, updated_by)
		VALUES (?, ?, (SELECT COALESCE(MAX(position), -1) + 1 FROM entries WHERE collection = ?), ?, ?, ?, ?)`,
		collection, slug, collection, string(raw), t, t, nullUser(userID))
	if isUnique(err) {
		return Entry{}, ErrConflict
	}
	if err != nil {
		return Entry{}, err
	}
	id, _ := res.LastInsertId()
	return s.Entry(ctx, id)
}

func (s *Store) SaveDraft(ctx context.Context, id int64, slug string, data map[string]any, userID int64) error {
	raw, err := json.Marshal(data)
	if err != nil {
		return err
	}
	res, err := s.DB.ExecContext(ctx, `UPDATE entries SET slug = ?, draft = ?, updated_at = ?, updated_by = ? WHERE id = ?`,
		slug, string(raw), now(), nullUser(userID), id)
	if isUnique(err) {
		return ErrConflict
	}
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return ErrNotFound
	}
	return nil
}

// Publish makes the given (already validated) data live and stores it as the draft too.
func (s *Store) Publish(ctx context.Context, id int64, slug string, data map[string]any, userID int64) error {
	raw, err := json.Marshal(data)
	if err != nil {
		return err
	}
	t := now()
	res, err := s.DB.ExecContext(ctx, `UPDATE entries SET slug = ?, draft = ?, published = ?, published_slug = ?,
		updated_at = ?, updated_by = ?, published_at = ?, published_by = ? WHERE id = ?`,
		slug, string(raw), string(raw), slug, t, nullUser(userID), t, nullUser(userID), id)
	if isUnique(err) {
		return ErrConflict
	}
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return ErrNotFound
	}
	return nil
}

func (s *Store) Unpublish(ctx context.Context, id int64, userID int64) error {
	_, err := s.DB.ExecContext(ctx, `UPDATE entries SET published = NULL, published_slug = NULL, published_at = NULL,
		published_by = NULL, updated_at = ?, updated_by = ? WHERE id = ?`, now(), nullUser(userID), id)
	return err
}

// DiscardDraft resets the draft to the published version.
func (s *Store) DiscardDraft(ctx context.Context, id int64, userID int64) error {
	_, err := s.DB.ExecContext(ctx, `UPDATE entries SET draft = published, slug = published_slug, updated_at = ?, updated_by = ?
		WHERE id = ? AND published IS NOT NULL`, now(), nullUser(userID), id)
	return err
}

func (s *Store) DeleteEntry(ctx context.Context, id int64) error {
	res, err := s.DB.ExecContext(ctx, `DELETE FROM entries WHERE id = ?`, id)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return ErrNotFound
	}
	return nil
}

// Reorder sets positions following ids; ids must all belong to the collection.
func (s *Store) Reorder(ctx context.Context, collection string, ids []int64) error {
	tx, err := s.DB.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	for i, id := range ids {
		res, err := tx.ExecContext(ctx, `UPDATE entries SET position = ? WHERE id = ? AND collection = ?`, i, id, collection)
		if err != nil {
			return err
		}
		if n, _ := res.RowsAffected(); n == 0 {
			return ErrNotFound
		}
	}
	return tx.Commit()
}

func (s *Store) CountEntries(ctx context.Context) (int, error) {
	var n int
	err := s.DB.QueryRowContext(ctx, `SELECT COUNT(*) FROM entries`).Scan(&n)
	return n, err
}

// EntriesUsing lists entries whose draft or published data contains the text (e.g. a media URL).
func (s *Store) EntriesUsing(ctx context.Context, needle string) ([]Entry, error) {
	rows, err := s.DB.QueryContext(ctx, `SELECT `+entryCols+entryFrom+`WHERE instr(e.draft, ?) > 0 OR instr(COALESCE(e.published, ''), ?) > 0`, needle, needle)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Entry{}
	for rows.Next() {
		e, err := scanEntry(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, e)
	}
	return out, rows.Err()
}

func nullUser(id int64) any {
	if id == 0 {
		return nil
	}
	return id
}
