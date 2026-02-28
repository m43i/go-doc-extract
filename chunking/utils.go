package chunking

import (
	"regexp"
	"strings"
	"unicode"
	"unicode/utf8"
)

var (
	whitespaceSeqRe      = regexp.MustCompile(`\s+`)
	dottedAbbrevSuffixRe = regexp.MustCompile(`(?i)(?:\b\pL\.){2,}$`)
)

func canonicalSignalName(name string) string {
	normalized := normalizeSignalName(name)
	switch normalized {
	case "double_empty_line", "double_empty_lines", "double_newline", "double_newlines":
		return SignalDoubleEmptyLine
	case "markdown_heading", "markdown_headings", "heading", "headings", "markdown":
		return SignalMarkdownHeading
	case "line_break", "line_breaks", "newline", "newlines", "line":
		return SignalLineBreak
	case "sentence_end", "sentence_ending", "sentence", "sentences":
		return SignalSentenceEnd
	case "word_break", "word", "words":
		return SignalWordBreak
	default:
		return normalized
	}
}

func normalizeSignalName(name string) string {
	name = strings.TrimSpace(strings.ToLower(name))
	if name == "" {
		return ""
	}
	name = strings.ReplaceAll(name, "-", "_")
	name = strings.ReplaceAll(name, " ", "_")
	for strings.Contains(name, "__") {
		name = strings.ReplaceAll(name, "__", "_")
	}
	return strings.Trim(name, "_")
}

func dedupeNonEmpty(delimiters []string) []string {
	if len(delimiters) == 0 {
		return nil
	}

	out := make([]string, 0, len(delimiters))
	seen := map[string]bool{}

	for _, delimiter := range delimiters {
		if delimiter == "" {
			continue
		}
		if seen[delimiter] {
			continue
		}
		seen[delimiter] = true
		out = append(out, delimiter)
	}

	return out
}

func splitBySentenceEndings(text string, delimiters []string) []string {
	marks := map[rune]bool{}
	for _, delimiter := range delimiters {
		r, _ := utf8.DecodeRuneInString(delimiter)
		if r == utf8.RuneError {
			continue
		}
		marks[r] = true
	}
	if len(marks) == 0 {
		marks['.'] = true
		marks['!'] = true
		marks['?'] = true
	}

	parts := make([]string, 0, 8)
	start := 0

	for i := 0; i < len(text); {
		r, size := utf8.DecodeRuneInString(text[i:])
		if marks[r] && isSentenceBoundary(text, i, r, size) {
			end := i + size
			for end < len(text) {
				nextRune, nextSize := utf8.DecodeRuneInString(text[end:])
				if nextRune == '"' || nextRune == '\'' || nextRune == ')' || nextRune == ']' || nextRune == '}' {
					end += nextSize
					continue
				}
				if unicode.IsSpace(nextRune) {
					end += nextSize
					continue
				}
				break
			}

			parts = append(parts, text[start:end])
			start = end
			i = end
			continue
		}

		i += size
	}

	if start < len(text) {
		parts = append(parts, text[start:])
	}

	if len(parts) == 0 {
		return []string{text}
	}

	return parts
}

func isSentenceBoundary(text string, index int, marker rune, markerSize int) bool {
	if marker == '.' {
		if next, ok := nextRuneAt(text, index+markerSize); ok && (unicode.IsLetter(next) || unicode.IsDigit(next)) {
			return false
		}

		if prev, ok := prevNonSpaceRune(text, index); ok && unicode.IsDigit(prev) {
			return false
		}
		if next, ok := nextNonSpaceRune(text, index+markerSize); ok && unicode.IsDigit(next) {
			return false
		}
		if dottedAbbrevSuffixRe.MatchString(text[:index+markerSize]) {
			return false
		}

		prevToken := prevWordToken(text, index)
		nextToken := nextWordToken(text, index+markerSize)

		if isShortformToken(prevToken) && nextToken != "" {
			return false
		}
	}

	_, ok := nextNonSpaceRune(text, index+markerSize)
	return ok || index+markerSize >= len(text)
}

