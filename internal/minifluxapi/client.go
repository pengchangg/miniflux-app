// Package minifluxapi wraps the official Miniflux client: it builds it with
// the app's transport, and turns its errors into the three the interface
// shows.
package minifluxapi

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"time"

	miniflux "miniflux.app/v2/client"

	"github.com/egoist/mygo/netproxy"

	"miniflux/internal/settings"
)

// ErrUnauthorized reports that the server rejected the token.
// ErrUnreachable that the app could not talk to it at all.
// ErrServer that it answered with an error of its own.
var (
	ErrUnauthorized = errors.New("miniflux: token rejected")
	ErrUnreachable  = errors.New("miniflux: cannot reach the server")
	ErrServer       = errors.New("miniflux: the server answered with an error")
)

const (
	userAgent = "MinifluxDesktop/0.1.0"
	timeout   = 20 * time.Second
)

// Client is a Miniflux server, reached with the user's token.
type Client struct {
	api   *miniflux.Client
	http  *http.Client
	base  string
	token string
}

// New builds a client for the server at serverURL, which may be typed
// without a scheme.
func New(serverURL, token string) (*Client, error) {
	base, err := settings.NormalizeServer(serverURL)
	if err != nil {
		return nil, err
	}
	token = strings.TrimSpace(token)
	if token == "" {
		return nil, errors.New("API Token 不能为空")
	}
	hc := &http.Client{Transport: userAgentTransport{netproxy.Transport()}, Timeout: timeout}
	api := miniflux.NewClientWithOptions(base, miniflux.WithAPIKey(token), miniflux.WithHTTPClient(hc))
	return &Client{api: api, http: hc, base: base, token: token}, nil
}

// Me returns the user the token belongs to, which tells whether the server
// and the token are right.
func (c *Client) Me(ctx context.Context) (*miniflux.User, error) {
	user, err := c.api.MeContext(ctx)
	if err != nil {
		return nil, c.classify(ctx, err)
	}
	return user, nil
}

// Base returns the normalized address of the server.
func (c *Client) Base() string { return c.base }

// classify asks the server once more which kind of failure this is: the
// client library reports no HTTP status, so an unauthorized token and an
// unreachable server look alike up to the message.
func (c *Client) classify(ctx context.Context, err error) error {
	req, rerr := http.NewRequestWithContext(ctx, http.MethodGet, c.base+"/v1/me", nil)
	if rerr != nil {
		return fmt.Errorf("%w: %v", ErrServer, err)
	}
	req.Header.Set("X-Auth-Token", c.token)

	resp, perr := c.http.Do(req)
	if perr != nil {
		return fmt.Errorf("%w: %v", ErrUnreachable, perr)
	}
	defer resp.Body.Close()
	switch {
	case resp.StatusCode == http.StatusUnauthorized, resp.StatusCode == http.StatusForbidden:
		return fmt.Errorf("%w: %s", ErrUnauthorized, resp.Status)
	case resp.StatusCode >= 200 && resp.StatusCode < 300:
		return fmt.Errorf("%w: %v", ErrServer, err)
	default:
		return fmt.Errorf("%w: %s", ErrServer, resp.Status)
	}
}

// userAgentTransport names the app in every request the library makes.
type userAgentTransport struct{ rt http.RoundTripper }

func (t userAgentTransport) RoundTrip(r *http.Request) (*http.Response, error) {
	r = r.Clone(r.Context())
	r.Header.Set("User-Agent", userAgent)
	return t.rt.RoundTrip(r)
}
