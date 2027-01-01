package main

import (
	"fmt"
	"path"
	"strings"
	"unicode"

	"golang.org/x/net/html"
)

// PageLink is an internal wiki link found in an article's body.
type PageLink struct {
	Title string `json:"title"`
	Path  string `json:"path"`
}

type extractor struct {
	sb       strings.Builder
	links    []PageLink
	seen     map[string]bool
	entryDir string
	collect  bool
	inPre    bool
	depth    int
}

func normalizeSpace(s string) string {
	var b strings.Builder
	b.Grow(len(s))
	space := false
	for _, r := range s {
		if unicode.IsSpace(r) {
			if !space {
				b.WriteByte(' ')
				space = true
			}
			continue
		}
		space = false
		b.WriteRune(r)
	}
	return b.String()
}

func (e *extractor) write(s string) {
	if s == "" {
		return
	}
	if e.inPre {
		e.sb.WriteString(s)
		return
	}
	e.sb.WriteString(normalizeSpace(s))
}

func (e *extractor) newline(n int) {
	s := e.sb.String()
	// Count trailing newlines without rescanning the whole buffer.
	count := 0
	for i := len(s) - 1; i >= 0 && i >= len(s)-4; i-- {
		if s[i] == '\n' {
			count++
		} else if s[i] != ' ' && s[i] != '\t' {
			break
		}
	}
	if count < n {
		e.sb.WriteString(strings.Repeat("\n", n-count))
	}
}

func classOf(n *html.Node) string {
	for _, a := range n.Attr {
		if a.Key == "class" {
			return a.Val
		}
	}
	return ""
}

func hasClass(n *html.Node, cls string) bool {
	for _, f := range strings.Fields(classOf(n)) {
		if f == cls {
			return true
		}
	}
	return false
}

func idOf(n *html.Node) string {
	for _, a := range n.Attr {
		if a.Key == "id" {
			return a.Val
		}
	}
	return ""
}

func attrVal(n *html.Node, key string) string {
	for _, a := range n.Attr {
		if a.Key == key {
			return a.Val
		}
	}
	return ""
}

func findByID(n *html.Node, id string) *html.Node {
	if n.Type == html.ElementNode && idOf(n) == id {
		return n
	}
	for c := n.FirstChild; c != nil; c = c.NextSibling {
		if r := findByID(c, id); r != nil {
			return r
		}
	}
	return nil
}

func findByClass(n *html.Node, cls string) *html.Node {
	if n.Type == html.ElementNode && hasClass(n, cls) {
		return n
	}
	for c := n.FirstChild; c != nil; c = c.NextSibling {
		if r := findByClass(c, cls); r != nil {
			return r
		}
	}
	return nil
}

func textOfNode(n *html.Node) string {
	var b strings.Builder
	var walk func(*html.Node)
	walk = func(c *html.Node) {
		if c.Type == html.TextNode {
			b.WriteString(c.Data)
		}
		for ch := c.FirstChild; ch != nil; ch = ch.NextSibling {
			walk(ch)
		}
	}
	walk(n)
	return strings.TrimSpace(normalizeSpace(b.String()))
}

func (e *extractor) walkChildren(n *html.Node) {
	for c := n.FirstChild; c != nil; c = c.NextSibling {
		e.walk(c)
	}
}

func (e *extractor) walk(n *html.Node) {
	if n.Type == html.TextNode {
		e.write(n.Data)
		return
	}
	if n.Type == html.CommentNode {
		return
	}
	if n.Type != html.ElementNode {
		e.walkChildren(n)
		return
	}
	tag := strings.ToLower(n.Data)
	switch tag {
	case "script", "style", "noscript", "svg", "template":
		return
	}
	id := idOf(n)
	if id == "toc" || id == "catlinks" || hasClass(n, "mw-editsection") ||
		hasClass(n, "navbox") || hasClass(n, "reference") || hasClass(n, "mw-empty-elt") ||
		hasClass(n, "printfooter") || hasClass(n, "mw-jump-link") {
		return
	}

	e.renderElement(n, tag)
}

