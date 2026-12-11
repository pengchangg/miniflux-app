package main

import (
	"context"
	"testing"

	"github.com/egoist/mygo/ui"

	"miniflux/internal/minifluxapi"
)

// noUntracked fails a test whose view read a signal once, outside any
// binding.
func noUntracked(t *testing.T, tt *ui.Tester) {
	t.Helper()
	if u := tt.Untracked(); len(u) > 0 {
		t.Errorf("signals read once, outside any binding, at %v", u)
	}
}

// testApp is an app whose network and storage the test decides: connect
// runs inline, checks what the test says, and saves nothing.
func testApp(checkErr error) *app {
	a := newApp()
	a.run = func(fn func()) { fn() }
	a.check = func(context.Context, string, string) error { return checkErr }
	a.persist = func(string, string) error { return nil }
	a.tokenOf = func(string) (string, error) { return "secret", nil }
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
	if !tt.HasText("分类与订阅源") {
		t.Errorf("no shell in texts %q", tt.Texts())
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

// Opening the app with a stored token connects without the form.
func TestResume(t *testing.T) {
	a := testApp(nil)
	a.cfg.ServerURL = "news.example.org"
	a.resume()
	if !a.configured.Peek() {
		t.Error("resume did not connect")
	}
}

// Once configured, the same view shows the three panes of the shell.
func TestShell(t *testing.T) {
	a := testApp(nil)
	a.configured.Set(true)
	tt := ui.NewTester(a.view, 1200, 800)

	for _, want := range []string{"分类与订阅源", "文章列表", "选择一篇文章"} {
		if !tt.HasText(want) {
			t.Errorf("no %q in texts %q", want, tt.Texts())
		}
	}
	noUntracked(t, tt)
}
