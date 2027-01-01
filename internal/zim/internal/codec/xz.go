package codec

/*
#cgo pkg-config: liblzma
#include <stdint.h>
#include <stdlib.h>
#include <string.h>
#include <lzma.h>

static lzma_stream* zim_lzma_decoder(uint64_t memlimit) {
	lzma_stream *stream = calloc(1, sizeof(lzma_stream));
	if (stream == NULL) {
		return NULL;
	}
	lzma_stream init = LZMA_STREAM_INIT;
	memcpy(stream, &init, sizeof(init));
	if (lzma_stream_decoder(stream, (uint64_t)memlimit, 0) != LZMA_OK) {
		free(stream);
		return NULL;
	}
	return stream;
}

static lzma_ret zim_lzma_code(
	lzma_stream* stream,
	const void* src,
	uint64_t src_size,
	void* dst,
	uint64_t dst_size,
	uint64_t* consumed,
	uint64_t* produced
) {
	stream->next_in = src;
	stream->avail_in = (size_t)src_size;
	stream->next_out = dst;
	stream->avail_out = (size_t)dst_size;
	lzma_ret ret = lzma_code(stream, LZMA_RUN);
	*consumed = src_size - (uint64_t)stream->avail_in;
	*produced = dst_size - (uint64_t)stream->avail_out;
	stream->next_in = NULL;
	stream->avail_in = 0;
	stream->next_out = NULL;
	stream->avail_out = 0;
	return ret;
}
*/
import "C"

import (
	"errors"
	"fmt"
	"io"
	"unsafe"
)

const xzDecoderMemory = 256 * 1024 * 1024

func xzDecompress(r io.Reader, limit uint64) ([]byte, error) {
	stream := C.zim_lzma_decoder(C.uint64_t(xzDecoderMemory))
	if stream == nil {
		return nil, errors.New("xz decompressor allocation failed")
	}
	defer func() {
		C.lzma_end(stream)
		C.free(unsafe.Pointer(stream))
	}()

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
					return nil, fmt.Errorf("xz stream ended before stream end: %w", err)
				}
				if err != nil {
					return nil, fmt.Errorf("read xz stream: %w", err)
				}
				return nil, errors.New("read xz stream: no progress")
			}
			pending = n
			consumedTotal = 0
		}

		var consumed, produced C.uint64_t
		ret := C.zim_lzma_code(
			stream,
			unsafe.Pointer(&inBuf[consumedTotal]),
			C.uint64_t(u64FromInt(pending-consumedTotal)),
			unsafe.Pointer(&outBuf[0]),
			C.uint64_t(u64FromInt(len(outBuf))),
			&consumed,
			&produced,
		)
		consumedTotal += intFromU64(uint64(consumed))
		var err error
		out, err = appendChunk(out, outBuf, intFromU64(uint64(produced)), limit)
		if err != nil {
			return nil, err
		}

		switch ret {
		case C.LZMA_STREAM_END:
			return out, nil
		case C.LZMA_OK:
			if consumed == 0 && produced == 0 {
				return nil, errors.New("xz decoder made no progress")
			}
		default:
			return nil, fmt.Errorf("xz decompress: status %d", int(ret))
		}
	}
}
