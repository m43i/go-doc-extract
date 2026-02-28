package heuristics

func wrapHeader(text string) string {
	return wrapRepeatedBoundary(text, "doc-header", boundaryTop)
}
