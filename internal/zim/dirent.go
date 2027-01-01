package zim

import (
	"bytes"
	"encoding/binary"
	"fmt"
	"io"
)

type dirent struct {
	index         uint32
	mimeIndex     uint16
	namespace     byte
	version       uint32
	cluster       uint32
	blob          uint32
	redirectIndex uint32
	path          string
	title         string
	parameter     string
}

func (d dirent) isRedirect() bool { return d.mimeIndex == mimeRedirect }
func (d dirent) isItem() bool {
	return d.mimeIndex != mimeRedirect && d.mimeIndex != mimeLinkTarget && d.mimeIndex != mimeDeleted
}

func readDirent(r io.ReaderAt, off uint64, end uint64) (dirent, error) {
	if off >= end {
		return dirent{}, fmt.Errorf("%w: directory entry offset outside archive", ErrInvalidFormat)
	}
	size := min(end-off, 256)
	var small [256]byte
	for {
		buf := small[:]
		if size > uint64(len(small)) {
			buf = make([]byte, size)
		} else {
			buf = buf[:size]
		}
		n, err := r.ReadAt(buf, int64FromU64(off))
		if err != nil && err != io.EOF {
			return dirent{}, fmt.Errorf("read directory entry: %w", err)
		}
		d, ok := parseDirent(buf[:n])
		if ok {
			return d, nil
		}
		if u64FromInt(n) < size || off+size >= end {
			return dirent{}, fmt.Errorf("%w: truncated directory entry", ErrInvalidFormat)
		}
		size += 256
		if off+size > end {
			size = end - off
		}
	}
}

func parseDirent(buf []byte) (dirent, bool) {
	if len(buf) < 12 {
		return dirent{}, false
	}
	d := dirent{
		mimeIndex: binary.LittleEndian.Uint16(buf[0:]),
		namespace: buf[3],
		version:   binary.LittleEndian.Uint32(buf[4:]),
	}
	extraLen := int(buf[2])
	pos := 12
	if d.isRedirect() {
		d.redirectIndex = binary.LittleEndian.Uint32(buf[8:])
	} else {
		if len(buf) < 16 {
			return dirent{}, false
		}
		d.cluster = binary.LittleEndian.Uint32(buf[8:])
		d.blob = binary.LittleEndian.Uint32(buf[12:])
		pos = 16
	}

	remain := len(buf) - pos
	if remain < 2 || extraLen > remain {
		return dirent{}, false
	}
	searchLen := remain - extraLen
	rel := bytes.IndexByte(buf[pos:pos+searchLen], 0)
	if rel < 0 {
		return dirent{}, false
	}
	d.path = string(buf[pos : pos+rel])
	pos += rel + 1

	remain = len(buf) - pos
	if remain < 1+extraLen {
		return dirent{}, false
	}
	searchLen = remain - extraLen
	rel = bytes.IndexByte(buf[pos:pos+searchLen], 0)
	if rel < 0 {
		return dirent{}, false
	}
	d.title = string(buf[pos : pos+rel])
	pos += rel + 1
	if len(buf)-pos < extraLen {
		return dirent{}, false
	}
	d.parameter = string(buf[pos : pos+extraLen])
	if d.title == "" {
		d.title = d.path
	}
	return d, true
}

func (d dirent) marshal() []byte {
	headerLen := 16
	if d.isRedirect() {
		headerLen = 12
	}
	title := d.title
	if title == d.path {
		title = ""
	}
	out := make([]byte, headerLen, headerLen+len(d.path)+len(title)+len(d.parameter)+2)
	binary.LittleEndian.PutUint16(out[0:], d.mimeIndex)
	out[2] = byte(len(d.parameter)) // #nosec G115 -- parameters are at most 255 bytes in the format.
	out[3] = d.namespace
	binary.LittleEndian.PutUint32(out[4:], d.version)
	if d.isRedirect() {
		binary.LittleEndian.PutUint32(out[8:], d.redirectIndex)
	} else {
		binary.LittleEndian.PutUint32(out[8:], d.cluster)
		binary.LittleEndian.PutUint32(out[12:], d.blob)
	}
	out = append(out, d.path...)
	out = append(out, 0)
	if title != "" {
		out = append(out, title...)
	}
	out = append(out, 0)
	out = append(out, d.parameter...)
	return out
}

func compareDirentKey(ns1 byte, path1, key string, ns2 byte) int {
	if ns1 != ns2 {
		if ns1 < ns2 {
			return -1
		}
		return 1
	}
	return bytes.Compare([]byte(path1), []byte(key))
}
