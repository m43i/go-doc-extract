package doc

import (
	"archive/zip"
	"bytes"
	"context"
	"encoding/binary"
	"encoding/xml"
	"errors"
	"fmt"
	"io"
	"net/http"
	"path"
	"strings"
	"unicode"
	"unicode/utf16"
)

type inMemoryZip struct {
	files map[string]*zip.File
	cache map[string][]byte
}

type parserState struct {
	opt         options
	z           *inMemoryZip
	rels        map[string]string
	images      []ImageResult
	imageByPath map[string]string
	imgCounter  int
	pageBreaks  int
}

type tableState struct {
	rows             [][]string
	currentRow       []string
	currentCellLines []string
	inCell           bool
}

const pageBreakMarker = "__DOC_PAGE_BREAK__"

func extract(ctx context.Context, data []byte, opt options) (DOCResult, error) {
	z, err := openInMemoryZip(data)
	if err == nil {
		if z.exists("word/document.xml") {
			return extractDOCX(ctx, z, opt)
		}
		if z.exists("content.xml") {
			return extractODF(ctx, z, opt)
		}
		return DOCResult{}, errors.New("doc: unsupported zip-based document format")
	}

	text := extractLegacyDOCText(data)
	if text == "" {
		return DOCResult{}, errors.New("doc: unsupported format")
	}

	res := DOCResult{Text: compressExtractionNewlines(text), Pages: 1}
	if !opt.withImages {
		res.Images = nil
	}
	return res, nil
}

func extractDOCX(ctx context.Context, z *inMemoryZip, opt options) (DOCResult, error) {
	docXML, ok, err := z.read("word/document.xml")
	if err != nil {
		return DOCResult{}, err
	}
	if !ok {
		return DOCResult{}, errors.New("doc: missing word/document.xml")
	}

	rels := map[string]string{}
	if relXML, relOK, relErr := z.read("word/_rels/document.xml.rels"); relErr != nil {
		return DOCResult{}, relErr
	} else if relOK {
		rels = parseRelationships(relXML, "word/document.xml")
	}

	state := &parserState{
		opt:         opt,
		z:           z,
		rels:        rels,
		imageByPath: map[string]string{},
	}

	blocks, err := parseDOCXXML(ctx, docXML, state)
	if err != nil {
		return DOCResult{}, err
	}
	pages := blocksToPages(blocks, opt.withMarkdown)

	res := DOCResult{
		Text:  compressExtractionNewlines(strings.Join(pages, "\f")),
		Pages: max(1, len(pages)),
	}
	if opt.withImages {
		res.Images = state.images
	}
	return res, nil
}

func extractODF(ctx context.Context, z *inMemoryZip, opt options) (DOCResult, error) {
	contentXML, ok, err := z.read("content.xml")
	if err != nil {
		return DOCResult{}, err
	}
	if !ok {
		return DOCResult{}, errors.New("doc: missing content.xml")
	}

	state := &parserState{
		opt:         opt,
		z:           z,
		imageByPath: map[string]string{},
	}

	blocks, err := parseODFXML(ctx, contentXML, state)
	if err != nil {
		return DOCResult{}, err
	}
	pages := blocksToPages(blocks, opt.withMarkdown)

	res := DOCResult{
		Text:  compressExtractionNewlines(strings.Join(pages, "\f")),
		Pages: max(1, len(pages)),
	}
	if opt.withImages {
		res.Images = state.images
	}
	return res, nil
}

