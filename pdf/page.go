package pdf

import (
	"context"
	"errors"
	"fmt"
	"io"
	"math"
)

// tjWordSpaceFraction is the minimum TJ displacement (as a fraction of
// fontSize) that is treated as a word space rather than kerning.  When a TJ
// numeric adjustment produces a displacement >= fontSize * tjWordSpaceFraction
// an explicit whitespace token is emitted so that downstream rendering inserts
// a space.  Typical kerning is 0–0.08 em; typical word-space is 0.15–0.40 em.
const tjWordSpaceFraction = 0.125

func (d *pdfDoc) deref(v any) any {
	if ref, ok := v.(pdfRef); ok {
		obj, err := d.loadObjectRef(ref)
		if err != nil {
			return nil
		}
		return obj
	}
	return v
}

func (d *pdfDoc) derefDict(v any) (pdfDict, bool) {
	v = d.deref(v)
	dict, ok := v.(pdfDict)
	return dict, ok
}

func (d *pdfDoc) pages() ([]pageInfo, error) {
	rootRef, ok := d.trailer["Root"].(pdfRef)
	if !ok {
		return nil, errors.New("pdf: missing trailer root")
	}
	rootObj, err := d.loadObjectRef(rootRef)
	if err != nil {
		return nil, err
	}
	catalog, ok := rootObj.(pdfDict)
	if !ok {
		return nil, errors.New("pdf: invalid catalog")
	}

	pagesNode := catalog["Pages"]
	var out []pageInfo
	if err := d.walkPages(pagesNode, nil, [4]float64{}, false, &out); err != nil {
		return nil, err
	}
	return out, nil
}

func (d *pdfDoc) walkPages(node any, inheritedRes pdfDict, inheritedMB [4]float64, hasMB bool, out *[]pageInfo) error {
	if ref, ok := node.(pdfRef); ok {
		obj, err := d.loadObjectRef(ref)
		if err != nil {
			return err
		}
		node = obj
	}

	dict, ok := d.derefDict(node)
	if !ok {
		resolved := d.deref(node)
		return fmt.Errorf("pdf: invalid page tree node (%T)", resolved)
	}

	nodeRes := inheritedRes
	if r, ok := d.derefDict(dict["Resources"]); ok {
		nodeRes = mergeDict(inheritedRes, r)
	}

	nodeMB := inheritedMB
	nodeHasMB := hasMB
	if mb, ok := asFloatArray4(d.deref(dict["MediaBox"])); ok {
		nodeMB = mb
		nodeHasMB = true
	}

	typ := asName(dict["Type"])
	kids, hasKids := d.deref(dict["Kids"]).(pdfArray)
	if typ == "Pages" || hasKids {
		for _, kid := range kids {
			if err := d.walkPages(kid, nodeRes, nodeMB, nodeHasMB, out); err != nil {
				return err
			}
		}
		return nil
	}

	if !nodeHasMB {
		nodeMB = [4]float64{0, 0, 612, 792}
	}
	pageHeight := nodeMB[3] - nodeMB[1]
	if pageHeight <= 0 {
		pageHeight = 792
	}

	*out = append(*out, pageInfo{
		Dict:      dict,
		Resources: nodeRes,
		MediaBox:  nodeMB,
		Height:    pageHeight,
	})
	return nil
}

