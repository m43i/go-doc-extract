package chunking

import (
	"strings"
	"testing"
)

func TestSmartModeFallsBackToHeadings(t *testing.T) {
	text := "# Intro\n" + strings.Repeat("alpha ", 6) + "\n## Details\n" + strings.Repeat("beta ", 6)
	chunks := Chunk(text, Params{Mode: ModeSmart, Limit: 7})

	if len(chunks) < 2 {
		t.Fatalf("expected heading fallback chunks, got %v", chunks)
	}
}

func TestSmartModeFallsBackToSentences(t *testing.T) {
	text := "Alpha starts here. Beta continues there. Gamma closes now."
	chunks := Chunk(text, Params{Mode: ModeSmart, Limit: 4})

	if len(chunks) < 2 {
		t.Fatalf("expected sentence fallback chunks, got %v", chunks)
	}

	for _, chunk := range chunks[:len(chunks)-1] {
		if !strings.HasSuffix(strings.TrimSpace(chunk), ".") {
			t.Fatalf("expected sentence-ending split boundaries, got chunk: %q", chunk)
		}
	}
}

func TestSmartModeFallsBackToHardWordCut(t *testing.T) {
	text := strings.Repeat("word ", 20)
	chunks := Chunk(text, Params{Mode: ModeSmart, Limit: 7})

	if len(chunks) < 3 {
		t.Fatalf("expected word-level hard-cut fallback chunks, got %v", chunks)
	}
	assertChunksWithinLimit(t, chunks, 7)
}

func TestSmartModeDisableHardCut(t *testing.T) {
	text := strings.Repeat("word ", 20)
	chunks := Chunk(text, Params{
		Mode:  ModeSmart,
		Limit: 7,
		Smart: SmartParams{DisableHardCut: true},
	})

	if len(chunks) != 1 {
		t.Fatalf("expected unsplit oversized chunk when hard cut disabled, got %v", chunks)
	}
	if wordCount(chunks[0]) <= 7 {
		t.Fatalf("expected oversized chunk, got %q", chunks[0])
	}
}

func TestTableSplittingHTMLPreservesTagIntegrity(t *testing.T) {
	rows := []string{
		"## KPI Table",
		"<table class=\"metrics\">",
		"<tr><th>Metric</th><th>Value</th><th>Delta</th></tr>",
	}
	for i := 0; i < 14; i++ {
		rows = append(rows, "<tr><td>Metric "+strings.Repeat("x", 5)+"</td><td>"+strings.Repeat("9", 6)+"</td><td>+"+strings.Repeat("1", 3)+"%</td></tr>")
	}
	rows = append(rows, "</table>")

	text := strings.Join(rows, "\n")
	chunks := Chunk(text, Params{Mode: ModeSmart, Limit: 25})

	if len(chunks) < 2 {
		t.Fatalf("expected html table to split, got %d chunk(s)", len(chunks))
	}

	assertNoBrokenHTMLTableChunks(t, chunks)
}
