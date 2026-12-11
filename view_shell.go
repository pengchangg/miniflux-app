package main

import (
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

var (
	readerPane   = s.Of(s.Grow(1), s.MinWidth(0))
	article      = s.Of(s.Padding(28), s.Gap(12), s.MaxWidth(720))
	articleTitle = s.Of(s.FontSize(24), s.FontWeight(s.Bold), s.MaxLines(3))
	articleLead  = s.Of(s.FontSize(15), s.TextColor(s.Palette.TextMuted), s.MaxLines(6))
)

// shell is the three-pane window: the sidebar of views and feeds, the list
// of entries, and the reader.
func (a *app) shell() {
	ui.Row().Style(window).Children(func() {
		a.sidebar()
		a.entryList()
		a.reader()
	})
}

// reader shows the entry the list selects. Reading its Markdown is the
// next stage; for now it shows what the entry is.
func (a *app) reader() {
	ui.Column().Style(readerPane).Children(func() {
		ui.Show(func() bool { return a.current.Get().ID == 0 }, func() {
			placeholder("选择一篇文章")
		}, func() {
			ui.Dynamic(func() {
				e := a.current.Get()
				ui.Column().Style(article).Children(func() {
					ui.Text(e.Title).Style(articleTitle)
					ui.Text(e.Author + " · " + ago(e.PublishedAt)).Style(small)
					ui.Text(summary(e.ContentHTML)).Style(articleLead)
				})
			})
		})
	})
}
