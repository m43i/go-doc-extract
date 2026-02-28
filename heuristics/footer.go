package heuristics

import (
	"regexp"
	"sort"
	"strconv"
	"strings"
	"unicode"
)

type boundaryPosition int

const (
	boundaryTop boundaryPosition = iota
	boundaryBottom
)

const (
	boundaryMinPages    = 3
	boundaryWindowLines = 4
)

type boundaryPageInfo struct {
	lines    []string
	nonEmpty []int
}

type boundaryHit struct {
	lineIndexes []int
	distance    int
	raw         string
}

type boundaryPattern struct {
	key         string
	lineCount   int
	hits        map[int]boundaryHit
	bodyHits    int
	coverage    float64
	avgDistance float64
	pageLike    float64
	score       float64
}

var (
	repeatBoundarySpaceSeqRe     = regexp.MustCompile(`\s+`)
	repeatBoundaryDigitRunRe     = regexp.MustCompile(`\d+`)
	repeatBoundaryRomanTokenRe   = regexp.MustCompile(`(?i)\b[ivxlcdm]{1,12}\b`)
	repeatBoundaryPageLineRe     = regexp.MustCompile(`(?i)^[-()\s]*((page\s+)?[0-9ivxlcdm]+([a-z])?(\s*(/|of)\s*[0-9ivxlcdm]+([a-z])?)?)\s*[-()\s]*$`)
	repeatBoundaryDateTokenRe    = regexp.MustCompile(`\b\d{1,2}[./-]\d{1,2}[./-]\d{2,4}\b`)
	repeatBoundaryAccountTokenRe = regexp.MustCompile(`\b[a-z]{0,3}\d{6,}\b`)
)

func wrapFooter(text string) string {
	return wrapRepeatedBoundary(text, "doc-footer", boundaryBottom)
}

func wrapRepeatedBoundary(text string, tag string, position boundaryPosition) string {
	if strings.Contains(text, "<"+tag+">") {
		return text
	}

	pages, trailing, ok := splitBoundaryPages(text)
	if !ok || len(pages) < boundaryMinPages {
		return text
	}

	infos := buildBoundaryPageInfos(pages)
	pattern, ok := detectBoundaryPattern(infos, position)
	if !ok {
		return text
	}

	changed := false
	outPages := make([]string, len(pages))
	for i, page := range pages {
		hit, exists := pattern.hits[i]
		if !exists {
			outPages[i] = page
			continue
		}

		lines := strings.Split(page, "\n")
		indexes := append([]int(nil), hit.lineIndexes...)
		sort.Ints(indexes)
		for _, idx := range indexes {
			if idx < 0 || idx >= len(lines) {
				continue
			}
			trimmed := strings.TrimSpace(lines[idx])
			if trimmed == "" {
				continue
			}
			if strings.Contains(trimmed, "<doc-footer>") || strings.Contains(trimmed, "<doc-header>") {
				continue
			}
			lines[idx] = "<" + tag + ">" + lines[idx] + "</" + tag + ">"
			changed = true
		}

		outPages[i] = strings.Join(lines, "\n")
	}

	if !changed {
		return text
	}

	out := strings.Join(outPages, "\f")
	if trailing {
		out += "\f"
	}
	return out
}

func splitBoundaryPages(text string) ([]string, bool, bool) {
	if !strings.Contains(text, "\f") {
		return nil, false, false
	}
	parts, trailing := splitWithDelimiter(text, "\f")
	return parts, trailing, true
}

func buildBoundaryPageInfos(pages []string) []boundaryPageInfo {
	out := make([]boundaryPageInfo, len(pages))
	for i, page := range pages {
		lines := strings.Split(page, "\n")
		nonEmpty := make([]int, 0, len(lines))
		for lineIndex, line := range lines {
			if strings.TrimSpace(line) == "" {
				continue
			}
			nonEmpty = append(nonEmpty, lineIndex)
		}
		out[i] = boundaryPageInfo{lines: lines, nonEmpty: nonEmpty}
	}
	return out
}

