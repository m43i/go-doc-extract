package pdf

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

func TestExtractWithTablesLines(t *testing.T) {
	content := []byte(stringsJoin(
		"20 20 m 180 20 l S",
		"20 100 m 180 100 l S",
		"20 180 m 180 180 l S",
		"20 20 m 20 180 l S",
		"100 20 m 100 180 l S",
		"180 20 m 180 180 l S",
		"BT /F1 12 Tf 40 140 Td (A) Tj ET",
		"BT /F1 12 Tf 120 140 Td (B) Tj ET",
		"BT /F1 12 Tf 40 60 Td (C) Tj ET",
		"BT /F1 12 Tf 120 60 Td (D) Tj ET",
	))

	pdfBytes := buildTestPDF([]testObj{
		{num: 1, body: []byte("<< /Type /Catalog /Pages 2 0 R >>")},
		{num: 2, body: []byte("<< /Type /Pages /Kids [3 0 R] /Count 1 >>")},
		{num: 3, body: []byte("<< /Type /Page /Parent 2 0 R /MediaBox [0 0 200 200] /Resources << /Font << /F1 5 0 R >> >> /Contents 4 0 R >>")},
		{num: 4, body: streamObj(fmt.Sprintf("<< /Length %d >>", len(content)), content)},
		{num: 5, body: []byte("<< /Type /Font /Subtype /Type1 /BaseFont /Helvetica >>")},
	})

	res, err := Extract(context.Background(), pdfBytes, WithTables())
	if err != nil {
		t.Fatalf("extract failed: %v", err)
	}
	if !strings.Contains(res.Text, "<table>") || !strings.Contains(res.Text, "</table>") {
		t.Fatalf("expected table markup in text, got %q", res.Text)
	}
	for _, want := range []string{"<td>A</td>", "<td>B</td>", "<td>C</td>", "<td>D</td>"} {
		if !strings.Contains(res.Text, want) {
			t.Fatalf("expected %q in output, got %q", want, res.Text)
		}
	}
}

func TestExtractWithoutTablesKeepsPlainText(t *testing.T) {
	content := []byte(stringsJoin(
		"20 20 m 180 20 l S",
		"20 100 m 180 100 l S",
		"20 180 m 180 180 l S",
		"20 20 m 20 180 l S",
		"100 20 m 100 180 l S",
		"180 20 m 180 180 l S",
		"BT /F1 12 Tf 40 140 Td (A) Tj ET",
		"BT /F1 12 Tf 120 140 Td (B) Tj ET",
		"BT /F1 12 Tf 40 60 Td (C) Tj ET",
		"BT /F1 12 Tf 120 60 Td (D) Tj ET",
	))

	pdfBytes := buildTestPDF([]testObj{
		{num: 1, body: []byte("<< /Type /Catalog /Pages 2 0 R >>")},
		{num: 2, body: []byte("<< /Type /Pages /Kids [3 0 R] /Count 1 >>")},
		{num: 3, body: []byte("<< /Type /Page /Parent 2 0 R /MediaBox [0 0 200 200] /Resources << /Font << /F1 5 0 R >> >> /Contents 4 0 R >>")},
		{num: 4, body: streamObj(fmt.Sprintf("<< /Length %d >>", len(content)), content)},
		{num: 5, body: []byte("<< /Type /Font /Subtype /Type1 /BaseFont /Helvetica >>")},
	})

	res, err := Extract(context.Background(), pdfBytes)
	if err != nil {
		t.Fatalf("extract failed: %v", err)
	}
	if strings.Contains(res.Text, "<table>") {
		t.Fatalf("did not expect table markup without option, got %q", res.Text)
	}
	for _, want := range []string{"A", "B", "C", "D"} {
		if !strings.Contains(res.Text, want) {
			t.Fatalf("expected %q in plain text output, got %q", want, res.Text)
		}
	}
}

