// Package store keeps the client's copy of the server: categories, feeds,
// entries and icons, plus the queue of changes to send back.
package store

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"

	_ "modernc.org/sqlite" // the pure Go driver, so the app needs no cgo and no downloaded library
)

// Store is the database file of the app.
type Store struct {
	db *sql.DB
}

// Category is a Miniflux category.
type Category struct {
	ID     int64
	Title  string
	Unread int
}

// Feed is a subscription.
type Feed struct {
	ID         int64
	CategoryID int64
	IconID     int64
	Title      string
	SiteURL    string
	FeedURL    string
	Unread     int
}

// Entry is an article.
type Entry struct {
	ID          int64
	FeedID      int64
	Status      string
	Starred     bool
	Title       string
	URL         string
	Author      string
	PublishedAt time.Time
	ChangedAt   time.Time
	ContentHTML string
	ContentMD   string
	ReadAt      time.Time
	Enclosures  string // the entry's media URLs, one per line
}

// Filter chooses the entries a list shows.
type Filter struct {
	Status  string // "unread", "read", or "" for both
	FeedID  int64  // 0 for every feed
	Starred bool
	Limit   int
	Offset  int
}

// OutboxItem is a change of the client's own, waiting to be sent.
type OutboxItem struct {
	ID       int64
	Kind     string
	Payload  string
	Attempts int
}

// ErrNotFound reports an entry the store does not have.
var ErrNotFound = errors.New("store: not found")

// Open opens the database at path, creating it and its schema when they are
// missing.
func Open(ctx context.Context, path string) (*Store, error) {
	dsn := "file:" + path + "?_pragma=busy_timeout(5000)&_pragma=foreign_keys(1)&_pragma=journal_mode(WAL)"
	db, err := sql.Open("sqlite", dsn)
	if err != nil {
		return nil, err
	}
	// One connection: the app reads and writes from a few goroutines, and
	// serializing them keeps SQLITE_BUSY away.
	db.SetMaxOpenConns(1)
	if err := migrate(ctx, db); err != nil {
		db.Close()
		return nil, err
	}
	return &Store{db: db}, nil
}

// Close closes the database.
func (s *Store) Close() error { return s.db.Close() }

// schemaVersion is the version of the schema below.
const schemaVersion = 2

// schema is the tables of version 1.
const schema = `
CREATE TABLE IF NOT EXISTS categories (
	id INTEGER PRIMARY KEY,
	title TEXT NOT NULL,
	unread INTEGER NOT NULL DEFAULT 0
);
CREATE TABLE IF NOT EXISTS feeds (
	id INTEGER PRIMARY KEY,
	category_id INTEGER NOT NULL DEFAULT 0,
	title TEXT NOT NULL,
	site_url TEXT NOT NULL DEFAULT '',
	feed_url TEXT NOT NULL DEFAULT '',
	icon_id INTEGER NOT NULL DEFAULT 0,
	unread INTEGER NOT NULL DEFAULT 0,
	updated_at TEXT NOT NULL DEFAULT ''
);
CREATE TABLE IF NOT EXISTS entries (
	id INTEGER PRIMARY KEY,
	feed_id INTEGER NOT NULL,
	status TEXT NOT NULL,
	starred INTEGER NOT NULL DEFAULT 0,
	title TEXT NOT NULL,
	url TEXT NOT NULL DEFAULT '',
	author TEXT NOT NULL DEFAULT '',
	published_at TEXT NOT NULL,
	changed_at TEXT NOT NULL DEFAULT '',
	content_html TEXT NOT NULL DEFAULT '',
	content_md TEXT NOT NULL DEFAULT '',
	read_at TEXT NOT NULL DEFAULT '',
	enclosures TEXT NOT NULL DEFAULT '',
	cached_at TEXT NOT NULL DEFAULT ''
);
CREATE INDEX IF NOT EXISTS entries_status ON entries(status, published_at DESC);
CREATE INDEX IF NOT EXISTS entries_feed ON entries(feed_id, published_at DESC);
CREATE INDEX IF NOT EXISTS entries_starred ON entries(starred, published_at DESC);
CREATE TABLE IF NOT EXISTS icons (
	id INTEGER PRIMARY KEY,
	mime TEXT NOT NULL DEFAULT '',
	data BLOB NOT NULL
);
CREATE TABLE IF NOT EXISTS outbox (
	id INTEGER PRIMARY KEY AUTOINCREMENT,
	kind TEXT NOT NULL,
	payload TEXT NOT NULL,
	attempts INTEGER NOT NULL DEFAULT 0,
	next_at TEXT NOT NULL,
	created_at TEXT NOT NULL
);
CREATE TABLE IF NOT EXISTS kv (k TEXT PRIMARY KEY, v TEXT NOT NULL);
`

