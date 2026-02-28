package pdf

import (
	"math"
	"regexp"
	"sort"
	"strings"
	"unicode"
)

var (
	pdfNumberedListLineRe = regexp.MustCompile(`^\d+[.)]\s+.+`)
	pdfSectionHeadingRe   = regexp.MustCompile(`^(\d+(?:\.\d+)*\.?)[ \t]+(.+)$`)
	pdfTOCDotLeaderRe     = regexp.MustCompile(`\.{3,}`)
	pdfTOCPageTailRe      = regexp.MustCompile(`(?i)(?:^|\s)(\d{1,4}|[ivxlcdm]{1,8})$`)
)

type pdfHeadingCandidate struct {
	index         int
	weight        int
	explicitLevel int
}

func tokensToWords(tokens []layoutToken) []pageWord {
	type glyph struct {
		text   string
		x0     float64
		x1     float64
		top    float64
		bottom float64
	}

	glyphs := make([]glyph, 0)
	for _, tok := range tokens {
		if tok.text == "" || strings.HasPrefix(tok.text, "<img id=") {
			continue
		}
		runes := []rune(tok.text)
		if len(runes) == 0 {
			continue
		}

		x0 := math.Min(tok.x0, tok.x1)
		x1 := math.Max(tok.x0, tok.x1)
		w := x1 - x0
		step := 0.0
		if len(runes) > 0 {
			step = w / float64(len(runes))
		}

		for i, r := range runes {
			gx0 := x0 + float64(i)*step
			gx1 := x0 + float64(i+1)*step
			if len(runes) == 1 {
				gx0 = x0
				gx1 = x1
			}
			glyphs = append(glyphs, glyph{text: string(r), x0: gx0, x1: gx1, top: tok.top, bottom: tok.bottom})
		}
	}

	if len(glyphs) == 0 {
		return nil
	}

	sort.SliceStable(glyphs, func(i, j int) bool {
		if math.Abs(glyphs[i].bottom-glyphs[j].bottom) > 1e-6 {
			return glyphs[i].bottom < glyphs[j].bottom
		}
		return glyphs[i].x0 < glyphs[j].x0
	})

	clusterGlyphs := func(gs []glyph, tolerance float64) [][]glyph {
		out := make([][]glyph, 0)
		cur := []glyph{gs[0]}
		bottomAvg := gs[0].bottom
		for i := 1; i < len(gs); i++ {
			if gs[i].bottom <= bottomAvg+tolerance {
				cur = append(cur, gs[i])
				sum := 0.0
				for _, g := range cur {
					sum += g.bottom
				}
				bottomAvg = sum / float64(len(cur))
			} else {
				out = append(out, cur)
				cur = []glyph{gs[i]}
				bottomAvg = gs[i].bottom
			}
		}
		out = append(out, cur)
		return out
	}

	lines := clusterGlyphs(glyphs, 3)
	words := make([]pageWord, 0)

	for _, line := range lines {
		sort.SliceStable(line, func(i, j int) bool { return line[i].x0 < line[j].x0 })

		avgGlyphW := 0.0
		glyphCount := 0
		for _, g := range line {
			if gw := g.x1 - g.x0; gw > 0 {
				avgGlyphW += gw
				glyphCount++
			}
		}
		if glyphCount > 0 {
			avgGlyphW /= float64(glyphCount)
		} else {
			avgGlyphW = 2
		}
		gapThreshold := math.Max(1.2, avgGlyphW*0.75)

		var (
			b        strings.Builder
			wx0      float64
			wx1      float64
			wtop     float64
			wbottom  float64
			hasWord  bool
			lastX1   float64
			haveLast bool
		)

		flush := func() {
			if !hasWord {
				return
			}
			text := strings.TrimSpace(b.String())
			if text != "" {
				words = append(words, pageWord{text: text, x0: wx0, x1: wx1, top: wtop, bottom: wbottom})
			}
			b.Reset()
			hasWord = false
		}

		for _, g := range line {
			if strings.TrimSpace(g.text) == "" {
				flush()
				haveLast = false
				continue
			}

			if haveLast && g.x0-lastX1 > gapThreshold {
				flush()
			}

			if !hasWord {
				wx0 = g.x0
				wx1 = g.x1
				wtop = g.top
				wbottom = g.bottom
				hasWord = true
			} else {
				if g.x0 < wx0 {
					wx0 = g.x0
				}
				if g.x1 > wx1 {
					wx1 = g.x1
				}
				if g.top < wtop {
					wtop = g.top
				}
				if g.bottom > wbottom {
					wbottom = g.bottom
				}
			}

			b.WriteString(g.text)
			lastX1 = g.x1
			haveLast = true
		}

		flush()
	}

	return words
}

func tokensToText(tokens []layoutToken) string {
	if len(tokens) == 0 {
		return ""
	}

	sorted := append([]layoutToken(nil), tokens...)
	sort.SliceStable(sorted, func(i, j int) bool {
		if math.Abs(sorted[i].bottom-sorted[j].bottom) > 1e-6 {
			return sorted[i].bottom < sorted[j].bottom
		}
		return sorted[i].x0 < sorted[j].x0
	})

	lines := clusterByBottom(sorted, 3)
	lines = normalizeMarkerLines(lines)
	lineTexts := make([]string, 0, len(lines))

	for _, line := range lines {
		sort.SliceStable(line.tokens, func(i, j int) bool { return line.tokens[i].x0 < line.tokens[j].x0 })
		text := renderPDFTextLine(line.tokens)
		if text != "" {
			lineTexts = append(lineTexts, text)
		}
	}

	return strings.Join(lineTexts, "\n")
}

