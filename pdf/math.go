package pdf

import (
	"fmt"
	"math"
	"regexp"
	"sort"
	"strings"
	"unicode"
)

var (
	mathEquationRe   = regexp.MustCompile(`[A-Za-z0-9)\]Α-Ωα-ω]\s*(=|<|>|≤|≥|≠)\s*[A-Za-z0-9(\[Α-Ωα-ω]`)
	mathFunctionRe   = regexp.MustCompile(`(?i)\b(sin|cos|tan|cot|log|ln|exp|max|min)\s*\(`)
	mathFractionRe   = regexp.MustCompile(`\b\d+\s*/\s*\d+\b|[A-Za-z]\s*/\s*[A-Za-z]`)
	mathVarNumRe     = regexp.MustCompile(`[A-Za-z]\d+|\d+[A-Za-z]`)
	mathIntegralRe   = regexp.MustCompile(`(?i)(∫|∮)[^;,.!?]*(d|∂)\s*[A-Za-zΑ-Ωα-ω]`)
	mathDerivativeRe = regexp.MustCompile(`(?i)\b(d|∂)\s*/\s*(d|∂)\s*[A-Za-zΑ-Ωα-ω]`)
	mathLimitRe      = regexp.MustCompile(`(?i)\blim\s*[_^{(]`)
	mathSumProdRe    = regexp.MustCompile(`(?i)(∑|∏|\b(sum|prod)\b)\s*[_^{(]`)
	mathPowerIndexRe = regexp.MustCompile(`[A-Za-zΑ-Ωα-ω0-9]\s*[_^]\s*[A-Za-zΑ-Ωα-ω0-9(]`)
	mathAdvancedRe   = regexp.MustCompile(`[∫∮∑∏√∂∇∞≈≠≤≥±×÷∈∉∀∃∩∪⊂⊆⊃⊇→⇒↔]`)
	mathDateLikeRe   = regexp.MustCompile(`\b\d{1,2}\.\d{1,2}\.\d{2,4}\b`)
	mathSimpleExprRe = regexp.MustCompile(`^[\s()]*[+-]?\d+(?:\.\d+)?(?:\s*(?:[+\-*/=<>]|≤|≥|≠)\s*[+-]?\d+(?:\.\d+)?)+[\s()]*$`)
	xmlTextEscaper   = strings.NewReplacer("&", "&amp;", "<", "&lt;", ">", "&gt;", `"`, "&quot;", "'", "&apos;")
)

const (
	mathConfidenceThreshold  = 0.58
	maxMathCandidatesPerPage = 5000
	maxMathTokensPerLine     = 256
	maxMathTextRunes         = 2048
	maxMathRegionsPerPage    = 64
	maxMathSVGDimension      = 4096
)

func detectMathRegions(tokens []layoutToken, counter *int) ([]layoutToken, []MathResult) {
	if len(tokens) == 0 {
		return tokens, nil
	}
	if counter == nil {
		localCounter := 0
		counter = &localCounter
	}

	idx := make([]int, 0, len(tokens))
	for i, tok := range tokens {
		if !isFiniteTokenBox(tok) {
			continue
		}
		idx = append(idx, i)
		if len(idx) >= maxMathCandidatesPerPage {
			break
		}
	}
	if len(idx) == 0 {
		return tokens, nil
	}

	sort.SliceStable(idx, func(i, j int) bool {
		a := tokens[idx[i]]
		b := tokens[idx[j]]
		if math.Abs(a.bottom-b.bottom) > 1e-6 {
			return a.bottom < b.bottom
		}
		return a.x0 < b.x0
	})

	lineClusters := clusterTokenIndexesByBottom(idx, tokens, 3)
	if len(lineClusters) == 0 {
		return tokens, nil
	}

	mathLines := make([]mathLine, 0)
	for _, lineIdx := range lineClusters {
		hasCandidate := false
		for _, i := range lineIdx {
			if isMathCandidateToken(tokens[i].text) {
				hasCandidate = true
				break
			}
		}
		if !hasCandidate {
			continue
		}

		line := buildMathLine(lineIdx, tokens)
		if line.text == "" {
			continue
		}
		line.confidence = scoreMathLine(line)
		if line.confidence >= mathConfidenceThreshold {
			mathLines = append(mathLines, line)
		}
	}

	if len(mathLines) == 0 {
		return tokens, nil
	}

	remove := map[int]bool{}
	placeholders := make([]layoutToken, 0, len(mathLines))
	mathOut := make([]MathResult, 0, len(mathLines))

	for _, line := range mathLines {
		if len(mathOut) >= maxMathRegionsPerPage {
			break
		}

		svg := mathLineToSVG(line)
		if len(svg) == 0 {
			continue
		}

		*counter = *counter + 1
		id := fmt.Sprintf("math-%d", *counter)
		for _, i := range line.indices {
			remove[i] = true
		}

		mathOut = append(mathOut, MathResult{
			ID:   id,
			Data: svg,
		})

		placeholders = append(placeholders, layoutToken{
			text:   fmt.Sprintf(`<math id="%s" />`, id),
			x0:     line.x0,
			x1:     line.x1,
			top:    line.top,
			bottom: line.bottom,
		})
	}

	filtered := make([]layoutToken, 0, len(tokens)-len(remove)+len(placeholders))
	for i, tok := range tokens {
		if remove[i] {
			continue
		}
		filtered = append(filtered, tok)
	}
	filtered = append(filtered, placeholders...)

	return filtered, mathOut
}

