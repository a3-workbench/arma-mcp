package main

import (
	"fmt"
	zim "github.com/a3-workbench/arma-mcp/internal/zim"
	"math"
	"sort"
	"strings"
)

type termMatch struct {
	postings []Posting
	df       int
	idf      float64
}

func (idx *SearchIndex) matchesForToken(token string) []termMatch {
	var matches []termMatch
	if ps, ok := idx.Terms[token]; ok {
		matches = append(matches, termMatch{postings: ps, df: len(ps)})
		return matches
	}
	// No exact term: fall back to prefix matching against sorted terms.
	lo := sort.SearchStrings(idx.sortedTerms, token)
	count := 0
	totals := map[uint32]uint32{}
	for i := lo; i < len(idx.sortedTerms) && strings.HasPrefix(idx.sortedTerms[i], token); i++ {
		term := idx.sortedTerms[i]
		count++
		if count > 32 {
			break
		}
		for _, p := range idx.Terms[term] {
			totals[p.Doc] += p.TF
		}
	}
	if len(totals) > 0 {
		// Prefix matches count one token match per document.
		dedup := make([]Posting, 0, len(totals))
		for doc, tf := range totals {
			dedup = append(dedup, Posting{Doc: doc, TF: tf})
		}
		sort.Slice(dedup, func(i, j int) bool { return dedup[i].Doc < dedup[j].Doc })
		matches = append(matches, termMatch{postings: dedup, df: len(dedup)})
	}
	return matches
}

func (idx *SearchIndex) Search(query string, limit int, zimPath string, a *zim.Archive) []SearchResult {
	tokens := tokenize(query)
	if len(tokens) == 0 || limit <= 0 {
		return nil
	}
	// Deduplicate query tokens while preserving order.
	uniq := tokens[:0]
	seenTok := map[string]bool{}
	for _, t := range tokens {
		if !seenTok[t] {
			seenTok[t] = true
			uniq = append(uniq, t)
		}
	}
	tokens = uniq

	scores, matched, titleBoost := idx.scoreTokens(tokens)
	if len(scores) == 0 {
		return nil
	}
	// Prefer documents matching all query tokens; fall back to partial matches.
	all := make([]uint32, 0, len(scores))
	partial := make([]uint32, 0, len(scores))
	for doc, sc := range scores {
		docTitle := strings.ToLower(idx.Docs[doc].Title)
		for ti, tok := range tokens {
			if docTitle == tok {
				sc += titleBoost[ti] * 10
			} else if strings.Contains(docTitle, tok) {
				sc += titleBoost[ti] * 4
			}
		}
		if strings.EqualFold(idx.Docs[doc].Title, strings.TrimSpace(query)) {
			sc += 50
		}
		scores[doc] = sc
		if matched[doc] >= len(tokens) {
			all = append(all, doc)
		} else {
			partial = append(partial, doc)
		}
	}
	cands := all
	usePartial := false
	if len(cands) == 0 {
		cands = partial
		usePartial = true
	}
	sort.Slice(cands, func(i, j int) bool {
		si, sj := scores[cands[i]], scores[cands[j]]
		if si != sj {
			return si > sj
		}
		return idx.Docs[cands[i]].Title < idx.Docs[cands[j]].Title
	})
	if len(cands) > limit {
		cands = cands[:limit]
	}
	out := make([]SearchResult, 0, len(cands))
	for _, doc := range cands {
		d := idx.Docs[doc]
		sc := scores[doc]
		if usePartial {
			sc *= float64(matched[doc]) / float64(len(tokens))
		}
		res := SearchResult{
			Title: d.Title,
			Path:  d.Path,
			URL:   wikiURL(d.Title),
			Score: math.Round(sc*1000) / 1000,
		}
		res.Snippet = idx.snippetFor(d, tokens, a)
		out = append(out, res)
	}
	return out
}

func (idx *SearchIndex) snippetFor(d Doc, tokens []string, a *zim.Archive) string {
	text := ""
	if a != nil {
		if e, err := a.EntryByPath(d.Path); err == nil {
			if c, err := e.Content(); err == nil {
				if t, ok := ExtractPlainText(string(c)); ok {
					text = t
				}
			}
		}
	}
	if text == "" {
		return ""
	}
	flat := normalizeSpace(strings.ReplaceAll(text, "\n", " "))
	lower := strings.ToLower(flat)
	pos := -1
	for _, tok := range tokens {
		if p := strings.Index(lower, tok); p >= 0 && (pos < 0 || p < pos) {
			pos = p
		}
	}
	const radius = 160
	if pos < 0 {
		if len(flat) > 300 {
			return strings.TrimSpace(flat[:300]) + "…"
		}
		return strings.TrimSpace(flat)
	}
	start := pos - radius
	if start < 0 {
		start = 0
	}
	end := pos + radius
	if end > len(flat) {
		end = len(flat)
	}
	// Do not split UTF-8 runes at boundaries.
	for start > 0 && (flat[start]&0xC0) == 0x80 {
		start--
	}
	for end < len(flat) && (flat[end]&0xC0) == 0x80 {
		end--
	}
	snip := strings.TrimSpace(flat[start:end])
	if start > 0 {
		snip = "…" + snip
	}
	if end < len(flat) {
		snip = snip + "…"
	}
	return snip
}

func wikiURL(title string) string {
	u := strings.ReplaceAll(strings.TrimSpace(title), " ", "_")
	return "https://community.bistudio.com/wiki/" + escapeWikiPath(u)
}

func escapeWikiPath(s string) string {
	const safe = "ABCDEFGHIJKLMNOPQRSTUVWXYZabcdefghijklmnopqrstuvwxyz0123456789-_.~:/!$&'()*+,;=@"
	var b strings.Builder
	for i := 0; i < len(s); i++ {
		c := s[i]
		if strings.IndexByte(safe, c) >= 0 {
			b.WriteByte(c)
		} else {
			fmt.Fprintf(&b, "%%%02X", c)
		}
	}
	return b.String()
}

func (idx *SearchIndex) scoreTokens(tokens []string) (map[uint32]float64, map[uint32]int, []float64) {
	N := float64(len(idx.Docs))
	avg := idx.AvgLength
	if avg <= 0 {
		avg = 1
	}
	scores := map[uint32]float64{}
	matched := map[uint32]int{}
	titleBoost := make([]float64, len(tokens))
	for ti, tok := range tokens {
		matches := idx.matchesForToken(tok)
		if len(matches) == 0 {
			continue
		}
		// Exact term is preferred; if prefix fallback produced many docs, cap idf.
		df := 0
		for _, m := range matches {
			df += m.df
		}
		if df == 0 {
			continue
		}
		idf := math.Log(1 + (N-float64(df)+0.5)/(float64(df)+0.5))
		if idf < 0 {
			idf = 0.01
		}
		titleBoost[ti] = idf
		for _, m := range matches {
			for _, p := range m.postings {
				d := idx.Docs[p.Doc]
				dl := float64(d.Length)
				if dl <= 0 {
					dl = 1
				}
				tf := float64(p.TF)
				const k1, b = 1.2, 0.75
				s := idf * (tf * (k1 + 1)) / (tf + k1*(1-b+b*dl/avg))
				scores[p.Doc] += s
				matched[p.Doc]++
			}
		}
	}
	return scores, matched, titleBoost
}
