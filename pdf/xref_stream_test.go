package pdf

import (
	"bytes"
	"context"
	"fmt"
	"strings"
	"testing"
)

func TestExtractXRefStream(t *testing.T) {
	content := []byte("BT /F1 12 Tf 72 100 Td (XRef Stream OK) Tj ET")

	pdfBytes := buildXRefStreamPDF(
		[]testObj{
			{num: 1, body: []byte("<< /Type /Catalog /Pages 2 0 R >>")},
			{num: 2, body: []byte("<< /Type /Pages /Kids [3 0 R] /Count 1 >>")},
			{num: 3, body: []byte("<< /Type /Page /Parent 2 0 R /MediaBox [0 0 300 144] /Resources << /Font << /F1 5 0 R >> >> /Contents 4 0 R >>")},
			{num: 4, body: streamObj(fmt.Sprintf("<< /Length %d >>", len(content)), content)},
			{num: 5, body: []byte("<< /Type /Font /Subtype /Type1 /BaseFont /Helvetica >>")},
		},
		6,
		1,
		nil,
	)

	res, err := Extract(context.Background(), pdfBytes)
	if err != nil {
		t.Fatalf("extract failed: %v", err)
	}
	if !strings.Contains(res.Text, "XRef Stream OK") {
		t.Fatalf("unexpected text %q", res.Text)
	}
}

func TestExtractXRefStreamWithObjectStream(t *testing.T) {
	content := []byte("BT /F1 12 Tf 72 100 Td (ObjStm OK) Tj ET")

	obj3 := "<< /Type /Page /Parent 2 0 R /MediaBox [0 0 300 144] /Resources << /Font << /F1 5 0 R >> >> /Contents 4 0 R >>"
	obj5 := "<< /Type /Font /Subtype /Type1 /BaseFont /Helvetica >>"
	header := fmt.Sprintf("3 0 5 %d ", len(obj3)+1)
	objStreamData := []byte(header + obj3 + " " + obj5)

	pdfBytes := buildXRefStreamPDF(
		[]testObj{
			{num: 1, body: []byte("<< /Type /Catalog /Pages 2 0 R >>")},
			{num: 2, body: []byte("<< /Type /Pages /Kids [3 0 R] /Count 1 >>")},
			{num: 4, body: streamObj(fmt.Sprintf("<< /Length %d >>", len(content)), content)},
			{num: 7, body: streamObj(fmt.Sprintf("<< /Type /ObjStm /N 2 /First %d /Length %d >>", len(header), len(objStreamData)), objStreamData)},
		},
		6,
		1,
		map[int]xrefEntry{
			3: {typ: 2, objStm: 7, index: 0},
			5: {typ: 2, objStm: 7, index: 1},
		},
	)

	res, err := Extract(context.Background(), pdfBytes)
	if err != nil {
		t.Fatalf("extract failed: %v", err)
	}
	if !strings.Contains(res.Text, "ObjStm OK") {
		t.Fatalf("unexpected text %q", res.Text)
	}
}

func buildXRefStreamPDF(objs []testObj, xrefObjNum int, rootObjNum int, custom map[int]xrefEntry) []byte {
	var buf bytes.Buffer
	buf.WriteString("%PDF-1.5\n")

	offsets := map[int]int{}
	maxNum := xrefObjNum
	for _, obj := range objs {
		if obj.num > maxNum {
			maxNum = obj.num
		}
		offsets[obj.num] = buf.Len()
		buf.WriteString(fmt.Sprintf("%d 0 obj\n", obj.num))
		buf.Write(obj.body)
		if len(obj.body) == 0 || obj.body[len(obj.body)-1] != '\n' {
			buf.WriteByte('\n')
		}
		buf.WriteString("endobj\n")
	}

	for n := range custom {
		if n > maxNum {
			maxNum = n
		}
	}

	xrefOffset := buf.Len()
	size := maxNum + 1
	entries := make([]xrefEntry, size)
	entries[0] = xrefEntry{typ: 0, gen: 65535}
	for i := 1; i < size; i++ {
		if off, ok := offsets[i]; ok {
			entries[i] = xrefEntry{typ: 1, offset: off, gen: 0}
		}
	}
	for n, e := range custom {
		if n >= 0 && n < len(entries) {
			entries[n] = e
		}
	}
	entries[xrefObjNum] = xrefEntry{typ: 1, offset: xrefOffset, gen: 0}

	xrefData := encodeXRefEntries(entries)
	xrefDict := fmt.Sprintf("<< /Type /XRef /Size %d /Root %d 0 R /W [1 4 2] /Length %d >>", size, rootObjNum, len(xrefData))

	buf.WriteString(fmt.Sprintf("%d 0 obj\n", xrefObjNum))
	buf.Write(streamObj(xrefDict, xrefData))
	buf.WriteString("\nendobj\n")

	buf.WriteString(fmt.Sprintf("startxref\n%d\n%%%%EOF\n", xrefOffset))
	return buf.Bytes()
}

func encodeXRefEntries(entries []xrefEntry) []byte {
	out := make([]byte, 0, len(entries)*7)
	for i, e := range entries {
		typ := e.typ
		f1 := 0
		f2 := 0
		switch typ {
		case 0:
			if i == 0 {
				f2 = 65535
			}
		case 1:
			f1 = e.offset
			f2 = e.gen
		case 2:
			f1 = e.objStm
			f2 = e.index
		default:
			typ = 0
		}
		out = append(out, byte(typ))
		out = append(out,
			byte((f1>>24)&0xFF),
			byte((f1>>16)&0xFF),
			byte((f1>>8)&0xFF),
			byte(f1&0xFF),
		)
		out = append(out, byte((f2>>8)&0xFF), byte(f2&0xFF))
	}
	return out
}
