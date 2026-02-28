package chunking

import "strings"

func simpleChunk(text string, params Params) []string {
	maxLength := params.Limit
	if params.Simple.Strategy == SimpleBySentence {
		segments := splitBySentenceEndings(text, []string{".", "!", "?"})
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

	return cleanChunks(applyHardLimit(text, maxLength))
}
