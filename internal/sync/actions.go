package sync

import (
	"context"
	"encoding/json"
	"fmt"
	"time"

	"miniflux/internal/minifluxapi"
	"miniflux/internal/store"
)

// The queue's kinds.
const (
	KindStatus   = "status"
	KindStarred  = "starred"
	KindFeedRead = "feed_read"
	KindCatRead  = "category_read"
)

type statusPayload struct {
	IDs    []int64 `json:"ids"`
	Status string  `json:"status"`
}

type starredPayload struct {
	IDs     []int64 `json:"ids"`
	Starred bool    `json:"starred"`
}

type feedPayload struct {
	FeedID int64 `json:"feedID"`
}

type categoryPayload struct {
	CategoryID int64 `json:"categoryID"`
}

// SetStatus writes the new status of the entries in the copy and queues it
// for the server.
func SetStatus(ctx context.Context, s *store.Store, ids []int64, status string) error {
	if len(ids) == 0 {
		return nil
	}
	if err := s.SetStatus(ctx, ids, status); err != nil {
		return err
	}
	return enqueue(ctx, s, KindStatus, statusPayload{IDs: ids, Status: status})
}

// SetStarred writes the new star of the entries in the copy and queues it.
func SetStarred(ctx context.Context, s *store.Store, ids []int64, starred bool) error {
	if len(ids) == 0 {
		return nil
	}
	if err := s.SetStarred(ctx, ids, starred); err != nil {
		return err
	}
	return enqueue(ctx, s, KindStarred, starredPayload{IDs: ids, Starred: starred})
}

// MarkFeedRead marks the feed read in the copy at once and queues the
// same for the server.
func MarkFeedRead(ctx context.Context, s *store.Store, feedID int64) error {
	if _, err := s.MarkFeedRead(ctx, feedID); err != nil {
		return err
	}
	return enqueue(ctx, s, KindFeedRead, feedPayload{FeedID: feedID})
}

// MarkCategoryRead marks the category read in the copy at once and queues
// the same for the server.
func MarkCategoryRead(ctx context.Context, s *store.Store, categoryID int64) error {
	if _, err := s.MarkCategoryRead(ctx, categoryID); err != nil {
		return err
	}
	return enqueue(ctx, s, KindCatRead, categoryPayload{CategoryID: categoryID})
}

func enqueue(ctx context.Context, s *store.Store, kind string, payload any) error {
	data, err := json.Marshal(payload)
	if err != nil {
		return err
	}
	return s.Enqueue(ctx, kind, string(data))
}

// Flush sends the changes due at now, oldest first, until one fails; a
// failed change is scheduled again later. It returns how many it sent.
func Flush(ctx context.Context, s *store.Store, c *minifluxapi.Client, now time.Time) (int, error) {
	sent := 0
	for {
		item, ok, err := s.NextOutbox(ctx, now)
		if err != nil {
			return sent, err
		}
		if !ok {
			return sent, nil
		}
		if err := send(ctx, c, item); err != nil {
			_ = s.RetryOutbox(ctx, item.ID, now.Add(backoff(item.Attempts)))
			return sent, err
		}
		if err := s.DoneOutbox(ctx, item.ID); err != nil {
			return sent, err
		}
		sent++
	}
}

// send hands one change of the queue to the server.
func send(ctx context.Context, c *minifluxapi.Client, item store.OutboxItem) error {
	switch item.Kind {
	case KindStatus:
		var p statusPayload
		if err := json.Unmarshal([]byte(item.Payload), &p); err != nil {
			return fmt.Errorf("outbox %d: %w", item.ID, err)
		}
		return c.UpdateEntries(ctx, p.IDs, p.Status)
	case KindStarred:
		var p starredPayload
		if err := json.Unmarshal([]byte(item.Payload), &p); err != nil {
			return fmt.Errorf("outbox %d: %w", item.ID, err)
		}
		return c.UpdateEntriesStarred(ctx, p.IDs, p.Starred)
	case KindFeedRead:
		var p feedPayload
		if err := json.Unmarshal([]byte(item.Payload), &p); err != nil {
			return fmt.Errorf("outbox %d: %w", item.ID, err)
		}
		return c.MarkFeedAsRead(ctx, p.FeedID)
	case KindCatRead:
		var p categoryPayload
		if err := json.Unmarshal([]byte(item.Payload), &p); err != nil {
			return fmt.Errorf("outbox %d: %w", item.ID, err)
		}
		return c.MarkCategoryAsRead(ctx, p.CategoryID)
	}
	return fmt.Errorf("outbox %d: unknown kind %q", item.ID, item.Kind)
}

// backoff is how long a change waits after its n-th failure: 1s, 2s, 4s…
// up to five minutes.
func backoff(attempts int) time.Duration {
	if attempts > 8 {
		attempts = 8
	}
	d := time.Second << attempts
	if d > 5*time.Minute {
		d = 5 * time.Minute
	}
	return d
}
