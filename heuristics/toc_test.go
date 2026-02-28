package heuristics

import (
	"strconv"
	"strings"
	"testing"
)

func TestApplyHeuristicsTOCRejectsNumberedChecklist(t *testing.T) {
	text := strings.Join([]string{
		"Contents",
		"1 Install dependencies",
		"2 Configure settings",
		"3 Run the service",
		"4 Deploy",
		"",
		"Installation",
		"Use your package manager to install dependencies.",
	}, "\n")

	out := ApplyHeuristics(text, WithTableOfContents())
	if strings.Contains(out, "<doc-toc>") {
		t.Fatalf("expected checklist to stay unwrapped, got %q", out)
	}
}

func TestApplyHeuristicsTOCWithoutHeadingWhenStructureIsStrong(t *testing.T) {
	text := strings.Join([]string{
		"1 Introduction ........ 1",
		"2 Installation ........ 3",
		"3 API Reference ....... 8",
		"4 Configuration ....... 12",
		"5 Deployment .......... 20",
		"6 Troubleshooting ..... 27",
		"",
		"Introduction",
		"This is chapter one.",
	}, "\n")

	out := ApplyHeuristics(text, WithTableOfContents())
	if !strings.Contains(out, "<doc-toc>1 Introduction ........ 1\n2 Installation ........ 3\n3 API Reference ....... 8\n4 Configuration ....... 12\n5 Deployment .......... 20\n6 Troubleshooting ..... 27</doc-toc>") {
		t.Fatalf("expected wrapped heading-less toc block, got %q", out)
	}
}

func TestApplyHeuristicsTOCRejectsWhenBodyTitlesDoNotMatch(t *testing.T) {
	lines := []string{
		"Table of Contents",
		"1 Introduction ........ 1",
		"2 Installation ........ 3",
		"3 API Reference ....... 8",
		"4 Configuration ....... 12",
		"5 Troubleshooting ..... 27",
		"",
		"Overview",
		"This paragraph explains background details.",
		"Setup Guide",
		"This paragraph explains background details.",
		"Runtime",
		"This paragraph explains background details.",
		"Monitoring",
		"This paragraph explains background details.",
		"Appendices",
		"This paragraph explains background details.",
		"Credits",
		"This paragraph explains background details.",
	}

	for i := 0; i < 30; i++ {
		lines = append(lines, "Body line "+strconv.Itoa(i+1)+" with running narrative and punctuation.")
	}

	text := strings.Join(lines, "\n")
	out := ApplyHeuristics(text, WithTableOfContents())
	if strings.Contains(out, "<doc-toc>") {
		t.Fatalf("expected toc candidate to be rejected by body verification, got %q", out)
	}
}

func TestApplyHeuristicsTOCMixedRomanAndArabicPages(t *testing.T) {
	text := strings.Join([]string{
		"Table of Contents",
		"Preface .............. iv",
		"Acknowledgements ..... vi",
		"1 Introduction ....... 1",
		"2 Methods ............ 5",
		"",
		"Preface",
		"Front matter text.",
	}, "\n")

	out := ApplyHeuristics(text, WithTableOfContents())
	if !strings.Contains(out, "<doc-toc>Table of Contents\nPreface .............. iv\nAcknowledgements ..... vi\n1 Introduction ....... 1\n2 Methods ............ 5</doc-toc>") {
		t.Fatalf("expected mixed roman/arabic toc block, got %q", out)
	}
}

func TestApplyHeuristicsTOCWhitespaceAndTabs(t *testing.T) {
	text := strings.Join([]string{
		"   Table   of   Contents:   ",
		"\t1   Introduction\t\t1",
		"  2  Installation      3  ",
		"3\tAPI Reference\t\t8",
		"4  Appendix A      12a",
		"",
		"Introduction",
		"This is chapter one.",
	}, "\n")

	out := ApplyHeuristics(text, WithTableOfContents())
	if !strings.Contains(out, "<doc-toc>") {
		t.Fatalf("expected toc with whitespace and tabs to be wrapped, got %q", out)
	}
	if !strings.Contains(out, "Introduction\nThis is chapter one.") {
		t.Fatalf("expected body text to stay outside toc, got %q", out)
	}
}

func TestApplyHeuristicsTOCChapterSectionStyle(t *testing.T) {
	text := strings.Join([]string{
		"contents",
		"Chapter 1  Getting Started  1",
		"Chapter 2  Architecture    7",
		"Section 3.1  API Design   15",
		"Section 4.2  Operations   22",
		"",
		"Getting Started",
		"This is chapter one.",
	}, "\n")

	out := ApplyHeuristics(text, WithTableOfContents())
	if !strings.Contains(out, "<doc-toc>contents\nChapter 1  Getting Started  1\nChapter 2  Architecture    7\nSection 3.1  API Design   15\nSection 4.2  Operations   22</doc-toc>") {
		t.Fatalf("expected chapter/section toc block, got %q", out)
	}
}

func TestApplyHeuristicsTOCWithBlankLinesBetweenEntries(t *testing.T) {
	text := strings.Join([]string{
		"Table of Contents",
		"",
		"1 Intro ........ 1",
		"",
		"2 Install ...... 5",
		"",
		"3 Usage ........ 9",
		"",
		"4 FAQ .......... 13",
		"",
		"Intro",
		"This is chapter one.",
	}, "\n")

	out := ApplyHeuristics(text, WithTableOfContents())
	if !strings.Contains(out, "<doc-toc>Table of Contents\n\n1 Intro ........ 1\n\n2 Install ...... 5\n\n3 Usage ........ 9\n\n4 FAQ .......... 13</doc-toc>") {
		t.Fatalf("expected toc with blank lines to be wrapped, got %q", out)
	}
}
