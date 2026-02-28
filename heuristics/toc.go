package heuristics

import (
	"regexp"
	"sort"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"
)

const (
	tocMaxScanLines       = 320
	tocMaxCandidateWindow = 160
	tocMinEntries         = 4
)

type tocPageKind int

const (
	tocPageUnknown tocPageKind = iota
	tocPageArabic
	tocPageRoman
)

type tocEntry struct {
	lineIndex  int
	title      string
	pageToken  string
	pageNumber int
	pageKind   tocPageKind
	hasLeader  bool
}

type tocCandidate struct {
	start          int
	end            int
	entries        []tocEntry
	hasHeading     bool
	density        float64
	leaderRatio    float64
	monotonicRatio float64
	noiseRatio     float64
	bodyHits       int
	bodyRatio      float64
	score          float64
}

var (
	tocHeadingSpaceRe         = regexp.MustCompile(`\s+`)
	tocPageTokenEndRe         = regexp.MustCompile(`(?i)([0-9]{1,4}|[ivxlcdm]{1,12})([a-z]?)[)\].,:;]*\s*$`)
	tocLineEndsWithLeaderRe   = regexp.MustCompile(`(?:\.{2,}|\t+)\s*$`)
	tocLineEndsWithWideGapRe  = regexp.MustCompile(`\s{2,}$`)
	tocSectionPrefixRe        = regexp.MustCompile(`(?i)^(?:\d+(?:\.\d+){0,4}[.)]?\s+|chapter\s+\d+[a-z]?\s+|section\s+\d+(?:\.\d+)*\s+|part\s+[ivxlcdm0-9]+[.)]?\s+)`)
	tocArabicPageRe           = regexp.MustCompile(`^\d{1,4}[a-z]?$`)
	tocRomanPageRe            = regexp.MustCompile(`(?i)^[ivxlcdm]{1,12}$`)
	tocStrictRomanPageRe      = regexp.MustCompile(`(?i)^m{0,4}(cm|cd|d?c{0,3})(xc|xl|l?x{0,3})(ix|iv|v?i{0,3})$`)
	tocLeadingSectionNumberRe = regexp.MustCompile(`(?i)^\d+(?:\.\d+){0,4}[.)]?\s+`)
	tocLeadingRomanNumberRe   = regexp.MustCompile(`(?i)^[ivxlcdm]{1,8}[.)]\s+`)
)

func wrapTOC(text string) string {
	if strings.Contains(text, "<doc-toc>") {
		return text
	}

	lines := strings.Split(text, "\n")
	start, end, ok := detectTOCRange(lines)
	if !ok {
		return text
	}

	block := strings.Join(lines[start:end+1], "\n")
	wrapped := "<doc-toc>" + block + "</doc-toc>"

	outLines := make([]string, 0, len(lines)-(end-start))
	outLines = append(outLines, lines[:start]...)
	outLines = append(outLines, wrapped)
	outLines = append(outLines, lines[end+1:]...)

	return strings.Join(outLines, "\n")
}

func detectTOCRange(lines []string) (int, int, bool) {
	if len(lines) == 0 {
		return 0, 0, false
	}

	maxScan := tocScanLimit(len(lines))
	if maxScan == 0 {
		return 0, 0, false
	}

	candidates := make([]tocCandidate, 0, 8)

	for i := 0; i < maxScan; i++ {
		if !isTOCHeading(lines[i]) {
			continue
		}
		cand, ok := buildTOCCandidate(lines, i, true, maxScan)
		if ok {
			candidates = append(candidates, cand)
		}
	}

	for i := 0; i < maxScan; i++ {
		line := strings.TrimSpace(lines[i])
		if line == "" || isTOCHeading(line) {
			continue
		}
		if _, ok := parseTOCEntry(line); !ok {
			continue
		}
		cand, ok := buildTOCCandidate(lines, i, false, maxScan)
		if !ok {
			continue
		}
		candidates = append(candidates, cand)
		i = cand.end
	}

	if len(candidates) == 0 {
		return 0, 0, false
	}

	sort.SliceStable(candidates, func(i, j int) bool {
		if candidates[i].score == candidates[j].score {
			if candidates[i].start == candidates[j].start {
				return candidates[i].end > candidates[j].end
			}
			return candidates[i].start < candidates[j].start
		}
		return candidates[i].score > candidates[j].score
	})

	best := candidates[0]
	return best.start, best.end, true
}

