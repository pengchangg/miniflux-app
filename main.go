package main

import (
	"context"
	"log"
	"net/http"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/netproxy"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/markdown"

	"miniflux/internal/htmlmd"
	"miniflux/internal/images"
	"miniflux/internal/minifluxapi"
	"miniflux/internal/settings"
	"miniflux/internal/store"
	"miniflux/internal/sync"
)

// app is the state the window shows: the configuration, the server, the
// local copy, and the signals the interface follows.
type app struct {
	win *mygo.Window
	cfg settings.Config

	// The login form.
	server     *ui.Signal[string]
	token      *ui.Signal[string]
	configured *ui.Signal[bool]
	connecting *ui.Signal[bool]
	connectErr *ui.Signal[string]

	// The local copy, the server it comes from, the reader's pictures and
	// its Markdown options.
	db     *store.Store
	client *minifluxapi.Client
	images *images.Cache
	md     *markdown.Options

	// What the panes show.
	cats     *ui.Signal[[]store.Category]
	feeds    *ui.Signal[[]store.Feed]
	entries  *ui.Signal[[]store.Entry]
	scope    *ui.Signal[string]
	selected *ui.Signal[int64]
	current  *ui.Signal[store.Entry]
	loading  *ui.Signal[bool]
	loadErr  *ui.Signal[string]

	// The current entry's audio, and every player opened so far, by URL
	// (nil for one the system would not open).
	audio   *ui.Signal[[]string]
	players map[string]*ui.VideoPlayer

	// The search: the text in the field, the query the list currently
	// shows, and the timer waiting for a pause in typing (main thread
	// only). debounce is off in tests, which then search at once.
	query        *ui.Signal[string]
	searching    *ui.Signal[string]
	searchCancel func()
	debounce     bool

	// The dialog that adds a subscription.
	addingFeed *ui.Signal[bool]
	feedURL    *ui.Signal[string]
	subs       *ui.Signal[[]subscription]
	chosenSub  *ui.Signal[string]
	chosenCat  *ui.Signal[string]
	addBusy    *ui.Signal[bool]
	addErr     *ui.Signal[string]

	// badge sets the taskbar count, notify tells the user about new
	// entries, active says whether they are already looking at the
	// window, and quiet whether polling can slow down. Tests replace
	// them like check below.
	badge  func(int)
	notify func(int)
	active func() bool
	quiet  func() bool

	// check tells whether the server answers with the token, persist
	// remembers both, afterLogin opens the copy and syncs it, and run
	// starts work that talks to the network: a goroutine in the app,
	// inline in tests.
	check      func(ctx context.Context, server, token string) error
	persist    func(server, token string) error
	tokenOf    func(server string) (string, error)
	afterLogin func(server, token string)
	run        func(fn func())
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

		cats:     ui.NewSignalFunc[[]store.Category](nil, nil),
		feeds:    ui.NewSignalFunc[[]store.Feed](nil, nil),
		entries:  ui.NewSignalFunc[[]store.Entry](nil, nil),
		scope:    ui.NewSignal("unread"),
		selected: ui.NewSignal(int64(0)),
		current:  ui.NewSignal(store.Entry{}),
		loading:  ui.NewSignal(false),
		loadErr:  ui.NewSignal(""),

		audio:      ui.NewSignalFunc[[]string](nil, nil),
		players:    map[string]*ui.VideoPlayer{},
		query:      ui.NewSignal(""),
		searching:  ui.NewSignal(""),
		debounce:   true,
		addingFeed: ui.NewSignal(false),
		feedURL:    ui.NewSignal(""),
		subs:       ui.NewSignalFunc[[]subscription](nil, nil),
		chosenSub:  ui.NewSignal(""),
		chosenCat:  ui.NewSignal(""),
		addBusy:    ui.NewSignal(false),
		addErr:     ui.NewSignal(""),

		check:   checkServer,
		persist: persistLogin,
		tokenOf: settings.Token,
		run:     func(fn func()) { go fn() },

		badge:  func(n int) { mygo.App.SetBadgeCount(n) },
		notify: notifyNewEntries,
		active: func() bool { return mygo.App.IsActive() },
	}
	a.afterLogin = a.open
	// Minimised and on battery is not the moment to ask the server often.
	a.quiet = func() bool {
		return a.win != nil && a.win.IsMinimized() && mygo.Power.IsOnBattery()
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

// open opens the local copy, shows it, and syncs it with the server.
func (a *app) open(server, token string) {
	a.update(func() {
		a.loading.Set(true)
		a.loadErr.Set("")
	})
	a.run(func() {
		ctx := context.Background()
		fail := func(err error) {
			a.update(func() {
				a.loading.Set(false)
				a.loadErr.Set(err.Error())
				a.connectErr.Set(hint(err))
			})
		}
		dir, err := mygo.App.Path(mygo.PathUserData)
		if err != nil {
			fail(err)
			return
		}
		db, err := store.Open(ctx, dir+"/miniflux.db")
		if err != nil {
			fail(err)
			return
		}
		client, err := minifluxapi.New(server, token)
		if err != nil {
			fail(err)
			return
		}
		cacheDir, err := mygo.App.Path(mygo.PathCache)
		if err != nil {
			fail(err)
			return
		}
		imgs := images.New(filepath.Join(cacheDir, "images"),
			&http.Client{Transport: netproxy.Transport(), Timeout: 30 * time.Second})
		a.update(func() {
			a.db = db
			a.client = client
			a.images = imgs
			a.reload()
			a.configured.Set(true)
			a.connectErr.Set("")
			a.loading.Set(false)
		})
		res, err := sync.Bootstrap(ctx, client, db, a.cfg.PageSize)
		if err != nil {
			a.update(func() {
				a.loadErr.Set(hint(err))
				a.loading.Set(false)
			})
			return
		}
		a.update(func() {
			a.loadErr.Set("")
			a.reload()
		})
		a.badge(res.TotalUnread)
		a.startFlusher()
		a.startPoller()
	})
}

// reload reads the sidebar's data and the list from the local copy.
func (a *app) reload() {
	if a.db == nil {
		return
	}
	ctx := context.Background()
	categories, err := a.db.Categories(ctx)
	if err != nil {
		a.loadErr.Set(err.Error())
		return
	}
	a.cats.Set(categories)
	feeds, err := a.db.Feeds(ctx)
	if err != nil {
		a.loadErr.Set(err.Error())
		return
	}
	a.feeds.Set(feeds)
	a.reloadEntries()
}

// reloadEntries queries the entries of the chosen view.
func (a *app) reloadEntries() {
	if a.db == nil {
		return
	}
	ctx := context.Background()
	f := store.Filter{Limit: a.cfg.PageSize}
	v := a.scope.Peek()
	switch {
	case v == "unread":
		f.Status = "unread"
	case v == "starred":
		f.Starred = true
	case strings.HasPrefix(v, "feed:"):
		if id, err := strconv.ParseInt(strings.TrimPrefix(v, "feed:"), 10, 64); err == nil {
			f.FeedID = id
		}
	}
	entries, err := a.db.Entries(ctx, f)
	if err != nil {
		a.loadErr.Set(err.Error())
		return
	}
	a.entries.Set(entries)
	for _, e := range entries {
		if e.ID == a.selected.Peek() {
			return
		}
	}
	if len(entries) == 0 {
		a.selected.Set(0)
		a.current.Set(store.Entry{})
		return
	}
	a.selected.Set(entries[0].ID)
	a.loadCurrent(entries[0].ID)
}

// loadCurrent reads the selected entry for the reader.
func (a *app) loadCurrent(id int64) {
	if a.db == nil || id == 0 {
		a.current.Set(store.Entry{})
		a.audio.Set(nil)
		a.closePlayers()
		return
	}
	e, err := a.db.Entry(context.Background(), id)
	if err != nil {
		a.current.Set(store.Entry{})
		a.audio.Set(nil)
		a.closePlayers()
		return
	}
	a.current.Set(e)
	a.audio.Set(audioURLs(e))
	a.closePlayers()
	// The reader shows Markdown: convert the HTML once, in the background,
	// and keep it in the copy for the next time.
	if e.ContentMD == "" && e.ContentHTML != "" {
		entry := e
		a.run(func() {
			md, err := htmlmd.Convert(entry.ContentHTML, entry.URL)
			if err != nil {
				return
			}
			if err := a.db.SetContent(context.Background(), entry.ID, md); err != nil {
				return
			}
			a.update(func() {
				if a.selected.Peek() != entry.ID {
					return
				}
				if updated, err := a.db.Entry(context.Background(), entry.ID); err == nil {
					a.current.Set(updated)
				}
			})
		})
	}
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
		if err := a.check(context.Background(), server, token); err != nil {
			a.update(func() { a.connectErr.Set(hint(err)) })
			return
		}
		a.afterLogin(server, token)
	})
}

