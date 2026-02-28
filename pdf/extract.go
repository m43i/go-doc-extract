package pdf

import (
	"context"
	"errors"
	"os"
)

// Extract parses and extracts text (and optionally images) from a PDF payload.
func Extract(ctx context.Context, data []byte, opts ...Option) (PDFResult, error) {
	if ctx == nil {
		ctx = context.Background()
	}
	if len(data) == 0 {
		return PDFResult{}, errors.New("pdf: empty input")
	}
	return extract(ctx, data, buildOptions(opts))
}

// ExtractPath reads a PDF file and extracts text (and optionally images).
func ExtractPath(ctx context.Context, path string, opts ...Option) (PDFResult, error) {
	if ctx == nil {
		ctx = context.Background()
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return PDFResult{}, err
	}
	return extract(ctx, data, buildOptions(opts))
}
