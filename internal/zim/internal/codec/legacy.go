package codec

import (
	"compress/bzip2"
	"compress/zlib"
	"errors"
	"fmt"
	"io"
)

func legacyDecompress(name string, r io.Reader, limit uint64) ([]byte, error) {
	var zr io.Reader
	var closer io.Closer
	var err error
	if name == "zip" {
		var z io.ReadCloser
		z, err = zlib.NewReader(r)
		zr = z
		closer = z
	} else {
		zr = bzip2.NewReader(r)
	}
	if err != nil {
		return nil, err
	}
	if closer != nil {
		defer func() { _ = closer.Close() }()
	}
	buf := make([]byte, defaultChunkSize)
	var out []byte
	for {
		n, readErr := zr.Read(buf)
		out, err = appendChunk(out, buf, n, limit)
		if err != nil {
			return nil, err
		}
		if readErr == io.EOF {
			return out, nil
		}
		if readErr != nil {
			return nil, readErr
		}
		if n == 0 {
			return nil, errors.New("legacy decoder made no progress")
		}
	}
}

func decompressZip(r io.Reader, limit uint64) ([]byte, error) {
	out, err := legacyDecompress("zip", r, limit)
	if err != nil {
		return nil, fmt.Errorf("zip decompress: %w", err)
	}
	return out, nil
}

func decompressBzip2(r io.Reader, limit uint64) ([]byte, error) {
	out, err := legacyDecompress("bzip2", r, limit)
	if err != nil {
		return nil, fmt.Errorf("bzip2 decompress: %w", err)
	}
	return out, nil
}
