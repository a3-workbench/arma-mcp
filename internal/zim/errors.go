package zim

import "errors"

var (
	// ErrInvalidMagic means the file does not start with the ZIM magic number.
	ErrInvalidMagic = errors.New("zim: invalid magic number")
	// ErrUnsupportedVersion means the archive major version is not supported.
	ErrUnsupportedVersion = errors.New("zim: unsupported format version")
	// ErrInvalidFormat means archive structures are malformed or inconsistent.
	ErrInvalidFormat = errors.New("zim: invalid file format")
	// ErrEntryNotFound means no entry exists at the requested key.
	ErrEntryNotFound = errors.New("zim: entry not found")
	// ErrNotItem means content was requested from a non-item entry.
	ErrNotItem = errors.New("zim: entry does not contain an item")
	// ErrRedirectLoop means redirect resolution exceeded the depth limit or repeated an entry.
	ErrRedirectLoop = errors.New("zim: redirect loop")
	// ErrDanglingRedirect means a redirect target does not exist.
	ErrDanglingRedirect = errors.New("zim: redirect target is missing")
	// ErrUnsupportedCompression means a cluster uses an unsupported compression method.
	ErrUnsupportedCompression = errors.New("zim: unsupported compression")
	// ErrCompressedData means compressed cluster bytes cannot be decoded.
	ErrCompressedData = errors.New("zim: invalid compressed data")
	// ErrChecksumMismatch means the archive checksum does not match its content.
	ErrChecksumMismatch = errors.New("zim: checksum mismatch")
	// ErrNoChecksum means checksum data was requested from an archive without one.
	ErrNoChecksum = errors.New("zim: archive has no checksum")
	// ErrClosed means an operation was attempted after close.
	ErrClosed = errors.New("zim: archive or writer is closed")
	// ErrDuplicateEntry means a writer received the same namespace and path twice.
	ErrDuplicateEntry = errors.New("zim: duplicate entry")
	// ErrInvalidPath means a path is empty or contains a NUL byte.
	ErrInvalidPath = errors.New("zim: invalid path")
	// ErrTooManyEntries means the archive exceeds the uint32 entry index limit.
	ErrTooManyEntries = errors.New("zim: too many entries")
	// ErrTooManyMIMETypes means the archive exceeds the format MIME table limit.
	ErrTooManyMIMETypes = errors.New("zim: too many MIME types")
	// ErrMimeListTooLarge means the MIME table does not fit before the cluster area.
	ErrMimeListTooLarge = errors.New("zim: MIME type list exceeds reserved header space")
	// ErrInvalidInput means an API argument or writer state is invalid.
	ErrInvalidInput = errors.New("zim: invalid input")
	// ErrDecompressedSizeExceeded means a cluster exceeds the configured decompression limit.
	ErrDecompressedSizeExceeded = errors.New("zim: decompressed cluster exceeds configured limit")
)
