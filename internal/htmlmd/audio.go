package htmlmd

import (
	"net/url"
	"strings"

	"golang.org/x/net/html"
)

// audioExts are the file endings that stand for audio when the page says
// nothing about the kind.
var audioExts = []string{".mp3", ".m4a", ".m4b", ".aac", ".ogg", ".oga", ".opus", ".wav", ".flac"}

// AudioSources lists the audio files an entry's HTML points at: audio
// elements and their sources, and links whose address ends like audio —
// how podcasts reach readers that do not know the audio element. Relative
// addresses resolve against base, the entry's URL.
func AudioSources(src, base string) []string {
	var ref *url.URL
	if base != "" {
		if u, err := url.Parse(base); err == nil {
			ref = u
		}
	}
	doc, err := html.Parse(strings.NewReader(src))
	if err != nil {
		return nil
	}
	var out []string
	seen := map[string]bool{}
	add := func(refStr string) {
		s := resolveAudio(ref, refStr)
		if s == "" || seen[s] {
			return
		}
		seen[s] = true
		out = append(out, s)
	}
	var walk func(n *html.Node)
	walk = func(n *html.Node) {
		if n.Type == html.ElementNode {
			switch n.Data {
			case "script", "style":
				return
			case "audio", "source":
				add(attr(n, "src"))
			case "a":
				h := attr(n, "href")
				if looksAudio(h) {
					add(h)
				}
			}
		}
		for c := n.FirstChild; c != nil; c = c.NextSibling {
			walk(c)
		}
	}
	walk(doc)
	return out
}

// looksAudio reports whether an address ends like an audio file.
func looksAudio(ref string) bool {
	u, err := url.Parse(strings.TrimSpace(ref))
	if err != nil {
		return false
	}
	p := strings.ToLower(u.Path)
	for _, ext := range audioExts {
		if strings.HasSuffix(p, ext) {
			return true
		}
	}
	return false
}

// resolveAudio is the writer's resolve for audio: only http(s), no data.
func resolveAudio(base *url.URL, ref string) string {
	ref = strings.TrimSpace(ref)
	if ref == "" || strings.HasPrefix(ref, "data:") {
		return ""
	}
	u, err := url.Parse(ref)
	if err != nil {
		return ""
	}
	if base != nil {
		u = base.ResolveReference(u)
	}
	if u.Scheme != "http" && u.Scheme != "https" {
		return ""
	}
	return u.String()
}