func parseDOCXXML(ctx context.Context, data []byte, state *parserState) ([]string, error) {
	dec := xml.NewDecoder(bytes.NewReader(data))
	blocks := make([]string, 0)
	tables := make([]*tableState, 0)

	var para strings.Builder
	inParagraph := false
	inText := false
	paraHeadingLevel := 0
	paraListLevel := 0
	paraListOrdered := false
	inParagraphProperties := false
	inNumberProperties := false

	flushParagraph := func() {
		text := strings.TrimSpace(cleanText(para.String()))
		if text == "" {
			para.Reset()
			inParagraph = false
			paraHeadingLevel = 0
			paraListLevel = 0
			paraListOrdered = false
			inParagraphProperties = false
			inNumberProperties = false
			return
		}

		if len(tables) > 0 && tables[len(tables)-1].inCell {
			tables[len(tables)-1].currentCellLines = append(tables[len(tables)-1].currentCellLines, text)
		} else {
			if state.opt.withMarkdown {
				text = formatMarkdownParagraph(text, paraHeadingLevel, paraListLevel, paraListOrdered)
			}
			blocks = append(blocks, text)
		}

		para.Reset()
		inParagraph = false
		paraHeadingLevel = 0
		paraListLevel = 0
		paraListOrdered = false
		inParagraphProperties = false
		inNumberProperties = false
	}

	for {
		if err := ctx.Err(); err != nil {
			return nil, err
		}

		tok, err := dec.Token()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			return nil, fmt.Errorf("doc: invalid docx xml: %w", err)
		}

		switch t := tok.(type) {
		case xml.StartElement:
			switch t.Name.Local {
			case "p":
				para.Reset()
				inParagraph = true
				paraHeadingLevel = 0
				paraListLevel = 0
				paraListOrdered = false
				inParagraphProperties = false
				inNumberProperties = false
			case "pPr":
				if inParagraph {
					inParagraphProperties = true
				}
			case "pStyle":
				if inParagraph && inParagraphProperties {
					if style := docxAttrValue(t.Attr, "val"); style != "" {
						if level := docxHeadingLevelFromStyle(style); level > 0 {
							paraHeadingLevel = level
						}
						if paraListLevel == 0 {
							if lvl, ordered, ok := docxListFromStyle(style); ok {
								paraListLevel = lvl
								paraListOrdered = ordered
							}
						}
					}
				}
			case "outlineLvl":
				if inParagraph && inParagraphProperties {
					if v := docxAttrValue(t.Attr, "val"); v != "" {
						if n, parseErr := parseInt(v); parseErr == nil {
							if n < 0 {
								n = 0
							}
							if n > 5 {
								n = 5
							}
							paraHeadingLevel = n + 1
						}
					}
				}
			case "numPr":
				if inParagraph && inParagraphProperties {
					inNumberProperties = true
					if paraListLevel == 0 {
						paraListLevel = 1
					}
				}
			case "ilvl":
				if inParagraph && inNumberProperties {
					if v := docxAttrValue(t.Attr, "val"); v != "" {
						if n, parseErr := parseInt(v); parseErr == nil {
							if n < 0 {
								n = 0
							}
							if n > 8 {
								n = 8
							}
							paraListLevel = n + 1
						}
					}
				}
			case "numId":
				if inParagraph && inNumberProperties {
					if v := docxAttrValue(t.Attr, "val"); v != "" && paraListLevel == 0 {
						paraListLevel = 1
					}
				}
			case "oMath", "oMathPara":
				mathText, parseErr := parseDOCXMath(dec, t)
				if parseErr != nil {
					return nil, parseErr
				}
				mathText = strings.TrimSpace(cleanText(mathText))
				if mathText == "" {
					break
				}
				mathText = "<math>" + escapeXMLText(mathText) + "</math>"
				if inParagraph {
					if para.Len() > 0 {
						prev := para.String()
						if len(prev) > 0 {
							last := prev[len(prev)-1]
							if last != ' ' && last != '\t' && last != '\n' {
								para.WriteByte(' ')
							}
						}
					}
					para.WriteString(mathText)
				} else {
					blocks = append(blocks, mathText)
				}
			case "t":
				if inParagraph {
					inText = true
				}
			case "tab":
				if inParagraph {
					para.WriteByte('\t')
				}
			case "br", "cr":
				isPageBreak := false
				for _, a := range t.Attr {
					if a.Name.Local == "type" && a.Value == "page" {
						state.pageBreaks++
						isPageBreak = true
						break
					}
				}
				if isPageBreak {
					if inParagraph {
						flushParagraph()
					}
					appendPageBreakBlock(&blocks)
					break
				}
				if inParagraph {
					para.WriteByte('\n')
				}
			case "blip":
				if !state.opt.withImages {
					break
				}
				for _, a := range t.Attr {
					if a.Name.Local != "embed" && a.Name.Local != "link" {
						continue
					}
					imgID, ok := state.addImageByRID(a.Value)
					if !ok {
						continue
					}
					if inParagraph {
						fmt.Fprintf(&para, `<img id="%s" />`, imgID)
					} else {
						blocks = append(blocks, fmt.Sprintf(`<img id="%s" />`, imgID))
					}
					break
				}
			case "tbl":
				tables = append(tables, &tableState{})
			case "tr":
				if len(tables) > 0 {
					tables[len(tables)-1].currentRow = nil
				}
			case "tc":
				if len(tables) > 0 {
					tables[len(tables)-1].inCell = true
					tables[len(tables)-1].currentCellLines = nil
				}
			}

		case xml.EndElement:
			switch t.Name.Local {
			case "t":
				inText = false
			case "numPr":
				inNumberProperties = false
			case "pPr":
				inParagraphProperties = false
				inNumberProperties = false
			case "p":
				if inParagraph {
					flushParagraph()
				}
			case "tc":
				if len(tables) == 0 {
					break
				}
				tbl := tables[len(tables)-1]
				cell := strings.TrimSpace(strings.Join(tbl.currentCellLines, "\n"))
				tbl.currentRow = append(tbl.currentRow, cell)
				tbl.inCell = false
				tbl.currentCellLines = nil
			case "tr":
				if len(tables) == 0 {
					break
				}
				tbl := tables[len(tables)-1]
				if len(tbl.currentRow) > 0 {
					tbl.rows = append(tbl.rows, append([]string(nil), tbl.currentRow...))
				}
				tbl.currentRow = nil
			case "tbl":
				if len(tables) == 0 {
					break
				}
				tbl := tables[len(tables)-1]
				tables = tables[:len(tables)-1]
				tableText := tableToOutput(tbl.rows, state.opt.withTables)
				if tableText == "" {
					break
				}
				if len(tables) > 0 && tables[len(tables)-1].inCell {
					tables[len(tables)-1].currentCellLines = append(tables[len(tables)-1].currentCellLines, tableText)
				} else {
					blocks = append(blocks, tableText)
				}
			}

		case xml.CharData:
			if inParagraph && inText {
				para.WriteString(string(t))
			}
		}
	}

	if inParagraph {
		flushParagraph()
	}

	return compactBlocksWithMode(blocks, state.opt.withMarkdown), nil
}

