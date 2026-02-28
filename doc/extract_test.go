package doc

import (
	"archive/zip"
	"bytes"
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestExtractDOCXText(t *testing.T) {
	docx := buildZipArchive(map[string][]byte{
		"word/document.xml": []byte(`<?xml version="1.0" encoding="UTF-8"?>
<w:document xmlns:w="http://schemas.openxmlformats.org/wordprocessingml/2006/main">
  <w:body>
    <w:p><w:r><w:t>Hello DOCX</w:t></w:r></w:p>
    <w:p><w:r><w:t>Second line</w:t></w:r></w:p>
  </w:body>
</w:document>`),
	})

	res, err := Extract(context.Background(), docx)
	if err != nil {
		t.Fatalf("extract failed: %v", err)
	}

	if res.Pages != 1 {
		t.Fatalf("expected 1 page, got %d", res.Pages)
	}
	if !strings.Contains(res.Text, "Hello DOCX") || !strings.Contains(res.Text, "Second line") {
		t.Fatalf("unexpected text: %q", res.Text)
	}
	if len(res.Images) != 0 {
		t.Fatalf("expected no images, got %d", len(res.Images))
	}
}

func TestExtractDOCXWithImages(t *testing.T) {
	img := []byte{0x89, 0x50, 0x4E, 0x47, 0x0D, 0x0A, 0x1A, 0x0A}
	docx := buildZipArchive(map[string][]byte{
		"word/document.xml": []byte(`<?xml version="1.0" encoding="UTF-8"?>
<w:document
  xmlns:w="http://schemas.openxmlformats.org/wordprocessingml/2006/main"
  xmlns:r="http://schemas.openxmlformats.org/officeDocument/2006/relationships"
  xmlns:a="http://schemas.openxmlformats.org/drawingml/2006/main">
  <w:body>
    <w:p><w:r><w:t>Image:</w:t></w:r><w:r><w:drawing><a:blip r:embed="rId1"/></w:drawing></w:r></w:p>
  </w:body>
</w:document>`),
		"word/_rels/document.xml.rels": []byte(`<?xml version="1.0" encoding="UTF-8"?>
<Relationships xmlns="http://schemas.openxmlformats.org/package/2006/relationships">
  <Relationship Id="rId1" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/image" Target="media/image1.png"/>
</Relationships>`),
		"word/media/image1.png": img,
	})

	res, err := Extract(context.Background(), docx, WithImages())
	if err != nil {
		t.Fatalf("extract failed: %v", err)
	}
	if len(res.Images) != 1 {
		t.Fatalf("expected 1 image, got %d", len(res.Images))
	}
	if res.Images[0].ID != "img-1" {
		t.Fatalf("unexpected image id: %q", res.Images[0].ID)
	}
	if !bytes.Equal(res.Images[0].Data, img) {
		t.Fatalf("unexpected image payload: %v", res.Images[0].Data)
	}
	if res.Images[0].MimeType != "image/png" {
		t.Fatalf("unexpected image mime type: %q", res.Images[0].MimeType)
	}
	if !strings.Contains(res.Text, `<img id="img-1" />`) {
		t.Fatalf("expected image placeholder in text, got %q", res.Text)
	}

	resNoImg, err := Extract(context.Background(), docx)
	if err != nil {
		t.Fatalf("extract without images failed: %v", err)
	}
	if strings.Contains(resNoImg.Text, `<img id="`) {
		t.Fatalf("did not expect image placeholder without WithImages, got %q", resNoImg.Text)
	}
}

func TestExtractDOCXWithTables(t *testing.T) {
	docx := buildZipArchive(map[string][]byte{
		"word/document.xml": []byte(`<?xml version="1.0" encoding="UTF-8"?>
<w:document xmlns:w="http://schemas.openxmlformats.org/wordprocessingml/2006/main">
  <w:body>
    <w:tbl>
      <w:tr>
        <w:tc><w:p><w:r><w:t>A</w:t></w:r></w:p></w:tc>
        <w:tc><w:p><w:r><w:t>B</w:t></w:r></w:p></w:tc>
      </w:tr>
      <w:tr>
        <w:tc><w:p><w:r><w:t>C</w:t></w:r></w:p></w:tc>
        <w:tc><w:p><w:r><w:t>D</w:t></w:r></w:p></w:tc>
      </w:tr>
    </w:tbl>
  </w:body>
</w:document>`),
	})

	withTables, err := Extract(context.Background(), docx, WithTables())
	if err != nil {
		t.Fatalf("extract with tables failed: %v", err)
	}
	if !strings.Contains(withTables.Text, "<table>") {
		t.Fatalf("expected table markup, got %q", withTables.Text)
	}
	for _, want := range []string{"<td>A</td>", "<td>B</td>", "<td>C</td>", "<td>D</td>"} {
		if !strings.Contains(withTables.Text, want) {
			t.Fatalf("expected %q in output, got %q", want, withTables.Text)
		}
	}

	withoutTables, err := Extract(context.Background(), docx)
	if err != nil {
		t.Fatalf("extract without tables failed: %v", err)
	}
	if strings.Contains(withoutTables.Text, "<table>") {
		t.Fatalf("did not expect table markup without option, got %q", withoutTables.Text)
	}
}

func TestExtractDOCXNativeMath(t *testing.T) {
	docx := buildZipArchive(map[string][]byte{
		"word/document.xml": []byte(`<?xml version="1.0" encoding="UTF-8"?>
<w:document
  xmlns:w="http://schemas.openxmlformats.org/wordprocessingml/2006/main"
  xmlns:m="http://schemas.openxmlformats.org/officeDocument/2006/math">
  <w:body>
    <w:p>
      <m:oMath>
        <m:f>
          <m:num><m:r><m:t>a+b</m:t></m:r></m:num>
          <m:den><m:r><m:t>c</m:t></m:r></m:den>
        </m:f>
      </m:oMath>
    </w:p>
  </w:body>
</w:document>`),
	})

	res, err := Extract(context.Background(), docx)
	if err != nil {
		t.Fatalf("extract failed: %v", err)
	}
	if !strings.Contains(res.Text, "<math>(a+b)/(c)</math>") {
		t.Fatalf("expected native math output, got %q", res.Text)
	}
}

func TestExtractDOCXMarkdownHeadingAndList(t *testing.T) {
	docx := buildZipArchive(map[string][]byte{
		"word/document.xml": []byte(`<?xml version="1.0" encoding="UTF-8"?>
<w:document xmlns:w="http://schemas.openxmlformats.org/wordprocessingml/2006/main">
  <w:body>
    <w:p>
      <w:pPr><w:pStyle w:val="Heading1"/></w:pPr>
      <w:r><w:t>Account Overview</w:t></w:r>
    </w:p>
    <w:p>
      <w:pPr>
        <w:numPr>
          <w:ilvl w:val="1"/>
          <w:numId w:val="1"/>
        </w:numPr>
      </w:pPr>
      <w:r><w:t>Nested list item</w:t></w:r>
    </w:p>
    <w:p><w:r><w:t>Normal paragraph text.</w:t></w:r></w:p>
  </w:body>
</w:document>`),
	})

	res, err := Extract(context.Background(), docx, WithMarkdown())
	if err != nil {
		t.Fatalf("extract failed: %v", err)
	}

	if !strings.Contains(res.Text, "# Account Overview") {
		t.Fatalf("expected markdown heading from DOCX style, got %q", res.Text)
	}
	if !strings.Contains(res.Text, "  - Nested list item") {
		t.Fatalf("expected markdown nested list item from DOCX numbering, got %q", res.Text)
	}
	if !strings.Contains(res.Text, "Normal paragraph text.") {
		t.Fatalf("expected normal paragraph text, got %q", res.Text)
	}
}

func TestExtractODFText(t *testing.T) {
	odf := buildZipArchive(map[string][]byte{
		"content.xml": []byte(`<?xml version="1.0" encoding="UTF-8"?>
<office:document-content
  xmlns:office="urn:oasis:names:tc:opendocument:xmlns:office:1.0"
  xmlns:text="urn:oasis:names:tc:opendocument:xmlns:text:1.0"
  xmlns:table="urn:oasis:names:tc:opendocument:xmlns:table:1.0">
  <office:body>
    <office:text>
      <text:p>Hello ODF</text:p>
      <table:table>
        <table:table-row>
          <table:table-cell><text:p>R1C1</text:p></table:table-cell>
          <table:table-cell><text:p>R1C2</text:p></table:table-cell>
        </table:table-row>
        <table:table-row>
          <table:table-cell><text:p>R2C1</text:p></table:table-cell>
          <table:table-cell><text:p>R2C2</text:p></table:table-cell>
        </table:table-row>
      </table:table>
    </office:text>
  </office:body>
</office:document-content>`),
	})

	res, err := Extract(context.Background(), odf, WithTables())
	if err != nil {
		t.Fatalf("extract failed: %v", err)
	}
	if !strings.Contains(res.Text, "Hello ODF") {
		t.Fatalf("expected paragraph text in output, got %q", res.Text)
	}
	if !strings.Contains(res.Text, "<table>") {
		t.Fatalf("expected table markup in output, got %q", res.Text)
	}
}

func TestExtractODFMarkdownHeadingAndList(t *testing.T) {
	odf := buildZipArchive(map[string][]byte{
		"content.xml": []byte(`<?xml version="1.0" encoding="UTF-8"?>
<office:document-content
  xmlns:office="urn:oasis:names:tc:opendocument:xmlns:office:1.0"
  xmlns:text="urn:oasis:names:tc:opendocument:xmlns:text:1.0">
  <office:body>
    <office:text>
      <text:h text:outline-level="2">Operations</text:h>
      <text:list text:style-name="Numbering_20_1">
        <text:list-item><text:p>Step one</text:p></text:list-item>
      </text:list>
      <text:p>Body paragraph.</text:p>
    </office:text>
  </office:body>
</office:document-content>`),
	})

	res, err := Extract(context.Background(), odf, WithMarkdown())
	if err != nil {
		t.Fatalf("extract failed: %v", err)
	}

	if !strings.Contains(res.Text, "## Operations") {
		t.Fatalf("expected markdown heading from ODF outline-level, got %q", res.Text)
	}
	if !strings.Contains(res.Text, "1. Step one") {
		t.Fatalf("expected markdown ordered list item from ODF list, got %q", res.Text)
	}
	if !strings.Contains(res.Text, "Body paragraph.") {
		t.Fatalf("expected body paragraph text, got %q", res.Text)
	}
}

func TestExtractDOCXCompressesTripleNewlines(t *testing.T) {
	docx := buildZipArchive(map[string][]byte{
		"word/document.xml": []byte(`<?xml version="1.0" encoding="UTF-8"?>
<w:document xmlns:w="http://schemas.openxmlformats.org/wordprocessingml/2006/main">
  <w:body>
    <w:p>
      <w:r><w:t>Line1</w:t></w:r>
      <w:r><w:br/></w:r>
      <w:r><w:br/></w:r>
      <w:r><w:br/></w:r>
      <w:r><w:t>Line2</w:t></w:r>
    </w:p>
  </w:body>
</w:document>`),
	})

	res, err := Extract(context.Background(), docx)
	if err != nil {
		t.Fatalf("extract failed: %v", err)
	}

	if strings.Contains(res.Text, "\n\n\n") {
		t.Fatalf("expected triple newlines to be collapsed, got %q", res.Text)
	}
	if !strings.Contains(res.Text, "Line1\n\nLine2") {
		t.Fatalf("expected max double newlines, got %q", res.Text)
	}
}

func TestExtractLegacyDOCFallback(t *testing.T) {
	header := []byte{0xD0, 0xCF, 0x11, 0xE0, 0xA1, 0xB1, 0x1A, 0xE1}
	legacy := append([]byte{}, header...)
	legacy = append(legacy, utf16le("Legacy DOC text")...)

	res, err := Extract(context.Background(), legacy)
	if err != nil {
		t.Fatalf("extract failed: %v", err)
	}
	if !strings.Contains(res.Text, "Legacy DOC text") {
		t.Fatalf("expected legacy text, got %q", res.Text)
	}
}

func TestExtractPath(t *testing.T) {
	docx := buildZipArchive(map[string][]byte{
		"word/document.xml": []byte(`<?xml version="1.0" encoding="UTF-8"?>
<w:document xmlns:w="http://schemas.openxmlformats.org/wordprocessingml/2006/main">
  <w:body><w:p><w:r><w:t>Path OK</w:t></w:r></w:p></w:body>
</w:document>`),
	})

	tmpDir := t.TempDir()
	path := filepath.Join(tmpDir, "sample.docx")
	if err := os.WriteFile(path, docx, 0o644); err != nil {
		t.Fatalf("write temp docx failed: %v", err)
	}

	res, err := ExtractPath(context.Background(), path)
	if err != nil {
		t.Fatalf("extract path failed: %v", err)
	}
	if !strings.Contains(res.Text, "Path OK") {
		t.Fatalf("unexpected text %q", res.Text)
	}
}

func TestExtractDOCXUsesFormFeedForPageBreaks(t *testing.T) {
	docx := buildZipArchive(map[string][]byte{
		"word/document.xml": []byte(`<?xml version="1.0" encoding="UTF-8"?>
<w:document xmlns:w="http://schemas.openxmlformats.org/wordprocessingml/2006/main">
  <w:body>
    <w:p><w:r><w:t>First page text</w:t></w:r></w:p>
    <w:p><w:r><w:br w:type="page"/></w:r></w:p>
    <w:p><w:r><w:t>Second page text</w:t></w:r></w:p>
  </w:body>
</w:document>`),
	})

	res, err := Extract(context.Background(), docx)
	if err != nil {
		t.Fatalf("extract failed: %v", err)
	}

	if res.Pages != 2 {
		t.Fatalf("expected 2 pages, got %d", res.Pages)
	}
	if !strings.Contains(res.Text, "First page text\fSecond page text") {
		t.Fatalf("expected form-feed page delimiter, got %q", res.Text)
	}
}

func TestExtractODFUsesFormFeedForPageBreaks(t *testing.T) {
	odf := buildZipArchive(map[string][]byte{
		"content.xml": []byte(`<?xml version="1.0" encoding="UTF-8"?>
<office:document-content
  xmlns:office="urn:oasis:names:tc:opendocument:xmlns:office:1.0"
  xmlns:text="urn:oasis:names:tc:opendocument:xmlns:text:1.0">
  <office:body>
    <office:text>
      <text:p>First page text</text:p>
      <text:soft-page-break/>
      <text:p>Second page text</text:p>
    </office:text>
  </office:body>
</office:document-content>`),
	})

	res, err := Extract(context.Background(), odf)
	if err != nil {
		t.Fatalf("extract failed: %v", err)
	}

	if res.Pages != 2 {
		t.Fatalf("expected 2 pages, got %d", res.Pages)
	}
	if !strings.Contains(res.Text, "First page text\fSecond page text") {
		t.Fatalf("expected form-feed page delimiter, got %q", res.Text)
	}
}

func buildZipArchive(files map[string][]byte) []byte {
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	for name, payload := range files {
		w, err := zw.Create(name)
		if err != nil {
			panic(err)
		}
		if _, err := w.Write(payload); err != nil {
			panic(err)
		}
	}
	if err := zw.Close(); err != nil {
		panic(err)
	}
	return buf.Bytes()
}

func utf16le(s string) []byte {
	out := make([]byte, 0, len(s)*2)
	for _, r := range s {
		out = append(out, byte(r), byte(r>>8))
	}
	return out
}
