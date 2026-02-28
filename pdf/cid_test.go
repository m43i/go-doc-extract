package pdf

import (
	"context"
	"fmt"
	"strings"
	"testing"
)

func TestExtractCIDWithToUnicode(t *testing.T) {
	content := []byte("BT /F1 12 Tf 72 100 Td <00010002> Tj ET")
	cmap := []byte(strings.Join([]string{
		"/CIDInit /ProcSet findresource begin",
		"12 dict begin",
		"begincmap",
		"/CIDSystemInfo << /Registry (Adobe) /Ordering (UCS) /Supplement 0 >> def",
		"/CMapName /Adobe-Identity-UCS def",
		"/CMapType 2 def",
		"1 begincodespacerange",
		"<0000> <FFFF>",
		"endcodespacerange",
		"2 beginbfchar",
		"<0001> <4F60>",
		"<0002> <597D>",
		"endbfchar",
		"endcmap",
		"CMapName currentdict /CMap defineresource pop",
		"end",
		"end",
	}, "\n"))

	pdfBytes := buildTestPDF([]testObj{
		{num: 1, body: []byte("<< /Type /Catalog /Pages 2 0 R >>")},
		{num: 2, body: []byte("<< /Type /Pages /Kids [3 0 R] /Count 1 >>")},
		{num: 3, body: []byte("<< /Type /Page /Parent 2 0 R /MediaBox [0 0 300 144] /Resources << /Font << /F1 5 0 R >> >> /Contents 4 0 R >>")},
		{num: 4, body: streamObj(fmt.Sprintf("<< /Length %d >>", len(content)), content)},
		{num: 5, body: []byte("<< /Type /Font /Subtype /Type0 /BaseFont /Dummy /Encoding /Identity-H /DescendantFonts [6 0 R] /ToUnicode 8 0 R >>")},
		{num: 6, body: []byte("<< /Type /Font /Subtype /CIDFontType2 /BaseFont /Dummy /CIDSystemInfo << /Registry (Adobe) /Ordering (Identity) /Supplement 0 >> /DW 1000 >>")},
		{num: 8, body: streamObj(fmt.Sprintf("<< /Length %d >>", len(cmap)), cmap)},
	})

	res, err := Extract(context.Background(), pdfBytes)
	if err != nil {
		t.Fatalf("extract failed: %v", err)
	}
	if !strings.Contains(res.Text, "你好") {
		t.Fatalf("expected decoded CID text, got %q", res.Text)
	}
}
