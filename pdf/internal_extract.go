package pdf

import (
	"context"
	"strings"
)

func extract(ctx context.Context, data []byte, opt options) (PDFResult, error) {
	doc, err := parseDocument(data)
	if err != nil {
		return PDFResult{}, err
	}

	pages, err := doc.pages()
	if err != nil {
		return PDFResult{}, err
	}

	result := PDFResult{Pages: len(pages)}
	if len(pages) == 0 {
		return result, nil
	}

	var pageTexts []string
	images := make([]ImageResult, 0)
	mathResults := make([]MathResult, 0)
	imgCounter := 0
	mathCounter := 0

	for _, page := range pages {
		if err := ctx.Err(); err != nil {
			return PDFResult{}, err
		}

		pageData, err := doc.extractPage(ctx, page, opt.withImages, &imgCounter)
		if err != nil {
			return PDFResult{}, err
		}

		pageTokens := pageData.tokens
		if opt.withTables {
			pageTokens, err = injectTables(page, pageData, opt)
			if err != nil {
				return PDFResult{}, err
			}
		}

		if opt.withMath {
			var pageMath []MathResult
			pageTokens, pageMath = detectMathRegions(pageTokens, &mathCounter)
			if len(pageMath) > 0 {
				mathResults = append(mathResults, pageMath...)
			}
		}

		if opt.withMarkdown {
			pageTexts = append(pageTexts, tokensToMarkdown(pageTokens))
		} else {
			pageTexts = append(pageTexts, tokensToText(pageTokens))
		}
		if opt.withImages {
			images = append(images, pageData.images...)
		}
	}

	result.Text = compressExtractionNewlines(strings.Join(pageTexts, "\f"))
	if opt.withImages {
		result.Images = images
	}
	if len(mathResults) > 0 {
		result.Math = mathResults
	}

	return result, nil
}
