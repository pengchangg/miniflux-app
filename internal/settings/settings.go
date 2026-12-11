// Package settings keeps what the client remembers between runs: the
// configuration in a JSON file of the user data directory, and the API
// token in the system's credential store.
package settings

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"strings"

	"github.com/egoist/mygo"
)

// Config is the client's configuration.
type Config struct {
	ServerURL      string  `json:"serverURL"`
	RefreshMinutes int     `json:"refreshMinutes"`
	PageSize       int     `json:"pageSize"`
	ShowRead       bool    `json:"showRead"`
	FontScale      float64 `json:"fontScale"`
	Notify         bool    `json:"notify"`
}

// ErrNoToken reports that no token is stored for the server.
var ErrNoToken = errors.New("settings: no token stored")

const (
	fileName       = "config.json"
	defaultRefresh = 5
	defaultPage    = 100
	refreshLow     = 1
	refreshHigh    = 60
	pageLow        = 10
	pageHigh       = 500
	scaleLow       = 0.8
	scaleHigh      = 2
)

// Default is the configuration of a client that has none yet.
func Default() Config {
	return Config{
		RefreshMinutes: defaultRefresh,
		PageSize:       defaultPage,
		FontScale:      1,
		Notify:         true,
	}
}

// userDataDir is a variable so that tests can point at a temporary
// directory: the real one is the app's user data.
var userDataDir = func() (string, error) { return mygo.App.Path(mygo.PathUserData) }

// secrets is the credential store, a variable for the same reason.
var secrets secretStore = mygo.Secrets

// secretStore is the part of mygo.SecretsModule the settings use.
type secretStore interface {
	Get(key string) ([]byte, error)
	Set(key string, value []byte) error
	Delete(key string) error
}

func filePath() (string, error) {
	dir, err := userDataDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(dir, fileName), nil
}

// Load reads the configuration, or returns the defaults when there is
// none yet.
func Load() (Config, error) {
	path, err := filePath()
	if err != nil {
		return Default(), err
	}
	data, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		return Default(), nil
	}
	if err != nil {
		return Default(), err
	}
	c := Default()
	if err := json.Unmarshal(data, &c); err != nil {
		return Default(), fmt.Errorf("settings: read %s: %w", path, err)
	}
	c.clamp()
	return c, nil
}

// Save writes the configuration, readable only by its user.
func (c Config) Save() error {
	c.clamp()
	path, err := filePath()
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	data, err := json.MarshalIndent(c, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(path, append(data, '\n'), 0o600)
}

// clamp keeps the numbers in the ranges the interface offers, so that a
// hand-edited file cannot break the client.
func (c *Config) clamp() {
	if c.RefreshMinutes < refreshLow || c.RefreshMinutes > refreshHigh {
		c.RefreshMinutes = defaultRefresh
	}
	if c.PageSize < pageLow || c.PageSize > pageHigh {
		c.PageSize = defaultPage
	}
	if c.FontScale < scaleLow || c.FontScale > scaleHigh {
		c.FontScale = 1
	}
}

// NormalizeServer turns what the user typed into the address the client
// requests: a scheme, a host, no trailing slash, no query.
func NormalizeServer(raw string) (string, error) {
	s := strings.TrimSpace(raw)
	if s == "" {
		return "", errors.New("服务器地址不能为空")
	}
	if !strings.Contains(s, "://") {
		s = "https://" + s
	}
	u, err := url.Parse(s)
	if err != nil {
		return "", fmt.Errorf("服务器地址无效：%w", err)
	}
	if u.Scheme != "http" && u.Scheme != "https" {
		return "", errors.New("服务器地址只支持 http 或 https")
	}
	if u.Host == "" {
		return "", errors.New("服务器地址缺少主机名")
	}
	if u.User != nil {
		return "", errors.New("服务器地址不要包含用户名和密码")
	}
	u.RawQuery, u.Fragment = "", ""
	return u.Scheme + "://" + u.Host + strings.TrimSuffix(u.Path, "/"), nil
}

// shortHash names the token of a server: the first bytes of the SHA-256 of
// its normalized address.
func shortHash(serverURL string) string {
	sum := sha256.Sum256([]byte(serverURL))
	return hex.EncodeToString(sum[:8])
}

func tokenKey(serverURL string) string { return "token:" + shortHash(serverURL) }

func tokenFile(serverURL string) (string, error) {
	dir, err := userDataDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(dir, "token-"+shortHash(serverURL)+".txt"), nil
}

// Token returns the stored token of the server, or ErrNoToken.
func Token(serverURL string) (string, error) {
	server, err := NormalizeServer(serverURL)
	if err != nil {
		return "", err
	}
	token, err := secrets.Get(tokenKey(server))
	if err == nil {
		return string(token), nil
	}
	if !errors.Is(err, mygo.ErrSecretNotFound) && !errors.Is(err, errors.ErrUnsupported) {
		return "", err
	}
	// Without a credential store the token lives in a file of its own.
	path, ferr := tokenFile(server)
	if ferr != nil {
		return "", err
	}
	data, ferr := os.ReadFile(path)
	if ferr != nil {
		return "", ErrNoToken
	}
	return string(data), nil
}

// SetToken stores the token of the server in the credential store, or in
// a file where there is none.
func SetToken(serverURL, token string) error {
	server, err := NormalizeServer(serverURL)
	if err != nil {
		return err
	}
	if strings.TrimSpace(token) == "" {
		return errors.New("API Token 不能为空")
	}
	err = secrets.Set(tokenKey(server), []byte(token))
	if err == nil {
		return nil
	}
	if !errors.Is(err, errors.ErrUnsupported) {
		return err
	}
	path, ferr := tokenFile(server)
	if ferr != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	return os.WriteFile(path, []byte(token), 0o600)
}

// ClearToken forgets the token of the server.
func ClearToken(serverURL string) error {
	server, err := NormalizeServer(serverURL)
	if err != nil {
		return err
	}
	if err := secrets.Delete(tokenKey(server)); err != nil &&
		!errors.Is(err, mygo.ErrSecretNotFound) && !errors.Is(err, errors.ErrUnsupported) {
		return err
	}
	path, ferr := tokenFile(server)
	if ferr != nil {
		return nil
	}
	if err := os.Remove(path); err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
	}
	return nil
}
