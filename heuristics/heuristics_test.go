package heuristics

import (
	"strings"
	"testing"
)

func TestApplyHeuristicsHeaderAndFooter(t *testing.T) {
	text := strings.Join([]string{
		"Acme Product Guide\nWelcome to page one\nPage 1",
		"Acme Product Guide\nWelcome to page two\nPage 2",
		"Acme Product Guide\nWelcome to page three\nPage 3",
	}, "\f")

	out := ApplyHeuristics(text, WithHeader(), WithFooter())

	if strings.Count(out, "<doc-header>Acme Product Guide</doc-header>") != 3 {
		t.Fatalf("expected wrapped header on all pages, got %q", out)
	}
	if strings.Count(out, "<doc-footer>") != 3 {
		t.Fatalf("expected wrapped footer on all pages, got %q", out)
	}
	if !strings.Contains(out, "Welcome to page two") {
		t.Fatalf("expected body text to remain, got %q", out)
	}
}

func TestApplyHeuristicsTableOfContents(t *testing.T) {
	text := strings.Join([]string{
		"Table of Contents",
		"1 Introduction ........ 1",
		"2 Installation ........ 3",
		"3 API Reference ....... 8",
		"4 Troubleshooting ..... 11",
		"",
		"Introduction",
		"This is chapter one.",
	}, "\n")

	out := ApplyHeuristics(text, WithTableOfContents())

	if !strings.Contains(out, "<doc-toc>Table of Contents\n1 Introduction ........ 1\n2 Installation ........ 3\n3 API Reference ....... 8\n4 Troubleshooting ..... 11</doc-toc>") {
		t.Fatalf("expected wrapped toc block, got %q", out)
	}
	if !strings.Contains(out, "Introduction\nThis is chapter one.") {
		t.Fatalf("expected chapter text outside toc, got %q", out)
	}
}

func TestApplyHeuristicsNoOptions(t *testing.T) {
	text := "Simple text"
	out := ApplyHeuristics(text)
	if out != text {
		t.Fatalf("expected text unchanged without options, got %q", out)
	}
}
