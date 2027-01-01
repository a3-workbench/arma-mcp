package main

import (
	"encoding/json"
	"flag"
	"fmt"
	zim "github.com/a3-workbench/arma-mcp/internal/zim"
	"os"
	"path/filepath"
	"time"
)

const (
	serverName      = "arma-wiki"
	serverVersion   = "1.0.0"
	fallbackProto   = "2025-06-18"
	defaultZIMPath  = "community.bistudio.com.text.zim"
	defaultIndexRel = "arma-wiki.index.gz"
)

type server struct {
	zimPath  string
	idxPath  string
	archive  *zim.Archive
	index    *SearchIndex
	metadata map[string]string
	started  time.Time
}

func defaultZIM() string {
	if v := os.Getenv("ARMA_WIKI_ZIM"); v != "" {
		return v
	}
	exe, err := os.Executable()
	if err != nil {
		return ""
	}
	dir := filepath.Dir(exe)
	candidate := filepath.Join(dir, "data", defaultZIMPath)
	if st, err := os.Stat(candidate); err == nil && st.Mode().IsRegular() {
		return candidate
	}
	return filepath.Join(dir, defaultZIMPath)
}

func defaultIndexPath() string {
	if v := os.Getenv("ARMA_WIKI_INDEX"); v != "" {
		return v
	}
	dir, err := os.UserCacheDir()
	if err != nil {
		return ""
	}
	return filepath.Join(dir, "arma-wiki-mcp", defaultIndexRel)
}

func loadMetadata(a *zim.Archive) map[string]string {
	meta := map[string]string{}
	for _, k := range []string{"Title", "Description", "Language", "Creator", "Publisher", "Date", "Name", "Counter"} {
		if v, err := a.MetadataString(k); err == nil {
			meta[k] = v
		}
	}
	return meta
}

func run() error {
	zimPath := flag.String("zim", defaultZIM(), "path to the Arma wiki ZIM archive")
	idxPath := flag.String("index", defaultIndexPath(), "path to the search index cache")
	rebuild := flag.Bool("rebuild-index", false, "rebuild the search index and exit")
	check := flag.Bool("check", false, "verify the archive checksum and print index counts as JSON")
	version := flag.Bool("version", false, "print version and exit")
	flag.Parse()

	if *version {
		fmt.Printf("%s %s\n", serverName, serverVersion)
		return nil
	}
	if *zimPath == "" {
		return fmt.Errorf("set ARMA_WIKI_ZIM or pass -zim")
	}
	if *idxPath == "" {
		return fmt.Errorf("set ARMA_WIKI_INDEX or pass -index")
	}
	if err := checkCachePath(*idxPath, *zimPath); err != nil {
		return err
	}
	fmt.Fprintf(os.Stderr, "arma-wiki: opening %s\n", *zimPath)
	a, err := zim.Open(*zimPath)
	if err != nil {
		return fmt.Errorf("open ZIM: %w", err)
	}
	defer a.Close()

	if *check {
		if err := a.VerifyChecksum(); err != nil {
			return fmt.Errorf("verify ZIM: %w", err)
		}
	}
	if *rebuild {
		idx, err := buildIndex(a, *zimPath)
		if err != nil {
			return err
		}
		if err := saveIndex(idx, *idxPath); err != nil {
			return err
		}
		fmt.Fprintf(os.Stderr, "arma-wiki: wrote %s\n", *idxPath)
		if *check {
			return printCounts(a, idx)
		}
		return nil
	}

	idx, err := loadOrBuildIndex(a, *zimPath, *idxPath)
	if err != nil {
		return fmt.Errorf("load/build index: %w", err)
	}
	if *check {
		return printCounts(a, idx)
	}
	s := &server{
		zimPath:  *zimPath,
		idxPath:  *idxPath,
		archive:  a,
		index:    idx,
		metadata: loadMetadata(a),
		started:  time.Now(),
	}
	fmt.Fprintf(os.Stderr, "arma-wiki: ready (%d pages, %d terms)\n", len(idx.Docs), len(idx.Terms))
	return s.serveIO(os.Stdin, os.Stdout)
}

func printCounts(a *zim.Archive, idx *SearchIndex) error {
	return json.NewEncoder(os.Stdout).Encode(map[string]any{
		"pages":    len(idx.Docs),
		"terms":    len(idx.Terms),
		"entries":  a.EntryCount(),
		"clusters": a.ClusterCount(),
		"zim_size": a.Size(),
	})
}

func main() {
	if err := run(); err != nil {
		fmt.Fprintln(os.Stderr, "arma-wiki:", err)
		os.Exit(1)
	}
}