func nextRuneAt(text string, index int) (rune, bool) {
	if index < 0 || index >= len(text) {
		return 0, false
	}
	r, _ := utf8.DecodeRuneInString(text[index:])
	if r == utf8.RuneError {
		return 0, false
	}
	return r, true
}

func prevWordToken(text string, index int) string {
	end := index
	for end > 0 {
		r, size := utf8.DecodeLastRuneInString(text[:end])
		if unicode.IsLetter(r) || unicode.IsDigit(r) {
			break
		}
		end -= size
	}
	start := end
	for start > 0 {
		r, size := utf8.DecodeLastRuneInString(text[:start])
		if !(unicode.IsLetter(r) || unicode.IsDigit(r)) {
			break
		}
		start -= size
	}
	if start >= end {
		return ""
	}
	return text[start:end]
}

func nextWordToken(text string, index int) string {
	start := index
	for start < len(text) {
		r, size := utf8.DecodeRuneInString(text[start:])
		if unicode.IsLetter(r) || unicode.IsDigit(r) {
			break
		}
		start += size
	}
	end := start
	for end < len(text) {
		r, size := utf8.DecodeRuneInString(text[end:])
		if !(unicode.IsLetter(r) || unicode.IsDigit(r)) {
			break
		}
		end += size
	}
	if end <= start {
		return ""
	}
	return text[start:end]
}

func prevNonSpaceRune(text string, index int) (rune, bool) {
	for i := index; i > 0; {
		r, size := utf8.DecodeLastRuneInString(text[:i])
		i -= size
		if unicode.IsSpace(r) {
			continue
		}
		return r, true
	}
	return 0, false
}

func nextNonSpaceRune(text string, index int) (rune, bool) {
	for i := index; i < len(text); {
		r, size := utf8.DecodeRuneInString(text[i:])
		i += size
		if unicode.IsSpace(r) {
			continue
		}
		return r, true
	}
	return 0, false
}

func splitByWhitespace(text string) []string {
	return splitByRegexDelimiters(text, whitespaceSeqRe)
}

func splitByRegexDelimiters(text string, re *regexp.Regexp) []string {
	matches := re.FindAllStringIndex(text, -1)
	if len(matches) == 0 {
		return []string{text}
	}

	parts := make([]string, 0, len(matches)+1)
	start := 0

	for _, match := range matches {
		end := match[1]
		if end <= start {
			continue
		}
		parts = append(parts, text[start:end])
		start = end
	}

	if start < len(text) {
		parts = append(parts, text[start:])
	}

	if len(parts) == 0 {
		return []string{text}
	}

	return parts
}

func splitByDelimiters(text string, delimiters []string) []string {
	delimiters = dedupeNonEmpty(delimiters)
	if len(delimiters) == 0 {
		return []string{text}
	}

	parts := make([]string, 0, 8)
	start := 0

	for start < len(text) {
		idx, delimiter := findNextDelimiter(text, start, delimiters)
		if idx < 0 {
			break
		}

		end := idx + len(delimiter)
		if end <= start {
			break
		}

		parts = append(parts, text[start:end])
		start = end
	}

	if start < len(text) {
		parts = append(parts, text[start:])
	}

	if len(parts) == 0 {
		return []string{text}
	}

	return parts
}

func findNextDelimiter(text string, start int, delimiters []string) (int, string) {
	bestIdx := -1
	bestDelimiter := ""

	for _, delimiter := range delimiters {
		idx := strings.Index(text[start:], delimiter)
		if idx < 0 {
			continue
		}

		absIdx := start + idx
		if bestIdx == -1 || absIdx < bestIdx || (absIdx == bestIdx && len(delimiter) > len(bestDelimiter)) {
			bestIdx = absIdx
			bestDelimiter = delimiter
		}
	}

	return bestIdx, bestDelimiter
}