func isMathCandidateToken(text string) bool {
	text = sanitizeMathText(text)
	if text == "" {
		return false
	}
	if strings.HasPrefix(text, "<") {
		return false
	}
	if mathFunctionRe.MatchString(text) || mathAdvancedRe.MatchString(text) {
		return true
	}
	if mathEquationRe.MatchString(text) || mathFractionRe.MatchString(text) || mathVarNumRe.MatchString(text) || mathIntegralRe.MatchString(text) || mathDerivativeRe.MatchString(text) || mathLimitRe.MatchString(text) || mathSumProdRe.MatchString(text) || mathPowerIndexRe.MatchString(text) {
		return true
	}

	runes := []rune(text)
	if strings.EqualFold(text, "lim") || strings.EqualFold(text, "sum") || strings.EqualFold(text, "prod") {
		return true
	}

	if containsMathHintRune(text) {
		return true
	}

	if len(runes) == 1 && isAlphabeticWord(text) {
		r := runes[0]
		return r >= 'a' && r <= 'z'
	}

	return false
}

func clusterTokenIndexesByBottom(indexes []int, tokens []layoutToken, tolerance float64) [][]int {
	if len(indexes) == 0 {
		return nil
	}
	out := make([][]int, 0)
	cur := []int{indexes[0]}
	bottomAvg := tokens[indexes[0]].bottom

	for i := 1; i < len(indexes); i++ {
		idx := indexes[i]
		if tokens[idx].bottom <= bottomAvg+tolerance {
			cur = append(cur, idx)
			sum := 0.0
			for _, c := range cur {
				sum += tokens[c].bottom
			}
			bottomAvg = sum / float64(len(cur))
		} else {
			out = append(out, cur)
			cur = []int{idx}
			bottomAvg = tokens[idx].bottom
		}
	}
	out = append(out, cur)
	return out
}

func buildMathLine(indexes []int, tokens []layoutToken) mathLine {
	if len(indexes) == 0 {
		return mathLine{}
	}
	sorted := append([]int(nil), indexes...)
	sort.SliceStable(sorted, func(i, j int) bool { return tokens[sorted[i]].x0 < tokens[sorted[j]].x0 })
	if len(sorted) > maxMathTokensPerLine {
		sorted = sorted[:maxMathTokensPerLine]
	}

	x0 := math.NaN()
	x1 := math.NaN()
	top := math.NaN()
	bottom := math.NaN()

	avgCharW := 0.0
	charCount := 0
	lineTokens := make([]layoutToken, 0, len(sorted))
	lineIndexes := make([]int, 0, len(sorted))
	for _, idx := range sorted {
		tok := normalizeTokenBox(tokens[idx])
		if !isFiniteTokenBox(tok) {
			continue
		}
		tok.text = limitRunes(sanitizeMathText(tok.text), 180)
		if tok.text == "" {
			continue
		}

		lineTokens = append(lineTokens, tok)
		lineIndexes = append(lineIndexes, idx)

		if math.IsNaN(x0) || tok.x0 < x0 {
			x0 = tok.x0
		}
		if math.IsNaN(x1) || tok.x1 > x1 {
			x1 = tok.x1
		}
		if math.IsNaN(top) || tok.top < top {
			top = tok.top
		}
		if math.IsNaN(bottom) || tok.bottom > bottom {
			bottom = tok.bottom
		}
		runes := len([]rune(tok.text))
		if runes > 0 {
			avgCharW += (tok.x1 - tok.x0) / float64(runes)
			charCount++
		}
	}

	if len(lineTokens) == 0 || math.IsNaN(x0) || math.IsNaN(x1) || math.IsNaN(top) || math.IsNaN(bottom) {
		return mathLine{}
	}

	if charCount > 0 {
		avgCharW /= float64(charCount)
	} else {
		avgCharW = 2
	}
	spaceGap := clampFloat(math.Max(1.8, avgCharW*0.9), 1.2, 24)

	var b strings.Builder
	lastX1 := math.NaN()
	for _, tok := range lineTokens {
		text := strings.TrimSpace(limitRunes(tok.text, 180))
		if text == "" {
			continue
		}
		if !math.IsNaN(lastX1) && tok.x0-lastX1 > spaceGap {
			b.WriteByte(' ')
		}
		b.WriteString(text)
		lastX1 = tok.x1
	}

	return mathLine{
		indices: lineIndexes,
		tokens:  lineTokens,
		text:    limitRunes(strings.TrimSpace(b.String()), maxMathTextRunes),
		x0:      x0,
		x1:      x1,
		top:     top,
		bottom:  bottom,
	}
}

