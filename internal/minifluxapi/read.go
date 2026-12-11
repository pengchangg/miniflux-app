package minifluxapi

import (
	"context"
	"encoding/base64"
	"errors"
	"strings"

	miniflux "miniflux.app/v2/client"
)

// Categories returns the categories of the user, with their unread counts.
func (c *Client) Categories(ctx context.Context) (miniflux.Categories, error) {
	categories, err := c.api.CategoriesWithCountersContext(ctx)
	if err != nil {
		return nil, c.classify(ctx, err)
	}
	return categories, nil
}

// Feeds returns every subscription of the user.
func (c *Client) Feeds(ctx context.Context) (miniflux.Feeds, error) {
	feeds, err := c.api.FeedsContext(ctx)
	if err != nil {
		return nil, c.classify(ctx, err)
	}
	return feeds, nil
}

// Entries returns the entries that filter selects.
func (c *Client) Entries(ctx context.Context, filter *miniflux.Filter) (*miniflux.EntryResultSet, error) {
	set, err := c.api.EntriesContext(ctx, filter)
	if err != nil {
		return nil, c.classify(ctx, err)
	}
	return set, nil
}

// Counters returns how many entries are read and unread per feed.
func (c *Client) Counters(ctx context.Context) (*miniflux.FeedCounters, error) {
	counters, err := c.api.FetchCountersContext(ctx)
	if err != nil {
		return nil, c.classify(ctx, err)
	}
	return counters, nil
}

// Icon returns the decoded icon of a feed, and its MIME type.
func (c *Client) Icon(ctx context.Context, feedID int64) (string, []byte, error) {
	icon, err := c.api.FeedIconContext(ctx, feedID)
	if err != nil {
		return "", nil, c.classify(ctx, err)
	}
	data, err := decodeIcon(icon.Data)
	if err != nil {
		return "", nil, err
	}
	return icon.MimeType, data, nil
}

// decodeIcon reads the icon the API sends: base64, with or without a data
// URL prefix.
func decodeIcon(s string) ([]byte, error) {
	if s == "" {
		return nil, nil
	}
	if _, after, ok := strings.Cut(s, ";base64,"); ok {
		s = after
	}
	data, err := base64.StdEncoding.DecodeString(strings.TrimSpace(s))
	if err != nil {
		return nil, errors.New("miniflux: icon is not base64")
	}
	return data, nil
}
