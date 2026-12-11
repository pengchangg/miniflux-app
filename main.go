package main

import (
	"log"

	"github.com/egoist/mygo"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// app is the state the window shows. The later stages add the settings and
// the Miniflux client here; the interface follows its signals.
type app struct {
	win *mygo.Window
	// configured is true once a Miniflux server answers with the stored
	// credentials, and the window shows the shell rather than onboarding.
	configured *ui.Signal[bool]
}

func newApp() *app {
	return &app{configured: ui.NewSignal(false)}
}

// view makes the window's interface. It runs once, as the window opens.
func (a *app) view() {
	ui.Show(func() bool { return !a.configured.Get() }, func() {
		a.onboarding()
	}, func() {
		a.shell()
	})
}

// onboarding asks for a server and an API token. It is a placeholder until
// the next stage adds the fields that connect.
func (a *app) onboarding() {
	c := ui.Current()
	ui.Column().Style(onboarding).Children(func() {
		ui.Text("Miniflux").Style(appName)
		ui.Text("原生桌面的 Miniflux 阅读器").Style(s.Of(s.FontSize(15), muted))
		ui.Text("下一步会在这里填写服务器地址和 API Token。").Style(onboardingNote, muted)
		ui.Row().Style(row).Children(func() {
			ui.PrimaryButton("连接服务器").Disabled(true).Tooltip("下一个阶段实现")
			ui.Button("了解 Miniflux").OnClick(func() {
				c.OpenURL("https://miniflux.app")
			})
		})
	})
}

// shell is the three-pane window the client grows into: the sidebar of
// categories and feeds, the list of entries, and the reader.
func (a *app) shell() {
	ui.Row().Style(window).Children(func() {
		ui.Column().Style(side).Children(func() {
			placeholder("分类与订阅源")
		})
		ui.Column().Style(entryList).Children(func() {
			placeholder("文章列表")
		})
		ui.Column().Style(reader).Children(func() {
			placeholder("选择一篇文章")
		})
	})
}

// menu is the application menu. The items after this stage enable and
// fill it.
func menu() *mygo.Menu {
	return mygo.NewMenu([]*mygo.MenuItem{
		{Label: "文件", Submenu: []*mygo.MenuItem{
			{Label: "设置…", Accelerator: "CmdOrCtrl+,", Disabled: true},
			mygo.Separator(),
			{Role: mygo.RoleQuit},
		}},
		{Label: "查看", Submenu: []*mygo.MenuItem{
			{Label: "全部文章", Accelerator: "CmdOrCtrl+1", Disabled: true},
			{Label: "未读", Accelerator: "CmdOrCtrl+2", Disabled: true},
			{Label: "收藏", Accelerator: "CmdOrCtrl+3", Disabled: true},
			mygo.Separator(),
			{Label: "刷新", Accelerator: "CmdOrCtrl+R", Disabled: true},
		}},
		{Role: mygo.RoleWindowMenu},
		{Label: "帮助", Submenu: []*mygo.MenuItem{
			{Label: "Miniflux 文档", Disabled: true},
		}},
	})
}

func main() {
	a := newApp()
	mygo.App.SetMenu(menu())
	mygo.App.WhenReady(func() {
		a.win = mygo.NewWindow(mygo.WindowOptions{
			Title:     "Miniflux",
			Width:     1200,
			Height:    800,
			MinWidth:  900,
			MinHeight: 600,
			// Opens where the user left it last time.
			StateKey: "main",
			// The window shows the interface MyGo draws, not a web page.
			Content: ui.View(a.view),
		})
	})
	if err := mygo.App.Run(); err != nil {
		log.Fatal(err)
	}
}
