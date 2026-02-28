package pdf

type pdfName string

type pdfRef struct {
	Obj int
	Gen int
}

type pdfString []byte
type pdfArray []any
type pdfDict map[string]any

type pdfStream struct {
	Dict pdfDict
	Raw  []byte
}

type xrefEntry struct {
	typ    int
	offset int
	gen    int
	objStm int
	index  int
}

type xrefSection struct {
	trailer pdfDict
	prev    int
	xrefStm int
	entries map[int]xrefEntry
}

type pdfDoc struct {
	data    []byte
	xref    map[int]xrefEntry
	trailer pdfDict
	objects map[int]any
	loading map[int]bool
	objStm  map[int]map[int]any
	scanned bool
}

type pageInfo struct {
	Dict      pdfDict
	Resources pdfDict
	MediaBox  [4]float64
	Height    float64
}

type layoutToken struct {
	text       string
	x0         float64
	x1         float64
	top        float64
	bottom     float64
	fontSize   float64
	fontName   string
	fontWeight float64
}

type pageWord struct {
	text   string
	x0     float64
	x1     float64
	top    float64
	bottom float64
}

type pageEdge struct {
	objectType  string
	orientation string
	x0          float64
	x1          float64
	top         float64
	bottom      float64
	width       float64
	height      float64
}

type pageExtract struct {
	tokens []layoutToken
	words  []pageWord
	edges  []pageEdge
	images []ImageResult
}

type pathSegment struct {
	x0 float64
	y0 float64
	x1 float64
	y1 float64
}

type lengthRefResolver func(pdfRef) (int, bool)

type fontInfo struct {
	toUnicode *cmap
	widths    map[int]float64
	defaultW  float64
	isCID     bool
	name      string
	weight    float64
}

type cmap struct {
	m      map[string]string
	minLen int
	maxLen int
}

type pdfRenderLine struct {
	text       string
	bottomAvg  float64
	maxHeight  float64
	fontSize   float64
	fontWeight float64
	boldRatio  float64
	wordCount  int
	charCount  int
	x0         float64
	x1         float64
}

type pdfRenderBlock struct {
	text             string
	fontSize         float64
	fontWeight       float64
	boldRatio        float64
	wordCount        int
	charCount        int
	lineCount        int
	x0               float64
	x1               float64
	gapBefore        float64
	gapAfter         float64
	bottomFirst      float64
	bottomLast       float64
	maxHeight        float64
	numberedLevel    int
	hasSectionNumber bool
}

type tokenLine struct {
	tokens    []layoutToken
	bottomAvg float64
	maxHeight float64
}

type mathLine struct {
	indices    []int
	tokens     []layoutToken
	text       string
	x0         float64
	x1         float64
	top        float64
	bottom     float64
	confidence float64
}

type matrix [6]float64

type textState struct {
	inText    bool
	tm        matrix
	lm        matrix
	font      *fontInfo
	fontSize  float64
	leading   float64
	charSpace float64
	wordSpace float64
	hScale    float64
}

type rawParser struct {
	data []byte
	pos  int
}

type contentParser struct {
	rawParser
}