func parseDOCXMath(dec *xml.Decoder, start xml.StartElement) (string, error) {
	var b strings.Builder
	depth := 1

	appendToken := func(s string) {
		s = strings.TrimSpace(s)
		if s == "" {
			return
		}
		if b.Len() > 0 {
			last := b.String()[b.Len()-1]
			if last != '(' && last != '/' && last != '^' && last != '_' && last != ' ' {
				if !strings.HasPrefix(s, ")") && !strings.HasPrefix(s, ",") && !strings.HasPrefix(s, ".") {
					b.WriteByte(' ')
				}
			}
		}
		b.WriteString(s)
	}

	appendAttr := func(attrs []xml.Attr, name string) {
		for _, a := range attrs {
			if a.Name.Local == name {
				appendToken(a.Value)
				return
			}
		}
	}

	for depth > 0 {
		tok, err := dec.Token()
		if err != nil {
			return "", fmt.Errorf("doc: invalid docx math xml: %w", err)
		}

		switch t := tok.(type) {
		case xml.StartElement:
			depth++
			switch t.Name.Local {
			case "num":
				appendToken("(")
			case "den":
				appendToken(")/(")
			case "sup":
				appendToken("^(")
			case "sub":
				appendToken("_(")
			case "rad":
				appendToken("sqrt(")
			case "chr":
				appendAttr(t.Attr, "val")
			}
		case xml.EndElement:
			switch t.Name.Local {
			case "f", "sup", "sub", "rad":
				appendToken(")")
			}
			depth--
		case xml.CharData:
			appendToken(string(t))
		}
	}

	out := strings.TrimSpace(b.String())
	out = strings.Join(strings.Fields(out), " ")
	return out, nil
}