func scoreMathLine(line mathLine) float64 {
	text := strings.TrimSpace(limitRunes(sanitizeMathText(line.text), maxMathTextRunes))
	if text == "" {
		return 0
	}

	nonSpace := 0
	letters := 0
	digits := 0
	operators := 0
	greek := 0
	punct := 0

	for _, r := range text {
		if r == ' ' || r == '\t' {
			continue
		}
		nonSpace++
		if (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') {
			letters++
			continue
		}
		if r >= '0' && r <= '9' {
			digits++
			continue
		}
		if isMathOperatorRune(r) {
			operators++
			continue
		}
		if isGreekRune(r) {
			greek++
			continue
		}
		if isAdvancedMathRune(r) {
			operators++
			continue
		}
		punct++
	}

	if nonSpace == 0 {
		return 0
	}

	score := 0.0
	hasEquation := mathEquationRe.MatchString(text)
	hasFunction := mathFunctionRe.MatchString(text)
	hasFraction := mathFractionRe.MatchString(text)
	hasVarNum := mathVarNumRe.MatchString(text)
	hasIntegral := mathIntegralRe.MatchString(text)
	hasDerivative := mathDerivativeRe.MatchString(text)
	hasLimit := mathLimitRe.MatchString(text)
	hasSumProd := mathSumProdRe.MatchString(text)
	hasPowerIndex := mathPowerIndexRe.MatchString(text)
	hasAdvanced := mathAdvancedRe.MatchString(text)
	wordCount := len(strings.Fields(text))

	if looksLikeSimpleMathExpression(text) {
		return 0
	}
	if looksLikeCitationLine(text, wordCount) {
		return 0
	}
	hasAdvancedAnchor := hasIntegral || hasDerivative || hasLimit || hasSumProd || hasFunction || hasAdvanced
	if !hasAdvancedAnchor {
		return 0
	}

	complexity := 0
	if hasIntegral || hasDerivative || hasLimit || hasSumProd || hasAdvanced {
		complexity += 2
	}
	if hasFunction {
		complexity++
	}
	if hasPowerIndex {
		complexity++
	}
	if hasFraction {
		complexity++
	}
	if hasVarNum {
		complexity++
	}
	if operators >= 2 {
		complexity++
	}
	if strings.ContainsAny(text, "()[]{}") && hasBalancedBrackets(text) {
		complexity++
	}
	if complexity < 3 {
		return 0
	}

	strongMathStructure := hasIntegral || hasDerivative || hasLimit || hasSumProd || hasAdvanced
	if !strongMathStructure {
		weakMathStructure := hasFunction || hasFraction || hasVarNum || hasPowerIndex
		if !weakMathStructure {
			return 0
		}
		if wordCount > 3 {
			return 0
		}
		if operators < 2 && !hasFunction && !hasPowerIndex {
			return 0
		}
	}

	if hasEquation {
		score += 0.45
	}
	if hasFunction {
		score += 0.2
	}
	if hasFraction {
		score += 0.2
	}
	if hasVarNum {
		score += 0.12
	}
	if hasIntegral {
		score += 0.36
	}
	if hasDerivative {
		score += 0.24
	}
	if hasLimit {
		score += 0.16
	}
	if hasSumProd {
		score += 0.22
	}
	if hasPowerIndex {
		score += 0.16
	}
	if hasAdvanced {
		score += 0.18
	}
	if operators >= 3 {
		score += 0.28
	} else if operators == 2 {
		score += 0.2
	} else if operators == 1 {
		score += 0.1
	}
	if greek > 0 {
		score += 0.18
	}
	if letters > 0 && digits > 0 {
		score += 0.08
	}

	score += scoreMathLayoutSignals(line)

	symbolRatio := float64(operators+greek+punct) / float64(nonSpace)
	if symbolRatio >= 0.22 {
		score += 0.14
	}
	if symbolRatio >= 0.34 {
		score += 0.08
	}

	if hasBalancedBrackets(text) {
		score += 0.08
	} else if strings.ContainsAny(text, "()[]{}") {
		score -= 0.1
	}

	if wordCount > 9 && !hasEquation && operators <= 1 {
		score -= 0.4
	}
	if wordCount > 14 && !hasAdvanced && !hasIntegral && !hasDerivative {
		score -= 0.35
	}
	if strings.ContainsAny(text, ".?!") && !hasEquation && operators == 0 {
		score -= 0.35
	}
	if wordCount <= 2 && !hasEquation && operators == 0 && !hasFunction {
		score -= 0.3
	}
	if punct > operators+greek+2 && !hasAdvanced && !hasIntegral {
		score -= 0.12
	}
	if (hasIntegral || hasDerivative || hasSumProd) && wordCount <= 12 {
		score += 0.1
	}

	if score < 0 {
		return 0
	}
	if score > 1 {
		return 1
	}
	return score
}

