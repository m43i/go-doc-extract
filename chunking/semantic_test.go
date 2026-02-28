package chunking

import (
	"strings"
	"testing"
)

func TestSemanticModeSplitsByDoubleEmptyAndHeadings(t *testing.T) {
	text := strings.Join([]string{
		"alpha alpha alpha alpha alpha",
		"",
		"",
		"# Intro",
		"beta beta beta beta beta",
		"## Details",
		"gamma gamma gamma gamma gamma",
	}, "\n")

	chunks := Chunk(text, Params{Mode: ModeSemantic, Limit: 6})

	if len(chunks) < 3 {
		t.Fatalf("expected semantic splits on paragraph and headings, got %v", chunks)
	}

	hasIntro := false
	hasDetails := false
	for _, chunk := range chunks {
		if strings.Contains(chunk, "# Intro") {
			hasIntro = true
		}
		if strings.Contains(chunk, "## Details") {
			hasDetails = true
		}
	}

	if !hasIntro || !hasDetails {
		t.Fatalf("expected heading boundaries preserved, got %v", chunks)
	}
}
