package store

import (
	"context"
	"errors"
	"path/filepath"
	"testing"
	"time"
)

func newStore(t *testing.T) *Store {
	t.Helper()
	ctx := context.Background()
	s, err := Open(ctx, filepath.Join(t.TempDir(), "test.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { s.Close() })
	return s
}

func sampleEntries() []Entry {
	day := time.Date(2026, 12, 10, 9, 0, 0, 0, time.UTC)
	return []Entry{
		{ID: 1, FeedID: 10, Status: "unread", Title: "First", URL: "https://e/1",
			PublishedAt: day, ContentHTML: "<p>one</p>"},
		{ID: 2, FeedID: 10, Status: "read", Title: "Second", URL: "https://e/2",
			PublishedAt: day.Add(time.Hour), ContentHTML: "<p>two</p>"},
		{ID: 3, FeedID: 20, Status: "unread", Starred: true, Title: "Third", URL: "https://e/3",
			PublishedAt: day.Add(2 * time.Hour), ContentHTML: "<p>three</p>"},
	}
}

func TestOpenMigratesOnce(t *testing.T) {
	ctx := context.Background()
	path := filepath.Join(t.TempDir(), "test.db")

	s, err := Open(ctx, path)
	if err != nil {
		t.Fatal(err)
	}
	s.Close()

	// Opening the same file again keeps the schema and its data.
	s, err = Open(ctx, path)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	if err := s.ReplaceCategories(ctx, []Category{{ID: 1, Title: "News"}}); err != nil {
		t.Fatal(err)
	}

	s.Close()
	s3, err := Open(ctx, path)
	if err != nil {
		t.Fatalf("third open: %v", err)
	}
	defer s3.Close()
	if n, err := s3.UnreadCount(ctx); err != nil || n != 0 {
		t.Errorf("UnreadCount after reopen = %d, %v", n, err)
	}
}

func TestReplaceAndQuery(t *testing.T) {
	ctx := context.Background()
	s := newStore(t)

	if err := s.ReplaceCategories(ctx, []Category{{ID: 1, Title: "News", Unread: 2}}); err != nil {
		t.Fatal(err)
	}
	if err := s.ReplaceFeeds(ctx, []Feed{
		{ID: 10, CategoryID: 1, Title: "Go blog", SiteURL: "https://go.dev", Unread: 1},
		{ID: 20, CategoryID: 1, Title: "Miniflux", SiteURL: "https://miniflux.app", Unread: 1},
	}); err != nil {
		t.Fatal(err)
	}
	if err := s.UpsertEntries(ctx, sampleEntries()); err != nil {
		t.Fatal(err)
	}

	all, err := s.Entries(ctx, Filter{})
	if err != nil {
		t.Fatal(err)
	}
	if len(all) != 3 {
		t.Fatalf("Entries() = %d, want 3", len(all))
	}
	if all[0].ID != 3 {
		t.Errorf("newest first: got id %d, want 3", all[0].ID)
	}

	unread, err := s.Entries(ctx, Filter{Status: "unread"})
	if err != nil {
		t.Fatal(err)
	}
	if len(unread) != 2 {
		t.Errorf("unread = %d, want 2", len(unread))
	}

	feed, err := s.Entries(ctx, Filter{FeedID: 10})
	if err != nil {
		t.Fatal(err)
	}
	if len(feed) != 2 {
		t.Errorf("feed 10 = %d, want 2", len(feed))
	}

	starred, err := s.Entries(ctx, Filter{Starred: true})
	if err != nil {
		t.Fatal(err)
	}
	if len(starred) != 1 || starred[0].ID != 3 {
		t.Errorf("starred = %+v", starred)
	}

	page, err := s.Entries(ctx, Filter{Limit: 1, Offset: 1})
	if err != nil {
		t.Fatal(err)
	}
	if len(page) != 1 || page[0].ID != 2 {
		t.Errorf("page = %+v", page)
	}

	e, err := s.Entry(ctx, 2)
	if err != nil {
		t.Fatal(err)
	}
	if e.Title != "Second" || e.Status != "read" || !e.PublishedAt.Equal(time.Date(2026, 12, 10, 10, 0, 0, 0, time.UTC)) {
		t.Errorf("Entry(2) = %+v", e)
	}
	if _, err := s.Entry(ctx, 99); !errors.Is(err, ErrNotFound) {
		t.Errorf("Entry(99) = %v, want ErrNotFound", err)
	}
}

func TestUpdates(t *testing.T) {
	ctx := context.Background()
	s := newStore(t)
	if err := s.UpsertEntries(ctx, sampleEntries()); err != nil {
		t.Fatal(err)
	}

	if n, err := s.UnreadCount(ctx); err != nil || n != 2 {
		t.Fatalf("UnreadCount = %d, %v", n, err)
	}

	if err := s.SetStatus(ctx, []int64{1}, "read"); err != nil {
		t.Fatal(err)
	}
	e, err := s.Entry(ctx, 1)
	if err != nil {
		t.Fatal(err)
	}
	if e.Status != "read" || e.ReadAt.IsZero() {
		t.Errorf("after SetStatus: %+v", e)
	}
	if n, _ := s.UnreadCount(ctx); n != 1 {
		t.Errorf("UnreadCount = %d, want 1", n)
	}

	if err := s.SetStarred(ctx, []int64{2}, true); err != nil {
		t.Fatal(err)
	}
	if e, _ := s.Entry(ctx, 2); !e.Starred {
		t.Error("entry 2 is not starred")
	}

	if err := s.SetContent(ctx, 1, "# one"); err != nil {
		t.Fatal(err)
	}
	if e, _ := s.Entry(ctx, 1); e.ContentMD != "# one" {
		t.Errorf("ContentMD = %q", e.ContentMD)
	}
}

func TestUpsertKeepsConvertedContent(t *testing.T) {
	ctx := context.Background()
	s := newStore(t)
	if err := s.UpsertEntries(ctx, sampleEntries()); err != nil {
		t.Fatal(err)
	}
	if err := s.SetContent(ctx, 1, "# cached"); err != nil {
		t.Fatal(err)
	}
	// The server sends the entry again: the cache stays.
	if err := s.UpsertEntries(ctx, sampleEntries()); err != nil {
		t.Fatal(err)
	}
	if e, _ := s.Entry(ctx, 1); e.ContentMD != "# cached" {
		t.Errorf("ContentMD after upsert = %q, want the cached one", e.ContentMD)
	}
}

func TestOutbox(t *testing.T) {
	ctx := context.Background()
	s := newStore(t)
	now := time.Now().UTC()

	if err := s.Enqueue(ctx, "mark_read", `{"ids":[1]}`); err != nil {
		t.Fatal(err)
	}
	if err := s.Enqueue(ctx, "star", `{"ids":[2]}`); err != nil {
		t.Fatal(err)
	}
	if n, err := s.OutboxLen(ctx); err != nil || n != 2 {
		t.Fatalf("OutboxLen = %d, %v", n, err)
	}

	first, ok, err := s.NextOutbox(ctx, now)
	if err != nil || !ok {
		t.Fatalf("NextOutbox = %v, %v", ok, err)
	}
	if first.Kind != "mark_read" {
		t.Errorf("first = %q, want mark_read", first.Kind)
	}

	// A retry moves it into the future, so the next change comes first.
	if err := s.RetryOutbox(ctx, first.ID, now.Add(time.Hour)); err != nil {
		t.Fatal(err)
	}
	second, ok, err := s.NextOutbox(ctx, now)
	if err != nil || !ok {
		t.Fatalf("NextOutbox after retry = %v, %v", ok, err)
	}
	if second.Kind != "star" {
		t.Errorf("second = %q, want star", second.Kind)
	}

	later, ok, err := s.NextOutbox(ctx, now.Add(2*time.Hour))
	if err != nil || !ok || later.ID != first.ID {
		t.Errorf("later = %+v, %v, %v", later, ok, err)
	}

	if err := s.DoneOutbox(ctx, first.ID); err != nil {
		t.Fatal(err)
	}
	if err := s.DoneOutbox(ctx, second.ID); err != nil {
		t.Fatal(err)
	}
	if n, _ := s.OutboxLen(ctx); n != 0 {
		t.Errorf("OutboxLen = %d, want 0", n)
	}
}
