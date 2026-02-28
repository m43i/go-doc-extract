package pdf

import "testing"

func TestDetectMathRegionsIntegral(t *testing.T) {
	tokens := []layoutToken{
		{text: "∫_0^∞ e^{-x^2} dx", x0: 72, x1: 180, top: 20, bottom: 34, fontSize: 12},
	}

	counter := 0
	filtered, mathRegions := detectMathRegions(tokens, &counter)
	if len(mathRegions) != 1 {
		t.Fatalf("expected one math region, got %d", len(mathRegions))
	}
	if counter != 1 {
		t.Fatalf("expected counter to increment to 1, got %d", counter)
	}
	if len(filtered) != 1 || filtered[0].text != `<math id="math-1" />` {
		t.Fatalf("expected math placeholder token, got %+v", filtered)
	}
}

func TestDetectMathRegionsLimitWithoutEquation(t *testing.T) {
	tokens := []layoutToken{
		{text: "lim_{x→0} sin(x)/x", x0: 64, x1: 168, top: 18, bottom: 32, fontSize: 12},
	}

	counter := 0
	_, mathRegions := detectMathRegions(tokens, &counter)
	if len(mathRegions) != 1 {
		t.Fatalf("expected one math region for limit expression, got %d", len(mathRegions))
	}
}

func TestDetectMathRegionsProseIsNotMath(t *testing.T) {
	tokens := []layoutToken{
		{text: "This", x0: 10, x1: 30, top: 40, bottom: 52, fontSize: 11},
		{text: "section", x0: 32, x1: 65, top: 40, bottom: 52, fontSize: 11},
		{text: "explains", x0: 67, x1: 105, top: 40, bottom: 52, fontSize: 11},
		{text: "integral", x0: 107, x1: 144, top: 40, bottom: 52, fontSize: 11},
		{text: "calculus", x0: 146, x1: 185, top: 40, bottom: 52, fontSize: 11},
		{text: "in", x0: 187, x1: 197, top: 40, bottom: 52, fontSize: 11},
		{text: "plain", x0: 199, x1: 223, top: 40, bottom: 52, fontSize: 11},
		{text: "language.", x0: 225, x1: 266, top: 40, bottom: 52, fontSize: 11},
	}

	counter := 0
	filtered, mathRegions := detectMathRegions(tokens, &counter)
	if len(mathRegions) != 0 {
		t.Fatalf("expected no math regions for prose, got %d", len(mathRegions))
	}
	if len(filtered) != len(tokens) {
		t.Fatalf("expected token count to remain unchanged, got %d", len(filtered))
	}
}

func TestDetectMathRegionsNilCounter(t *testing.T) {
	tokens := []layoutToken{
		{text: "∑_{i=1}^{n} i^2", x0: 72, x1: 170, top: 20, bottom: 34, fontSize: 12},
	}

	_, mathRegions := detectMathRegions(tokens, nil)
	if len(mathRegions) != 1 {
		t.Fatalf("expected one math region with nil counter, got %d", len(mathRegions))
	}
}

func TestDetectMathRegionsReferenceLineIsNotMath(t *testing.T) {
	tokens := []layoutToken{
		{text: "7", x0: 72, x1: 75, top: 91, bottom: 98, fontSize: 8},
		{text: "Appendix", x0: 76, x1: 118, top: 90, bottom: 102, fontSize: 11},
		{text: "entry", x0: 120, x1: 146, top: 90, bottom: 102, fontSize: 11},
		{text: "[12.05.2024]", x0: 148, x1: 196, top: 90, bottom: 102, fontSize: 11},
		{text: "-", x0: 200, x1: 204, top: 90, bottom: 102, fontSize: 11},
		{text: "Ref:", x0: 206, x1: 224, top: 90, bottom: 102, fontSize: 11},
		{text: "11", x0: 222, x1: 230, top: 90, bottom: 102, fontSize: 11},
		{text: "A", x0: 232, x1: 238, top: 90, bottom: 102, fontSize: 11},
		{text: "17/96", x0: 240, x1: 260, top: 90, bottom: 102, fontSize: 11},
		{text: "-", x0: 262, x1: 266, top: 90, bottom: 102, fontSize: 11},
		{text: "archive.", x0: 268, x1: 302, top: 90, bottom: 102, fontSize: 11},
	}

	counter := 0
	filtered, mathRegions := detectMathRegions(tokens, &counter)
	if len(mathRegions) != 0 {
		t.Fatalf("expected no math regions for citation text, got %d", len(mathRegions))
	}
	if len(filtered) != len(tokens) {
		t.Fatalf("expected token count to remain unchanged, got %d", len(filtered))
	}
}

