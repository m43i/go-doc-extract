package pdf

import (
	"bytes"
	"errors"
	"fmt"
	"regexp"
	"strconv"
)

func (d *pdfDoc) loadObject(objNum int) (any, error) {
	if objNum == 0 {
		return nil, nil
	}
	if v, ok := d.objects[objNum]; ok {
		return v, nil
	}
	entry, ok := d.xref[objNum]
	if !ok {
		d.ensureScannedObjects()
		entry, ok = d.xref[objNum]
		if !ok {
			return nil, fmt.Errorf("pdf: missing xref entry for object %d", objNum)
		}
	}
	if d.loading[objNum] {
		return nil, fmt.Errorf("pdf: cyclic object reference at %d", objNum)
	}
	d.loading[objNum] = true

	var (
		v         any
		parsedNum int
		err       error
	)

	switch entry.typ {
	case 1:
		v, parsedNum, err = d.parseObjectAt(entry.offset)
	case 2:
		v, err = d.loadCompressedObject(objNum, entry)
		parsedNum = objNum
	default:
		err = fmt.Errorf("pdf: unsupported xref entry type %d for object %d", entry.typ, objNum)
	}

	delete(d.loading, objNum)
	if err != nil {
		return nil, err
	}
	if parsedNum != objNum {
		return nil, fmt.Errorf("pdf: object mismatch for %d", objNum)
	}
	d.objects[objNum] = v
	return v, nil
}

func (d *pdfDoc) loadObjectRef(ref pdfRef) (any, error) {
	if v, ok := d.objects[ref.Obj]; ok {
		return v, nil
	}

	if entry, ok := d.xref[ref.Obj]; ok {
		if ref.Gen < 0 || entry.gen == ref.Gen {
			return d.loadObject(ref.Obj)
		}
	}

	if ref.Gen >= 0 {
		if offset, ok := d.findObjectOffset(ref.Obj, ref.Gen); ok {
			v, parsedNum, err := d.parseObjectAt(offset)
			if err == nil && parsedNum == ref.Obj {
				d.objects[ref.Obj] = v
				return v, nil
			}
		}
	}

	return d.loadObject(ref.Obj)
}

func (d *pdfDoc) findObjectOffset(objNum int, gen int) (int, bool) {
	pat := fmt.Sprintf(`(?m)%d\s+%d\s+obj\b`, objNum, gen)
	re := regexp.MustCompile(pat)
	matches := re.FindAllIndex(d.data, -1)
	if len(matches) == 0 {
		return 0, false
	}
	return matches[len(matches)-1][0], true
}

func (d *pdfDoc) ensureScannedObjects() {
	if d.scanned {
		return
	}
	d.scanned = true

	reObj := regexp.MustCompile(`(?m)(\d+)\s+(\d+)\s+obj\b`)
	matches := reObj.FindAllSubmatchIndex(d.data, -1)
	for _, m := range matches {
		if len(m) < 6 {
			continue
		}
		num, err1 := strconv.Atoi(string(d.data[m[2]:m[3]]))
		gen, err2 := strconv.Atoi(string(d.data[m[4]:m[5]]))
		if err1 != nil || err2 != nil {
			continue
		}
		if _, exists := d.xref[num]; exists {
			continue
		}
		d.xref[num] = xrefEntry{typ: 1, offset: m[0], gen: gen}
	}
}

