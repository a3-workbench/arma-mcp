package zim

import (
	"encoding/binary"
	"fmt"
	"io"
	"math"
	"sync"
)

// Archive is a read-only ZIM archive. Methods are safe for concurrent use.
type Archive struct {
	r      io.ReaderAt
	closer io.Closer
	size   uint64
	header Header
	mimes  []string

	mu     sync.RWMutex
	closed bool
	cache  *clusterCache

	maxClusterBytes uint64

	direntMu    sync.Mutex
	direntCache map[uint32]dirent
	direntOrder []uint32
	direntNext  int

	titleMu      sync.Mutex
	titleLoaded  bool
	titleIndexes []uint32
	titleErr     error
}

// OpenOption configures Open and NewReader.
type OpenOption func(*Archive)

// WithClusterCacheBytes sets the maximum memory used by the decompressed cluster cache.
func WithClusterCacheBytes(n int64) OpenOption {
	return func(a *Archive) { a.cache = newClusterCache(n) }
}

// WithMaxClusterBytes sets the largest cluster accepted during decompression.
// A zero value disables the limit.
func WithMaxClusterBytes(n uint64) OpenOption {
	return func(a *Archive) { a.maxClusterBytes = n }
}

// Open opens a ZIM file. Split archives are opened from either the logical
// path (name.zim) or the first part (name.zimaa).
func Open(path string, opts ...OpenOption) (*Archive, error) {
	r, closer, size, err := openZIMFile(path)
	if err != nil {
		return nil, err
	}
	a, err := NewReader(r, size, opts...)
	if err != nil {
		_ = closer.Close()
		return nil, err
	}
	a.closer = closer
	return a, nil
}

// NewReader opens an archive from a ReaderAt containing size bytes.
func NewReader(r io.ReaderAt, size uint64, opts ...OpenOption) (*Archive, error) {
	if size > math.MaxInt64 {
		return nil, fmt.Errorf("%w: archive size exceeds reader addressing range", ErrInvalidInput)
	}
	if size < headerSize {
		return nil, fmt.Errorf("%w: archive is smaller than the header", ErrInvalidFormat)
	}
	h, err := parseHeader(r)
	if err != nil {
		return nil, err
	}
	a := &Archive{
		r:               r,
		size:            size,
		header:          h,
		cache:           newClusterCache(defaultCacheBytes),
		direntCache:     make(map[uint32]dirent),
		maxClusterBytes: 256 * 1024 * 1024,
	}
	for _, opt := range opts {
		opt(a)
	}
	if err := a.validateLayout(); err != nil {
		return nil, err
	}
	mimeEnd, err := a.mimeListEnd()
	if err != nil {
		return nil, err
	}
	mimes, err := readMimeList(r, h.MimeListPos, mimeEnd)
	if err != nil {
		return nil, err
	}
	a.mimes = mimes
	return a, nil
}

func (a *Archive) validateLayout() error {
	h := a.header
	inRange := func(pos uint64, width uint64, count uint32) bool {
		return pos <= a.size && uint64(count) <= (a.size-pos)/width
	}
	if !inRange(h.PathPtrPos, 8, h.EntryCount) {
		return fmt.Errorf("%w: path pointer table outside archive", ErrInvalidFormat)
	}
	if !inRange(h.ClusterPtrPos, 8, h.ClusterCount) {
		return fmt.Errorf("%w: cluster pointer table outside archive", ErrInvalidFormat)
	}
	if h.hasTitleListingV0() && !inRange(h.TitleIdxPos, 4, h.EntryCount) {
		return fmt.Errorf("%w: title index outside archive", ErrInvalidFormat)
	}
	if h.HasChecksum() && (h.ChecksumPos > a.size || a.size-h.ChecksumPos != checksumSize) {
		return fmt.Errorf("%w: checksum does not end the archive", ErrInvalidFormat)
	}
	return nil
}

func (a *Archive) mimeListEnd() (uint64, error) {
	end := a.header.PathPtrPos
	if a.header.hasTitleListingV0() {
		end = min(end, a.header.TitleIdxPos)
	}
	end = min(end, a.header.ClusterPtrPos)
	if a.header.EntryCount != 0 {
		firstEntry, err := a.entryOffset(0)
		if err != nil {
			return 0, err
		}
		end = min(end, firstEntry)
	}
	if a.header.ClusterCount != 0 {
		firstCluster, err := a.clusterOffset(0)
		if err != nil {
			return 0, err
		}
		end = min(end, firstCluster)
	}
	if end <= a.header.MimeListPos {
		return 0, fmt.Errorf("%w: MIME list has no bounded extent", ErrInvalidFormat)
	}
	return end, nil
}