func tokensToMarkdown(tokens []layoutToken) string {
	lines := renderTokenLines(tokens)
	if len(lines) == 0 {
		return ""
	}

	blocks := renderPDFBlocks(lines)
	if len(blocks) == 0 {
		return ""
	}

	bodyFont := detectPDFBodyFontSize(lines)
	bodyWeight := detectPDFBodyFontWeight(lines, bodyFont)
	headingLevels := detectPDFHeadingLevels(blocks, bodyFont, bodyWeight)
	out := make([]string, 0, len(blocks))

	for i, block := range blocks {
		text := strings.TrimSpace(block.text)
		if text == "" {
			continue
		}

		if !containsPDFPlaceholderFragment(text) {
			if level, ok := headingLevels[i]; ok && level > 0 {
				out = append(out, strings.Repeat("#", level)+" "+text)
				continue
			}

			if listLine, ok := normalizePDFListLine(text); ok {
				out = append(out, listLine)
				continue
			}

			if detectPDFBoldBlock(block, bodyFont, bodyWeight) {
				out = append(out, "**"+text+"**")
				continue
			}
		}

		out = append(out, text)
	}

	return strings.Join(out, "\n")
}

func renderTokenLines(tokens []layoutToken) []pdfRenderLine {
	if len(tokens) == 0 {
		return nil
	}

	sorted := append([]layoutToken(nil), tokens...)
	sort.SliceStable(sorted, func(i, j int) bool {
		if math.Abs(sorted[i].bottom-sorted[j].bottom) > 1e-6 {
			return sorted[i].bottom < sorted[j].bottom
		}
		return sorted[i].x0 < sorted[j].x0
	})

	clustered := clusterByBottom(sorted, 3)
	clustered = normalizeMarkerLines(clustered)
	out := make([]pdfRenderLine, 0, len(clustered))

	for _, line := range clustered {
		sort.SliceStable(line.tokens, func(i, j int) bool { return line.tokens[i].x0 < line.tokens[j].x0 })

		lineX0 := math.NaN()
		lineX1 := math.NaN()
		maxFont := 0.0
		styledCount := 0
		boldCount := 0
		weightSum := 0.0
		weightChars := 0

		for _, tok := range line.tokens {
			if tok.text == "" {
				continue
			}
			if math.IsNaN(lineX0) || tok.x0 < lineX0 {
				lineX0 = tok.x0
			}
			if math.IsNaN(lineX1) || tok.x1 > lineX1 {
				lineX1 = tok.x1
			}

			if strings.TrimSpace(tok.text) != "" {
				if tok.fontSize > maxFont {
					maxFont = tok.fontSize
				}
				tokWeight := tok.fontWeight
				if tokWeight <= 0 {
					tokWeight = fontWeightFromName(tok.fontName)
				}
				if tokWeight <= 0 {
					tokWeight = 400
				}

				chars := len([]rune(strings.TrimSpace(tok.text)))
				if chars > 0 {
					weightSum += tokWeight * float64(chars)
					weightChars += chars
				}

				if tokWeight >= 600 || isBoldFontName(tok.fontName) {
					boldCount++
				}
				styledCount++
			}
		}

		text := renderPDFTextLine(line.tokens)
		if text == "" {
			continue
		}

		if maxFont <= 0 {
			maxFont = line.maxHeight
		}
		boldRatio := 0.0
		if styledCount > 0 {
			boldRatio = float64(boldCount) / float64(styledCount)
		}
		fontWeight := 400.0
		if weightChars > 0 {
			fontWeight = weightSum / float64(weightChars)
		}

		out = append(out, pdfRenderLine{
			text:       text,
			bottomAvg:  line.bottomAvg,
			maxHeight:  line.maxHeight,
			fontSize:   maxFont,
			fontWeight: fontWeight,
			boldRatio:  boldRatio,
			wordCount:  len(strings.Fields(text)),
			charCount:  countPDFContentRunes(text),
			x0:         lineX0,
			x1:         lineX1,
		})
	}

	return out
}

var pdfSuperscriptRuneMap = map[rune]rune{
	'0': '⁰',
	'1': '¹',
	'2': '²',
	'3': '³',
	'4': '⁴',
	'5': '⁵',
	'6': '⁶',
	'7': '⁷',
	'8': '⁸',
	'9': '⁹',
	'+': '⁺',
	'-': '⁻',
	'=': '⁼',
	'(': '⁽',
	')': '⁾',
	'n': 'ⁿ',
	'i': 'ⁱ',
}

func renderPDFTextLine(tokens []layoutToken) string {
	if len(tokens) == 0 {
		return ""
	}

	scriptClass := classifyPDFTokenScripts(tokens)
	var b strings.Builder
	lastX1 := math.NaN()
	lastFontSize := 0.0
	pendingSpace := false
	activeScript := 0
	lastText := ""

	for i, tok := range tokens {
		if tok.text == "" {
			continue
		}

		core := strings.TrimSpace(tok.text)
		if core == "" {
			if b.Len() > 0 {
				pendingSpace = true
			}
			continue
		}
		hasTrailingSpace := endsWithWhitespace(tok.text)

		gapSpace := false
		if !math.IsNaN(lastX1) {
			fontSize := lastFontSize
			if fontSize <= 0 {
				fontSize = tok.fontSize
			}
			if fontSize <= 0 {
				fontSize = 11
			}
			tolerance := fontSize * 0.15
			if tolerance < 1.0 {
				tolerance = 1.0
			}
			gap := tok.x0 - lastX1
			if gap > tolerance {
				gapSpace = shouldInsertPDFGapSpace(lastText, core)
			}
		}
		class := scriptClass[i]
		hasLeadingSpace := startsWithWhitespace(tok.text)

		if class == 0 {
			if b.Len() > 0 && (pendingSpace || gapSpace || hasLeadingSpace) {
				b.WriteByte(' ')
			}
			b.WriteString(core)
			activeScript = 0
		} else {
			attachGap := math.Max(2.4, tok.fontSize*0.25)
			continuation := activeScript == class && !math.IsNaN(lastX1) && tok.x0 <= lastX1+attachGap
			if b.Len() > 0 && !continuation && (pendingSpace || gapSpace || hasLeadingSpace) {
				b.WriteByte(' ')
			}

			if class < 0 {
				b.WriteString(formatPDFSubscript(core, continuation))
			} else {
				b.WriteString(formatPDFSuperscript(core, continuation))
			}
			activeScript = class
		}

		pendingSpace = hasTrailingSpace
		lastText = core
		if tok.fontSize > 0 {
			lastFontSize = tok.fontSize
		}
		if math.IsNaN(lastX1) || tok.x1 > lastX1 {
			lastX1 = tok.x1
		}
	}

	return strings.TrimSpace(b.String())
}

