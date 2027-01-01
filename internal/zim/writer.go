package zim

import (
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
)

type writerKey struct {
	namespace byte
	path      string
}

type writerEntry struct {
	namespace      byte
	path           string
	title          string
	mimeType       string
	redirect       bool
	redirectTarget writerKey
	cluster        *writeCluster
	blob           uint32
	redirectIndex  uint32
	index          uint32
	front          bool
}

// Writer creates a ZIM archive. Writer methods are not safe for concurrent use.
type Writer struct {
	file *os.File

	compression   Compression
	zstdLevel     int
	clusterSize   uint64
	compressible  func(string) bool
	entries       map[writerKey]*writerEntry
	counter       map[string]uint32
	mainPage      string
	compCluster   *writeCluster
	uncompCluster *writeCluster
	clusters      []*writeCluster
	err           error
	closed        bool

	ownsFile  bool
	tmpPath   string
	finalPath string
}

// WriterOption configures a Writer.
type WriterOption func(*Writer)

// WithCompression selects the compression used for compressible content.
// Valid write compressions are CompressionNone and CompressionZstd.
func WithCompression(compression Compression) WriterOption {
	return func(w *Writer) { w.compression = compression }
}

// WithZstdLevel selects the Zstandard compression level. The default is 3.
func WithZstdLevel(level int) WriterOption {
	return func(w *Writer) { w.zstdLevel = level }
}

// WithWriterClusterSize sets the target uncompressed cluster size in bytes.
func WithWriterClusterSize(size uint64) WriterOption {
	return func(w *Writer) { w.clusterSize = size }
}

// WithCompressibleFunc overrides the MIME type compression heuristic.
func WithCompressibleFunc(fn func(string) bool) WriterOption {
	return func(w *Writer) {
		if fn != nil {
			w.compressible = fn
		}
	}
}

// NewWriter creates a writer using an empty writable file. The file is not
// closed by Writer.Close.
func NewWriter(file *os.File, opts ...WriterOption) (*Writer, error) {
	if file == nil {
		return nil, fmt.Errorf("%w: nil file", ErrInvalidInput)
	}
	w := &Writer{
		file:         file,
		compression:  CompressionZstd,
		zstdLevel:    3,
		clusterSize:  defaultClusterSize,
		compressible: CompressibleMIMEType,
		entries:      make(map[writerKey]*writerEntry),
		counter:      make(map[string]uint32),
	}
	for _, opt := range opts {
		opt(w)
	}
	if !w.compression.valid() {
		return nil, fmt.Errorf("%w: compression %d", ErrUnsupportedCompression, w.compression)
	}
	if w.zstdLevel < 1 || w.zstdLevel > 22 {
		return nil, fmt.Errorf("%w: zstd level %d", ErrInvalidInput, w.zstdLevel)
	}
	if w.clusterSize < 1024 {
		return nil, fmt.Errorf("%w: cluster size must be at least 1024 bytes", ErrInvalidInput)
	}
	if err := file.Truncate(0); err != nil {
		return nil, fmt.Errorf("truncate output: %w", err)
	}
	if _, err := file.WriteAt([]byte{0}, clusterBasePos-1); err != nil {
		return nil, fmt.Errorf("reserve cluster area: %w", err)
	}
	if _, err := file.Seek(clusterBasePos, io.SeekStart); err != nil {
		return nil, fmt.Errorf("seek output: %w", err)
	}
	w.compCluster = newWriteCluster(w.compression)
	w.uncompCluster = newWriteCluster(CompressionNone)
	return w, nil
}

// Create creates path atomically through a temporary file and returns a writer.
func Create(path string, opts ...WriterOption) (*Writer, error) {
	dir := filepath.Dir(path)
	base := filepath.Base(path)
	file, err := os.CreateTemp(dir, "."+base+".tmp-*") // #nosec G304 -- the output directory is intentionally supplied by the caller.
	if err != nil {
		return nil, fmt.Errorf("create output: %w", err)
	}
	tmp := file.Name()
	w, err := NewWriter(file, opts...)
	if err != nil {
		_ = file.Close()
		_ = os.Remove(tmp)
		return nil, err
	}
	w.ownsFile = true
	w.tmpPath = tmp
	w.finalPath = path
	return w, nil
}

