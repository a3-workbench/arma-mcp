// Package zim reads and writes ZIM archives.
//
// The implementation supports format versions 5 and 6, uncompressed, Zip, bzip2, XZ,
// and Zstandard clusters, redirects, metadata, title listings, checksums,
// and split archives. Xapian index payloads are exposed as ordinary entries;
// the Xapian database format itself is not interpreted.
package zim
