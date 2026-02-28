package pdf

// ImageResult holds an extracted image payload.
type ImageResult struct {
	ID       string
	Data     []byte
	MimeType string
}

// MathResult holds a detected math region payload.
// Data contains an SVG snippet for the math section.
type MathResult struct {
	ID   string
	Data []byte
}

// PDFResult is the extraction result for a PDF document.
type PDFResult struct {
	Text   string
	Images []ImageResult
	Math   []MathResult
	Pages  int
}
