package chunking

import "strings"

func semanticChunk(text string, params Params) []string {
	maxLength := params.Limit
	segments := splitBySemanticBoundaries(text)
	merged := mergeSegments(segments, maxLength, maxLength)
	out := make([]string, 0, len(merged))
	for _, chunk := range merged {
		chunk = strings.TrimSpace(chunk)
		if chunk == "" {
			continue
		}
		if wordCount(chunk) > maxLength {
			out = append(out, applyHardLimit(chunk, maxLength)...)
			continue
		}
		out = append(out, chunk)
	}
	return cleanChunks(out)
}

func splitBySemanticBoundaries(text string) []string {
	paragraphs := splitByDoubleEmptyLines(text)
	out := make([]string, 0, len(paragraphs))
	for _, paragraph := range paragraphs {
		headingParts := splitByMarkdownHeadings(paragraph, nil)
		for _, part := range headingParts {
			if strings.TrimSpace(part) != "" {
				out = append(out, part)
			}
		}
	}
	if len(out) == 0 {
		return []string{text}
	}
	return out
}
