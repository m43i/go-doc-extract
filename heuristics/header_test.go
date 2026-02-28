package heuristics

import (
	"strings"
	"testing"
)

func TestApplyHeuristicsHeaderWithPageNumberVariation(t *testing.T) {
	text := strings.Join([]string{
		"Acme Bank Statement - Page 1 of 3\nBody one\nBottom one",
		"Acme Bank Statement - Page 2 of 3\nBody two\nBottom two",
		"Acme Bank Statement - Page 3 of 3\nBody three\nBottom three",
	}, "\f")

	out := ApplyHeuristics(text, WithHeader())
	if strings.Count(out, "<doc-header>") != 3 {
		t.Fatalf("expected one wrapped header per page, got %q", out)
	}
	if !strings.Contains(out, "<doc-header>Acme Bank Statement - Page 2 of 3</doc-header>") {
		t.Fatalf("expected dynamic page header to be wrapped, got %q", out)
	}
}

func TestApplyHeuristicsHeaderSentenceStyleTwoLine(t *testing.T) {
	text := strings.Join([]string{
		strings.Join([]string{
			"Bank Alpha SE | Registered office Berlin | BIC COBADEFFXXX",
			"This report contains regulated information and is intended for the addressed client only.",
			"Body one",
			"Page 1",
		}, "\n"),
		strings.Join([]string{
			"Bank Alpha SE | Registered office Berlin | BIC COBADEFFXXX",
			"This report contains regulated information and is intended for the addressed client only.",
			"Body two",
			"Page 2",
		}, "\n"),
		strings.Join([]string{
			"Bank Alpha SE | Registered office Berlin | BIC COBADEFFXXX",
			"This report contains regulated information and is intended for the addressed client only.",
			"Body three",
			"Page 3",
		}, "\n"),
	}, "\f")

	out := ApplyHeuristics(text, WithHeader())
	if strings.Count(out, "<doc-header>") != 6 {
		t.Fatalf("expected two wrapped header lines per page, got %q", out)
	}
}

func TestApplyHeuristicsHeaderIgnoresRepeatedBodyLineNearTop(t *testing.T) {
	text := strings.Join([]string{
		strings.Join([]string{
			"Unique title A",
			"Unique subtitle A",
			"Repeated warning line across pages.",
			"Body content alpha",
			"Footer alpha",
		}, "\n"),
		strings.Join([]string{
			"Unique title B",
			"Unique subtitle B",
			"Repeated warning line across pages.",
			"Body content beta",
			"Footer beta",
		}, "\n"),
		strings.Join([]string{
			"Unique title C",
			"Unique subtitle C",
			"Repeated warning line across pages.",
			"Body content gamma",
			"Footer gamma",
		}, "\n"),
	}, "\f")

	out := ApplyHeuristics(text, WithHeader())
	if strings.Contains(out, "<doc-header>") {
		t.Fatalf("expected repeated line at third top row to remain unwrapped, got %q", out)
	}
}

func TestApplyHeuristicsHeaderRequiresPageDelimiters(t *testing.T) {
	text := strings.Join([]string{
		"Acme Header",
		"Body one",
		"Acme Header",
		"Body two",
		"Acme Header",
		"Body three",
	}, "\n")

	out := ApplyHeuristics(text, WithHeader())
	if strings.Contains(out, "<doc-header>") {
		t.Fatalf("expected no header wrapping without page delimiters, got %q", out)
	}
}
