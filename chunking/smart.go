package chunking

import (
	"regexp"
	"strings"
	"unicode"
	"unicode/utf8"
)

var (
	markdownTableSeparatorRe = regexp.MustCompile(`^:?-{3,}:?$`)
	htmlTableRowRe           = regexp.MustCompile(`(?is)<tr\b[^>]*>.*?</tr>`)
	attachableTinyChunkRe    = regexp.MustCompile(`(?i)^(anhang|appendix|kapitel|chapter|section)\b`)
)

func smartChunk(text string, params Params) []string {
	maxLength := params.Limit
	softLimit := maxLength
	chunks := splitRecursively(text, DefaultSmartSignals(), 0, maxLength, softLimit, !params.Smart.DisableHardCut)
	chunks = cleanChunks(chunks)
	chunks = mergeTinyChunks(chunks, maxLength, softLimit)
	return cleanChunks(chunks)
}

func splitRecursively(text string, signals []Signal, level int, maxLength int, softLimit int, enableHardCut bool) []string {
	text = strings.TrimSpace(text)
	if text == "" {
		return nil
	}

	if tableChunks, ok := splitSingleTableChunk(text, maxLength, softLimit); ok {
		return cleanChunks(tableChunks)
	}

	if parts, ok := splitAroundHTMLTables(text); ok {
		out := make([]string, 0, len(parts))
		for _, part := range parts {
			part = strings.TrimSpace(part)
			if part == "" {
				continue
			}
			out = append(out, splitRecursively(part, signals, level, maxLength, softLimit, enableHardCut)...)
		}
		if len(out) > 0 {
			return cleanChunks(out)
		}
	}

	if wordCount(text) <= softLimit {
		return []string{text}
	}

	if level >= len(signals) {
		if !enableHardCut {
			return []string{text}
		}
		return hardBreakAfterWord(text, maxLength, softLimit)
	}

	segments := splitBySignal(text, signals[level])
	if len(segments) <= 1 {
		return splitRecursively(text, signals, level+1, maxLength, softLimit, enableHardCut)
	}

	merged := mergeSegments(segments, maxLength, softLimit)
	if len(merged) == 0 {
		if !enableHardCut {
			return []string{text}
		}
		return hardBreakAfterWord(text, maxLength, softLimit)
	}

	out := make([]string, 0, len(merged))
	for _, chunk := range merged {
		chunk = strings.TrimSpace(chunk)
		if chunk == "" {
			continue
		}

		if tableChunks, ok := splitSingleTableChunk(chunk, maxLength, softLimit); ok {
			out = append(out, cleanChunks(tableChunks)...)
			continue
		}

		if wordCount(chunk) > softLimit {
			out = append(out, splitRecursively(chunk, signals, level+1, maxLength, softLimit, enableHardCut)...)
			continue
		}

		out = append(out, chunk)
	}

	if len(out) == 0 {
		if !enableHardCut {
			return []string{text}
		}
		return hardBreakAfterWord(text, maxLength, softLimit)
	}

	return out
}

func splitAroundHTMLTables(text string) ([]string, bool) {
	lower := strings.ToLower(text)
	if !strings.Contains(lower, "<table") || !strings.Contains(lower, "</table>") {
		return nil, false
	}

	parts := make([]string, 0, 8)
	pos := 0
	for pos < len(text) {
		startRel := strings.Index(lower[pos:], "<table")
		if startRel < 0 {
			break
		}
		start := pos + startRel
		if strings.TrimSpace(text[pos:start]) != "" {
			parts = append(parts, text[pos:start])
		}

		endRel := strings.Index(lower[start:], "</table>")
		if endRel < 0 {
			return nil, false
		}
		end := start + endRel + len("</table>")
		parts = append(parts, text[start:end])
		pos = end
	}

	if strings.TrimSpace(text[pos:]) != "" {
		parts = append(parts, text[pos:])
	}

	if len(parts) <= 1 {
		return nil, false
	}

	return parts, true
}

