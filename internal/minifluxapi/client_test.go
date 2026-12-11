package minifluxapi

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestMe(t *testing.T) {
	var token string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		token = r.Header.Get("X-Auth-Token")
		if r.URL.Path != "/v1/me" {
			http.NotFound(w, r)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		w.Write([]byte(`{"id":1,"username":"ada"}`))
	}))
	defer srv.Close()

	c, err := New(srv.URL, "secret")
	if err != nil {
		t.Fatal(err)
	}
	user, err := c.Me(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if user.ID != 1 || user.Username != "ada" {
		t.Errorf("Me() = %+v", user)
	}
	if token != "secret" {
		t.Errorf("X-Auth-Token = %q, want secret", token)
	}
	if c.Base() != srv.URL {
		t.Errorf("Base() = %q, want %q", c.Base(), srv.URL)
	}
}

func TestMeErrors(t *testing.T) {
	tests := []struct {
		name   string
		status int
		want   error
	}{
		{"unauthorized", http.StatusUnauthorized, ErrUnauthorized},
		{"forbidden", http.StatusForbidden, ErrUnauthorized},
		{"server", http.StatusInternalServerError, ErrServer},
		{"not found", http.StatusNotFound, ErrServer},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				http.Error(w, "nope", tt.status)
			}))
			defer srv.Close()

			c, err := New(srv.URL, "secret")
			if err != nil {
				t.Fatal(err)
			}
			_, err = c.Me(context.Background())
			if !errors.Is(err, tt.want) {
				t.Errorf("Me() = %v, want %v", err, tt.want)
			}
		})
	}
}

func TestMeUnreachable(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {}))
	url := srv.URL
	srv.Close()

	c, err := New(url, "secret")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := c.Me(context.Background()); !errors.Is(err, ErrUnreachable) {
		t.Errorf("Me() = %v, want ErrUnreachable", err)
	}
}

func TestNew(t *testing.T) {
	if _, err := New("", "secret"); err == nil {
		t.Error("New(empty) = nil, want error")
	}
	if _, err := New("https://news.example.org", "  "); err == nil {
		t.Error("New(blank token) = nil, want error")
	}
	c, err := New("news.example.org/", "secret")
	if err != nil {
		t.Fatal(err)
	}
	if c.Base() != "https://news.example.org" {
		t.Errorf("Base() = %q, want the normalized address", c.Base())
	}
}
