package minifluxapi

import "context"

// UpdateEntries marks the entries read or unread on the server.
func (c *Client) UpdateEntries(ctx context.Context, ids []int64, status string) error {
	if err := c.api.UpdateEntriesContext(ctx, ids, status); err != nil {
		return c.classify(ctx, err)
	}
	return nil
}

// UpdateEntriesStarred stars or unstars the entries on the server.
func (c *Client) UpdateEntriesStarred(ctx context.Context, ids []int64, starred bool) error {
	if err := c.api.UpdateEntriesStarredContext(ctx, ids, starred); err != nil {
		return c.classify(ctx, err)
	}
	return nil
}

// MarkFeedAsRead marks every entry of a feed read on the server.
func (c *Client) MarkFeedAsRead(ctx context.Context, feedID int64) error {
	if err := c.api.MarkFeedAsReadContext(ctx, feedID); err != nil {
		return c.classify(ctx, err)
	}
	return nil
}

// MarkCategoryAsRead marks every entry of a category read on the server.
func (c *Client) MarkCategoryAsRead(ctx context.Context, categoryID int64) error {
	if err := c.api.MarkCategoryAsReadContext(ctx, categoryID); err != nil {
		return c.classify(ctx, err)
	}
	return nil
}
