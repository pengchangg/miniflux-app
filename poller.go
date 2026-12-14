package main

import (
	"context"
	"fmt"
	"time"

	"github.com/egoist/mygo"

	"miniflux/internal/sync"
)

// notifyID identifies the aggregated notification: a click finds it by it,
// and a second poll replaces the notice the first one left.
const notifyID = "new-entries"

// notifyNewEntries tells the user about new unread entries: quiet on
// macOS (history only, no banner), a toast without sound on Windows.
func notifyNewEntries(n int) {
	mygo.NewNotification(mygo.NotificationOptions{
		ID:    notifyID,
		Title: fmt.Sprintf("%d 篇新文章", n),
		Body:  "点击打开未读视图。",
		Level: mygo.NotificationPassive,
		Group: "miniflux",
	}).Show()
}

// handlePoll shows what one poll brought back: the sidebar counts and the
// taskbar badge follow the server, and a user who is away from the window
// gets one quiet notice about new entries.
func (a *app) handlePoll(res sync.PollResult) {
	a.update(func() { a.reload() })
	a.badge(res.TotalUnread)
	if res.New > 0 && a.cfg.Notify && !a.active() {
		a.notify(res.New)
	}
}

// startPoller asks the server for new entries every few minutes, as the
// configuration asks; minimised on battery, only every fourth tick.
func (a *app) startPoller() {
	interval := time.Duration(a.cfg.RefreshMinutes) * time.Minute
	if interval < time.Minute {
		interval = time.Minute
	}
	a.run(func() {
		ticker := time.NewTicker(interval)
		defer ticker.Stop()
		tick := 0
		for range ticker.C {
			if a.client == nil || a.db == nil {
				continue
			}
			tick++
			if a.quiet() && tick%4 != 0 {
				continue
			}
			res, err := sync.PollOnce(context.Background(), a.client, a.db, a.cfg.PageSize)
			if err != nil {
				// A network outage is not worth a message every five
				// minutes: the next tick will do, and the flusher tells
				// about trouble of its own.
				continue
			}
			a.handlePoll(res)
		}
	})
}
