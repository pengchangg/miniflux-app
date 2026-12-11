package main

import (
	"context"
	"errors"
	"strings"

	"github.com/egoist/mygo/ui"

	"miniflux/internal/minifluxapi"
	"miniflux/internal/settings"
)

// onboarding asks for the server and the API token, and connects.
func (a *app) onboarding() {
	ui.Column().Style(onboarding).Children(func() {
		ui.Text("Miniflux").Style(appName)
		ui.Text("连接到你的 Miniflux 服务器").Style(subtitle)
		ui.Column().Style(loginForm).Children(func() {
			ui.TextInput(a.server).Placeholder("https://miniflux.example.org").Label("服务器地址")
			ui.TextInput(a.token).Placeholder("API Token").Label("API Token")
		})
		ui.Show(func() bool { return a.connectErr.Get() != "" }, func() {
			ui.Text(a.connectErr).Style(dangerNote)
		})
		ui.Row().Style(row).Children(func() {
			ui.PrimaryButton(func() string {
				if a.connecting.Get() {
					return "连接中…"
				}
				return "连接"
			}).Disabled(func() bool { return a.connecting.Get() }).OnClick(a.connect)
			ui.Button("了解 Miniflux").OnClick(func() {
				ui.Current().OpenURL("https://miniflux.app")
			})
		})
		ui.Text("还没有 API Token？在 Miniflux 的 Settings → API Keys 创建。").Style(small)
	})
}

// connect checks the server and the token off the main thread, then saves
// both and shows the shell.
func (a *app) connect() {
	if a.connecting.Peek() {
		return
	}
	server, err := settings.NormalizeServer(a.server.Peek())
	if err != nil {
		a.connectErr.Set(err.Error())
		return
	}
	token := strings.TrimSpace(a.token.Peek())
	if token == "" {
		a.connectErr.Set("请填写 API Token")
		return
	}
	a.connectErr.Set("")
	a.connecting.Set(true)
	a.run(func() {
		if err := a.check(context.Background(), server, token); err != nil {
			a.update(func() {
				a.connecting.Set(false)
				a.connectErr.Set(hint(err))
			})
			return
		}
		if err := a.persist(server, token); err != nil {
			a.update(func() {
				a.connecting.Set(false)
				a.connectErr.Set("保存失败：" + err.Error())
			})
			return
		}
		a.update(func() {
			a.connecting.Set(false)
			a.cfg.ServerURL = server
			a.token.Set("")
		})
		// Opening the copy and syncing changes signals of its own, so it
		// runs outside the update above rather than inside it.
		a.afterLogin(server, token)
	})
}

// checkServer asks the server who the token belongs to.
func checkServer(ctx context.Context, server, token string) error {
	c, err := minifluxapi.New(server, token)
	if err != nil {
		return err
	}
	_, err = c.Me(ctx)
	return err
}

// persistLogin remembers the server in the configuration and the token in
// the credential store.
func persistLogin(server, token string) error {
	cfg, err := settings.Load()
	if err != nil {
		return err
	}
	cfg.ServerURL = server
	if err := cfg.Save(); err != nil {
		return err
	}
	return settings.SetToken(server, token)
}

// hint turns the API's error into what the form says.
func hint(err error) string {
	switch {
	case errors.Is(err, minifluxapi.ErrUnauthorized):
		return "API Token 无效，请在 Miniflux 的 Settings → API Keys 重新生成"
	case errors.Is(err, minifluxapi.ErrUnreachable):
		return "连不上服务器，请检查地址、网络和代理设置"
	default:
		return "服务器返回错误：" + err.Error()
	}
}
