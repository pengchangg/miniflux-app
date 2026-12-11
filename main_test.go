package main

import (
	"testing"

	"github.com/egoist/mygo/ui"
)

// noUntracked fails a test whose view read a signal once, outside any
// binding.
func noUntracked(t *testing.T, tt *ui.Tester) {
	t.Helper()
	if u := tt.Untracked(); len(u) > 0 {
		t.Errorf("signals read once, outside any binding, at %v", u)
	}
}

// Without a configured server the window shows onboarding.
func TestOnboarding(t *testing.T) {
	a := newApp()
	tt := ui.NewTester(a.view, 1200, 800)

	if !tt.HasText("Miniflux") {
		t.Fatalf("texts %q", tt.Texts())
	}
	if !tt.HasText("连接服务器") {
		t.Errorf("no connect button in texts %q", tt.Texts())
	}
	noUntracked(t, tt)
}

// Once configured, the same view shows the three panes of the shell.
func TestShell(t *testing.T) {
	a := newApp()
	a.configured.Set(true)
	tt := ui.NewTester(a.view, 1200, 800)

	for _, want := range []string{"分类与订阅源", "文章列表", "选择一篇文章"} {
		if !tt.HasText(want) {
			t.Errorf("no %q in texts %q", want, tt.Texts())
		}
	}
	noUntracked(t, tt)
}
