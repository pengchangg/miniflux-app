// Package images loads the pictures of an article, from a cache on disk
// where it has them.
package images

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"image"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"sync"

	// Decoders of the formats a feed uses.
	_ "image/gif"
	_ "image/jpeg"
	_ "image/png"

	"github.com/egoist/mygo/ui"
)

const (
	// maxBytes is the largest picture the cache keeps.
	maxBytes = 8 << 20
	// userAgent names the app when a site checks who asks for its pictures.
	userAgent = "MinifluxDesktop/0.1.0"
)

// Cache keeps the pictures of articles: decoded in memory, and their bytes
// in dir.
type Cache struct {
	dir    string
	client *http.Client

	mu   sync.Mutex
	seen map[string]*ui.Bitmap
}

// New makes a cache of the pictures stored in dir.
func New(dir string, client *http.Client) *Cache {
	if client == nil {
		client = http.DefaultClient
	}
	return &Cache{dir: dir, client: client, seen: make(map[string]*ui.Bitmap)}
}

// Load returns the picture at rawURL, from memory, from the disk cache, or
// by fetching it.
func (c *Cache) Load(rawURL string) (ui.ImageSource, error) {
	c.mu.Lock()
	if b, ok := c.seen[rawURL]; ok {
		c.mu.Unlock()
		return b, nil
	}
	c.mu.Unlock()

	path := filepath.Join(c.dir, name(rawURL))
	data, err := os.ReadFile(path)
	if err != nil {
		data, err = c.fetch(rawURL)
		if err != nil {
			return nil, err
		}
		if err := os.MkdirAll(c.dir, 0o755); err == nil {
			_ = os.WriteFile(path, data, 0o600)
		}
	}

	img, _, err := image.Decode(bytes.NewReader(data))
	if err != nil {
		return nil, err
	}
	bmp := ui.NewBitmap(img)
	c.mu.Lock()
	c.seen[rawURL] = bmp
	c.mu.Unlock()
	return bmp, nil
}

// fetch downloads the picture, refusing one larger than maxBytes.
func (c *Cache) fetch(rawURL string) ([]byte, error) {
	req, err := http.NewRequest(http.MethodGet, rawURL, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", userAgent)
	resp, err := c.client.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, errors.New("images: " + resp.Status)
	}
	data, err := io.ReadAll(io.LimitReader(resp.Body, maxBytes+1))
	if err != nil {
		return nil, err
	}
	if len(data) > maxBytes {
		return nil, errors.New("images: picture too large")
	}
	return data, nil
}

// name is the file name of the picture at rawURL.
func name(rawURL string) string {
	sum := sha256.Sum256([]byte(rawURL))
	return hex.EncodeToString(sum[:]) + ".img"
}
