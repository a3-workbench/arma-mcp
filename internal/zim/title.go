package zim

import (
	"encoding/binary"
	"errors"
	"fmt"
	"strings"
)

func (a *Archive) loadTitleIndexes() {
	a.titleMu.Lock()
	defer a.titleMu.Unlock()
	if a.titleLoaded {
		return
	}
	a.titleLoaded = true

	listing, err := a.EntryByNamespacePath(NamespaceIndex, "listing/titleOrdered/v1")
	if err == nil {
		data, err := listing.DirectContent()
		if err != nil {
			a.titleErr = err
			return
		}
		if len(data)%4 != 0 {
			a.titleErr = fmt.Errorf("%w: title listing length is not aligned", ErrInvalidFormat)
			return
		}
		indexes := make([]uint32, len(data)/4)
		for i := range indexes {
			indexes[i] = binary.LittleEndian.Uint32(data[i*4:])
			if indexes[i] >= a.header.EntryCount {
				a.titleErr = fmt.Errorf("%w: title listing entry out of range", ErrInvalidFormat)
				return
			}
		}
		a.titleIndexes = indexes
		return
	}
	if !errors.Is(err, ErrEntryNotFound) {
		a.titleErr = err
		return
	}

	if !a.header.hasTitleListingV0() {
		return
	}
	count := a.header.EntryCount
	buf := make([]byte, uint64(count)*4)
	if err := a.readExactAt(buf, a.header.TitleIdxPos); err != nil {
		a.titleErr = fmt.Errorf("read title index: %w", err)
		return
	}
	indexes := make([]uint32, count)
	for i := range indexes {
		indexes[i] = binary.LittleEndian.Uint32(buf[i*4:])
		if indexes[i] >= count {
			a.titleErr = fmt.Errorf("%w: title index entry out of range", ErrInvalidFormat)
			return
		}
	}
	a.titleIndexes = indexes
}

func (a *Archive) titles() ([]uint32, error) {
	a.loadTitleIndexes()
	a.titleMu.Lock()
	defer a.titleMu.Unlock()
	return a.titleIndexes, a.titleErr
}

func compareTitleKey(aNamespace byte, aTitle string, bNamespace byte, bTitle string) int {
	if aNamespace != bNamespace {
		if aNamespace < bNamespace {
			return -1
		}
		return 1
	}
	return strings.Compare(aTitle, bTitle)
}

func (a *Archive) titleNamespace() byte {
	if a.NewNamespaceScheme() {
		return NamespaceContent
	}
	return 'A'
}

func (a *Archive) titleLowerBound(indexes []uint32, namespace byte, title string) (int, error) {
	lo, hi := 0, len(indexes)
	for lo < hi {
		mid := lo + (hi-lo)/2
		e, err := a.Entry(indexes[mid])
		if err != nil {
			return 0, err
		}
		if compareTitleKey(e.Namespace, e.Title, namespace, title) < 0 {
			lo = mid + 1
		} else {
			hi = mid
		}
	}
	return lo, nil
}

// EntryByTitle returns the first content entry with exactly the supplied title.
func (a *Archive) EntryByTitle(title string) (Entry, error) {
	if err := a.checkOpen(); err != nil {
		return Entry{}, err
	}
	indexes, err := a.titles()
	if err != nil {
		return Entry{}, err
	}
	namespace := a.titleNamespace()
	pos, err := a.titleLowerBound(indexes, namespace, title)
	if err != nil {
		return Entry{}, err
	}
	for pos < len(indexes) {
		e, err := a.Entry(indexes[pos])
		if err != nil {
			return Entry{}, err
		}
		if e.Namespace != namespace || e.Title > title {
			break
		}
		if e.Title == title {
			return e, nil
		}
		pos++
	}
	return Entry{}, fmt.Errorf("%w: title %q", ErrEntryNotFound, title)
}

// EntriesByTitlePrefix returns up to limit content entries whose titles start with prefix.
func (a *Archive) EntriesByTitlePrefix(prefix string, limit int) ([]Entry, error) {
	if err := a.checkOpen(); err != nil {
		return nil, err
	}
	if limit < 0 {
		return nil, fmt.Errorf("%w: negative limit", ErrInvalidInput)
	}
	indexes, err := a.titles()
	if err != nil {
		return nil, err
	}
	namespace := a.titleNamespace()
	pos, err := a.titleLowerBound(indexes, namespace, prefix)
	if err != nil {
		return nil, err
	}
	out := make([]Entry, 0, min(limit, len(indexes)-pos))
	for pos < len(indexes) && (limit == 0 || len(out) < limit) {
		e, err := a.Entry(indexes[pos])
		if err != nil {
			return nil, err
		}
		if e.Namespace != namespace || !strings.HasPrefix(e.Title, prefix) {
			break
		}
		out = append(out, e)
		pos++
	}
	return out, nil
}

// HasTitleListing reports whether the archive has a title-sorted listing.
func (a *Archive) HasTitleListing() bool {
	indexes, err := a.titles()
	return err == nil && len(indexes) != 0
}
