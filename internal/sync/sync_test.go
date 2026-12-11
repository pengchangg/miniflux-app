package sync

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"testing"
	"time"

	"miniflux/internal/minifluxapi"
	"miniflux/internal/store"
)

// fakeServer answers the endpoints a bootstrap asks for.
func fakeServer(t *testing.T, overrides map[string]http.HandlerFunc) *httptest.Server {
	t.Helper()
	mux := http.NewServeMux()
	handle := func(path string, h http.HandlerFunc) {
		if _, ok := overrides[path]; ok {
			return
		}
		mux.HandleFunc(path, h)
	}
	handle("/v1/me", func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, `{"id":1,"username":"ada"}`)
	})
	handle("/v1/categories", func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, `[{"id":1,"title":"新闻","total_unread":5},{"id":2,"title":"技术","total_unread":0}]`)
	})
	handle("/v1/feeds", func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, `[
			{"id":10,"title":"Go Blog","site_url":"https://go.dev/blog","feed_url":"https://go.dev/blog/feed.atom",
			 "category":{"id":1},"icon":{"id":2}},
			{"id":20,"title":"Miniflux","site_url":"https://miniflux.app","feed_url":"https://miniflux.app/feed.xml",
			 "category":{"id":2}}
		]`)
	})
	handle("/v1/feeds/counters", func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, `{"reads":{"10":1},"unreads":{"10":5,"20":0}}`)
	})
	handle("/v1/entries", func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, `{"total":2,"entries":[
			{"id":1,"feed_id":10,"status":"unread","title":"Generics","url":"https://go.dev/1",
			 "author":"Ada","published_at":"2026-12-10T09:00:00Z","content":"<p>one</p>"},
			{"id":2,"feed_id":20,"status":"unread","title":"Miniflux 2.3","url":"https://miniflux.app/2",
			 "published_at":"2026-12-10T11:00:00Z","content":"<p>two</p>"}
		]}`)
	})
	for path, h := range overrides {
		mux.HandleFunc(path, h)
	}
	srv := httptest.NewServer(mux)
	t.Cleanup(srv.Close)
	return srv
}

func writeJSON(w http.ResponseWriter, body string) {
	w.Header().Set("Content-Type", "application/json")
	w.Write([]byte(body))
}

func newStore(t *testing.T) *store.Store {
	t.Helper()
	s, err := store.Open(context.Background(), filepath.Join(t.TempDir(), "test.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { s.Close() })
	return s
}

func TestBootstrap(t *testing.T) {
	ctx := context.Background()
	srv := fakeServer(t, nil)
	c, err := minifluxapi.New(srv.URL, "token")
	if err != nil {
		t.Fatal(err)
	}
	s := newStore(t)

	res, err := Bootstrap(ctx, c, s, 100)
	if err != nil {
		t.Fatal(err)
	}
	if res.Categories != 2 || res.Feeds != 2 || res.Entries != 2 {
		t.Errorf("Bootstrap() = %+v", res)
	}

	entries, err := s.Entries(ctx, store.Filter{})
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 2 {
		t.Fatalf("entries = %d, want 2", len(entries))
	}
	// Newest first.
	if entries[0].ID != 2 || entries[0].Title != "Miniflux 2.3" {
		t.Errorf("first entry = %+v", entries[0])
	}
	if entries[1].ContentHTML != "<p>one</p>" || entries[1].Author != "Ada" {
		t.Errorf("second entry = %+v", entries[1])
	}
	if !entries[1].PublishedAt.Equal(time.Date(2026, 12, 10, 9, 0, 0, 0, time.UTC)) {
		t.Errorf("published = %v", entries[1].PublishedAt)
	}

	if n, err := s.UnreadCount(ctx); err != nil || n != 2 {
		t.Errorf("UnreadCount = %d, %v", n, err)
	}
}

func TestBootstrapFailure(t *testing.T) {
	ctx := context.Background()
	srv := fakeServer(t, map[string]http.HandlerFunc{
		"/v1/feeds": func(w http.ResponseWriter, r *http.Request) {
			http.Error(w, "boom", http.StatusInternalServerError)
		},
	})
	c, err := minifluxapi.New(srv.URL, "token")
	if err != nil {
		t.Fatal(err)
	}
	s := newStore(t)

	_, err = Bootstrap(ctx, c, s, 100)
	if !errors.Is(err, minifluxapi.ErrServer) {
		t.Fatalf("Bootstrap() = %v, want ErrServer", err)
	}
	// The categories it did read are kept: the window can show them.
	entries, err := s.Entries(ctx, store.Filter{})
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 0 {
		t.Errorf("entries = %d, want none", len(entries))
	}
}

func TestBootstrapUnauthorized(t *testing.T) {
	ctx := context.Background()
	srv := fakeServer(t, map[string]http.HandlerFunc{
		// A rejected token: the probe the wrapper makes reads /v1/me too.
		"/v1/me": func(w http.ResponseWriter, r *http.Request) {
			http.Error(w, "no", http.StatusUnauthorized)
		},
		"/v1/categories": func(w http.ResponseWriter, r *http.Request) {
			http.Error(w, "no", http.StatusUnauthorized)
		},
	})
	c, err := minifluxapi.New(srv.URL, "wrong")
	if err != nil {
		t.Fatal(err)
	}
	s := newStore(t)

	if _, err := Bootstrap(ctx, c, s, 100); !errors.Is(err, minifluxapi.ErrUnauthorized) {
		t.Errorf("Bootstrap() = %v, want ErrUnauthorized", err)
	}
}