func mergeSegments(segments []string, targetMax int, softLimit int) []string {
	if len(segments) == 0 {
		return nil
	}

	out := make([]string, 0, len(segments))
	current := ""
	currentLen := 0

	flush := func() {
		trimmed := strings.TrimSpace(current)
		if trimmed != "" {
			out = append(out, trimmed)
		}
		current = ""
		currentLen = 0
	}

	for _, segment := range segments {
		if segment == "" {
			continue
		}

		segmentLen := wordCount(segment)
		if currentLen == 0 {
			current = segment
			currentLen = segmentLen
			continue
		}

		candidateLen := currentLen + segmentLen
		if candidateLen <= targetMax {
			current += segment
			currentLen = candidateLen
			continue
		}

		if currentLen <= targetMax && candidateLen <= softLimit {
			current += segment
			currentLen = candidateLen
			continue
		}

		flush()
		current = segment
		currentLen = segmentLen
	}

	if currentLen > 0 {
		flush()
	}

	return out
}

func applyHardLimit(text string, maxLength int) []string {
	text = strings.TrimSpace(text)
	if text == "" {
		return nil
	}
	if maxLength <= 0 {
		return []string{text}
	}

	ranges := wordRanges(text)
	if len(ranges) == 0 || len(ranges) <= maxLength {
		return []string{text}
	}

	out := make([]string, 0, len(ranges)/maxLength+1)
	startByte := 0
	wordStart := 0

	for wordStart < len(ranges) {
		wordEnd := wordStart + maxLength
		if wordEnd > len(ranges) {
			wordEnd = len(ranges)
		}

		endByte := ranges[wordEnd-1].end
		if wordEnd < len(ranges) {
			nextWordStart := ranges[wordEnd].start
			for endByte < nextWordStart {
				r, size := utf8.DecodeRuneInString(text[endByte:])
				if !unicode.IsSpace(r) {
					break
				}
				endByte += size
			}
		} else {
			endByte = len(text)
		}

		if endByte <= startByte {
			endByte = ranges[wordEnd-1].end
			if endByte <= startByte {
				break
			}
		}

		part := strings.TrimSpace(text[startByte:endByte])
		if part != "" {
			out = append(out, part)
		}

		startByte = endByte
		wordStart = wordEnd
	}

	if startByte < len(text) {
		tail := strings.TrimSpace(text[startByte:])
		if tail != "" {
			out = append(out, tail)
		}
	}

	if len(out) == 0 {
		return []string{text}
	}

	return out
}

func cleanChunks(chunks []string) []string {
	if len(chunks) == 0 {
		return nil
	}

	out := make([]string, 0, len(chunks))
	for _, chunk := range chunks {
		trimmed := strings.TrimSpace(chunk)
		if trimmed == "" {
			continue
		}
		out = append(out, trimmed)
	}

	if len(out) == 0 {
		return nil
	}

	return out
}

type wordRange struct {
	start int
	end   int
}

func wordCount(text string) int {
	return len(wordRanges(text))
}

func wordRanges(text string) []wordRange {
	ranges := make([]wordRange, 0, 32)
	inTag := false

	for i := 0; i < len(text); {
		r, size := utf8.DecodeRuneInString(text[i:])
		if inTag {
			if r == '>' {
				inTag = false
			}
			i += size
			continue
		}

		if r == '<' {
			inTag = true
			i += size
			continue
		}

		if isWordRune(r) {
			start := i
			i += size
			for i < len(text) {
				next, nextSize := utf8.DecodeRuneInString(text[i:])
				if next == '<' || !isWordRune(next) {
					break
				}
				i += nextSize
			}
			ranges = append(ranges, wordRange{start: start, end: i})
			continue
		}

		i += size
	}

	return ranges
}

func isWordRune(r rune) bool {
	return unicode.IsLetter(r) || unicode.IsDigit(r)
}
