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
	Status        string         `json:"status"`    // draft compared with production: draft | published | changed
	DevStatus     string         `json:"devStatus"` // the same, compared with the development site
	Pending       bool           `json:"pending"`   // development and production differ
	DevAt         *string        `json:"devAt"`
	CreatedAt     string         `json:"createdAt"`
	UpdatedAt     string         `json:"updatedAt"`
	PublishedAt   *string        `json:"publishedAt"`
	UpdatedBy     string         `json:"updatedBy"`
	PublishedBy   string         `json:"publishedBy"`
	draftRaw      string
	publishedRaw  sql.NullString
	publishedSlug sql.NullString
	devRaw        sql.NullString
	devSlug       sql.NullString
	livePosition  int
}

// LivePosition is the place of the entry on production.
func (e Entry) LivePosition() int { return e.livePosition }

// DevData returns the data and slug on the development site, or ok=false if the entry is not there.
func (e Entry) DevData() (map[string]any, string, bool) { return decode(e.devRaw, e.devSlug) }

// PublishedData returns the production data and slug, or ok=false if the entry is not published.
func (e Entry) PublishedData() (map[string]any, string, bool) {
	return decode(e.publishedRaw, e.publishedSlug)
}

func decode(raw, slug sql.NullString) (map[string]any, string, bool) {
	if !raw.Valid {
		return nil, "", false
	}
	var m map[string]any
	if err := json.Unmarshal([]byte(raw.String), &m); err != nil {
		return nil, "", false
	}
	return m, slug.String, true
}

const entryCols = `e.id, e.collection, e.slug, e.position, e.draft, e.published, e.published_slug,
	e.dev, e.dev_slug, e.dev_at, COALESCE(e.published_position, e.position),
	e.created_at, e.updated_at, e.published_at, COALESCE(uu.name, ''), COALESCE(pu.name, '')`
const entryFrom = ` FROM entries e LEFT JOIN users uu ON uu.id = e.updated_by LEFT JOIN users pu ON pu.id = e.published_by `

func scanEntry(row interface{ Scan(...any) error }) (Entry, error) {
	var e Entry
	var pubAt, devAt sql.NullString
	err := row.Scan(&e.ID, &e.Collection, &e.Slug, &e.Position, &e.draftRaw, &e.publishedRaw, &e.publishedSlug,
		&e.devRaw, &e.devSlug, &devAt, &e.livePosition,
		&e.CreatedAt, &e.UpdatedAt, &pubAt, &e.UpdatedBy, &e.PublishedBy)
	if err != nil {
		return e, err
	}
	if pubAt.Valid {
		e.PublishedAt = &pubAt.String
	}
	if devAt.Valid {
		e.DevAt = &devAt.String
	}
	if err := json.Unmarshal([]byte(e.draftRaw), &e.Data); err != nil {
		return e, err
	}
	e.Status = e.compare(e.publishedRaw, e.publishedSlug)
	e.DevStatus = e.compare(e.devRaw, e.devSlug)
	e.Pending = e.devRaw != e.publishedRaw || e.devSlug.String != e.publishedSlug.String
	return e, nil
}

