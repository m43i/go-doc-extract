package chunking

import (
	"reflect"
	"strings"
	"testing"
)

func TestChunkEmptyText(t *testing.T) {
	chunks := Chunk("  \n\t  ", Params{})
	if len(chunks) != 0 {
		t.Fatalf("expected no chunks for empty input, got %v", chunks)
	}
}

func TestDefaultSmartSignalsOrder(t *testing.T) {
	signals := DefaultSmartSignals()
	if len(signals) != 3 {
		t.Fatalf("expected 3 default levels, got %d", len(signals))
	}

	want := []string{
		SignalDoubleEmptyLine,
		SignalMarkdownHeading,
		SignalSentenceEnd,
	}

	for i := range want {
		if signals[i].Name != want[i] {
			t.Fatalf("unexpected signal at level %d: want %q, got %q", i+1, want[i], signals[i].Name)
		}
	}
}

func TestCustomChunkerOverridesBuiltInModes(t *testing.T) {
	called := false
	chunks := Chunk("some text", Params{
		Mode:  ModeSmart,
		Limit: 5,
		CustomChunker: func(text string, params Params) []string {
			called = true
			if text != "some text" {
				t.Fatalf("unexpected text passed to custom chunker: %q", text)
			}
			if params.Limit != 5 {
				t.Fatalf("unexpected normalized limit in custom chunker: %d", params.Limit)
			}
			return []string{"a", "b"}
		},
	})

	if !called {
		t.Fatal("expected custom chunker to be called")
	}
	if !reflect.DeepEqual(chunks, []string{"a", "b"}) {
		t.Fatalf("unexpected custom chunker output: %v", chunks)
	}
}

func TestLimitCanFallbackToDeprecatedLimitersField(t *testing.T) {
	chunks := Chunk(strings.Repeat("word ", 12), Params{
		Mode:     ModeSimple,
		Limiters: Limiters{MaxLength: 4},
	})

	assertChunksWithinLimit(t, chunks, 4)
}