// CompressibleMIMEType is the default compression heuristic used by the writer.
func CompressibleMIMEType(mimeType string) bool {
	return strings.HasPrefix(mimeType, "text") ||
		strings.Contains(mimeType, "+xml") ||
		strings.Contains(mimeType, "+json") ||
		mimeType == "application/javascript" ||
		mimeType == "application/json"
}

func validateNamespace(ns byte) error {
	if ns == 0 || ns == '/' || ns < 0x21 || ns > 0x7e {
		return fmt.Errorf("%w: invalid namespace %q", ErrInvalidInput, ns)
	}
	return nil
}

func validateItemInput(ns byte, path, title, mimeType string) error {
	if err := validateNamespace(ns); err != nil {
		return err
	}
	if err := validatePathComponent("path", path); err != nil {
		return err
	}
	if strings.ContainsRune(title, 0) {
		return fmt.Errorf("%w: NUL in title", ErrInvalidPath)
	}
	if mimeType == "" || strings.ContainsRune(mimeType, 0) {
		return fmt.Errorf("%w: invalid MIME type", ErrInvalidInput)
	}
	return nil
}

func (w *Writer) writable() error {
	if w.err != nil {
		return w.err
	}
	if w.closed {
		return ErrClosed
	}
	return nil
}

func (w *Writer) addEntry(e *writerEntry) error {
	key := writerKey{namespace: e.namespace, path: e.path}
	if _, exists := w.entries[key]; exists {
		return fmt.Errorf("%w: %c/%s", ErrDuplicateEntry, e.namespace, e.path)
	}
	w.entries[key] = e
	return nil
}

// AddItem adds an item in an explicit namespace.
func (w *Writer) AddItem(namespace byte, path, title, mimeType string, data []byte) error {
	if err := w.writable(); err != nil {
		return err
	}
	if err := validateItemInput(namespace, path, title, mimeType); err != nil {
		return err
	}
	e := &writerEntry{
		namespace: namespace,
		path:      path,
		title:     title,
		mimeType:  mimeType,
		front:     namespace == NamespaceContent && strings.HasPrefix(mimeType, "text/html"),
	}
	if err := w.addEntry(e); err != nil {
		return err
	}
	compress := w.compression != CompressionNone && w.compressible(mimeType)
	if err := w.addItemData(e, data, compress); err != nil {
		delete(w.entries, writerKey{namespace: namespace, path: path})
		return err
	}
	if namespace == NamespaceContent {
		base := stripMIMEParameters(mimeType)
		if base != "" {
			w.counter[base]++
		}
	}
	return nil
}

// AddContent adds an item in the content namespace.
func (w *Writer) AddContent(path, title, mimeType string, data []byte) error {
	return w.AddItem(NamespaceContent, path, title, mimeType, data)
}

// AddMetadata adds a metadata item.
func (w *Writer) AddMetadata(name string, data []byte, mimeType string) error {
	return w.AddItem(NamespaceMetadata, name, "", mimeType, data)
}

// AddRedirect adds a redirect in an explicit namespace. targetPath is interpreted
// in the same namespace.
func (w *Writer) AddRedirect(namespace byte, path, title, targetPath string) error {
	if err := w.writable(); err != nil {
		return err
	}
	if err := validateNamespace(namespace); err != nil {
		return err
	}
	if err := validatePathComponent("path", path); err != nil {
		return err
	}
	if err := validatePathComponent("redirect target", targetPath); err != nil {
		return err
	}
	if strings.ContainsRune(title, 0) {
		return fmt.Errorf("%w: NUL in title", ErrInvalidPath)
	}
	return w.addEntry(&writerEntry{
		namespace:      namespace,
		path:           path,
		title:          title,
		redirect:       true,
		redirectTarget: writerKey{namespace: namespace, path: targetPath},
		front:          namespace == NamespaceContent,
	})
}

// AddContentRedirect adds a redirect in the content namespace.
func (w *Writer) AddContentRedirect(path, title, targetPath string) error {
	return w.AddRedirect(NamespaceContent, path, title, targetPath)
}

// SetMainPage sets the content path used as the archive main page.
func (w *Writer) SetMainPage(path string) error {
	if err := validatePathComponent("main page", path); err != nil {
		return err
	}
	w.mainPage = path
	return nil
}
