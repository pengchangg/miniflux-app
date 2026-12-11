// Package htmlmd turns the HTML of an entry into the Markdown the reader
// shows: headings, paragraphs, lists, quotes, code, links, images and
// tables, with the entry's address resolving relative ones.
package htmlmd

import (
	"net/url"
	"regexp"
	"strings"

	"golang.org/x/net/html"
)

// maxInput is the largest HTML conversion reads; longer entries are cut
// with a note.
const maxInput = 1 << 20

const truncatedNote = "\n\n_（文章过长，已截断。）_"

var blankLines = regexp.MustCompile(`\n{3,}`)

// Convert turns an entry's HTML into Markdown. base is the address of the
// entry, which relative links and images resolve against; it may be empty.
func Convert(src, base string) (string, error) {
	if len(src) > maxInput {
		src = truncateHTML(src[:maxInput])
	}
	var b *url.URL
	if base != "" {
		if u, err := url.Parse(base); err == nil {
			b = u
		}
	}
	doc, err := html.Parse(strings.NewReader(src))
	if err != nil {
		return "", err
	}
	w := &writer{base: b}
	w.children(doc, 0)
	out := strings.TrimSpace(w.b.String())
	out = blankLines.ReplaceAllString(out, "\n\n")
	return out, nil
}

// truncateHTML cuts the source outside a tag, so that the parser still
// reads what is left.
func truncateHTML(s string) string {
	if i := strings.LastIndexByte(s, '<'); i > strings.LastIndexByte(s, '>') {
		s = s[:i]
	}
	return s + truncatedNote
}

type writer struct {
	b    strings.Builder
	base *url.URL
}

func (w *writer) children(n *html.Node, depth int) {
	for c := n.FirstChild; c != nil; c = c.NextSibling {
		w.node(c, depth)
	}
}

func (w *writer) node(n *html.Node, depth int) {
	if n.Type == html.TextNode {
		w.text(n.Data)
		return
	}
	if n.Type != html.ElementNode {
		return
	}
	switch n.Data {
	case "script", "style", "noscript", "iframe", "form", "svg", "object", "embed", "button", "input":
		return
	case "br":
		w.b.WriteString("  \n")
	case "hr":
		w.blank()
		w.b.WriteString("---\n\n")
	case "p", "div", "section", "article", "header", "footer", "main", "aside", "figure", "figcaption", "details", "summary":
		w.blank()
		w.children(n, depth)
		w.blank()
	case "h1", "h2", "h3", "h4", "h5", "h6":
		level := int(n.Data[1] - '0')
		w.blank()
		w.b.WriteString(strings.Repeat("#", level) + " ")
		w.children(n, depth)
		w.b.WriteString("\n\n")
	case "blockquote":
		w.blank()
		inner := &writer{base: w.base}
		inner.children(n, depth)
		quoted := strings.TrimSpace(inner.b.String())
		for _, line := range strings.Split(quoted, "\n") {
			w.b.WriteString("> " + line + "\n")
		}
		w.b.WriteString("\n")
	case "ul", "ol":
		w.blank()
		index := 1
		for c := n.FirstChild; c != nil; c = c.NextSibling {
			if c.Type != html.ElementNode || c.Data != "li" {
				continue
			}
			bullet := "- "
			if n.Data == "ol" {
				bullet = itoa(index) + ". "
				index++
			}
			w.b.WriteString(strings.Repeat("  ", depth) + bullet)
			inner := &writer{base: w.base}
			inner.children(c, depth+1)
			text := strings.TrimSpace(inner.b.String())
			w.b.WriteString(strings.ReplaceAll(text, "\n\n", "\n"))
			w.b.WriteString("\n")
		}
		w.b.WriteString("\n")
	case "pre":
		w.blank()
		code, lang := codeOf(n)
		w.b.WriteString("```" + lang + "\n" + strings.TrimRight(code, "\n") + "\n```\n\n")
	case "table":
		w.table(n)
	case "a":
		w.link(n, depth)
	case "img":
		w.image(n)
	case "strong", "b":
		w.b.WriteString("**")
		w.children(n, depth)
		w.b.WriteString("**")
	case "em", "i":
		w.b.WriteString("*")
		w.children(n, depth)
		w.b.WriteString("*")
	case "del", "s":
		w.b.WriteString("~~")
		w.children(n, depth)
		w.b.WriteString("~~")
	case "code":
		if n.Parent != nil && n.Parent.Data == "pre" {
			w.children(n, depth)
			return
		}
		w.b.WriteString("`" + strings.TrimSpace(textOf(n)) + "`")
	case "video", "audio":
		if src := attr(n, "src"); src != "" {
			w.b.WriteString("[" + n.Data + "](" + w.resolve(src) + ")\n\n")
		}
	default:
		w.children(n, depth)
	}
}

func (w *writer) text(s string) {
	// Collapse the runs of whitespace HTML ignores, but keep the single
	// spaces around inline markup: "a <b>b</b>" stays "a **b**".
	text := strings.Join(strings.Fields(s), " ")
	if text == "" {
		return
	}
	if strings.HasSuffix(s, " ") || strings.HasSuffix(s, "\n") {
		text += " "
	}
	if strings.HasPrefix(s, " ") || strings.HasPrefix(s, "\n") {
		text = " " + text
	}
	if strings.HasPrefix(text, " ") && (w.b.Len() == 0 || strings.HasSuffix(w.b.String(), "\n")) {
		text = strings.TrimPrefix(text, " ")
	}
	w.b.WriteString(text)
}