// migrate brings the database to schemaVersion, and does nothing when it is
// already there.
func migrate(ctx context.Context, db *sql.DB) error {
	version, err := readVersion(ctx, db)
	if err != nil {
		return err
	}
	if version >= schemaVersion {
		return nil
	}
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if _, err := tx.ExecContext(ctx, schema); err != nil {
		return fmt.Errorf("store: create schema: %w", err)
	}
	// A database made by version 1 has no enclosures column yet.
	if version == 1 {
		if _, err := tx.ExecContext(ctx,
			`ALTER TABLE entries ADD COLUMN enclosures TEXT NOT NULL DEFAULT ''`); err != nil &&
			!strings.Contains(err.Error(), "duplicate column") {
			return fmt.Errorf("store: add enclosures: %w", err)
		}
	}
	if _, err := tx.ExecContext(ctx,
		`INSERT INTO kv (k, v) VALUES ('schema_version', ?)
		 ON CONFLICT(k) DO UPDATE SET v = excluded.v`, strconv.Itoa(schemaVersion)); err != nil {
		return err
	}
	return tx.Commit()
}

func readVersion(ctx context.Context, db *sql.DB) (int, error) {
	var v string
	err := db.QueryRowContext(ctx, `SELECT v FROM kv WHERE k = 'schema_version'`).Scan(&v)
	if errors.Is(err, sql.ErrNoRows) {
		return 0, nil
	}
	if err != nil {
		// The kv table may not exist yet.
		if strings.Contains(err.Error(), "no such table") {
			return 0, nil
		}
		return 0, err
	}
	n, err := strconv.Atoi(v)
	if err != nil {
		return 0, fmt.Errorf("store: schema version %q: %w", v, err)
	}
	return n, nil
}

// ReplaceCategories writes the categories the server returned, dropping the
// ones it no longer has.
func (s *Store) ReplaceCategories(ctx context.Context, categories []Category) error {
	return s.tx(ctx, func(tx *sql.Tx) error {
		if _, err := tx.ExecContext(ctx, `DELETE FROM categories`); err != nil {
			return err
		}
		for _, c := range categories {
			if _, err := tx.ExecContext(ctx,
				`INSERT INTO categories (id, title, unread) VALUES (?, ?, ?)`,
				c.ID, c.Title, c.Unread); err != nil {
				return err
			}
		}
		return nil
	})
}

// ReplaceFeeds writes the feeds the server returned, dropping the ones it no
// longer has.
func (s *Store) ReplaceFeeds(ctx context.Context, feeds []Feed) error {
	return s.tx(ctx, func(tx *sql.Tx) error {
		if _, err := tx.ExecContext(ctx, `DELETE FROM feeds`); err != nil {
			return err
		}
		for _, f := range feeds {
			if _, err := tx.ExecContext(ctx,
				`INSERT INTO feeds (id, category_id, title, site_url, feed_url, icon_id, unread, updated_at)
				 VALUES (?, ?, ?, ?, ?, ?, ?, ?)`,
				f.ID, f.CategoryID, f.Title, f.SiteURL, f.FeedURL, f.IconID, f.Unread,
				time.Now().UTC().Format(time.RFC3339)); err != nil {
				return err
			}
		}
		return nil
	})
}

// UpsertEntries writes the entries the server returned, keeping the ones
// already stored up to date.
func (s *Store) UpsertEntries(ctx context.Context, entries []Entry) error {
	if len(entries) == 0 {
		return nil
	}
	return s.tx(ctx, func(tx *sql.Tx) error {
		now := time.Now().UTC().Format(time.RFC3339)
		for _, e := range entries {
			if _, err := tx.ExecContext(ctx,
				`INSERT INTO entries (id, feed_id, status, starred, title, url, author,
					published_at, changed_at, content_html, content_md, read_at, enclosures, cached_at)
				 VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
				 ON CONFLICT(id) DO UPDATE SET
					feed_id = excluded.feed_id, status = excluded.status, starred = excluded.starred,
					title = excluded.title, url = excluded.url, author = excluded.author,
					published_at = excluded.published_at, changed_at = excluded.changed_at,
					content_html = excluded.content_html, enclosures = excluded.enclosures,
					cached_at = excluded.cached_at`,
				e.ID, e.FeedID, e.Status, boolInt(e.Starred), e.Title, e.URL, e.Author,
				rfc3339(e.PublishedAt), rfc3339(e.ChangedAt), e.ContentHTML, e.ContentMD,
				rfc3339(e.ReadAt), e.Enclosures, now); err != nil {
				return err
			}
		}
		return nil
	})
}

