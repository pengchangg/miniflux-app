package main

import (
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// The sizes and looks the window shares. The three panes keep these
// widths; the list rows keep this height, so the list need not measure
// them.
const (
	sideWidth  = 220
	listWidth  = 360
	listRowH   = 78
	paneHeader = 52

	// readFont is the face the whole window reads in: Microsoft's own
	// Chinese UI face, present on every Windows install.
	readFont = "Microsoft YaHei UI"
)

var (
	window = s.Of(s.Direction(s.Horizontal), s.Width(s.Fill), s.Height(s.Fill), s.Align(s.Stretch), s.Font(readFont))

	// The three panes of the shell, from the sidebar to the reader.
	side      = s.Of(s.Width(sideWidth), s.Background(s.Palette.Surface), s.NoShrink(true))
	entryList = s.Of(s.Width(listWidth), s.NoShrink(true), s.BorderWidth(1), s.BorderColor(s.Palette.Border))
	reader    = s.Of(s.Grow(1), s.MinWidth(0))

	// Text.
	appName  = s.Of(s.FontSize(34), s.FontWeight(s.Bold))
	subtitle = s.Of(s.FontSize(16), s.TextColor(s.Palette.TextMuted))
	title    = s.Of(s.FontSize(20), s.FontWeight(s.Bold))
	muted    = s.TextColor(s.Palette.TextMuted)
	small    = s.Of(s.FontSize(12), s.TextColor(s.Palette.TextMuted))
	bold     = s.FontWeight(s.Bold)
	oneLine  = s.SingleLine(true)

	// Spacing.
	row     = s.Of(s.Direction(s.Horizontal), s.Gap(10), s.Align(s.Center))
	wrapRow = s.Of(s.Direction(s.Horizontal), s.Gap(10), s.Align(s.Center), s.Wrap(true))

	// The onboarding screen sits in the middle of the window.
	onboarding = s.Of(s.Width(s.Fill), s.Height(s.Fill), s.Gap(14), s.Padding(32),
		s.Align(s.Center), s.Justify(s.Center), s.Font(readFont))
	loginForm  = s.Of(s.Width(380), s.Gap(10))
	dangerNote = s.Of(s.TextColor(s.Palette.Danger), s.TextAlign(s.Center), s.MaxWidth(380))
)

// placeholder fills a pane with a centred dimmed note: the note follows
// its value, so it can change without the pane being made again.
func placeholder[T ui.StringValue](note T) {
	ui.Box().Style(s.Width(s.Fill), s.Height(s.Fill), s.Align(s.Center), s.Justify(s.Center), s.Padding(24)).Children(func() {
		ui.Text(note).Style(small, s.TextAlign(s.Center))
	})
}
