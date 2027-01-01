# go-zim

go-zim reads and writes ZIM archives. It supports format versions 5 and 6, zstd, XZ, Zip, and bzip2 clusters, redirects, metadata, title listings, checksums, and split archives.

The module has no Go module dependencies. Compression uses cgo and requires system `libzstd` and `liblzma` development files. The writer creates zstd or uncompressed archives. XZ, Zip, and bzip2 are read-only.

## Install

```sh
go get git.quad4.io/libraries/go-zim
```

## Reading

```go
archive, err := zim.Open("wiki.zim")
if err != nil {
	return err
}
defer archive.Close()

entry, err := archive.EntryByPath("index.html")
if err != nil {
	return err
}
content, err := entry.Content()
if err != nil {
	return err
}
```

## Writing

```go
writer, err := zim.Create("out.zim")
if err != nil {
	return err
}
if err := writer.AddMetadata("Title", []byte("Example"), "text/plain;charset=utf-8"); err != nil {
	return err
}
if err := writer.AddContent("index.html", "Index", "text/html", []byte("<html>example</html>")); err != nil {
	return err
}
if err := writer.SetMainPage("index.html"); err != nil {
	return err
}
if err := writer.Close(); err != nil {
	return err
}
```

## Tests

```sh
go test ./...
make check
```

Tests using the OpenZIM testing suite are enabled with `ZIM_TEST_DATA_DIR`:

```sh
ZIM_TEST_DATA_DIR=/path/to/zim-testing-suite/data go test ./...
```

`testdata/reference.zim` was written by the C++ libzim implementation. Run `make interop` to verify that libzim accepts an archive written by this package. The check requires libzim to be visible to `pkg-config`.

## License

0BSD. See [LICENSE](LICENSE).