func (d *pdfDoc) extractPage(ctx context.Context, page pageInfo, withImages bool, imgCounter *int) (pageExtract, error) {
	streams, err := d.pageContentStreams(page.Dict)
	if err != nil {
		return pageExtract{}, err
	}

	fonts, _ := d.pageFonts(page.Resources)
	ximages, _ := d.pageImages(page.Resources)

	tokens := make([]layoutToken, 0)
	images := make([]ImageResult, 0)
	edges := make([]pageEdge, 0)

	ctm := identityMatrix()
	stack := make([]matrix, 0)
	ts := textState{hScale: 1}
	path := make([]pathSegment, 0)
	hasCurrentPoint := false
	hasSubpathStart := false
	curX, curY := 0.0, 0.0
	startX, startY := 0.0, 0.0

	flushPathAsEdges := func(paint bool) {
		if paint && len(path) > 0 {
			edges = append(edges, pathSegmentsToEdges(path, ctm, page.Height)...)
		}
		path = path[:0]
		hasCurrentPoint = false
		hasSubpathStart = false
	}

	if err := ctx.Err(); err != nil {
		return pageExtract{}, err
	}

	var content []byte
	switch len(streams) {
	case 0:
		content = nil
	case 1:
		content = streams[0]
	default:
		total := len(streams) - 1
		for _, stream := range streams {
			total += len(stream)
		}
		content = make([]byte, 0, total)
		for i, stream := range streams {
			if i > 0 {
				content = append(content, '\n')
			}
			content = append(content, stream...)
		}
	}

	p := &contentParser{rawParser: rawParser{data: content}}
	operands := make([]any, 0, 8)

	for {
		if err := ctx.Err(); err != nil {
			return pageExtract{}, err
		}

		tok, isOp, err := p.next()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			return pageExtract{}, err
		}

		if !isOp {
			operands = append(operands, tok)
			continue
		}

		op := tok.(string)

		switch op {
		case "q":
			stack = append(stack, ctm)
		case "Q":
			flushPathAsEdges(false)
			if n := len(stack); n > 0 {
				ctm = stack[n-1]
				stack = stack[:n-1]
			}
		case "cm":
			if len(operands) >= 6 {
				a, _ := asFloat(operands[len(operands)-6])
				b, _ := asFloat(operands[len(operands)-5])
				c, _ := asFloat(operands[len(operands)-4])
				dv, _ := asFloat(operands[len(operands)-3])
				e, _ := asFloat(operands[len(operands)-2])
				f, _ := asFloat(operands[len(operands)-1])
				ctm = multiplyMatrix(matrix{a, b, c, dv, e, f}, ctm)
			}
		case "BT":
			ts.inText = true
			ts.tm = identityMatrix()
			ts.lm = identityMatrix()
		case "ET":
			ts.inText = false
		case "Tf":
			if len(operands) >= 2 {
				name := asName(operands[len(operands)-2])
				size, _ := asFloat(operands[len(operands)-1])
				ts.font = fonts[name]
				ts.fontSize = size
			}
		case "TL":
			if len(operands) >= 1 {
				ts.leading, _ = asFloat(operands[len(operands)-1])
			}
		case "Tc":
			if len(operands) >= 1 {
				ts.charSpace, _ = asFloat(operands[len(operands)-1])
			}
		case "Tw":
			if len(operands) >= 1 {
				ts.wordSpace, _ = asFloat(operands[len(operands)-1])
			}
		case "Tz":
			if len(operands) >= 1 {
				v, _ := asFloat(operands[len(operands)-1])
				ts.hScale = v / 100
			}
		case "Tm":
			if len(operands) >= 6 {
				a, _ := asFloat(operands[len(operands)-6])
				b, _ := asFloat(operands[len(operands)-5])
				c, _ := asFloat(operands[len(operands)-4])
				dv, _ := asFloat(operands[len(operands)-3])
				e, _ := asFloat(operands[len(operands)-2])
				f, _ := asFloat(operands[len(operands)-1])
				ts.tm = matrix{a, b, c, dv, e, f}
				ts.lm = ts.tm
			}
		case "Td":
			if len(operands) >= 2 {
				tx, _ := asFloat(operands[len(operands)-2])
				ty, _ := asFloat(operands[len(operands)-1])
				ts.lm = multiplyMatrix(translationMatrix(tx, ty), ts.lm)
				ts.tm = ts.lm
			}
		case "TD":
			if len(operands) >= 2 {
				tx, _ := asFloat(operands[len(operands)-2])
				ty, _ := asFloat(operands[len(operands)-1])
				ts.leading = -ty
				ts.lm = multiplyMatrix(translationMatrix(tx, ty), ts.lm)
				ts.tm = ts.lm
			}
		case "T*":
			ts.lm = multiplyMatrix(translationMatrix(0, -ts.leading), ts.lm)
			ts.tm = ts.lm
		case "Tj":
			if len(operands) >= 1 {
				if s, ok := operands[len(operands)-1].(pdfString); ok {
					tok := showTextToken(&ts, ctm, []byte(s), page.Height)
					if tok.text != "" {
						tokens = append(tokens, tok)
					}
				}
			}
		case "TJ":
			if len(operands) >= 1 {
				if arr, ok := operands[len(operands)-1].(pdfArray); ok {
					for _, item := range arr {
						if s, ok := item.(pdfString); ok {
							tok := showTextToken(&ts, ctm, []byte(s), page.Height)
							if tok.text != "" {
								tokens = append(tokens, tok)
							}
							continue
						}
						if n, ok := asFloat(item); ok {
							disp := -(n / 1000.0) * ts.fontSize * ts.hScale
							absFontSize := math.Abs(ts.fontSize)
							if absFontSize > 0 && math.Abs(disp) > absFontSize*tjWordSpaceFraction {
								// Large displacement indicates a word space.
								// Emit a whitespace token so downstream rendering
								// inserts a space, matching pdfplumber's approach
								// of treating explicit space chars as word breaks.
								spX, spY := applyMatrix(ctm, ts.tm[4], ts.tm[5])
								spTop := page.Height - (spY + ts.fontSize)
								spBottom := page.Height - spY
								if spTop > spBottom {
									spTop, spBottom = spBottom, spTop
								}
								tokens = append(tokens, layoutToken{
									text:     " ",
									x0:       spX,
									x1:       spX,
									top:      spTop,
									bottom:   spBottom,
									fontSize: ts.fontSize,
								})
							}
							ts.tm[4] += disp
						}
					}
				}
			}
		case "'":
			ts.lm = multiplyMatrix(translationMatrix(0, -ts.leading), ts.lm)
			ts.tm = ts.lm
			if len(operands) >= 1 {
				if s, ok := operands[len(operands)-1].(pdfString); ok {
					tok := showTextToken(&ts, ctm, []byte(s), page.Height)
					if tok.text != "" {
						tokens = append(tokens, tok)
					}
				}
			}
		case "\"":
			if len(operands) >= 3 {
				aw, _ := asFloat(operands[len(operands)-3])
				ac, _ := asFloat(operands[len(operands)-2])
				ts.wordSpace = aw
				ts.charSpace = ac
				ts.lm = multiplyMatrix(translationMatrix(0, -ts.leading), ts.lm)
				ts.tm = ts.lm
				if s, ok := operands[len(operands)-1].(pdfString); ok {
					tok := showTextToken(&ts, ctm, []byte(s), page.Height)
					if tok.text != "" {
						tokens = append(tokens, tok)
					}
				}
			}
		case "Do":
			if withImages && len(operands) >= 1 {
				name := asName(operands[len(operands)-1])
				if ximg, ok := ximages[name]; ok {
					imgData, err := extractImageData(ximg)
					if err == nil && len(imgData) > 0 {
						*imgCounter = *imgCounter + 1
						id := fmt.Sprintf("img-%d", *imgCounter)
						images = append(images, ImageResult{ID: id, Data: imgData, MimeType: detectMimeType(imgData)})

						x0, y0 := applyMatrix(ctm, 0, 0)
						x1, y1 := applyMatrix(ctm, 1, 0)
						x2, y2 := applyMatrix(ctm, 0, 1)
						x3, y3 := applyMatrix(ctm, 1, 1)
						minX := min4(x0, x1, x2, x3)
						maxX := max4(x0, x1, x2, x3)
						minY := min4(y0, y1, y2, y3)
						maxY := max4(y0, y1, y2, y3)

						tokens = append(tokens, layoutToken{
							text:   fmt.Sprintf("<img id=\"%s\" />", id),
							x0:     minX,
							x1:     maxX,
							top:    page.Height - maxY,
							bottom: page.Height - minY,
						})
					}
				}
			}
		case "m":
			if len(operands) >= 2 {
				x, _ := asFloat(operands[len(operands)-2])
				y, _ := asFloat(operands[len(operands)-1])
				curX, curY = x, y
				startX, startY = x, y
				hasCurrentPoint = true
				hasSubpathStart = true
			}
		case "l":
			if hasCurrentPoint && len(operands) >= 2 {
				x, _ := asFloat(operands[len(operands)-2])
				y, _ := asFloat(operands[len(operands)-1])
				path = append(path, pathSegment{x0: curX, y0: curY, x1: x, y1: y})
				curX, curY = x, y
			}
		case "re":
			if len(operands) >= 4 {
				x, _ := asFloat(operands[len(operands)-4])
				y, _ := asFloat(operands[len(operands)-3])
				w, _ := asFloat(operands[len(operands)-2])
				h, _ := asFloat(operands[len(operands)-1])
				x1 := x + w
				y1 := y + h
				path = append(path,
					pathSegment{x0: x, y0: y, x1: x1, y1: y},
					pathSegment{x0: x1, y0: y, x1: x1, y1: y1},
					pathSegment{x0: x1, y0: y1, x1: x, y1: y1},
					pathSegment{x0: x, y0: y1, x1: x, y1: y},
				)
				curX, curY = x, y
				hasCurrentPoint = true
				hasSubpathStart = true
				startX, startY = x, y
			}
		case "h":
			if hasCurrentPoint && hasSubpathStart {
				path = append(path, pathSegment{x0: curX, y0: curY, x1: startX, y1: startY})
				curX, curY = startX, startY
			}
		case "S", "s", "f", "F", "f*", "B", "B*", "b", "b*":
			flushPathAsEdges(true)
		case "n":
			flushPathAsEdges(false)
		}

		operands = operands[:0]
	}

	return pageExtract{
		tokens: tokens,
		words:  tokensToWords(tokens),
		edges:  edges,
		images: images,
	}, nil
}