func shouldInsertPDFGapSpace(prevText, currentText string) bool {
	if prevText == "" || currentText == "" {
		return true
	}
	if endsWithPDFAttachedJoiner(prevText) {
		return false
	}
	if startsWithPDFAttachedPunctuation(currentText) {
		return false
	}
	return true
}

func startsWithPDFAttachedPunctuation(text string) bool {
	for _, r := range text {
		switch r {
		case ',', '.', ';', ':', '!', '?', '%', ')', ']', '}', '>', '°':
			return true
		}
		return false
	}
	return false
}

func endsWithPDFAttachedJoiner(text string) bool {
	runes := []rune(text)
	if len(runes) == 0 {
		return false
	}

	switch runes[len(runes)-1] {
	case '(', '[', '{', '<', '/', '-', '‐', '‑', '‒', '–', '—':
		return true
	}
	return false
}

func classifyPDFTokenScripts(tokens []layoutToken) []int {
	classes := make([]int, len(tokens))
	baseline, bodyFont, ok := detectPDFLineBaseline(tokens)
	if !ok || bodyFont <= 0 {
		return classes
	}

	baselineThreshold := math.Max(1.1, bodyFont*0.08)
	sizeFloor := math.Max(0.7, bodyFont*0.12)
	attachGap := math.Max(2.8, bodyFont*0.26)

	for i, tok := range tokens {
		trimmed := strings.TrimSpace(tok.text)
		if trimmed == "" || tok.fontSize <= 0 {
			continue
		}
		if len([]rune(trimmed)) > 16 || !containsPDFWordRune(trimmed) {
			continue
		}
		if tok.fontSize >= bodyFont-sizeFloor || tok.fontSize > bodyFont*0.92 {
			continue
		}

		delta := tok.bottom - baseline
		if math.Abs(delta) < baselineThreshold {
			continue
		}
		if !isAttachedScriptToken(tokens, i, baseline, bodyFont, baselineThreshold, attachGap) {
			continue
		}

		if delta > 0 {
			classes[i] = -1
			continue
		}
		classes[i] = 1
	}

	return classes
}

func detectPDFLineBaseline(tokens []layoutToken) (float64, float64, bool) {
	maxFont := 0.0
	for _, tok := range tokens {
		if strings.TrimSpace(tok.text) == "" || tok.fontSize <= 0 {
			continue
		}
		if tok.fontSize > maxFont {
			maxFont = tok.fontSize
		}
	}
	if maxFont <= 0 {
		return 0, 0, false
	}

	anchorsBottom := make([]float64, 0, len(tokens))
	anchorsFont := make([]float64, 0, len(tokens))
	allBottom := make([]float64, 0, len(tokens))
	allFont := make([]float64, 0, len(tokens))
	anchorFloor := maxFont * 0.92

	for _, tok := range tokens {
		if strings.TrimSpace(tok.text) == "" || tok.fontSize <= 0 {
			continue
		}

		allBottom = append(allBottom, tok.bottom)
		allFont = append(allFont, tok.fontSize)
		if tok.fontSize >= anchorFloor {
			anchorsBottom = append(anchorsBottom, tok.bottom)
			anchorsFont = append(anchorsFont, tok.fontSize)
		}
	}

	if len(allBottom) == 0 || len(allFont) == 0 {
		return 0, 0, false
	}
	if len(anchorsBottom) == 0 || len(anchorsFont) == 0 {
		anchorsBottom = allBottom
		anchorsFont = allFont
	}

	baseline := medianFloat64(append([]float64(nil), anchorsBottom...), 0)
	bodyFont := medianFloat64(append([]float64(nil), anchorsFont...), maxFont)
	if bodyFont <= 0 {
		bodyFont = maxFont
	}

	return baseline, bodyFont, true
}

func isAttachedScriptToken(tokens []layoutToken, index int, baseline float64, bodyFont float64, baselineThreshold float64, attachGap float64) bool {
	neighborAttached := func(neighbor layoutToken, gap float64) bool {
		if strings.TrimSpace(neighbor.text) == "" {
			return false
		}
		if gap < -math.Max(1.2, bodyFont*0.18) || gap > attachGap {
			return false
		}
		if neighbor.fontSize > 0 && neighbor.fontSize >= bodyFont*0.92 {
			return true
		}
		return math.Abs(neighbor.bottom-baseline) <= baselineThreshold
	}

	for i := index - 1; i >= 0; i-- {
		if strings.TrimSpace(tokens[i].text) == "" {
			continue
		}
		gap := tokens[index].x0 - tokens[i].x1
		if neighborAttached(tokens[i], gap) {
			return true
		}
		break
	}

	for i := index + 1; i < len(tokens); i++ {
		if strings.TrimSpace(tokens[i].text) == "" {
			continue
		}
		gap := tokens[i].x0 - tokens[index].x1
		if neighborAttached(tokens[i], gap) {
			return true
		}
		break
	}

	return false
}