// Close releases resources associated with the archive.
func (a *Archive) Close() error {
	a.mu.Lock()
	if a.closed {
		a.mu.Unlock()
		return nil
	}
	a.closed = true
	a.mu.Unlock()
	if a.closer != nil {
		return a.closer.Close()
	}
	return nil
}

func (a *Archive) checkOpen() error {
	a.mu.RLock()
	defer a.mu.RUnlock()
	if a.closed {
		return ErrClosed
	}
	return nil
}

// Header returns a copy of the archive header.
func (a *Archive) Header() Header { return a.header }

// UUID returns the archive identifier.
func (a *Archive) UUID() [16]byte { return a.header.UUID }

// EntryCount returns the number of directory entries.
func (a *Archive) EntryCount() uint32 { return a.header.EntryCount }

// ClusterCount returns the number of clusters.
func (a *Archive) ClusterCount() uint32 { return a.header.ClusterCount }

// Size returns the logical archive size in bytes.
func (a *Archive) Size() uint64 { return a.size }

// NewNamespaceScheme reports whether the archive uses the C/M/W/X namespace scheme.
func (a *Archive) NewNamespaceScheme() bool { return a.header.NewNamespaceScheme() }

// MIMETypes returns the archive MIME type table.
func (a *Archive) MIMETypes() []string {
	out := make([]string, len(a.mimes))
	copy(out, a.mimes)
	return out
}

func (a *Archive) readExactAt(buf []byte, off uint64) error {
	if off > a.size || uint64(len(buf)) > a.size-off {
		return io.ErrUnexpectedEOF
	}
	_, err := a.r.ReadAt(buf, int64FromU64(off))
	return err
}

func (a *Archive) entryOffset(index uint32) (uint64, error) {
	if index >= a.header.EntryCount {
		return 0, fmt.Errorf("%w: entry index out of range", ErrInvalidFormat)
	}
	pos := a.header.PathPtrPos + uint64(index)*8
	var buf [8]byte
	if err := a.readExactAt(buf[:], pos); err != nil {
		return 0, fmt.Errorf("read path pointer: %w", err)
	}
	off := binary.LittleEndian.Uint64(buf[:])
	if off >= a.size {
		return 0, fmt.Errorf("%w: directory entry pointer outside archive", ErrInvalidFormat)
	}
	return off, nil
}

func (a *Archive) direntAt(index uint32) (dirent, error) {
	off, err := a.entryOffset(index)
	if err != nil {
		return dirent{}, err
	}
	a.direntMu.Lock()
	cached, ok := a.direntCache[index]
	a.direntMu.Unlock()
	if ok {
		return cached, nil
	}
	d, err := readDirent(a.r, off, a.size)
	if err != nil {
		return dirent{}, err
	}
	d.index = index
	if len(d.path)+len(d.title)+len(d.parameter) <= 4096 {
		a.direntMu.Lock()
		const capacity = 1024
		if len(a.direntOrder) < capacity {
			a.direntOrder = append(a.direntOrder, index)
		} else {
			delete(a.direntCache, a.direntOrder[a.direntNext])
			a.direntOrder[a.direntNext] = index
			a.direntNext = (a.direntNext + 1) % capacity
		}
		a.direntCache[index] = d
		a.direntMu.Unlock()
	}
	return d, nil
}

func (a *Archive) entryFromDirent(d dirent) (Entry, error) {
	e := Entry{
		archive:       a,
		Index:         d.index,
		Namespace:     d.namespace,
		Path:          d.path,
		Title:         d.title,
		Version:       d.version,
		Cluster:       d.cluster,
		Blob:          d.blob,
		RedirectIndex: d.redirectIndex,
		Parameter:     d.parameter,
		MIMEIndex:     d.mimeIndex,
	}
	if d.isItem() {
		if int(d.mimeIndex) >= len(a.mimes) {
			return Entry{}, fmt.Errorf("%w: MIME type index %d outside table", ErrInvalidFormat, d.mimeIndex)
		}
		e.MIMEType = a.mimes[d.mimeIndex]
	}
	return e, nil
}