func (d *pdfDoc) pageContentStreams(page pdfDict) ([][]byte, error) {
	v := d.deref(page["Contents"])
	if v == nil {
		return nil, nil
	}

	out := make([][]byte, 0)
	appendStream := func(s pdfStream) error {
		decoded, err := decodeStreamContent(s)
		if err != nil {
			return err
		}
		out = append(out, decoded)
		return nil
	}

	switch t := v.(type) {
	case pdfStream:
		if err := appendStream(t); err != nil {
			return nil, err
		}
	case pdfArray:
		for _, item := range t {
			raw := d.deref(item)
			s, ok := raw.(pdfStream)
			if !ok {
				continue
			}
			if err := appendStream(s); err != nil {
				return nil, err
			}
		}
	default:
		return nil, nil
	}

	return out, nil
}

func (d *pdfDoc) pageFonts(resources pdfDict) (map[string]*fontInfo, error) {
	fonts := map[string]*fontInfo{}
	fontDictRaw, ok := d.deref(resources["Font"]).(pdfDict)
	if !ok {
		return fonts, nil
	}

	for k, v := range fontDictRaw {
		dict, ok := d.deref(v).(pdfDict)
		if !ok {
			continue
		}
		fi, err := d.buildFont(dict)
		if err != nil {
			continue
		}
		fonts[k] = fi
	}

	return fonts, nil
}

