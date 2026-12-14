package main

import (
	"context"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"miniflux/internal/minifluxapi"
	"miniflux/internal/store"
	"miniflux/internal/sync"
)

// noUntracked fails a test whose view read a signal once, outside any
// binding.
func noUntracked(t *testing.T, tt *ui.Tester) {
	t.Helper()
	if u := tt.Untracked(); len(u) > 0 {
		t.Errorf("signals read once, outside any binding, at %v", u)
	}
}

// testApp is an app whose network, storage and login the test decides.
func testApp(checkErr error) *app {
	a := newApp()
	a.run = func(fn func()) { fn() }
	a.check = func(context.Context, string, string) error { return checkErr }
	a.persist = func(string, string) error { return nil }
	a.tokenOf = func(string) (string, error) { return "secret", nil }
	a.afterLogin = func(string, string) { a.configured.Set(true) }
	return a
}

// seededApp is an app whose local copy already holds two categories, two
// feeds and two entries.
func seededApp(t *testing.T) *app {
	t.Helper()
	ctx := context.Background()
	db, err := store.Open(ctx, filepath.Join(t.TempDir(), "test.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })
	if err := db.ReplaceCategories(ctx, []store.Category{
		{ID: 1, Title: "技术", Unread: 1},
		{ID: 2, Title: "随笔", Unread: 0},
	}); err != nil {
		t.Fatal(err)
	}
	if err := db.ReplaceFeeds(ctx, []store.Feed{
		{ID: 10, CategoryID: 1, Title: "Go Blog", Unread: 1},
		{ID: 20, CategoryID: 2, Title: "Miniflux", Unread: 0},
	}); err != nil {
		t.Fatal(err)
	}
	now := time.Now()
	if err := db.UpsertEntries(ctx, []store.Entry{
		{ID: 1, FeedID: 10, Status: "unread", Title: "Generics 来了", URL: "https://go.dev/1",
			PublishedAt: now.Add(-2 * time.Hour), ContentHTML: "<p>hello <b>world</b></p>"},
		{ID: 2, FeedID: 20, Status: "unread", Title: "Miniflux 2.3", URL: "https://miniflux.app/2",
			PublishedAt: now.Add(-30 * time.Minute), ContentHTML: "<p>release</p>"},
	}); err != nil {
		t.Fatal(err)
	}
	a := testApp(nil)
	a.db = db
	a.reload()
	a.configured.Set(true)
	return a
}

// Without a stored server the window asks for one.
func TestOnboarding(t *testing.T) {
	a := testApp(nil)
	tt := ui.NewTester(a.view, 1200, 800)

	for _, want := range []string{"Miniflux", "连接到你的 Miniflux 服务器", "连接"} {
		if !tt.HasText(want) {
			t.Errorf("no %q in texts %q", want, tt.Texts())
		}
	}
	noUntracked(t, tt)
}

// Connecting with a right server and token shows the shell.
func TestConnect(t *testing.T) {
	a := testApp(nil)
	tt := ui.NewTester(a.view, 1200, 800)

	if err := tt.Click("服务器地址"); err != nil {
		t.Fatal(err)
	}
	tt.Type("news.example.org")
	if err := tt.Click("API Token"); err != nil {
		t.Fatal(err)
	}
	tt.Type("secret")
	if err := tt.Click("连接"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()

	if !a.configured.Peek() {
		t.Fatalf("not configured after connecting, texts %q", tt.Texts())
	}
	if !tt.HasText("全部") {
		t.Errorf("no sidebar in texts %q", tt.Texts())
	}
	noUntracked(t, tt)
}

// A rejected token keeps the form and says why.
func TestConnectRejected(t *testing.T) {
	a := testApp(minifluxapi.ErrUnauthorized)
	tt := ui.NewTester(a.view, 1200, 800)

	if err := tt.Click("服务器地址"); err != nil {
		t.Fatal(err)
	}
	tt.Type("news.example.org")
	if err := tt.Click("API Token"); err != nil {
		t.Fatal(err)
	}
	tt.Type("wrong")
	if err := tt.Click("连接"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()

	if a.configured.Peek() {
		t.Fatal("configured with a rejected token")
	}
	if !tt.HasText("API Token 无效，请在 Miniflux 的 Settings → API Keys 重新生成") {
		t.Errorf("no hint in texts %q", tt.Texts())
	}
}

// An empty token is refused before the network is asked.
func TestConnectWithoutToken(t *testing.T) {
	a := testApp(nil)
	tt := ui.NewTester(a.view, 1200, 800)

	if err := tt.Click("服务器地址"); err != nil {
		t.Fatal(err)
	}
	tt.Type("news.example.org")
	if err := tt.Click("连接"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if !tt.HasText("请填写 API Token") {
		t.Errorf("no hint in texts %q", tt.Texts())
	}
}

// The shell without data shows its empty states.
func TestShellEmpty(t *testing.T) {
	a := testApp(nil)
	a.configured.Set(true)
	tt := ui.NewTester(a.view, 1200, 800)

	for _, want := range []string{"全部", "未读", "收藏", "这里还没有文章", "选择一篇文章"} {
		if !tt.HasText(want) {
			t.Errorf("no %q in texts %q", want, tt.Texts())
		}
	}
	noUntracked(t, tt)
}

// The shell shows the categories, the feeds and the newest entries, and
// clicking a row selects it.
func TestShellWithData(t *testing.T) {
	a := seededApp(t)
	tt := ui.NewTester(a.view, 1200, 800)

	for _, want := range []string{"技术", "随笔", "Go Blog", "Miniflux", "Generics 来了", "Miniflux 2.3"} {
		if !tt.HasText(want) {
			t.Errorf("no %q in texts %q", want, tt.Texts())
		}
	}
	// The newest entry is selected as the list shows.
	if got := a.selected.Peek(); got != 2 {
		t.Errorf("selected = %d, want 2 (the newest)", got)
	}
	if got := a.current.Peek().Title; got != "Miniflux 2.3" {
		t.Errorf("reader shows %q", got)
	}
	// The summary drops the HTML tags.
	if !tt.HasText("hello world") {
		t.Errorf("no plain summary in texts %q", tt.Texts())
	}
	// The HTML was converted and stored for the reader.
	if md := a.current.Peek().ContentMD; md != "release" {
		t.Errorf("converted Markdown = %q, want release", md)
	}

	if err := tt.Click("Generics 来了"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if got := a.selected.Peek(); got != 1 {
		t.Errorf("selected after the click = %d, want 1", got)
	}
	if got := a.current.Peek().Title; got != "Generics 来了" {
		t.Errorf("reader after the click shows %q", got)
	}
	// The bold of the entry becomes Markdown.
	if md := a.current.Peek().ContentMD; !strings.Contains(md, "**world**") {
		t.Errorf("converted Markdown after the click = %q", md)
	}
	noUntracked(t, tt)
}

// Switching the view requeries the list.
func TestViewSwitch(t *testing.T) {
	a := seededApp(t)
	tt := ui.NewTester(a.view, 1200, 800)

	if err := tt.Click("全部"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if a.scope.Peek() != "all" {
		t.Fatalf("scope = %q", a.scope.Peek())
	}
	if len(a.entries.Peek()) != 2 {
		t.Errorf("entries in 全部 = %d, want 2", len(a.entries.Peek()))
	}

	if err := tt.Click("收藏"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if len(a.entries.Peek()) != 0 {
		t.Errorf("entries in 收藏 = %d, want 0", len(a.entries.Peek()))
	}
	if !tt.HasText("这里还没有文章") {
		t.Errorf("no empty state in texts %q", tt.Texts())
	}
}

// Opening the app with a stored token connects without the form.
func TestResume(t *testing.T) {
	a := testApp(nil)
	a.cfg.ServerURL = "news.example.org"
	a.resume()
	if !a.configured.Peek() {
		t.Error("resume did not connect")
	}
}

// A poll always moves the badge; the notice only goes to a user away
// from the window, only about new entries, and only while the
// configuration allows it.
func TestHandlePoll(t *testing.T) {
	a := seededApp(t)
	var badges, notified []int
	a.badge = func(n int) { badges = append(badges, n) }
	a.notify = func(n int) { notified = append(notified, n) }
	a.active = func() bool { return true }

	a.handlePoll(sync.PollResult{New: 3, TotalUnread: 9})
	if len(badges) != 1 || badges[0] != 9 {
		t.Errorf("badges = %v, want [9]", badges)
	}
	if len(notified) != 0 {
		t.Errorf("notified while the window was active: %v", notified)
	}

	a.active = func() bool { return false }
	a.handlePoll(sync.PollResult{New: 2, TotalUnread: 11})
	if len(notified) != 1 || notified[0] != 2 {
		t.Errorf("notified = %v, want [2]", notified)
	}

	a.cfg.Notify = false
	a.handlePoll(sync.PollResult{New: 1, TotalUnread: 12})
	if len(notified) != 1 {
		t.Errorf("notified with the switch off: %v", notified)
	}
	a.cfg.Notify = true

	a.handlePoll(sync.PollResult{New: 0, TotalUnread: 12})
	if len(notified) != 1 {
		t.Errorf("notified about nothing new: %v", notified)
	}
	if len(badges) != 4 || badges[3] != 12 {
		t.Errorf("badges = %v, want the last one 12", badges)
	}
}

// Searching asks the server, keeps the hits in the copy and shows them;
// clearing the field returns to the view that was open.
func TestSearch(t *testing.T) {
	a := seededApp(t)
	a.debounce = false
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		if r.URL.Path == "/v1/entries" {
			w.Write([]byte(`{"total":1,"entries":[
				{"id":7,"feed_id":10,"status":"read","title":"Generics in practice","url":"https://go.dev/7",
				 "published_at":"2026-12-09T09:00:00Z","content":"<p>hit</p>"}
			]}`))
			return
		}
		w.Write([]byte(`{}`))
	}))
	t.Cleanup(srv.Close)
	c, err := minifluxapi.New(srv.URL, "token")
	if err != nil {
		t.Fatal(err)
	}
	a.client = c

	tt := ui.NewTester(a.view, 1200, 800)
	a.query.Set("generics")
	tt.Frame()
	if a.searching.Peek() != "generics" {
		t.Fatalf("searching = %q", a.searching.Peek())
	}
	hits := a.entries.Peek()
	if len(hits) != 1 || hits[0].ID != 7 {
		t.Fatalf("hits = %+v", hits)
	}
	if a.current.Peek().ID != 7 {
		t.Errorf("first hit not opened: %+v", a.current.Peek())
	}

	a.query.Set("")
	tt.Frame()
	if a.searching.Peek() != "" {
		t.Errorf("searching stayed %q", a.searching.Peek())
	}
	if len(a.entries.Peek()) != 2 {
		t.Errorf("after clearing, entries = %d, want the view's two", len(a.entries.Peek()))
	}
	noUntracked(t, tt)
}

// The add dialog opens with a clean slate and closes with the cancel
// button.
func TestAddFeedDialog(t *testing.T) {
	a := seededApp(t)
	tt := ui.NewTester(a.view, 1200, 800)

	a.openAddFeed()
	tt.Frame()
	if !tt.HasText("添加订阅") {
		t.Fatalf("dialog missing in %q", tt.Texts())
	}
	if err := tt.Click("取消"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if a.addingFeed.Peek() {
		t.Error("cancel left the dialog open")
	}
	noUntracked(t, tt)
}
