// Package sync fills the store from the Miniflux server.
package sync

import (
	"context"
	"fmt"
	"strings"

	miniflux "miniflux.app/v2/client"

	"miniflux/internal/minifluxapi"
	"miniflux/internal/store"
)

// Result counts what a bootstrap wrote.
type Result struct {
	Categories  int
	Feeds       int
	Entries     int
	TotalUnread int
}

// structure writes the categories and the feeds with their unread counts,
// and returns how many of each it wrote and the server's unread total.
func structure(ctx context.Context, c *minifluxapi.Client, s *store.Store) (Result, error) {
	var r Result
	categories, err := c.Categories(ctx)
	if err != nil {
		return r, fmt.Errorf("categories: %w", err)
	}
	cats := make([]store.Category, 0, len(categories))
	for _, cat := range categories {
		cats = append(cats, store.Category{ID: cat.ID, Title: cat.Title, Unread: deref(cat.TotalUnread)})
	}
	if err := s.ReplaceCategories(ctx, cats); err != nil {
		return r, err
	}
	r.Categories = len(cats)

	feeds, err := c.Feeds(ctx)
	if err != nil {
		return r, fmt.Errorf("feeds: %w", err)
	}
	counters, err := c.Counters(ctx)
	if err != nil {
		return r, fmt.Errorf("counters: %w", err)
	}
	unread := counters.UnreadCounters
	for _, n := range unread {
		r.TotalUnread += n
	}
	list := make([]store.Feed, 0, len(feeds))
	for _, f := range feeds {
		feed := store.Feed{
			ID:      f.ID,
			Title:   f.Title,
			SiteURL: f.SiteURL,
			FeedURL: f.FeedURL,
			Unread:  unread[f.ID],
		}
		if f.Category != nil {
			feed.CategoryID = f.Category.ID
		}
		if f.Icon != nil {
			feed.IconID = f.Icon.ID
		}
		list = append(list, feed)
	}
	if err := s.ReplaceFeeds(ctx, list); err != nil {
		return r, err
	}
	r.Feeds = len(list)
	return r, nil
}

// Bootstrap fills the store with the categories, the feeds and the first
// page of unread entries of the user: what the window shows as it opens.
func Bootstrap(ctx context.Context, c *minifluxapi.Client, s *store.Store, pageSize int) (Result, error) {
	if pageSize <= 0 {
		pageSize = 100
	}
	r, err := structure(ctx, c, s)
	if err != nil {
		return r, err
	}

	set, err := c.Entries(ctx, &miniflux.Filter{
		Status:    miniflux.EntryStatusUnread,
		Order:     "published_at",
		Direction: "desc",
		Limit:     pageSize,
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
	r.Entries = len(entries)
	return r, nil
}

// entryOf converts an entry of the API to the store's.
func entryOf(e *miniflux.Entry) store.Entry {
	published := e.Date
	if published.IsZero() {
		published = e.CreatedAt
	}
	feedID := e.FeedID
	if feedID == 0 && e.Feed != nil {
		feedID = e.Feed.ID
	}
	var enclosures []string
	for _, en := range e.Enclosures {
		if en != nil && en.URL != "" {
			enclosures = append(enclosures, en.URL)
		}
	}
	return store.Entry{
		ID:          e.ID,
		FeedID:      feedID,
		Status:      e.Status,
		Starred:     e.Starred,
		Title:       e.Title,
		URL:         e.URL,
		Author:      e.Author,
		PublishedAt: published,
		ChangedAt:   e.ChangedAt,
		ContentHTML: e.Content,
		Enclosures:  strings.Join(enclosures, "\n"),
	}
}

func deref(p *int) int {
	if p == nil {
		return 0
	}
	return *p
}