func escapeXMLText(s string) string {
	replacer := strings.NewReplacer(
		"&", "&amp;",
		"<", "&lt;",
		">", "&gt;",
		`"`, "&quot;",
		"'", "&apos;",
	)
	return replacer.Replace(s)
}

func parseODFXML(ctx context.Context, data []byte, state *parserState) ([]string, error) {
	dec := xml.NewDecoder(bytes.NewReader(data))
	blocks := make([]string, 0)
	tables := make([]*tableState, 0)

	var para strings.Builder
	inParagraph := false
	paraHeadingLevel := 0
	paraListLevel := 0
	paraListOrdered := false
	listOrderedStack := make([]bool, 0)

	flushParagraph := func() {
		text := strings.TrimSpace(cleanText(para.String()))
		if text == "" {
			para.Reset()
			inParagraph = false
			paraHeadingLevel = 0
			paraListLevel = 0
			paraListOrdered = false
			return
		}

		if len(tables) > 0 && tables[len(tables)-1].inCell {
			tables[len(tables)-1].currentCellLines = append(tables[len(tables)-1].currentCellLines, text)
		} else {
			if state.opt.withMarkdown {
				text = formatMarkdownParagraph(text, paraHeadingLevel, paraListLevel, paraListOrdered)
			}
			blocks = append(blocks, text)
		}

		para.Reset()
		inParagraph = false
		paraHeadingLevel = 0
		paraListLevel = 0
		paraListOrdered = false
	}

	for {
		if err := ctx.Err(); err != nil {
			return nil, err
		}

		tok, err := dec.Token()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			return nil, fmt.Errorf("doc: invalid odf xml: %w", err)
		}

		switch t := tok.(type) {
		case xml.StartElement:
			switch t.Name.Local {
			case "list":
				listOrderedStack = append(listOrderedStack, odfListOrdered(t.Attr))
			case "p", "h":
				para.Reset()
				inParagraph = true
				paraHeadingLevel = 0
				paraListLevel = len(listOrderedStack)
				if paraListLevel > 0 {
					paraListOrdered = listOrderedStack[len(listOrderedStack)-1]
				} else {
					paraListOrdered = false
				}
				if t.Name.Local == "h" {
					paraListLevel = 0
					if v := odfAttrValue(t.Attr, "outline-level"); v != "" {
						if n, parseErr := parseInt(v); parseErr == nil {
							if n < 1 {
								n = 1
							}
							if n > 6 {
								n = 6
							}
							paraHeadingLevel = n
						}
					}
				}
			case "s":
				if inParagraph {
					count := 1
					for _, a := range t.Attr {
						if a.Name.Local == "c" {
							if n, parseErr := parseInt(a.Value); parseErr == nil && n > 0 {
								count = n
							}
							break
						}
					}
					for i := 0; i < count; i++ {
						para.WriteByte(' ')
					}
				}
			case "tab":
				if inParagraph {
					para.WriteByte('\t')
				}
			case "line-break":
				if inParagraph {
					para.WriteByte('\n')
				}
			case "soft-page-break":
				state.pageBreaks++
				if inParagraph {
					flushParagraph()
				}
				appendPageBreakBlock(&blocks)
			case "image":
				if !state.opt.withImages {
					break
				}
				href := ""
				for _, a := range t.Attr {
					if a.Name.Local == "href" {
						href = a.Value
						break
					}
				}
				if href == "" {
					break
				}
				imgID, ok := state.addImageByPath(href)
				if !ok {
					break
				}
				if inParagraph {
					fmt.Fprintf(&para, `<img id="%s" />`, imgID)
				} else {
					blocks = append(blocks, fmt.Sprintf(`<img id="%s" />`, imgID))
				}
			case "table":
				tables = append(tables, &tableState{})
			case "table-row":
				if len(tables) > 0 {
					tables[len(tables)-1].currentRow = nil
				}
			case "table-cell":
				if len(tables) > 0 {
					tables[len(tables)-1].inCell = true
					tables[len(tables)-1].currentCellLines = nil
				}
			}

		case xml.EndElement:
			switch t.Name.Local {
			case "list":
				if len(listOrderedStack) > 0 {
					listOrderedStack = listOrderedStack[:len(listOrderedStack)-1]
				}
			case "p", "h":
				if inParagraph {
					flushParagraph()
				}
			case "table-cell":
				if len(tables) == 0 {
					break
				}
				tbl := tables[len(tables)-1]
				cell := strings.TrimSpace(strings.Join(tbl.currentCellLines, "\n"))
				tbl.currentRow = append(tbl.currentRow, cell)
				tbl.inCell = false
				tbl.currentCellLines = nil
			case "table-row":
				if len(tables) == 0 {
					break
				}
				tbl := tables[len(tables)-1]
				if len(tbl.currentRow) > 0 {
					tbl.rows = append(tbl.rows, append([]string(nil), tbl.currentRow...))
				}
				tbl.currentRow = nil
			case "table":
				if len(tables) == 0 {
					break
				}
				tbl := tables[len(tables)-1]
				tables = tables[:len(tables)-1]
				tableText := tableToOutput(tbl.rows, state.opt.withTables)
				if tableText == "" {
					break
				}
				if len(tables) > 0 && tables[len(tables)-1].inCell {
					tables[len(tables)-1].currentCellLines = append(tables[len(tables)-1].currentCellLines, tableText)
				} else {
					blocks = append(blocks, tableText)
				}
			}

		case xml.CharData:
			if inParagraph {
				para.WriteString(string(t))
			}
		}
	}

	if inParagraph {
		flushParagraph()
	}

	return compactBlocksWithMode(blocks, state.opt.withMarkdown), nil
}

