package main

import (
	"context"
	"fmt"
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"miniflux/internal/sync"
)

// subscription is one feed the discovery offered in the add dialog.
type subscription struct {
	URL   string
	Title string
}

// openAddFeed shows the dialog with a clean slate.
func (a *app) openAddFeed() {
	a.feedURL.Set("")
	a.subs.Set(nil)
	a.chosenSub.Set("")
	a.addErr.Set("")
	a.addBusy.Set(false)
	if cats := a.cats.Peek(); len(cats) > 0 {
		want := a.chosenCat.Peek()
		found := false
		for _, c := range cats {
			if c.Title == want {
				found = true
				break
			}
		}
		if !found {
			a.chosenCat.Set(cats[0].Title)
		}
	}
	a.addingFeed.Set(true)
}

// addFeedDialog is the modal that subscribes: a page or feed address, the
// feeds discovered behind it, a category, and Add.
func (a *app) addFeedDialog() {
	ui.Dialog(a.addingFeed, func(panel ui.Element) {
		panel.Style(s.Of(s.Width(460), s.Gap(10), s.Padding(6)))
		ui.Text("添加订阅").Style(bold)
		ui.Row().Style(s.Gap(8)).Children(func() {
			ui.TextInput(a.feedURL).OnSubmit(a.discover).
				Placeholder("https://example.com/feed.xml").
				Label("页面或订阅地址").Style(s.Grow(1))
			ui.Button("发现").OnClick(a.discover).Disabled(func() bool { return a.addBusy.Get() })
		})
		ui.Show(func() bool { return a.addBusy.Get() }, func() {
			ui.Row().Style(s.Gap(8)).Children(func() {
				ui.Spinner()
				ui.Text("进行中…").Style(small)
			})
		})
		ui.Show(func() bool { return len(a.subs.Get()) > 0 }, func() {
			ui.Text("选择订阅源：").Style(small)
			ui.For(a.subs, func(su subscription) string { return su.URL }, func(su subscription) {
				ui.Row().Style(s.Of(s.Padding(4, 6), s.Gap(8), s.Align(s.Center))).
					Role(ui.RoleButton).Label(su.Title).
					OnClick(func() { a.chosenSub.Set(su.URL) }).
					Children(func() {
						ui.Show(func() bool { return a.chosenSub.Get() == su.URL }, func() {
							ui.Text("●").Style(s.TextColor(s.Palette.Accent))
						}, func() {
							ui.Text("　").Style(small)
						})
						ui.Text(su.Title).Style(entryTitle)
					})
			})
		})
		ui.Row().Style(s.Gap(8)).Children(func() {
			ui.Text("分类：").Style(small)
			ui.Combobox(a.chosenCat, func() []string {
				var titles []string
				for _, c := range a.cats.Get() {
					titles = append(titles, c.Title)
				}
				return titles
			}).Label("分类").Style(s.Width(220))
		})
		ui.Show(func() bool { return a.addErr.Get() != "" }, func() {
			ui.Text(a.addErr).Style(s.Of(s.FontSize(12), s.TextColor(s.Palette.Danger)))
		})
		ui.Row().Style(s.Of(s.Gap(8), s.Justify(s.End))).Children(func() {
			ui.Button("取消").OnClick(func() { a.addingFeed.Set(false) })
			ui.Button("添加订阅").OnClick(a.addFeed).
				Disabled(func() bool {
					return a.chosenSub.Get() == "" && strings.TrimSpace(a.feedURL.Get()) == ""
				})
		})
	})
}

// discover asks the server which feeds the page offers.
func (a *app) discover() {
	url := strings.TrimSpace(a.feedURL.Peek())
	if url == "" || a.client == nil {
		return
	}
	a.addBusy.Set(true)
	a.addErr.Set("")
	a.subs.Set(nil)
	a.chosenSub.Set("")
	a.run(func() {
		subs, err := a.client.Discover(context.Background(), url)
		list := make([]subscription, 0, len(subs))
		for _, su := range subs {
			title := su.Title
			if title == "" {
				title = su.URL
			}
			list = append(list, subscription{URL: su.URL, Title: title})
		}
		a.update(func() {
			a.addBusy.Set(false)
			if err != nil {
				a.addErr.Set(hint(err))
				return
			}
			if len(list) == 0 {
				a.addErr.Set("这个页面没有发现订阅源")
				return
			}
			a.subs.Set(list)
			a.chosenSub.Set(list[0].URL)
		})
	})
}

// addFeed subscribes to the chosen feed and shows it in the sidebar.
func (a *app) addFeed() {
	if a.client == nil || a.db == nil {
		return
	}
	feedURL := a.chosenSub.Peek()
	if feedURL == "" {
		feedURL = strings.TrimSpace(a.feedURL.Peek())
	}
	if feedURL == "" {
		return
	}
	catID := int64(0)
	cats := a.cats.Peek()
	for _, c := range cats {
		if c.Title == a.chosenCat.Peek() {
			catID = c.ID
			break
		}
	}
	if catID == 0 && len(cats) > 0 {
		catID = cats[0].ID
	}
	a.addBusy.Set(true)
	a.addErr.Set("")
	a.run(func() {
		id, err := sync.AddFeed(context.Background(), a.client, a.db, feedURL, catID, a.cfg.PageSize)
		a.update(func() {
			a.addBusy.Set(false)
			if err != nil {
				a.addErr.Set(hint(err))
				return
			}
			a.addingFeed.Set(false)
			a.feedURL.Set("")
			a.subs.Set(nil)
			a.chosenSub.Set("")
			a.loadErr.Set("")
			a.reload()
			a.scope.Set(fmt.Sprintf("feed:%d", id))
		})
	})
}
