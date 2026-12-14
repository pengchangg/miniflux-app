package main

import (
	"fmt"
	"strings"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"miniflux/internal/store"
)

var (
	listPane   = s.Of(s.Width(listWidth), s.NoShrink(true), s.BorderWidth(1), s.BorderColor(s.Palette.Border))
	listHeader = s.Of(s.Height(paneHeader), s.Padding(0, 14), s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(8),
		s.BorderWidth(1), s.BorderColor(s.Palette.Border))
	entryRowStyle = s.Of(s.Padding(10, 14), s.Gap(10), s.Align(s.Start))
	entryTitle    = s.Of(s.FontSize(14), s.FontWeight(s.Semibold), s.MaxLines(2))
	entryMeta     = s.Of(s.FontSize(12), s.TextColor(s.Palette.TextMuted), s.SingleLine(true))
	dotUnread     = s.Of(s.Width(8), s.Height(8), s.Radius(4), s.Background(s.Palette.Accent))
	dotRead       = s.Of(s.Width(8), s.Height(8), s.Radius(4), s.Background(s.Transparent))
	emptyNote     = s.Of(s.FontSize(12), s.TextColor(s.Palette.TextMuted), s.TextAlign(s.Center))
)

// entryList is the middle pane: the entries of the chosen view, newest
// first, each with its feed and age.
func (a *app) entryList() {
	ui.Column().Style(listPane).Children(func() {
		ui.Row().Style(listHeader).Children(func() {
			ui.Text(func() string { return a.listTitle() }).Style(bold)
			ui.Spacer()
			ui.Text(func() string { return fmt.Sprintf("%d 篇", len(a.entries.Get())) }).Style(small)
		})
		a.toolbar()
		ui.Show(func() bool { return a.loading.Get() }, func() {
			ui.Row().Style(s.Padding(0, 14), s.Gap(8), s.Align(s.Center)).Children(func() {
				ui.Spinner()
				ui.Text("正在更新…").Style(small)
			})
		})
		ui.Show(func() bool { return a.loadErr.Get() != "" }, func() {
			ui.Text(a.loadErr).Style(s.Of(s.FontSize(12), s.TextColor(s.Palette.Danger), s.Padding(0, 14)))
		})
		ui.Show(func() bool { return len(a.entries.Get()) == 0 }, func() {
			placeholder(func() string {
				if a.searching.Get() != "" {
					return "没有匹配的文章"
				}
				return "这里还没有文章"
			})
		}, func() {
			ui.List(a.entries, func(e store.Entry) int64 { return e.ID }, a.entryRow).
				Select(a.selected).
				EstimatedRowHeight(listRowH).
				RowLabel(func(e store.Entry) string { return e.Title }).
				Label("文章列表").
				Style(s.Grow(1))
		})
	})
}

// entryRow builds one row of the list: a dot for unread, the title, and the
// feed with the age.
func (a *app) entryRow(e store.Entry, _ ui.ListRow) {
	dot := dotRead
	if e.Status == "unread" {
		dot = dotUnread
	}
	ui.Row().Style(entryRowStyle).Children(func() {
		ui.Box().Style(dot)
		ui.Column().Style(s.Gap(3), s.Grow(1), s.MinWidth(0)).Children(func() {
			ui.Text(e.Title).Style(entryTitle)
			ui.Text(feedTitle(a, e.FeedID) + " · " + ago(e.PublishedAt)).Style(entryMeta)
			if lead := summary(e.ContentHTML); lead != "" {
				ui.Text(lead).Style(s.Of(s.FontSize(12), s.TextColor(s.Palette.TextMuted), s.MaxLines(2)))
			}
		})
	})
}

// listTitle names the view the list shows.
func (a *app) listTitle() string {
	if q := a.searching.Get(); q != "" {
		return "搜索：" + q
	}
	v := a.scope.Get()
	switch v {
	case "all":
		return "全部"
	case "unread":
		return "未读"
	case "starred":
		return "收藏"
	}
	if strings.HasPrefix(v, "feed:") {
		for _, f := range a.feeds.Peek() {
			if fmt.Sprintf("feed:%d", f.ID) == v {
				return f.Title
			}
		}
	}
	return "文章"
}

func feedTitle(a *app, id int64) string {
	for _, f := range a.feeds.Peek() {
		if f.ID == id {
			return f.Title
		}
	}
	return ""
}

// ago says how long before now the entry was published.
func ago(t time.Time) string {
	if t.IsZero() {
		return ""
	}
	d := time.Since(t)
	switch {
	case d < time.Minute:
		return "刚刚"
	case d < time.Hour:
		return fmt.Sprintf("%d 分钟前", int(d.Minutes()))
	case d < 24*time.Hour:
		return fmt.Sprintf("%d 小时前", int(d.Hours()))
	case d < 7*24*time.Hour:
		return fmt.Sprintf("%d 天前", int(d.Hours()/24))
	default:
		return t.Local().Format("2006-01-02")
	}
}

// summary turns the entry's HTML into one line of text for the list.
func summary(html string) string {
	var b strings.Builder
	inTag := false
	for _, r := range html {
		switch {
		case r == '<':
			inTag = true
		case r == '>':
			inTag = false
			b.WriteRune(' ')
		case !inTag:
			b.WriteRune(r)
		}
	}
	text := strings.Join(strings.Fields(b.String()), " ")
	if r := []rune(text); len(r) > 120 {
		return string(r[:120]) + "…"
	}
	return text
}
