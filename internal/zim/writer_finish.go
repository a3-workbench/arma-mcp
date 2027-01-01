package zim

import (
	"crypto/md5" // #nosec G501 -- MD5 is required by the ZIM format.
	"crypto/rand"
	"encoding/binary"
	"fmt"
	"io"
	"math"
	"os"
	"sort"
)

func (w *Writer) writeFinalSections(keys []writerKey) (Header, error) {
	mimeSet := make(map[string]struct{})
	for _, key := range keys {
		e := w.entries[key]
		if !e.redirect {
			mimeSet[e.mimeType] = struct{}{}
		}
	}
	mimes := make([]string, 0, len(mimeSet))
	for mimeType := range mimeSet {
		mimes = append(mimes, mimeType)
	}
	sort.Strings(mimes)
	if len(mimes) > 0xfffc {
		return Header{}, ErrTooManyMIMETypes
	}
	mimeIndexes := make(map[string]uint16, len(mimes))
	for i, mimeType := range mimes {
		mimeIndexes[mimeType] = uint16(i)
	}
	mimeBytes := marshalMimeList(mimes)
	if headerSize+len(mimeBytes) > clusterBasePos {
		return Header{}, ErrMimeListTooLarge
	}
	if _, err := w.file.WriteAt(mimeBytes, headerSize); err != nil {
		return Header{}, fmt.Errorf("write MIME list: %w", err)
	}

	clusterEnd, err := w.file.Seek(0, io.SeekEnd)
	if err != nil {
		return Header{}, fmt.Errorf("seek output end: %w", err)
	}
	if clusterEnd < clusterBasePos {
		clusterEnd = clusterBasePos
	}
	if _, err := w.file.Seek(clusterEnd, io.SeekStart); err != nil {
		return Header{}, fmt.Errorf("seek directory: %w", err)
	}

	offsets := make([]uint64, len(keys))
	for i, key := range keys {
		e := w.entries[key]
		pos, err := w.file.Seek(0, io.SeekCurrent)
		if err != nil {
			return Header{}, fmt.Errorf("directory position: %w", err)
		}
		offsets[i] = u64FromI64(pos)
		d := dirent{
			mimeIndex: mimeIndexes[e.mimeType],
			namespace: e.namespace,
			path:      e.path,
			title:     e.title,
		}
		if e.redirect {
			d.mimeIndex = mimeRedirect
			d.redirectIndex = e.redirectIndex
		} else {
			if e.cluster == nil {
				return Header{}, fmt.Errorf("%w: entry %c/%s has no cluster", ErrInvalidFormat, e.namespace, e.path)
			}
			d.cluster = e.cluster.index
			d.blob = e.blob
		}
		if _, err := w.file.Write(d.marshal()); err != nil {
			return Header{}, fmt.Errorf("write directory entry: %w", err)
		}
	}

	pathPtrPos, err := w.file.Seek(0, io.SeekCurrent)
	if err != nil {
		return Header{}, err
	}
	var buf [8]byte
	for _, off := range offsets {
		binary.LittleEndian.PutUint64(buf[:], off)
		if _, err := w.file.Write(buf[:]); err != nil {
			return Header{}, fmt.Errorf("write path pointer table: %w", err)
		}
	}

	clusterPtrPos, err := w.file.Seek(0, io.SeekCurrent)
	if err != nil {
		return Header{}, err
	}
	for _, cluster := range w.clusters {
		binary.LittleEndian.PutUint64(buf[:], cluster.offset)
		if _, err := w.file.Write(buf[:]); err != nil {
			return Header{}, fmt.Errorf("write cluster pointer table: %w", err)
		}
	}
	checksumPos, err := w.file.Seek(0, io.SeekCurrent)
	if err != nil {
		return Header{}, err
	}

	mainPage := uint32(math.MaxUint32)
	if w.mainPage != "" {
		if e, ok := w.entries[writerKey{namespace: NamespaceWellKnown, path: "mainPage"}]; ok {
			mainPage = e.index
		}
	}
	h := Header{
		MajorVersion:  majorVersion,
		MinorVersion:  minorVersion,
		EntryCount:    uint32(len(keys)),       // #nosec G115 -- assignIndexes rejects larger counts.
		ClusterCount:  uint32(len(w.clusters)), // #nosec G115 -- finish rejects larger counts.
		PathPtrPos:    u64FromI64(pathPtrPos),
		TitleIdxPos:   math.MaxUint64,
		ClusterPtrPos: u64FromI64(clusterPtrPos),
		MimeListPos:   headerSize,
		MainPage:      mainPage,
		LayoutPage:    math.MaxUint32,
		ChecksumPos:   u64FromI64(checksumPos),
	}
	if _, err := rand.Read(h.UUID[:]); err != nil {
		return Header{}, fmt.Errorf("generate UUID: %w", err)
	}
	return h, nil
}

func (w *Writer) finish() error {
	if err := w.prepareInternalEntries(); err != nil {
		return err
	}
	keys := w.sortedKeys()
	if err := w.assignIndexes(keys); err != nil {
		return err
	}
	if err := w.resolveRedirects(); err != nil {
		return err
	}
	if err := w.writeTitleListing(); err != nil {
		return err
	}
	if _, err := w.closeCluster(true); err != nil {
		return err
	}
	if _, err := w.closeCluster(false); err != nil {
		return err
	}
	if len(w.clusters) > math.MaxUint32 {
		return fmt.Errorf("%w: too many clusters", ErrInvalidInput)
	}

	h, err := w.writeFinalSections(keys)
	if err != nil {
		return err
	}
	headerBytes := h.marshal()
	if _, err := w.file.WriteAt(headerBytes[:], 0); err != nil {
		return fmt.Errorf("write header: %w", err)
	}
	if _, err := w.file.Seek(0, io.SeekStart); err != nil {
		return fmt.Errorf("seek checksum input: %w", err)
	}
	sum := make([]byte, checksumSize)
	hash := md5.New() // #nosec G401 -- MD5 is required by the ZIM format.
	if _, err := io.CopyN(hash, w.file, int64FromU64(h.ChecksumPos)); err != nil {
		return fmt.Errorf("calculate checksum: %w", err)
	}
	copy(sum, hash.Sum(nil))
	if _, err := w.file.WriteAt(sum, int64FromU64(h.ChecksumPos)); err != nil {
		return fmt.Errorf("write checksum: %w", err)
	}
	return w.file.Sync()
}

// Close finishes the archive. For writers made by Create, Close also closes
// the temporary file and renames it to the final path.
func (w *Writer) Close() error {
	if w.closed {
		return w.err
	}
	w.closed = true
	if err := w.writable(); err != nil && err != ErrClosed {
		w.err = err
	} else {
		w.err = w.finish()
	}
	if w.ownsFile {
		if closeErr := w.file.Close(); w.err == nil && closeErr != nil {
			w.err = closeErr
		}
		if w.err == nil {
			w.err = os.Rename(w.tmpPath, w.finalPath)
		}
		if w.err != nil {
			_ = os.Remove(w.tmpPath)
		}
	}
	return w.err
}

// Abort discards an unfinished archive.
func (w *Writer) Abort() error {
	if w.closed {
		return nil
	}
	w.closed = true
	w.err = ErrClosed
	if w.ownsFile {
		if err := w.file.Close(); err != nil {
			return err
		}
		return os.Remove(w.tmpPath)
	}
	return nil
}
