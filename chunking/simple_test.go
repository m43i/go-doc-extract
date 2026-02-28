package chunking

import (
	"strings"
	"testing"
)

func TestSimpleWordModeRespectsLimit(t *testing.T) {
	text := strings.Repeat("word ", 14)
	chunks := Chunk(text, Params{Mode: ModeSimple, Limit: 5})

	if len(chunks) < 3 {
		t.Fatalf("expected multiple chunks, got %v", chunks)
	}
	assertChunksWithinLimit(t, chunks, 5)
}

func TestSimpleSentenceModePrefersSentenceBoundaries(t *testing.T) {
	text := "Alpha one two. Beta one two. Gamma one two."
	chunks := Chunk(text, Params{
		Mode:  ModeSimple,
		Limit: 4,
		Simple: SimpleParams{
			Strategy: SimpleBySentence,
		},
	})

	if len(chunks) != 3 {
		t.Fatalf("expected one chunk per sentence, got %d: %v", len(chunks), chunks)
	}

	for _, chunk := range chunks {
		if !strings.HasSuffix(strings.TrimSpace(chunk), ".") {
			t.Fatalf("expected sentence-ending chunk, got %q", chunk)
		}
	}
}

func TestSimpleSentenceModeFallsBackToHardWordCut(t *testing.T) {
	text := strings.Repeat("token ", 12)
	chunks := Chunk(text, Params{
		Mode:  ModeSimple,
		Limit: 5,
		Simple: SimpleParams{
			Strategy: SimpleBySentence,
		},
	})

	if len(chunks) < 2 {
		t.Fatalf("expected hard-cut fallback chunks, got %v", chunks)
	}
	assertChunksWithinLimit(t, chunks, 5)
}