func (d *pdfDoc) pageImages(resources pdfDict) (map[string]pdfStream, error) {
	images := map[string]pdfStream{}
	xobjDict, ok := d.deref(resources["XObject"]).(pdfDict)
	if !ok {
		return images, nil
	}

	for k, v := range xobjDict {
		s, ok := d.deref(v).(pdfStream)
		if !ok {
			continue
		}
		if asName(s.Dict["Subtype"]) == "Image" {
			images[k] = s
		}
	}

	return images, nil
}

func pathSegmentsToEdges(path []pathSegment, ctm matrix, pageHeight float64) []pageEdge {
	out := make([]pageEdge, 0, len(path))
	for _, seg := range path {
		x0, y0 := applyMatrix(ctm, seg.x0, seg.y0)
		x1, y1 := applyMatrix(ctm, seg.x1, seg.y1)

		t0 := pageHeight - y0
		t1 := pageHeight - y1
		dx := math.Abs(x1 - x0)
		dy := math.Abs(t1 - t0)

		if dx <= 0.5 && dy > 0 {
			x := (x0 + x1) / 2
			top := math.Min(t0, t1)
			bottom := math.Max(t0, t1)
			out = append(out, pageEdge{
				objectType:  "line",
				orientation: "v",
				x0:          x,
				x1:          x,
				top:         top,
				bottom:      bottom,
				height:      bottom - top,
				width:       0,
			})
			continue
		}

		if dy <= 0.5 && dx > 0 {
			y := (t0 + t1) / 2
			left := math.Min(x0, x1)
			right := math.Max(x0, x1)
			out = append(out, pageEdge{
				objectType:  "line",
				orientation: "h",
				x0:          left,
				x1:          right,
				top:         y,
				bottom:      y,
				width:       right - left,
				height:      0,
			})
		}
	}
	return out
}