// Entry returns the entry at index in path-sorted order.
func (a *Archive) Entry(index uint32) (Entry, error) {
	if err := a.checkOpen(); err != nil {
		return Entry{}, err
	}
	d, err := a.direntAt(index)
	if err != nil {
		return Entry{}, err
	}
	return a.entryFromDirent(d)
}

// EntryByNamespacePath returns the entry exactly matching namespace and path.
func (a *Archive) EntryByNamespacePath(namespace byte, path string) (Entry, error) {
	if err := a.checkOpen(); err != nil {
		return Entry{}, err
	}
	lo, hi := uint32(0), a.header.EntryCount
	for lo < hi {
		mid := lo + (hi-lo)/2
		d, err := a.direntAt(mid)
		if err != nil {
			return Entry{}, err
		}
		cmp := compareDirentKey(d.namespace, d.path, path, namespace)
		if cmp < 0 {
			lo = mid + 1
		} else {
			hi = mid
		}
	}
	if lo >= a.header.EntryCount {
		return Entry{}, fmt.Errorf("%w: %c/%s", ErrEntryNotFound, namespace, path)
	}
	d, err := a.direntAt(lo)
	if err != nil {
		return Entry{}, err
	}
	if d.namespace != namespace || d.path != path {
		return Entry{}, fmt.Errorf("%w: %c/%s", ErrEntryNotFound, namespace, path)
	}
	return a.entryFromDirent(d)
}

// EntryByPath finds an entry by path. A leading namespace prefix such as
// "C/index.html" is honored. In archives using the modern namespace scheme,
// paths without a prefix are looked up in the content namespace.
func (a *Archive) EntryByPath(path string) (Entry, error) {
	if len(path) >= 2 && path[1] == '/' {
		return a.EntryByNamespacePath(path[0], path[2:])
	}
	if !a.NewNamespaceScheme() {
		return Entry{}, fmt.Errorf("%w: legacy archives require a namespace prefix", ErrInvalidPath)
	}
	return a.EntryByNamespacePath(NamespaceContent, path)
}

func (a *Archive) clusterOffset(index uint32) (uint64, error) {
	if index >= a.header.ClusterCount {
		return 0, fmt.Errorf("%w: cluster index out of range", ErrInvalidFormat)
	}
	pos := a.header.ClusterPtrPos + uint64(index)*8
	var buf [8]byte
	if err := a.readExactAt(buf[:], pos); err != nil {
		return 0, fmt.Errorf("read cluster pointer: %w", err)
	}
	off := binary.LittleEndian.Uint64(buf[:])
	if off >= a.size {
		return 0, fmt.Errorf("%w: cluster pointer outside archive", ErrInvalidFormat)
	}
	return off, nil
}

func (a *Archive) clusterData(index uint32) ([]byte, []uint64, error) {
	off, err := a.clusterOffset(index)
	if err != nil {
		return nil, nil, err
	}
	compression, extended, err := clusterInfoAt(a.r, off)
	if err != nil {
		return nil, nil, err
	}
	if data, offsets, ok := a.cache.get(index); ok {
		return data, offsets, nil
	}
	var data []byte
	if compression == CompressionNone {
		data, err = readUncompressedCluster(a.r, off+1, extended, a.maxClusterBytes)
	} else {
		data, err = decompressCluster(a.r, off+1, a.size, compression, a.maxClusterBytes)
	}
	if err != nil {
		return nil, nil, err
	}
	offsets, err := parseClusterOffsets(data, extended)
	if err != nil {
		return nil, nil, err
	}
	a.cache.put(index, data, offsets)
	return data, offsets, nil
}

func (a *Archive) blob(clusterIndex, blobIndex uint32) ([]byte, error) {
	data, offsets, err := a.clusterData(clusterIndex)
	if err != nil {
		return nil, err
	}
	return blobFromOffsets(data, offsets, blobIndex)
}

func (a *Archive) directContent(e Entry) ([]byte, error) {
	if !e.IsItem() {
		return nil, ErrNotItem
	}
	return a.blob(e.Cluster, e.Blob)
}