func tocScanLimit(totalLines int) int {
	if totalLines <= 0 {
		return 0
	}

	limit := minInt(totalLines, tocMaxScanLines)
	early := maxInt(80, int(float64(totalLines)*0.45))
	early = minInt(early, totalLines)
	return minInt(limit, early)
}

func buildTOCCandidate(lines []string, start int, hasHeading bool, maxScan int) (tocCandidate, bool) {
	if start < 0 || start >= len(lines) {
		return tocCandidate{}, false
	}

	limit := minInt(len(lines), start+tocMaxCandidateWindow)
	limit = minInt(limit, maxScan+80)

	entries := make([]tocEntry, 0, 16)
	firstEntry := -1
	lastEntry := -1
	blankRun := 0
	trailingNoise := 0

	for i := start; i < limit; i++ {
		line := strings.TrimSpace(lines[i])
		if line == "" {
			if firstEntry >= 0 {
				blankRun++
				if len(entries) >= tocMinEntries && blankRun >= 2 {
					break
				}
			}
			continue
		}

		blankRun = 0
		if hasHeading && i == start {
			continue
		}

		entry, ok := parseTOCEntry(line)
		if ok {
			entry.lineIndex = i
			entries = append(entries, entry)
			if firstEntry == -1 {
				firstEntry = i
			}
			lastEntry = i
			trailingNoise = 0
			continue
		}

		if firstEntry == -1 {
			if hasHeading && i-start <= 8 {
				continue
			}
			break
		}

		trailingNoise++
		if trailingNoise > 2 {
			break
		}
	}

	if len(entries) < tocMinEntries || firstEntry < 0 || lastEntry < 0 {
		return tocCandidate{}, false
	}

	blockStart := firstEntry
	if hasHeading {
		blockStart = start
	}

	spanNonEmpty := countNonEmpty(lines[blockStart : lastEntry+1])
	if spanNonEmpty == 0 {
		return tocCandidate{}, false
	}

	density := float64(len(entries)) / float64(spanNonEmpty)
	leaderRatio := tocLeaderRatio(entries)
	monotonicRatio := tocMonotonicRatio(entries)

	nonEntryLines := spanNonEmpty - len(entries)
	if hasHeading {
		nonEntryLines--
	}
	if nonEntryLines < 0 {
		nonEntryLines = 0
	}
	noiseRatio := float64(nonEntryLines) / float64(spanNonEmpty)

	if density < 0.58 || leaderRatio < 0.5 || monotonicRatio < 0.65 || noiseRatio > 0.4 {
		return tocCandidate{}, false
	}

	bodyHits, bodyRatio, hasBodyContext := tocBodyHitScore(lines, lastEntry, entries)
	if hasBodyContext {
		if bodyHits < 2 || bodyRatio < 0.3 {
			return tocCandidate{}, false
		}
	} else {
		if hasHeading {
			if len(entries) < 4 || density < 0.75 || leaderRatio < 0.75 || monotonicRatio < 0.8 {
				return tocCandidate{}, false
			}
		} else if len(entries) < 6 || density < 0.72 || leaderRatio < 0.7 || monotonicRatio < 0.82 {
			return tocCandidate{}, false
		}
	}

	score := float64(len(entries))*10 + density*20 + leaderRatio*14 + monotonicRatio*20 + float64(bodyHits)*14 - noiseRatio*15
	if hasHeading {
		score += 6
	}

	return tocCandidate{
		start:          blockStart,
		end:            lastEntry,
		entries:        entries,
		hasHeading:     hasHeading,
		density:        density,
		leaderRatio:    leaderRatio,
		monotonicRatio: monotonicRatio,
		noiseRatio:     noiseRatio,
		bodyHits:       bodyHits,
		bodyRatio:      bodyRatio,
		score:          score,
	}, true
}

