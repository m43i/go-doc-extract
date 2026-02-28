package heuristics

import (
	"regexp"
	"strings"
	"unicode"
)

var (
	digitSeqRe         = regexp.MustCompile(`\d+`)
	boundarySpaceSeqRe = regexp.MustCompile(`\s+`)
	pageLineRe         = regexp.MustCompile(`(?i)^(page\s+)?[-\s()]*\d+[a-z]?$`)
)

func splitForHeuristics(text string) segmentedText {
	if strings.Contains(text, "\f") {
		parts, trailing := splitWithDelimiter(text, "\f")
		return segmentedText{parts: parts, delimiter: "\f", trailing: trailing}
	}
	if strings.Contains(text, "\n\n") {
		parts, trailing := splitWithDelimiter(text, "\n\n")
		return segmentedText{parts: parts, delimiter: "\n\n", trailing: trailing}
	}
	return segmentedText{parts: []string{text}}
}

func splitWithDelimiter(text string, delimiter string) ([]string, bool) {
	trailing := strings.HasSuffix(text, delimiter)
	parts := strings.Split(text, delimiter)
	return parts, trailing
}

func joinSegments(seg segmentedText) string {
	out := strings.Join(seg.parts, seg.delimiter)
	if seg.trailing {
		out += seg.delimiter
	}
	return out
}

func wrapBoundary(text string, tag string, top bool) string {
	if strings.Contains(text, "<"+tag+">") {
		return text
	}

	seg := splitForHeuristics(text)
	if seg.delimiter == "" || len(seg.parts) < 3 {
		return text
	}

	if seg.delimiter == "\n\n" && averageNonEmptyLines(seg.parts) < 2 {
		return text
	}

	patterns := detectBoundaryPatterns(seg.parts, top)
	if len(patterns) == 0 {
		return text
	}

	changed := false
	for i := range seg.parts {
		updated, ok := wrapSectionBoundary(seg.parts[i], top, tag, patterns)
		if ok {
			seg.parts[i] = updated
			changed = true
		}
	}

	if !changed {
		return text
	}
	return joinSegments(seg)
}

func averageNonEmptyLines(parts []string) float64 {
	totalLines := 0
	totalParts := 0
	for _, p := range parts {
		lines := nonEmptyLines(p)
		if len(lines) == 0 {
			continue
		}
		totalLines += len(lines)
		totalParts++
	}
	if totalParts == 0 {
		return 0
	}
	return float64(totalLines) / float64(totalParts)
}

func detectBoundaryPatterns(parts []string, top bool) map[string]bool {
	hits := map[string]int{}
	total := 0

	for _, part := range parts {
		lines := nonEmptyLines(part)
		if len(lines) == 0 {
			continue
		}
		total++

		window := boundaryWindow(lines, top, 2)
		seenInPart := map[string]bool{}
		for _, line := range window {
			if !isBoundaryCandidate(line, top) {
				continue
			}
			k := normalizeBoundaryLine(line)
			if k == "" || seenInPart[k] {
				continue
			}
			seenInPart[k] = true
			hits[k]++
		}
	}

	if total < 3 {
		return nil
	}

	minHits := 3
	minRatio := 0.55
	if total >= 8 {
		minRatio = 0.45
	}

	out := map[string]bool{}
	for k, count := range hits {
		if count < minHits {
			continue
		}
		if float64(count)/float64(total) < minRatio {
			continue
		}
		out[k] = true
	}

	if len(out) == 0 {
		return nil
	}
	return out
}

func wrapSectionBoundary(part string, top bool, tag string, patterns map[string]bool) (string, bool) {
	if strings.TrimSpace(part) == "" {
		return part, false
	}

	lines := strings.Split(part, "\n")
	indexes := nonEmptyIndexes(lines)
	if len(indexes) == 0 {
		return part, false
	}

	window := boundaryIndexes(indexes, top, 2)
	changed := false

	for _, idx := range window {
		line := lines[idx]
		trimmed := strings.TrimSpace(line)
		if trimmed == "" {
			continue
		}
		if strings.Contains(trimmed, "<doc-header>") || strings.Contains(trimmed, "<doc-footer>") {
			continue
		}
		if !patterns[normalizeBoundaryLine(trimmed)] {
			continue
		}
		lines[idx] = "<" + tag + ">" + line + "</" + tag + ">"
		changed = true
	}

	if !changed {
		return part, false
	}
	return strings.Join(lines, "\n"), true
}

func nonEmptyLines(part string) []string {
	raw := strings.Split(part, "\n")
	out := make([]string, 0, len(raw))
	for _, line := range raw {
		trimmed := strings.TrimSpace(line)
		if trimmed == "" {
			continue
		}
		out = append(out, trimmed)
	}
	return out
}

func nonEmptyIndexes(lines []string) []int {
	idx := make([]int, 0, len(lines))
	for i, line := range lines {
		if strings.TrimSpace(line) == "" {
			continue
		}
		idx = append(idx, i)
	}
	return idx
}

func boundaryWindow(lines []string, top bool, max int) []string {
	if len(lines) <= max {
		return append([]string(nil), lines...)
	}
	if top {
		return append([]string(nil), lines[:max]...)
	}
	return append([]string(nil), lines[len(lines)-max:]...)
}

func boundaryIndexes(indexes []int, top bool, max int) []int {
	if len(indexes) <= max {
		return append([]int(nil), indexes...)
	}
	if top {
		return append([]int(nil), indexes[:max]...)
	}
	return append([]int(nil), indexes[len(indexes)-max:]...)
}

func normalizeBoundaryLine(line string) string {
	line = strings.TrimSpace(strings.ToLower(line))
	if line == "" {
		return ""
	}
	line = digitSeqRe.ReplaceAllString(line, "#")
	line = boundarySpaceSeqRe.ReplaceAllString(line, " ")
	return strings.TrimSpace(line)
}

func isBoundaryCandidate(line string, top bool) bool {
	line = strings.TrimSpace(line)
	if line == "" {
		return false
	}
	if len([]rune(line)) > 140 {
		return false
	}
	if strings.HasPrefix(line, "<") {
		return false
	}
	if !containsLetterOrDigit(line) {
		return false
	}
	if top && pageLineRe.MatchString(line) {
		return false
	}
	if top && !containsLetter(line) {
		return false
	}
	return true
}

func containsLetterOrDigit(s string) bool {
	for _, r := range s {
		if unicode.IsLetter(r) || unicode.IsDigit(r) {
			return true
		}
	}
	return false
}

func containsLetter(s string) bool {
	for _, r := range s {
		if unicode.IsLetter(r) {
			return true
		}
	}
	return false
}