// Entries returns the entries of filter, newest first.
func (s *Store) Entries(ctx context.Context, f Filter) ([]Entry, error) {
	var (
		where []string
		args  []any
	)
	if f.Status != "" {
		where = append(where, "status = ?")
		args = append(args, f.Status)
	}
	if f.FeedID != 0 {
		where = append(where, "feed_id = ?")
		args = append(args, f.FeedID)
	}
	if f.Starred {
		where = append(where, "starred = 1")
	}
	q := `SELECT id, feed_id, status, starred, title, url, author, published_at,
			changed_at, content_html, content_md, read_at, enclosures FROM entries`
	if len(where) > 0 {
		q += " WHERE " + strings.Join(where, " AND ")
	}
	q += " ORDER BY published_at DESC, id DESC LIMIT ? OFFSET ?"
	limit := f.Limit
	if limit <= 0 {
		limit = 100
	}
	args = append(args, limit, f.Offset)

	rows, err := s.db.QueryContext(ctx, q, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var out []Entry
	for rows.Next() {
		e, err := scanEntry(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, e)
	}
	return out, rows.Err()
}

// Entry returns one entry, or ErrNotFound.
func (s *Store) Entry(ctx context.Context, id int64) (Entry, error) {
	row := s.db.QueryRowContext(ctx,
		`SELECT id, feed_id, status, starred, title, url, author, published_at,
			changed_at, content_html, content_md, read_at, enclosures FROM entries WHERE id = ?`, id)
	e, err := scanEntry(row)
	if errors.Is(err, sql.ErrNoRows) {
		return Entry{}, ErrNotFound
	}
	return e, err
}

// SetStatus marks entries read or unread.
func (s *Store) SetStatus(ctx context.Context, ids []int64, status string) error {
	if len(ids) == 0 {
		return nil
	}
	readAt := ""
	if status == "read" {
		readAt = time.Now().UTC().Format(time.RFC3339)
	}
	return s.tx(ctx, func(tx *sql.Tx) error {
		for _, id := range ids {
			if _, err := tx.ExecContext(ctx,
				`UPDATE entries SET status = ?, read_at = ? WHERE id = ?`, status, readAt, id); err != nil {
				return err
			}
		}
		return nil
	})
}

// SetStarred stars or unstars entries.
func (s *Store) SetStarred(ctx context.Context, ids []int64, starred bool) error {
	if len(ids) == 0 {
		return nil
	}
	return s.tx(ctx, func(tx *sql.Tx) error {
		for _, id := range ids {
			if _, err := tx.ExecContext(ctx,
				`UPDATE entries SET starred = ? WHERE id = ?`, boolInt(starred), id); err != nil {
				return err
			}
		}
		return nil
	})
}

// SetContent stores the converted Markdown of an entry.
func (s *Store) SetContent(ctx context.Context, id int64, markdown string) error {
	_, err := s.db.ExecContext(ctx, `UPDATE entries SET content_md = ? WHERE id = ?`, markdown, id)
	return err
}

// UnreadCount is the number of unread entries stored.
func (s *Store) UnreadCount(ctx context.Context) (int, error) {
	var n int
	err := s.db.QueryRowContext(ctx, `SELECT count(*) FROM entries WHERE status = 'unread'`).Scan(&n)
	return n, err
}

// MaxEntryID is the newest entry id stored, zero when the copy is empty.
// The poller asks the server only for entries after it.
func (s *Store) MaxEntryID(ctx context.Context) (int64, error) {
	var id int64
	err := s.db.QueryRowContext(ctx, `SELECT coalesce(max(id), 0) FROM entries`).Scan(&id)
	return id, err
}

// UpdateCounters writes the unread counts the server reports, zeroing the
// feeds and categories it leaves out.
func (s *Store) UpdateCounters(ctx context.Context, feedUnread, categoryUnread map[int64]int) error {
	return s.tx(ctx, func(tx *sql.Tx) error {
		if _, err := tx.ExecContext(ctx, `UPDATE feeds SET unread = 0`); err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, `UPDATE categories SET unread = 0`); err != nil {
			return err
		}
		for id, n := range feedUnread {
			if _, err := tx.ExecContext(ctx, `UPDATE feeds SET unread = ? WHERE id = ?`, n, id); err != nil {
				return err
			}
		}
		for id, n := range categoryUnread {
			if _, err := tx.ExecContext(ctx, `UPDATE categories SET unread = ? WHERE id = ?`, n, id); err != nil {
				return err
			}
		}
		return nil
	})
}

