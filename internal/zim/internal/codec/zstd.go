package codec

/*
#cgo pkg-config: libzstd
#include <stdint.h>
#include <zstd.h>

static uint64_t zim_zstd_compress_bound(uint64_t src_size) {
	return (uint64_t)ZSTD_compressBound((size_t)src_size);
}

static uint64_t zim_zstd_compress(void* dst, uint64_t dst_size, const void* src, uint64_t src_size, int32_t level) {
	return (uint64_t)ZSTD_compress(dst, (size_t)dst_size, src, (size_t)src_size, (int)level);
}

static int zim_zstd_is_error(uint64_t code) {
	return ZSTD_isError((size_t)code);
}

static const char* zim_zstd_error_name(uint64_t code) {
	return ZSTD_getErrorName((size_t)code);
}

static uint64_t zim_zstd_init(ZSTD_DStream* stream) {
	return (uint64_t)ZSTD_initDStream(stream);
}

static uint64_t zim_zstd_decompress(
	ZSTD_DStream* stream,
	const void* src,
	uint64_t src_size,
	uint64_t* consumed,
	void* dst,
	uint64_t dst_size,
	uint64_t* produced
) {
	ZSTD_inBuffer input = {src, (size_t)src_size, 0};
	ZSTD_outBuffer output = {dst, (size_t)dst_size, 0};
	size_t ret = ZSTD_decompressStream(stream, &output, &input);
	*consumed = (uint64_t)input.pos;
	*produced = (uint64_t)output.pos;
	return (uint64_t)ret;
}
*/
import "C"

import (
	"errors"
	"fmt"
	"io"
	"unsafe"
)

func zstdCompress(src []byte, level int) ([]byte, error) {
	level32, err := checkedZstdLevel(level)
	if err != nil {
		return nil, err
	}
	bound := C.zim_zstd_compress_bound(C.uint64_t(u64FromInt(len(src))))
	if uint64(bound) > uint64(^uint(0)>>1) {
		return nil, errors.New("zstd compression bound exceeds memory size")
	}
	dst := make([]byte, intFromU64(uint64(bound)))
	var srcPtr unsafe.Pointer
	if len(src) != 0 {
		srcPtr = unsafe.Pointer(&src[0])
	}
	var dstPtr unsafe.Pointer
	if len(dst) != 0 {
		dstPtr = unsafe.Pointer(&dst[0])
	}
	n := C.zim_zstd_compress(dstPtr, C.uint64_t(u64FromInt(len(dst))), srcPtr, C.uint64_t(u64FromInt(len(src))), C.int32_t(level32))
	if C.zim_zstd_is_error(n) != 0 {
		return nil, fmt.Errorf("zstd compress: %s", C.GoString(C.zim_zstd_error_name(n)))
	}
	return dst[:intFromU64(uint64(n))], nil
}

func zstdDecompress(r io.Reader, limit uint64) ([]byte, error) {
	stream := C.ZSTD_createDStream()
	if stream == nil {
		return nil, errors.New("zstd decompressor allocation failed")
	}
	defer C.ZSTD_freeDStream(stream)
	if ret := C.zim_zstd_init(stream); C.zim_zstd_is_error(ret) != 0 {
		return nil, fmt.Errorf("zstd decompressor init: %s", C.GoString(C.zim_zstd_error_name(ret)))
	}

	inBuf := make([]byte, defaultChunkSize)
	outBuf := make([]byte, defaultChunkSize)
	var out []byte
	pending := 0
	consumedTotal := 0

	for {
		if consumedTotal == pending {
			n, err := r.Read(inBuf)
			if n == 0 {
				if err == io.EOF {
					return nil, fmt.Errorf("zstd stream ended before frame end: %w", err)
				}
				if err != nil {
					return nil, fmt.Errorf("read zstd stream: %w", err)
				}
				return nil, errors.New("read zstd stream: no progress")
			}
			pending = n
			consumedTotal = 0
		}

		var consumed, produced C.uint64_t
		ret := C.zim_zstd_decompress(
			stream,
			unsafe.Pointer(&inBuf[consumedTotal]),
			C.uint64_t(u64FromInt(pending-consumedTotal)),
			&consumed,
			unsafe.Pointer(&outBuf[0]),
			C.uint64_t(u64FromInt(len(outBuf))),
			&produced,
		)
		consumedTotal += intFromU64(uint64(consumed))
		if C.zim_zstd_is_error(ret) != 0 {
			return nil, fmt.Errorf("zstd decompress: %s", C.GoString(C.zim_zstd_error_name(ret)))
		}
		var err error
		out, err = appendChunk(out, outBuf, intFromU64(uint64(produced)), limit)
		if err != nil {
			return nil, err
		}
		if ret == 0 {
			return out, nil
		}
		if consumed == 0 && produced == 0 {
			return nil, errors.New("zstd decoder made no progress")
		}
	}
}