func formatPDFSubscript(text string, continuation bool) string {
	if text == "" {
		return ""
	}
	if continuation {
		return text
	}
	if isSimpleScriptWord(text) {
		return "_" + text
	}
	return "_(" + text + ")"
}

func formatPDFSuperscript(text string, continuation bool) string {
	if text == "" {
		return ""
	}
	if mapped, ok := mapPDFSuperscript(text); ok {
		return mapped
	}
	if continuation {
		return text
	}
	return "^(" + text + ")"
}

func mapPDFSuperscript(text string) (string, bool) {
	if text == "" {
		return "", false
	}

	var b strings.Builder
	for _, r := range text {
		mapped, ok := pdfSuperscriptRuneMap[r]
		if !ok {
			mapped, ok = pdfSuperscriptRuneMap[unicode.ToLower(r)]
			if !ok {
				return "", false
			}
		}
		b.WriteRune(mapped)
	}

	return b.String(), true
}

func containsPDFWordRune(text string) bool {
	for _, r := range text {
		if unicode.IsLetter(r) || unicode.IsDigit(r) {
			return true
		}
	}
	return false
}

func isSimpleScriptWord(text string) bool {
	for _, r := range text {
		if unicode.IsLetter(r) || unicode.IsDigit(r) {
			continue
		}
		return false
	}
	return text != ""
}

func startsWithWhitespace(s string) bool {
	for _, r := range s {
		return unicode.IsSpace(r)
	}
	return false
}

func endsWithWhitespace(s string) bool {
	last := rune(0)
	hasRune := false
	for _, r := range s {
		last = r
		hasRune = true
	}
	if !hasRune {
		return false
	}
	return unicode.IsSpace(last)
}

func detectPDFBodyFontSize(lines []pdfRenderLine) float64 {
	bins := map[int]int{}
	weightedSum := 0.0
	weightedChars := 0
	sizes := make([]float64, 0, len(lines))
	for _, line := range lines {
		if line.fontSize <= 0 || isPDFPlaceholderLine(line.text) {
			continue
		}

		chars := line.charCount
		if chars <= 0 {
			chars = countPDFContentRunes(line.text)
		}
		if chars <= 0 {
			continue
		}

		bin := int(math.Round(line.fontSize * 2))
		bins[bin] += chars
		weightedSum += line.fontSize * float64(chars)
		weightedChars += chars
		sizes = append(sizes, line.fontSize)
	}

	if len(bins) == 0 {
		for _, line := range lines {
			if line.fontSize > 0 && !isPDFPlaceholderLine(line.text) {
				sizes = append(sizes, line.fontSize)
			}
		}
		return medianFloat64(sizes, 12)
	}

	mean := 12.0
	if weightedChars > 0 {
		mean = weightedSum / float64(weightedChars)
	}

	bestBin := 0
	bestChars := -1
	bestDistance := math.MaxFloat64
	for bin, chars := range bins {
		size := float64(bin) / 2
		distance := math.Abs(size - mean)
		if chars > bestChars || (chars == bestChars && distance < bestDistance) || (chars == bestChars && math.Abs(distance-bestDistance) < 1e-9 && bin < bestBin) {
			bestBin = bin
			bestChars = chars
			bestDistance = distance
		}
	}

	return float64(bestBin) / 2
}

func detectPDFBodyFontWeight(lines []pdfRenderLine, bodyFont float64) float64 {
	weightSum := 0.0
	weightChars := 0
	weights := make([]float64, 0, len(lines))
	for _, line := range lines {
		if line.fontWeight <= 0 || isPDFPlaceholderLine(line.text) {
			continue
		}

		chars := line.charCount
		if chars <= 0 {
			chars = countPDFContentRunes(line.text)
		}
		if chars <= 0 {
			continue
		}

		if bodyFont > 0 && line.fontSize > 0 && math.Abs(line.fontSize-bodyFont) > 1.0 {
			continue
		}
		if line.wordCount < 3 && chars < 14 {
			continue
		}

		weightSum += line.fontWeight * float64(chars)
		weightChars += chars
		weights = append(weights, line.fontWeight)
	}

	if weightChars > 0 {
		return weightSum / float64(weightChars)
	}

	for _, line := range lines {
		if line.fontWeight > 0 && !isPDFPlaceholderLine(line.text) {
			weights = append(weights, line.fontWeight)
		}
	}

	return medianFloat64(weights, 400)
}

