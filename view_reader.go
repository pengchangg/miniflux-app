package main

import (
	"errors"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/markdown"

	"miniflux/internal/store"
)

var (
	readerPane  = s.Of(s.Grow(1), s.MinWidth(0), s.Font(readFont))
	articleHead = s.Of(s.Padding(24, 32, 14), s.Gap(8), s.BorderWidth(1), s.BorderColor(s.Palette.Border))
	// The body sits in a column no wider than a comfortable line of
	// Chinese, centred in the pane.
	bodyWrap  = s.Of(s.Width(s.Fill), s.Justify(s.Center))
	articleBo = s.Of(s.Width(s.Fill), s.MaxWidth(760), s.Padding(20, 32, 56), s.Gap(14))
	articleH1 = s.Of(s.FontSize(24), s.FontWeight(s.Bold), s.LineHeight(1.35), s.MaxLines(4))
	articleBy = s.Of(s.FontSize(12), s.TextColor(s.Palette.TextMuted), s.SingleLine(true))
	headRow   = s.Of(s.Direction(s.Horizontal), s.Gap(8), s.Align(s.Center))
)

// reader shows the selected entry as the Markdown its HTML was converted
// to: the article's audio on top, then the text, with its pictures from
// the cache, all in a column wide enough to read but not wider.
func (a *app) reader() {
	ui.Column().Style(readerPane).Children(func() {
		ui.Show(func() bool { return a.current.Get().ID == 0 }, func() {
			placeholder("选择一篇文章")
		}, func() {
			ui.Dynamic(func() {
				e := a.current.Get()
				ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill), s.MinWidth(0)).Children(func() {
					a.articleHeader(e)
					ui.ScrollView().Style(s.Grow(1), s.MinWidth(0)).Children(func() {
						ui.Row().Style(bodyWrap).Children(func() {
							ui.Column().Style(articleBo).Children(func() {
								ui.Show(func() bool { return len(a.audio.Get()) > 0 }, func() {
									ui.For(a.audio, func(u string) string { return u }, func(u string) {
										a.audioPlayer(u)
									})
								})
								markdown.View(func() string { return a.markdownOf(e) }, a.mdOptions())
							})
						})
					})
				})
			})
		})
	})
}

// articleHeader is what the reader shows above the text: the title, then
// the feed, the age and the state, and what one can do with the entry.
func (a *app) articleHeader(e store.Entry) {
	ui.Column().Style(articleHead).Children(func() {
		ui.Text(e.Title).Style(articleH1)
		ui.Row().Style(headRow).Children(func() {
			base := feedTitle(a, e.FeedID) + " · " + ago(e.PublishedAt)
			ui.Text(func() string {
				line := base
				if a.current.Get().Status == "unread" {
					line = "● 未读 · " + line
				}
				if a.current.Get().Starred {
					line += " · ★ 已收藏"
				}
				return line
			}).Style(articleBy)
			ui.Spacer()
			ui.Button(func() string {
				if a.current.Get().Status == "read" {
					return "标为未读"
				}
				return "标为已读"
			}).Tooltip("M").OnClick(a.toggleRead)
			ui.Button(func() string {
				if a.current.Get().Starred {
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

// mdOptions are the reader's Markdown options: a Chinese reading face at
// a size that suits long texts, pictures through the cache, links in the
// browser.
func (a *app) mdOptions() *markdown.Options {
	if a.md != nil {
		return a.md
	}
	a.md = &markdown.Options{
		Theme: &markdown.Theme{
			FontSize:     17,
			Font:         readFont,
			LineHeight:   1.8,
			BlockSpacing: 0.9,
		},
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