// view makes the window's interface. It runs once, as the window opens.
func (a *app) view() {
	ui.Watch(a.selected.Get, func(id, _ int64) { a.loadCurrent(id) })
	ui.Watch(a.scope.Get, func(_, _ string) {
		a.query.Set("") // clears the search, which reloads the list itself
		a.reloadEntries()
	})
	ui.Watch(a.query.Get, a.onQuery)
	// The add-feed dialog stays put while its work is going on.
	ui.Watch(a.addingFeed.Get, func(on, _ bool) {
		if !on && a.addBusy.Peek() {
			a.addingFeed.Set(true)
		}
	})
	ui.Shortcut(0, ui.KeyM, a.toggleRead)
	ui.Shortcut(0, ui.KeyS, a.toggleStarred)
	ui.Show(func() bool { return !a.configured.Get() }, func() {
		a.onboarding()
	}, func() {
		a.shell()
	})
}

// menu is the application menu: reading views, manual refresh,
// subscriptions and OPML. The settings wait for P11.
func menu(a *app) *mygo.Menu {
	item := func(label, accel string, fn func()) *mygo.MenuItem {
		return &mygo.MenuItem{Label: label, Accelerator: accel,
			Click: func(*mygo.MenuItem, *mygo.Window) { fn() }}
	}
	scope := func(view string) func() {
		return func() { a.update(func() { a.scope.Set(view) }) }
	}
	return mygo.NewMenu([]*mygo.MenuItem{
		{Label: "文件", Submenu: []*mygo.MenuItem{
			item("添加订阅…", "CmdOrCtrl+N", a.openAddFeed),
			item("导入订阅（OPML）…", "", a.importOPML),
			item("导出订阅（OPML）…", "", a.exportOPML),
			mygo.Separator(),
			{Label: "设置…", Accelerator: "CmdOrCtrl+,", Disabled: true},
			mygo.Separator(),
			{Role: mygo.RoleQuit},
		}},
		{Label: "查看", Submenu: []*mygo.MenuItem{
			item("全部文章", "CmdOrCtrl+1", scope("all")),
			item("未读", "CmdOrCtrl+2", scope("unread")),
			item("收藏", "CmdOrCtrl+3", scope("starred")),
			mygo.Separator(),
			item("刷新", "CmdOrCtrl+R", a.refreshAll),
		}},
		{Role: mygo.RoleWindowMenu},
		{Label: "帮助", Submenu: []*mygo.MenuItem{
			{Label: "Miniflux 文档", Click: func(*mygo.MenuItem, *mygo.Window) {
				_ = mygo.Shell.OpenExternal("https://miniflux.app/docs/")
			}},
		}},
	})
}

func main() {
	a := newApp()
	mygo.App.SetMenu(menu(a))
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
		// A click on the "new entries" notice brings the window back and
		// opens the unread view.
		mygo.App.OnNotificationClick(func(id string) {
			if id != notifyID || a.win == nil {
				return
			}
			a.win.Restore()
			a.win.Show()
			a.win.Focus()
			a.update(func() {
				a.scope.Set("unread")
				a.reloadEntries()
			})
		})
		a.resume()
	})
	if err := mygo.App.Run(); err != nil {
		log.Fatal(err)
	}
}
