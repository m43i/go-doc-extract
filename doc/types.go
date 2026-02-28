package doc

// ImageResult holds an extracted image payload.
type ImageResult struct {
	ID       string
	Data     []byte
	MimeType string
}

// DOCResult is the extraction result for a DOC/DOCX/ODF document.
type DOCResult struct {
	Text   string
	Images []ImageResult
	Pages  int
}