func mergeTinyChunks(chunks []string, maxLength int, softLimit int) []string {
	if len(chunks) < 2 {
		return chunks
	}

	tinyLimit := tinyChunkWordLimit(maxLength)
	out := make([]string, 0, len(chunks))

	for _, chunk := range chunks {
		chunk = strings.TrimSpace(chunk)
		if chunk == "" {
			continue
		}

		if len(out) > 0 && wordCount(chunk) <= tinyLimit {
			prev := out[len(out)-1]
			merged := strings.TrimSpace(prev + "\n" + chunk)
			if canMergeTinyChunk(chunk, prev, merged, maxLength, softLimit, tinyLimit) {
				out[len(out)-1] = merged
				continue
			}
		}

		out = append(out, chunk)
	}

	for len(out) >= 2 && wordCount(out[0]) <= tinyLimit {
		next := out[1]
		merged := strings.TrimSpace(out[0] + "\n" + next)
		if !canMergeTinyChunk(out[0], next, merged, maxLength, softLimit, tinyLimit) {
			break
		}

		out[1] = merged
		out = out[1:]
	}

	return out
}

func canMergeTinyChunk(tinyChunk string, neighbor string, merged string, maxLength int, softLimit int, tinyLimit int) bool {
	mergedWords := wordCount(merged)
	if mergedWords <= softLimit {
		return true
	}

	if !isAttachableTinyChunk(tinyChunk) {
		return false
	}

	return mergedWords <= softLimit+tinyLimit || strings.Contains(neighbor, "</table>") || wordCount(neighbor) >= maxLength
}

func tinyChunkWordLimit(maxLength int) int {
	if maxLength <= 0 {
		return 4
	}
	limit := maxLength / 7
	if limit < 4 {
		limit = 4
	}
	if limit > 14 {
		limit = 14
	}
	return limit
}

func isAttachableTinyChunk(chunk string) bool {
	chunk = strings.TrimSpace(chunk)
	if chunk == "" {
		return false
	}

	lineCount := 1
	for _, r := range chunk {
		if r == '\n' {
			lineCount++
		}
	}
	if lineCount > 2 {
		return false
	}

	if strings.HasPrefix(chunk, "#") {
		return true
	}
	if strings.Contains(chunk, ":") {
		return true
	}
	return attachableTinyChunkRe.MatchString(chunk)
}

func splitBySignal(text string, signal Signal) []string {
	name := canonicalSignalName(signal.Name)

	switch name {
	case SignalDoubleEmptyLine:
		return splitByDoubleEmptyLines(text)
	case SignalMarkdownHeading:
		return splitByMarkdownHeadings(text, signal.Delimiters)
	case SignalLineBreak:
		delimiters := signal.Delimiters
		if len(delimiters) == 0 || onlyNewlineDelimiters(delimiters) {
			return splitBySingleEmptyLines(text)
		}
		return splitByDelimiters(text, delimiters)
	case SignalSentenceEnd:
		delimiters := signal.Delimiters
		if len(delimiters) == 0 {
			delimiters = []string{".", "!", "?"}
		}
		return splitBySentenceEndings(text, delimiters)
	case SignalWordBreak:
		return splitByWhitespace(text)
	default:
		if len(signal.Delimiters) == 0 {
			return []string{text}
		}
		return splitByDelimiters(text, signal.Delimiters)
	}
}

func onlyNewlineDelimiters(delimiters []string) bool {
	if len(delimiters) == 0 {
		return true
	}
	for _, delimiter := range delimiters {
		delimiter = strings.TrimSpace(strings.ReplaceAll(delimiter, "\r", ""))
		if delimiter == "" {
			continue
		}
		if delimiter != "\n" {
			return false
		}
	}
	return true
}

func splitBySingleEmptyLines(text string) []string {
	normalized := strings.ReplaceAll(text, "\r\n", "\n")
	if !strings.Contains(normalized, "\n") {
		return []string{text}
	}

	lines := strings.SplitAfter(normalized, "\n")
	if len(lines) <= 1 {
		return []string{text}
	}

	parts := make([]string, 0, 8)
	var current strings.Builder

	flush := func() {
		chunk := current.String()
		if strings.TrimSpace(chunk) != "" {
			parts = append(parts, chunk)
		}
		current.Reset()
	}

	for i := 0; i < len(lines); i++ {
		line := lines[i]
		if isBlankLine(line) {
			j := i
			for j < len(lines) && isBlankLine(lines[j]) {
				j++
			}
			blankRun := j - i

			if blankRun == 1 {
				current.WriteString(line)
				flush()
			} else {
				for k := i; k < j; k++ {
					current.WriteString(lines[k])
				}
			}

			i = j - 1
			continue
		}

		current.WriteString(line)
	}

	if current.Len() > 0 {
		flush()
	}

	if len(parts) == 0 {
		return []string{text}
	}

	return parts
}

