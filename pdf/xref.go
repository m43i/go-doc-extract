package pdf

import (
	"bytes"
	"errors"
)

func parseDocument(data []byte) (*pdfDoc, error) {
	if !bytes.Contains(data, []byte("%PDF-")) {
		return nil, errors.New("pdf: invalid header")
	}

	start, err := findStartXRef(data)
	if err != nil {
		return nil, err
	}

	xref := map[int]xrefEntry{}
	trailer, err := parseXRefChain(data, start, xref)
	if err != nil {
		return nil, err
	}

	return &pdfDoc{
		data:    data,
		xref:    xref,
		trailer: trailer,
		objects: map[int]any{},
		loading: map[int]bool{},
		objStm:  map[int]map[int]any{},
	}, nil
}

func findStartXRef(data []byte) (int, error) {
	idx := bytes.LastIndex(data, []byte("startxref"))
	if idx < 0 {
		return 0, errors.New("pdf: startxref not found")
	}
	p := &rawParser{data: data, pos: idx + len("startxref")}
	p.skipWS()
	n, ok := p.parseInt()
	if !ok {
		return 0, errors.New("pdf: invalid startxref")
	}
	return n, nil
}

func parseXRefChain(data []byte, start int, entries map[int]xrefEntry) (pdfDict, error) {
	visited := map[int]bool{}
	var trailer pdfDict
	queue := []int{start}

	for len(queue) > 0 {
		offset := queue[0]
		queue = queue[1:]
		if offset <= 0 {
			continue
		}
		if visited[offset] {
			continue
		}
		visited[offset] = true

		section, err := parseXRefSection(data, offset)
		if err != nil {
			return nil, err
		}

		if trailer == nil {
			trailer = section.trailer
		}

		for objNum, entry := range section.entries {
			if _, exists := entries[objNum]; !exists {
				entries[objNum] = entry
			}
		}

		if section.xrefStm > 0 {
			queue = append(queue, section.xrefStm)
		}
		if section.prev > 0 {
			queue = append(queue, section.prev)
		}
	}

	if trailer == nil {
		return nil, errors.New("pdf: trailer not found")
	}
	return trailer, nil
}

func parseXRefSection(data []byte, offset int) (xrefSection, error) {
	p := &rawParser{data: data, pos: offset}
	p.skipWS()
	if bytes.HasPrefix(data[p.pos:], []byte("xref")) {
		return parseXRefTableSection(data, offset)
	}
	return parseXRefStreamSection(data, offset)
}

func parseXRefTableSection(data []byte, offset int) (xrefSection, error) {
	p := &rawParser{data: data, pos: offset}
	p.skipWS()
	kw := p.readToken()
	if kw != "xref" {
		return xrefSection{}, errors.New("pdf: invalid xref table")
	}

	entries := map[int]xrefEntry{}

	for {
		p.skipWS()
		if bytes.HasPrefix(data[p.pos:], []byte("trailer")) {
			p.pos += len("trailer")
			break
		}

		startObj, ok := p.parseInt()
		if !ok {
			return xrefSection{}, errors.New("pdf: invalid xref subsection")
		}
		count, ok := p.parseInt()
		if !ok {
			return xrefSection{}, errors.New("pdf: invalid xref subsection count")
		}

		for i := range count {
			off, ok := p.parseInt()
			if !ok {
				return xrefSection{}, errors.New("pdf: invalid xref entry offset")
			}
			gen, ok := p.parseInt()
			if !ok {
				return xrefSection{}, errors.New("pdf: invalid xref generation")
			}
			flag := p.readToken()
			if flag == "n" {
				entries[startObj+i] = xrefEntry{typ: 1, offset: off, gen: gen}
			}
		}
	}

	p.skipWS()
	v, err := p.parseValue()
	if err != nil {
		return xrefSection{}, err
	}
	trailer, ok := v.(pdfDict)
	if !ok {
		return xrefSection{}, errors.New("pdf: invalid trailer dictionary")
	}

	prev := 0
	if i, ok := asInt(trailer["Prev"]); ok {
		prev = i
	}
	xrefStm := 0
	if i, ok := asInt(trailer["XRefStm"]); ok {
		xrefStm = i
	}

	return xrefSection{trailer: trailer, prev: prev, xrefStm: xrefStm, entries: entries}, nil
}

func parseXRefStreamSection(data []byte, offset int) (xrefSection, error) {
	v, _, err := parseObjectAtOffsetRaw(data, offset)
	if err != nil {
		return xrefSection{}, err
	}
	sx, ok := v.(pdfStream)
	if !ok {
		return xrefSection{}, errors.New("pdf: xref stream object is not a stream")
	}
	if asName(sx.Dict["Type"]) != "XRef" {
		return xrefSection{}, errors.New("pdf: object at startxref is not an xref stream")
	}

	decoded, err := decodeStreamContent(sx)
	if err != nil {
		return xrefSection{}, err
	}

	w, ok := asIntArray(derefAny(sx.Dict["W"]))
	if !ok || len(w) != 3 {
		return xrefSection{}, errors.New("pdf: xref stream missing valid W array")
	}
	entryLen := w[0] + w[1] + w[2]
	if entryLen <= 0 {
		return xrefSection{}, errors.New("pdf: xref stream invalid field widths")
	}

	index, ok := asIntArray(derefAny(sx.Dict["Index"]))
	if !ok || len(index) == 0 {
		size, ok := asInt(sx.Dict["Size"])
		if !ok {
			return xrefSection{}, errors.New("pdf: xref stream missing Size")
		}
		index = []int{0, size}
	}
	if len(index)%2 != 0 {
		return xrefSection{}, errors.New("pdf: xref stream Index must have even length")
	}

	entries := map[int]xrefEntry{}
	pos := 0
	for i := 0; i < len(index); i += 2 {
		startObj := index[i]
		count := index[i+1]
		for j := range count {
			if pos+entryLen > len(decoded) {
				return xrefSection{}, errors.New("pdf: xref stream data truncated")
			}
			chunk := decoded[pos : pos+entryLen]
			pos += entryLen

			t := 1
			if w[0] > 0 {
				t = int(readBigEndian(chunk[:w[0]]))
			}
			f1 := int(readBigEndian(chunk[w[0] : w[0]+w[1]]))
			f2 := int(readBigEndian(chunk[w[0]+w[1]:]))
			objNum := startObj + j

			switch t {
			case 1:
				entries[objNum] = xrefEntry{typ: 1, offset: f1, gen: f2}
			case 2:
				entries[objNum] = xrefEntry{typ: 2, objStm: f1, index: f2}
			}
		}
	}

	prev := 0
	if i, ok := asInt(sx.Dict["Prev"]); ok {
		prev = i
	}
	xrefStm := 0
	if i, ok := asInt(sx.Dict["XRefStm"]); ok {
		xrefStm = i
	}

	return xrefSection{trailer: sx.Dict, prev: prev, xrefStm: xrefStm, entries: entries}, nil
}
