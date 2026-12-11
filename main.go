package main

import (
	"context"
	"log"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"

	"miniflux/internal/settings"
)

// app is the state the window shows. The later stages add the store and
// the sync engine here; the interface follows its signals.
type app struct {
	win *mygo.Window
	cfg settings.Config

	// server and token are what the form says; configured switches the
	// window from onboarding to the shell.
	server     *ui.Signal[string]
	token      *ui.Signal[string]
	configured *ui.Signal[bool]
	connecting *ui.Signal[bool]
	connectErr *ui.Signal[string]

	// check tells whether the server answers with the token, persist
	// remembers both, and run starts work that talks to the network:
	// a goroutine in the app, inline in tests.
	check   func(ctx context.Context, server, token string) error
	persist func(server, token string) error
	// tokenOf returns the stored token of a server.
	tokenOf func(server string) (string, error)
	run     func(fn func())
}

func newApp() *app {
	cfg, err := settings.Load()
	if err != nil {
		cfg = settings.Default()
	}
	a := &app{
		cfg:        cfg,
		server:     ui.NewSignal(cfg.ServerURL),
		token:      ui.NewSignal(""),
		configured: ui.NewSignal(false),
		connecting: ui.NewSignal(false),
		connectErr: ui.NewSignal(""),
		check:      checkServer,
		persist:    persistLogin,
		tokenOf:    settings.Token,
		run:        func(fn func()) { go fn() },
	}
	if err != nil {
		a.connectErr.Set("读取配置失败：" + err.Error())
	}
	return a
}

// update changes signals from elsewhere, through the window when the app
// runs.
func (a *app) update(fn func()) {
	if a.win != nil {
		a.win.Update(fn)
		return
	}
	fn()
}

// resume connects with the stored token as the window opens, so that the
// app shows the shell rather than the form.
func (a *app) resume() {
	server := a.cfg.ServerURL
	if server == "" {
		return
	}
	token, err := a.tokenOf(server)
	if err != nil {
		return
	}
	a.run(func() {
		err := a.check(context.Background(), server, token)
		a.update(func() {
			if err != nil {
				a.connectErr.Set(hint(err))
				return
			}
			a.configured.Set(true)
		})
	})
}

// view makes the window's interface. It runs once, as the window opens.
func (a *app) view() {
	ui.Show(func() bool { return !a.configured.Get() }, func() {
		a.onboarding()
	}, func() {
		a.shell()
	})
}

// shell is the three-pane window the client grows into: the sidebar of
// categories and feeds, the list of entries, and the reader.
func (a *app) shell() {
	ui.Row().Style(window).Children(func() {
		ui.Column().Style(side).Children(func() {
			placeholder("分类与订阅源")
		})
		ui.Column().Style(entryList).Children(func() {
			placeholder("文章列表")
		})
		ui.Column().Style(reader).Children(func() {
			placeholder("选择一篇文章")
		})
	})
}

// menu is the application menu. The items after this stage enable and
// fill it.
func menu() *mygo.Menu {
	return mygo.NewMenu([]*mygo.MenuItem{
		{Label: "文件", Submenu: []*mygo.MenuItem{
			{Label: "设置…", Accelerator: "CmdOrCtrl+,", Disabled: true},
			mygo.Separator(),
			{Role: mygo.RoleQuit},
		}},
		{Label: "查看", Submenu: []*mygo.MenuItem{
			{Label: "全部文章", Accelerator: "CmdOrCtrl+1", Disabled: true},
			{Label: "未读", Accelerator: "CmdOrCtrl+2", Disabled: true},
			{Label: "收藏", Accelerator: "CmdOrCtrl+3", Disabled: true},
			mygo.Separator(),
			{Label: "刷新", Accelerator: "CmdOrCtrl+R", Disabled: true},
		}},
		{Role: mygo.RoleWindowMenu},
		{Label: "帮助", Submenu: []*mygo.MenuItem{
			{Label: "Miniflux 文档", Disabled: true},
		}},
	})
}

func main() {
	a := newApp()
	mygo.App.SetMenu(menu())
	mygo.App.WhenReady(func() {
		a.win = mygo.NewWindow(mygo.WindowOptions{
			Title:     "Miniflux",
			Width:     1200,
			Height:    800,
			MinWidth:  900,
			MinHeight: 600,
			// Opens where the user left it last time.
			StateKey: "main",
			// The window shows the interface MyGo draws, not a web page.
			Content: ui.View(a.view),
		})
		a.resume()
	})
	if err := mygo.App.Run(); err != nil {
		log.Fatal(err)
	}
}
