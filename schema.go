package main

func toolDefinitions() []map[string]any {
	defs := []map[string]any{
		{
			"name":  "arma_search",
			"title": "Search Arma wiki",
			"description": "Full-text search of the Bohemia Interactive Community wiki (Arma 3 scripting commands, SQF, editor, modding). " +
				"Returns ranked pages with title, ZIM path, wiki URL and a text snippet. Use exact command names such as setPos or hints.",
			"inputSchema": map[string]any{
				"type": "object",
				"properties": map[string]any{
					"query": map[string]any{
						"type":        "string",
						"description": "Search query, e.g. 'setPos' or 'nearestObjects radius'.",
					},
					"limit": map[string]any{
						"type":        "integer",
						"minimum":     1,
						"maximum":     20,
						"default":     8,
						"description": "Maximum number of results (1-20, default 8).",
					},
				},
				"required":             []string{"query"},
				"additionalProperties": false,
			},
		},
		{
			"name":  "arma_get_page",
			"title": "Get Arma wiki page",
			"description": "Fetch a wiki page as readable text/markdown by title or path. Returns the article body plus internal wiki links. " +
				"Use the title or path from arma_search or arma_list_titles.",
			"inputSchema": map[string]any{
				"type": "object",
				"properties": map[string]any{
					"title": map[string]any{
						"type":        "string",
						"description": "Exact page title, e.g. 'setPos' or 'SQF Syntax'.",
					},
					"path": map[string]any{
						"type":        "string",
						"description": "ZIM entry path, e.g. 'setPos/index.html' or 'setPos'. Takes precedence over title.",
					},
					"include_links": map[string]any{
						"type":        "boolean",
						"default":     true,
						"description": "Append a list of internal wiki links found in the article (default true).",
					},
				},
				"additionalProperties": false,
			},
		},
		{
			"name":  "arma_list_titles",
			"title": "List Arma wiki titles",
			"description": "List wiki page titles that start with a prefix (case-insensitive). Useful for discovering command names such as 'setP'. " +
				"Returns title, path and wiki URL.",
			"inputSchema": map[string]any{
				"type": "object",
				"properties": map[string]any{
					"prefix": map[string]any{
						"type":        "string",
						"description": "Title prefix to match, e.g. 'setP' or 'Category:'.",
					},
					"limit": map[string]any{
						"type":        "integer",
						"minimum":     1,
						"maximum":     100,
						"default":     25,
						"description": "Maximum number of titles (1-100, default 25).",
					},
				},
				"required":             []string{"prefix"},
				"additionalProperties": false,
			},
		},
		{
			"name":        "arma_info",
			"title":       "Arma wiki archive info",
			"description": "Return metadata and statistics about the offline Arma wiki ZIM archive and its search index.",
			"inputSchema": map[string]any{
				"type":                 "object",
				"properties":           map[string]any{},
				"additionalProperties": false,
			},
		},
	}

	for _, def := range defs {
		def["annotations"] = map[string]any{"title": def["title"], "readOnlyHint": true, "openWorldHint": false}
	}
	return defs
}
