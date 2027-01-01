package zim

import (
	"bytes"
	"fmt"
	"io"
)

func readMimeList(r io.ReaderAt, pos uint64, limit uint64) ([]string, error) {
	if pos > limit {
		return nil, fmt.Errorf("%w: MIME list outside archive", ErrInvalidFormat)
	}
	readLen := limit - pos
	buf := make([]byte, readLen)
	n, err := r.ReadAt(buf, int64FromU64(pos))
	if err != nil && err != io.EOF {
		return nil, fmt.Errorf("read MIME list: %w", err)
	}
	buf = buf[:n]

	var list []string
	for {
		i := bytes.IndexByte(buf, 0)
		if i < 0 {
			return nil, fmt.Errorf("%w: unterminated MIME list", ErrInvalidFormat)
		}
		if i == 0 {
			return list, nil
		}
		list = append(list, string(buf[:i]))
		buf = buf[i+1:]
		if len(list) > 0xfffd {
			return nil, fmt.Errorf("%w: MIME list is too long", ErrInvalidFormat)
		}
	}
}

func marshalMimeList(types []string) []byte {
	var out []byte
	for _, typ := range types {
		out = append(out, typ...)
		out = append(out, 0)
	}
	return append(out, 0)
}
