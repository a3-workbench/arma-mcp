package zim

import (
	"encoding/binary"
	"fmt"
	"io"
	"math"
)

// Header is the fixed-size metadata block at the start of a ZIM archive.
type Header struct {
	MajorVersion  uint16
	MinorVersion  uint16
	UUID          [16]byte
	EntryCount    uint32
	ClusterCount  uint32
	PathPtrPos    uint64
	TitleIdxPos   uint64
	ClusterPtrPos uint64
	MimeListPos   uint64
	MainPage      uint32
	LayoutPage    uint32
	ChecksumPos   uint64
}

func parseHeader(r io.ReaderAt) (Header, error) {
	var buf [headerSize]byte
	if _, err := r.ReadAt(buf[:], 0); err != nil {
		return Header{}, fmt.Errorf("read header: %w", err)
	}

	h := Header{
		MajorVersion:  binary.LittleEndian.Uint16(buf[4:]),
		MinorVersion:  binary.LittleEndian.Uint16(buf[6:]),
		EntryCount:    binary.LittleEndian.Uint32(buf[24:]),
		ClusterCount:  binary.LittleEndian.Uint32(buf[28:]),
		PathPtrPos:    binary.LittleEndian.Uint64(buf[32:]),
		TitleIdxPos:   binary.LittleEndian.Uint64(buf[40:]),
		ClusterPtrPos: binary.LittleEndian.Uint64(buf[48:]),
		MimeListPos:   binary.LittleEndian.Uint64(buf[56:]),
		MainPage:      binary.LittleEndian.Uint32(buf[64:]),
		LayoutPage:    binary.LittleEndian.Uint32(buf[68:]),
		ChecksumPos:   binary.LittleEndian.Uint64(buf[72:]),
	}
	copy(h.UUID[:], buf[8:24])

	if binary.LittleEndian.Uint32(buf[0:]) != magicNumber {
		return Header{}, ErrInvalidMagic
	}
	if h.MajorVersion != majorVersion && h.MajorVersion != oldMajorVers {
		return Header{}, fmt.Errorf("%w: major version %d", ErrUnsupportedVersion, h.MajorVersion)
	}
	if err := h.validate(); err != nil {
		return Header{}, err
	}
	return h, nil
}

func (h Header) validate() error {
	if (h.EntryCount == 0) != (h.ClusterCount == 0) {
		return fmt.Errorf("%w: entries and clusters must either both be absent or both be present", ErrInvalidFormat)
	}
	if h.MimeListPos != headerSize && h.MimeListPos != 72 {
		return fmt.Errorf("%w: MIME list position %d", ErrInvalidFormat, h.MimeListPos)
	}
	if h.PathPtrPos < h.MimeListPos {
		return fmt.Errorf("%w: path pointer table precedes MIME list", ErrInvalidFormat)
	}
	if h.hasTitleListingV0() && h.TitleIdxPos < h.MimeListPos {
		return fmt.Errorf("%w: title index precedes MIME list", ErrInvalidFormat)
	}
	if h.ClusterPtrPos < h.MimeListPos {
		return fmt.Errorf("%w: cluster pointer table precedes MIME list", ErrInvalidFormat)
	}
	if h.ClusterCount > h.EntryCount {
		return fmt.Errorf("%w: cluster count exceeds entry count", ErrInvalidFormat)
	}
	if h.ChecksumPos != 0 && h.ChecksumPos < h.MimeListPos {
		return fmt.Errorf("%w: checksum precedes MIME list", ErrInvalidFormat)
	}
	return nil
}

func (h Header) hasTitleListingV0() bool {
	return h.TitleIdxPos != math.MaxUint64
}

// HasChecksum reports whether the archive uses the checksummed header layout.
func (h Header) HasChecksum() bool {
	return h.MimeListPos >= headerSize
}

// NewNamespaceScheme reports whether the archive uses the C/M/W/X namespace scheme.
func (h Header) NewNamespaceScheme() bool {
	return h.MinorVersion >= 1
}

func (h Header) marshal() [headerSize]byte {
	var buf [headerSize]byte
	binary.LittleEndian.PutUint32(buf[0:], magicNumber)
	binary.LittleEndian.PutUint16(buf[4:], h.MajorVersion)
	binary.LittleEndian.PutUint16(buf[6:], h.MinorVersion)
	copy(buf[8:24], h.UUID[:])
	binary.LittleEndian.PutUint32(buf[24:], h.EntryCount)
	binary.LittleEndian.PutUint32(buf[28:], h.ClusterCount)
	binary.LittleEndian.PutUint64(buf[32:], h.PathPtrPos)
	binary.LittleEndian.PutUint64(buf[40:], h.TitleIdxPos)
	binary.LittleEndian.PutUint64(buf[48:], h.ClusterPtrPos)
	binary.LittleEndian.PutUint64(buf[56:], h.MimeListPos)
	binary.LittleEndian.PutUint32(buf[64:], h.MainPage)
	binary.LittleEndian.PutUint32(buf[68:], h.LayoutPage)
	binary.LittleEndian.PutUint64(buf[72:], h.ChecksumPos)
	return buf
}
