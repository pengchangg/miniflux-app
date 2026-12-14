package main

import (
	"context"
	"fmt"
	"os"

	"github.com/egoist/mygo"

	"miniflux/internal/store"
	"miniflux/internal/sync"
)

// refreshFeed asks the server to fetch one feed and copies its entries.
func (a *app) refreshFeed(feedID int64) {
	if a.client == nil || a.db == nil {
		return
	}
	a.update(func() { a.loading.Set(true) })
	a.run(func() {
		res, err := sync.RefreshFeedNow(context.Background(), a.client, a.db, feedID, a.cfg.PageSize)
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

// markFeedRead marks one feed read at once and sends it to the server.
func (a *app) markFeedRead(feedID int64) {
	if a.db == nil {
		return
	}
	if err := sync.MarkFeedRead(context.Background(), a.db, feedID); err != nil {
		a.loadErr.Set(err.Error())
		return
	}
	a.reload()
	a.loadCurrent(a.selected.Peek())
	a.flush()
}

// markCategoryRead marks a whole category read at once and sends it.
func (a *app) markCategoryRead(categoryID int64) {
	if a.db == nil {
		return
	}
	if err := sync.MarkCategoryRead(context.Background(), a.db, categoryID); err != nil {
		a.loadErr.Set(err.Error())
		return
	}
	a.reload()
	a.loadCurrent(a.selected.Peek())
	a.flush()
}

// deleteFeed asks first, then removes the subscription from the server
// and the copy.
func (a *app) deleteFeed(feed store.Feed) {
	if a.client == nil || a.db == nil {
		return
	}
	a.run(func() {
		res, err := mygo.Dialog.Message(mygo.MessageOptions{
			Parent:             a.win,
			Type:               mygo.MessageQuestion,
			Title:              "退订",
			Message:            fmt.Sprintf("真的退订「%s」？", feed.Title),
			Detail:             "它在服务器上的文章也会一并删除。",
			Buttons:            []string{"退订", "取消"},
			DestructiveButtons: []int{0},
			CancelButton:       1,
		})
		if err != nil || res.Button != 0 {
			return
		}
		if err := sync.DeleteFeed(context.Background(), a.client, a.db, feed.ID); err != nil {
			a.update(func() { a.loadErr.Set(hint(err)) })
			return
		}
		a.update(func() {
			if a.scope.Peek() == fmt.Sprintf("feed:%d", feed.ID) {
				a.scope.Set("unread")
			}
			a.loadErr.Set("")
			a.reload()
		})
	})
}

// opmlFilters is the file filter both OPML dialogs show.
var opmlFilters = []mygo.FileFilter{{Name: "OPML", Extensions: []string{"opml", "xml"}}}

// exportOPML saves every subscription as an OPML file.
func (a *app) exportOPML() {
	if a.client == nil {
		return
	}
	a.run(func() {
		path, err := mygo.Dialog.Save(mygo.SaveDialogOptions{
			Parent: a.win, Title: "导出订阅（OPML）", ButtonLabel: "导出",
			DefaultPath: "miniflux.opml", Filters: opmlFilters,
		})
		if err != nil || path == "" {
			return
		}
		if data, err := a.client.ExportOPML(context.Background()); err != nil {
			a.update(func() { a.loadErr.Set("导出失败：" + hint(err)) })
		} else if err := os.WriteFile(path, data, 0o644); err != nil {
			a.update(func() { a.loadErr.Set("导出失败：" + err.Error()) })
		} else {
			a.update(func() { a.loadErr.Set("") })
		}
	})
}

// importOPML adds the subscriptions of an OPML file and re-reads the
// sidebar.
func (a *app) importOPML() {
	if a.client == nil || a.db == nil {
		return
	}
	a.run(func() {
		paths, err := mygo.Dialog.Open(mygo.OpenDialogOptions{
			Parent: a.win, Title: "导入订阅（OPML）", ButtonLabel: "导入", Filters: opmlFilters,
		})
		if err != nil || len(paths) == 0 {
			return
		}
		if data, err := os.ReadFile(paths[0]); err != nil {
			a.update(func() { a.loadErr.Set("导入失败：" + err.Error()) })
		} else if err := a.client.ImportOPML(context.Background(), data); err != nil {
			a.update(func() { a.loadErr.Set("导入失败：" + hint(err)) })
		} else if _, err := sync.RefreshAll(context.Background(), a.client, a.db); err != nil {
			a.update(func() { a.loadErr.Set("导入已送出，但刷新列表失败：" + hint(err)) })
		} else {
			a.update(func() {
				a.loadErr.Set("")
				a.reload()
			})
		}
	})
}
