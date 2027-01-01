package zim

import "fmt"

// Entry is one directory entry in an archive.
type Entry struct {
	archive *Archive

	Index         uint32
	Namespace     byte
	Path          string
	Title         string
	MIMEType      string
	MIMEIndex     uint16
	Version       uint32
	Cluster       uint32
	Blob          uint32
	RedirectIndex uint32
	Parameter     string
}

// FullPath returns the namespace-qualified path.
func (e Entry) FullPath() string {
	return string([]byte{e.Namespace, '/'}) + e.Path
}

// IsRedirect reports whether the entry redirects to another entry.
func (e Entry) IsRedirect() bool { return e.MIMEIndex == mimeRedirect }

// IsLinkTarget reports whether the entry is a legacy link target marker.
func (e Entry) IsLinkTarget() bool { return e.MIMEIndex == mimeLinkTarget }

// IsDeleted reports whether the entry is a legacy deleted marker.
func (e Entry) IsDeleted() bool { return e.MIMEIndex == mimeDeleted }

// IsItem reports whether the entry contains content.
func (e Entry) IsItem() bool {
	return !e.IsRedirect() && !e.IsLinkTarget() && !e.IsDeleted()
}

// Resolve follows redirects and returns the final item entry.
func (e Entry) Resolve() (Entry, error) {
	if e.archive == nil {
		return Entry{}, ErrClosed
	}
	if err := e.archive.checkOpen(); err != nil {
		return Entry{}, err
	}
	var seen map[uint32]struct{}
	cur := e
	for cur.IsRedirect() {
		if len(seen) >= maxRedirectDepth {
			return Entry{}, ErrRedirectLoop
		}
		if seen == nil {
			seen = make(map[uint32]struct{})
		}
		if _, ok := seen[cur.Index]; ok {
			return Entry{}, ErrRedirectLoop
		}
		seen[cur.Index] = struct{}{}
		next, err := cur.archive.Entry(cur.RedirectIndex)
		if err != nil {
			return Entry{}, err
		}
		cur = next
	}
	if !cur.IsItem() {
		return Entry{}, ErrNotItem
	}
	return cur, nil
}

// Content reads the entry content. Redirects are resolved before reading.
func (e Entry) Content() ([]byte, error) {
	if e.archive == nil {
		return nil, ErrClosed
	}
	target, err := e.Resolve()
	if err != nil {
		return nil, err
	}
	return target.archive.directContent(target)
}

// DirectContent reads item content without following a redirect.
func (e Entry) DirectContent() ([]byte, error) {
	if e.archive == nil {
		return nil, ErrClosed
	}
	if err := e.archive.checkOpen(); err != nil {
		return nil, err
	}
	if !e.IsItem() {
		return nil, ErrNotItem
	}
	return e.archive.directContent(e)
}

func validatePathComponent(kind, value string) error {
	if value == "" {
		return fmt.Errorf("%w: empty %s", ErrInvalidPath, kind)
	}
	for i := 0; i < len(value); i++ {
		if value[i] == 0 {
			return fmt.Errorf("%w: NUL in %s", ErrInvalidPath, kind)
		}
	}
	return nil
}