func TestWithTablesMinRowsFiltersDetectedTable(t *testing.T) {
	content := []byte(stringsJoin(
		"20 20 m 180 20 l S",
		"20 100 m 180 100 l S",
		"20 180 m 180 180 l S",
		"20 20 m 20 180 l S",
		"100 20 m 100 180 l S",
		"180 20 m 180 180 l S",
		"BT /F1 12 Tf 40 140 Td (A) Tj ET",
		"BT /F1 12 Tf 120 140 Td (B) Tj ET",
		"BT /F1 12 Tf 40 60 Td (C) Tj ET",
		"BT /F1 12 Tf 120 60 Td (D) Tj ET",
	))

	pdfBytes := buildTestPDF([]testObj{
		{num: 1, body: []byte("<< /Type /Catalog /Pages 2 0 R >>")},
		{num: 2, body: []byte("<< /Type /Pages /Kids [3 0 R] /Count 1 >>")},
		{num: 3, body: []byte("<< /Type /Page /Parent 2 0 R /MediaBox [0 0 200 200] /Resources << /Font << /F1 5 0 R >> >> /Contents 4 0 R >>")},
		{num: 4, body: streamObj(fmt.Sprintf("<< /Length %d >>", len(content)), content)},
		{num: 5, body: []byte("<< /Type /Font /Subtype /Type1 /BaseFont /Helvetica >>")},
	})

	res, err := Extract(context.Background(), pdfBytes, WithTables(), WithTableMinRows(3))
	if err != nil {
		t.Fatalf("extract failed: %v", err)
	}
	if strings.Contains(res.Text, "<table>") {
		t.Fatalf("did not expect table markup with min rows filter, got %q", res.Text)
	}
}

func TestWithTablesMinColsFiltersDetectedTable(t *testing.T) {
	content := []byte(stringsJoin(
		"20 20 m 180 20 l S",
		"20 100 m 180 100 l S",
		"20 180 m 180 180 l S",
		"20 20 m 20 180 l S",
		"100 20 m 100 180 l S",
		"180 20 m 180 180 l S",
		"BT /F1 12 Tf 40 140 Td (A) Tj ET",
		"BT /F1 12 Tf 120 140 Td (B) Tj ET",
		"BT /F1 12 Tf 40 60 Td (C) Tj ET",
		"BT /F1 12 Tf 120 60 Td (D) Tj ET",
	))

	pdfBytes := buildTestPDF([]testObj{
		{num: 1, body: []byte("<< /Type /Catalog /Pages 2 0 R >>")},
		{num: 2, body: []byte("<< /Type /Pages /Kids [3 0 R] /Count 1 >>")},
		{num: 3, body: []byte("<< /Type /Page /Parent 2 0 R /MediaBox [0 0 200 200] /Resources << /Font << /F1 5 0 R >> >> /Contents 4 0 R >>")},
		{num: 4, body: streamObj(fmt.Sprintf("<< /Length %d >>", len(content)), content)},
		{num: 5, body: []byte("<< /Type /Font /Subtype /Type1 /BaseFont /Helvetica >>")},
	})

	res, err := Extract(context.Background(), pdfBytes, WithTables(), WithTableMinCols(3))
	if err != nil {
		t.Fatalf("extract failed: %v", err)
	}
	if strings.Contains(res.Text, "<table>") {
		t.Fatalf("did not expect table markup with min cols filter, got %q", res.Text)
	}
}

func TestWithTablesInvalidMinRowsReturnsError(t *testing.T) {
	content := []byte(stringsJoin(
		"20 20 m 180 20 l S",
		"20 100 m 180 100 l S",
		"20 180 m 180 180 l S",
		"20 20 m 20 180 l S",
		"100 20 m 100 180 l S",
		"180 20 m 180 180 l S",
	))

	pdfBytes := buildTestPDF([]testObj{
		{num: 1, body: []byte("<< /Type /Catalog /Pages 2 0 R >>")},
		{num: 2, body: []byte("<< /Type /Pages /Kids [3 0 R] /Count 1 >>")},
		{num: 3, body: []byte("<< /Type /Page /Parent 2 0 R /MediaBox [0 0 200 200] /Resources << /Font << /F1 5 0 R >> >> /Contents 4 0 R >>")},
		{num: 4, body: streamObj(fmt.Sprintf("<< /Length %d >>", len(content)), content)},
		{num: 5, body: []byte("<< /Type /Font /Subtype /Type1 /BaseFont /Helvetica >>")},
	})

	_, err := Extract(context.Background(), pdfBytes, WithTables(), WithTableMinRows(0))
	if err == nil {
		t.Fatal("expected error for invalid table min rows")
	}
	if !strings.Contains(err.Error(), "minimum row/column constraints must be >= 1") {
		t.Fatalf("unexpected error: %v", err)
	}
}

