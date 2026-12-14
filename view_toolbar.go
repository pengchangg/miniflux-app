package main

import (
	"context"
	"strings"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"miniflux/internal/store"
	"miniflux/internal/sync"
)

var searchRow = s.Of(s.Padding(6, 12), s.Gap(8), s.Align(s.Center))

// toolbar is the search row above the list: the field, and nothing else —
// the header already counts what the list shows.
func (a *app) toolbar() {
	ui.Row().Style(searchRow).Children(func() {
		ui.SearchField(a.query).Label("搜索文章").Style(s.Grow(1))
	})
}

// onQuery follows the search field: it clears the list's search mode when
// the field empties (Escape does that in the field), and starts a short
// timer otherwise, so a whole phrase is typed before the server is asked.
func (a *app) onQuery(q, _ string) {
	if a.searchCancel != nil {
		a.searchCancel()
		a.searchCancel = nil
	}
	q = strings.TrimSpace(q)
	if q == "" {
		a.searching.Set("")
		a.loadErr.Set("")
		a.reloadEntries()
		return
	}
	if !a.debounce {
		a.searchNow(q)
		return
	}
	a.searchCancel = ui.Current().After(300*time.Millisecond, func() { a.searchNow(q) })
}

// searchNow asks the server for the entries containing q and shows them;
// the hits are kept in the copy, so they read offline too.
func (a *app) searchNow(q string) {
	if a.client == nil || a.db == nil {
		return
	}
	a.loading.Set(true)
	a.run(func() {
		hits, err := sync.Search(context.Background(), a.client, a.db, q, a.cfg.PageSize)
		a.update(func() {
			a.loading.Set(false)
			if strings.TrimSpace(a.query.Peek()) != q { // typed on since
				return
			}
			if err != nil {
				a.loadErr.Set("搜索失败：" + hint(err))
				a.searching.Set(q)
				a.entries.Set(nil)
				a.selected.Set(0)
				a.current.Set(store.Entry{})
				return
			}
			a.loadErr.Set("")
			a.searching.Set(q)
			a.entries.Set(hits)
			if len(hits) == 0 {
				a.selected.Set(0)
				a.current.Set(store.Entry{})
				return
			}
			a.selected.Set(hits[0].ID)
			a.loadCurrent(hits[0].ID)
		})
	})
}

// refreshAll re-reads everything from the server: the manual refresh.
func (a *app) refreshAll() {
	if a.client == nil || a.db == nil {
		return
	}
	a.update(func() { a.loading.Set(true) })
	a.run(func() {
		res, err := sync.Bootstrap(context.Background(), a.client, a.db, a.cfg.PageSize)
		a.update(func() {
			a.loading.Set(false)
			if err != nil {
				a.loadErr.Set(hint(err))
				return
			}
			a.loadErr.Set("")
			a.reload()
			a.badge(res.TotalUnread)
		})
	})
}