// compare tells how the draft relates to the copy on a site.
func (e Entry) compare(raw, slug sql.NullString) string {
	switch {
	case !raw.Valid:
		return "draft"
	case raw.String == e.draftRaw && slug.String == e.Slug:
		return "published"
	}
	return "changed"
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

// AllEntries returns every entry in working order.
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

// Publish puts the given (already validated) data on production and development, and stores it as the draft too.
func (s *Store) Publish(ctx context.Context, id int64, slug string, data map[string]any, userID int64) error {
	raw, err := json.Marshal(data)
	if err != nil {
		return err
	}
	t := now()
	res, err := s.DB.ExecContext(ctx, `UPDATE entries SET slug = ?, draft = ?, published = ?, published_slug = ?,
		published_position = COALESCE(published_position, position), dev = ?, dev_slug = ?, dev_at = ?,
		updated_at = ?, updated_by = ?, published_at = ?, published_by = ? WHERE id = ?`,
		slug, string(raw), string(raw), slug, string(raw), slug, t, t, nullUser(userID), t, nullUser(userID), id)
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

// PublishDev puts the given (already validated) data on the development site only, and stores it as the draft too.
func (s *Store) PublishDev(ctx context.Context, id int64, slug string, data map[string]any, userID int64) error {
	raw, err := json.Marshal(data)
	if err != nil {
		return err
	}
	t := now()
	res, err := s.DB.ExecContext(ctx, `UPDATE entries SET slug = ?, draft = ?, dev = ?, dev_slug = ?, dev_at = ?,
		updated_at = ?, updated_by = ? WHERE id = ?`,
		slug, string(raw), string(raw), slug, t, t, nullUser(userID), id)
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

// Unpublish takes the entry off production. The development site keeps it.
func (s *Store) Unpublish(ctx context.Context, id int64, userID int64) error {
	_, err := s.DB.ExecContext(ctx, `UPDATE entries SET published = NULL, published_slug = NULL, published_at = NULL,
		published_by = NULL, published_position = NULL, updated_at = ?, updated_by = ? WHERE id = ?`, now(), nullUser(userID), id)
	return err
}

// UnpublishDev takes the entry off the development site. Production keeps it.
func (s *Store) UnpublishDev(ctx context.Context, id int64, userID int64) error {
	_, err := s.DB.ExecContext(ctx, `UPDATE entries SET dev = NULL, dev_slug = NULL, dev_at = NULL,
		updated_at = ?, updated_by = ? WHERE id = ?`, now(), nullUser(userID), id)
	return err
}

// Release copies the development version of the entries to production, all or
// nothing. An entry that was taken off development is taken off production.
// For the collections in orders, production also gets the working order.
func (s *Store) Release(ctx context.Context, ids []int64, orders []string, userID int64) error {
	tx, err := s.DB.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	t := now()
	for _, id := range ids {
		res, err := tx.ExecContext(ctx, `UPDATE entries SET published = dev, published_slug = dev_slug,
			published_at = CASE WHEN dev IS NULL THEN NULL ELSE ? END,
			published_by = CASE WHEN dev IS NULL THEN NULL ELSE ? END,
			published_position = CASE WHEN dev IS NULL THEN NULL ELSE COALESCE(published_position, position) END
			WHERE id = ?`, t, nullUser(userID), id)
		if err != nil {
			return err
		}
		if n, _ := res.RowsAffected(); n == 0 {
			return ErrNotFound
		}
	}
	for _, c := range orders {
		if _, err := tx.ExecContext(ctx, `UPDATE entries SET published_position = position WHERE collection = ? AND published IS NOT NULL`, c); err != nil {
			return err
		}
	}
	// Releasing only part of a slug swap would give two production pages the same address.
	var twice int
	if err := tx.QueryRowContext(ctx, `SELECT COUNT(*) FROM (SELECT 1 FROM entries
		WHERE published IS NOT NULL AND published_slug <> '' GROUP BY collection, published_slug HAVING COUNT(*) > 1)`).Scan(&twice); err != nil {
		return err
	}
	if twice > 0 {
		return ErrConflict
	}
	return tx.Commit()
}

// DiscardDraft resets the draft to the production version, or to the development version.
func (s *Store) DiscardDraft(ctx context.Context, id int64, toDev bool, userID int64) error {
	q := `UPDATE entries SET draft = published, slug = published_slug, updated_at = ?, updated_by = ?
		WHERE id = ? AND published IS NOT NULL`
	if toDev {
		q = `UPDATE entries SET draft = dev, slug = dev_slug, updated_at = ?, updated_by = ? WHERE id = ? AND dev IS NOT NULL`
	}
	_, err := s.DB.ExecContext(ctx, q, now(), nullUser(userID), id)
	if isUnique(err) {
		return ErrConflict
	}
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

// EntriesUsing lists entries whose draft, development or production data contains the text (e.g. a media URL).
func (s *Store) EntriesUsing(ctx context.Context, needle string) ([]Entry, error) {
	rows, err := s.DB.QueryContext(ctx, `SELECT `+entryCols+entryFrom+`WHERE instr(e.draft, ?) > 0 OR instr(COALESCE(e.published, ''), ?) > 0 OR instr(COALESCE(e.dev, ''), ?) > 0`, needle, needle, needle)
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
