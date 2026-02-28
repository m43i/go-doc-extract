package chunking

import (
	"reflect"
	"strings"
	"testing"
)

func TestSentenceSplitKeepsInlineAbbreviation(t *testing.T) {
	text := "This is e.g. important. Continue afterward."
	parts := splitBySentenceEndings(text, []string{".", "!", "?"})

	want := []string{
		"This is e.g. important. ",
		"Continue afterward.",
	}

	if !reflect.DeepEqual(parts, want) {
		t.Fatalf("unexpected abbreviation handling:\nwant: %v\n got: %v", want, parts)
	}
}

func TestApplyHardLimitRespectsWordCount(t *testing.T) {
	parts := applyHardLimit(strings.Repeat("word ", 11), 4)
	if len(parts) < 3 {
		t.Fatalf("expected multiple hard-limit chunks, got %v", parts)
	}
	assertChunksWithinLimit(t, parts, 4)
}

func assertNoBrokenHTMLTableChunks(t *testing.T, chunks []string) {
	t.Helper()
	for i, chunk := range chunks {
		if strings.Count(chunk, "<table") != 1 || strings.Count(chunk, "</table>") != 1 {
			t.Fatalf("expected exactly one table wrapper in chunk %d: %q", i, chunk)
		}
		if strings.Count(chunk, "<tr") != strings.Count(chunk, "</tr>") {
			t.Fatalf("unbalanced tr tags in chunk %d: %q", i, chunk)
		}
		if strings.Count(chunk, "<td") != strings.Count(chunk, "</td>") {
			t.Fatalf("unbalanced td tags in chunk %d: %q", i, chunk)
		}
		if strings.Count(chunk, "<th") != strings.Count(chunk, "</th>") {
			t.Fatalf("unbalanced th tags in chunk %d: %q", i, chunk)
		}
	}
}

func assertChunksWithinLimit(t *testing.T, chunks []string, limit int) {
	t.Helper()
	for i, chunk := range chunks {
		if got := wordCount(chunk); got > limit {
			t.Fatalf("chunk %d exceeds limit: %d > %d (%q)", i, got, limit, chunk)
		}
	}
}