func TestWithTablesInvalidMinColsReturnsError(t *testing.T) {
	content := []byte(stringsJoin(
		"20 20 m 180 20 l S",
		"20 100 m 180 100 l S",
		"20 180 m 180 180 l S",
		"20 20 m 20 180 l S",
		"100 20 m 100 180 l S",
		"180 20 m 180 180 l S",
	))

	pdfBytes := buildTestPDF([]testObj{
		{num: 1, body: []byte("<< /Type /Catalog /Pages 2 0 R >>")},
		{num: 2, body: []byte("<< /Type /Pages /Kids [3 0 R] /Count 1 >>")},
		{num: 3, body: []byte("<< /Type /Page /Parent 2 0 R /MediaBox [0 0 200 200] /Resources << /Font << /F1 5 0 R >> >> /Contents 4 0 R >>")},
		{num: 4, body: streamObj(fmt.Sprintf("<< /Length %d >>", len(content)), content)},
		{num: 5, body: []byte("<< /Type /Font /Subtype /Type1 /BaseFont /Helvetica >>")},
	})

	_, err := Extract(context.Background(), pdfBytes, WithTables(), WithTableMinCols(0))
	if err == nil {
		t.Fatal("expected error for invalid table min cols")
	}
	if !strings.Contains(err.Error(), "minimum row/column constraints must be >= 1") {
		t.Fatalf("unexpected error: %v", err)
	}
}

func TestWithTablesFiltersSingleColumnCaptionLikeBox(t *testing.T) {
	content := []byte(stringsJoin(
		"20 40 m 180 40 l S",
		"20 120 m 180 120 l S",
		"20 180 m 180 180 l S",
		"20 40 m 20 180 l S",
		"180 40 m 180 180 l S",
		"BT /F1 12 Tf 30 140 Td (Figure 2: Caption text) Tj ET",
	))

	pdfBytes := buildTestPDF([]testObj{
		{num: 1, body: []byte("<< /Type /Catalog /Pages 2 0 R >>")},
		{num: 2, body: []byte("<< /Type /Pages /Kids [3 0 R] /Count 1 >>")},
		{num: 3, body: []byte("<< /Type /Page /Parent 2 0 R /MediaBox [0 0 200 200] /Resources << /Font << /F1 5 0 R >> >> /Contents 4 0 R >>")},
		{num: 4, body: streamObj(fmt.Sprintf("<< /Length %d >>", len(content)), content)},
		{num: 5, body: []byte("<< /Type /Font /Subtype /Type1 /BaseFont /Helvetica >>")},
	})

	res, err := Extract(context.Background(), pdfBytes, WithTables())
	if err != nil {
		t.Fatalf("extract failed: %v", err)
	}
	if strings.Contains(res.Text, "<table>") {
		t.Fatalf("expected caption-like 1-column box to be filtered, got %q", res.Text)
	}
}

func TestExtractWordsTextDoesNotInsertLetterSpaces(t *testing.T) {
	words := []pageWord{
		{text: "F", x0: 10, x1: 14, top: 10, bottom: 20},
		{text: "i", x0: 14.1, x1: 18, top: 10, bottom: 20},
		{text: "g", x0: 18.1, x1: 22, top: 10, bottom: 20},
		{text: "u", x0: 22.1, x1: 26, top: 10, bottom: 20},
		{text: "r", x0: 26.2, x1: 30, top: 10, bottom: 20},
		{text: "e", x0: 30.2, x1: 34, top: 10, bottom: 20},
		{text: "2:", x0: 45, x1: 50, top: 10, bottom: 20},
	}

	text := extractWordsText(words, 3)
	if text != "Figure 2:" {
		t.Fatalf("unexpected text collation: %q", text)
	}
}

func TestWithTablesNoSpacedCaptionFromPdf1(t *testing.T) {
	fixture := filepath.Join("..", "pdfs", "pdf1.pdf")
	if _, err := os.Stat(fixture); err != nil {
		t.Skip("pdf1 fixture not present")
	}

	res, err := ExtractPath(context.Background(), fixture, WithTables())
	if err != nil {
		t.Fatalf("extract failed: %v", err)
	}

	letterSpacedWordRe := regexp.MustCompile(`\b(?:[A-Za-z]\s){4,}[A-Za-z]\b`)
	if letterSpacedWordRe.MatchString(res.Text) {
		t.Fatalf("unexpected letter-spaced table text remains")
	}
	if strings.Contains(res.Text, "<table><tr><td></td></tr><tr><td>") {
		t.Fatalf("unexpected caption-like one-column table remains")
	}
}

