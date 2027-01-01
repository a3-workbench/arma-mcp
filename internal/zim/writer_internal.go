package zim

import (
	"encoding/binary"
	"fmt"
	"math"
	"sort"
	"strings"
)

func (w *Writer) addItemData(e *writerEntry, data []byte, compress bool) error {
	cluster := w.uncompCluster
	if compress {
		cluster = w.compCluster
	}
	if cluster.count() != 0 && cluster.size()+uint64(len(data)) >= w.clusterSize {
		var err error
		cluster, err = w.closeCluster(compress)
		if err != nil {
			return err
		}
	}
	e.cluster = cluster
	e.blob = cluster.count()
	cluster.add(data)
	return nil
}

func (w *Writer) closeCluster(compressed bool) (*writeCluster, error) {
	cluster := w.uncompCluster
	if compressed {
		cluster = w.compCluster
	}
	if cluster.count() != 0 {
		if len(w.clusters) >= math.MaxUint32 {
			return nil, fmt.Errorf("%w: too many clusters", ErrInvalidInput)
		}
		// #nosec G115 -- the conversion is bounded by the check above.
		if err := cluster.write(w.file, uint32(len(w.clusters)), w.zstdLevel); err != nil {
			return nil, err
		}
		w.clusters = append(w.clusters, cluster)
	}
	if compressed {
		w.compCluster = newWriteCluster(w.compression)
		return w.compCluster, nil
	}
	w.uncompCluster = newWriteCluster(CompressionNone)
	return w.uncompCluster, nil
}

func (w *Writer) sortedKeys() []writerKey {
	keys := make([]writerKey, 0, len(w.entries))
	for key := range w.entries {
		keys = append(keys, key)
	}
	sort.Slice(keys, func(i, j int) bool {
		if keys[i].namespace != keys[j].namespace {
			return keys[i].namespace < keys[j].namespace
		}
		return keys[i].path < keys[j].path
	})
	return keys
}

func stripMIMEParameters(mimeType string) string {
	base, _, _ := strings.Cut(mimeType, ";")
	return strings.TrimSpace(base)
}

func (w *Writer) putInternalItem(namespace byte, path, title, mimeType string, data []byte, compress bool) error {
	key := writerKey{namespace: namespace, path: path}
	e, ok := w.entries[key]
	if !ok {
		e = &writerEntry{namespace: namespace, path: path, title: title, mimeType: mimeType}
		if err := w.addEntry(e); err != nil {
			return err
		}
	} else if e.redirect || e.cluster != nil {
		return fmt.Errorf("%w: %c/%s", ErrDuplicateEntry, namespace, path)
	}
	e.mimeType = mimeType
	return w.addItemData(e, data, compress)
}

func (w *Writer) prepareInternalEntries() error {
	var counter strings.Builder
	keys := make([]string, 0, len(w.counter))
	for mimeType := range w.counter {
		keys = append(keys, mimeType)
	}
	sort.Strings(keys)
	for i, mimeType := range keys {
		if i != 0 {
			counter.WriteByte(';')
		}
		fmt.Fprintf(&counter, "%s=%d", mimeType, w.counter[mimeType])
	}
	if err := w.putInternalItem(NamespaceMetadata, "Counter", "", "text/plain", []byte(counter.String()), true); err != nil {
		return err
	}
	listingKey := writerKey{namespace: NamespaceIndex, path: "listing/titleOrdered/v1"}
	if _, exists := w.entries[listingKey]; exists {
		return fmt.Errorf("%w: %c/%s", ErrDuplicateEntry, NamespaceIndex, "listing/titleOrdered/v1")
	}
	if err := w.addEntry(&writerEntry{
		namespace: NamespaceIndex,
		path:      "listing/titleOrdered/v1",
		mimeType:  "application/octet-stream+zimlisting",
	}); err != nil {
		return err
	}
	if w.mainPage != "" {
		key := writerKey{namespace: NamespaceContent, path: w.mainPage}
		if _, ok := w.entries[key]; !ok {
			return fmt.Errorf("%w: main page %q", ErrEntryNotFound, w.mainPage)
		}
		e := &writerEntry{
			namespace:      NamespaceWellKnown,
			path:           "mainPage",
			redirect:       true,
			redirectTarget: key,
		}
		if err := w.addEntry(e); err != nil {
			return err
		}
	}
	return nil
}

func (w *Writer) assignIndexes(keys []writerKey) error {
	if len(keys) > math.MaxUint32 {
		return ErrTooManyEntries
	}
	for i, key := range keys {
		w.entries[key].index = uint32(i)
	}
	return nil
}

func (w *Writer) resolveRedirects() error {
	for _, e := range w.entries {
		if !e.redirect {
			continue
		}
		target, ok := w.entries[e.redirectTarget]
		if !ok {
			return fmt.Errorf("%w: %c/%s targets %c/%s", ErrDanglingRedirect, e.namespace, e.path, e.redirectTarget.namespace, e.redirectTarget.path)
		}
		e.redirectIndex = target.index
	}

	for _, e := range w.entries {
		if !e.redirect {
			continue
		}
		seen := map[writerKey]struct{}{{namespace: e.namespace, path: e.path}: {}}
		cur := e
		for depth := 0; cur.redirect; depth++ {
			if depth >= maxRedirectDepth {
				return fmt.Errorf("%w at %c/%s", ErrRedirectLoop, e.namespace, e.path)
			}
			target := w.entries[cur.redirectTarget]
			key := writerKey{namespace: target.namespace, path: target.path}
			if _, ok := seen[key]; ok {
				return fmt.Errorf("%w at %c/%s", ErrRedirectLoop, e.namespace, e.path)
			}
			seen[key] = struct{}{}
			cur = target
		}
	}
	return nil
}

func (w *Writer) writeTitleListing() error {
	key := writerKey{namespace: NamespaceIndex, path: "listing/titleOrdered/v1"}
	listing := w.entries[key]
	front := make([]*writerEntry, 0)
	for _, e := range w.entries {
		if e.front {
			front = append(front, e)
		}
	}
	sort.Slice(front, func(i, j int) bool {
		ti, tj := front[i].title, front[j].title
		if ti == "" {
			ti = front[i].path
		}
		if tj == "" {
			tj = front[j].path
		}
		if ti != tj {
			return ti < tj
		}
		if front[i].namespace != front[j].namespace {
			return front[i].namespace < front[j].namespace
		}
		return front[i].path < front[j].path
	})
	data := make([]byte, len(front)*4)
	for i, e := range front {
		binary.LittleEndian.PutUint32(data[i*4:], e.index)
	}
	listing.cluster = nil
	return w.addItemData(listing, data, false)
}