// MarkFeedRead marks the unread entries of one feed read, and says how
// many it changed.
func (s *Store) MarkFeedRead(ctx context.Context, feedID int64) (int, error) {
	now := time.Now().UTC().Format(time.RFC3339)
	res, err := s.db.ExecContext(ctx,
		`UPDATE entries SET status = 'read', read_at = ? WHERE feed_id = ? AND status = 'unread'`,
		now, feedID)
	if err != nil {
		return 0, err
	}
	n, err := res.RowsAffected()
	return int(n), err
}

// MarkCategoryRead marks the unread entries of every feed in a category
// read, and says how many it changed.
func (s *Store) MarkCategoryRead(ctx context.Context, categoryID int64) (int, error) {
	now := time.Now().UTC().Format(time.RFC3339)
	res, err := s.db.ExecContext(ctx,
		`UPDATE entries SET status = 'read', read_at = ?
		 WHERE status = 'unread' AND feed_id IN (SELECT id FROM feeds WHERE category_id = ?)`,
		now, categoryID)
	if err != nil {
		return 0, err
	}
	n, err := res.RowsAffected()
	return int(n), err
}

// DropFeed removes a feed and its entries from the copy.
func (s *Store) DropFeed(ctx context.Context, feedID int64) error {
	return s.tx(ctx, func(tx *sql.Tx) error {
		if _, err := tx.ExecContext(ctx, `DELETE FROM entries WHERE feed_id = ?`, feedID); err != nil {
			return err
		}
		_, err := tx.ExecContext(ctx, `DELETE FROM feeds WHERE id = ?`, feedID)
		return err
	})
}

// Enqueue adds a change to send to the server.
func (s *Store) Enqueue(ctx context.Context, kind, payload string) error {
	now := time.Now().UTC().Format(time.RFC3339)
	_, err := s.db.ExecContext(ctx,
		`INSERT INTO outbox (kind, payload, attempts, next_at, created_at) VALUES (?, ?, 0, ?, ?)`,
		kind, payload, now, now)
	return err
}

// NextOutbox returns the next change due at now, oldest first.
func (s *Store) NextOutbox(ctx context.Context, now time.Time) (OutboxItem, bool, error) {
	row := s.db.QueryRowContext(ctx,
		`SELECT id, kind, payload, attempts FROM outbox WHERE next_at <= ? ORDER BY id LIMIT 1`,
		now.UTC().Format(time.RFC3339))
	var it OutboxItem
	err := row.Scan(&it.ID, &it.Kind, &it.Payload, &it.Attempts)
	if errors.Is(err, sql.ErrNoRows) {
		return OutboxItem{}, false, nil
	}
	return it, err == nil, err
}

// DoneOutbox removes a change the server accepted.
func (s *Store) DoneOutbox(ctx context.Context, id int64) error {
	_, err := s.db.ExecContext(ctx, `DELETE FROM outbox WHERE id = ?`, id)
	return err
}

// RetryOutbox schedules a change again after a failure.
func (s *Store) RetryOutbox(ctx context.Context, id int64, next time.Time) error {
	_, err := s.db.ExecContext(ctx,
		`UPDATE outbox SET attempts = attempts + 1, next_at = ? WHERE id = ?`,
		next.UTC().Format(time.RFC3339), id)
	return err
}

// OutboxLen is the number of changes waiting.
func (s *Store) OutboxLen(ctx context.Context) (int, error) {
	var n int
	err := s.db.QueryRowContext(ctx, `SELECT count(*) FROM outbox`).Scan(&n)
	return n, err
}

func (s *Store) tx(ctx context.Context, fn func(tx *sql.Tx) error) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if err := fn(tx); err != nil {
		return err
	}
	return tx.Commit()
}

// scanner is what *sql.Row and *sql.Rows share.
type scanner interface{ Scan(dest ...any) error }

func scanEntry(r scanner) (Entry, error) {
	var (
		e                        Entry
		starred                  int
		published, changed, read string
	)
	err := r.Scan(&e.ID, &e.FeedID, &e.Status, &starred, &e.Title, &e.URL, &e.Author,
		&published, &changed, &e.ContentHTML, &e.ContentMD, &read, &e.Enclosures)
	if err != nil {
		return Entry{}, err
	}
	e.Starred = starred != 0
	e.PublishedAt = parseTime(published)
	e.ChangedAt = parseTime(changed)
	e.ReadAt = parseTime(read)
	return e, nil
}

func parseTime(s string) time.Time {
	if s == "" {
		return time.Time{}
	}
	t, err := time.Parse(time.RFC3339, s)
	if err != nil {
		return time.Time{}
	}
	return t
}

func rfc3339(t time.Time) string {
	if t.IsZero() {
		return ""
	}
	return t.UTC().Format(time.RFC3339)
}

func boolInt(b bool) int {
	if b {
		return 1
	}
	return 0
}