func TestExtendEdgesToNeighborsHorizontal(t *testing.T) {
	edgesToExtend := []pageEdge{{
		objectType:  "line",
		orientation: "h",
		x0:          2,
		x1:          3,
		top:         5,
		bottom:      5,
		width:       1,
	}}
	other := []pageEdge{
		{objectType: "line", orientation: "v", x0: 1, x1: 1, top: 0, bottom: 10, height: 10},
		{objectType: "line", orientation: "v", x0: 4, x1: 4, top: 0, bottom: 10, height: 10},
		{objectType: "line", orientation: "v", x0: 6, x1: 6, top: 0, bottom: 10, height: 10},
	}

	extended := extendEdgesToNeighbors(edgesToExtend, other, "h", 0.5)
	if len(extended) != 1 {
		t.Fatalf("expected 1 extended edge, got %d", len(extended))
	}
	if extended[0].x0 != 1 || extended[0].x1 != 4 {
		t.Fatalf("unexpected horizontal extension: got x0=%v x1=%v", extended[0].x0, extended[0].x1)
	}
}

func TestExtendEdgesToNeighborsVertical(t *testing.T) {
	edgesToExtend := []pageEdge{{
		objectType:  "line",
		orientation: "v",
		x0:          5,
		x1:          5,
		top:         2,
		bottom:      3,
		height:      1,
	}}
	other := []pageEdge{
		{objectType: "line", orientation: "h", x0: 0, x1: 10, top: 1, bottom: 1, width: 10},
		{objectType: "line", orientation: "h", x0: 0, x1: 10, top: 4, bottom: 4, width: 10},
		{objectType: "line", orientation: "h", x0: 0, x1: 10, top: 6, bottom: 6, width: 10},
	}

	extended := extendEdgesToNeighbors(edgesToExtend, other, "v", 0.5)
	if len(extended) != 1 {
		t.Fatalf("expected 1 extended edge, got %d", len(extended))
	}
	if extended[0].top != 1 || extended[0].bottom != 4 {
		t.Fatalf("unexpected vertical extension: got top=%v bottom=%v", extended[0].top, extended[0].bottom)
	}
}

func TestExtendEdgesToNeighborsNoChangeWithSingleNeighbor(t *testing.T) {
	edgesToExtend := []pageEdge{{
		objectType:  "line",
		orientation: "h",
		x0:          2,
		x1:          3,
		top:         5,
		bottom:      5,
		width:       1,
	}}
	other := []pageEdge{{objectType: "line", orientation: "v", x0: 1, x1: 1, top: 0, bottom: 10, height: 10}}

	extended := extendEdgesToNeighbors(edgesToExtend, other, "h", 0.5)
	if len(extended) != 1 {
		t.Fatalf("expected 1 edge, got %d", len(extended))
	}
	if extended[0].x0 != 2 || extended[0].x1 != 3 {
		t.Fatalf("edge should stay unchanged, got x0=%v x1=%v", extended[0].x0, extended[0].x1)
	}
}

func TestFilterTablesByStructure(t *testing.T) {
	tables := [][]tableBBox{
		{
			{x0: 0, top: 0, x1: 10, bottom: 10},
			{x0: 10, top: 0, x1: 20, bottom: 10},
			{x0: 0, top: 10, x1: 10, bottom: 20},
			{x0: 10, top: 10, x1: 20, bottom: 20},
		},
		{
			{x0: 0, top: 0, x1: 10, bottom: 10},
			{x0: 10, top: 0, x1: 20, bottom: 10},
		},
		{
			{x0: 0, top: 0, x1: 10, bottom: 10},
			{x0: 0, top: 10, x1: 10, bottom: 20},
		},
	}

	filtered := filterTablesByStructure(tables, 2, 2)
	if len(filtered) != 1 {
		t.Fatalf("expected 1 table after structural filtering, got %d", len(filtered))
	}
	if len(filtered[0]) != 4 {
		t.Fatalf("expected 4-cell table to remain, got %d cells", len(filtered[0]))
	}
}

func TestFilterTablesByStructureTolerance(t *testing.T) {
	tables := [][]tableBBox{
		{
			{x0: 10.0, top: 10.0, x1: 20, bottom: 20},
			{x0: 20.0, top: 10.0004, x1: 30, bottom: 20},
			{x0: 10.0004, top: 20.0, x1: 20, bottom: 30},
			{x0: 20.0, top: 20.0004, x1: 30, bottom: 30},
		},
	}

	filtered := filterTablesByStructure(tables, 2, 2)
	if len(filtered) != 1 {
		t.Fatalf("expected tolerant structural filtering to keep table, got %d tables", len(filtered))
	}
}

func stringsJoin(lines ...string) string {
	return strings.Join(lines, "\n")
}