func parseRelationships(data []byte, sourcePart string) map[string]string {
	out := map[string]string{}
	dec := xml.NewDecoder(bytes.NewReader(data))
	for {
		tok, err := dec.Token()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			break
		}
		se, ok := tok.(xml.StartElement)
		if !ok || se.Name.Local != "Relationship" {
			continue
		}

		id := ""
		target := ""
		for _, a := range se.Attr {
			switch a.Name.Local {
			case "Id":
				id = a.Value
			case "Target":
				target = a.Value
			}
		}
		if id == "" || target == "" {
			continue
		}

		resolved := resolvePartPath(sourcePart, target)
		if resolved != "" {
			out[id] = resolved
		}
	}
	return out
}

func resolvePartPath(sourcePart string, target string) string {
	target = cleanZipPath(target)
	if target == "" {
		return ""
	}
	if strings.HasPrefix(target, "../") {
		joined := cleanZipPath(path.Join(path.Dir(sourcePart), target))
		if joined == "" || strings.HasPrefix(joined, "../") {
			return ""
		}
		return joined
	}
	if strings.Contains(target, ":") {
		return ""
	}
	if after, ok := strings.CutPrefix(target, "/"); ok {
		return cleanZipPath(after)
	}
	joined := cleanZipPath(path.Join(path.Dir(sourcePart), target))
	if strings.HasPrefix(joined, "../") {
		return ""
	}
	return joined
}

func (s *parserState) addImageByRID(rid string) (string, bool) {
	target := s.rels[rid]
	if target == "" {
		return "", false
	}
	return s.addImageByPath(target)
}

func (s *parserState) addImageByPath(imgPath string) (string, bool) {
	cleaned := cleanZipPath(strings.TrimPrefix(imgPath, "./"))
	if cleaned == "" || strings.HasPrefix(cleaned, "../") {
		return "", false
	}

	if id, ok := s.imageByPath[cleaned]; ok {
		return id, true
	}

	data, ok, err := s.z.read(cleaned)
	if err != nil || !ok || len(data) == 0 {
		return "", false
	}

	s.imgCounter++
	id := fmt.Sprintf("img-%d", s.imgCounter)
	s.imageByPath[cleaned] = id
	s.images = append(s.images, ImageResult{ID: id, Data: data, MimeType: detectMimeType(data)})
	return id, true
}

