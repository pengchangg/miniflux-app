package sync

import (
	"context"
	"fmt"

	miniflux "miniflux.app/v2/client"

	"miniflux/internal/minifluxapi"
	"miniflux/internal/store"
)

// Search asks the server for the entries that contain q, keeps the hits in
// the copy, and returns them newest first.
func Search(ctx context.Context, c *minifluxapi.Client, s *store.Store, q string, limit int) ([]store.Entry, error) {
	if limit <= 0 {
		limit = 100
	}
	set, err := c.Entries(ctx, &miniflux.Filter{
		Search:    q,
		Order:     "published_at",
		Direction: "desc",
		Limit:     limit,
	})
	if err != nil {
		return nil, fmt.Errorf("search: %w", err)
	}
	entries := make([]store.Entry, 0, len(set.Entries))
	for _, e := range set.Entries {
		entries = append(entries, entryOf(e))
	}
	if err := s.UpsertEntries(ctx, entries); err != nil {
		return nil, err
	}
	return entries, nil
}

// RefreshAll re-reads the categories and the feeds with their unread
// counts: what a change of subscriptions leaves behind.
func RefreshAll(ctx context.Context, c *minifluxapi.Client, s *store.Store) (Result, error) {
	return structure(ctx, c, s)
}

// SyncFeed fills the copy with one page of one feed's entries.
func SyncFeed(ctx context.Context, c *minifluxapi.Client, s *store.Store, feedID int64, pageSize int) (int, error) {
	if pageSize <= 0 {
		pageSize = 100
	}
	set, err := c.Entries(ctx, &miniflux.Filter{
		FeedID:    feedID,
		Order:     "published_at",
		Direction: "desc",
		Limit:     pageSize,
	})
	if err != nil {
		return 0, fmt.Errorf("entries: %w", err)
	}
	entries := make([]store.Entry, 0, len(set.Entries))
	for _, e := range set.Entries {
		entries = append(entries, entryOf(e))
	}
	if err := s.UpsertEntries(ctx, entries); err != nil {
		return 0, err
	}
	return len(entries), nil
}

// RefreshFeedNow asks the server to fetch one feed, copies its entries and
// updates the counts.
func RefreshFeedNow(ctx context.Context, c *minifluxapi.Client, s *store.Store, feedID int64, pageSize int) (Result, error) {
	if err := c.RefreshFeed(ctx, feedID); err != nil {
		return Result{}, err
	}
	if _, err := SyncFeed(ctx, c, s, feedID, pageSize); err != nil {
		return Result{}, err
	}
	return structure(ctx, c, s)
}

// AddFeed subscribes to feedURL, fetches it once on the server, and shows
// the copy with the new feed and its entries.
func AddFeed(ctx context.Context, c *minifluxapi.Client, s *store.Store, feedURL string, categoryID int64, pageSize int) (int64, error) {
	id, err := c.CreateFeed(ctx, feedURL, categoryID)
	if err != nil {
		return 0, err
	}
	// The first fetch belongs to the service: a subscription exists even
	// when it fails, and a later refresh can fill it.
	if err := c.RefreshFeed(ctx, id); err != nil {
		return id, nil
	}
	if _, err := SyncFeed(ctx, c, s, id, pageSize); err != nil {
		return id, nil
	}
	_, _ = structure(ctx, c, s)
	return id, nil
}

// DeleteFeed removes a subscription on the server and from the copy.
func DeleteFeed(ctx context.Context, c *minifluxapi.Client, s *store.Store, feedID int64) error {
	if err := c.DeleteFeed(ctx, feedID); err != nil {
		return err
	}
	return s.DropFeed(ctx, feedID)
}
