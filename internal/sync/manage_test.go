package sync

import (
	"context"
	"net/http"
	"testing"

	"miniflux/internal/minifluxapi"
	"miniflux/internal/store"
)

func manageClient(t *testing.T, overrides map[string]http.HandlerFunc) *minifluxapi.Client {
	t.Helper()
	c, err := minifluxapi.New(fakeServer(t, overrides).URL, "token")
	if err != nil {
		t.Fatal(err)
	}
	return c
}

func TestBootstrapKeepsEnclosures(t *testing.T) {
	ctx := context.Background()
	s := newStore(t)
	c := manageClient(t, map[string]http.HandlerFunc{
		"/v1/entries": func(w http.ResponseWriter, r *http.Request) {
			writeJSON(w, `{"total":1,"entries":[
				{"id":5,"feed_id":10,"status":"unread","title":"Podcast","url":"https://pod.example.org/5",
				 "published_at":"2026-12-10T09:00:00Z","content":"<p>ep</p>",
				 "enclosures":[{"url":"https://cdn.example.org/ep.mp3","mime_type":"audio/mpeg"}]}
			]}`)
		},
	})
	if _, err := Bootstrap(ctx, c, s, 50); err != nil {
		t.Fatal(err)
	}
	e, err := s.Entry(ctx, 5)
	if err != nil {
		t.Fatal(err)
	}
	if e.Enclosures != "https://cdn.example.org/ep.mp3" {
		t.Errorf("Enclosures = %q, want the podcast file", e.Enclosures)
	}
}

func TestSearchKeepsHits(t *testing.T) {
	ctx := context.Background()
	s := newStore(t)
	var search string
	c := manageClient(t, map[string]http.HandlerFunc{
		"/v1/entries": func(w http.ResponseWriter, r *http.Request) {
			search = r.URL.Query().Get("search")
			writeJSON(w, `{"total":1,"entries":[
				{"id":7,"feed_id":10,"status":"read","title":"Generics in practice","url":"https://go.dev/7",
				 "published_at":"2026-12-09T09:00:00Z","content":"<p>found</p>"}
			]}`)
		},
	})

	hits, err := Search(ctx, c, s, "generics", 50)
	if err != nil {
		t.Fatal(err)
	}
	if search != "generics" {
		t.Errorf("server got search = %q", search)
	}
	if len(hits) != 1 || hits[0].ID != 7 {
		t.Fatalf("hits = %+v", hits)
	}
	// The hit lives in the copy now, so the reader can open it offline.
	if e, err := s.Entry(ctx, 7); err != nil || e.Title != "Generics in practice" {
		t.Errorf("stored hit = %+v, %v", e, err)
	}
}

func TestAddFeedSubscribesAndFills(t *testing.T) {
	ctx := context.Background()
	s := newStore(t)
	var refreshed, created bool
	c := manageClient(t, map[string]http.HandlerFunc{
		"/v1/feeds": func(w http.ResponseWriter, r *http.Request) {
			if r.Method == http.MethodPost {
				created = true
				writeJSON(w, `{"feed_id":30}`)
				return
			}
			writeJSON(w, `[
				{"id":10,"title":"Go Blog","feed_url":"https://go.dev/blog/feed.atom","category":{"id":1}},
				{"id":20,"title":"Miniflux","feed_url":"https://miniflux.app/feed.xml","category":{"id":2}},
				{"id":30,"title":"The Old Reader","feed_url":"https://old.example.org/feed","category":{"id":1}}
			]`)
		},
		"/v1/feeds/30/refresh": func(w http.ResponseWriter, r *http.Request) {
			refreshed = true
			writeJSON(w, `{"total":0}`)
		},
		"/v1/entries": func(w http.ResponseWriter, r *http.Request) {
			if r.URL.Query().Get("feed_id") == "30" {
				writeJSON(w, `{"total":1,"entries":[
					{"id":8,"feed_id":30,"status":"unread","title":"First post","url":"https://old.example.org/1",
					 "published_at":"2026-12-12T09:00:00Z","content":"<p>hello</p>"}
				]}`)
				return
			}
			writeJSON(w, `{"total":0,"entries":[]}`)
		},
	})

	id, err := AddFeed(ctx, c, s, "https://old.example.org/feed", 1, 50)
	if err != nil {
		t.Fatal(err)
	}
	if id != 30 || !created || !refreshed {
		t.Fatalf("AddFeed() = %d (created %v, refreshed %v)", id, created, refreshed)
	}
	// The sidebar and the copy know the new feed.
	feeds, err := s.Feeds(ctx)
	if err != nil {
		t.Fatal(err)
	}
	var has bool
	for _, f := range feeds {
		if f.ID == 30 {
			has = true
		}
	}
	if !has {
		t.Errorf("feeds = %+v, want the new one", feeds)
	}
	if _, err := s.Entry(ctx, 8); err != nil {
		t.Errorf("new feed's entry = %v, want it copied", err)
	}
}