func (d *pdfDoc) loadCompressedObject(objNum int, entry xrefEntry) (any, error) {
	if cached, ok := d.objStm[entry.objStm]; ok {
		if v, ok := cached[objNum]; ok {
			return v, nil
		}
	}

	objStmObj, err := d.loadObject(entry.objStm)
	if err != nil {
		return nil, err
	}
	stream, ok := objStmObj.(pdfStream)
	if !ok {
		return nil, fmt.Errorf("pdf: object stream %d is not a stream", entry.objStm)
	}

	decoded, err := decodeStreamContent(stream)
	if err != nil {
		return nil, err
	}
	n, ok := asInt(stream.Dict["N"])
	if !ok || n < 0 {
		return nil, fmt.Errorf("pdf: object stream %d missing N", entry.objStm)
	}
	first, ok := asInt(stream.Dict["First"])
	if !ok || first < 0 || first > len(decoded) {
		return nil, fmt.Errorf("pdf: object stream %d missing First", entry.objStm)
	}

	header := decoded[:first]
	body := decoded[first:]
	hp := &rawParser{data: header, pos: 0}

	objNums := make([]int, n)
	offs := make([]int, n)
	for i := range n {
		objN, ok := hp.parseInt()
		if !ok {
			return nil, fmt.Errorf("pdf: object stream %d invalid object header", entry.objStm)
		}
		off, ok := hp.parseInt()
		if !ok {
			return nil, fmt.Errorf("pdf: object stream %d invalid object offset", entry.objStm)
		}
		objNums[i] = objN
		offs[i] = off
	}

	parsed := map[int]any{}
	for i := range n {
		start := offs[i]
		if start < 0 || start > len(body) {
			continue
		}
		end := len(body)
		if i+1 < n {
			next := offs[i+1]
			if next >= start && next <= len(body) {
				end = next
			}
		}
		p := &rawParser{data: body[start:end], pos: 0}
		v, err := p.parseValue()
		if err != nil {
			continue
		}
		parsed[objNums[i]] = v
		d.objects[objNums[i]] = v
	}

	d.objStm[entry.objStm] = parsed
	v, ok := parsed[objNum]
	if !ok {
		return nil, fmt.Errorf("pdf: object %d not found in object stream %d", objNum, entry.objStm)
	}
	return v, nil
}

func parseObjectAtOffsetRaw(data []byte, offset int) (any, int, error) {
	return parseObjectAtOffset(data, offset, nil)
}

func parseObjectAtOffset(data []byte, offset int, resolve lengthRefResolver) (any, int, error) {
	p := &rawParser{data: data, pos: offset}
	p.skipWS()
	objNum, ok := p.parseInt()
	if !ok {
		return nil, 0, errors.New("pdf: invalid object number")
	}
	_, ok = p.parseInt() // generation
	if !ok {
		return nil, 0, errors.New("pdf: invalid object generation")
	}
	if p.readToken() != "obj" {
		return nil, 0, errors.New("pdf: expected obj")
	}

	v, err := p.parseValue()
	if err != nil {
		return nil, 0, err
	}

	p.skipWS()
	if dict, ok := v.(pdfDict); ok && bytes.HasPrefix(data[p.pos:], []byte("stream")) {
		p.pos += len("stream")
		if p.pos < len(data) && data[p.pos] == '\r' {
			p.pos++
		}
		if p.pos < len(data) && data[p.pos] == '\n' {
			p.pos++
		}

		start := p.pos
		length := -1
		if i, ok := asInt(dict["Length"]); ok {
			length = i
		} else if ref, ok := dict["Length"].(pdfRef); ok && resolve != nil {
			if i, ok := resolve(ref); ok {
				length = i
			}
		}

		var raw []byte
		if length >= 0 && start+length <= len(data) {
			raw = append([]byte(nil), data[start:start+length]...)
			p.pos = start + length
			if p.pos < len(data) && data[p.pos] == '\r' {
				p.pos++
			}
			if p.pos < len(data) && data[p.pos] == '\n' {
				p.pos++
			}
			if !bytes.HasPrefix(data[p.pos:], []byte("endstream")) {
				idx := bytes.Index(data[p.pos:], []byte("endstream"))
				if idx >= 0 {
					raw = append([]byte(nil), data[start:p.pos+idx]...)
					p.pos += idx
				}
			}
		} else {
			idx := bytes.Index(data[start:], []byte("endstream"))
			if idx < 0 {
				return nil, 0, errors.New("pdf: stream terminator missing")
			}
			raw = append([]byte(nil), data[start:start+idx]...)
			p.pos = start + idx
		}

		if !bytes.HasPrefix(data[p.pos:], []byte("endstream")) {
			return nil, 0, errors.New("pdf: malformed stream")
		}
		p.pos += len("endstream")
		v = pdfStream{Dict: dict, Raw: raw}
	}

	idx := bytes.Index(data[p.pos:], []byte("endobj"))
	if idx < 0 {
		return nil, 0, errors.New("pdf: endobj not found")
	}

	return v, objNum, nil
}

func (d *pdfDoc) parseObjectAt(offset int) (any, int, error) {
	return parseObjectAtOffset(d.data, offset, func(ref pdfRef) (int, bool) {
		lv, err := d.loadObject(ref.Obj)
		if err != nil {
			return 0, false
		}
		return asInt(lv)
	})
}
