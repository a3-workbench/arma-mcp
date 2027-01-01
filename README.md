# Arma MCP

Search a local Bohemia Interactive Community Wiki archive from an MCP client.
The server uses standard input and output. It runs without a network connection.

## Setup

Build on Linux with `make podman`. For a native build, use `make verify`
with Go 1.27.4 or newer, a C compiler, pkg-config, libzstd and liblzma headers.

Provide a trusted ZIM archive that you have permission to use. Check the
archive checksum and build the search index before connecting a client.

```sh
export ARMA_WIKI_ZIM="/path/to/community.bistudio.com.text.zim"
dist/arma-wiki-mcp -check
```

The index lives in the user cache under `arma-wiki-mcp`. Set
`ARMA_WIKI_INDEX` to select a different file. Run with `-rebuild-index`
to rebuild it.

## Client configuration

```json
{
  "mcpServers": {
    "arma-wiki": {
      "command": "/absolute/path/to/arma-wiki-mcp",
      "env": {
        "ARMA_WIKI_ZIM": "/absolute/path/to/wiki.zim"
      }
    }
  }
}
```

With [A3 Workbench](https://github.com/a3-workbench/workbench), install the
server alongside `a3wb` and use `a3wb wiki` as the stdio command.

| Tool | Result |
| --- | --- |
| `arma_search` | Ranked titles, paths, links and excerpts |
| `arma_get_page` | Article text and optional internal links |
| `arma_list_titles` | Titles matching a prefix |
| `arma_info` | Archive metadata and index statistics |

## Content and licensing

This independent project is unaffiliated with Bohemia Interactive. The
[MPL 2.0](LICENSE) covers original server code. The [ZIM reader](internal/zim/LICENSE)
and [HTML parser](vendor/golang.org/x/net/LICENSE) retain their own licenses.

Wiki articles, trademarks and archive contents belong to their respective
rights holders. This repository distributes no wiki archive. Check the
source terms before sharing articles or generated indexes. An MCP client
may forward retrieved text to its model provider.

[Contributing](CONTRIBUTING.md) · [Security](SECURITY.md)