func tocBodyHitScore(lines []string, end int, entries []tocEntry) (int, float64, bool) {
	if end+1 >= len(lines) {
		return 0, 0, false
	}

	bodyEnd := minInt(len(lines), end+1+1200)
	nonEmpty := 0
	bodyHeadings := map[string]bool{}

	for i := end + 1; i < bodyEnd; i++ {
		line := strings.TrimSpace(lines[i])
		if line == "" {
			continue
		}
		nonEmpty++

		key, ok := normalizeBodyHeadingLine(line)
		if !ok {
			continue
		}
		bodyHeadings[key] = true
	}

	if nonEmpty < 35 || len(bodyHeadings) < 6 {
		return 0, 0, false
	}

	keys := tocComparableEntryTitles(entries)
	if len(keys) == 0 {
		return 0, 0, false
	}

	hits := 0
	for _, key := range keys {
		if bodyHeadings[key] {
			hits++
		}
	}

	ratio := float64(hits) / float64(len(keys))
	return hits, ratio, true
}

func tocComparableEntryTitles(entries []tocEntry) []string {
	seen := map[string]bool{}
	out := make([]string, 0, len(entries))

	for _, entry := range entries {
		key := normalizeHeadingKey(entry.title)
		if key == "" || seen[key] {
			continue
		}
		seen[key] = true
		out = append(out, key)
	}

	return out
}

func normalizeBodyHeadingLine(line string) (string, bool) {
	if _, ok := parseTOCEntry(line); ok {
		return "", false
	}

	line = strings.TrimSpace(line)
	if line == "" || !containsLetter(line) {
		return "", false
	}
	if len([]rune(line)) > 90 {
		return "", false
	}
	if looksLikeSentence(line) {
		return "", false
	}

	key := normalizeHeadingKey(line)
	if key == "" {
		return "", false
	}

	words := countWords(key)
	if words == 0 || words > 10 {
		return "", false
	}

	return key, true
}