func (e *extractor) renderElement(n *html.Node, tag string) {
	blockBreak := func(before, after int) {
		if e.inPre {
			return
		}
		e.newline(before)
		e.depth++
		e.walkChildren(n)
		e.depth--
		e.newline(after)
	}

	switch tag {
	case "h1", "h2", "h3", "h4", "h5", "h6":
		level := int(tag[1] - '0')
		if e.inPre {
			break
		}
		e.newline(2)
		e.sb.WriteString(strings.Repeat("#", level) + " ")
		e.walkChildren(n)
		e.newline(2)
		return
	case "p":
		blockBreak(2, 2)
		return
	case "div", "section", "article", "blockquote", "center":
		// Avoid excessive blank lines around layout wrappers; only break for
		// blocks that contain text directly or after nested block elements.
		blockBreak(1, 1)
		return
	case "ul", "ol":
		blockBreak(1, 1)
		return
	case "li":
		if !e.inPre {
			e.newline(1)
			indent := strings.Repeat("  ", max(0, e.depth-1))
			e.sb.WriteString(indent + "- ")
		}
		e.depth++
		e.walkChildren(n)
		e.depth--
		e.newline(1)
		return
	case "dl":
		blockBreak(1, 1)
		return
	case "dt":
		blockBreak(1, 1)
		return
	case "dd":
		e.newline(1)
		e.sb.WriteString("  ")
		e.depth++
		e.walkChildren(n)
		e.depth--
		e.newline(1)
		return
	default:
		e.renderInline(n, tag)
		return
	}
	e.walkChildren(n)
}

func (e *extractor) renderInline(n *html.Node, tag string) {
	switch tag {
	case "pre":
		if e.inPre {
			break
		}
		e.newline(2)
		e.sb.WriteString("```\n")
		e.inPre = true
		e.walkChildren(n)
		e.inPre = false
		e.newline(1)
		e.sb.WriteString("```")
		e.newline(2)
		return
	case "br":
		e.sb.WriteByte('\n')
		return
	case "hr":
		if !e.inPre {
			e.newline(2)
			e.sb.WriteString("---")
			e.newline(2)
		}
		return
	case "tr":
		if !e.inPre {
			e.newline(1)
		}
		e.depth++
		e.walkChildren(n)
		e.depth--
		e.newline(1)
		return
	case "td", "th":
		if !e.inPre {
			if e.sb.Len() > 0 {
				e.sb.WriteString(" | ")
			}
		}
		e.depth++
		e.walkChildren(n)
		e.depth--
		return
	case "a":
		href := attrVal(n, "href")
		e.addLink(n, href)
	}

	e.walkChildren(n)
}

func collapseOutput(s string) string {
	s = strings.ReplaceAll(s, "\r\n", "\n")
	s = strings.ReplaceAll(s, "\r", "\n")
	rawLines := strings.Split(s, "\n")
	lines := make([]string, 0, len(rawLines))
	blankRun := 0
	inCode := false
	for _, line := range rawLines {
		if strings.HasPrefix(strings.TrimSpace(line), "```") {
			inCode = !inCode
		}
		if !inCode {
			// Collapse runs of spaces/tabs but keep leading indentation.
			trimmedLeft := strings.TrimLeft(line, " \t")
			lead := line[:len(line)-len(trimmedLeft)]
			body := strings.TrimRight(normalizeSpace(trimmedLeft), " \t")
			line = lead + body
		} else {
			line = strings.TrimRight(line, " \t")
		}
		if strings.TrimSpace(line) == "" {
			blankRun++
			if blankRun > 2 {
				continue
			}
			lines = append(lines, "")
			continue
		}
		blankRun = 0
		lines = append(lines, line)
	}
	return strings.TrimSpace(strings.Join(lines, "\n"))
}

// ExtractPage parses an article's HTML and returns readable text plus links.
func ExtractPage(body, entryPath string, collectLinks bool) (title, text string, links []PageLink) {
	doc, err := html.Parse(strings.NewReader(body))
	if err != nil {
		return "", "", nil
	}
	if h := findByID(doc, "firstHeading"); h != nil {
		title = textOfNode(h)
	}
	root := findByID(doc, "mw-content-text")
	if root == nil {
		root = doc
	}
	if po := findByClass(root, "mw-parser-output"); po != nil {
		root = po
	}
	ex := &extractor{
		entryDir: path.Dir(entryPath),
		seen:     map[string]bool{},
		collect:  collectLinks,
	}
	ex.walk(root)
	text = collapseOutput(ex.sb.String())
	if ex.entryDir == "." && entryPath == "index.html" {
		// remains root
	}
	return title, text, ex.links
}

// ExtractPlainText extracts only article text, used for indexing and snippets.
func ExtractPlainText(body string) (string, bool) {
	doc, err := html.Parse(strings.NewReader(body))
	if err != nil {
		return "", false
	}
	root := findByID(doc, "mw-content-text")
	if root == nil {
		return "", false
	}
	if po := findByClass(root, "mw-parser-output"); po != nil {
		root = po
	}
	ex := &extractor{seen: map[string]bool{}}
	ex.walk(root)
	return collapseOutput(ex.sb.String()), true
}

func formatPage(path string, linkCount int) string {
	if path == "" {
		return fmt.Sprintf("%d links", linkCount)
	}
	return path
}