func detectBoundaryPattern(pages []boundaryPageInfo, position boundaryPosition) (boundaryPattern, bool) {
	if len(pages) < boundaryMinPages {
		return boundaryPattern{}, false
	}

	patterns, bodyLineHits, bodyPairHits := collectBoundaryPatterns(pages, position)
	if len(patterns) == 0 {
		return boundaryPattern{}, false
	}

	best := boundaryPattern{}
	bestSet := false

	for _, pattern := range patterns {
		hitsPages := len(pattern.hits)
		if hitsPages < boundaryMinPages {
			continue
		}

		coverage := float64(hitsPages) / float64(len(pages))
		minCoverage := 0.6
		if pattern.lineCount == 2 {
			minCoverage = 0.55
		}
		if coverage < minCoverage {
			continue
		}

		totalDistance := 0
		pageLikeHits := 0
		nearBoundaryHits := 0
		for _, hit := range pattern.hits {
			totalDistance += hit.distance
			if looksLikePageBoundary(hit.raw) {
				pageLikeHits++
			}
			if hit.distance <= 1 {
				nearBoundaryHits++
			}
		}

		avgDistance := float64(totalDistance) / float64(hitsPages)
		if avgDistance > 2.3 {
			continue
		}

		nearBoundaryRatio := float64(nearBoundaryHits) / float64(hitsPages)
		if pattern.lineCount == 1 {
			if nearBoundaryRatio < 0.7 {
				continue
			}
		} else if nearBoundaryRatio < 0.5 {
			continue
		}

		bodyHits := 0
		if pattern.lineCount == 1 {
			bodyHits = bodyLineHits[pattern.key]
		} else {
			bodyHits = bodyPairHits[pattern.key]
		}

		bodyLeak := float64(bodyHits) / float64(hitsPages)
		if bodyLeak > 0.35 {
			continue
		}

		pageLikeRatio := float64(pageLikeHits) / float64(hitsPages)
		score := coverage*70 + float64(hitsPages)*4 + (1-avgDistance/3.0)*12 - bodyLeak*28 + nearBoundaryRatio*8
		if pattern.lineCount == 2 {
			score += 12
		}
		if strings.Contains(pattern.key, "#") {
			score += 4
		}
		if containsLetter(pattern.key) {
			score += 5
		}
		score += pageLikeRatio * 8

		if score < 52 {
			continue
		}

		pattern.coverage = coverage
		pattern.avgDistance = avgDistance
		pattern.pageLike = pageLikeRatio
		pattern.bodyHits = bodyHits
		pattern.score = score

		if !bestSet || pattern.score > best.score {
			best = pattern
			bestSet = true
		}
	}

	if !bestSet {
		return boundaryPattern{}, false
	}

	return best, true
}

func collectBoundaryPatterns(pages []boundaryPageInfo, position boundaryPosition) (map[string]boundaryPattern, map[string]int, map[string]int) {
	patterns := map[string]boundaryPattern{}
	bodyLineHits := map[string]int{}
	bodyPairHits := map[string]int{}

	for pageIndex, page := range pages {
		if len(page.nonEmpty) == 0 {
			continue
		}

		windowPos := boundaryWindowPositions(page, position)
		if len(windowPos) == 0 {
			continue
		}

		windowLineSet := map[int]bool{}
		windowPosSet := map[int]bool{}
		for _, pos := range windowPos {
			lineIndex := page.nonEmpty[pos]
			windowLineSet[lineIndex] = true
			windowPosSet[pos] = true
			line := strings.TrimSpace(page.lines[lineIndex])
			if !isBoundaryCandidateLine(line) {
				continue
			}
			key := normalizeBoundaryCandidateLine(line)
			if key == "" {
				continue
			}
			distance := boundaryDistance(page, pos, position)
			patterns = addBoundaryHit(patterns, key, 1, pageIndex, []int{lineIndex}, distance, line)
		}

		for pos := 1; pos < len(page.nonEmpty); pos++ {
			if !windowPosSet[pos] || !windowPosSet[pos-1] {
				continue
			}

			idxA := page.nonEmpty[pos-1]
			idxB := page.nonEmpty[pos]
			lineA := strings.TrimSpace(page.lines[idxA])
			lineB := strings.TrimSpace(page.lines[idxB])
			if !isBoundaryCandidateLine(lineA) || !isBoundaryCandidateLine(lineB) {
				continue
			}

			keyA := normalizeBoundaryCandidateLine(lineA)
			keyB := normalizeBoundaryCandidateLine(lineB)
			if keyA == "" || keyB == "" {
				continue
			}

			pairKey := keyA + "\n" + keyB
			distance := boundaryDistance(page, pos-1, position)
			raw := lineA + "\n" + lineB
			patterns = addBoundaryHit(patterns, pairKey, 2, pageIndex, []int{idxA, idxB}, distance, raw)
		}

		for pos, lineIndex := range page.nonEmpty {
			if windowLineSet[lineIndex] {
				continue
			}
			line := strings.TrimSpace(page.lines[lineIndex])
			if !isBoundaryCandidateLine(line) {
				continue
			}
			key := normalizeBoundaryCandidateLine(line)
			if key == "" {
				continue
			}
			bodyLineHits[key]++

			if pos == 0 {
				continue
			}
			prevLineIndex := page.nonEmpty[pos-1]
			if windowLineSet[prevLineIndex] {
				continue
			}
			prevLine := strings.TrimSpace(page.lines[prevLineIndex])
			if !isBoundaryCandidateLine(prevLine) {
				continue
			}
			prevKey := normalizeBoundaryCandidateLine(prevLine)
			if prevKey == "" {
				continue
			}
			bodyPairHits[prevKey+"\n"+key]++
		}
	}

	return patterns, bodyLineHits, bodyPairHits
}

