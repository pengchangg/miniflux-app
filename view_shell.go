package main

import (
	"github.com/egoist/mygo/ui"
)

// shell is the three-pane window: the sidebar of views and feeds, the list
// of entries, and the reader, plus the dialogs that open over it.
func (a *app) shell() {
	ui.Row().Style(window).Children(func() {
		a.sidebar()
		a.entryList()
		a.reader()
	})
	a.addFeedDialog()
}
