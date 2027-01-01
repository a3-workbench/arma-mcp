package main

import (
	"bytes"
	"context"
	"encoding/json"
	"flag"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	zim "github.com/a3-workbench/arma-mcp/internal/zim"
)

const routeArticle = `<h1 id="firstHeading">Route Alpha</h1>
<nav>Hidden navigation</nav>
<div id="mw-content-text"><div class="mw-parser-output">
<p>Check the beacon at dawn.</p>
<a href="../bravo/index.html">North</a>
<a href="../bravo/index.html#section">Again</a>
<a href="../missing/index.html">Missing</a>
<a href="https://example.invalid">External</a>
<a href="//example.invalid/page">External host</a>
<a href="data:text/plain,example">Inline data</a>
<a href="https%3A%2F%2Fexample.invalid">Encoded scheme</a>
<a href="example-custom:page">Custom scheme</a>
<script>hiddenScript</script></div></div>`

func TestArticleExtraction(t *testing.T) {
	title, body, links := ExtractPage(routeArticle, "alpha/index.html", true)
	if title != "Route Alpha" || !strings.Contains(body, "beacon") ||
		strings.Contains(body, "Hidden navigation") || strings.Contains(body, "hiddenScript") {
		t.Fatalf("unexpected article %q: %q", title, body)
	}
	if len(links) != 2 || links[0].Path != "bravo/index.html" || links[1].Path != "missing/index.html" {
		t.Fatalf("links: %+v", links)
	}
	if got := tokenize("  FÓO_Bar-7  Δelta "); !slices.Equal(got, []string{"fóo_bar", "7", "δelta"}) {
		t.Fatalf("tokens: %q", got)
	}
}

func writeArchive(t *testing.T) (archive, cache string) {
	t.Helper()
	dir := t.TempDir()
	archive = filepath.Join(dir, "test fixture.zim")
	w, err := zim.Create(archive, zim.WithCompression(zim.CompressionNone))
	if err != nil {
		t.Fatal(err)
	}
	defer w.Abort()
	check := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	check(w.AddContent("alpha/index.html", "Route Alpha", "text/html", []byte(routeArticle)))
	check(w.AddContent("bravo/index.html", "Route Bravo", "text/html", []byte(`<div id="mw-content-text">Walk north.</div>`)))
	check(w.AddContentRedirect("old/index.html", "Old", "alpha/index.html"))
	check(w.AddContent("image.bin", "Image", "application/octet-stream", []byte{1, 2, 3}))
	check(w.AddMetadata("Title", []byte("Offline test archive"), "text/plain"))
	check(w.Close())
	return archive, filepath.Join(dir, "search.gz")
}

// Use the test executable to exercise the real flag parser, archive startup,
// stdin framing, stdout flushing and EOF shutdown without a second Go build.
func TestStdioProcess(t *testing.T) {
	if len(flag.Args()) == 0 || flag.Arg(0) != "serve-fixture" {
		return
	}
	os.Args = append([]string{os.Args[0]}, flag.Args()[1:]...)
	flag.CommandLine = flag.NewFlagSet("arma-wiki", flag.ExitOnError)
	main()
	os.Exit(0)
}

type wireReply struct {
	JSONRPC string
	ID      json.RawMessage
	Error   *rpcError
	Result  struct {
		ProtocolVersion string
		Tools           []struct{ Name string }
		IsError         bool
		Content         []struct{ Type, Text string }
	}
}

func exchange(t *testing.T, archive, cache, requests string) []wireReply {
	t.Helper()
	ctx, cancel := context.WithTimeout(t.Context(), 15*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, os.Args[0], "-test.run=^TestStdioProcess$", "--", "serve-fixture", "-zim", archive, "-index", cache)
	cmd.Stdin = strings.NewReader(requests)
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	raw, err := cmd.Output()
	if err != nil {
		t.Fatalf("stdio: %v, stderr: %s", err, stderr.String())
	}
	if !bytes.HasSuffix(raw, []byte("\n")) {
		t.Fatalf("unterminated reply: %q", raw)
	}
	var replies []wireReply
	for line := range bytes.SplitSeq(bytes.TrimSuffix(raw, []byte("\n")), []byte("\n")) {
		var response wireReply
		if err := json.Unmarshal(line, &response); err != nil || response.JSONRPC != "2.0" {
			t.Fatalf("invalid JSON-RPC line %q: %v", line, err)
		}
		replies = append(replies, response)
	}
	return replies
}

func (r wireReply) text(t *testing.T) string {
	t.Helper()
	if r.Error != nil || len(r.Result.Content) != 1 || r.Result.Content[0].Type != "text" {
		t.Fatalf("expected text content, got %+v", r)
	}
	return r.Result.Content[0].Text
}

func (r wireReply) decode(t *testing.T, out any) {
	t.Helper()
	if err := json.Unmarshal([]byte(r.text(t)), out); err != nil {
		t.Fatal(err)
	}
}

