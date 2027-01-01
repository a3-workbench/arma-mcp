package main

import (
	"encoding/json"
	"errors"
	zim "github.com/a3-workbench/arma-mcp/internal/zim"
	"net/url"
	"path"
	"strings"
)

func (s *server) getPage(id, raw json.RawMessage) *rpcResponse {
	var args struct {
		Title        string `json:"title"`
		Path         string `json:"path"`
		IncludeLinks *bool  `json:"include_links"`
	}
	if err := arguments(raw, &args); err != nil {
		return invalidArguments(id, "invalid arguments: "+err.Error())
	}
	if strings.TrimSpace(args.Title) == "" && strings.TrimSpace(args.Path) == "" {
		return invalidArguments(id, "title or path is required")
	}
	entry, err := s.resolveEntry(args.Title, args.Path)
	if err != nil {
		return toolError(id, err.Error())
	}
	content, err := entry.Content()
	if err != nil {
		return toolError(id, "could not read page: "+err.Error())
	}
	if entry.MIMEType != "text/html" && !strings.HasPrefix(entry.MIMEType, "text/") {
		return toolError(id, "page is not text: "+entry.MIMEType)
	}
	includeLinks := true
	if args.IncludeLinks != nil {
		includeLinks = *args.IncludeLinks
	}
	heading, text, links := ExtractPage(string(content), entry.Path, includeLinks)
	title := entry.Title
	if heading != "" {
		title = heading
	}
	var b strings.Builder
	b.WriteString("# " + title + "\n\n")
	b.WriteString("Wiki URL: " + wikiURL(title) + "\n")
	b.WriteString("Path: " + entry.Path + "\n\n")
	b.WriteString(text)
	if includeLinks && len(links) > 0 {
		// Resolve links against the archive so dead/red links are dropped and
		// titles come from the entry index.
		seen := map[string]bool{strings.ToLower(entry.Path): true}
		kept := make([]PageLink, 0, len(links))
		for _, l := range links {
			key := strings.ToLower(l.Path)
			if seen[key] {
				continue
			}
			e, err := s.archive.EntryByPath(l.Path)
			if err != nil {
				continue
			}
			if t, err := e.Resolve(); err == nil {
				e = t
			}
			if e.MIMEType != "text/html" {
				continue
			}
			seen[key] = true
			kept = append(kept, PageLink{Title: e.Title, Path: e.Path})
			if len(kept) >= 150 {
				break
			}
		}
		if len(kept) > 0 {
			b.WriteString("\n\n## Internal links\n")
			for _, l := range kept {
				b.WriteString("- " + l.Title + " (" + l.Path + ")\n")
			}
		}
	}
	return toolText(id, strings.TrimSpace(b.String()))

}
func (s *server) resolveEntry(title, rawPath string) (zim.Entry, error) {
	if p := strings.TrimSpace(rawPath); p != "" {
		p = strings.TrimPrefix(p, "/")
		p = strings.TrimPrefix(p, "C/")
		if decoded, err := url.PathUnescape(p); err == nil {
			p = decoded
		}
		if i := strings.IndexAny(p, "#?"); i >= 0 {
			p = p[:i]
		}
		candidates := []string{p}
		if !strings.HasSuffix(p, "/") && path.Ext(p) == "" {
			candidates = append(candidates, p+"/index.html")
		} else if strings.HasSuffix(p, "/") {
			candidates = append(candidates, p+"index.html")
		}
		for _, c := range candidates {
			if e, err := s.archive.EntryByPath(c); err == nil {
				if target, err := e.Resolve(); err == nil {
					return target, nil
				}
				return e, nil
			}
		}
	}
	if t := strings.TrimSpace(title); t != "" {
		t = strings.TrimSpace(strings.TrimPrefix(t, "C/"))
		for _, cand := range []string{t, strings.ReplaceAll(t, "_", " ")} {
			if e, err := s.archive.EntryByTitle(cand); err == nil {
				if target, err := e.Resolve(); err == nil {
					return target, nil
				}
				return e, nil
			}
		}
		// Case-insensitive fallback over indexed titles.
		for _, d := range s.index.Docs {
			if strings.EqualFold(d.Title, t) {
				if e, err := s.archive.EntryByPath(d.Path); err == nil {
					if target, err := e.Resolve(); err == nil {
						return target, nil
					}
					return e, nil
				}
			}
		}
		// Prefix suggestions when exact title is missing.
		if e, err := s.archive.EntryByTitle(t); err == nil {
			return e, nil
		}
	}
	return zim.Entry{}, errors.New("page not found: use arma_search or arma_list_titles to find the exact title or path")
}
