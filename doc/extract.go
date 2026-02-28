package doc

import (
	"context"
	"errors"
	"os"
)

// Extract parses and extracts text (and optionally images) from DOC/DOCX/ODF payloads.
func Extract(ctx context.Context, data []byte, opts ...Option) (DOCResult, error) {
	if ctx == nil {
		ctx = context.Background()
	}
	if len(data) == 0 {
		return DOCResult{}, errors.New("doc: empty input")
	}
	return extract(ctx, data, buildOptions(opts))
}

// ExtractPath reads a DOC/DOCX/ODF file and extracts text (and optionally images).
func ExtractPath(ctx context.Context, path string, opts ...Option) (DOCResult, error) {
	if ctx == nil {
		ctx = context.Background()
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return DOCResult{}, err
	}
	return extract(ctx, data, buildOptions(opts))
}