func TestStdioTools(t *testing.T) {
	archive, cache := writeArchive(t)
	const requests = `{"jsonrpc":"2.0","id":"hello","method":"initialize","params":{"protocolVersion":"2025-06-18","clientInfo":{"name":"test","version":"1"},"capabilities":{}}}
{"jsonrpc":"2.0","method":"notifications/initialized"}
{"jsonrpc":"2.0","id":1,"method":"tools/list"}
{"jsonrpc":"2.0","id":2,"method":"tools/call","params":{"name":"arma_info","arguments":{}}}
{"jsonrpc":"2.0","id":3,"method":"tools/call","params":{"name":"arma_search","arguments":{"query":"beacon"}}}
{"jsonrpc":"2.0","id":4,"method":"tools/call","params":{"name":"arma_list_titles","arguments":{"prefix":"rOutE","limit":1}}}
{"jsonrpc":"2.0","id":5,"method":"tools/call","params":{"name":"arma_get_page","arguments":{"title":"route alpha"}}}
{"jsonrpc":"2.0","id":6,"method":"tools/call","params":{"name":"arma_get_page","arguments":{"path":"/C/old/#section","title":"Route Bravo","include_links":false}}}
`
	replies := exchange(t, archive, cache, requests)
	if len(replies) != 7 {
		t.Fatalf("got %d replies, want 7", len(replies))
	}
	for i, id := range []string{`"hello"`, "1", "2", "3", "4", "5", "6"} {
		r := replies[i]
		if string(r.ID) != id || r.Error != nil || r.Result.IsError {
			t.Fatalf("request %s: %+v", id, r)
		}
	}
	if got := replies[0].Result.ProtocolVersion; got != "2025-06-18" {
		t.Fatalf("protocol %q", got)
	}
	var names []string
	for _, tool := range replies[1].Result.Tools {
		names = append(names, tool.Name)
	}
	slices.Sort(names)
	if !slices.Equal(names, []string{"arma_get_page", "arma_info", "arma_list_titles", "arma_search"}) {
		t.Fatalf("tools: %v", names)
	}
	var info struct {
		Pages, Terms int
		Metadata     map[string]string
	}
	replies[2].decode(t, &info)
	if info.Pages != 2 || info.Terms == 0 || info.Metadata["Title"] != "Offline test archive" {
		t.Fatalf("info: %+v", info)
	}
	var search, list struct {
		Count, Total int
		Results      []SearchResult
	}
	replies[3].decode(t, &search)
	if search.Count != 1 || len(search.Results) != 1 || search.Results[0].Path != "alpha/index.html" || !strings.Contains(search.Results[0].Snippet, "beacon") {
		t.Fatalf("search: %+v", search)
	}
	replies[4].decode(t, &list)
	if list.Count != 1 || list.Total != 2 || len(list.Results) != 1 || list.Results[0].Title != "Route Alpha" {
		t.Fatalf("titles: %+v", list)
	}
	article := replies[5].text(t)
	if strings.Count(article, "bravo/index.html") != 1 || strings.Contains(article, "missing/index.html") {
		t.Fatalf("link filtering: %s", article)
	}
	redirected := replies[6].text(t)
	if !strings.HasPrefix(redirected, "# Route Alpha") || strings.Contains(redirected, "## Internal links") {
		t.Fatalf("redirect: %s", redirected)
	}
	if _, err := loadIndex(cache, archive); err != nil {
		t.Fatalf("new cache: %v", err)
	}
}

func TestStdioRecovery(t *testing.T) {
	archive, cache := writeArchive(t)
	if err := os.WriteFile(cache, []byte("incomplete"), 0600); err != nil {
		t.Fatal(err)
	}
	replies := exchange(t, archive, cache, `{
{"jsonrpc":"2.0","id":1,"method":"unavailable"}
{"jsonrpc":"2.0","id":2,"method":"tools/call","params":{"name":"arma_search","arguments":{"query":"x","limit":21}}}
{"jsonrpc":"2.0","id":3,"method":"tools/call","params":{"name":"arma_list_titles","arguments":{"prefix":" "}}}
{"jsonrpc":"2.0","id":4,"method":"tools/call","params":{"name":"arma_get_page","arguments":{"title":"absent"}}}
{"jsonrpc":"2.0","id":5,"method":"tools/call","params":{"name":"arma_get_page","arguments":{"path":"image.bin"}}}
{"jsonrpc":"2.0","id":6,"method":"ping"}
`)
	if len(replies) != 7 {
		t.Fatalf("got %d replies, want 7", len(replies))
	}
	for i, code := range []int{-32700, -32601, -32602, -32602} {
		if err := replies[i].Error; err == nil || err.Code != code {
			t.Fatalf("reply %d: want %d, got %+v", i, code, err)
		}
	}
	for _, r := range replies[4:6] {
		if !r.Result.IsError || r.text(t) == "" {
			t.Fatalf("want tool error: %+v", r)
		}
	}
	if string(replies[6].ID) != "6" || replies[6].Error != nil {
		t.Fatalf("ping: %+v", replies[6])
	}
	if _, err := loadIndex(cache, archive); err != nil {
		t.Fatalf("repaired cache: %v", err)
	}
}
