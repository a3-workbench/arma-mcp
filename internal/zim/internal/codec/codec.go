// Package codec implements the compression codecs used by ZIM clusters.
package codec

import (
	"errors"
	"fmt"
	"io"
)

const defaultChunkSize = 128 * 1024

// ErrSizeExceeded reports output larger than the caller-provided limit.
var ErrSizeExceeded = errors.New("decompressed data exceeds limit")

// DecompressAll decodes one compressed stream with the named codec.
func DecompressAll(name string, r io.Reader, limit uint64) ([]byte, error) {
	switch name {
	case "zstd":
		return zstdDecompress(r, limit)
	case "xz":
		return xzDecompress(r, limit)
	case "zip":
		return decompressZip(r, limit)
	case "bzip2":
		return decompressBzip2(r, limit)
	default:
		return nil, fmt.Errorf("unsupported codec %q", name)
	}
}

// CompressZstd compresses src at level using a single Zstandard frame.
func CompressZstd(src []byte, level int) ([]byte, error) {
	return zstdCompress(src, level)
}

func appendChunk(dst, src []byte, n int, limit uint64) ([]byte, error) {
	if n == 0 {
		return dst, nil
	}
	if limit != 0 && u64FromInt(len(dst))+u64FromInt(n) > limit {
		return nil, fmt.Errorf("%w of %d bytes", ErrSizeExceeded, limit)
	}
	return append(dst, src[:n]...), nil
}

func u64FromInt(v int) uint64 {
	if v < 0 {
		return 0
	}
	return uint64(v) // #nosec G115 -- negative values are clamped above.
}

func intFromU64(v uint64) int {
	if v > uint64(^uint(0)>>1) {
		return 0
	}
	return int(v) // #nosec G115 -- bounded by the check above.
}

func checkedZstdLevel(level int) (int32, error) {
	if level == 0 {
		level = 3
	}
	if level < 1 || level > 22 {
		return 0, fmt.Errorf("%w: zstd level %d", errors.New("invalid compression level"), level)
	}
	return int32(level), nil // #nosec G115 -- range checked above.
}
