package heuristics

import "strings"

// ApplyHeuristics applies the enabled text heuristics to extracted document text.
func ApplyHeuristics(text string, opts ...Option) string {
	if strings.TrimSpace(text) == "" {
		return text
	}

	o := buildOptions(opts)
	out := text

	if o.withTableOfContents {
		out = wrapTOC(out)
	}
	if o.withHeader {
		out = wrapHeader(out)
	}
	if o.withFooter {
		out = wrapFooter(out)
	}

	return out
}

type segmentedText struct {
	parts     []string
	delimiter string
	trailing  bool
}
