package pdf

import (
	"encoding/hex"
	"maps"
	"math"
	"strconv"
	"strings"
)

func (d *pdfDoc) buildFont(dict pdfDict) (*fontInfo, error) {
	f := &fontInfo{
		widths:   map[int]float64{},
		defaultW: 500,
		name:     asName(dict["BaseFont"]),
		weight:   fontWeightFromName(asName(dict["BaseFont"])),
	}

	if desc, ok := d.deref(dict["FontDescriptor"]).(pdfDict); ok {
		if w, ok := asFloat(desc["MissingWidth"]); ok {
			f.defaultW = w
		}
		if fw, ok := asFloat(desc["FontWeight"]); ok && fw > 0 {
			f.weight = fw
		}
	}

	if toUni, ok := d.deref(dict["ToUnicode"]).(pdfStream); ok {
		decoded, err := decodeStreamContent(toUni)
		if err == nil {
			f.toUnicode = parseToUnicode(decoded)
		}
	}

	subtype := asName(dict["Subtype"])
	if subtype == "Type0" {
		f.isCID = true
		dfArr, _ := d.deref(dict["DescendantFonts"]).(pdfArray)
		if len(dfArr) > 0 {
			dfd, _ := d.deref(dfArr[0]).(pdfDict)
			if dfd != nil {
				if f.name == "" {
					f.name = asName(dfd["BaseFont"])
					f.weight = fontWeightFromName(f.name)
				}
				if w, ok := asFloat(dfd["DW"]); ok {
					f.defaultW = w
				}
				if dfDesc, ok := d.deref(dfd["FontDescriptor"]).(pdfDict); ok {
					if fw, ok := asFloat(dfDesc["FontWeight"]); ok && fw > 0 {
						f.weight = fw
					}
				}
				if wArr, ok := d.deref(dfd["W"]).(pdfArray); ok {
					maps.Copy(f.widths, parseCIDWidths(wArr))
				}
			}
		}
	} else {
		firstChar, _ := asInt(dict["FirstChar"])
		if wArr, ok := d.deref(dict["Widths"]).(pdfArray); ok {
			for i, w := range wArr {
				if wf, ok := asFloat(w); ok {
					f.widths[firstChar+i] = wf
				}
			}
		}
	}

	if f.weight <= 0 {
		f.weight = fontWeightFromName(f.name)
	}
	if f.weight <= 0 {
		f.weight = 400
	}

	return f, nil
}

func (f *fontInfo) decode(raw []byte) (string, []int) {
	if len(raw) == 0 {
		return "", nil
	}

	out := strings.Builder{}
	codes := make([]int, 0, len(raw))

	if f.toUnicode != nil {
		for i := 0; i < len(raw); {
			matched := false
			for l := f.toUnicode.maxLen; l >= f.toUnicode.minLen; l-- {
				if l == 0 || i+l > len(raw) {
					continue
				}
				seg := raw[i : i+l]
				if txt, ok := f.toUnicode.m[string(seg)]; ok {
					out.WriteString(txt)
					codes = append(codes, bytesToInt(seg))
					i += l
					matched = true
					break
				}
			}
			if matched {
				continue
			}
			b := raw[i]
			out.WriteRune(rune(b))
			codes = append(codes, int(b))
			i++
		}
		return out.String(), codes
	}

	if f.isCID && len(raw) > 1 {
		if len(raw)%2 == 0 {
			utf := pdfUTF16ToString(raw)
			if likelyNaturalText(utf) {
				for i := 0; i < len(raw); i += 2 {
					codes = append(codes, int(raw[i])<<8|int(raw[i+1]))
				}
				return utf, codes
			}
		}

		for i := 0; i < len(raw); i += 2 {
			if i+1 >= len(raw) {
				b := raw[i]
				out.WriteRune(rune(b))
				codes = append(codes, int(b))
				continue
			}
			code := int(raw[i])<<8 | int(raw[i+1])
			codes = append(codes, code)
			r := rune(code)
			if isValidTextRune(r) {
				out.WriteRune(r)
			} else {
				out.WriteRune(' ')
			}
		}
		return out.String(), codes
	}

	for _, b := range raw {
		out.WriteRune(rune(b))
		codes = append(codes, int(b))
	}

	return out.String(), codes
}

func (f *fontInfo) width(code int) float64 {
	if w, ok := f.widths[code]; ok {
		return w
	}
	return f.defaultW
}

