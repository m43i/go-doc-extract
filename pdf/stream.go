package pdf

import (
	"bytes"
	"compress/zlib"
	"encoding/ascii85"
	"encoding/hex"
	"errors"
	"fmt"
	"image"
	"image/color"
	"image/png"
	"io"
	"net/http"
)

func decodeStreamContent(s pdfStream) ([]byte, error) {
	filters, parms := streamFiltersAndParms(s.Dict)
	data := append([]byte(nil), s.Raw...)
	for i, f := range filters {
		switch f {
		case "FlateDecode", "Fl":
			zr, err := zlib.NewReader(bytes.NewReader(data))
			if err != nil {
				return nil, err
			}
			decoded, err := io.ReadAll(zr)
			_ = zr.Close()
			if err != nil {
				return nil, err
			}
			data = decoded
			if i < len(parms) && parms[i] != nil {
				predicted, err := applyPredictor(data, parms[i])
				if err != nil {
					return nil, err
				}
				data = predicted
			}
		case "ASCIIHexDecode", "AHx":
			decoded, err := decodeASCIIHex(data)
			if err != nil {
				return nil, err
			}
			data = decoded
		case "ASCII85Decode", "A85":
			decoded := make([]byte, len(data)*2)
			n, _, err := ascii85.Decode(decoded, bytes.TrimSpace(data), true)
			if err != nil {
				return nil, err
			}
			data = decoded[:n]
		case "RunLengthDecode", "RL":
			decoded, err := decodeRunLength(data)
			if err != nil {
				return nil, err
			}
			data = decoded
		default:
			return nil, fmt.Errorf("pdf: unsupported stream filter %s", f)
		}
	}
	return data, nil
}

func extractImageData(s pdfStream) ([]byte, error) {
	filters := streamFilters(s.Dict)
	if len(filters) == 0 {
		return append([]byte(nil), s.Raw...), nil
	}

	if hasFilter(filters, "DCTDecode", "DCT") || hasFilter(filters, "JPXDecode") {
		return append([]byte(nil), s.Raw...), nil
	}

	decoded, err := decodeStreamContent(s)
	if err != nil {
		return nil, err
	}

	width, _ := asInt(s.Dict["Width"])
	height, _ := asInt(s.Dict["Height"])
	bpc, _ := asInt(s.Dict["BitsPerComponent"])
	cs := asName(s.Dict["ColorSpace"])
	if cs == "" {
		if arr, ok := s.Dict["ColorSpace"].(pdfArray); ok && len(arr) > 0 {
			cs = asName(arr[0])
		}
	}

	if width <= 0 || height <= 0 || bpc != 8 {
		return decoded, nil
	}

	var img image.Image
	switch cs {
	case "DeviceGray":
		if len(decoded) < width*height {
			return decoded, nil
		}
		g := image.NewGray(image.Rect(0, 0, width, height))
		copy(g.Pix, decoded[:width*height])
		img = g
	case "DeviceRGB":
		if len(decoded) < width*height*3 {
			return decoded, nil
		}
		rgba := image.NewRGBA(image.Rect(0, 0, width, height))
		p := 0
		for y := range height {
			for x := range width {
				rgba.SetRGBA(x, y, color.RGBA{R: decoded[p], G: decoded[p+1], B: decoded[p+2], A: 255})
				p += 3
			}
		}
		img = rgba
	default:
		return decoded, nil
	}

	var b bytes.Buffer
	if err := png.Encode(&b, img); err != nil {
		return nil, err
	}
	return b.Bytes(), nil
}

func detectMimeType(data []byte) string {
	if len(data) == 0 {
		return "application/octet-stream"
	}
	return http.DetectContentType(data)
}

func hasFilter(filters []string, names ...string) bool {
	set := map[string]bool{}
	for _, f := range filters {
		set[f] = true
	}
	for _, name := range names {
		if set[name] {
			return true
		}
	}
	return false
}

func streamFilters(d pdfDict) []string {
	filters, _ := streamFiltersAndParms(d)
	return filters
}

func streamFiltersAndParms(d pdfDict) ([]string, []pdfDict) {
	v := d["Filter"]
	if v == nil {
		return nil, nil
	}
	parmsRaw := d["DecodeParms"]
	if parmsRaw == nil {
		parmsRaw = d["DP"]
	}

	switch t := v.(type) {
	case pdfName:
		parms := make([]pdfDict, 1)
		if dp, ok := parmsRaw.(pdfDict); ok {
			parms[0] = dp
		}
		return []string{string(t)}, parms
	case pdfArray:
		out := make([]string, 0, len(t))
		parms := make([]pdfDict, len(t))
		for _, item := range t {
			out = append(out, asName(item))
		}
		if pArr, ok := parmsRaw.(pdfArray); ok {
			for i := 0; i < len(pArr) && i < len(parms); i++ {
				if dp, ok := pArr[i].(pdfDict); ok {
					parms[i] = dp
				}
			}
		} else if dp, ok := parmsRaw.(pdfDict); ok {
			for i := range parms {
				parms[i] = dp
			}
		}
		return out, parms
	default:
		return nil, nil
	}
}