func mathLineToSVG(line mathLine) []byte {
	if len(line.tokens) == 0 || !isFiniteNumber(line.x0) || !isFiniteNumber(line.x1) || !isFiniteNumber(line.top) || !isFiniteNumber(line.bottom) {
		return nil
	}

	padding := 6.0
	width := clampFloat(math.Ceil(math.Max(0, line.x1-line.x0)+padding*2), 32, maxMathSVGDimension)
	height := clampFloat(math.Ceil(math.Max(0, line.bottom-line.top)+padding*2), 20, maxMathSVGDimension)
	if width <= 0 || height <= 0 {
		return nil
	}

	var b strings.Builder
	fmt.Fprintf(&b, `<svg xmlns="http://www.w3.org/2000/svg" width="%d" height="%d" viewBox="0 0 %d %d">`, int(width), int(height), int(width), int(height))
	fmt.Fprintf(&b, `<!-- confidence: %.2f -->`, line.confidence)
	b.WriteString(`<rect x="0" y="0" width="100%" height="100%" fill="white"/>`)

	toks := append([]layoutToken(nil), line.tokens...)
	sort.SliceStable(toks, func(i, j int) bool { return toks[i].x0 < toks[j].x0 })
	drawn := 0
	for _, tok := range toks {
		tok = normalizeTokenBox(tok)
		if !isFiniteTokenBox(tok) {
			continue
		}
		text := strings.TrimSpace(limitRunes(sanitizeMathText(tok.text), 180))
		if text == "" {
			continue
		}
		x := clampFloat((tok.x0-line.x0)+padding, 0, width)
		h := math.Max(8, tok.bottom-tok.top)
		y := clampFloat((tok.bottom-line.top)+padding-2, 0, height)
		fontSize := clampFloat(math.Max(10, h*0.95), 8, 96)
		fmt.Fprintf(&b, `<text x="%.2f" y="%.2f" font-family="serif" font-size="%.2f" fill="black">%s</text>`, x, y, fontSize, escapeXMLText(text))
		drawn++
	}
	if drawn == 0 {
		return nil
	}

	b.WriteString(`</svg>`)
	return []byte(b.String())
}

func escapeXMLText(s string) string {
	return xmlTextEscaper.Replace(sanitizeMathText(s))
}

func isFiniteTokenBox(tok layoutToken) bool {
	return isFiniteNumber(tok.x0) && isFiniteNumber(tok.x1) && isFiniteNumber(tok.top) && isFiniteNumber(tok.bottom)
}

func normalizeTokenBox(tok layoutToken) layoutToken {
	if tok.x1 < tok.x0 {
		tok.x0, tok.x1 = tok.x1, tok.x0
	}
	if tok.bottom < tok.top {
		tok.top, tok.bottom = tok.bottom, tok.top
	}
	return tok
}

