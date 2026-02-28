package pdf

import (
	"maps"
	"math"
	"unicode/utf16"
)

func asFloat(v any) (float64, bool) {
	switch t := v.(type) {
	case int:
		return float64(t), true
	case float64:
		return t, true
	default:
		return 0, false
	}
}

func asInt(v any) (int, bool) {
	f, ok := asFloat(v)
	if !ok {
		return 0, false
	}
	return int(f), true
}

func asIntArray(v any) ([]int, bool) {
	arr, ok := v.(pdfArray)
	if !ok {
		return nil, false
	}
	out := make([]int, len(arr))
	for i, item := range arr {
		n, ok := asInt(item)
		if !ok {
			return nil, false
		}
		out[i] = n
	}
	return out, true
}

func derefAny(v any) any {
	return v
}

func readBigEndian(b []byte) uint64 {
	var v uint64
	for _, c := range b {
		v = (v << 8) | uint64(c)
	}
	return v
}

func asName(v any) string {
	if n, ok := v.(pdfName); ok {
		return string(n)
	}
	return ""
}

func asFloatArray4(v any) ([4]float64, bool) {
	arr, ok := v.(pdfArray)
	if !ok || len(arr) != 4 {
		return [4]float64{}, false
	}
	var out [4]float64
	for i := range 4 {
		f, ok := asFloat(arr[i])
		if !ok {
			return [4]float64{}, false
		}
		out[i] = f
	}
	return out, true
}

func mergeDict(base, override pdfDict) pdfDict {
	if base == nil && override == nil {
		return nil
	}
	out := pdfDict{}
	maps.Copy(out, base)
	maps.Copy(out, override)
	return out
}

func isWhite(b byte) bool {
	return b == 0x00 || b == 0x09 || b == 0x0A || b == 0x0C || b == 0x0D || b == 0x20
}

func isDelimiter(b byte) bool {
	return b == '(' || b == ')' || b == '<' || b == '>' || b == '[' || b == ']' || b == '{' || b == '}' || b == '/' || b == '%'
}

func isNumberStart(b byte) bool {
	return (b >= '0' && b <= '9') || b == '+' || b == '-' || b == '.'
}

func isValidTextRune(r rune) bool {
	if r == 0 {
		return false
	}
	if r == 0xFFFD {
		return false
	}
	if r < 32 && r != '\t' && r != '\n' && r != '\r' {
		return false
	}
	if r >= 0xD800 && r <= 0xDFFF {
		return false
	}
	return true
}

func likelyNaturalText(s string) bool {
	if s == "" {
		return false
	}
	valid := 0
	for _, r := range s {
		if isValidTextRune(r) {
			valid++
		}
	}
	return valid*2 >= len([]rune(s))
}

func pdfUTF16ToString(b []byte) string {
	if len(b) == 0 {
		return ""
	}
	if len(b)%2 == 1 {
		return string(b)
	}
	units := make([]uint16, 0, len(b)/2)
	for i := 0; i+1 < len(b); i += 2 {
		units = append(units, uint16(b[i])<<8|uint16(b[i+1]))
	}
	return string(utf16.Decode(units))
}

func bytesToInt(b []byte) int {
	v := 0
	for _, c := range b {
		v = (v << 8) | int(c)
	}
	return v
}

func intToBytes(v int, n int) []byte {
	out := make([]byte, n)
	for i := n - 1; i >= 0; i-- {
		out[i] = byte(v & 0xFF)
		v >>= 8
	}
	return out
}

func min4(a, b, c, d float64) float64 {
	return math.Min(math.Min(a, b), math.Min(c, d))
}

func max4(a, b, c, d float64) float64 {
	return math.Max(math.Max(a, b), math.Max(c, d))
}
