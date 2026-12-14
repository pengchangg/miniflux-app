package sync

import (
	"context"
	"net/http"
	"testing"

	"miniflux/internal/minifluxapi"
	"miniflux/internal/store"
)

func TestPollOnce(t *testing.T) {
	ctx := context.Background()
	c0, err := minifluxapi.New(fakeServer(t, nil).URL, "token")
	if err != nil {
		t.Fatal(err)
	}
	s := newStore(t)
	first, err := Bootstrap(ctx, c0, s, 100)
	if err != nil {
		t.Fatal(err)
	}
	if first.TotalUnread != 5 {
		t.Fatalf("bootstrap TotalUnread = %d, want 5", first.TotalUnread)
	}

	// The server got two more entries and moved one feed along.
	var afterEntryID string
	c1, err := minifluxapi.New(fakeServer(t, map[string]http.HandlerFunc{
		"/v1/entries": func(w http.ResponseWriter, r *http.Request) {
			afterEntryID = r.URL.Query().Get("after_entry_id")
			writeJSON(w, `{"total":1,"entries":[
				{"id":3,"feed_id":20,"status":"unread","title":"Release 2.3.7","url":"https://miniflux.app/3",
				 "published_at":"2026-12-11T08:00:00Z","content":"<p>three</p>"}
			]}`)
		},
		"/v1/feeds/counters": func(w http.ResponseWriter, r *http.Request) {
			writeJSON(w, `{"reads":{"10":1},"unreads":{"10":6,"20":2}}`)
		},
		"/v1/categories": func(w http.ResponseWriter, r *http.Request) {
			writeJSON(w, `[{"id":1,"title":"新闻","total_unread":8},{"id":2,"title":"技术","total_unread":2}]`)
		},
	}).URL, "token")
	if err != nil {
		t.Fatal(err)
	}

	res, err := PollOnce(ctx, c1, s, 100)
	if err != nil {
		t.Fatal(err)
	}
	if afterEntryID != "2" {
		t.Errorf("asked after_entry_id = %q, want the newest stored id 2", afterEntryID)
	}
	if res.New != 1 || res.TotalUnread != 8 {
		t.Errorf("PollOnce() = %+v", res)
	}

	entries, err := s.Entries(ctx, store.Filter{})
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 3 {
		t.Fatalf("entries = %d, want 3", len(entries))
	}
	if id, err := s.MaxEntryID(ctx); err != nil || id != 3 {
		t.Errorf("MaxEntryID = %d, %v", id, err)
	}

	feeds, err := s.Feeds(ctx)
	if err != nil {
		t.Fatal(err)
	}
	unread := map[int64]int{}
	for _, f := range feeds {
		unread[f.ID] = f.Unread
	}
	if unread[10] != 6 || unread[20] != 2 {
		t.Errorf("feed counters = %v", unread)
	}
	cats, err := s.Categories(ctx)
	if err != nil {
		t.Fatal(err)
	}
	catUnread := map[int64]int{}
	for _, c := range cats {
		catUnread[c.ID] = c.Unread
	}
	if catUnread[1] != 8 || catUnread[2] != 2 {
		t.Errorf("category counters = %v", catUnread)
	}
}

func TestPollOnceClearsSilentFeeds(t *testing.T) {
	ctx := context.Background()
	c0, err := minifluxapi.New(fakeServer(t, nil).URL, "token")
	if err != nil {
		t.Fatal(err)
	}
	s := newStore(t)
	if _, err := Bootstrap(ctx, c0, s, 100); err != nil {
		t.Fatal(err)
	}

	// Nothing new, and the server now counts no unread at all.
	c1, err := minifluxapi.New(fakeServer(t, map[string]http.HandlerFunc{
		"/v1/entries": func(w http.ResponseWriter, r *http.Request) {
			writeJSON(w, `{"total":0,"entries":[]}`)
		},
		"/v1/feeds/counters": func(w http.ResponseWriter, r *http.Request) {
			writeJSON(w, `{"reads":{},"unreads":{"10":0}}`)
		},
		"/v1/categories": func(w http.ResponseWriter, r *http.Request) {
			writeJSON(w, `[{"id":1,"title":"新闻","total_unread":0},{"id":2,"title":"技术","total_unread":0}]`)
		},
	}).URL, "token")
	if err != nil {
		t.Fatal(err)
	}

	res, err := PollOnce(ctx, c1, s, 100)
	if err != nil {
		t.Fatal(err)
	}
	if res.New != 0 || res.TotalUnread != 0 {
		t.Errorf("PollOnce() = %+v", res)
	}
	// The badge of the only feed that had unread is gone.
	feeds, err := s.Feeds(ctx)
	if err != nil {
		t.Fatal(err)
	}
	for _, f := range feeds {
		if f.Unread != 0 {
			t.Errorf("feed %d unread = %d, want 0", f.ID, f.Unread)
		}
	}
}