func identityMatrix() matrix { return matrix{1, 0, 0, 1, 0, 0} }

func translationMatrix(tx, ty float64) matrix { return matrix{1, 0, 0, 1, tx, ty} }

func multiplyMatrix(a, b matrix) matrix {
	return matrix{
		a[0]*b[0] + a[1]*b[2],
		a[0]*b[1] + a[1]*b[3],
		a[2]*b[0] + a[3]*b[2],
		a[2]*b[1] + a[3]*b[3],
		a[4]*b[0] + a[5]*b[2] + b[4],
		a[4]*b[1] + a[5]*b[3] + b[5],
	}
}

func applyMatrix(m matrix, x, y float64) (float64, float64) {
	return m[0]*x + m[2]*y + m[4], m[1]*x + m[3]*y + m[5]
}

func showTextToken(ts *textState, ctm matrix, raw []byte, pageHeight float64) layoutToken {
	if ts.font == nil || len(raw) == 0 {
		return layoutToken{}
	}

	text, codes := ts.font.decode(raw)
	if text == "" {
		return layoutToken{}
	}

	advance := 0.0
	for _, code := range codes {
		advance += (ts.font.width(code) / 1000.0) * ts.fontSize
		advance += ts.charSpace
		if code == 32 {
			advance += ts.wordSpace
		}
	}
	advance *= ts.hScale

	x0, y0 := applyMatrix(ctm, ts.tm[4], ts.tm[5])
	x1, y1 := applyMatrix(ctm, ts.tm[4]+advance, ts.tm[5])

	minX := math.Min(x0, x1)
	maxX := math.Max(x0, x1)
	baseY := math.Min(y0, y1)
	top := pageHeight - (baseY + ts.fontSize)
	bottom := pageHeight - baseY

	ts.tm[4] += advance

	fontName := ""
	fontWeight := 0.0
	if ts.font != nil {
		fontName = ts.font.name
		fontWeight = ts.font.weight
	}
	if fontWeight <= 0 {
		fontWeight = fontWeightFromName(fontName)
	}

	return layoutToken{
		text:       text,
		x0:         minX,
		x1:         maxX,
		top:        top,
		bottom:     bottom,
		fontSize:   ts.fontSize,
		fontName:   fontName,
		fontWeight: fontWeight,
	}
}
