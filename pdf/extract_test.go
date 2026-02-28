package pdf

import (
	"bytes"
	"context"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

func TestExtractText(t *testing.T) {
	content := []byte("BT /F1 12 Tf 72 100 Td (Hello World) Tj ET")
	pdfBytes := buildTestPDF([]testObj{
		{num: 1, body: []byte("<< /Type /Catalog /Pages 2 0 R >>")},
		{num: 2, body: []byte("<< /Type /Pages /Kids [3 0 R] /Count 1 >>")},
		{num: 3, body: []byte("<< /Type /Page /Parent 2 0 R /MediaBox [0 0 300 144] /Resources << /Font << /F1 5 0 R >> >> /Contents 4 0 R >>")},
		{num: 4, body: streamObj(fmt.Sprintf("<< /Length %d >>", len(content)), content)},
		{num: 5, body: []byte("<< /Type /Font /Subtype /Type1 /BaseFont /Helvetica >>")},
	})

	res, err := Extract(context.Background(), pdfBytes)
	if err != nil {
		t.Fatalf("extract failed: %v", err)
	}

	if res.Pages != 1 {
		t.Fatalf("expected 1 page, got %d", res.Pages)
	}
	if strings.TrimSpace(res.Text) != "Hello World" {
		t.Fatalf("unexpected text: %q", res.Text)
	}
	if len(res.Images) != 0 {
		t.Fatalf("expected no images, got %d", len(res.Images))
	}
}

func TestExtractWithImages(t *testing.T) {
	img := []byte{0xFF, 0xD8, 0xFF, 0xE0, 0x00, 0x10, 'J', 'F', 'I', 'F', 0x00}
	content := []byte("q 20 0 0 20 72 40 cm /Im1 Do Q\nBT /F1 12 Tf 72 100 Td (Hi) Tj ET")
	pdfBytes := buildTestPDF([]testObj{
		{num: 1, body: []byte("<< /Type /Catalog /Pages 2 0 R >>")},
		{num: 2, body: []byte("<< /Type /Pages /Kids [3 0 R] /Count 1 >>")},
		{num: 3, body: []byte("<< /Type /Page /Parent 2 0 R /MediaBox [0 0 300 144] /Resources << /Font << /F1 5 0 R >> /XObject << /Im1 6 0 R >> >> /Contents 4 0 R >>")},
		{num: 4, body: streamObj(fmt.Sprintf("<< /Length %d >>", len(content)), content)},
		{num: 5, body: []byte("<< /Type /Font /Subtype /Type1 /BaseFont /Helvetica >>")},
		{num: 6, body: streamObj(fmt.Sprintf("<< /Type /XObject /Subtype /Image /Width 1 /Height 1 /ColorSpace /DeviceRGB /BitsPerComponent 8 /Length %d >>", len(img)), img)},
	})

	res, err := Extract(context.Background(), pdfBytes, WithImages())
	if err != nil {
		t.Fatalf("extract with images failed: %v", err)
	}

	if !strings.Contains(res.Text, "Hi") {
		t.Fatalf("expected text to contain Hi, got %q", res.Text)
	}
	if !strings.Contains(res.Text, `<img id="img-1" />`) {
		t.Fatalf("expected image placeholder in text, got %q", res.Text)
	}
	if len(res.Images) != 1 {
		t.Fatalf("expected 1 image, got %d", len(res.Images))
	}
	if res.Images[0].ID != "img-1" {
		t.Fatalf("unexpected image id %q", res.Images[0].ID)
	}
	if !bytes.Equal(res.Images[0].Data, img) {
		t.Fatalf("unexpected image payload %v", res.Images[0].Data)
	}
	if res.Images[0].MimeType != "image/jpeg" {
		t.Fatalf("unexpected image mime type %q", res.Images[0].MimeType)
	}

	noImg, err := Extract(context.Background(), pdfBytes)
	if err != nil {
		t.Fatalf("extract without images failed: %v", err)
	}
	if len(noImg.Images) != 0 {
		t.Fatalf("expected no images without option, got %d", len(noImg.Images))
	}
	if strings.Contains(noImg.Text, `<img id="`) {
		t.Fatalf("did not expect image placeholders without option, got %q", noImg.Text)
	}
}

func TestExtractPath(t *testing.T) {
	content := []byte("BT /F1 12 Tf 72 100 Td (Path OK) Tj ET")
	pdfBytes := buildTestPDF([]testObj{
		{num: 1, body: []byte("<< /Type /Catalog /Pages 2 0 R >>")},
		{num: 2, body: []byte("<< /Type /Pages /Kids [3 0 R] /Count 1 >>")},
		{num: 3, body: []byte("<< /Type /Page /Parent 2 0 R /MediaBox [0 0 300 144] /Resources << /Font << /F1 5 0 R >> >> /Contents 4 0 R >>")},
		{num: 4, body: streamObj(fmt.Sprintf("<< /Length %d >>", len(content)), content)},
		{num: 5, body: []byte("<< /Type /Font /Subtype /Type1 /BaseFont /Helvetica >>")},
	})

	tmpDir := t.TempDir()
	path := filepath.Join(tmpDir, "sample.pdf")
	if err := os.WriteFile(path, pdfBytes, 0o644); err != nil {
		t.Fatalf("write temp pdf failed: %v", err)
	}

	res, err := ExtractPath(context.Background(), path)
	if err != nil {
		t.Fatalf("extract path failed: %v", err)
	}

	if !strings.Contains(res.Text, "Path OK") {
		t.Fatalf("unexpected text %q", res.Text)
	}
}

func TestExtractUsesFormFeedPageDelimiter(t *testing.T) {
	content1 := []byte("BT /F1 12 Tf 72 100 Td (Page One) Tj ET")
	content2 := []byte("BT /F1 12 Tf 72 100 Td (Page Two) Tj ET")
	pdfBytes := buildTestPDF([]testObj{
		{num: 1, body: []byte("<< /Type /Catalog /Pages 2 0 R >>")},
		{num: 2, body: []byte("<< /Type /Pages /Kids [3 0 R 4 0 R] /Count 2 >>")},
		{num: 3, body: []byte("<< /Type /Page /Parent 2 0 R /MediaBox [0 0 300 144] /Resources << /Font << /F1 7 0 R >> >> /Contents 5 0 R >>")},
		{num: 4, body: []byte("<< /Type /Page /Parent 2 0 R /MediaBox [0 0 300 144] /Resources << /Font << /F1 7 0 R >> >> /Contents 6 0 R >>")},
		{num: 5, body: streamObj(fmt.Sprintf("<< /Length %d >>", len(content1)), content1)},
		{num: 6, body: streamObj(fmt.Sprintf("<< /Length %d >>", len(content2)), content2)},
		{num: 7, body: []byte("<< /Type /Font /Subtype /Type1 /BaseFont /Helvetica >>")},
	})

	res, err := Extract(context.Background(), pdfBytes)
	if err != nil {
		t.Fatalf("extract failed: %v", err)
	}

	if res.Pages != 2 {
		t.Fatalf("expected 2 pages, got %d", res.Pages)
	}
	if !strings.Contains(res.Text, "Page One\fPage Two") {
		t.Fatalf("expected form-feed page delimiter, got %q", res.Text)
	}
}

func TestExtractHandlesTJSplitAcrossContentStreams(t *testing.T) {
	content1 := []byte("BT /F1 12 Tf 1 0 0 1 72 100 Tm [(ReferenceToken)]")
	content2 := []byte("TJ ET")
	pdfBytes := buildTestPDF([]testObj{
		{num: 1, body: []byte("<< /Type /Catalog /Pages 2 0 R >>")},
		{num: 2, body: []byte("<< /Type /Pages /Kids [3 0 R] /Count 1 >>")},
		{num: 3, body: []byte("<< /Type /Page /Parent 2 0 R /MediaBox [0 0 300 144] /Resources << /Font << /F1 7 0 R >> >> /Contents [5 0 R 6 0 R] >>")},
		{num: 5, body: streamObj(fmt.Sprintf("<< /Length %d >>", len(content1)), content1)},
		{num: 6, body: streamObj(fmt.Sprintf("<< /Length %d >>", len(content2)), content2)},
		{num: 7, body: []byte("<< /Type /Font /Subtype /Type1 /BaseFont /Helvetica >>")},
	})

	res, err := Extract(context.Background(), pdfBytes)
	if err != nil {
		t.Fatalf("extract failed: %v", err)
	}

	if !strings.Contains(res.Text, "ReferenceToken") {
		t.Fatalf("expected text split across streams to be decoded, got %q", res.Text)
	}
}

func TestExtractKeepsSubscriptOnSameLine(t *testing.T) {
	content := []byte(strings.Join([]string{
		"BT",
		"/F1 12 Tf 1 0 0 1 72 100 Tm (L) Tj",
		"/F1 8 Tf 1 0 0 1 79 98 Tm (a) Tj",
		"/F1 12 Tf 1 0 0 1 84 100 Tm ( = 68 dB(A)) Tj",
		"ET",
	}, "\n"))

	pdfBytes := buildTestPDF([]testObj{
		{num: 1, body: []byte("<< /Type /Catalog /Pages 2 0 R >>")},
		{num: 2, body: []byte("<< /Type /Pages /Kids [3 0 R] /Count 1 >>")},
		{num: 3, body: []byte("<< /Type /Page /Parent 2 0 R /MediaBox [0 0 300 144] /Resources << /Font << /F1 5 0 R >> >> /Contents 4 0 R >>")},
		{num: 4, body: streamObj(fmt.Sprintf("<< /Length %d >>", len(content)), content)},
		{num: 5, body: []byte("<< /Type /Font /Subtype /Type1 /BaseFont /Helvetica >>")},
	})

	res, err := Extract(context.Background(), pdfBytes)
	if err != nil {
		t.Fatalf("extract failed: %v", err)
	}

	if !strings.Contains(res.Text, "L_a = 68 dB(A)") {
		t.Fatalf("expected subscript to stay on same line, got %q", res.Text)
	}
}

func TestExtractFormatsSubscriptWordRuns(t *testing.T) {
	content := []byte(strings.Join([]string{
		"BT",
		"/F1 12 Tf 1 0 0 1 72 100 Tm (Hello) Tj",
		"/F1 8 Tf 1 0 0 1 101 97 Tm (lower) Tj",
		"/F1 12 Tf 1 0 0 1 128 100 Tm (world) Tj",
		"ET",
	}, "\n"))

	pdfBytes := buildTestPDF([]testObj{
		{num: 1, body: []byte("<< /Type /Catalog /Pages 2 0 R >>")},
		{num: 2, body: []byte("<< /Type /Pages /Kids [3 0 R] /Count 1 >>")},
		{num: 3, body: []byte("<< /Type /Page /Parent 2 0 R /MediaBox [0 0 300 144] /Resources << /Font << /F1 5 0 R >> >> /Contents 4 0 R >>")},
		{num: 4, body: streamObj(fmt.Sprintf("<< /Length %d >>", len(content)), content)},
		{num: 5, body: []byte("<< /Type /Font /Subtype /Type1 /BaseFont /Helvetica >>")},
	})

	plain, err := Extract(context.Background(), pdfBytes)
	if err != nil {
		t.Fatalf("extract failed: %v", err)
	}
	if !strings.Contains(plain.Text, "Hello_lower world") {
		t.Fatalf("expected subscript run in plain text, got %q", plain.Text)
	}

	md, err := Extract(context.Background(), pdfBytes, WithMarkdown())
	if err != nil {
		t.Fatalf("extract markdown failed: %v", err)
	}
	if !strings.Contains(md.Text, "Hello_lower world") {
		t.Fatalf("expected subscript run in markdown output, got %q", md.Text)
	}
}

func TestExtractFormatsSuperscriptDigits(t *testing.T) {
	content := []byte(strings.Join([]string{
		"BT",
		"/F1 12 Tf 1 0 0 1 72 100 Tm (Hello) Tj",
		"/F1 8 Tf 1 0 0 1 102 104 Tm (2) Tj",
		"/F1 12 Tf 1 0 0 1 109 100 Tm ( world) Tj",
		"ET",
	}, "\n"))

	pdfBytes := buildTestPDF([]testObj{
		{num: 1, body: []byte("<< /Type /Catalog /Pages 2 0 R >>")},
		{num: 2, body: []byte("<< /Type /Pages /Kids [3 0 R] /Count 1 >>")},
		{num: 3, body: []byte("<< /Type /Page /Parent 2 0 R /MediaBox [0 0 300 144] /Resources << /Font << /F1 5 0 R >> >> /Contents 4 0 R >>")},
		{num: 4, body: streamObj(fmt.Sprintf("<< /Length %d >>", len(content)), content)},
		{num: 5, body: []byte("<< /Type /Font /Subtype /Type1 /BaseFont /Helvetica >>")},
	})

	plain, err := Extract(context.Background(), pdfBytes)
	if err != nil {
		t.Fatalf("extract failed: %v", err)
	}
	if !strings.Contains(plain.Text, "Hello² world") {
		t.Fatalf("expected superscript digit in plain text, got %q", plain.Text)
	}

	md, err := Extract(context.Background(), pdfBytes, WithMarkdown())
	if err != nil {
		t.Fatalf("extract markdown failed: %v", err)
	}
	if !strings.Contains(md.Text, "Hello² world") {
		t.Fatalf("expected superscript digit in markdown output, got %q", md.Text)
	}
}

func TestExtractDoesNotFormatUnshiftedSmallTextAsScript(t *testing.T) {
	content := []byte(strings.Join([]string{
		"BT",
		"/F1 12 Tf 1 0 0 1 72 100 Tm (Alpha) Tj",
		"/F1 8 Tf 1 0 0 1 110 100 Tm (beta) Tj",
		"ET",
	}, "\n"))

	pdfBytes := buildTestPDF([]testObj{
		{num: 1, body: []byte("<< /Type /Catalog /Pages 2 0 R >>")},
		{num: 2, body: []byte("<< /Type /Pages /Kids [3 0 R] /Count 1 >>")},
		{num: 3, body: []byte("<< /Type /Page /Parent 2 0 R /MediaBox [0 0 300 144] /Resources << /Font << /F1 5 0 R >> >> /Contents 4 0 R >>")},
		{num: 4, body: streamObj(fmt.Sprintf("<< /Length %d >>", len(content)), content)},
		{num: 5, body: []byte("<< /Type /Font /Subtype /Type1 /BaseFont /Helvetica >>")},
	})

	res, err := Extract(context.Background(), pdfBytes)
	if err != nil {
		t.Fatalf("extract failed: %v", err)
	}
	if strings.Contains(res.Text, "_beta") {
		t.Fatalf("expected no subscript formatting for unshifted text, got %q", res.Text)
	}
	if strings.Contains(res.Text, "ᵇ") {
		t.Fatalf("expected no superscript formatting for unshifted text, got %q", res.Text)
	}
}

func TestExtractNoIsolatedSuperscriptMarkers(t *testing.T) {
	fixture := filepath.Join("..", "pdfs", "pdf1.pdf")
	if _, err := os.Stat(fixture); err != nil {
		t.Skip("pdf1 fixture not present")
	}

	res, err := ExtractPath(context.Background(), fixture)
	if err != nil {
		t.Fatalf("extract failed: %v", err)
	}

	isolatedMarkerRe := regexp.MustCompile(`\n\d+\n\p{L}{3,}`)
	if isolatedMarkerRe.MatchString(res.Text) {
		t.Fatalf("unexpected isolated superscript marker before word text")
	}
	mergedMarkerRe := regexp.MustCompile(`\n\d+\s+\p{L}{3,}`)
	if !mergedMarkerRe.MatchString(res.Text) {
		t.Fatalf("expected at least one merged marker+word sequence")
	}
}

func TestExtractWithMarkdownHeadingFromFontSize(t *testing.T) {
	content := []byte(strings.Join([]string{
		"BT",
		"/F1 24 Tf 1 0 0 1 72 700 Tm (Executive Summary) Tj",
		"/F1 12 Tf 1 0 0 1 72 670 Tm (This is the first body sentence.) Tj",
		"ET",
	}, "\n"))

	pdfBytes := buildTestPDF([]testObj{
		{num: 1, body: []byte("<< /Type /Catalog /Pages 2 0 R >>")},
		{num: 2, body: []byte("<< /Type /Pages /Kids [3 0 R] /Count 1 >>")},
		{num: 3, body: []byte("<< /Type /Page /Parent 2 0 R /MediaBox [0 0 612 792] /Resources << /Font << /F1 5 0 R >> >> /Contents 4 0 R >>")},
		{num: 4, body: streamObj(fmt.Sprintf("<< /Length %d >>", len(content)), content)},
		{num: 5, body: []byte("<< /Type /Font /Subtype /Type1 /BaseFont /Helvetica-Bold >>")},
	})

	res, err := Extract(context.Background(), pdfBytes, WithMarkdown())
	if err != nil {
		t.Fatalf("extract failed: %v", err)
	}

	if !strings.Contains(res.Text, "# Executive Summary") {
		t.Fatalf("expected markdown heading from larger font size, got %q", res.Text)
	}
	if !strings.Contains(res.Text, "This is the first body sentence.") {
		t.Fatalf("expected body text in markdown output, got %q", res.Text)
	}
}

func TestExtractWithMarkdownBoldFromFontWeight(t *testing.T) {
	content := []byte(strings.Join([]string{
		"BT",
		"/F2 12 Tf 1 0 0 1 72 700 Tm (Important Notice) Tj",
		"/F1 12 Tf 1 0 0 1 72 670 Tm (This body text keeps the same font size.) Tj",
		"ET",
	}, "\n"))

	pdfBytes := buildTestPDF([]testObj{
		{num: 1, body: []byte("<< /Type /Catalog /Pages 2 0 R >>")},
		{num: 2, body: []byte("<< /Type /Pages /Kids [3 0 R] /Count 1 >>")},
		{num: 3, body: []byte("<< /Type /Page /Parent 2 0 R /MediaBox [0 0 612 792] /Resources << /Font << /F1 5 0 R /F2 6 0 R >> >> /Contents 4 0 R >>")},
		{num: 4, body: streamObj(fmt.Sprintf("<< /Length %d >>", len(content)), content)},
		{num: 5, body: []byte("<< /Type /Font /Subtype /Type1 /BaseFont /Helvetica >>")},
		{num: 6, body: []byte("<< /Type /Font /Subtype /Type1 /BaseFont /Helvetica-Bold >>")},
	})

	res, err := Extract(context.Background(), pdfBytes, WithMarkdown())
	if err != nil {
		t.Fatalf("extract failed: %v", err)
	}

	if !strings.Contains(res.Text, "**Important Notice**") {
		t.Fatalf("expected markdown bold text from heavier font weight, got %q", res.Text)
	}
	if !strings.Contains(res.Text, "This body text keeps the same font size.") {
		t.Fatalf("expected body text in markdown output, got %q", res.Text)
	}
}

func TestExtractWithMarkdownNumberedSectionHeadings(t *testing.T) {
	content := []byte(strings.Join([]string{
		"BT",
		"/F1 14 Tf 1 0 0 1 72 700 Tm (1  Overview) Tj",
		"/F1 12 Tf 1 0 0 1 72 675 Tm (1.1  Context Details) Tj",
		"/F1 11 Tf 1 0 0 1 72 652 Tm (This section contains placeholder body text for tests.) Tj",
		"ET",
	}, "\n"))

	pdfBytes := buildTestPDF([]testObj{
		{num: 1, body: []byte("<< /Type /Catalog /Pages 2 0 R >>")},
		{num: 2, body: []byte("<< /Type /Pages /Kids [3 0 R] /Count 1 >>")},
		{num: 3, body: []byte("<< /Type /Page /Parent 2 0 R /MediaBox [0 0 612 792] /Resources << /Font << /F1 5 0 R >> >> /Contents 4 0 R >>")},
		{num: 4, body: streamObj(fmt.Sprintf("<< /Length %d >>", len(content)), content)},
		{num: 5, body: []byte("<< /Type /Font /Subtype /Type1 /BaseFont /Helvetica >>")},
	})

	res, err := Extract(context.Background(), pdfBytes, WithMarkdown())
	if err != nil {
		t.Fatalf("extract failed: %v", err)
	}

	if !strings.Contains(res.Text, "# 1  Overview") {
		t.Fatalf("expected numbered H1 heading in markdown output, got %q", res.Text)
	}
	if !strings.Contains(res.Text, "## 1.1  Context Details") {
		t.Fatalf("expected numbered H2 heading in markdown output, got %q", res.Text)
	}
	if !strings.Contains(res.Text, "placeholder body text") {
		t.Fatalf("expected body text in markdown output, got %q", res.Text)
	}
}

func TestExtractWithMarkdownHeadingTierClustering(t *testing.T) {
	content := []byte(strings.Join([]string{
		"BT",
		"/F1 24 Tf 1 0 0 1 72 720 Tm (Document Title) Tj",
		"/F1 18 Tf 1 0 0 1 72 690 Tm (Section One) Tj",
		"/F1 14 Tf 1 0 0 1 72 665 Tm (Subsection Alpha) Tj",
		"/F1 11 Tf 1 0 0 1 72 640 Tm (This is the body text line with enough words to define the dominant paragraph style.) Tj",
		"ET",
	}, "\n"))

	pdfBytes := buildTestPDF([]testObj{
		{num: 1, body: []byte("<< /Type /Catalog /Pages 2 0 R >>")},
		{num: 2, body: []byte("<< /Type /Pages /Kids [3 0 R] /Count 1 >>")},
		{num: 3, body: []byte("<< /Type /Page /Parent 2 0 R /MediaBox [0 0 612 792] /Resources << /Font << /F1 5 0 R >> >> /Contents 4 0 R >>")},
		{num: 4, body: streamObj(fmt.Sprintf("<< /Length %d >>", len(content)), content)},
		{num: 5, body: []byte("<< /Type /Font /Subtype /Type1 /BaseFont /Helvetica >>")},
	})

	res, err := Extract(context.Background(), pdfBytes, WithMarkdown())
	if err != nil {
		t.Fatalf("extract failed: %v", err)
	}

	if !strings.Contains(res.Text, "# Document Title") {
		t.Fatalf("expected tiered H1 markdown heading, got %q", res.Text)
	}
	if !strings.Contains(res.Text, "## Section One") {
		t.Fatalf("expected tiered H2 markdown heading, got %q", res.Text)
	}
	if !strings.Contains(res.Text, "### Subsection Alpha") {
		t.Fatalf("expected tiered H3 markdown heading, got %q", res.Text)
	}
	if !strings.Contains(res.Text, "dominant paragraph style") {
		t.Fatalf("expected body text to remain plain paragraph text, got %q", res.Text)
	}
}

func TestExtractWithMarkdownBodyFontWeightedByCharacters(t *testing.T) {
	content := []byte(strings.Join([]string{
		"BT",
		"/F1 18 Tf 1 0 0 1 72 720 Tm (Intro) Tj",
		"/F1 18 Tf 1 0 0 1 72 694 Tm (Scope) Tj",
		"/F1 18 Tf 1 0 0 1 72 668 Tm (Risks) Tj",
		"/F1 11 Tf 1 0 0 1 72 642 Tm (This extended paragraph sentence intentionally carries much more text so body size detection is character weighted.) Tj",
		"ET",
	}, "\n"))

	pdfBytes := buildTestPDF([]testObj{
		{num: 1, body: []byte("<< /Type /Catalog /Pages 2 0 R >>")},
		{num: 2, body: []byte("<< /Type /Pages /Kids [3 0 R] /Count 1 >>")},
		{num: 3, body: []byte("<< /Type /Page /Parent 2 0 R /MediaBox [0 0 612 792] /Resources << /Font << /F1 5 0 R >> >> /Contents 4 0 R >>")},
		{num: 4, body: streamObj(fmt.Sprintf("<< /Length %d >>", len(content)), content)},
		{num: 5, body: []byte("<< /Type /Font /Subtype /Type1 /BaseFont /Helvetica >>")},
	})

	res, err := Extract(context.Background(), pdfBytes, WithMarkdown())
	if err != nil {
		t.Fatalf("extract failed: %v", err)
	}

	if !strings.Contains(res.Text, "# Intro") {
		t.Fatalf("expected larger short title to be promoted to heading, got %q", res.Text)
	}
	if strings.Contains(res.Text, "# This extended paragraph sentence") {
		t.Fatalf("expected long body text to stay non-heading, got %q", res.Text)
	}
}

func TestExtractWithMarkdownMergesWrappedHeadingLines(t *testing.T) {
	content := []byte(strings.Join([]string{
		"BT",
		"/F1 20 Tf 1 0 0 1 72 700 Tm (Corporate Sustainability) Tj",
		"/F1 20 Tf 1 0 0 1 72 676 Tm (Report 2026) Tj",
		"/F1 11 Tf 1 0 0 1 72 652 Tm (Body copy starts here and continues in regular text.) Tj",
		"ET",
	}, "\n"))

	pdfBytes := buildTestPDF([]testObj{
		{num: 1, body: []byte("<< /Type /Catalog /Pages 2 0 R >>")},
		{num: 2, body: []byte("<< /Type /Pages /Kids [3 0 R] /Count 1 >>")},
		{num: 3, body: []byte("<< /Type /Page /Parent 2 0 R /MediaBox [0 0 612 792] /Resources << /Font << /F1 5 0 R >> >> /Contents 4 0 R >>")},
		{num: 4, body: streamObj(fmt.Sprintf("<< /Length %d >>", len(content)), content)},
		{num: 5, body: []byte("<< /Type /Font /Subtype /Type1 /BaseFont /Helvetica-Bold >>")},
	})

	res, err := Extract(context.Background(), pdfBytes, WithMarkdown())
	if err != nil {
		t.Fatalf("extract failed: %v", err)
	}

	if !strings.Contains(res.Text, "# Corporate Sustainability Report 2026") {
		t.Fatalf("expected wrapped heading lines to merge into one markdown heading, got %q", res.Text)
	}
	if !strings.Contains(res.Text, "Body copy starts here") {
		t.Fatalf("expected body paragraph text after heading, got %q", res.Text)
	}
}

func TestExtractWithMarkdownNumberedHeadingsFromFixture(t *testing.T) {
	fixture := filepath.Join("..", "pdf1.pdf")
	if _, err := os.Stat(fixture); err != nil {
		t.Skip("pdf1 fixture not present")
	}

	res, err := ExtractPath(context.Background(), fixture, WithMarkdown())
	if err != nil {
		t.Fatalf("extract failed: %v", err)
	}

	h1NumberedRe := regexp.MustCompile(`(?m)^#\s+\d+(?:\.\d+)*\s+.+$`)
	if !h1NumberedRe.MatchString(res.Text) {
		t.Fatalf("expected numbered markdown heading in output, got excerpt %q", clipString(res.Text, 600))
	}
	h2NumberedRe := regexp.MustCompile(`(?m)^##\s+\d+\.\d+(?:\.\d+)*\s+.+$`)
	if !h2NumberedRe.MatchString(res.Text) {
		t.Fatalf("expected numbered markdown subheading in output, got excerpt %q", clipString(res.Text, 600))
	}
}

func TestExtractWithMarkdownSkipsTOCEntryLines(t *testing.T) {
	content := []byte(strings.Join([]string{
		"BT",
		"/F1 18 Tf 1 0 0 1 72 720 Tm (Table of Contents) Tj",
		"/F1 12 Tf 1 0 0 1 72 690 Tm (4 References ................................ 19) Tj",
		"/F1 12 Tf 1 0 0 1 72 668 Tm (5 Appendix .................................. 22) Tj",
		"/F1 11 Tf 1 0 0 1 72 640 Tm (Body text paragraph line for baseline sizing.) Tj",
		"ET",
	}, "\n"))

	pdfBytes := buildTestPDF([]testObj{
		{num: 1, body: []byte("<< /Type /Catalog /Pages 2 0 R >>")},
		{num: 2, body: []byte("<< /Type /Pages /Kids [3 0 R] /Count 1 >>")},
		{num: 3, body: []byte("<< /Type /Page /Parent 2 0 R /MediaBox [0 0 612 792] /Resources << /Font << /F1 5 0 R >> >> /Contents 4 0 R >>")},
		{num: 4, body: streamObj(fmt.Sprintf("<< /Length %d >>", len(content)), content)},
		{num: 5, body: []byte("<< /Type /Font /Subtype /Type1 /BaseFont /Helvetica >>")},
	})

	res, err := Extract(context.Background(), pdfBytes, WithMarkdown())
	if err != nil {
		t.Fatalf("extract failed: %v", err)
	}

	if !strings.Contains(res.Text, "# Table of Contents") {
		t.Fatalf("expected title heading in markdown output, got %q", res.Text)
	}
	if strings.Contains(res.Text, "# 4 References") || strings.Contains(res.Text, "## 4 References") {
		t.Fatalf("expected toc entry to stay non-heading, got %q", res.Text)
	}
	if strings.Contains(res.Text, "# 5 Appendix") || strings.Contains(res.Text, "## 5 Appendix") {
		t.Fatalf("expected toc entry to stay non-heading, got %q", res.Text)
	}
}

func clipString(s string, max int) string {
	s = strings.TrimSpace(s)
	if len(s) <= max {
		return s
	}
	return s[:max] + "..."
}

func TestExtractCompressesTripleNewlines(t *testing.T) {
	content := []byte("BT /F1 12 Tf 72 100 Td (Line1\\n\\n\\n\\nLine2) Tj ET")
	pdfBytes := buildTestPDF([]testObj{
		{num: 1, body: []byte("<< /Type /Catalog /Pages 2 0 R >>")},
		{num: 2, body: []byte("<< /Type /Pages /Kids [3 0 R] /Count 1 >>")},
		{num: 3, body: []byte("<< /Type /Page /Parent 2 0 R /MediaBox [0 0 300 144] /Resources << /Font << /F1 5 0 R >> >> /Contents 4 0 R >>")},
		{num: 4, body: streamObj(fmt.Sprintf("<< /Length %d >>", len(content)), content)},
		{num: 5, body: []byte("<< /Type /Font /Subtype /Type1 /BaseFont /Helvetica >>")},
	})

	res, err := Extract(context.Background(), pdfBytes)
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

func TestExtractWithMathRegions(t *testing.T) {
	content := []byte("BT /F1 12 Tf 72 100 Td (lim_(x->0) sin(x)/x) Tj ET")
	pdfBytes := buildTestPDF([]testObj{
		{num: 1, body: []byte("<< /Type /Catalog /Pages 2 0 R >>")},
		{num: 2, body: []byte("<< /Type /Pages /Kids [3 0 R] /Count 1 >>")},
		{num: 3, body: []byte("<< /Type /Page /Parent 2 0 R /MediaBox [0 0 300 144] /Resources << /Font << /F1 5 0 R >> >> /Contents 4 0 R >>")},
		{num: 4, body: streamObj(fmt.Sprintf("<< /Length %d >>", len(content)), content)},
		{num: 5, body: []byte("<< /Type /Font /Subtype /Type1 /BaseFont /Helvetica >>")},
	})

	res, err := Extract(context.Background(), pdfBytes, WithMath())
	if err != nil {
		t.Fatalf("extract with math failed: %v", err)
	}

	if !strings.Contains(res.Text, `<math id="math-1" />`) {
		t.Fatalf("expected math placeholder in text, got %q", res.Text)
	}
	if len(res.Math) != 1 {
		t.Fatalf("expected one math region, got %d", len(res.Math))
	}
	if res.Math[0].ID != "math-1" {
		t.Fatalf("unexpected math id %q", res.Math[0].ID)
	}
	if !bytes.Contains(res.Math[0].Data, []byte("<svg")) {
		t.Fatalf("expected svg payload for math section")
	}

	withoutMath, err := Extract(context.Background(), pdfBytes)
	if err != nil {
		t.Fatalf("extract without math failed: %v", err)
	}
	if strings.Contains(withoutMath.Text, `<math id="`) {
		t.Fatalf("did not expect math placeholder without WithMath, got %q", withoutMath.Text)
	}
	if len(withoutMath.Math) != 0 {
		t.Fatalf("did not expect math payload without WithMath, got %d", len(withoutMath.Math))
	}
}

func TestExtractWithMathSkipsSimplePowerEquation(t *testing.T) {
	content := []byte("BT /F1 12 Tf 72 100 Td (x^2 + y^2 = z^2) Tj ET")
	pdfBytes := buildTestPDF([]testObj{
		{num: 1, body: []byte("<< /Type /Catalog /Pages 2 0 R >>")},
		{num: 2, body: []byte("<< /Type /Pages /Kids [3 0 R] /Count 1 >>")},
		{num: 3, body: []byte("<< /Type /Page /Parent 2 0 R /MediaBox [0 0 300 144] /Resources << /Font << /F1 5 0 R >> >> /Contents 4 0 R >>")},
		{num: 4, body: streamObj(fmt.Sprintf("<< /Length %d >>", len(content)), content)},
		{num: 5, body: []byte("<< /Type /Font /Subtype /Type1 /BaseFont /Helvetica >>")},
	})

	res, err := Extract(context.Background(), pdfBytes, WithMath())
	if err != nil {
		t.Fatalf("extract with math failed: %v", err)
	}
	if strings.Contains(res.Text, `<math id="`) {
		t.Fatalf("expected no math placeholder for simple equation, got %q", res.Text)
	}
	if len(res.Math) != 0 {
		t.Fatalf("expected no math payload for simple equation, got %d", len(res.Math))
	}
}

func TestTokensToMarkdownDoesNotPromoteInlinePlaceholderToHeading(t *testing.T) {
	tokens := []layoutToken{
		{text: "7", x0: 72, x1: 76, top: 90, bottom: 102, fontSize: 11},
		{text: `<math id="math-3" />`, x0: 80, x1: 152, top: 90, bottom: 102, fontSize: 11},
	}

	out := tokensToMarkdown(tokens)
	if strings.HasPrefix(strings.TrimSpace(out), "#") {
		t.Fatalf("expected inline placeholder line to stay non-heading, got %q", out)
	}
	if !strings.Contains(out, `7 <math id="math-3" />`) {
		t.Fatalf("expected line content to be preserved, got %q", out)
	}
}

func TestRenderPDFTextLineFormatsLeadingSuperscriptDigit(t *testing.T) {
	tokens := []layoutToken{
		{text: "7", x0: 72, x1: 75, top: 91, bottom: 98, fontSize: 8},
		{text: "Reference", x0: 75.8, x1: 120, top: 90, bottom: 102, fontSize: 11},
	}

	out := renderPDFTextLine(tokens)
	if strings.Contains(out, "^7") || strings.Contains(out, "^(7)") {
		t.Fatalf("expected superscript unicode output, got %q", out)
	}
	if !strings.Contains(out, "⁷") {
		t.Fatalf("expected superscript 7 in output, got %q", out)
	}
}

func TestRenderPDFTextLineInsertsSpacesForModerateTokenGaps(t *testing.T) {
	tokens := []layoutToken{
		{text: "Harbor", x0: 72, x1: 101, top: 90, bottom: 102, fontSize: 11},
		{text: "traffic", x0: 103.5, x1: 133, top: 90, bottom: 102, fontSize: 11},
		{text: "grows", x0: 135.5, x1: 158, top: 90, bottom: 102, fontSize: 11},
	}

	out := renderPDFTextLine(tokens)
	if out != "Harbor traffic grows" {
		t.Fatalf("expected spaces to be inserted for moderate gaps, got %q", out)
	}
}

func TestRenderPDFTextLineKeepsPunctuationAttachedAcrossGap(t *testing.T) {
	tokens := []layoutToken{
		{text: "Noise", x0: 72, x1: 95, top: 90, bottom: 102, fontSize: 11},
		{text: ":", x0: 96.5, x1: 97.5, top: 90, bottom: 102, fontSize: 11},
		{text: "level", x0: 100, x1: 122, top: 90, bottom: 102, fontSize: 11},
	}

	out := renderPDFTextLine(tokens)
	if out != "Noise: level" {
		t.Fatalf("expected colon to stay attached to previous word, got %q", out)
	}
}

func TestRenderPDFTextLineHandlesCompoundWords(t *testing.T) {
	tokens := []layoutToken{
		{text: "The", x0: 72, x1: 86, top: 100, bottom: 112, fontSize: 10},
		{text: "restricted", x0: 88.5, x1: 153, top: 100, bottom: 112, fontSize: 10},
		{text: "areas", x0: 155.5, x1: 193, top: 100, bottom: 112, fontSize: 10},
		{text: "apply", x0: 196, x1: 224, top: 100, bottom: 112, fontSize: 10},
	}

	out := renderPDFTextLine(tokens)
	if out != "The restricted areas apply" {
		t.Fatalf("expected spaces between words, got %q", out)
	}
}

func TestRenderPDFTextLinePreservesNarrowGapsWithinWords(t *testing.T) {
	tokens := []layoutToken{
		{text: "news", x0: 72, x1: 82, top: 100, bottom: 112, fontSize: 10},
		{text: "paper", x0: 83.5, x1: 109, top: 100, bottom: 112, fontSize: 10},
		{text: "s", x0: 110.5, x1: 114, top: 100, bottom: 112, fontSize: 10},
	}

	out := renderPDFTextLine(tokens)
	if out != "newspapers" {
		t.Fatalf("expected no spaces within compound word, got %q", out)
	}
}

func TestRenderPDFTextLineSpacesAfterCommaAndBeforeParens(t *testing.T) {
	tokens := []layoutToken{
		{text: "active,", x0: 72, x1: 108, top: 100, bottom: 112, fontSize: 10},
		{text: "unless", x0: 111, x1: 141, top: 100, bottom: 112, fontSize: 10},
		{text: "the", x0: 144, x1: 158, top: 100, bottom: 112, fontSize: 10},
		{text: "(passive)", x0: 161, x1: 205, top: 100, bottom: 112, fontSize: 10},
	}

	out := renderPDFTextLine(tokens)
	if out != "active, unless the (passive)" {
		t.Fatalf("expected space after comma and before parens, got %q", out)
	}
}

func TestRenderPDFTextLinePreservesTokenEdgeWhitespace(t *testing.T) {
	tokens := []layoutToken{
		{text: "for ", x0: 267.30, x1: 285.71, top: 100, bottom: 112, fontSize: 11.04},
		{text: "night ", x0: 285.77, x1: 331.56, top: 100, bottom: 112, fontSize: 11.04},
		{text: "use", x0: 331.47, x1: 367.54, top: 100, bottom: 112, fontSize: 11.04},
	}

	out := renderPDFTextLine(tokens)
	if out != "for night use" {
		t.Fatalf("expected token edge whitespace to be preserved, got %q", out)
	}
}

func TestTokensToWordsMergesAdjacentGlyphs(t *testing.T) {
	tokens := []layoutToken{
		{text: "A", x0: 10, x1: 14, top: 10, bottom: 20},
		{text: "b", x0: 14.2, x1: 18, top: 10, bottom: 20},
		{text: " ", x0: 18.1, x1: 19, top: 10, bottom: 20},
		{text: "C", x0: 21.5, x1: 26, top: 10, bottom: 20},
	}

	words := tokensToWords(tokens)
	if len(words) != 2 {
		t.Fatalf("expected 2 words, got %d (%+v)", len(words), words)
	}
	if words[0].text != "Ab" || words[1].text != "C" {
		t.Fatalf("unexpected words: %q, %q", words[0].text, words[1].text)
	}
}

type testObj struct {
	num  int
	body []byte
}

func buildTestPDF(objs []testObj) []byte {
	var buf bytes.Buffer
	buf.WriteString("%PDF-1.4\n")

	maxNum := 0
	for _, obj := range objs {
		if obj.num > maxNum {
			maxNum = obj.num
		}
	}

	offsets := map[int]int{}
	for _, obj := range objs {
		offsets[obj.num] = buf.Len()
		fmt.Fprintf(&buf, "%d 0 obj\n", obj.num)
		buf.Write(obj.body)
		if len(obj.body) == 0 || obj.body[len(obj.body)-1] != '\n' {
			buf.WriteByte('\n')
		}
		buf.WriteString("endobj\n")
	}

	xrefOffset := buf.Len()
	fmt.Fprintf(&buf, "xref\n0 %d\n", maxNum+1)
	buf.WriteString("0000000000 65535 f \n")
	for i := 1; i <= maxNum; i++ {
		if off, ok := offsets[i]; ok {
			fmt.Fprintf(&buf, "%010d 00000 n \n", off)
		} else {
			buf.WriteString("0000000000 00000 f \n")
		}
	}

	fmt.Fprintf(&buf, "trailer\n<< /Size %d /Root 1 0 R >>\n", maxNum+1)
	fmt.Fprintf(&buf, "startxref\n%d\n%%%%EOF\n", xrefOffset)
	return buf.Bytes()
}

func streamObj(dict string, payload []byte) []byte {
	var b bytes.Buffer
	b.WriteString(dict)
	b.WriteString("\nstream\n")
	b.Write(payload)
	b.WriteString("\nendstream")
	return b.Bytes()
}