func renderPDFBlocks(lines []pdfRenderLine) []pdfRenderBlock {
	if len(lines) == 0 {
		return nil
	}

	groups := make([][]pdfRenderLine, 0, len(lines))
	current := []pdfRenderLine{lines[0]}
	for i := 1; i < len(lines); i++ {
		prev := lines[i-1]
		line := lines[i]
		gap := line.bottomAvg - prev.bottomAvg - prev.maxHeight
		if gap < 0 {
			gap = 0
		}

		if shouldMergePDFLinesIntoBlock(prev, line, gap) {
			current = append(current, line)
			continue
		}

		groups = append(groups, current)
		current = []pdfRenderLine{line}
	}
	groups = append(groups, current)

	out := make([]pdfRenderBlock, 0, len(groups))
	for _, group := range groups {
		block := pdfRenderBlock{
			x0:          math.NaN(),
			x1:          math.NaN(),
			bottomFirst: group[0].bottomAvg,
			bottomLast:  group[len(group)-1].bottomAvg,
		}

		pieces := make([]string, 0, len(group))
		fontWeightSum := 0.0
		fontWeightChars := 0
		boldWeight := 0.0

		for _, line := range group {
			text := strings.TrimSpace(line.text)
			if text == "" {
				continue
			}

			pieces = append(pieces, text)
			block.lineCount++
			block.wordCount += line.wordCount

			chars := line.charCount
			if chars <= 0 {
				chars = countPDFContentRunes(text)
			}
			block.charCount += chars

			if line.fontSize > block.fontSize {
				block.fontSize = line.fontSize
			}
			if line.maxHeight > block.maxHeight {
				block.maxHeight = line.maxHeight
			}

			if !math.IsNaN(line.x0) && (math.IsNaN(block.x0) || line.x0 < block.x0) {
				block.x0 = line.x0
			}
			if !math.IsNaN(line.x1) && (math.IsNaN(block.x1) || line.x1 > block.x1) {
				block.x1 = line.x1
			}

			if line.fontWeight > 0 && chars > 0 {
				fontWeightSum += line.fontWeight * float64(chars)
				fontWeightChars += chars
			}
			if chars > 0 {
				boldWeight += line.boldRatio * float64(chars)
			}
		}

		if block.lineCount == 0 {
			continue
		}

		block.text = strings.Join(pieces, " ")
		if block.charCount <= 0 {
			block.charCount = countPDFContentRunes(block.text)
		}
		if fontWeightChars > 0 {
			block.fontWeight = fontWeightSum / float64(fontWeightChars)
		} else {
			block.fontWeight = 400
		}
		if block.charCount > 0 {
			block.boldRatio = boldWeight / float64(block.charCount)
		}

		level, ok := numberedSectionHeadingLevel(block.text)
		block.numberedLevel = level
		block.hasSectionNumber = ok

		out = append(out, block)
	}

	for i := 1; i < len(out); i++ {
		gap := out[i].bottomFirst - out[i-1].bottomLast - out[i-1].maxHeight
		if gap < 0 {
			gap = 0
		}
		out[i].gapBefore = gap
		out[i-1].gapAfter = gap
	}

	return out
}

func shouldMergePDFLinesIntoBlock(prev, line pdfRenderLine, gap float64) bool {
	prevText := strings.TrimSpace(prev.text)
	lineText := strings.TrimSpace(line.text)
	if prevText == "" || lineText == "" {
		return false
	}
	if isPDFPlaceholderLine(prevText) || isPDFPlaceholderLine(lineText) {
		return false
	}
	if _, ok := normalizePDFListLine(prevText); ok {
		return false
	}
	if _, ok := normalizePDFListLine(lineText); ok {
		return false
	}

	if gap > math.Max(8, prev.maxHeight*0.9) {
		return false
	}

	if prev.fontSize > 0 && line.fontSize > 0 {
		maxSize := math.Max(prev.fontSize, line.fontSize)
		if math.Abs(prev.fontSize-line.fontSize) > math.Max(1.3, maxSize*0.12) {
			return false
		}
	}

	if !math.IsNaN(prev.x0) && !math.IsNaN(line.x0) && math.Abs(prev.x0-line.x0) > 16 {
		return false
	}

	if strings.HasSuffix(prevText, ":") && prev.wordCount <= 10 {
		return false
	}

	if prev.wordCount <= 2 || line.wordCount <= 2 {
		return gap <= math.Max(3, prev.maxHeight*0.35)
	}

	return true
}

func detectPDFHeadingLevels(blocks []pdfRenderBlock, bodyFont float64, bodyWeight float64) map[int]int {
	if len(blocks) == 0 {
		return nil
	}

	candidates := make([]pdfHeadingCandidate, 0, len(blocks))
	for i, block := range blocks {
		text := strings.TrimSpace(block.text)
		if text == "" || containsPDFPlaceholderFragment(text) {
			continue
		}
		if looksLikePDFTOCEntry(text) {
			continue
		}
		if _, listLine := normalizePDFListLine(text); listLine && !block.hasSectionNumber {
			continue
		}

		ratio := 1.0
		if bodyFont > 0 && block.fontSize > 0 {
			ratio = block.fontSize / bodyFont
		}
		sizeDelta := block.fontSize - bodyFont

		score := 0.0
		switch {
		case sizeDelta >= 3:
			score += 2.5
		case sizeDelta >= 2:
			score += 2.0
		case sizeDelta >= 1.5:
			score += 1.5
		case sizeDelta >= 1:
			score += 0.8
		}

		if block.fontWeight >= bodyWeight+90 || block.boldRatio >= 0.7 {
			score += 1
		}
		if bodyFont > 0 && block.gapBefore > bodyFont*0.20 {
			score += 1
		}
		if bodyFont > 0 && block.gapAfter > bodyFont*0.16 {
			score += 0.6
		}
		if block.wordCount <= 10 {
			score += 1
		}
		if block.wordCount <= 6 {
			score += 0.4
		}
		if block.lineCount == 1 {
			score += 0.2
		}
		if block.hasSectionNumber {
			score += 2
		}

		if strings.HasSuffix(text, ".") || strings.HasSuffix(text, "?") || strings.HasSuffix(text, "!") {
			if block.wordCount > 6 {
				score -= 1.8
			} else {
				score -= 0.6
			}
		}
		if block.wordCount > 16 {
			score -= 2
		}
		if block.wordCount > 22 {
			score -= 3
		}
		if ratio < 1.05 && !block.hasSectionNumber {
			score -= 2
		}

		if block.hasSectionNumber {
			if score < 2 {
				continue
			}
		} else {
			if sizeDelta < 1 && ratio < 1.08 {
				continue
			}
			if score < 3 {
				continue
			}
			if sizeDelta < 1.5 && bodyFont > 0 && block.gapBefore < bodyFont*0.14 {
				continue
			}
		}

		chars := block.charCount
		if chars <= 0 {
			chars = 1
		}
		explicitLevel := 0
		if block.hasSectionNumber {
			explicitLevel = block.numberedLevel
		}

		candidates = append(candidates, pdfHeadingCandidate{
			index:         i,
			weight:        chars,
			explicitLevel: explicitLevel,
		})
	}

	if len(candidates) == 0 {
		return nil
	}

	levels := assignPDFHeadingTierLevels(blocks, candidates)
	if len(levels) == 0 {
		return nil
	}

	for _, c := range candidates {
		if c.explicitLevel <= 0 {
			continue
		}
		level := max(min(c.explicitLevel, 6), 1)
		levels[c.index] = level
	}

	return levels
}

