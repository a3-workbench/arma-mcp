package main

import (
	"bytes"
	"encoding/json"
	"sort"
	"strings"
)

func toolText(id json.RawMessage, text string) *rpcResponse {
	return &rpcResponse{JSONRPC: "2.0", ID: id, Result: map[string]any{
		"content": []map[string]any{{"type": "text", "text": text}},
		"isError": false,
	}}
}

func toolError(id json.RawMessage, text string) *rpcResponse {
	return &rpcResponse{JSONRPC: "2.0", ID: id, Result: map[string]any{
		"content": []map[string]any{{"type": "text", "text": text}},
		"isError": true,
	}}
}

func toolJSON(id json.RawMessage, v any) *rpcResponse {
	b, err := json.MarshalIndent(v, "", "  ")
	if err != nil {
		return toolError(id, err.Error())
	}
	return toolText(id, string(b))
}

func invalidArguments(id json.RawMessage, msg string) *rpcResponse {
	return &rpcResponse{JSONRPC: "2.0", ID: id, Error: &rpcError{Code: -32602, Message: msg}}
}

func arguments(raw json.RawMessage, dest any) error {
	if len(raw) == 0 {
		return nil
	}
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.DisallowUnknownFields()
	return dec.Decode(dest)
}

func (s *server) callTool(req rpcRequest, hasID bool) *rpcResponse {
	if !hasID {
		return nil
	}
	var params struct {
		Name      string          `json:"name"`
		Arguments json.RawMessage `json:"arguments"`
	}
	if err := json.Unmarshal(req.Params, &params); err != nil {
		return invalidArguments(req.ID, "invalid params: "+err.Error())
	}
	switch params.Name {
	case "arma_search":
		return s.search(req.ID, params.Arguments)
	case "arma_list_titles":
		return s.listTitles(req.ID, params.Arguments)
	case "arma_get_page":
		return s.getPage(req.ID, params.Arguments)
	case "arma_info":
		if err := arguments(params.Arguments, &struct{}{}); err != nil {
			return invalidArguments(req.ID, "invalid arguments: "+err.Error())
		}

		meta := map[string]any{
			"zim_path":      s.zimPath,
			"index_path":    s.idxPath,
			"server":        serverName + " " + serverVersion,
			"pages":         len(s.index.Docs),
			"terms":         len(s.index.Terms),
			"avg_doc_len":   int(s.index.AvgLength),
			"entries":       s.archive.EntryCount(),
			"clusters":      s.archive.ClusterCount(),
			"zim_size":      s.archive.Size(),
			"new_namespace": s.archive.NewNamespaceScheme(),
			"metadata":      s.metadata,
		}
		return toolJSON(req.ID, meta)
	default:
		return invalidArguments(req.ID, "unknown tool: "+params.Name)
	}
}

func (s *server) search(id, raw json.RawMessage) *rpcResponse {
	var args struct {
		Query string `json:"query"`
		Limit *int   `json:"limit"`
	}
	if err := arguments(raw, &args); err != nil {
		return invalidArguments(id, "invalid arguments: "+err.Error())
	}
	query := strings.TrimSpace(args.Query)
	if query == "" {
		return invalidArguments(id, "query must not be empty")
	}
	if len(query) > 2000 {
		return toolError(id, "query is too long (limit 2000 characters)")
	}
	limit := 8
	if args.Limit != nil {
		if *args.Limit < 1 || *args.Limit > 20 {
			return invalidArguments(id, "limit must be between 1 and 20")
		}
		limit = *args.Limit
	}
	results := s.index.Search(query, limit, s.zimPath, s.archive)
	if results == nil {
		results = []SearchResult{}
	}
	return toolJSON(id, map[string]any{
		"query":   query,
		"count":   len(results),
		"results": results,
	})

}

func (s *server) listTitles(id, raw json.RawMessage) *rpcResponse {
	var args struct {
		Prefix string `json:"prefix"`
		Limit  *int   `json:"limit"`
	}
	if err := arguments(raw, &args); err != nil {
		return invalidArguments(id, "invalid arguments: "+err.Error())
	}
	prefix := strings.TrimSpace(args.Prefix)
	if prefix == "" {
		return invalidArguments(id, "prefix must not be empty")
	}
	limit := 25
	if args.Limit != nil {
		if *args.Limit < 1 || *args.Limit > 100 {
			return invalidArguments(id, "limit must be between 1 and 100")
		}
		limit = *args.Limit
	}
	lp := strings.ToLower(prefix)
	type titleItem struct {
		Title string `json:"title"`
		Path  string `json:"path"`
		URL   string `json:"url"`
	}
	items := make([]titleItem, 0, limit)
	// Collect matching docs, sorting by lower title for stable output.
	matches := make([]Doc, 0, 64)
	for _, d := range s.index.Docs {
		if strings.HasPrefix(strings.ToLower(d.Title), lp) {
			matches = append(matches, d)
		}
	}
	sort.Slice(matches, func(i, j int) bool {
		li, lj := strings.ToLower(matches[i].Title), strings.ToLower(matches[j].Title)
		if li != lj {
			return li < lj
		}
		return matches[i].Title < matches[j].Title
	})
	total := len(matches)
	if len(matches) > limit {
		matches = matches[:limit]
	}
	for _, d := range matches {
		items = append(items, titleItem{Title: d.Title, Path: d.Path, URL: wikiURL(d.Title)})
	}
	return toolJSON(id, map[string]any{
		"prefix":  prefix,
		"total":   total,
		"count":   len(items),
		"results": items,
	})

}
