package sync

import (
	"context"
	"fmt"

	miniflux "miniflux.app/v2/client"

	"miniflux/internal/minifluxapi"
	"miniflux/internal/store"
)

// PollResult counts what one poll brought back.
type PollResult struct {
	New         int // entries the copy did not have
	TotalUnread int // the server's unread total, for the badge
}

// PollOnce asks the server for what the copy missed: the unread entries
// newer than the newest stored one, and the unread counts of every feed
// and category.
func PollOnce(ctx context.Context, c *minifluxapi.Client, s *store.Store, pageSize int) (PollResult, error) {
	var r PollResult
	if pageSize <= 0 {
		pageSize = 100
	}
	maxID, err := s.MaxEntryID(ctx)
	if err != nil {
		return r, err
	}
	set, err := c.Entries(ctx, &miniflux.Filter{
		Status:       miniflux.EntryStatusUnread,
		Order:        "published_at",
		Direction:    "desc",
		Limit:        pageSize,
		AfterEntryID: maxID,
	})
	if err != nil {
		return r, fmt.Errorf("entries: %w", err)
	}
	entries := make([]store.Entry, 0, len(set.Entries))
	for _, e := range set.Entries {
		entries = append(entries, entryOf(e))
	}
	if err := s.UpsertEntries(ctx, entries); err != nil {
		return r, err
	}
	r.New = len(entries)

	counters, err := c.Counters(ctx)
	if err != nil {
		return r, fmt.Errorf("counters: %w", err)
	}
	for _, n := range counters.UnreadCounters {
		r.TotalUnread += n
	}
	cats, err := c.Categories(ctx)
	if err != nil {
		return r, fmt.Errorf("categories: %w", err)
	}
	catUnread := make(map[int64]int, len(cats))
	for _, cat := range cats {
		catUnread[cat.ID] = deref(cat.TotalUnread)
	}
	if err := s.UpdateCounters(ctx, counters.UnreadCounters, catUnread); err != nil {
		return r, err
	}
	return r, nil
}
