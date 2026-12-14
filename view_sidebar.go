package main

import (
	"fmt"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

var sideBrand = s.Of(s.FontSize(13), s.FontWeight(s.Bold), s.TextColor(s.Palette.TextMuted),
	s.Padding(6, 20, 4))

// sidebar chooses what the list shows: everything, the unread entries, the
// starred ones, or one feed. The feeds carry their unread counts.
func (a *app) sidebar() {
	open := ui.NewSignal(true)
	ui.Column().Style(side).Children(func() {
		ui.Text("Miniflux").Style(sideBrand)
		ui.Sidebar(a.scope, func() {
			ui.SidebarSection("阅读", open, func() {
				ui.SidebarItem("all", nil, "全部")
				ui.SidebarItem("unread", nil, "未读")
				ui.SidebarItem("starred", nil, "收藏")
			})
			// The categories and their feeds change when a sync brings new
			// ones, so this part is made again then.
			ui.Dynamic(func() {
				categories := a.cats.Get()
				feeds := a.feeds.Get()
				for _, c := range categories {
					cat := c
					ui.SidebarSection(cat.Title, ui.NewSignal(true), func() {
						for _, f := range feeds {
							if f.CategoryID != cat.ID {
								continue
							}
							feed := f
							item := ui.SidebarItem(fmt.Sprintf("feed:%d", feed.ID), nil, feed.Title)
							if feed.Unread > 0 {
								n := feed.Unread
								item.Children(func() { ui.Badge(fmt.Sprintf("%d", n)) })
							}
							// Right-click a feed for what to do with it.
							item.ContextMenu(func(m *ui.Menu) {
								m.Item("刷新该源").OnClick(func() { a.refreshFeed(feed.ID) })
								m.Item("全部已读").OnClick(func() { a.markFeedRead(feed.ID) })
								m.Separator()
								m.Item("退订").Danger().OnClick(func() { a.deleteFeed(feed) })
							})
						}
					}).ContextMenu(func(m *ui.Menu) {
						// Right-click the section (its title bar) for the
						// category-wide action.
						m.Item("分类全部已读").OnClick(func() { a.markCategoryRead(cat.ID) })
					})
				}
			})
		}).Label("订阅").Style(s.Grow(1))
	})
}
