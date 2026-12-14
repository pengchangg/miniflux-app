package main

import (
	"context"
	"time"

	"miniflux/internal/sync"
)

// toggleRead flips the selected entry between read and unread: the copy
// changes at once, the server hears about it in the background.
func (a *app) toggleRead() {
	e := a.current.Peek()
	if e.ID == 0 || a.db == nil {
		return
	}
	status := "read"
	if e.Status == "read" {
		status = "unread"
	}
	a.applyStatus([]int64{e.ID}, status)
}

// toggleStarred stars or unstars the selected entry.
func (a *app) toggleStarred() {
	e := a.current.Peek()
	if e.ID == 0 || a.db == nil {
		return
	}
	a.applyStarred([]int64{e.ID}, !e.Starred)
}

// applyStatus writes the status of the entries and queues it for the
// server.
func (a *app) applyStatus(ids []int64, status string) {
	if err := sync.SetStatus(context.Background(), a.db, ids, status); err != nil {
		a.loadErr.Set(err.Error())
		return
	}
	a.reload()
	a.loadCurrent(a.selected.Peek())
	a.flush()
}

// applyStarred writes the star of the entries and queues it.
func (a *app) applyStarred(ids []int64, starred bool) {
	if err := sync.SetStarred(context.Background(), a.db, ids, starred); err != nil {
		a.loadErr.Set(err.Error())
		return
	}
	a.reload()
	a.loadCurrent(a.selected.Peek())
	a.flush()
}

// flush sends the queued changes now, off the main thread.
func (a *app) flush() {
	if a.client == nil || a.db == nil {
		return
	}
	a.run(func() {
		ctx := context.Background()
		if _, err := sync.Flush(ctx, a.db, a.client, time.Now()); err != nil {
			a.update(func() {
				if a.loadErr.Peek() == "" {
					a.loadErr.Set("同步失败：" + hint(err))
				}
			})
			return
		}
		a.update(func() { a.loadErr.Set("") })
	})
}

// startFlusher retries the queue every so often, so that changes made
// while offline reach the server once it is back.
func (a *app) startFlusher() {
	a.run(func() {
		ticker := time.NewTicker(30 * time.Second)
		defer ticker.Stop()
		for range ticker.C {
			if a.client == nil || a.db == nil {
				continue
			}
			if n, err := a.db.OutboxLen(context.Background()); err != nil || n == 0 {
				continue
			}
			if _, err := sync.Flush(context.Background(), a.db, a.client, time.Now()); err != nil {
				continue
			}
		}
	})
}