func normalizeHeadingKey(s string) string {
	s = strings.TrimSpace(strings.ToLower(s))
	if s == "" {
		return ""
	}

	s = tocLeadingSectionNumberRe.ReplaceAllString(s, "")
	s = tocLeadingRomanNumberRe.ReplaceAllString(s, "")
	s = strings.TrimSpace(s)
	if s == "" {
		return ""
	}

	var b strings.Builder
	lastSpace := false

	for _, r := range s {
		switch {
		case unicode.IsLetter(r) || unicode.IsDigit(r):
			b.WriteRune(r)
			lastSpace = false
		case unicode.IsSpace(r) || strings.ContainsRune("-_/.,:;()[]{}", r):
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

	normalized := strings.Join(strings.Fields(b.String()), " ")
	if len(normalized) < 3 {
		return ""
	}
	return normalized
}

func countNonEmpty(lines []string) int {
	total := 0
	for _, line := range lines {
		if strings.TrimSpace(line) != "" {
			total++
		}
	}
	return total
}

func tocLeaderRatio(entries []tocEntry) float64 {
	if len(entries) == 0 {
		return 0
	}

	leaders := 0
	for _, entry := range entries {
		if entry.hasLeader {
			leaders++
		}
	}
	return float64(leaders) / float64(len(entries))
}

func tocMonotonicRatio(entries []tocEntry) float64 {
	if len(entries) < 2 {
		return 1
	}

	good := 0
	total := 0

	for i := 1; i < len(entries); i++ {
		prev := entries[i-1]
		cur := entries[i]
		total++

		if cur.pageNumber >= prev.pageNumber {
			good++
			continue
		}

		if prev.pageKind == tocPageRoman && cur.pageKind == tocPageArabic {
			good++
			continue
		}
	}

	if total == 0 {
		return 1
	}
	return float64(good) / float64(total)
}

func isTOCHeading(line string) bool {
	line = strings.TrimSpace(strings.ToLower(line))
	line = strings.TrimSuffix(line, ":")
	line = tocHeadingSpaceRe.ReplaceAllString(line, " ")

	switch line {
	case "table of contents", "contents", "toc":
		return true
	default:
		return false
	}
}

func isTOCEntryLine(line string) bool {
	_, ok := parseTOCEntry(line)
	return ok
}

func parseTOCEntry(line string) (tocEntry, bool) {
	line = strings.TrimSpace(line)
	if line == "" || strings.HasPrefix(line, "<") {
		return tocEntry{}, false
	}
	if len([]rune(line)) < 4 || len([]rune(line)) > 180 {
		return tocEntry{}, false
	}

	pageToken, tokenStart, ok := extractTOCPageToken(line)
	if !ok {
		return tocEntry{}, false
	}
	if tokenStart <= 0 {
		return tocEntry{}, false
	}

	if prev, _ := utf8.DecodeLastRuneInString(line[:tokenStart]); unicode.IsLetter(prev) || unicode.IsDigit(prev) {
		return tocEntry{}, false
	}

	prefix := line[:tokenStart]
	hasLeader := tocLineEndsWithLeaderRe.MatchString(prefix)
	hasWideGap := tocLineEndsWithWideGapRe.MatchString(prefix)
	title := strings.TrimSpace(strings.TrimRightFunc(prefix, func(r rune) bool {
		return unicode.IsSpace(r) || r == '.' || r == '-'
	}))
	if title == "" || !containsLetter(title) {
		return tocEntry{}, false
	}

	sectionLike := tocSectionPrefixRe.MatchString(title)
	if !hasLeader && !hasWideGap && !sectionLike {
		return tocEntry{}, false
	}
	if !hasLeader && !hasWideGap && countWords(title) < 2 {
		return tocEntry{}, false
	}
	if !hasLeader && !hasWideGap && looksLikeSentence(title) {
		return tocEntry{}, false
	}

	pageNumber, pageKind, ok := parseTOCPageToken(pageToken)
	if !ok {
		return tocEntry{}, false
	}

	return tocEntry{
		title:      title,
		pageToken:  pageToken,
		pageNumber: pageNumber,
		pageKind:   pageKind,
		hasLeader:  hasLeader || hasWideGap,
	}, true
}

func extractTOCPageToken(line string) (string, int, bool) {
	idx := tocPageTokenEndRe.FindStringSubmatchIndex(line)
	if idx == nil {
		return "", 0, false
	}

	token := line[idx[2]:idx[3]]
	if idx[4] >= 0 {
		token += line[idx[4]:idx[5]]
	}
	token = strings.TrimSpace(strings.ToLower(token))
	if token == "" {
		return "", 0, false
	}

	return token, idx[0], true
}

func parseTOCPageToken(token string) (int, tocPageKind, bool) {
	token = strings.TrimSpace(strings.ToLower(token))
	if token == "" {
		return 0, tocPageUnknown, false
	}

	if tocArabicPageRe.MatchString(token) {
		digits := leadingDigits(token)
		n, err := strconv.Atoi(digits)
		if err != nil || n <= 0 {
			return 0, tocPageUnknown, false
		}
		return n, tocPageArabic, true
	}

	if tocRomanPageRe.MatchString(token) && tocStrictRomanPageRe.MatchString(token) {
		n := romanToInt(token)
		if n <= 0 {
			return 0, tocPageUnknown, false
		}
		return n, tocPageRoman, true
	}

	return 0, tocPageUnknown, false
}

func leadingDigits(s string) string {
	end := 0
	for end < len(s) {
		if s[end] < '0' || s[end] > '9' {
			break
		}
		end++
	}
	if end == 0 {
		return ""
	}
	return s[:end]
}

func romanToInt(s string) int {
	values := map[rune]int{
		'i': 1,
		'v': 5,
		'x': 10,
		'l': 50,
		'c': 100,
		'd': 500,
		'm': 1000,
	}

	s = strings.ToLower(s)
	total := 0
	prev := 0

	for i := len(s) - 1; i >= 0; i-- {
		v := values[rune(s[i])]
		if v < prev {
			total -= v
		} else {
			total += v
			prev = v
		}
	}

	return total
}

func countWords(s string) int {
	return len(strings.Fields(strings.TrimSpace(s)))
}

func looksLikeSentence(line string) bool {
	words := countWords(line)
	if words >= 14 {
		return true
	}

	line = strings.TrimSpace(line)
	if words >= 8 && (strings.HasSuffix(line, ".") || strings.HasSuffix(line, "?") || strings.HasSuffix(line, "!")) {
		return true
	}

	return false
}