func assignPDFHeadingTierLevels(blocks []pdfRenderBlock, candidates []pdfHeadingCandidate) map[int]int {
	bins := map[int]int{}
	for _, c := range candidates {
		if c.index < 0 || c.index >= len(blocks) {
			continue
		}
		size := blocks[c.index].fontSize
		if size <= 0 {
			continue
		}
		bin := int(math.Round(size * 2))
		weight := c.weight
		if weight <= 0 {
			weight = 1
		}
		bins[bin] += weight
	}

	type tier struct {
		size   float64
		weight int
	}

	tiers := make([]tier, 0, len(bins))
	if len(bins) > 0 {
		rankedBins := make([]int, 0, len(bins))
		for bin := range bins {
			rankedBins = append(rankedBins, bin)
		}
		sort.Slice(rankedBins, func(i, j int) bool { return rankedBins[i] > rankedBins[j] })

		for _, bin := range rankedBins {
			size := float64(bin) / 2
			weight := bins[bin]
			if len(tiers) == 0 {
				tiers = append(tiers, tier{size: size, weight: weight})
				continue
			}

			last := &tiers[len(tiers)-1]
			if last.size-size < 0.9 {
				total := last.weight + weight
				if total > 0 {
					last.size = (last.size*float64(last.weight) + size*float64(weight)) / float64(total)
					last.weight = total
				}
				continue
			}

			tiers = append(tiers, tier{size: size, weight: weight})
		}
	}

	if len(tiers) == 0 {
		return nil
	}
	if len(tiers) > 6 {
		tiers = tiers[:6]
	}

	out := make(map[int]int, len(candidates))
	for _, c := range candidates {
		if c.index < 0 || c.index >= len(blocks) {
			continue
		}
		size := blocks[c.index].fontSize
		if size <= 0 {
			out[c.index] = 1
			continue
		}

		bestTier := 0
		bestDistance := math.MaxFloat64
		for i, t := range tiers {
			distance := math.Abs(size - t.size)
			if distance < bestDistance {
				bestDistance = distance
				bestTier = i
			}
		}
		out[c.index] = bestTier + 1
	}

	return out
}

func detectPDFBoldBlock(block pdfRenderBlock, bodyFont float64, bodyWeight float64) bool {
	text := strings.TrimSpace(block.text)
	if text == "" || block.wordCount == 0 || block.wordCount > 12 {
		return false
	}

	trimmedLower := strings.ToLower(text)
	if strings.HasPrefix(trimmedLower, "- ") || strings.HasPrefix(trimmedLower, "* ") || strings.HasPrefix(trimmedLower, "• ") || pdfNumberedListLineRe.MatchString(text) {
		return false
	}
	if strings.HasSuffix(text, ".") || strings.HasSuffix(text, "?") || strings.HasSuffix(text, "!") {
		if block.wordCount > 6 {
			return false
		}
	}

	ratio := 1.0
	if bodyFont > 0 && block.fontSize > 0 {
		ratio = block.fontSize / bodyFont
	}
	if ratio >= 1.12 {
		return false
	}

	if bodyWeight <= 0 {
		bodyWeight = 400
	}
	weightDelta := block.fontWeight - bodyWeight
	if weightDelta < 0 {
		weightDelta = 0
	}

	if bodyFont > 0 && block.gapBefore > bodyFont*0.22 && block.gapAfter > bodyFont*0.18 {
		return false
	}

	return weightDelta >= 120 || (block.boldRatio >= 0.9 && block.wordCount <= 8 && ratio >= 0.95)
}

func countPDFContentRunes(s string) int {
	return len([]rune(strings.Join(strings.Fields(s), "")))
}

func medianFloat64(values []float64, fallback float64) float64 {
	if len(values) == 0 {
		return fallback
	}

	sort.Float64s(values)
	mid := len(values) / 2
	if len(values)%2 == 1 {
		return values[mid]
	}
	return (values[mid-1] + values[mid]) / 2
}

func numberedSectionHeadingLevel(text string) (int, bool) {
	text = strings.TrimSpace(text)
	if text == "" || strings.Contains(text, "...") {
		return 0, false
	}

	m := pdfSectionHeadingRe.FindStringSubmatch(text)
	if len(m) != 3 {
		return 0, false
	}

	numbering := strings.TrimSuffix(strings.TrimSpace(m[1]), ".")
	title := strings.TrimSpace(m[2])
	if numbering == "" || title == "" || strings.Contains(title, "...") {
		return 0, false
	}
	if strings.HasSuffix(title, ".") && len(strings.Fields(title)) > 5 {
		return 0, false
	}

	depth := strings.Count(numbering, ".") + 1
	if depth < 1 {
		return 0, false
	}
	if depth > 6 {
		depth = 6
	}
	return depth, true
}