func isFiniteNumber(v float64) bool {
	return !math.IsNaN(v) && !math.IsInf(v, 0)
}

func sanitizeMathText(s string) string {
	if s == "" {
		return ""
	}
	s = strings.ToValidUTF8(s, "")
	var b strings.Builder
	b.Grow(len(s))
	lastSpace := false
	for _, r := range s {
		if r == '\n' || r == '\r' || r == '\t' {
			r = ' '
		}
		if r < 32 || r == 127 {
			continue
		}
		if unicode.IsSpace(r) {
			if !lastSpace {
				b.WriteByte(' ')
				lastSpace = true
			}
			continue
		}
		b.WriteRune(r)
		lastSpace = false
	}
	return strings.TrimSpace(b.String())
}

func limitRunes(s string, max int) string {
	if max <= 0 {
		return ""
	}
	r := []rune(s)
	if len(r) <= max {
		return s
	}
	return string(r[:max])
}

func containsMathHintRune(s string) bool {
	for _, r := range s {
		if isMathOperatorRune(r) || isGreekRune(r) || isAdvancedMathRune(r) {
			return true
		}
	}
	return false
}

func isAlphabeticWord(s string) bool {
	if s == "" {
		return false
	}
	for _, r := range s {
		if !unicode.IsLetter(r) {
			return false
		}
	}
	return true
}

func isMathOperatorRune(r rune) bool {
	return strings.ContainsRune("=+-*/^_<>|~%", r)
}

func isGreekRune(r rune) bool {
	return (r >= 'Α' && r <= 'Ω') || (r >= 'α' && r <= 'ω')
}

func isAdvancedMathRune(r rune) bool {
	return strings.ContainsRune("∫∮∑∏√∂∇∞≈≠≤≥±×÷∈∉∀∃∩∪⊂⊆⊃⊇→⇒↔", r)
}

func hasBalancedBrackets(text string) bool {
	stack := make([]rune, 0, 8)
	pairs := map[rune]rune{')': '(', ']': '[', '}': '{'}
	for _, r := range text {
		switch r {
		case '(', '[', '{':
			stack = append(stack, r)
		case ')', ']', '}':
			if len(stack) == 0 || stack[len(stack)-1] != pairs[r] {
				return false
			}
			stack = stack[:len(stack)-1]
		}
	}
	return len(stack) == 0
}

func scoreMathLayoutSignals(line mathLine) float64 {
	if len(line.tokens) < 2 {
		return 0
	}

	fontSum := 0.0
	fontCount := 0
	baselineSum := 0.0
	baseCount := 0
	for _, tok := range line.tokens {
		if !isFiniteTokenBox(tok) {
			continue
		}
		if tok.fontSize > 0 {
			fontSum += tok.fontSize
			fontCount++
		}
		baselineSum += tok.bottom
		baseCount++
	}
	if fontCount == 0 || baseCount == 0 {
		return 0
	}
	bodyFont := fontSum / float64(fontCount)
	baseline := baselineSum / float64(baseCount)
	if bodyFont <= 0 {
		return 0
	}

	threshold := math.Max(1.0, bodyFont*0.08)
	scriptCount := 0
	operatorTokens := 0
	for _, tok := range line.tokens {
		if tok.text == "" {
			continue
		}
		if containsMathHintRune(tok.text) {
			operatorTokens++
		}
		if tok.fontSize > 0 && tok.fontSize < bodyFont*0.9 && math.Abs(tok.bottom-baseline) > threshold {
			scriptCount++
		}
	}

	score := 0.0
	if scriptCount >= 2 {
		score += 0.14
	} else if scriptCount == 1 {
		score += 0.06
	}
	if operatorTokens >= len(line.tokens)/2 {
		score += 0.08
	}
	return score
}

func clampFloat(v, lo, hi float64) float64 {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}

func looksLikeSimpleMathExpression(text string) bool {
	return mathSimpleExprRe.MatchString(strings.TrimSpace(text))
}

func looksLikeCitationLine(text string, wordCount int) bool {
	if wordCount < 4 {
		return false
	}
	if mathDateLikeRe.MatchString(text) && strings.Count(text, "-") >= 1 {
		return true
	}
	lower := strings.ToLower(text)
	if strings.Contains(lower, "ref:") || strings.Contains(lower, "id:") {
		return true
	}
	if strings.Count(text, "-") >= 2 && strings.Count(text, "/") >= 1 {
		return true
	}
	return false
}