func (w *writer) link(n *html.Node, depth int) {
	href := w.resolve(attr(n, "href"))
	label := strings.TrimSpace(textOf(n))
	if href == "" || label == "" {
		w.children(n, depth)
		return
	}
	if label == href {
		w.b.WriteString("<" + href + ">")
		return
	}
	w.b.WriteString("[" + label + "](" + href + ")")
}

func (w *writer) image(n *html.Node) {
	src := attr(n, "src")
	if src == "" {
		src = attr(n, "data-src")
	}
	if src == "" {
		return
	}
	alt := strings.TrimSpace(attr(n, "alt"))
	w.b.WriteString("![" + alt + "](" + w.resolve(src) + ")")
}

// table writes the rows of a table as GFM, using the first row as the
// header.
func (w *writer) table(n *html.Node) {
	var rows [][]string
	for _, tr := range elements(n, "tr") {
		var cells []string
		for c := tr.FirstChild; c != nil; c = c.NextSibling {
			if c.Type != html.ElementNode || (c.Data != "td" && c.Data != "th") {
				continue
			}
			cell := strings.Join(strings.Fields(textOf(c)), " ")
			cell = strings.ReplaceAll(cell, "|", `\|`)
			cells = append(cells, cell)
		}
		if len(cells) > 0 {
			rows = append(rows, cells)
		}
	}
	if len(rows) == 0 {
		w.children(n, 0)
		return
	}
	w.blank()
	width := 0
	for _, r := range rows {
		if len(r) > width {
			width = len(r)
		}
	}
	writeRow := func(r []string) {
		w.b.WriteString("|")
		for i := 0; i < width; i++ {
			cell := ""
			if i < len(r) {
				cell = r[i]
			}
			w.b.WriteString(" " + cell + " |")
		}
		w.b.WriteString("\n")
	}
	writeRow(rows[0])
	w.b.WriteString("|")
	for i := 0; i < width; i++ {
		w.b.WriteString(" --- |")
	}
	w.b.WriteString("\n")
	for _, r := range rows[1:] {
		writeRow(r)
	}
	w.b.WriteString("\n")
}

// resolve turns a link or image of the entry into an absolute address.
func (w *writer) resolve(ref string) string {
	ref = strings.TrimSpace(ref)
	if ref == "" || strings.HasPrefix(ref, "data:") {
		return ""
	}
	u, err := url.Parse(ref)
	if err != nil {
		return ""
	}
	if w.base != nil {
		u = w.base.ResolveReference(u)
	}
	if u.Scheme != "http" && u.Scheme != "https" && u.Scheme != "mailto" {
		return ""
	}
	return u.String()
}

func (w *writer) blank() {
	s := w.b.String()
	if !strings.HasSuffix(s, "\n\n") {
		if strings.HasSuffix(s, "\n") {
			w.b.WriteString("\n")
		} else if s != "" {
			w.b.WriteString("\n\n")
		}
	}
}

func attr(n *html.Node, name string) string {
	for _, a := range n.Attr {
		if a.Key == name {
			return a.Val
		}
	}
	return ""
}

func textOf(n *html.Node) string {
	var b strings.Builder
	var walk func(*html.Node)
	walk = func(x *html.Node) {
		if x.Type == html.TextNode {
			b.WriteString(x.Data)
			return
		}
		if x.Type == html.ElementNode && (x.Data == "script" || x.Data == "style") {
			return
		}
		for c := x.FirstChild; c != nil; c = c.NextSibling {
			walk(c)
		}
	}
	walk(n)
	return b.String()
}

func elements(n *html.Node, name string) []*html.Node {
	var out []*html.Node
	var walk func(*html.Node)
	walk = func(x *html.Node) {
		if x.Type == html.ElementNode && x.Data == name {
			out = append(out, x)
		}
		for c := x.FirstChild; c != nil; c = c.NextSibling {
			walk(c)
		}
	}
	walk(n)
	return out
}

// codeOf returns the text of a pre and its language.
func codeOf(pre *html.Node) (code, lang string) {
	var b strings.Builder
	var walk func(*html.Node)
	walk = func(x *html.Node) {
		if x.Type == html.TextNode {
			b.WriteString(x.Data)
			return
		}
		if x.Type == html.ElementNode && x.Data == "code" {
			for _, a := range x.Attr {
				if a.Key == "class" {
					for _, c := range strings.Fields(a.Val) {
						if strings.HasPrefix(c, "language-") {
							lang = strings.TrimPrefix(c, "language-")
						}
					}
				}
			}
		}
		for c := x.FirstChild; c != nil; c = c.NextSibling {
			walk(c)
		}
	}
	walk(pre)
	if lang == "" {
		for _, a := range pre.Attr {
			if a.Key == "class" {
				for _, c := range strings.Fields(a.Val) {
					if strings.HasPrefix(c, "language-") {
						lang = strings.TrimPrefix(c, "language-")
					}
				}
			}
		}
	}
	return b.String(), lang
}

func itoa(n int) string {
	if n == 0 {
		return "0"
	}
	var digits []byte
	for n > 0 {
		digits = append([]byte{byte('0' + n%10)}, digits...)
		n /= 10
	}
	return string(digits)
}
