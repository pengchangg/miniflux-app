package settings

import (
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"testing"

	"github.com/egoist/mygo"
)

// fakeSecrets is a credential store in memory, or one the system does not
// have.
type fakeSecrets struct {
	m           map[string][]byte
	unsupported bool
}

func (f *fakeSecrets) Get(key string) ([]byte, error) {
	if f.unsupported {
		return nil, errors.ErrUnsupported
	}
	if v, ok := f.m[key]; ok {
		return v, nil
	}
	return nil, mygo.ErrSecretNotFound
}

func (f *fakeSecrets) Set(key string, value []byte) error {
	if f.unsupported {
		return errors.ErrUnsupported
	}
	if f.m == nil {
		f.m = map[string][]byte{}
	}
	f.m[key] = value
	return nil
}

func (f *fakeSecrets) Delete(key string) error {
	if f.unsupported {
		return errors.ErrUnsupported
	}
	delete(f.m, key)
	return nil
}

// setup points the package at a temporary directory and a fake store, and
// restores both when the test ends.
func setup(t *testing.T, store secretStore) string {
	t.Helper()
	dir := t.TempDir()
	oldDir, oldSecrets := userDataDir, secrets
	userDataDir = func() (string, error) { return dir, nil }
	secrets = store
	t.Cleanup(func() { userDataDir, secrets = oldDir, oldSecrets })
	return dir
}

func TestLoadDefaults(t *testing.T) {
	setup(t, &fakeSecrets{})

	c, err := Load()
	if err != nil {
		t.Fatal(err)
	}
	want := Default()
	if c != want {
		t.Errorf("Load() = %+v, want %+v", c, want)
	}
}

func TestSaveLoad(t *testing.T) {
	dir := setup(t, &fakeSecrets{})

	c := Config{
		ServerURL:      "https://news.example.org",
		RefreshMinutes: 15,
		PageSize:       50,
		ShowRead:       true,
		FontScale:      1.25,
		Notify:         false,
	}
	if err := c.Save(); err != nil {
		t.Fatal(err)
	}

	info, err := os.Stat(filepath.Join(dir, fileName))
	if err != nil {
		t.Fatal(err)
	}
	// Windows has no Unix modes: the file is protected by the profile.
	if runtime.GOOS != "windows" {
		if perm := info.Mode().Perm(); perm != 0o600 {
			t.Errorf("config.json mode %o, want 600", perm)
		}
	}

	got, err := Load()
	if err != nil {
		t.Fatal(err)
	}
	if got != c {
		t.Errorf("Load() = %+v, want %+v", got, c)
	}
}

func TestLoadClampsOutOfRange(t *testing.T) {
	dir := setup(t, &fakeSecrets{})
	body := `{"serverURL":"https://x.example","refreshMinutes":999,"pageSize":1,"fontScale":5}`
	if err := os.WriteFile(filepath.Join(dir, fileName), []byte(body), 0o600); err != nil {
		t.Fatal(err)
	}

	c, err := Load()
	if err != nil {
		t.Fatal(err)
	}
	if c.RefreshMinutes != defaultRefresh || c.PageSize != defaultPage || c.FontScale != 1 {
		t.Errorf("clamps = %+v, want defaults", c)
	}
}

func TestNormalizeServer(t *testing.T) {
	tests := []struct {
		in, want string
		wantErr  bool
	}{
		{"https://news.example.org", "https://news.example.org", false},
		{"https://news.example.org/", "https://news.example.org", false},
		{"news.example.org", "https://news.example.org", false},
		{"  http://192.168.1.5:8080/  ", "http://192.168.1.5:8080", false},
		{"https://example.org/miniflux/", "https://example.org/miniflux", false},
		{"https://example.org/?x=1#top", "https://example.org", false},
		{"", "", true},
		{"   ", "", true},
		{"file:///etc/passwd", "", true},
		{"javascript:alert(1)", "", true},
		{"https://", "", true},
		{"https://user:pw@example.org", "", true},
	}
	for _, tt := range tests {
		got, err := NormalizeServer(tt.in)
		if tt.wantErr {
			if err == nil {
				t.Errorf("NormalizeServer(%q) = %q, want error", tt.in, got)
			}
			continue
		}
		if err != nil {
			t.Errorf("NormalizeServer(%q): %v", tt.in, err)
			continue
		}
		if got != tt.want {
			t.Errorf("NormalizeServer(%q) = %q, want %q", tt.in, got, tt.want)
		}
	}
}

func TestTokenRoundTrip(t *testing.T) {
	store := &fakeSecrets{}
	setup(t, store)

	const server = "https://news.example.org/"
	if err := SetToken(server, "secret-token"); err != nil {
		t.Fatal(err)
	}
	if len(store.m) != 1 {
		t.Fatalf("store holds %d secrets, want 1", len(store.m))
	}
	got, err := Token(server)
	if err != nil {
		t.Fatal(err)
	}
	if got != "secret-token" {
		t.Errorf("Token() = %q", got)
	}
	// The key is the normalized address, so either spelling finds it.
	got, err = Token("news.example.org")
	if err != nil || got != "secret-token" {
		t.Errorf("Token(without scheme) = %q, %v", got, err)
	}

	if err := ClearToken(server); err != nil {
		t.Fatal(err)
	}
	if _, err := Token(server); !errors.Is(err, ErrNoToken) {
		t.Errorf("Token() after Clear = %v, want ErrNoToken", err)
	}
}

func TestTokenWithoutCredentialStore(t *testing.T) {
	dir := setup(t, &fakeSecrets{unsupported: true})

	if err := SetToken("https://news.example.org", "file-token"); err != nil {
		t.Fatal(err)
	}
	matches, err := filepath.Glob(filepath.Join(dir, "token-*.txt"))
	if err != nil || len(matches) != 1 {
		t.Fatalf("token file = %v, %v", matches, err)
	}
	info, err := os.Stat(matches[0])
	if err != nil {
		t.Fatal(err)
	}
	if runtime.GOOS != "windows" {
		if perm := info.Mode().Perm(); perm != 0o600 {
			t.Errorf("token file mode %o, want 600", perm)
		}
	}
	got, err := Token("https://news.example.org")
	if err != nil || got != "file-token" {
		t.Errorf("Token() = %q, %v", got, err)
	}

	if err := ClearToken("https://news.example.org"); err != nil {
		t.Fatal(err)
	}
	if _, err := Token("https://news.example.org"); !errors.Is(err, ErrNoToken) {
		t.Errorf("Token() after Clear = %v, want ErrNoToken", err)
	}
}

func TestTokenMissing(t *testing.T) {
	setup(t, &fakeSecrets{})

	if _, err := Token("https://news.example.org"); !errors.Is(err, ErrNoToken) {
		t.Errorf("Token() = %v, want ErrNoToken", err)
	}
	if err := SetToken("https://news.example.org", "  "); err == nil {
		t.Error("SetToken(blank) = nil, want error")
	}
}
