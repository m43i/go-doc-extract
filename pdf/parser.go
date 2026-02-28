package pdf

import (
	"bytes"
	"encoding/hex"
	"errors"
	"io"
	"strconv"
)

func (p *rawParser) skipWS() {
	for p.pos < len(p.data) {
		b := p.data[p.pos]
		if isWhite(b) {
			p.pos++
			continue
		}
		if b == '%' {
			for p.pos < len(p.data) && p.data[p.pos] != '\n' && p.data[p.pos] != '\r' {
				p.pos++
			}
			continue
		}
		break
	}
}

func (p *rawParser) parseValue() (any, error) {
	p.skipWS()
	if p.pos >= len(p.data) {
		return nil, io.EOF
	}

	b := p.data[p.pos]
	switch {
	case b == '/':
		return p.parseName(), nil
	case b == '(':
		return p.parseLiteralString()
	case b == '<':
		if p.pos+1 < len(p.data) && p.data[p.pos+1] == '<' {
			return p.parseDict()
		}
		return p.parseHexString()
	case b == '[':
		return p.parseArray()
	case isNumberStart(b):
		return p.parseNumberOrRef()
	default:
		tok := p.readToken()
		switch tok {
		case "true":
			return true, nil
		case "false":
			return false, nil
		case "null":
			return nil, nil
		}
		if tok == "" {
			return nil, errors.New("pdf: invalid token")
		}
		return tok, nil
	}
}

func (p *rawParser) parseNumberOrRef() (any, error) {
	n1, int1, ok := p.parseNumeric()
	if !ok {
		return nil, errors.New("pdf: invalid number")
	}
	if int1 {
		saved := p.pos
		p.skipWS()
		n2, int2, ok := p.parseNumeric()
		if ok && int2 {
			p.skipWS()
			tok := p.readToken()
			if tok == "R" {
				return pdfRef{Obj: int(n1), Gen: int(n2)}, nil
			}
		}
		p.pos = saved
		return int(n1), nil
	}
	return n1, nil
}

func (p *rawParser) parseName() pdfName {
	if p.pos < len(p.data) && p.data[p.pos] == '/' {
		p.pos++
	}
	start := p.pos
	for p.pos < len(p.data) && !isDelimiter(p.data[p.pos]) && !isWhite(p.data[p.pos]) {
		p.pos++
	}
	raw := p.data[start:p.pos]
	if bytes.Contains(raw, []byte{'#'}) {
		decoded := make([]byte, 0, len(raw))
		for i := 0; i < len(raw); i++ {
			if raw[i] == '#' && i+2 < len(raw) {
				if b, err := hex.DecodeString(string(raw[i+1 : i+3])); err == nil && len(b) == 1 {
					decoded = append(decoded, b[0])
					i += 2
					continue
				}
			}
			decoded = append(decoded, raw[i])
		}
		return pdfName(decoded)
	}
	return pdfName(raw)
}

func (p *rawParser) parseLiteralString() (pdfString, error) {
	if p.pos >= len(p.data) || p.data[p.pos] != '(' {
		return nil, errors.New("pdf: invalid literal string")
	}
	p.pos++
	depth := 1
	out := make([]byte, 0)

	for p.pos < len(p.data) {
		b := p.data[p.pos]
		p.pos++

		if b == '\\' {
			if p.pos >= len(p.data) {
				break
			}
			n := p.data[p.pos]
			p.pos++
			switch n {
			case 'n':
				out = append(out, '\n')
			case 'r':
				out = append(out, '\r')
			case 't':
				out = append(out, '\t')
			case 'b':
				out = append(out, '\b')
			case 'f':
				out = append(out, '\f')
			case '(', ')', '\\':
				out = append(out, n)
			case '\n':
			case '\r':
				if p.pos < len(p.data) && p.data[p.pos] == '\n' {
					p.pos++
				}
			default:
				if n >= '0' && n <= '7' {
					oct := []byte{n}
					for i := 0; i < 2 && p.pos < len(p.data); i++ {
						c := p.data[p.pos]
						if c < '0' || c > '7' {
							break
						}
						oct = append(oct, c)
						p.pos++
					}
					v, _ := strconv.ParseInt(string(oct), 8, 64)
					out = append(out, byte(v))
				} else {
					out = append(out, n)
				}
			}
			continue
		}

		if b == '(' {
			depth++
			out = append(out, b)
			continue
		}
		if b == ')' {
			depth--
			if depth == 0 {
				return pdfString(out), nil
			}
			out = append(out, b)
			continue
		}
		out = append(out, b)
	}

	return nil, errors.New("pdf: unterminated string")
}