func detectMimeType(data []byte) string {
	if len(data) == 0 {
		return "application/octet-stream"
	}
	return http.DetectContentType(data)
}

func tableToOutput(rows [][]string, withTables bool) string {
	if len(rows) == 0 {
		return ""
	}
	if withTables {
		if isLikelyTabular(rows) {
			return rowsToMarkup(rows)
		}
		return flattenTableRows(rows)
	}
	return flattenTableRows(rows)
}

func rowsToMarkup(rows [][]string) string {
	var b strings.Builder
	b.WriteString("<table>")
	for _, row := range rows {
		b.WriteString("<tr>")
		for _, cell := range row {
			b.WriteString("<td>")
			b.WriteString(escapeTableText(cell))
			b.WriteString("</td>")
		}
		b.WriteString("</tr>")
	}
	b.WriteString("</table>")
	return b.String()
}

func flattenTableRows(rows [][]string) string {
	lines := make([]string, 0, len(rows))
	for _, row := range rows {
		parts := make([]string, 0, len(row))
		for _, cell := range row {
			cell = strings.TrimSpace(cell)
			if cell == "" {
				continue
			}
			parts = append(parts, cell)
		}
		if len(parts) > 0 {
			lines = append(lines, strings.Join(parts, " "))
		}
	}
	return strings.TrimSpace(strings.Join(lines, "\n"))
}

func escapeTableText(s string) string {
	replaced := strings.ReplaceAll(s, "&", "&amp;")
	replaced = strings.ReplaceAll(replaced, "<", "&lt;")
	replaced = strings.ReplaceAll(replaced, ">", "&gt;")
	return replaced
}

func isLikelyTabular(rows [][]string) bool {
	if len(rows) < 2 {
		return false
	}

	maxCols := 0
	nonEmpty := 0
	totalCells := 0
	for _, row := range rows {
		if len(row) > maxCols {
			maxCols = len(row)
		}
		totalCells += len(row)
		for _, cell := range row {
			if strings.TrimSpace(cell) != "" {
				nonEmpty++
			}
		}
	}

	if maxCols < 2 || totalCells == 0 {
		return false
	}
	if float64(nonEmpty)/float64(totalCells) < 0.2 {
		return false
	}
	return true
}

func formatMarkdownParagraph(text string, headingLevel int, listLevel int, ordered bool) string {
	text = strings.TrimSpace(text)
	if text == "" {
		return ""
	}

	if headingLevel > 0 {
		if headingLevel > 6 {
			headingLevel = 6
		}
		return strings.Repeat("#", headingLevel) + " " + text
	}

	if listLevel > 0 {
		if listLevel > 8 {
			listLevel = 8
		}
		indent := strings.Repeat("  ", listLevel-1)
		marker := "-"
		if ordered {
			marker = "1."
		}
		return indent + marker + " " + text
	}

	return text
}

func docxAttrValue(attrs []xml.Attr, local string) string {
	for _, a := range attrs {
		if a.Name.Local == local {
			return strings.TrimSpace(a.Value)
		}
	}
	return ""
}

func odfAttrValue(attrs []xml.Attr, local string) string {
	for _, a := range attrs {
		if a.Name.Local == local {
			return strings.TrimSpace(a.Value)
		}
	}
	return ""
}

func docxHeadingLevelFromStyle(style string) int {
	style = strings.ToLower(strings.TrimSpace(style))
	if style == "" {
		return 0
	}

	normalized := strings.NewReplacer("-", "", "_", "", " ", "").Replace(style)
	if normalized == "title" {
		return 1
	}
	if !strings.HasPrefix(normalized, "heading") {
		return 0
	}
	levelRaw := strings.TrimPrefix(normalized, "heading")
	if levelRaw == "" {
		return 0
	}
	n, err := parseInt(levelRaw)
	if err != nil || n < 1 {
		return 0
	}
	if n > 6 {
		n = 6
	}
	return n
}

