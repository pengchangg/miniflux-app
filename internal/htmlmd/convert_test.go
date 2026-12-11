package htmlmd

import (
	"strings"
	"testing"
)

func mustContain(t *testing.T, got string, wants ...string) {
	t.Helper()
	for _, want := range wants {
		if !strings.Contains(got, want) {
			t.Errorf("converted:\n%s\nmissing %q", got, want)
		}
	}
}

func check(text string, want ...string) func(*testing.T) {
	return func(t *testing.T) {
		got, err := Convert(text, "https://example.org/post/1")
		if err != nil {
			t.Fatal(err)
		}
		mustContain(t, got, want...)
	}
}

func TestBlocks(t *testing.T) {
	t.Run("headings and paragraphs", check(
		`<h1>Title</h1><p>One <b>bold</b> and <i>italic</i>.</p><p>Two.</p>`,
		"# Title", "One **bold** and *italic*.", "Two."))

	t.Run("lists", check(
		`<ul><li>Apple</li><li>Pear<ul><li>Green</li></ul></li></ul><ol><li>First</li><li>Second</li></ol>`,
		"- Apple", "- Pear", "1. First", "2. Second"))

	t.Run("quote and rule", check(
		`<blockquote><p>Quoted</p></blockquote><hr>`,
		"> Quoted", "---"))

	t.Run("code", check(
		"<pre><code class=\"language-go\">fmt.Println(\"hi\")</code></pre>",
		"```go", `fmt.Println("hi")`, "```"))

	t.Run("table", check(
		`<table><tr><th>Name</th><th>Size</th></tr><tr><td>a.go</td><td>4</td></tr></table>`,
		"| Name | Size |", "| --- | --- |", "| a.go | 4 |"))
}

func TestLinksAndImages(t *testing.T) {
	t.Run("absolute link", check(
		`<p>See <a href="https://go.dev">Go</a>.</p>`,
		"[Go](https://go.dev)"))

	t.Run("relative link resolves against the entry", check(
		`<p><a href="/docs/x">docs</a></p>`,
		"[docs](https://example.org/docs/x)"))

	t.Run("relative image resolves", check(
		`<p><img src="pic.png" alt="a picture"></p>`,
		"![a picture](https://example.org/post/pic.png)"))

	t.Run("unsafe scheme is dropped", check(
		`<p><a href="javascript:alert(1)">x</a></p>`,
		"x"))

	t.Run("script and style are dropped", check(
		`<p>keep</p><script>alert(1)</script><style>p{}</style>`,
		"keep"))
}

func TestEmptyAndLong(t *testing.T) {
	got, err := Convert("", "")
	if err != nil {
		t.Fatal(err)
	}
	if strings.TrimSpace(got) != "" {
		t.Errorf("empty HTML = %q", got)
	}

	long := "<p>" + strings.Repeat("字", maxInput) + "</p>"
	got, err = Convert(long, "")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(got, "文章过长") {
		t.Error("long HTML was not truncated with a note")
	}
}
