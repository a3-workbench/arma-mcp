package main

import (
	"fmt"
	zim "github.com/a3-workbench/arma-mcp/internal/zim"
	"os"
	"sort"
	"strings"
	"time"
	"unicode"
)

const indexVersion = 1

type Doc struct {
	Title  string
	Path   string
	Length uint32
}

type Posting struct {
	Doc uint32
	TF  uint32
}

type SearchIndex struct {
	Version   int
	ZIMSize   int64
	ZIMMTime  int64
	ZIMDate   string
	Docs      []Doc
	Terms     map[string][]Posting
	AvgLength float64

	sortedTerms []string
}

type SearchResult struct {
	Title   string  `json:"title"`
	Path    string  `json:"path"`
	URL     string  `json:"url"`
	Score   float64 `json:"score"`
	Snippet string  `json:"snippet"`
}

func tokenize(s string) []string {
	out := make([]string, 0, len(s)/6)
	var tok strings.Builder
	flush := func() {
		if tok.Len() == 0 {
			return
		}
		t := strings.ToLower(tok.String())
		tok.Reset()
		if len(t) > 0 {
			out = append(out, t)
		}
	}
	for _, r := range s {
		if unicode.IsLetter(r) || unicode.IsDigit(r) || r == '_' {
			tok.WriteRune(r)
		} else {
			flush()
		}
	}
	flush()
	return out
}

func buildIndex(a *zim.Archive, zimPath string) (*SearchIndex, error) {
	st, err := os.Stat(zimPath)
	if err != nil {
		return nil, err
	}
	start := time.Now()
	idx := &SearchIndex{
		Version:  indexVersion,
		ZIMSize:  st.Size(),
		ZIMMTime: st.ModTime().Unix(),
		Terms:    make(map[string][]Posting, 200000),
	}
	if d, err := a.MetadataString("Date"); err == nil {
		idx.ZIMDate = d
	}
	var totalLen uint64
	failed := 0
	for e, err := range a.EntriesByNamespace(zim.NamespaceContent) {
		if err != nil {
			return nil, err
		}
		if e.IsRedirect() || e.IsDeleted() || e.IsLinkTarget() {
			continue
		}
		if e.MIMEType != "text/html" || e.Title == "" {
			continue
		}
		content, err := e.Content()
		if err != nil {
			failed++
			continue
		}
		text, ok := ExtractPlainText(string(content))
		if !ok {
			failed++
			continue
		}
		tokens := tokenize(text)
		tf := make(map[string]uint32, len(tokens)/4)
		for _, t := range tokens {
			tf[t]++
		}
		id := uint32(len(idx.Docs))
		idx.Docs = append(idx.Docs, Doc{Title: e.Title, Path: e.Path, Length: uint32(len(tokens))})
		totalLen += uint64(len(tokens))
		for term, n := range tf {
			idx.Terms[term] = append(idx.Terms[term], Posting{Doc: id, TF: n})
		}
	}
	if len(idx.Docs) == 0 {
		return nil, fmt.Errorf("no indexable HTML pages found in %s", zimPath)
	}
	idx.AvgLength = float64(totalLen) / float64(len(idx.Docs))
	idx.finish()
	fmt.Fprintf(os.Stderr, "arma-wiki: indexed %d pages, %d terms (skipped %d) in %s\n",
		len(idx.Docs), len(idx.Terms), failed, time.Since(start).Round(time.Millisecond))
	return idx, nil
}

func (idx *SearchIndex) finish() {
	idx.sortedTerms = make([]string, 0, len(idx.Terms))
	for t := range idx.Terms {
		idx.sortedTerms = append(idx.sortedTerms, t)
	}
	sort.Strings(idx.sortedTerms)
}