func applyPredictor(data []byte, params pdfDict) ([]byte, error) {
	predictor, ok := asInt(params["Predictor"])
	if !ok || predictor <= 1 {
		return data, nil
	}
	colors, ok := asInt(params["Colors"])
	if !ok || colors <= 0 {
		colors = 1
	}
	bits, ok := asInt(params["BitsPerComponent"])
	if !ok || bits <= 0 {
		bits = 8
	}
	columns, ok := asInt(params["Columns"])
	if !ok || columns <= 0 {
		columns = 1
	}

	bpp := (colors*bits + 7) / 8
	rowLen := (columns*colors*bits + 7) / 8
	if bpp <= 0 || rowLen <= 0 {
		return nil, errors.New("pdf: invalid predictor parameters")
	}

	decodeRow := func(ft byte, row, prev []byte) {
		switch ft {
		case 0:
			return
		case 1:
			for i := range row {
				left := byte(0)
				if i >= bpp {
					left = row[i-bpp]
				}
				row[i] = row[i] + left
			}
		case 2:
			for i := range row {
				up := byte(0)
				if prev != nil {
					up = prev[i]
				}
				row[i] = row[i] + up
			}
		case 3:
			for i := range row {
				left := byte(0)
				if i >= bpp {
					left = row[i-bpp]
				}
				up := byte(0)
				if prev != nil {
					up = prev[i]
				}
				row[i] = row[i] + byte((int(left)+int(up))/2)
			}
		case 4:
			for i := range row {
				left := byte(0)
				if i >= bpp {
					left = row[i-bpp]
				}
				up := byte(0)
				upLeft := byte(0)
				if prev != nil {
					up = prev[i]
					if i >= bpp {
						upLeft = prev[i-bpp]
					}
				}
				row[i] = row[i] + paethPredictor(left, up, upLeft)
			}
		}
	}

	switch predictor {
	case 10, 11, 12, 13, 14:
		if stride := rowLen + 1; len(data)%stride == 0 {
			rows := len(data) / stride
			out := make([]byte, rows*rowLen)
			var prev []byte
			for r := range rows {
				start := r * stride
				ft := data[start]
				row := append([]byte(nil), data[start+1:start+1+rowLen]...)
				decodeRow(ft, row, prev)
				copy(out[r*rowLen:(r+1)*rowLen], row)
				prev = out[r*rowLen : (r+1)*rowLen]
			}
			return out, nil
		}
		if len(data)%rowLen != 0 {
			return nil, errors.New("pdf: invalid predictor row length")
		}
		rows := len(data) / rowLen
		out := make([]byte, len(data))
		var prev []byte
		filterType := byte(predictor - 10)
		for r := range rows {
			row := append([]byte(nil), data[r*rowLen:(r+1)*rowLen]...)
			decodeRow(filterType, row, prev)
			copy(out[r*rowLen:(r+1)*rowLen], row)
			prev = out[r*rowLen : (r+1)*rowLen]
		}
		return out, nil
	case 15:
		if rowLen == 0 {
			return nil, errors.New("pdf: invalid predictor row length")
		}
		stride := rowLen + 1
		if len(data)%stride != 0 {
			return nil, errors.New("pdf: invalid predictor stride")
		}
		rows := len(data) / stride
		out := make([]byte, rows*rowLen)
		var prev []byte
		for r := range rows {
			start := r * stride
			ft := data[start]
			row := append([]byte(nil), data[start+1:start+1+rowLen]...)
			decodeRow(ft, row, prev)
			copy(out[r*rowLen:(r+1)*rowLen], row)
			prev = out[r*rowLen : (r+1)*rowLen]
		}
		return out, nil
	default:
		return data, nil
	}
}

func paethPredictor(a, b, c byte) byte {
	pa := int(a)
	pb := int(b)
	pc := int(c)
	p := pa + pb - pc
	da := absInt(p - pa)
	db := absInt(p - pb)
	dc := absInt(p - pc)
	if da <= db && da <= dc {
		return a
	}
	if db <= dc {
		return b
	}
	return c
}

func absInt(v int) int {
	if v < 0 {
		return -v
	}
	return v
}

func decodeASCIIHex(data []byte) ([]byte, error) {
	filtered := make([]byte, 0, len(data))
	for _, b := range data {
		if isWhite(b) {
			continue
		}
		if b == '>' {
			break
		}
		filtered = append(filtered, b)
	}
	if len(filtered)%2 == 1 {
		filtered = append(filtered, '0')
	}
	out := make([]byte, hex.DecodedLen(len(filtered)))
	_, err := hex.Decode(out, filtered)
	if err != nil {
		return nil, err
	}
	return out, nil
}

func decodeRunLength(data []byte) ([]byte, error) {
	out := make([]byte, 0, len(data))
	for i := 0; i < len(data); {
		n := int(data[i])
		i++
		if n == 128 {
			break
		}
		if n <= 127 {
			count := n + 1
			if i+count > len(data) {
				return nil, errors.New("pdf: invalid runlength data")
			}
			out = append(out, data[i:i+count]...)
			i += count
			continue
		}
		if i >= len(data) {
			return nil, errors.New("pdf: invalid runlength repeat")
		}
		count := 257 - n
		for range count {
			out = append(out, data[i])
		}
		i++
	}
	return out, nil
}