func isBlankLine(line string) bool {
	line = strings.TrimRight(line, "\n")
	line = strings.TrimRight(line, "\r")
	return strings.TrimSpace(line) == ""
}

func splitByDoubleEmptyLines(text string) []string {
	normalized := strings.ReplaceAll(text, "\r\n", "\n")
	if !strings.Contains(normalized, "\n") {
		return []string{text}
	}

	lines := strings.SplitAfter(normalized, "\n")
	if len(lines) <= 1 {
		return []string{text}
	}

	parts := make([]string, 0, 8)
	var current strings.Builder

	flush := func() {
		chunk := current.String()
		if strings.TrimSpace(chunk) != "" {
			parts = append(parts, chunk)
		}
		current.Reset()
	}

	for i := 0; i < len(lines); i++ {
		line := lines[i]
		if isBlankLine(line) {
			j := i
			for j < len(lines) && isBlankLine(lines[j]) {
				j++
			}
			blankRun := j - i

			for k := i; k < j; k++ {
				current.WriteString(lines[k])
			}

			if blankRun >= 2 || (blankRun == 1 && isSpreadDoubleEmptyDelimiterLine(line)) {
				flush()
			}

			i = j - 1
			continue
		}

		current.WriteString(line)
	}

	if current.Len() > 0 {
		flush()
	}

	if len(parts) == 0 {
		return []string{text}
	}

	return parts
}

func isSpreadDoubleEmptyDelimiterLine(line string) bool {
	line = strings.TrimRight(line, "\n")
	line = strings.TrimRight(line, "\r")
	if line == "" {
		return false
	}
	return strings.Trim(line, " \t") == ""
}

func splitByMarkdownHeadings(text string, prefixes []string) []string {
	prefixes = dedupeNonEmpty(prefixes)
	if len(prefixes) == 0 {
		prefixes = []string{"#", "##", "###", "####", "#####", "######"}
	}

	boundaries := make([]int, 0, 8)

	for start := 0; start < len(text); {
		lineEnd := strings.IndexByte(text[start:], '\n')
		if lineEnd < 0 {
			lineEnd = len(text)
		} else {
			lineEnd = start + lineEnd + 1
		}

		line := text[start:lineEnd]
		if isMarkdownHeadingLine(line, prefixes) {
			boundaries = append(boundaries, start)
		}

		if lineEnd >= len(text) {
			break
		}
		start = lineEnd
	}

	if len(boundaries) == 0 {
		return []string{text}
	}

	parts := make([]string, 0, len(boundaries)+1)
	segmentStart := 0
	for _, boundary := range boundaries {
		if boundary == 0 {
			continue
		}
		parts = append(parts, text[segmentStart:boundary])
		segmentStart = boundary
	}
	parts = append(parts, text[segmentStart:])

	return parts
}

func isMarkdownHeadingLine(line string, prefixes []string) bool {
	trimmed := strings.TrimSpace(line)
	if trimmed == "" {
		return false
	}

	trimmed = strings.TrimLeft(trimmed, " \t")
	if strings.HasPrefix(trimmed, "```") {
		return false
	}

	for _, prefix := range prefixes {
		if strings.HasPrefix(trimmed, prefix) {
			rest := strings.TrimSpace(strings.TrimPrefix(trimmed, prefix))
			if rest != "" {
				return true
			}
			if len(trimmed) > len(prefix) {
				nextRune, _ := utf8.DecodeRuneInString(trimmed[len(prefix):])
				return unicode.IsDigit(nextRune)
			}
		}
	}

	return false
}

type markdownTableBlock struct {
	Prefix    string
	Header    string
	Separator string
	Rows      []string
}

type htmlTableBlock struct {
	Prefix     string
	OpenTag    string
	HeadingRow string
	Rows       []string
}

func splitSingleTableChunk(text string, maxLength int, softLimit int) ([]string, bool) {
	if table, ok := parseSingleMarkdownTable(text); ok {
		trimmed := strings.TrimSpace(strings.ReplaceAll(text, "\r\n", "\n"))
		if wordCount(trimmed) <= softLimit {
			return []string{trimmed}, true
		}
		return splitMarkdownTableBlock(table, maxLength, softLimit), true
	}

	if table, ok := parseSingleHTMLTable(text); ok {
		trimmed := strings.TrimSpace(text)
		if wordCount(trimmed) <= softLimit {
			return []string{trimmed}, true
		}
		return splitHTMLTableBlock(table, maxLength, softLimit), true
	}

	return nil, false
}