func docxListFromStyle(style string) (int, bool, bool) {
	style = strings.ToLower(strings.TrimSpace(style))
	if style == "" {
		return 0, false, false
	}

	normalized := strings.NewReplacer("-", "", "_", "", " ", "").Replace(style)
	switch {
	case strings.Contains(normalized, "listnumber"), strings.Contains(normalized, "numbered"), strings.Contains(normalized, "decimal"):
		return 1, true, true
	case strings.Contains(normalized, "listbullet"), strings.Contains(normalized, "bullet"):
		return 1, false, true
	default:
		return 0, false, false
	}
}

func odfListOrdered(attrs []xml.Attr) bool {
	for _, a := range attrs {
		if a.Name.Local == "style-name" || a.Name.Local == "name" {
			v := strings.ToLower(strings.TrimSpace(a.Value))
			if strings.Contains(v, "number") || strings.Contains(v, "num") || strings.Contains(v, "ordered") || strings.Contains(v, "decimal") {
				return true
			}
		}
		if a.Name.Local == "type" {
			v := strings.ToLower(strings.TrimSpace(a.Value))
			if strings.Contains(v, "number") || strings.Contains(v, "ordered") {
				return true
			}
		}
	}
	return false
}

func appendPageBreakBlock(blocks *[]string) {
	if blocks == nil {
		return
	}
	if len(*blocks) > 0 && (*blocks)[len(*blocks)-1] == pageBreakMarker {
		return
	}
	*blocks = append(*blocks, pageBreakMarker)
}

func blocksToPages(blocks []string, preserveLeading bool) []string {
	if len(blocks) == 0 {
		return []string{""}
	}

	pages := make([]string, 0, 4)
	current := make([]string, 0, 8)

	flush := func(force bool) {
		page := strings.Join(current, "\n\n")
		if preserveLeading {
			page = strings.TrimRightFunc(page, unicode.IsSpace)
		} else {
			page = strings.TrimSpace(page)
		}
		if page != "" || force {
			pages = append(pages, page)
		}
		current = current[:0]
	}

	for _, block := range blocks {
		if block == pageBreakMarker {
			flush(true)
			continue
		}
		if strings.TrimSpace(block) == "" {
			continue
		}
		if preserveLeading {
			block = strings.TrimRightFunc(block, unicode.IsSpace)
		} else {
			block = strings.TrimSpace(block)
		}
		current = append(current, block)
	}

	if len(current) > 0 || len(pages) == 0 {
		flush(false)
	}

	if len(pages) == 0 {
		return []string{""}
	}

	return pages
}

func cleanText(s string) string {
	s = strings.ReplaceAll(s, "\u00a0", " ")
	return s
}

func compactBlocksWithMode(blocks []string, preserveLeading bool) []string {
	out := make([]string, 0, len(blocks))
	for _, b := range blocks {
		if strings.TrimSpace(b) == "" {
			continue
		}
		if preserveLeading {
			b = strings.TrimRightFunc(b, unicode.IsSpace)
		} else {
			b = strings.TrimSpace(b)
		}
		out = append(out, b)
	}
	return out
}

func compressExtractionNewlines(text string) string {
	if text == "" {
		return text
	}

	parts := strings.Split(text, "\f")
	for i := range parts {
		parts[i] = collapseTripleNewlines(parts[i])
	}
	return strings.Join(parts, "\f")
}

func collapseTripleNewlines(s string) string {
	if !strings.Contains(s, "\n\n\n") {
		return s
	}

	var b strings.Builder
	b.Grow(len(s))
	run := 0

	for _, r := range s {
		if r == '\n' {
			run++
			if run <= 2 {
				b.WriteByte('\n')
			}
			continue
		}

		run = 0
		b.WriteRune(r)
	}

	return b.String()
}

func openInMemoryZip(data []byte) (*inMemoryZip, error) {
	zr, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		return nil, err
	}

	files := map[string]*zip.File{}
	for _, f := range zr.File {
		name := cleanZipPath(f.Name)
		if name == "" || strings.HasPrefix(name, "../") {
			continue
		}
		files[name] = f
	}

	return &inMemoryZip{files: files, cache: map[string][]byte{}}, nil
}

