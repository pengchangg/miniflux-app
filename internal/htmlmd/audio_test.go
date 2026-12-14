package htmlmd

import (
	"reflect"
	"testing"
)

func TestAudioSources(t *testing.T) {
	html := `
		<p>Listen:</p>
		<audio src="/ep/one.mp3" controls></audio>
		<audio><source src="https://cdn.example.org/two.m4a" type="audio/mp4"></audio>
		<p><a href="three.ogg">download</a> <a href="https://example.org/page">post</a></p>
		<audio src="data:audio/mp3;base64,AAA"></audio>
		<audio src="/ep/one.mp3"></audio>
		<script>var a = "<audio src=/bad.mp3>";</script>
	`
	want := []string{
		"https://example.org/ep/one.mp3",
		"https://cdn.example.org/two.m4a",
		// Relative to the entry's own address, as a link is.
		"https://example.org/post/three.ogg",
	}
	got := AudioSources(html, "https://example.org/post/1")
	if !reflect.DeepEqual(got, want) {
		t.Errorf("AudioSources() =\n%v\nwant\n%v", got, want)
	}
}