func isPDFPlaceholderLine(text string) bool {
	text = strings.TrimSpace(text)
	return strings.HasPrefix(text, "<") && strings.HasSuffix(text, ">")
}

func containsPDFPlaceholderFragment(text string) bool {
	text = strings.TrimSpace(text)
	if text == "" {
		return false
	}
	if isPDFPlaceholderLine(text) {
		return true
	}
	return strings.Contains(text, `<math id="`) || strings.Contains(text, `<img id="`)
}

func looksLikePDFTOCEntry(text string) bool {
	text = strings.TrimSpace(text)
	if text == "" {
		return false
	}
	if !pdfTOCPageTailRe.MatchString(text) {
		return false
	}

	if pdfTOCDotLeaderRe.MatchString(text) {
		return true
	}

	m := pdfSectionHeadingRe.FindStringSubmatch(text)
	if len(m) != 3 {
		return false
	}
	parts := strings.Fields(strings.TrimSpace(m[2]))
	if len(parts) == 0 {
		return false
	}
	last := strings.Trim(parts[len(parts)-1], ").")
	if !pdfTOCPageTailRe.MatchString(last) {
		return false
	}
	if len(parts) > 10 {
		return false
	}
	return true
}

func normalizePDFListLine(text string) (string, bool) {
	text = strings.TrimSpace(text)
	if text == "" {
		return "", false
	}

	if pdfNumberedListLineRe.MatchString(text) {
		return text, true
	}

	if strings.HasPrefix(text, "•") || strings.HasPrefix(text, "●") || strings.HasPrefix(text, "▪") || strings.HasPrefix(text, "◦") {
		runes := []rune(text)
		if len(runes) < 2 {
			return "", false
		}
		rest := strings.TrimSpace(string(runes[1:]))
		if rest == "" {
			return "", false
		}
		return "- " + rest, true
	}

	if strings.HasPrefix(text, "-") || strings.HasPrefix(text, "*") {
		rest := strings.TrimSpace(text[1:])
		if rest == "" {
			return "", false
		}
		return "- " + rest, true
	}

	return "", false
}

func compressExtractionNewlines(text string) string {
	if text == "" {
		return text
	}

	parts := strings.Split(text, "\f")
	for i := range parts {
		parts[i] = collapseTripleNewlines(parts[i])
	}
	return strings.Join(parts, "\f")
}

func collapseTripleNewlines(s string) string {
	if !strings.Contains(s, "\n\n\n") {
		return s
	}

	var b strings.Builder
	b.Grow(len(s))
	run := 0

	for _, r := range s {
		if r == '\n' {
			run++
			if run <= 2 {
				b.WriteByte('\n')
			}
			continue
		}

		run = 0
		b.WriteRune(r)
	}

	return b.String()
}

func clusterByBottom(tokens []layoutToken, tolerance float64) []tokenLine {
	if len(tokens) == 0 {
		return nil
	}
	out := make([]tokenLine, 0)
	cur := []layoutToken{tokens[0]}
	bottomAvg := tokens[0].bottom
	maxHeight := tokens[0].bottom - tokens[0].top
	for i := 1; i < len(tokens); i++ {
		if tokens[i].bottom <= bottomAvg+tolerance {
			cur = append(cur, tokens[i])
			sum := 0.0
			for _, tok := range cur {
				sum += tok.bottom
			}
			bottomAvg = sum / float64(len(cur))
			h := tokens[i].bottom - tokens[i].top
			if h > maxHeight {
				maxHeight = h
			}
		} else {
			out = append(out, tokenLine{tokens: cur, bottomAvg: bottomAvg, maxHeight: maxHeight})
			cur = []layoutToken{tokens[i]}
			bottomAvg = tokens[i].bottom
			maxHeight = tokens[i].bottom - tokens[i].top
		}
	}
	out = append(out, tokenLine{tokens: cur, bottomAvg: bottomAvg, maxHeight: maxHeight})
	return out
}