func (z *inMemoryZip) exists(name string) bool {
	_, ok := z.files[cleanZipPath(name)]
	return ok
}

func (z *inMemoryZip) read(name string) ([]byte, bool, error) {
	name = cleanZipPath(name)
	if name == "" {
		return nil, false, nil
	}

	if cached, ok := z.cache[name]; ok {
		return append([]byte(nil), cached...), true, nil
	}

	f, ok := z.files[name]
	if !ok {
		return nil, false, nil
	}

	rc, err := f.Open()
	if err != nil {
		return nil, false, err
	}
	defer rc.Close()

	data, err := io.ReadAll(rc)
	if err != nil {
		return nil, false, err
	}

	z.cache[name] = data
	return append([]byte(nil), data...), true, nil
}

func cleanZipPath(p string) string {
	p = strings.TrimSpace(strings.ReplaceAll(p, "\\", "/"))
	p = strings.TrimPrefix(p, "/")
	p = path.Clean(p)
	if p == "." {
		return ""
	}
	return p
}

func extractLegacyDOCText(data []byte) string {
	out := make([]string, 0)
	out = append(out, extractUTF16LERuns(data)...)
	out = append(out, extractASCIIRuns(data)...)

	seen := map[string]bool{}
	uniq := make([]string, 0, len(out))
	for _, s := range out {
		s = strings.TrimSpace(cleanText(s))
		if len([]rune(s)) < 4 {
			continue
		}
		if !containsLetterOrDigit(s) {
			continue
		}
		if seen[s] {
			continue
		}
		seen[s] = true
		uniq = append(uniq, s)
	}

	return strings.TrimSpace(strings.Join(uniq, "\n"))
}

func extractUTF16LERuns(data []byte) []string {
	if len(data) < 4 {
		return nil
	}

	runs := make([]string, 0)
	buf := make([]uint16, 0)
	flush := func() {
		if len(buf) < 4 {
			buf = buf[:0]
			return
		}
		s := strings.TrimSpace(string(utf16.Decode(buf)))
		if s != "" {
			runs = append(runs, s)
		}
		buf = buf[:0]
	}

	for i := 0; i+1 < len(data); i += 2 {
		u := binary.LittleEndian.Uint16(data[i : i+2])
		r := rune(u)
		if isLikelyDocRune(r) {
			buf = append(buf, u)
			continue
		}
		flush()
	}
	flush()

	return runs
}

func extractASCIIRuns(data []byte) []string {
	runs := make([]string, 0)
	buf := make([]byte, 0)
	flush := func() {
		if len(buf) < 8 {
			buf = buf[:0]
			return
		}
		s := strings.Join(strings.Fields(string(buf)), " ")
		s = strings.TrimSpace(s)
		if s != "" {
			runs = append(runs, s)
		}
		buf = buf[:0]
	}

	for _, b := range data {
		if isPrintableASCII(b) || b == '\n' || b == '\r' || b == '\t' {
			buf = append(buf, b)
			continue
		}
		flush()
	}
	flush()

	return runs
}

func isLikelyDocRune(r rune) bool {
	if r == 0 || r == '\uFFFD' {
		return false
	}
	if unicode.IsLetter(r) || unicode.IsDigit(r) {
		return true
	}
	if unicode.IsSpace(r) {
		return true
	}
	return strings.ContainsRune(".,;:!?()[]{}<>-_/\\@#&+*=\"'", r)
}

func containsLetterOrDigit(s string) bool {
	for _, r := range s {
		if unicode.IsLetter(r) || unicode.IsDigit(r) {
			return true
		}
	}
	return false
}

func isPrintableASCII(b byte) bool {
	return b >= 32 && b <= 126
}

func parseInt(s string) (int, error) {
	n := 0
	if s == "" {
		return 0, errors.New("empty")
	}
	for _, r := range s {
		if r < '0' || r > '9' {
			return 0, errors.New("invalid")
		}
		n = n*10 + int(r-'0')
	}
	return n, nil
}
