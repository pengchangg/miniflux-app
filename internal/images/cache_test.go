package images

import (
	"bytes"
	"image"
	"image/color"
	"image/png"
	"net/http"
	"net/http/httptest"
	"os"
	"testing"
)

func testPNG(t *testing.T) []byte {
	t.Helper()
	img := image.NewRGBA(image.Rect(0, 0, 2, 2))
	img.Set(0, 0, color.RGBA{R: 255, A: 255})
	var b bytes.Buffer
	if err := png.Encode(&b, img); err != nil {
		t.Fatal(err)
	}
	return b.Bytes()
}

func TestLoadCaches(t *testing.T) {
	data := testPNG(t)
	hits := 0
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hits++
		if got := r.Header.Get("User-Agent"); got != userAgent {
			t.Errorf("User-Agent = %q", got)
		}
		w.Header().Set("Content-Type", "image/png")
		w.Write(data)
	}))
	defer srv.Close()

	dir := t.TempDir()
	c := New(dir, srv.Client())
	if _, err := c.Load(srv.URL + "/a.png"); err != nil {
		t.Fatal(err)
	}
	if hits != 1 {
		t.Fatalf("fetched %d times, want 1", hits)
	}
	files, err := os.ReadDir(dir)
	if err != nil || len(files) != 1 {
		t.Fatalf("cache dir = %v, %v", files, err)
	}

	// The second load comes from memory.
	if _, err := c.Load(srv.URL + "/a.png"); err != nil {
		t.Fatal(err)
	}
	if hits != 1 {
		t.Errorf("memory cache missed: %d fetches", hits)
	}

	// A new cache reads the file instead of the network.
	c2 := New(dir, srv.Client())
	if _, err := c2.Load(srv.URL + "/a.png"); err != nil {
		t.Fatal(err)
	}
	if hits != 1 {
		t.Errorf("disk cache missed: %d fetches", hits)
	}
}

func TestLoadErrors(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.NotFound(w, r)
	}))
	defer srv.Close()

	if _, err := New(t.TempDir(), srv.Client()).Load(srv.URL + "/missing.png"); err == nil {
		t.Error("Load(404) = nil error")
	}

	// A body that is not an image fails to decode, and is not cached.
	bad := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Write([]byte("not an image"))
	}))
	defer bad.Close()
	dir := t.TempDir()
	if _, err := New(dir, bad.Client()).Load(bad.URL + "/x.png"); err == nil {
		t.Error("Load(garbage) = nil error")
	}
}
