package zim

import (
	"encoding/binary"
	"fmt"
	"io"
	"math"
	"os"

	"github.com/a3-workbench/arma-mcp/internal/zim/internal/codec"
)

type writeCluster struct {
	compression Compression
	offsets     []uint64
	data        []byte
	offset      uint64
	index       uint32
	written     bool
}

func newWriteCluster(compression Compression) *writeCluster {
	return &writeCluster{compression: compression, offsets: []uint64{0}}
}

func (c *writeCluster) count() uint32 {
	return uint32(len(c.offsets) - 1) // #nosec G115 -- blob counts are bounded by available memory and checked before writing.
}

func (c *writeCluster) extended() bool {
	return uint64(len(c.data)) > math.MaxUint32
}

func (c *writeCluster) offsetWidth() uint64 {
	if c.extended() {
		return 8
	}
	return 4
}

func (c *writeCluster) size() uint64 {
	return uint64(len(c.offsets))*c.offsetWidth() + uint64(len(c.data))
}

func (c *writeCluster) add(data []byte) {
	c.data = append(c.data, data...)
	c.offsets = append(c.offsets, uint64(len(c.data)))
}

func (c *writeCluster) marshal() ([]byte, error) {
	width := c.offsetWidth()
	delta := uint64(len(c.offsets)) * width
	size := delta + uint64(len(c.data))
	if size > math.MaxInt32 {
		return nil, fmt.Errorf("%w: cluster exceeds maximum supported size", ErrInvalidInput)
	}
	out := make([]byte, size)
	for i, off := range c.offsets {
		pos := uint64(i) * width
		if width == 8 {
			binary.LittleEndian.PutUint64(out[pos:], off+delta)
		} else {
			binary.LittleEndian.PutUint32(out[pos:], uint32(off+delta)) // #nosec G115 -- 32-bit clusters are validated to stay below uint32 range.
		}
	}
	copy(out[delta:], c.data)
	return out, nil
}

func (c *writeCluster) write(file *os.File, index uint32, zstdLevel int) error {
	if c.written {
		return fmt.Errorf("%w: cluster written twice", ErrInvalidInput)
	}
	payload, err := c.marshal()
	if err != nil {
		return err
	}
	compression := CompressionNone
	if c.compression == CompressionZstd {
		payload, err = codec.CompressZstd(payload, zstdLevel)
		if err != nil {
			return err
		}
		compression = CompressionZstd
	}
	pos, err := file.Seek(0, io.SeekEnd)
	if err != nil {
		return fmt.Errorf("seek cluster: %w", err)
	}
	info := byte(compression)
	if c.extended() {
		info |= clusterExtendedFlag
	}
	if _, err := file.Write([]byte{info}); err != nil {
		return fmt.Errorf("write cluster info: %w", err)
	}
	if _, err := file.Write(payload); err != nil {
		return fmt.Errorf("write cluster payload: %w", err)
	}
	c.offset = u64FromI64(pos)
	c.index = index
	c.written = true
	c.data = nil
	c.offsets = nil
	return nil
}
