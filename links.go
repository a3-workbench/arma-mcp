package main

import (
	"golang.org/x/net/html"
	"net/url"
	"path"
	"strings"
)

func (e *extractor) addLink(n *html.Node, href string) {
	if !e.collect || href == "" {
		return
	}
	href = strings.TrimSpace(href)
	if href == "" || strings.HasPrefix(href, "#") {
		return
	}
	if strings.HasPrefix(href, "mailto:") || strings.HasPrefix(href, "javascript:") {
		return
	}
	if strings.HasPrefix(href, "http://") || strings.HasPrefix(href, "https://") {
		return
	}
	// Strip fragment and query before resolving against the article path.
	if i := strings.IndexAny(href, "#?"); i >= 0 {
		href = href[:i]
	}
	if href == "" {
		return
	}
	if decoded, err := url.PathUnescape(href); err == nil {
		href = decoded
	}
	var target string
	if strings.HasPrefix(href, "/") {
		target = path.Clean(strings.TrimPrefix(href, "/"))
	} else {
		target = path.Clean(path.Join(e.entryDir, href))
	}
	if target == "." || strings.HasPrefix(target, "..") || target == "index.html" && e.entryDir == "." {
		return
	}
	// Only article paths (directory/index.html) are useful as page targets.
	if strings.HasSuffix(target, "/index.html") {
		target = strings.TrimSuffix(target, "/index.html")
		if target == "" {
			return
		}
	}
	title := textOfNode(n)
	if title == "" {
		title = target
	}
	key := strings.ToLower(target)
	if e.seen[key] {
		return
	}
	e.seen[key] = true
	e.links = append(e.links, PageLink{Title: title, Path: target + "/index.html"})
}