func boundaryWindowPositions(page boundaryPageInfo, position boundaryPosition) []int {
	if len(page.nonEmpty) == 0 {
		return nil
	}

	maxWindow := boundaryWindowLines
	if len(page.nonEmpty) < maxWindow {
		maxWindow = len(page.nonEmpty)
	}

	out := make([]int, 0, maxWindow)
	if position == boundaryTop {
		for pos := 0; pos < maxWindow; pos++ {
			out = append(out, pos)
		}
		return out
	}

	start := len(page.nonEmpty) - maxWindow
	for pos := start; pos < len(page.nonEmpty); pos++ {
		out = append(out, pos)
	}
	return out
}

func boundaryDistance(page boundaryPageInfo, nonEmptyPos int, position boundaryPosition) int {
	if nonEmptyPos < 0 || nonEmptyPos >= len(page.nonEmpty) {
		return 999
	}
	if position == boundaryTop {
		return nonEmptyPos
	}
	return len(page.nonEmpty) - 1 - nonEmptyPos
}

func addBoundaryHit(patterns map[string]boundaryPattern, key string, lineCount int, pageIndex int, lineIndexes []int, distance int, raw string) map[string]boundaryPattern {
	id := strconv.Itoa(lineCount) + "|" + key
	pattern, exists := patterns[id]
	if !exists {
		pattern = boundaryPattern{key: key, lineCount: lineCount, hits: map[int]boundaryHit{}}
	}

	if current, ok := pattern.hits[pageIndex]; ok {
		if current.distance <= distance {
			patterns[id] = pattern
			return patterns
		}
	}

	pattern.hits[pageIndex] = boundaryHit{lineIndexes: append([]int(nil), lineIndexes...), distance: distance, raw: raw}
	patterns[id] = pattern
	return patterns
}

func isBoundaryCandidateLine(line string) bool {
	line = strings.TrimSpace(line)
	if line == "" {
		return false
	}
	if strings.HasPrefix(line, "<") {
		return false
	}
	if len([]rune(line)) > 260 {
		return false
	}
	if !containsLetterOrDigit(line) {
		return false
	}
	if countWords(line) > 45 {
		return false
	}
	return true
}

func normalizeBoundaryCandidateLine(line string) string {
	line = strings.TrimSpace(strings.ToLower(line))
	if line == "" {
		return ""
	}

	line = repeatBoundaryDateTokenRe.ReplaceAllString(line, "#")
	line = repeatBoundaryAccountTokenRe.ReplaceAllString(line, "#")
	line = repeatBoundaryDigitRunRe.ReplaceAllString(line, "#")
	line = repeatBoundaryRomanTokenRe.ReplaceAllString(line, "#")

	var b strings.Builder
	lastSpace := false
	for _, r := range line {
		switch {
		case unicode.IsLetter(r) || unicode.IsDigit(r) || r == '#':
			b.WriteRune(r)
			lastSpace = false
		case unicode.IsSpace(r) || strings.ContainsRune("-_/.,:;()[]{}|", r):
			if !lastSpace {
				b.WriteByte(' ')
				lastSpace = true
			}
		default:
			if !lastSpace {
				b.WriteByte(' ')
				lastSpace = true
			}
		}
	}

	normalized := repeatBoundarySpaceSeqRe.ReplaceAllString(strings.TrimSpace(b.String()), " ")
	if normalized == "" {
		return ""
	}
	if len([]rune(normalized)) < 2 {
		return ""
	}
	return normalized
}

func looksLikePageBoundary(raw string) bool {
	raw = strings.TrimSpace(strings.ToLower(raw))
	if raw == "" {
		return false
	}
	if repeatBoundaryPageLineRe.MatchString(raw) {
		return true
	}
	if strings.Contains(raw, "page") {
		digits := 0
		for _, r := range raw {
			if unicode.IsDigit(r) {
				digits++
			}
		}
		if digits > 0 && countWords(raw) <= 8 {
			return true
		}
	}
	return false
}