func TestDeleteFeedRemoves(t *testing.T) {
	ctx := context.Background()
	s := newStore(t)
	c := manageClient(t, map[string]http.HandlerFunc{
		"/v1/feeds/10": func(w http.ResponseWriter, r *http.Request) {
			writeJSON(w, `{}`)
		},
	})
	if _, err := Bootstrap(ctx, c, s, 50); err != nil {
		t.Fatal(err)
	}

	if err := DeleteFeed(ctx, c, s, 10); err != nil {
		t.Fatal(err)
	}
	feeds, err := s.Feeds(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if len(feeds) != 1 || feeds[0].ID != 20 {
		t.Errorf("feeds = %+v, want only the other one", feeds)
	}
	entries, err := s.Entries(ctx, store.Filter{})
	if err != nil {
		t.Fatal(err)
	}
	for _, e := range entries {
		if e.FeedID == 10 {
			t.Errorf("entry %d of the gone feed stayed", e.ID)
		}
	}
}

func TestRefreshFeedNowCopiesAndCounts(t *testing.T) {
	ctx := context.Background()
	s := newStore(t)
	var refreshed bool
	c := manageClient(t, map[string]http.HandlerFunc{
		"/v1/feeds/20/refresh": func(w http.ResponseWriter, r *http.Request) {
			refreshed = true
			writeJSON(w, `{"total":0}`)
		},
		"/v1/entries": func(w http.ResponseWriter, r *http.Request) {
			if r.URL.Query().Get("feed_id") == "20" {
				writeJSON(w, `{"total":1,"entries":[
					{"id":9,"feed_id":20,"status":"unread","title":"Fresh","url":"https://miniflux.app/9",
					 "published_at":"2026-12-13T09:00:00Z","content":"<p>new</p>"}
				]}`)
				return
			}
			writeJSON(w, `{"total":0,"entries":[]}`)
		},
		"/v1/feeds/counters": func(w http.ResponseWriter, r *http.Request) {
			writeJSON(w, `{"reads":{},"unreads":{"10":5,"20":3}}`)
		},
	})

	res, err := RefreshFeedNow(ctx, c, s, 20, 50)
	if err != nil {
		t.Fatal(err)
	}
	if !refreshed {
		t.Error("the server was not asked to fetch the feed")
	}
	if res.TotalUnread != 8 {
		t.Errorf("TotalUnread = %d, want 8", res.TotalUnread)
	}
	if _, err := s.Entry(ctx, 9); err != nil {
		t.Errorf("fresh entry = %v, want it copied", err)
	}
	feeds, err := s.Feeds(ctx)
	if err != nil {
		t.Fatal(err)
	}
	for _, f := range feeds {
		if f.ID == 20 && f.Unread != 3 {
			t.Errorf("feed 20 unread = %d, want 3", f.Unread)
		}
	}
}

func TestMarkCategoryReadChangesCopyToo(t *testing.T) {
	ctx := context.Background()
	s := actionStore(t)
	if err := s.ReplaceFeeds(ctx, []store.Feed{{ID: 10, CategoryID: 5, Title: "A"}}); err != nil {
		t.Fatal(err)
	}
	if err := MarkCategoryRead(ctx, s, 5); err != nil {
		t.Fatal(err)
	}
	for _, id := range []int64{1, 2} {
		e, err := s.Entry(ctx, id)
		if err != nil {
			t.Fatal(err)
		}
		if e.Status != "read" {
			t.Errorf("entry %d after MarkCategoryRead = %q, want read", id, e.Status)
		}
	}
	if n, _ := s.OutboxLen(ctx); n != 1 {
		t.Errorf("outbox = %d, want the change queued", n)
	}
}

func TestMarkFeedReadChangesCopyToo(t *testing.T) {
	ctx := context.Background()
	s := actionStore(t)
	if err := MarkFeedRead(ctx, s, 10); err != nil {
		t.Fatal(err)
	}
	e, err := s.Entry(ctx, 1)
	if err != nil {
		t.Fatal(err)
	}
	if e.Status != "read" {
		t.Errorf("entry after MarkFeedRead = %q, want read", e.Status)
	}
	if n, _ := s.OutboxLen(ctx); n != 1 {
		t.Errorf("outbox = %d, want the change queued", n)
	}
}
