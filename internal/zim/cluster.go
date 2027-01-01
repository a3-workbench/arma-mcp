package zim

import (
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"math"
	"sync"

	"github.com/a3-workbench/arma-mcp/internal/zim/internal/codec"
)

type clusterCacheEntry struct {
	key     uint32
	data    []byte
	offsets []uint64
	next    *clusterCacheEntry
	prev    *clusterCacheEntry
}

type clusterCache struct {
	mu      sync.Mutex
	limit   int64
	used    int64
	entries map[uint32]*clusterCacheEntry
	head    *clusterCacheEntry
	tail    *clusterCacheEntry
}

func newClusterCache(limit int64) *clusterCache {
	return &clusterCache{limit: limit, entries: make(map[uint32]*clusterCacheEntry)}
}

func (c *clusterCache) get(key uint32) ([]byte, []uint64, bool) {
	if c == nil || c.limit <= 0 {
		return nil, nil, false
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	e, ok := c.entries[key]
	if !ok {
		return nil, nil, false
	}
	c.moveFront(e)
	return e.data, e.offsets, true
}

func (c *clusterCache) put(key uint32, data []byte, offsets []uint64) {
	if c == nil || c.limit <= 0 || int64(len(data)) > c.limit {
		return
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	if e, ok := c.entries[key]; ok {
		c.used -= int64(len(e.data))
		e.data = data
		e.offsets = offsets
		c.used += int64(len(data))
		c.moveFront(e)
		return
	}
	e := &clusterCacheEntry{key: key, data: data, offsets: offsets}
	c.entries[key] = e
	c.pushFront(e)
	c.used += int64(len(data))
	for c.used > c.limit && c.tail != nil {
		c.remove(c.tail)
	}
}

func (c *clusterCache) pushFront(e *clusterCacheEntry) {
	e.prev = nil
	e.next = c.head
	if c.head != nil {
		c.head.prev = e
	}
	c.head = e
	if c.tail == nil {
		c.tail = e
	}
}

func (c *clusterCache) moveFront(e *clusterCacheEntry) {
	if c.head == e {
		return
	}
	c.unlink(e)
	c.pushFront(e)
}

func (c *clusterCache) unlink(e *clusterCacheEntry) {
	if e.prev != nil {
		e.prev.next = e.next
	} else {
		c.head = e.next
	}
	if e.next != nil {
		e.next.prev = e.prev
	} else {
		c.tail = e.prev
	}
}

func (c *clusterCache) remove(e *clusterCacheEntry) {
	c.unlink(e)
	delete(c.entries, e.key)
	c.used -= int64(len(e.data))
}

func parseClusterOffsets(data []byte, extended bool) ([]uint64, error) {
	return parseClusterOffsetTable(data, extended, true)
}

func parseClusterOffsetTable(data []byte, extended bool, validateEnd bool) ([]uint64, error) {
	width := 4
	if extended {
		width = 8
	}
	if len(data) < width {
		return nil, fmt.Errorf("%w: truncated cluster offset table", ErrInvalidFormat)
	}
	var first uint64
	if extended {
		first = binary.LittleEndian.Uint64(data)
	} else {
		first = uint64(binary.LittleEndian.Uint32(data))
	}
	if first != uint64(width) && first < uint64(2*width) {
		return nil, fmt.Errorf("%w: first blob offset is too small", ErrInvalidFormat)
	}
	if first%uint64(width) != 0 {
		return nil, fmt.Errorf("%w: first blob offset is misaligned", ErrInvalidFormat)
	}
	if first > uint64(len(data)) {
		return nil, fmt.Errorf("%w: first blob offset exceeds cluster data", ErrInvalidFormat)
	}
	count := int(first / uint64(width)) // #nosec G115 -- first is already bounded by len(data).
	offsets := make([]uint64, count)
	for i := range offsets {
		pos := i * width
		if extended {
			offsets[i] = binary.LittleEndian.Uint64(data[pos:])
		} else {
			offsets[i] = uint64(binary.LittleEndian.Uint32(data[pos:]))
		}
		if i != 0 && offsets[i] < offsets[i-1] {
			return nil, fmt.Errorf("%w: cluster offsets are not ordered", ErrInvalidFormat)
		}
		if validateEnd && offsets[i] > uint64(len(data)) {
			return nil, fmt.Errorf("%w: cluster offset exceeds cluster data", ErrInvalidFormat)
		}
	}
	return offsets, nil
}

func clusterInfoAt(r io.ReaderAt, off uint64) (Compression, bool, error) {
	var b [1]byte
	if _, err := r.ReadAt(b[:], int64FromU64(off)); err != nil {
		return CompressionUnknown, false, fmt.Errorf("read cluster info: %w", err)
	}
	compression := Compression(b[0] & 0x0f)
	if compression == CompressionUnknown {
		compression = CompressionNone
	}
	extended := b[0]&clusterExtendedFlag != 0
	switch compression {
	case CompressionNone, CompressionZip, CompressionBzip2, CompressionXZ, CompressionZstd:
		return compression, extended, nil
	default:
		return compression, extended, fmt.Errorf("%w: invalid compression flag %d", ErrInvalidFormat, b[0]&0x0f)
	}
}

func readUncompressedCluster(r io.ReaderAt, off uint64, extended bool, limit uint64) ([]byte, error) {
	width := uint64(4)
	if extended {
		width = 8
	}
	head := make([]byte, width)
	if _, err := r.ReadAt(head, int64FromU64(off)); err != nil {
		return nil, fmt.Errorf("read cluster offset: %w", err)
	}
	var first uint64
	if extended {
		first = binary.LittleEndian.Uint64(head)
	} else {
		first = uint64(binary.LittleEndian.Uint32(head))
	}
	if first > math.MaxInt32 {
		return nil, fmt.Errorf("%w: cluster offset table is too large", ErrInvalidFormat)
	}
	if limit != 0 && first > limit {
		return nil, ErrDecompressedSizeExceeded
	}
	table := make([]byte, first)
	if _, err := r.ReadAt(table, int64FromU64(off)); err != nil {
		return nil, fmt.Errorf("read cluster offset table: %w", err)
	}
	offsets, err := parseClusterOffsetTable(table, extended, false)
	if err != nil {
		return nil, err
	}
	if len(offsets) == 0 {
		return nil, fmt.Errorf("%w: empty cluster offset table", ErrInvalidFormat)
	}
	total := offsets[len(offsets)-1]
	if total > uint64(math.MaxInt32) {
		return nil, fmt.Errorf("%w: cluster is too large", ErrInvalidFormat)
	}
	if limit != 0 && total > limit {
		return nil, ErrDecompressedSizeExceeded
	}
	data := make([]byte, total)
	if _, err := r.ReadAt(data, int64FromU64(off)); err != nil {
		return nil, fmt.Errorf("read cluster: %w", err)
	}
	return data, nil
}

func decompressCluster(r io.ReaderAt, off uint64, size uint64, compression Compression, limit uint64) ([]byte, error) {
	section := io.NewSectionReader(r, int64FromU64(off), int64FromU64(size-off))
	name := ""
	switch compression {
	case CompressionXZ:
		name = "xz"
	case CompressionZstd:
		name = "zstd"
	case CompressionZip:
		name = "zip"
	case CompressionBzip2:
		name = "bzip2"
	default:
		return nil, fmt.Errorf("%w: %d", ErrUnsupportedCompression, compression)
	}
	data, err := codec.DecompressAll(name, section, limit)
	if err != nil {
		if errors.Is(err, codec.ErrSizeExceeded) {
			return nil, fmt.Errorf("%w: %w", ErrDecompressedSizeExceeded, err)
		}
		return nil, fmt.Errorf("%w: %w", ErrCompressedData, err)
	}
	return data, nil
}

func blobFromCluster(data []byte, extended bool, blob uint32) ([]byte, error) {
	offsets, err := parseClusterOffsets(data, extended)
	if err != nil {
		return nil, err
	}
	return blobFromOffsets(data, offsets, blob)
}

func blobFromOffsets(data []byte, offsets []uint64, blob uint32) ([]byte, error) {
	if len(offsets) < 2 {
		return nil, fmt.Errorf("%w: cluster contains no blobs", ErrInvalidFormat)
	}
	if uint64(blob)+1 >= uint64(len(offsets)) {
		return nil, fmt.Errorf("%w: blob index out of range", ErrInvalidFormat)
	}
	start := offsets[blob]
	end := offsets[blob+1]
	if start > end || end > uint64(len(data)) {
		return nil, fmt.Errorf("%w: invalid blob bounds", ErrInvalidFormat)
	}
	out := make([]byte, end-start)
	copy(out, data[start:end])
	return out, nil
}
