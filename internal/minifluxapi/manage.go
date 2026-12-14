package minifluxapi

import (
	"bytes"
	"context"
	"io"

	miniflux "miniflux.app/v2/client"
)

// Discover finds the subscriptions a web page offers.
func (c *Client) Discover(ctx context.Context, url string) (miniflux.Subscriptions, error) {
	subs, err := c.api.DiscoverContext(ctx, url)
	if err != nil {
		return nil, c.classify(ctx, err)
	}
	return subs, nil
}

// CreateFeed subscribes to feedURL inside a category, and returns the
// feed's id.
func (c *Client) CreateFeed(ctx context.Context, feedURL string, categoryID int64) (int64, error) {
	id, err := c.api.CreateFeedContext(ctx, &miniflux.FeedCreationRequest{
		FeedURL:    feedURL,
		CategoryID: categoryID,
	})
	if err != nil {
		return 0, c.classify(ctx, err)
	}
	return id, nil
}

// RefreshFeed asks the server to fetch a feed now.
func (c *Client) RefreshFeed(ctx context.Context, feedID int64) error {
	if err := c.api.RefreshFeedContext(ctx, feedID); err != nil {
		return c.classify(ctx, err)
	}
	return nil
}

// DeleteFeed removes a subscription on the server.
func (c *Client) DeleteFeed(ctx context.Context, feedID int64) error {
	if err := c.api.DeleteFeedContext(ctx, feedID); err != nil {
		return c.classify(ctx, err)
	}
	return nil
}

// ExportOPML returns every subscription as an OPML document.
func (c *Client) ExportOPML(ctx context.Context) ([]byte, error) {
	data, err := c.api.ExportContext(ctx)
	if err != nil {
		return nil, c.classify(ctx, err)
	}
	return data, nil
}

// ImportOPML uploads an OPML document as new subscriptions.
func (c *Client) ImportOPML(ctx context.Context, data []byte) error {
	if err := c.api.ImportContext(ctx, io.NopCloser(bytes.NewReader(data))); err != nil {
		return c.classify(ctx, err)
	}
	return nil
}