func parseSingleMarkdownTable(text string) (markdownTableBlock, bool) {
	normalized := strings.TrimSpace(strings.ReplaceAll(text, "\r\n", "\n"))
	if normalized == "" {
		return markdownTableBlock{}, false
	}

	lines := strings.Split(normalized, "\n")
	start := -1
	for i := 0; i+1 < len(lines); i++ {
		if !isMarkdownTableRowLine(lines[i]) {
			continue
		}
		if !isMarkdownTableSeparatorLine(lines[i+1]) {
			continue
		}
		start = i
		break
	}

	if start < 0 {
		return markdownTableBlock{}, false
	}

	end := start + 1
	for i := start + 2; i < len(lines); i++ {
		trimmed := strings.TrimSpace(lines[i])
		if trimmed == "" {
			if hasNonBlankLines(lines[i+1:]) {
				return markdownTableBlock{}, false
			}
			break
		}
		if !isMarkdownTableRowLine(lines[i]) {
			return markdownTableBlock{}, false
		}
		end = i
	}

	if end+1 < len(lines) && hasNonBlankLines(lines[end+1:]) {
		return markdownTableBlock{}, false
	}

	prefix := strings.TrimSpace(strings.Join(lines[:start], "\n"))
	rows := make([]string, 0, max(0, end-(start+1)))
	if start+2 <= end {
		for _, row := range lines[start+2 : end+1] {
			row = strings.TrimSpace(row)
			if row != "" {
				rows = append(rows, row)
			}
		}
	}

	return markdownTableBlock{
		Prefix:    prefix,
		Header:    strings.TrimSpace(lines[start]),
		Separator: strings.TrimSpace(lines[start+1]),
		Rows:      rows,
	}, true
}

func isMarkdownTableRowLine(line string) bool {
	line = strings.TrimSpace(line)
	if line == "" {
		return false
	}
	if strings.Count(line, "|") < 1 {
		return false
	}
	return true
}

func isMarkdownTableSeparatorLine(line string) bool {
	line = strings.TrimSpace(line)
	if line == "" {
		return false
	}

	trimmed := strings.Trim(line, "|")
	cells := strings.Split(trimmed, "|")
	if len(cells) < 2 {
		return false
	}

	matchedCells := 0
	for _, cell := range cells {
		cell = strings.TrimSpace(cell)
		if cell == "" {
			continue
		}
		if !markdownTableSeparatorRe.MatchString(cell) {
			return false
		}
		matchedCells++
	}

	return matchedCells >= 2
}

func hasNonBlankLines(lines []string) bool {
	for _, line := range lines {
		if strings.TrimSpace(line) != "" {
			return true
		}
	}
	return false
}

func splitMarkdownTableBlock(table markdownTableBlock, maxLength int, softLimit int) []string {
	leadParts := make([]string, 0, 3)
	if table.Prefix != "" {
		leadParts = append(leadParts, table.Prefix)
	}
	leadParts = append(leadParts, table.Header, table.Separator)
	lead := strings.Join(leadParts, "\n")
	leadLen := wordCount(lead)

	if len(table.Rows) == 0 {
		return cleanChunks(applyHardLimit(lead, maxLength))
	}

	out := make([]string, 0, len(table.Rows))
	current := lead
	currentHasRows := false
	currentRowsWords := 0
	rowSoftLimit := softLimit
	if rowSoftLimit < maxLength {
		rowSoftLimit = maxLength
	}

	for _, row := range table.Rows {
		row = strings.TrimSpace(row)
		if row == "" {
			continue
		}
		rowWords := wordCount(row)

		if !currentHasRows {
			current = lead + "\n" + row
			currentHasRows = true
			currentRowsWords = rowWords
			continue
		}

		if currentRowsWords+rowWords <= rowSoftLimit {
			current += "\n" + row
			currentRowsWords += rowWords
			continue
		}

		out = append(out, strings.TrimSpace(current))
		current = lead + "\n" + row
		currentHasRows = true
		currentRowsWords = rowWords
	}

	if currentHasRows {
		out = append(out, strings.TrimSpace(current))
	} else if len(out) == 0 && leadLen > 0 {
		out = append(out, strings.TrimSpace(lead))
	}

	return cleanChunks(out)
}

