package zim

import (
	"bytes"
	"crypto/md5" // #nosec G501 -- MD5 is required by the ZIM format.
	"fmt"
	"io"
)

type readerAtStream struct {
	r   io.ReaderAt
	off uint64
	end uint64
}

func (s *readerAtStream) Read(p []byte) (int, error) {
	if s.off >= s.end {
		return 0, io.EOF
	}
	if uint64(len(p)) > s.end-s.off {
		p = p[:s.end-s.off]
	}
	n, err := s.r.ReadAt(p, int64FromU64(s.off))
	s.off += u64FromInt(n)
	if err == nil && n == 0 {
		return 0, io.ErrNoProgress
	}
	return n, err
}

// Checksum returns the archive checksum stored at the end of the file.
func (a *Archive) Checksum() ([16]byte, error) {
	var sum [16]byte
	if err := a.checkOpen(); err != nil {
		return sum, err
	}
	if !a.header.HasChecksum() {
		return sum, ErrNoChecksum
	}
	if err := a.readExactAt(sum[:], a.header.ChecksumPos); err != nil {
		return sum, fmt.Errorf("read checksum: %w", err)
	}
	return sum, nil
}

// VerifyChecksum recomputes the archive checksum.
func (a *Archive) VerifyChecksum() error {
	if err := a.checkOpen(); err != nil {
		return err
	}
	stored, err := a.Checksum()
	if err != nil {
		return err
	}
	h := md5.New() // #nosec G401 -- MD5 is required by the ZIM format.
	stream := &readerAtStream{r: a.r, end: a.header.ChecksumPos}
	if _, err := io.Copy(h, stream); err != nil {
		return fmt.Errorf("calculate checksum: %w", err)
	}
	if !bytes.Equal(h.Sum(nil), stored[:]) {
		return fmt.Errorf("%w: calculated %x, stored %x", ErrChecksumMismatch, h.Sum(nil), stored)
	}
	return nil
}