func TestDetectMathRegionsSimpleArithmeticIsNotMath(t *testing.T) {
	tokens := []layoutToken{
		{text: "1", x0: 72, x1: 76, top: 20, bottom: 34, fontSize: 12},
		{text: "+", x0: 80, x1: 84, top: 20, bottom: 34, fontSize: 12},
		{text: "1", x0: 88, x1: 92, top: 20, bottom: 34, fontSize: 12},
		{text: "=", x0: 96, x1: 100, top: 20, bottom: 34, fontSize: 12},
		{text: "5", x0: 104, x1: 108, top: 20, bottom: 34, fontSize: 12},
	}

	counter := 0
	filtered, mathRegions := detectMathRegions(tokens, &counter)
	if len(mathRegions) != 0 {
		t.Fatalf("expected no math regions for simple arithmetic, got %d", len(mathRegions))
	}
	if len(filtered) != len(tokens) {
		t.Fatalf("expected token count to remain unchanged, got %d", len(filtered))
	}
}

func TestDetectMathRegionsSimpleComparisonInProseIsNotMath(t *testing.T) {
	tokens := []layoutToken{
		{text: "Chapter", x0: 72, x1: 110, top: 20, bottom: 34, fontSize: 11},
		{text: "1", x0: 114, x1: 118, top: 20, bottom: 34, fontSize: 11},
		{text: "<", x0: 122, x1: 126, top: 20, bottom: 34, fontSize: 11},
		{text: "3", x0: 130, x1: 134, top: 20, bottom: 34, fontSize: 11},
		{text: "is", x0: 138, x1: 148, top: 20, bottom: 34, fontSize: 11},
		{text: "introductory.", x0: 152, x1: 206, top: 20, bottom: 34, fontSize: 11},
	}

	counter := 0
	filtered, mathRegions := detectMathRegions(tokens, &counter)
	if len(mathRegions) != 0 {
		t.Fatalf("expected no math regions for simple comparison prose, got %d", len(mathRegions))
	}
	if len(filtered) != len(tokens) {
		t.Fatalf("expected token count to remain unchanged, got %d", len(filtered))
	}
}

func TestDetectMathRegionsPowerEquationIsNotMath(t *testing.T) {
	tokens := []layoutToken{
		{text: "x^2", x0: 72, x1: 90, top: 20, bottom: 34, fontSize: 12},
		{text: "+", x0: 94, x1: 98, top: 20, bottom: 34, fontSize: 12},
		{text: "y^2", x0: 102, x1: 120, top: 20, bottom: 34, fontSize: 12},
		{text: "=", x0: 124, x1: 128, top: 20, bottom: 34, fontSize: 12},
		{text: "z^2", x0: 132, x1: 150, top: 20, bottom: 34, fontSize: 12},
	}

	counter := 0
	filtered, mathRegions := detectMathRegions(tokens, &counter)
	if len(mathRegions) != 0 {
		t.Fatalf("expected no math regions for power equation, got %d", len(mathRegions))
	}
	if len(filtered) != len(tokens) {
		t.Fatalf("expected token count to remain unchanged, got %d", len(filtered))
	}
}