func parseSingleHTMLTable(text string) (htmlTableBlock, bool) {
	trimmed := strings.TrimSpace(text)
	if trimmed == "" {
		return htmlTableBlock{}, false
	}

	lower := strings.ToLower(trimmed)
	start := strings.Index(lower, "<table")
	if start < 0 {
		return htmlTableBlock{}, false
	}

	endStart := strings.LastIndex(lower, "</table>")
	if endStart < 0 || endStart < start {
		return htmlTableBlock{}, false
	}

	end := endStart + len("</table>")
	if strings.TrimSpace(trimmed[end:]) != "" {
		return htmlTableBlock{}, false
	}

	tableText := trimmed[start:end]
	openEnd := strings.Index(tableText, ">")
	if openEnd < 0 {
		return htmlTableBlock{}, false
	}

	openTag := strings.TrimSpace(tableText[:openEnd+1])
	inner := tableText[openEnd+1 : len(tableText)-len("</table>")]
	rows := htmlTableRowRe.FindAllString(inner, -1)
	if len(rows) == 0 {
		return htmlTableBlock{}, false
	}

	headingIndex := 0
	for i, row := range rows {
		if strings.Contains(strings.ToLower(row), "<th") {
			headingIndex = i
			break
		}
	}

	heading := strings.TrimSpace(rows[headingIndex])
	dataRows := make([]string, 0, len(rows)-1)
	for i, row := range rows {
		if i == headingIndex {
			continue
		}
		row = strings.TrimSpace(row)
		if row != "" {
			dataRows = append(dataRows, row)
		}
	}

	return htmlTableBlock{
		Prefix:     strings.TrimSpace(trimmed[:start]),
		OpenTag:    openTag,
		HeadingRow: heading,
		Rows:       dataRows,
	}, true
}

func splitHTMLTableBlock(table htmlTableBlock, maxLength int, softLimit int) []string {
	leadParts := make([]string, 0, 3)
	if table.Prefix != "" {
		leadParts = append(leadParts, table.Prefix)
	}
	leadParts = append(leadParts, table.OpenTag, table.HeadingRow)
	lead := strings.Join(leadParts, "\n")
	closeTag := "</table>"

	buildChunk := func(rows []string) string {
		parts := make([]string, 0, len(rows)+2)
		parts = append(parts, lead)
		parts = append(parts, rows...)
		parts = append(parts, closeTag)
		return strings.Join(parts, "\n")
	}

	if len(table.Rows) == 0 {
		return cleanChunks(applyHardLimit(buildChunk(nil), maxLength))
	}

	out := make([]string, 0, len(table.Rows))
	currentRows := make([]string, 0, 8)
	currentRowsWords := 0
	rowSoftLimit := softLimit
	if rowSoftLimit < maxLength {
		rowSoftLimit = maxLength
	}

	for _, row := range table.Rows {
		row = strings.TrimSpace(row)
		if row == "" {
			continue
		}
		rowWords := wordCount(row)

		if len(currentRows) == 0 {
			currentRows = []string{row}
			currentRowsWords = rowWords
			continue
		}

		if currentRowsWords+rowWords <= rowSoftLimit {
			currentRows = append(currentRows, row)
			currentRowsWords += rowWords
			continue
		}

		out = append(out, strings.TrimSpace(buildChunk(currentRows)))
		currentRows = []string{row}
		currentRowsWords = rowWords
	}

	if len(currentRows) > 0 {
		out = append(out, strings.TrimSpace(buildChunk(currentRows)))
	} else if len(out) == 0 {
		out = append(out, strings.TrimSpace(buildChunk(nil)))
	}

	return cleanChunks(out)
}

func hardBreakAfterWord(text string, maxLength int, softLimit int) []string {
	text = strings.TrimSpace(text)
	if text == "" {
		return nil
	}

	segments := splitByWhitespace(text)
	if len(segments) <= 1 {
		return cleanChunks(applyHardLimit(text, maxLength))
	}

	merged := mergeSegments(segments, maxLength, softLimit)
	out := make([]string, 0, len(merged))
	for _, chunk := range merged {
		chunk = strings.TrimSpace(chunk)
		if chunk == "" {
			continue
		}
		if wordCount(chunk) > softLimit {
			out = append(out, applyHardLimit(chunk, maxLength)...)
			continue
		}
		out = append(out, chunk)
	}

	return cleanChunks(out)
}
