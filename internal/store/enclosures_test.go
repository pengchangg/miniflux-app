package store

import (
	"context"
	"database/sql"
	"path/filepath"
	"testing"

	_ "modernc.org/sqlite" // so the v1 fixture below can be made
)

func TestEnclosuresRoundTrip(t *testing.T) {
	ctx := context.Background()
	s := newStore(t)
	if err := s.UpsertEntries(ctx, []Entry{
		{ID: 1, FeedID: 10, Status: "unread", Title: "Episode",
			Enclosures: "https://cdn.example.org/one.mp3\nhttps://cdn.example.org/two.mp3"},
	}); err != nil {
		t.Fatal(err)
	}
	e, err := s.Entry(ctx, 1)
	if err != nil {
		t.Fatal(err)
	}
	if e.Enclosures != "https://cdn.example.org/one.mp3\nhttps://cdn.example.org/two.mp3" {
		t.Errorf("Enclosures = %q", e.Enclosures)
	}
	entries, err := s.Entries(ctx, Filter{})
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 1 || entries[0].Enclosures == "" {
		t.Errorf("list lost the enclosures: %+v", entries)
	}
}

func TestMigrateFromVersionOne(t *testing.T) {
	ctx := context.Background()
	path := filepath.Join(t.TempDir(), "old.db")
	db, err := sql.Open("sqlite", "file:"+path)
	if err != nil {
		t.Fatal(err)
	}
	// The schema and the version mark of an app from P12 and before.
	if _, err := db.ExecContext(ctx, `
		CREATE TABLE entries (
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
			cached_at TEXT NOT NULL DEFAULT ''
		);
		CREATE TABLE kv (k TEXT PRIMARY KEY, v TEXT NOT NULL);
		INSERT INTO kv (k, v) VALUES ('schema_version', '1');
		INSERT INTO entries (id, feed_id, status, title, published_at)
			VALUES (7, 10, 'unread', 'Old', '2026-12-01T00:00:00Z');
	`); err != nil {
		t.Fatal(err)
	}
	db.Close()

	s, err := Open(ctx, path)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	e, err := s.Entry(ctx, 7)
	if err != nil {
		t.Fatal(err)
	}
	if e.Title != "Old" || e.Enclosures != "" {
		t.Errorf("entry after migration = %+v", e)
	}
	// And the new column is writable.
	if err := s.UpsertEntries(ctx, []Entry{
		{ID: 7, FeedID: 10, Status: "unread", Title: "Old", Enclosures: "https://example.org/one.mp3"},
	}); err != nil {
		t.Fatal(err)
	}
	e, err = s.Entry(ctx, 7)
	if err != nil {
		t.Fatal(err)
	}
	if e.Enclosures != "https://example.org/one.mp3" {
		t.Errorf("Enclosures after update = %q", e.Enclosures)
	}
}
