package zim

const (
	magicNumber        uint32 = 0x044d495a
	majorVersion       uint16 = 6
	minorVersion       uint16 = 3
	oldMajorVers       uint16 = 5
	headerSize                = 80
	clusterBasePos            = 2048
	checksumSize              = 16
	defaultClusterSize        = 2 * 1024 * 1024
	defaultCacheBytes         = 64 * 1024 * 1024
	maxRedirectDepth          = 50
)

const (
	mimeRedirect   uint16 = 0xffff
	mimeLinkTarget uint16 = 0xfffe
	mimeDeleted    uint16 = 0xfffd
)

const (
	// NamespaceContent is the primary content namespace.
	NamespaceContent byte = 'C'
	// NamespaceMetadata contains archive metadata.
	NamespaceMetadata byte = 'M'
	// NamespaceWellKnown contains well-known redirect entries.
	NamespaceWellKnown byte = 'W'
	// NamespaceIndex contains title and full-text index data.
	NamespaceIndex byte = 'X'
)

// Compression identifies the compression used by a cluster.
type Compression uint8

const (
	// CompressionUnknown is not a valid ZIM compression value.
	CompressionUnknown Compression = 0
	// CompressionNone stores clusters without compression.
	CompressionNone Compression = 1
	// CompressionZip is the discontinued Deflate compression value.
	CompressionZip Compression = 2
	// CompressionBzip2 is the discontinued bzip2 compression value.
	CompressionBzip2 Compression = 3
	// CompressionXZ is the legacy XZ compression value. It is read-only.
	CompressionXZ Compression = 4
	// CompressionZstd is the current Zstandard compression value.
	CompressionZstd Compression = 5
)

const clusterExtendedFlag byte = 0x10

func (c Compression) valid() bool {
	return c == CompressionNone || c == CompressionZstd
}
