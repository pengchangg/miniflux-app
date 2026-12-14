package minifluxapi

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestManageCalls(t *testing.T) {
	type seen struct {
		method, path, body string
	}
	var got []seen
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		got = append(got, seen{r.Method, r.URL.Path, string(body)})
		w.Header().Set("Content-Type", "application/json")
		switch {
		case r.URL.Path == "/v1/discover":
			w.Write([]byte(`[{"title":"Go Blog","url":"https://go.dev/blog/feed.atom","type":"atom"}]`))
		case r.URL.Path == "/v1/feeds" && r.Method == http.MethodPost:
			w.Write([]byte(`{"feed_id":30}`))
		case r.URL.Path == "/v1/feeds/30/refresh":
			w.Write([]byte(`{"total":0}`))
		case r.URL.Path == "/v1/feeds/30" && r.Method == http.MethodDelete:
			w.Write([]byte(`{"entry_id":0}`))
		case r.URL.Path == "/v1/export":
			w.Write([]byte(`<?xml version="1.0"?><opml></opml>`))
		case r.URL.Path == "/v1/import":
			w.WriteHeader(http.StatusCreated)
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()

	c, err := New(srv.URL, "secret")
	if err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()

	subs, err := c.Discover(ctx, "https://go.dev/blog")
	if err != nil {
		t.Fatal(err)
	}
	if len(subs) != 1 || subs[0].URL != "https://go.dev/blog/feed.atom" {
		t.Errorf("Discover() = %+v", subs)
	}

	id, err := c.CreateFeed(ctx, "https://go.dev/blog/feed.atom", 1)
	if err != nil {
		t.Fatal(err)
	}
	if id != 30 {
		t.Errorf("CreateFeed() = %d, want 30", id)
	}
	if err := c.RefreshFeed(ctx, id); err != nil {
		t.Fatal(err)
	}
	if err := c.DeleteFeed(ctx, id); err != nil {
		t.Fatal(err)
	}

	data, err := c.ExportOPML(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(data), "<opml>") {
		t.Errorf("ExportOPML() = %s", data)
	}
	if err := c.ImportOPML(ctx, []byte(`<opml></opml>`)); err != nil {
		t.Fatal(err)
	}

	var methods []string
	for _, g := range got {
		methods = append(methods, g.method+" "+g.path)
	}
	joined := strings.Join(methods, ", ")
	for _, want := range []string{
		"POST /v1/discover", "POST /v1/feeds",
		"PUT /v1/feeds/30/refresh", "DELETE /v1/feeds/30",
		"GET /v1/export", "POST /v1/import",
	} {
		if !strings.Contains(joined, want) {
			t.Errorf("server did not see %s, saw %s", want, joined)
		}
	}
	var created string
	for _, g := range got {
		if g.path == "/v1/feeds" {
			created = g.body
		}
	}
	if !strings.Contains(created, `"feed_url":"https://go.dev/blog/feed.atom"`) || !strings.Contains(created, `"category_id":1`) {
		t.Errorf("create body = %s", created)
	}
}

func TestCreateFeedUnauthorized(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Error(w, "no", http.StatusUnauthorized)
	}))
	defer srv.Close()

	c, err := New(srv.URL, "wrong")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := c.CreateFeed(context.Background(), "https://go.dev/blog/feed.atom", 1); err == nil {
		t.Error("CreateFeed() = nil, want the server's error")
	}
}
