package zim

import (
	"errors"
	"fmt"
	"io"
	"math"
	"os"
	"path/filepath"
	"strings"
)

type multiReaderAt struct {
	files []*os.File
	ends  []uint64
	size  uint64
}

func (m *multiReaderAt) ReadAt(p []byte, off int64) (int, error) {
	if off < 0 {
		return 0, errors.New("negative offset")
	}
	pos := uint64(off)
	if pos >= m.size {
		return 0, io.EOF
	}
	read := 0
	for i, f := range m.files {
		start := uint64(0)
		if i != 0 {
			start = m.ends[i-1]
		}
		end := m.ends[i]
		if pos >= end {
			continue
		}
		partOff := int64FromU64(pos - start)
		n, err := f.ReadAt(p[read:], partOff)
		read += n
		pos += u64FromInt(n)
		if err != nil && err != io.EOF {
			return read, err
		}
		if read == len(p) {
			return read, nil
		}
		if n == 0 {
			break
		}
	}
	if read != 0 {
		return read, io.EOF
	}
	return 0, io.EOF
}

func (m *multiReaderAt) Close() error {
	var first error
	for _, f := range m.files {
		if err := f.Close(); err != nil && first == nil {
			first = err
		}
	}
	return first
}

func splitBase(path string) (string, bool) {
	base := filepath.Base(path)
	if len(base) >= 4 && strings.HasSuffix(base, ".zim") {
		return path, true
	}
	if len(base) >= 6 {
		dot := strings.LastIndex(base, ".zim")
		if dot >= 0 && len(base[dot:]) == 6 {
			suffix := base[dot+4:]
			if suffix[0] >= 'a' && suffix[0] <= 'z' && suffix[1] >= 'a' && suffix[1] <= 'z' {
				return filepath.Join(filepath.Dir(path), base[:dot]+".zim"), true
			}
		}
	}
	return path, false
}

func partSuffix(n int) string {
	first := byte('a' + n/26)  // #nosec G115 -- callers bound n to the aa..zz range.
	second := byte('a' + n%26) // #nosec G115 -- modulo keeps the value in range.
	return string([]byte{first, second})
}

func openZIMFile(path string) (io.ReaderAt, io.Closer, uint64, error) {
	// #nosec G304 -- opening caller-selected archives is the API purpose.
	if f, err := os.Open(path); err == nil {
		st, err := f.Stat()
		if err != nil {
			_ = f.Close()
			return nil, nil, 0, err
		}
		if !strings.HasSuffix(path, ".zimaa") {
			return f, f, u64FromI64(st.Size()), nil
		}
		_ = f.Close()
	}

	base, split := splitBase(path)
	if !split {
		return nil, nil, 0, fmt.Errorf("open %s: %w", path, os.ErrNotExist)
	}
	logical := strings.TrimSuffix(base, ".zim")
	var files []*os.File
	var ends []uint64
	var total uint64
	for i := range 26 * 26 {
		part := logical + ".zim" + partSuffix(i)
		f, err := os.Open(part) // #nosec G304 -- split part names are derived from the caller-selected archive path.
		if err != nil {
			break
		}
		st, err := f.Stat()
		if err != nil {
			_ = f.Close()
			for _, other := range files {
				_ = other.Close()
			}
			return nil, nil, 0, err
		}
		partSize := u64FromI64(st.Size())
		if partSize > math.MaxUint64-total {
			_ = f.Close()
			for _, other := range files {
				_ = other.Close()
			}
			return nil, nil, 0, fmt.Errorf("%w: split archive size overflow", ErrInvalidFormat)
		}
		files = append(files, f)
		total += partSize
		ends = append(ends, total)
	}
	if len(files) == 0 {
		return nil, nil, 0, fmt.Errorf("open %s: no split archive parts", path)
	}
	m := &multiReaderAt{files: files, ends: ends, size: total}
	return m, m, total, nil
}