func normalizeMarkerLines(lines []tokenLine) []tokenLine {
	if len(lines) < 2 {
		return lines
	}

	isMarker := func(s string) bool {
		s = strings.TrimSpace(s)
		if s == "" || len([]rune(s)) > 2 {
			return false
		}
		for _, r := range s {
			if (r < '0' || r > '9') && (r < 'A' || r > 'Z') && (r < 'a' || r > 'z') {
				return false
			}
		}
		return true
	}

	lineBounds := func(line tokenLine) (float64, float64, bool) {
		minX := math.NaN()
		maxX := math.NaN()
		for _, tok := range line.tokens {
			if strings.TrimSpace(tok.text) == "" {
				continue
			}
			if math.IsNaN(minX) || tok.x0 < minX {
				minX = tok.x0
			}
			if math.IsNaN(maxX) || tok.x1 > maxX {
				maxX = tok.x1
			}
		}
		if math.IsNaN(minX) || math.IsNaN(maxX) {
			return 0, 0, false
		}
		return minX, maxX, true
	}

	attachedToLine := func(tok layoutToken, line tokenLine) (bool, float64) {
		lineMinX, lineMaxX, ok := lineBounds(line)
		if !ok {
			return false, math.MaxFloat64
		}

		attachThreshold := math.Max(6, line.maxHeight*0.6)
		if tok.x0 >= lineMaxX-1 {
			gap := tok.x0 - lineMaxX
			if gap <= attachThreshold {
				return true, gap
			}
		}
		if lineMinX >= tok.x1-1 {
			gap := lineMinX - tok.x1
			if gap <= attachThreshold {
				return true, gap
			}
		}

		if tok.x0 <= lineMaxX && tok.x1 >= lineMinX {
			return true, 0
		}

		return false, math.MaxFloat64
	}

	isLikelyShiftedScript := func(tok layoutToken, prevLine tokenLine, hasPrev bool, nextLine tokenLine, hasNext bool) bool {
		if !hasPrev && !hasNext {
			return false
		}

		text := strings.TrimSpace(tok.text)
		if text == "" || len([]rune(text)) > 14 || strings.Contains(text, " ") {
			return false
		}

		if !containsPDFWordRune(text) {
			return false
		}
		for _, r := range text {
			if unicode.IsLetter(r) || unicode.IsDigit(r) {
				continue
			}
			if r == '+' || r == '-' || r == '=' || r == '(' || r == ')' {
				continue
			}
			return false
		}

		tokHeight := tok.bottom - tok.top
		neighborHeight := 0.0
		if hasPrev && prevLine.maxHeight > neighborHeight {
			neighborHeight = prevLine.maxHeight
		}
		if hasNext && nextLine.maxHeight > neighborHeight {
			neighborHeight = nextLine.maxHeight
		}
		if neighborHeight <= 0 {
			return false
		}
		if tokHeight >= neighborHeight*0.95 {
			return false
		}

		dMin := math.MaxFloat64
		if hasPrev {
			dMin = math.Min(dMin, math.Abs(tok.bottom-prevLine.bottomAvg))
		}
		if hasNext {
			dMin = math.Min(dMin, math.Abs(tok.bottom-nextLine.bottomAvg))
		}
		if dMin == math.MaxFloat64 {
			return false
		}
		if dMin < math.Max(0.9, neighborHeight*0.08) {
			return false
		}
		if dMin > math.Max(8, neighborHeight*1.1) {
			return false
		}

		return true
	}

	recompute := func(i int) {
		if i < 0 || i >= len(lines) || len(lines[i].tokens) == 0 {
			return
		}
		sum := 0.0
		maxH := 0.0
		for _, tok := range lines[i].tokens {
			sum += tok.bottom
			h := tok.bottom - tok.top
			if h > maxH {
				maxH = h
			}
		}
		lines[i].bottomAvg = sum / float64(len(lines[i].tokens))
		lines[i].maxHeight = maxH
	}

	removed := make([]bool, len(lines))
	for i := range lines {
		if removed[i] {
			continue
		}

		idx := -1
		for j, tok := range lines[i].tokens {
			if strings.TrimSpace(tok.text) == "" {
				continue
			}
			if idx != -1 {
				idx = -1
				break
			}
			idx = j
		}
		if idx == -1 {
			continue
		}

		tok := lines[i].tokens[idx]

		prev := i - 1
		next := i + 1
		for prev >= 0 && removed[prev] {
			prev--
		}
		for next < len(lines) && removed[next] {
			next++
		}
		hasPrev := prev >= 0
		hasNext := next < len(lines)
		if !hasPrev && !hasNext {
			continue
		}

		isMarkerToken := isMarker(tok.text)
		var prevLine tokenLine
		var nextLine tokenLine
		if hasPrev {
			prevLine = lines[prev]
		}
		if hasNext {
			nextLine = lines[next]
		}

		isShiftedScript := isLikelyShiftedScript(tok, prevLine, hasPrev, nextLine, hasNext)
		if !isMarkerToken && !isShiftedScript {
			continue
		}

		dPrev := math.MaxFloat64
		dNext := math.MaxFloat64
		neighborMaxHeight := 0.0
		if hasPrev {
			dPrev = math.Abs(tok.bottom - prevLine.bottomAvg)
			neighborMaxHeight = math.Max(neighborMaxHeight, prevLine.maxHeight)
		}
		if hasNext {
			dNext = math.Abs(tok.bottom - nextLine.bottomAvg)
			neighborMaxHeight = math.Max(neighborMaxHeight, nextLine.maxHeight)
		}
		if neighborMaxHeight <= 0 {
			neighborMaxHeight = tok.bottom - tok.top
		}

		closestDist := math.Min(dPrev, dNext)
		threshold := math.Max(6, 0.8*neighborMaxHeight)
		if !isShiftedScript && closestDist > threshold {
			continue
		}
		if isShiftedScript && closestDist > math.Max(threshold, 10) {
			continue
		}

		attachPrev, prevGap := false, math.MaxFloat64
		if hasPrev {
			attachPrev, prevGap = attachedToLine(tok, prevLine)
		}
		attachNext, nextGap := false, math.MaxFloat64
		if hasNext {
			attachNext, nextGap = attachedToLine(tok, nextLine)
		}
		if isShiftedScript && !attachPrev && !attachNext {
			continue
		}

		target := prev
		if isShiftedScript {
			switch {
			case hasPrev && attachPrev && (!hasNext || !attachNext):
				target = prev
			case hasNext && attachNext && (!hasPrev || !attachPrev):
				target = next
			case hasPrev && hasNext && attachPrev && attachNext:
				if nextGap < prevGap || (math.Abs(nextGap-prevGap) < 1e-6 && dNext < dPrev) {
					target = next
				}
			default:
				if hasNext && (!hasPrev || dNext < dPrev) {
					target = next
				} else if !hasPrev && hasNext {
					target = next
				}
			}
		} else if hasNext && (!hasPrev || dNext < dPrev) {
			target = next
		} else if !hasPrev && hasNext {
			target = next
		}

		lines[target].tokens = append(lines[target].tokens, tok)
		recompute(target)
		removed[i] = true
	}

	out := make([]tokenLine, 0, len(lines))
	for i, line := range lines {
		if !removed[i] {
			out = append(out, line)
		}
	}
	return out
}
