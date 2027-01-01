package zim

import "iter"

// Entries iterates entries in namespace and path order.
func (a *Archive) Entries() iter.Seq2[Entry, error] {
	return func(yield func(Entry, error) bool) {
		for i := uint32(0); i < a.EntryCount(); i++ {
			e, err := a.Entry(i)
			if !yield(e, err) || err != nil {
				return
			}
		}
	}
}

// EntriesByNamespace iterates entries in one namespace in path order.
func (a *Archive) EntriesByNamespace(namespace byte) iter.Seq2[Entry, error] {
	return func(yield func(Entry, error) bool) {
		for e, err := range a.Entries() {
			if err == nil && e.Namespace != namespace {
				continue
			}
			if !yield(e, err) || err != nil {
				return
			}
		}
	}
}