func (p *rawParser) parseHexString() (pdfString, error) {
	if p.pos >= len(p.data) || p.data[p.pos] != '<' {
		return nil, errors.New("pdf: invalid hex string")
	}
	p.pos++
	start := p.pos
	for p.pos < len(p.data) && p.data[p.pos] != '>' {
		p.pos++
	}
	if p.pos >= len(p.data) {
		return nil, errors.New("pdf: unterminated hex string")
	}
	raw := make([]byte, 0, p.pos-start)
	for _, b := range p.data[start:p.pos] {
		if !isWhite(b) {
			raw = append(raw, b)
		}
	}
	p.pos++
	if len(raw)%2 == 1 {
		raw = append(raw, '0')
	}
	out := make([]byte, hex.DecodedLen(len(raw)))
	if _, err := hex.Decode(out, raw); err != nil {
		return nil, err
	}
	return pdfString(out), nil
}

func (p *rawParser) parseArray() (pdfArray, error) {
	if p.pos >= len(p.data) || p.data[p.pos] != '[' {
		return nil, errors.New("pdf: invalid array")
	}
	p.pos++
	out := make(pdfArray, 0)
	for {
		p.skipWS()
		if p.pos >= len(p.data) {
			return nil, errors.New("pdf: unterminated array")
		}
		if p.data[p.pos] == ']' {
			p.pos++
			return out, nil
		}
		v, err := p.parseValue()
		if err != nil {
			return nil, err
		}
		out = append(out, v)
	}
}

func (p *rawParser) parseDict() (pdfDict, error) {
	if p.pos+1 >= len(p.data) || p.data[p.pos] != '<' || p.data[p.pos+1] != '<' {
		return nil, errors.New("pdf: invalid dictionary")
	}
	p.pos += 2
	d := pdfDict{}
	for {
		p.skipWS()
		if p.pos+1 < len(p.data) && p.data[p.pos] == '>' && p.data[p.pos+1] == '>' {
			p.pos += 2
			return d, nil
		}
		k, err := p.parseValue()
		if err != nil {
			return nil, err
		}
		kn, ok := k.(pdfName)
		if !ok {
			return nil, errors.New("pdf: dictionary key is not a name")
		}
		v, err := p.parseValue()
		if err != nil {
			return nil, err
		}
		d[string(kn)] = v
	}
}

func (p *rawParser) parseInt() (int, bool) {
	n, isInt, ok := p.parseNumeric()
	if !ok || !isInt {
		return 0, false
	}
	return int(n), true
}

func (p *rawParser) parseNumeric() (float64, bool, bool) {
	p.skipWS()
	if p.pos >= len(p.data) {
		return 0, false, false
	}
	start := p.pos
	hasDot := false
	hasDigit := false

	if p.data[p.pos] == '+' || p.data[p.pos] == '-' {
		p.pos++
	}
	for p.pos < len(p.data) {
		b := p.data[p.pos]
		if b >= '0' && b <= '9' {
			hasDigit = true
			p.pos++
			continue
		}
		if b == '.' && !hasDot {
			hasDot = true
			p.pos++
			continue
		}
		break
	}
	if !hasDigit {
		p.pos = start
		return 0, false, false
	}
	s := string(p.data[start:p.pos])
	v, err := strconv.ParseFloat(s, 64)
	if err != nil {
		p.pos = start
		return 0, false, false
	}
	return v, !hasDot, true
}

func (p *rawParser) readToken() string {
	p.skipWS()
	if p.pos >= len(p.data) {
		return ""
	}
	start := p.pos
	for p.pos < len(p.data) && !isWhite(p.data[p.pos]) && !isDelimiter(p.data[p.pos]) {
		p.pos++
	}
	return string(p.data[start:p.pos])
}

func (p *contentParser) next() (any, bool, error) {
	p.skipWS()
	if p.pos >= len(p.data) {
		return nil, false, io.EOF
	}
	b := p.data[p.pos]

	if b == '/' || b == '(' || b == '[' || b == '<' || isNumberStart(b) {
		v, err := p.parseValue()
		return v, false, err
	}

	if b == '\'' || b == '"' {
		p.pos++
		return string(b), true, nil
	}

	if bytes.HasPrefix(p.data[p.pos:], []byte("true")) || bytes.HasPrefix(p.data[p.pos:], []byte("false")) || bytes.HasPrefix(p.data[p.pos:], []byte("null")) {
		v, err := p.parseValue()
		return v, false, err
	}

	tok := p.readToken()
	if tok == "" {
		return nil, false, io.EOF
	}
	return tok, true, nil
}
