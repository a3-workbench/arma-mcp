package main

import (
	"compress/gzip"
	"encoding/gob"
	"fmt"
	zim "github.com/a3-workbench/arma-mcp/internal/zim"
	"io"
	"os"
	"path/filepath"
)

// Do not use the archive itself or follow a symlink as a writable index.
func checkCachePath(indexPath, zimPath string) error {
	info, err := os.Lstat(indexPath)
	if os.IsNotExist(err) {
		return nil
	}
	if err != nil {
		return err
	}
	if !info.Mode().IsRegular() {
		return fmt.Errorf("expected a regular index file at %s", indexPath)
	}
	if archive, err := os.Stat(zimPath); err == nil && os.SameFile(archive, info) {
		return fmt.Errorf("archive and index must be different files")
	}
	return nil
}

func saveIndex(idx *SearchIndex, indexPath string) error {
	if err := os.MkdirAll(filepath.Dir(indexPath), 0o700); err != nil {
		return err
	}
	f, err := os.CreateTemp(filepath.Dir(indexPath), ".index-*.tmp")
	if err != nil {
		return err
	}
	tmp := f.Name()
	defer os.Remove(tmp)
	gz := gzip.NewWriter(f)
	enc := gob.NewEncoder(gz)
	if err := enc.Encode(idx); err != nil {
		f.Close()
		return err
	}
	if err := gz.Close(); err != nil {
		f.Close()
		return err
	}
	if err := f.Close(); err != nil {
		return err
	}
	return os.Rename(tmp, indexPath)
}

func loadIndex(indexPath, zimPath string) (*SearchIndex, error) {
	f, err := os.Open(indexPath)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	gz, err := gzip.NewReader(f)
	if err != nil {
		return nil, err
	}
	defer gz.Close()
	var idx SearchIndex
	if err := gob.NewDecoder(gz).Decode(&idx); err != nil {
		return nil, err
	}
	st, err := os.Stat(zimPath)
	if err != nil {
		return nil, err
	}
	if idx.Version != indexVersion || idx.ZIMSize != st.Size() || idx.ZIMMTime != st.ModTime().Unix() {
		return nil, fmt.Errorf("stale index")
	}
	if len(idx.Docs) == 0 || idx.Terms == nil {
		return nil, fmt.Errorf("empty index")
	}
	if _, err := io.Copy(io.Discard, io.LimitReader(gz, 1)); err != nil {
		return nil, err
	}
	for _, ps := range idx.Terms {
		for _, p := range ps {
			if int(p.Doc) >= len(idx.Docs) {
				return nil, fmt.Errorf("invalid posting")
			}
		}
	}
	idx.finish()
	return &idx, nil
}

func loadOrBuildIndex(a *zim.Archive, zimPath, indexPath string) (*SearchIndex, error) {
	if idx, err := loadIndex(indexPath, zimPath); err == nil {
		fmt.Fprintf(os.Stderr, "arma-wiki: loaded index %s (%d pages)\n", indexPath, len(idx.Docs))
		return idx, nil
	} else if !os.IsNotExist(err) {
		fmt.Fprintf(os.Stderr, "arma-wiki: rebuilding index (%v)\n", err)
	}
	idx, err := buildIndex(a, zimPath)
	if err != nil {
		return nil, err
	}
	if err := saveIndex(idx, indexPath); err != nil {
		fmt.Fprintf(os.Stderr, "arma-wiki: could not save index to %s: %v\n", indexPath, err)
	} else {
		fmt.Fprintf(os.Stderr, "arma-wiki: saved index to %s\n", indexPath)
	}
	return idx, nil
}
