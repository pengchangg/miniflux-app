package main

import (
	"errors"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/markdown"

	"miniflux/internal/store"
)

var (
	readerPane  = s.Of(s.Grow(1), s.MinWidth(0))
	articleHead = s.Of(s.Padding(20, 28, 12), s.Gap(8), s.BorderWidth(1), s.BorderColor(s.Palette.Border))
	articleBody = s.Of(s.Padding(12, 28, 28), s.MaxWidth(760), s.Gap(12))
	articleH1   = s.Of(s.FontSize(22), s.FontWeight(s.Bold), s.MaxLines(3))
	articleBy   = s.Of(s.FontSize(12), s.TextColor(s.Palette.TextMuted), s.SingleLine(true))
)

// reader shows the selected entry as the Markdown its HTML was converted
// to, with its pictures loaded from the cache.
func (a *app) reader() {
	ui.Column().Style(readerPane).Children(func() {
		ui.Show(func() bool { return a.current.Get().ID == 0 }, func() {
			placeholder("选择一篇文章")
		}, func() {
			ui.Dynamic(func() {
				e := a.current.Get()
				ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill), s.MinWidth(0)).Children(func() {
					a.articleHeader(e)
					ui.ScrollView().Style(s.Grow(1)).Children(func() {
						ui.Column().Style(articleBody).Children(func() {
							markdown.View(func() string { return a.markdownOf(e) }, a.mdOptions())
						})
					})
				})
			})
		})
	})
}

// articleHeader is what the reader shows above the text: the title, the
// feed and the age, and what one can do with the entry.
func (a *app) articleHeader(e store.Entry) {
	ui.Column().Style(articleHead).Children(func() {
		ui.Text(e.Title).Style(articleH1)
		ui.Row().Style(row).Children(func() {
			ui.Text(feedTitle(a, e.FeedID) + " · " + ago(e.PublishedAt)).Style(articleBy)
			ui.Spacer()
			ui.Button(func() string {
				if e.Status == "read" {
					return "标为未读"
				}
				return "标为已读"
			}).Tooltip("M").OnClick(a.toggleRead)
			ui.Button(func() string {
				if e.Starred {
					return "取消收藏"
				}
				return "收藏"
			}).Tooltip("S").OnClick(a.toggleStarred)
			ui.Button("打开原网页").Disabled(e.URL == "").OnClick(func() {
				ui.Current().OpenURL(e.URL)
			})
		})
	})
}

// markdownOf is the text of the reader: the converted entry, or its
// summary until the conversion is done.
func (a *app) markdownOf(e store.Entry) string {
	if e.ContentMD != "" {
		return e.ContentMD
	}
	if lead := summary(e.ContentHTML); lead != "" {
		return lead
	}
	return "_（这篇文章没有正文。）_"
}

// mdOptions are the reader's Markdown options: pictures through the cache,
// links in the browser.
func (a *app) mdOptions() *markdown.Options {
	if a.md != nil {
		return a.md
	}
	a.md = &markdown.Options{
		LoadImage: func(url string) (ui.ImageSource, error) {
			if a.images == nil {
				return nil, errNoImages
			}
			return a.images.Load(url)
		},
		OnLink: func(url string) { ui.Current().OpenURL(url) },
	}
	return a.md
}

// errNoImages is what the reader reports when its picture cache is not open yet.
var errNoImages = errors.New("reader: no image cache")
