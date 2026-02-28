# go-doc-extract

Extract structured content from documents in pure Go.

`go-doc-extract` helps you pull out text, images, tables, and math from common office and PDF formats, with no external binaries.

## Why use it

- Pure Go, zero system dependencies
- One API style across PDF and Office docs
- Built-in extras for cleanup (`heuristics`) and chunking (`chunking`)
- Great fit for search, RAG, and ingestion pipelines

## Format support

| Format | Text | Images | Tables | Math |
|--------|------|--------|--------|------|
| PDF    | Yes  | Yes    | Yes    | Yes  |
| DOCX   | Yes  | Yes    | Yes    | Yes  |
| ODF    | Yes  | Yes    | Yes    | No   |
| DOC    | Yes  | No     | No     | No   |

## Install

```sh
go get github.com/m43i/go-doc-extract
```

## Quick start

```go
import (
    "github.com/m43i/go-doc-extract/doc"
    "github.com/m43i/go-doc-extract/pdf"
)

pdfResult, err := pdf.ExtractPath(ctx, "document.pdf",
    pdf.WithImages(),
    pdf.WithTables(),
    pdf.WithMath(),
    pdf.WithMarkdown(),
)
if err != nil {
    panic(err)
}

docResult, err := doc.ExtractPath(ctx, "document.docx",
    doc.WithImages(),
    doc.WithTables(),
    doc.WithMarkdown(),
)
if err != nil {
    panic(err)
}

_ = pdfResult.Text
_ = docResult.Text
```

`ExtractPath` reads from a file path, and `Extract` accepts `[]byte`.

## Optional post-processing

Use heuristics to tag repeating headers/footers and table-of-contents regions:

```go
import "github.com/m43i/go-doc-extract/heuristics"

cleaned := heuristics.ApplyHeuristics(result.Text,
    heuristics.WithHeader(),
    heuristics.WithFooter(),
    heuristics.WithTableOfContents(),
)
```

Split long text into retrieval-sized chunks:

```go
import "github.com/m43i/go-doc-extract/chunking"

chunks := chunking.Chunk(result.Text, chunking.Params{
    Mode:  chunking.ModeSmart,
    Limit: 500,
})
```

## Packages

- `pdf`: extraction for PDF documents
- `doc`: extraction for DOCX, ODF, and legacy DOC
- `heuristics`: header/footer/TOC tagging
- `chunking`: simple, semantic, and smart chunking

## Acknowledgements

The PDF extraction and table detection approach is inspired by [pdfplumber](https://github.com/jsvine/pdfplumber).

## License

[MIT](LICENSE)
