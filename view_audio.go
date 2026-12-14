package main

import (
	"fmt"
	"strings"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/video"

	"miniflux/internal/htmlmd"
	"miniflux/internal/store"
)

var (
	audioCard  = s.Of(s.Padding(10, 12), s.Gap(10), s.Align(s.Center), s.BorderWidth(1), s.BorderColor(s.Palette.Border), s.Radius(8))
	audioLabel = s.Of(s.FontSize(12), s.TextColor(s.Palette.TextMuted), s.SingleLine(true))
	audioTime  = s.Of(s.FontSize(12), s.TextColor(s.Palette.TextMuted))
)

// audioURLs is what the reader can play: the entry's enclosures, plus the
// audio its HTML points at.
func audioURLs(e store.Entry) []string {
	var out []string
	seen := map[string]bool{}
	add := func(u string) {
		u = strings.TrimSpace(u)
		if u == "" || seen[u] {
			return
		}
		seen[u] = true
		out = append(out, u)
	}
	for _, u := range strings.Split(e.Enclosures, "\n") {
		add(u)
	}
	for _, u := range htmlmd.AudioSources(e.ContentHTML, e.URL) {
		add(u)
	}
	return out
}

// playerFor opens an audio address once, and remembers it — and a failed
// opening, so the reader offers the browser instead.
func (a *app) playerFor(url string) *ui.VideoPlayer {
	if p, made := a.players[url]; made {
		return p
	}
	p, err := video.OpenURL(url)
	if err != nil {
		a.players[url] = nil
		return nil
	}
	a.players[url] = p
	return p
}

// closePlayers frees the players of the entry that was open before.
func (a *app) closePlayers() {
	want := map[string]bool{}
	for _, u := range a.audio.Peek() {
		want[u] = true
	}
	for u, p := range a.players {
		if !want[u] {
			if p != nil {
				p.Close()
			}
			delete(a.players, u)
		}
	}
}

// audioPlayer is one audio of the article: play and pause, its progress
// and times, jumps of fifteen seconds, and the browser when the system
// cannot play it here.
func (a *app) audioPlayer(url string) {
	p := a.playerFor(url)
	if p == nil {
		ui.Row().Style(audioCard).Children(func() {
			ui.Text("音频附件").Style(audioLabel)
			ui.Spacer()
			ui.Button("在浏览器打开").OnClick(func() { ui.Current().OpenURL(url) })
		})
		return
	}
	ui.Row().Style(audioCard).Children(func() {
		ui.Button(func() string {
			if p.Playing() {
				return "⏸ 暂停"
			}
			return "▶ 播放"
		}).OnClick(func() {
			switch {
			case p.Ended():
				p.Seek(0)
				p.Play()
			case p.IsPlaying():
				p.Pause()
			default:
				p.Play()
			}
		})
		ui.Column().Style(s.Gap(4), s.Grow(1), s.MinWidth(0)).Children(func() {
			ui.Text("音频附件").Style(audioLabel)
			ui.ProgressBar(func() float64 {
				d := p.Duration()
				if d <= 0 {
					return 0
				}
				return float64(p.Position()) / float64(d)
			}).Style(s.Width(s.Fill))
			ui.Row().Style(s.Gap(8), s.Align(s.Center)).Children(func() {
				ui.Text(func() string { return clock(p.Position()) + " / " + clock(p.Duration()) }).Style(audioTime)
				ui.Spacer()
				ui.Button("−15 秒").OnClick(func() {
					d := p.Position() - 15*time.Second
					if d < 0 {
						d = 0
					}
					p.Seek(d)
				})
				ui.Button("+15 秒").OnClick(func() { p.Seek(p.Position() + 15*time.Second) })
			})
		})
	})
}

// clock is a duration as m:ss, or h:mm:ss past the hour.
func clock(d time.Duration) string {
	if d < 0 {
		d = 0
	}
	m, s := int(d.Minutes()), int(d.Seconds())%60
	if h := m / 60; h > 0 {
		return fmt.Sprintf("%d:%02d:%02d", h, m%60, s)
	}
	return fmt.Sprintf("%d:%02d", m, s)
}
