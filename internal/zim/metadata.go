package zim

import "errors"

// Metadata reads a metadata entry by name.
func (a *Archive) Metadata(name string) ([]byte, error) {
	e, err := a.EntryByNamespacePath(NamespaceMetadata, name)
	if err != nil {
		return nil, err
	}
	return e.Content()
}

// MetadataString reads a UTF-8 metadata entry as a string.
func (a *Archive) MetadataString(name string) (string, error) {
	data, err := a.Metadata(name)
	if err != nil {
		return "", err
	}
	return string(data), nil
}

// MainPage returns the archive main page. The modern W/mainPage redirect and
// the legacy header field are both supported.
func (a *Archive) MainPage() (Entry, error) {
	e, err := a.EntryByNamespacePath(NamespaceWellKnown, "mainPage")
	if err == nil {
		return e.Resolve()
	}
	if !errors.Is(err, ErrEntryNotFound) {
		return Entry{}, err
	}
	if a.header.MainPage != ^uint32(0) {
		e, err := a.Entry(a.header.MainPage)
		if err != nil {
			return Entry{}, err
		}
		return e.Resolve()
	}
	return Entry{}, ErrEntryNotFound
}
