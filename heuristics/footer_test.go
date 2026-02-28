package heuristics

import (
	"strings"
	"testing"
)

func TestApplyHeuristicsFooterSentenceStyleBankingInfo(t *testing.T) {
	text := strings.Join([]string{
		strings.Join([]string{
			"Monthly Statement",
			"Transactions for account ending 2001.",
			"Bank Alpha SE | Registered office Berlin | IBAN DE89 3704 0044 0532 0130 00 | BIC COBADEFFXXX",
			"This statement is system generated and does not require signature. Page 1 of 4",
		}, "\n"),
		strings.Join([]string{
			"Monthly Statement",
			"Transactions for account ending 2002.",
			"Bank Alpha SE | Registered office Berlin | IBAN DE89 3704 0044 0532 0130 00 | BIC COBADEFFXXX",
			"This statement is system generated and does not require signature. Page 2 of 4",
		}, "\n"),
		strings.Join([]string{
			"Monthly Statement",
			"Transactions for account ending 2003.",
			"Bank Alpha SE | Registered office Berlin | IBAN DE89 3704 0044 0532 0130 00 | BIC COBADEFFXXX",
			"This statement is system generated and does not require signature. Page 3 of 4",
		}, "\n"),
		strings.Join([]string{
			"Monthly Statement",
			"Transactions for account ending 2004.",
			"Bank Alpha SE | Registered office Berlin | IBAN DE89 3704 0044 0532 0130 00 | BIC COBADEFFXXX",
			"This statement is system generated and does not require signature. Page 4 of 4",
		}, "\n"),
	}, "\f")

	out := ApplyHeuristics(text, WithFooter())

	if strings.Count(out, "<doc-footer>") != 8 {
		t.Fatalf("expected two wrapped footer lines per page, got %q", out)
	}
	if !strings.Contains(out, "<doc-footer>This statement is system generated and does not require signature. Page 3 of 4</doc-footer>") {
		t.Fatalf("expected sentence-style footer to be wrapped, got %q", out)
	}
}

func TestApplyHeuristicsFooterWhitespaceVariations(t *testing.T) {
	text := strings.Join([]string{
		"Report\nBody text one\nConfidential\t\tPage 1 / 3",
		"Report\nBody text two\n  Confidential    Page 2 / 3 ",
		"Report\nBody text three\nConfidential Page 3 / 3",
	}, "\f")

	out := ApplyHeuristics(text, WithFooter())

	if strings.Count(out, "<doc-footer>") != 3 {
		t.Fatalf("expected wrapped footer on all pages despite whitespace variation, got %q", out)
	}
}

func TestApplyHeuristicsFooterIgnoresRepeatedBodySentence(t *testing.T) {
	text := strings.Join([]string{
		strings.Join([]string{
			"Quarterly Report",
			"Section A",
			"All transfers are subject to processing windows and cutoff times.",
			"Body content line one.",
			"Body content line two.",
			"Closing paragraph alpha.",
			"Tail alpha unique.",
		}, "\n"),
		strings.Join([]string{
			"Quarterly Report",
			"Section B",
			"All transfers are subject to processing windows and cutoff times.",
			"Body content line one.",
			"Body content line two.",
			"Closing paragraph beta.",
			"Tail beta unique.",
		}, "\n"),
		strings.Join([]string{
			"Quarterly Report",
			"Section C",
			"All transfers are subject to processing windows and cutoff times.",
			"Body content line one.",
			"Body content line two.",
			"Closing paragraph gamma.",
			"Tail gamma unique.",
		}, "\n"),
	}, "\f")

	out := ApplyHeuristics(text, WithFooter())
	if strings.Contains(out, "<doc-footer>") {
		t.Fatalf("expected repeated body sentence to remain unwrapped, got %q", out)
	}
}

func TestApplyHeuristicsFooterRequiresPageDelimiters(t *testing.T) {
	text := strings.Join([]string{
		"Report",
		"Body text.",
		"Confidential Page 1 / 3",
		"Report",
		"Body text.",
		"Confidential Page 2 / 3",
		"Report",
		"Body text.",
		"Confidential Page 3 / 3",
	}, "\n")

	out := ApplyHeuristics(text, WithFooter())
	if strings.Contains(out, "<doc-footer>") {
		t.Fatalf("expected no footer wrapping without page delimiters, got %q", out)
	}
}
