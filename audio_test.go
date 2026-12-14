package main

import (
	"reflect"
	"testing"
	"time"

	"miniflux/internal/store"
)

func TestAudioURLs(t *testing.T) {
	e := store.Entry{
		Enclosures: "https://cdn.example.org/one.mp3\n\nhttps://cdn.example.org/two.mp3",
		URL:        "https://example.org/post/1",
		ContentHTML: `<audio src="https://cdn.example.org/one.mp3"></audio>
		              <a href="/three.m4a">audio</a>`,
	}
	want := []string{
		"https://cdn.example.org/one.mp3",
		"https://cdn.example.org/two.mp3",
		"https://example.org/three.m4a",
	}
	if got := audioURLs(e); !reflect.DeepEqual(got, want) {
		t.Errorf("audioURLs() = %v, want %v", got, want)
	}
}

func TestClock(t *testing.T) {
	tests := map[time.Duration]string{
		0:                                     "0:00",
		2*time.Minute + 3*time.Second:         "2:03",
		time.Hour + time.Minute + time.Second: "1:01:01",
	}
	for d, want := range tests {
		if got := clock(d); got != want {
			t.Errorf("clock(%v) = %q, want %q", d, got, want)
		}
	}
}
