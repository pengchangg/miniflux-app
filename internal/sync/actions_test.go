package sync

import (
	"context"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"miniflux/internal/minifluxapi"
	"miniflux/internal/store"
)

func actionStore(t *testing.T) *store.Store {
	t.Helper()
	s, err := store.Open(context.Background(), filepath.Join(t.TempDir(), "test.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { s.Close() })
	if err := s.UpsertEntries(context.Background(), []store.Entry{
		{ID: 1, FeedID: 10, Status: "unread", Title: "One", PublishedAt: time.Now()},
		{ID: 2, FeedID: 10, Status: "unread", Title: "Two", PublishedAt: time.Now()},
	}); err != nil {
		t.Fatal(err)
	}
	return s
}

// recordingServer answers writes, and keeps what it was sent.
type recorded struct {
	method, path, body string
}

func recordingServer(t *testing.T, status int) (*httptest.Server, *[]recorded) {
	t.Helper()
	var got []recorded
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		got = append(got, recorded{r.Method, r.URL.Path, string(body)})
		if r.URL.Path == "/v1/me" && status == http.StatusOK {
			w.Write([]byte(`{"id":1,"username":"ada"}`))
			return
		}
		w.WriteHeader(status)
	}))
	t.Cleanup(srv.Close)
	return srv, &got
}

func TestSetStatusQueuesAndFlushSends(t *testing.T) {
	ctx := context.Background()
	s := actionStore(t)
	srv, got := recordingServer(t, http.StatusOK)
	c, err := minifluxapi.New(srv.URL, "token")
	if err != nil {
		t.Fatal(err)
	}

	if err := SetStatus(ctx, s, []int64{1}, "read"); err != nil {
		t.Fatal(err)
	}
	// The copy changes at once.
	e, err := s.Entry(ctx, 1)
	if err != nil {
		t.Fatal(err)
	}
	if e.Status != "read" || e.ReadAt.IsZero() {
		t.Errorf("entry after SetStatus = %+v", e)
	}
	if n, _ := s.OutboxLen(ctx); n != 1 {
		t.Fatalf("outbox = %d, want 1", n)
	}

	sent, err := Flush(ctx, s, c, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	if sent != 1 {
		t.Errorf("sent = %d, want 1", sent)
	}
	if n, _ := s.OutboxLen(ctx); n != 0 {
		t.Errorf("outbox after flush = %d, want 0", n)
	}
	if len(*got) == 0 || (*got)[0].method != http.MethodPut {
		t.Fatalf("server saw %+v", *got)
	}
	if !strings.Contains((*got)[0].body, `"read"`) || !strings.Contains((*got)[0].body, "1") {
		t.Errorf("body = %s", (*got)[0].body)
	}
}

func TestFlushRetriesAfterFailure(t *testing.T) {
	ctx := context.Background()
	s := actionStore(t)
	srv, _ := recordingServer(t, http.StatusInternalServerError)
	c, err := minifluxapi.New(srv.URL, "token")
	if err != nil {
		t.Fatal(err)
	}

	if err := SetStatus(ctx, s, []int64{1}, "read"); err != nil {
		t.Fatal(err)
	}
	now := time.Now()
	if _, err := Flush(ctx, s, c, now); err == nil {
		t.Fatal("Flush() = nil error, want the server's")
	}
	if n, _ := s.OutboxLen(ctx); n != 1 {
		t.Errorf("outbox = %d, want the change kept", n)
	}
	if _, ok, _ := s.NextOutbox(ctx, now); ok {
		t.Error("the change is due again at once, want it scheduled later")
	}
	if _, ok, _ := s.NextOutbox(ctx, now.Add(2*time.Minute)); !ok {
		t.Error("the change is not due later")
	}
}

func TestFlushUnauthorized(t *testing.T) {
	ctx := context.Background()
	s := actionStore(t)
	srv, _ := recordingServer(t, http.StatusUnauthorized)
	c, err := minifluxapi.New(srv.URL, "wrong")
	if err != nil {
		t.Fatal(err)
	}

	if err := SetStarred(ctx, s, []int64{1}, true); err != nil {
		t.Fatal(err)
	}
	if _, err := Flush(ctx, s, c, time.Now()); !errors.Is(err, minifluxapi.ErrUnauthorized) {
		t.Errorf("Flush() = %v, want ErrUnauthorized", err)
	}
	if n, _ := s.OutboxLen(ctx); n != 1 {
		t.Errorf("outbox = %d, want the change kept", n)
	}
}

func TestMarkFeedRead(t *testing.T) {
	ctx := context.Background()
	s := actionStore(t)
	srv, got := recordingServer(t, http.StatusOK)
	c, err := minifluxapi.New(srv.URL, "token")
	if err != nil {
		t.Fatal(err)
	}

	if err := MarkFeedRead(ctx, s, 10); err != nil {
		t.Fatal(err)
	}
	if _, err := Flush(ctx, s, c, time.Now()); err != nil {
		t.Fatal(err)
	}
	if len(*got) == 0 || !strings.Contains((*got)[0].path, "10") {
		t.Errorf("server saw %+v", *got)
	}
}