func parseToUnicode(data []byte) *cmap {
	tokens := tokenizeCMap(data)
	if len(tokens) == 0 {
		return nil
	}

	cm := &cmap{m: map[string]string{}, minLen: math.MaxInt32, maxLen: 0}

	for i := 0; i < len(tokens); i++ {
		n, err := strconv.Atoi(tokens[i])
		if err != nil || i+1 >= len(tokens) {
			continue
		}
		kind := tokens[i+1]
		i += 2

		switch kind {
		case "beginbfchar":
			for j := 0; j < n && i+1 < len(tokens); j++ {
				src := parseHexToken(tokens[i])
				dst := parseHexToken(tokens[i+1])
				i += 2
				if len(src) == 0 || len(dst) == 0 {
					continue
				}
				cm.m[string(src)] = pdfUTF16ToString(dst)
				if len(src) < cm.minLen {
					cm.minLen = len(src)
				}
				if len(src) > cm.maxLen {
					cm.maxLen = len(src)
				}
			}
		case "beginbfrange":
			for j := 0; j < n && i < len(tokens); j++ {
				if i+2 >= len(tokens) {
					break
				}
				start := parseHexToken(tokens[i])
				end := parseHexToken(tokens[i+1])
				i += 2
				if len(start) == 0 || len(end) == 0 {
					continue
				}
				startCode := bytesToInt(start)
				endCode := bytesToInt(end)
				if i < len(tokens) && tokens[i] == "[" {
					i++
					for code := startCode; code <= endCode && i < len(tokens); code++ {
						if tokens[i] == "]" {
							i++
							break
						}
						dst := parseHexToken(tokens[i])
						i++
						if len(dst) == 0 {
							continue
						}
						cm.m[string(intToBytes(code, len(start)))] = pdfUTF16ToString(dst)
					}
				} else {
					dst := parseHexToken(tokens[i])
					i++
					if len(dst) == 0 {
						continue
					}
					baseRune := []rune(pdfUTF16ToString(dst))
					if len(baseRune) != 1 {
						for code := startCode; code <= endCode; code++ {
							cm.m[string(intToBytes(code, len(start)))] = pdfUTF16ToString(dst)
						}
					} else {
						for code := startCode; code <= endCode; code++ {
							cm.m[string(intToBytes(code, len(start)))] = string(rune(int(baseRune[0]) + (code - startCode)))
						}
					}
				}
				if len(start) < cm.minLen {
					cm.minLen = len(start)
				}
				if len(start) > cm.maxLen {
					cm.maxLen = len(start)
				}
			}
		}
	}

	if len(cm.m) == 0 {
		return nil
	}
	if cm.minLen == math.MaxInt32 {
		cm.minLen = 1
	}
	if cm.maxLen == 0 {
		cm.maxLen = 1
	}
	return cm
}

func tokenizeCMap(data []byte) []string {
	out := make([]string, 0)
	i := 0
	for i < len(data) {
		b := data[i]
		if isWhite(b) {
			i++
			continue
		}
		if b == '%' {
			for i < len(data) && data[i] != '\n' && data[i] != '\r' {
				i++
			}
			continue
		}
		if b == '<' {
			if i+1 < len(data) && data[i+1] == '<' {
				out = append(out, "<<")
				i += 2
				continue
			}
			j := i + 1
			for j < len(data) && data[j] != '>' {
				j++
			}
			if j < len(data) {
				out = append(out, string(data[i:j+1]))
				i = j + 1
				continue
			}
			i++
			continue
		}
		if b == '>' {
			if i+1 < len(data) && data[i+1] == '>' {
				out = append(out, ">>")
				i += 2
			} else {
				i++
			}
			continue
		}
		if b == '[' || b == ']' {
			out = append(out, string(b))
			i++
			continue
		}
		j := i
		for j < len(data) && !isWhite(data[j]) && data[j] != '[' && data[j] != ']' && data[j] != '<' && data[j] != '>' {
			j++
		}
		if j > i {
			out = append(out, string(data[i:j]))
			i = j
			continue
		}
		i++
	}
	return out
}

func parseHexToken(tok string) []byte {
	if len(tok) < 2 || tok[0] != '<' || tok[len(tok)-1] != '>' {
		return nil
	}
	h := tok[1 : len(tok)-1]
	if len(h)%2 == 1 {
		h += "0"
	}
	b, err := hex.DecodeString(h)
	if err != nil {
		return nil
	}
	return b
}

func parseCIDWidths(arr pdfArray) map[int]float64 {
	out := map[int]float64{}
	for i := 0; i < len(arr); {
		start, ok := asInt(arr[i])
		if !ok || i+1 >= len(arr) {
			break
		}
		i++
		switch t := arr[i].(type) {
		case pdfArray:
			for j, v := range t {
				if w, ok := asFloat(v); ok {
					out[start+j] = w
				}
			}
			i++
		default:
			end, ok := asInt(arr[i])
			if !ok || i+1 >= len(arr) {
				break
			}
			i++
			w, ok := asFloat(arr[i])
			if !ok {
				break
			}
			for code := start; code <= end; code++ {
				out[code] = w
			}
			i++
		}
	}
	return out
}

func isBoldFontName(name string) bool {
	if name == "" {
		return false
	}
	name = strings.ToLower(name)
	return strings.Contains(name, "bold") || strings.Contains(name, "black") || strings.Contains(name, "heavy") || strings.Contains(name, "demi") || strings.Contains(name, "semibold")
}

func fontWeightFromName(name string) float64 {
	if name == "" {
		return 0
	}

	name = strings.ToLower(name)
	compact := strings.NewReplacer("-", "", "_", "", " ", "").Replace(name)

	switch {
	case strings.Contains(compact, "thin") || strings.Contains(compact, "hairline"):
		return 100
	case strings.Contains(compact, "extralight") || strings.Contains(compact, "ultralight"):
		return 200
	case strings.Contains(compact, "light"):
		return 300
	case strings.Contains(compact, "book"):
		return 350
	case strings.Contains(compact, "medium"):
		return 500
	case strings.Contains(compact, "semibold") || strings.Contains(compact, "demibold") || strings.Contains(compact, "demi"):
		return 600
	case strings.Contains(compact, "extrabold") || strings.Contains(compact, "ultrabold") || strings.Contains(compact, "heavy"):
		return 800
	case strings.Contains(compact, "black"):
		return 900
	case strings.Contains(compact, "bold"):
		return 700
	default:
		return 400
	}
}
