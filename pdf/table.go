package pdf

import (
	"errors"
	"fmt"
	"math"
	"sort"
	"strings"
)

const (
	defaultSnapTolerance   = 3.0
	defaultJoinTolerance   = 3.0
	defaultMinWordsV       = 3
	defaultMinWordsH       = 1
	defaultMinRows         = 2
	defaultMinCols         = 2
	defaultEdgeMinLength   = 3.0
	defaultEdgeMinPrefilt  = 1.0
	defaultInterTolerance  = 3.0
	defaultTextTolerance   = 3.0
	pointEqualityTolerance = 0.001
)

var tableStrategies = map[string]bool{
	"lines":        true,
	"lines_strict": true,
	"text":         true,
	"explicit":     true,
}

type tableSettings struct {
	VerticalStrategy        string
	HorizontalStrategy      string
	ExplicitVerticalLines   []float64
	ExplicitHorizontalLines []float64
	MinRows                 int
	MinCols                 int
	SnapTolerance           float64
	SnapXTolerance          float64
	SnapYTolerance          float64
	JoinTolerance           float64
	JoinXTolerance          float64
	JoinYTolerance          float64
	EdgeMinLength           float64
	EdgeMinLengthPrefilt    float64
	MinWordsVertical        int
	MinWordsHorizontal      int
	IntersectionTolerance   float64
	IntersectionXTol        float64
	IntersectionYTol        float64
	TextTolerance           float64
}

type tableBBox struct {
	x0     float64
	top    float64
	x1     float64
	bottom float64
}

type tablePoint struct {
	x float64
	y float64
}

type tableIntersections map[tablePoint]intersectionEdges

type intersectionEdges struct {
	v []pageEdge
	h []pageEdge
}

type tablePage struct {
	bbox  tableBBox
	words []pageWord
	edges []pageEdge
}

type tableModel struct {
	page  tablePage
	cells []tableBBox
}

type cellGroup struct {
	cells []*tableBBox
	bbox  tableBBox
}

func injectTables(page pageInfo, data pageExtract, opt options) ([]layoutToken, error) {
	settings := defaultTableSettings()
	if opt.tableMinRows != nil {
		settings.MinRows = *opt.tableMinRows
	}
	if opt.tableMinCols != nil {
		settings.MinCols = *opt.tableMinCols
	}

	settings, err := settings.normalized()
	if err != nil {
		return nil, err
	}

	finderPage := tablePage{
		bbox: tableBBox{
			x0:     page.MediaBox[0],
			top:    0,
			x1:     page.MediaBox[2],
			bottom: page.Height,
		},
		words: data.words,
		edges: data.edges,
	}

	tables, err := findTables(finderPage, settings)
	if err != nil {
		return nil, err
	}
	if len(tables) == 0 {
		return data.tokens, nil
	}

	bboxes := make([]tableBBox, 0, len(tables))
	tableTokens := make([]layoutToken, 0, len(tables))
	for _, table := range tables {
		bbox := table.bbox()
		rows := table.extract(settings.TextTolerance)
		if !isLikelyTabular(rows) {
			continue
		}
		tableTokens = append(tableTokens, layoutToken{
			text:   rowsToMarkup(rows),
			x0:     bbox.x0,
			x1:     bbox.x1,
			top:    bbox.top,
			bottom: bbox.bottom,
		})
		bboxes = append(bboxes, bbox)
	}

	if len(tableTokens) == 0 {
		return data.tokens, nil
	}

	filtered := make([]layoutToken, 0, len(data.tokens))
	for _, tok := range data.tokens {
		if strings.HasPrefix(tok.text, "<img id=") {
			filtered = append(filtered, tok)
			continue
		}
		if tokenInAnyBBox(tok, bboxes) {
			continue
		}
		filtered = append(filtered, tok)
	}

	filtered = append(filtered, tableTokens...)
	return filtered, nil
}

func defaultTableSettings() tableSettings {
	return tableSettings{
		VerticalStrategy:      "lines",
		HorizontalStrategy:    "lines",
		MinRows:               defaultMinRows,
		MinCols:               defaultMinCols,
		SnapTolerance:         defaultSnapTolerance,
		SnapXTolerance:        math.NaN(),
		SnapYTolerance:        math.NaN(),
		JoinTolerance:         defaultJoinTolerance,
		JoinXTolerance:        math.NaN(),
		JoinYTolerance:        math.NaN(),
		EdgeMinLength:         defaultEdgeMinLength,
		EdgeMinLengthPrefilt:  defaultEdgeMinPrefilt,
		MinWordsVertical:      defaultMinWordsV,
		MinWordsHorizontal:    defaultMinWordsH,
		IntersectionTolerance: defaultInterTolerance,
		IntersectionXTol:      math.NaN(),
		IntersectionYTol:      math.NaN(),
		TextTolerance:         defaultTextTolerance,
	}
}

func (s tableSettings) normalized() (tableSettings, error) {
	if s.VerticalStrategy == "" {
		s.VerticalStrategy = "lines"
	}
	if s.HorizontalStrategy == "" {
		s.HorizontalStrategy = "lines"
	}
	if s.SnapTolerance == 0 {
		s.SnapTolerance = defaultSnapTolerance
	}
	if s.JoinTolerance == 0 {
		s.JoinTolerance = defaultJoinTolerance
	}
	if s.EdgeMinLength == 0 {
		s.EdgeMinLength = defaultEdgeMinLength
	}
	if s.EdgeMinLengthPrefilt == 0 {
		s.EdgeMinLengthPrefilt = defaultEdgeMinPrefilt
	}
	if s.MinWordsVertical == 0 {
		s.MinWordsVertical = defaultMinWordsV
	}
	if s.MinWordsHorizontal == 0 {
		s.MinWordsHorizontal = defaultMinWordsH
	}
	if s.IntersectionTolerance == 0 {
		s.IntersectionTolerance = defaultInterTolerance
	}
	if s.TextTolerance == 0 {
		s.TextTolerance = defaultTextTolerance
	}

	if math.IsNaN(s.SnapXTolerance) {
		s.SnapXTolerance = s.SnapTolerance
	}
	if math.IsNaN(s.SnapYTolerance) {
		s.SnapYTolerance = s.SnapTolerance
	}
	if math.IsNaN(s.JoinXTolerance) {
		s.JoinXTolerance = s.JoinTolerance
	}
	if math.IsNaN(s.JoinYTolerance) {
		s.JoinYTolerance = s.JoinTolerance
	}
	if math.IsNaN(s.IntersectionXTol) {
		s.IntersectionXTol = s.IntersectionTolerance
	}
	if math.IsNaN(s.IntersectionYTol) {
		s.IntersectionYTol = s.IntersectionTolerance
	}

	if !tableStrategies[s.VerticalStrategy] {
		return s, fmt.Errorf("vertical strategy must be one of lines,lines_strict,text,explicit")
	}
	if !tableStrategies[s.HorizontalStrategy] {
		return s, fmt.Errorf("horizontal strategy must be one of lines,lines_strict,text,explicit")
	}

	nonNegative := []float64{
		s.SnapTolerance,
		s.SnapXTolerance,
		s.SnapYTolerance,
		s.JoinTolerance,
		s.JoinXTolerance,
		s.JoinYTolerance,
		s.EdgeMinLength,
		s.EdgeMinLengthPrefilt,
		s.IntersectionTolerance,
		s.IntersectionXTol,
		s.IntersectionYTol,
		s.TextTolerance,
	}
	for _, n := range nonNegative {
		if n < 0 {
			return s, errors.New("table settings cannot be negative")
		}
	}

	if s.VerticalStrategy == "explicit" && len(s.ExplicitVerticalLines) < 2 {
		return s, errors.New("explicit vertical lines require at least two values")
	}
	if s.HorizontalStrategy == "explicit" && len(s.ExplicitHorizontalLines) < 2 {
		return s, errors.New("explicit horizontal lines require at least two values")
	}
	if s.MinRows < 1 || s.MinCols < 1 {
		return s, errors.New("minimum row/column constraints must be >= 1")
	}

	return s, nil
}

func findTables(page tablePage, settings tableSettings) ([]tableModel, error) {
	edges, err := getTableEdges(page, settings)
	if err != nil {
		return nil, err
	}
	intersections := edgesToIntersections(edges, settings.IntersectionXTol, settings.IntersectionYTol)
	cells := intersectionsToCells(intersections)
	tables := cellsToTables(cells)
	tables = filterTablesByStructure(tables, settings.MinRows, settings.MinCols)

	out := make([]tableModel, 0, len(tables))
	for _, cellsGroup := range tables {
		out = append(out, tableModel{page: page, cells: cellsGroup})
	}
	return out, nil
}

func getTableEdges(page tablePage, settings tableSettings) ([]pageEdge, error) {
	vExplicit := make([]pageEdge, 0)
	for _, x := range settings.ExplicitVerticalLines {
		vExplicit = append(vExplicit, pageEdge{
			objectType:  "line",
			orientation: "v",
			x0:          x,
			x1:          x,
			top:         page.bbox.top,
			bottom:      page.bbox.bottom,
			height:      page.bbox.bottom - page.bbox.top,
		})
	}

	hExplicit := make([]pageEdge, 0)
	for _, y := range settings.ExplicitHorizontalLines {
		hExplicit = append(hExplicit, pageEdge{
			objectType:  "line",
			orientation: "h",
			x0:          page.bbox.x0,
			x1:          page.bbox.x1,
			top:         y,
			bottom:      y,
			width:       page.bbox.x1 - page.bbox.x0,
		})
	}

	var vBase []pageEdge
	switch settings.VerticalStrategy {
	case "lines":
		vBase = filterEdges(page.edges, "v", "", settings.EdgeMinLengthPrefilt)
	case "lines_strict":
		vBase = filterEdges(page.edges, "v", "line", settings.EdgeMinLengthPrefilt)
	case "text":
		vBase = wordsToEdgesV(page.words, settings.MinWordsVertical)
	case "explicit":
		vBase = nil
	}

	var hBase []pageEdge
	switch settings.HorizontalStrategy {
	case "lines":
		hBase = filterEdges(page.edges, "h", "", settings.EdgeMinLengthPrefilt)
	case "lines_strict":
		hBase = filterEdges(page.edges, "h", "line", settings.EdgeMinLengthPrefilt)
	case "text":
		hBase = wordsToEdgesH(page.words, settings.MinWordsHorizontal)
	case "explicit":
		hBase = nil
	}

	edges := append(append(append([]pageEdge{}, vBase...), vExplicit...), append(hBase, hExplicit...)...)
	edges = mergeEdges(edges, settings.SnapXTolerance, settings.SnapYTolerance, settings.JoinXTolerance, settings.JoinYTolerance)
	edges = filterEdges(edges, "", "", settings.EdgeMinLength)

	vEdges := filterEdges(edges, "v", "", 0)
	hEdges := filterEdges(edges, "h", "", 0)

	if settings.HorizontalStrategy == "text" && settings.VerticalStrategy != "text" {
		hEdges = extendEdgesToNeighbors(hEdges, vEdges, "h", settings.IntersectionXTol)
	}
	if settings.VerticalStrategy == "text" && settings.HorizontalStrategy != "text" {
		vEdges = extendEdgesToNeighbors(vEdges, hEdges, "v", settings.IntersectionYTol)
	}

	out := make([]pageEdge, 0, len(vEdges)+len(hEdges))
	out = append(out, vEdges...)
	out = append(out, hEdges...)
	return out, nil
}

func extendEdgesToNeighbors(edgesToExtend []pageEdge, other []pageEdge, orientation string, intersectionTolerance float64) []pageEdge {
	out := append([]pageEdge(nil), edgesToExtend...)
	if len(out) == 0 || len(other) < 2 {
		return out
	}

	for i := range out {
		e := out[i]

		var loc float64
		var first float64
		var second float64
		switch orientation {
		case "h":
			loc = e.top
			first = e.x0
			second = e.x1
		case "v":
			loc = e.x0
			first = e.top
			second = e.bottom
		default:
			continue
		}

		coords := make([]float64, 0)
		for _, edge := range other {
			var start float64
			var end float64
			var coord float64
			if orientation == "h" {
				start = edge.top
				end = edge.bottom
				coord = edge.x0
			} else {
				start = edge.x0
				end = edge.x1
				coord = edge.top
			}
			if start > end {
				start, end = end, start
			}
			if loc >= start-intersectionTolerance && loc <= end+intersectionTolerance {
				coords = append(coords, coord)
			}
		}
		if len(coords) <= 1 {
			continue
		}
		sort.Float64s(coords)

		for j, coord := range coords {
			if first-coord < -intersectionTolerance {
				if j > 0 {
					first = coords[j-1]
				}
				break
			}
		}

		for j := len(coords) - 1; j >= 0; j-- {
			coord := coords[j]
			if second-coord > -intersectionTolerance {
				if j < len(coords)-1 {
					second = coords[j+1]
				}
				break
			}
		}

		if orientation == "h" {
			e = resizeEdge(e, "x0", first)
			e = resizeEdge(e, "x1", second)
		} else {
			e = resizeEdge(e, "top", first)
			e = resizeEdge(e, "bottom", second)
		}

		out[i] = e
	}

	return out
}

func filterTablesByStructure(tables [][]tableBBox, minRows int, minCols int) [][]tableBBox {
	if len(tables) == 0 {
		return nil
	}

	out := make([][]tableBBox, 0, len(tables))
	for _, table := range tables {
		if len(table) == 0 {
			continue
		}

		rows := make([]float64, 0, len(table))
		cols := make([]float64, 0, len(table))
		for _, cell := range table {
			rows = append(rows, cell.top)
			cols = append(cols, cell.x0)
		}

		if countDistinctCoords(rows, pointEqualityTolerance) < minRows {
			continue
		}
		if countDistinctCoords(cols, pointEqualityTolerance) < minCols {
			continue
		}

		out = append(out, table)
	}

	return out
}

func countDistinctCoords(values []float64, tolerance float64) int {
	if len(values) == 0 {
		return 0
	}

	sorted := append([]float64(nil), values...)
	sort.Float64s(sorted)

	count := 1
	last := sorted[0]
	for _, v := range sorted[1:] {
		if !almostEqual(v, last, tolerance) {
			count++
			last = v
		}
	}

	return count
}

func snapEdges(edges []pageEdge, xTolerance float64, yTolerance float64) []pageEdge {
	vEdges := make([]pageEdge, 0)
	hEdges := make([]pageEdge, 0)
	for _, e := range edges {
		switch e.orientation {
		case "v":
			vEdges = append(vEdges, e)
		case "h":
			hEdges = append(hEdges, e)
		}
	}
	vSnapped := snapEdgesBy(vEdges, "x0", xTolerance)
	hSnapped := snapEdgesBy(hEdges, "top", yTolerance)
	return append(vSnapped, hSnapped...)
}

func joinEdgeGroup(edges []pageEdge, orientation string, tolerance float64) []pageEdge {
	if len(edges) == 0 {
		return nil
	}

	minProp := "x0"
	maxProp := "x1"
	if orientation == "v" {
		minProp = "top"
		maxProp = "bottom"
	}

	sortedEdges := append([]pageEdge(nil), edges...)
	sort.Slice(sortedEdges, func(i, j int) bool {
		return edgeProp(sortedEdges[i], minProp) < edgeProp(sortedEdges[j], minProp)
	})

	joined := []pageEdge{sortedEdges[0]}
	for _, e := range sortedEdges[1:] {
		last := joined[len(joined)-1]
		if edgeProp(e, minProp) <= edgeProp(last, maxProp)+tolerance {
			if edgeProp(e, maxProp) > edgeProp(last, maxProp) {
				joined[len(joined)-1] = resizeEdge(last, maxProp, edgeProp(e, maxProp))
			}
		} else {
			joined = append(joined, e)
		}
	}

	return joined
}

func mergeEdges(edges []pageEdge, snapXTolerance, snapYTolerance, joinXTolerance, joinYTolerance float64) []pageEdge {
	if snapXTolerance > 0 || snapYTolerance > 0 {
		edges = snapEdges(edges, snapXTolerance, snapYTolerance)
	}

	type edgeGroupKey struct {
		orientation string
		coord       float64
	}

	sortedEdges := append([]pageEdge(nil), edges...)
	sort.Slice(sortedEdges, func(i, j int) bool {
		if sortedEdges[i].orientation != sortedEdges[j].orientation {
			return sortedEdges[i].orientation < sortedEdges[j].orientation
		}
		ci := sortedEdges[i].x0
		cj := sortedEdges[j].x0
		if sortedEdges[i].orientation == "h" {
			ci = sortedEdges[i].top
			cj = sortedEdges[j].top
		}
		return ci < cj
	})

	groups := make([][]pageEdge, 0)
	groupKeys := make([]edgeGroupKey, 0)
	for _, e := range sortedEdges {
		coord := e.x0
		if e.orientation == "h" {
			coord = e.top
		}
		if len(groups) == 0 {
			groups = append(groups, []pageEdge{e})
			groupKeys = append(groupKeys, edgeGroupKey{orientation: e.orientation, coord: coord})
			continue
		}
		k := groupKeys[len(groupKeys)-1]
		if k.orientation == e.orientation && almostEqual(k.coord, coord, pointEqualityTolerance) {
			groups[len(groups)-1] = append(groups[len(groups)-1], e)
		} else {
			groups = append(groups, []pageEdge{e})
			groupKeys = append(groupKeys, edgeGroupKey{orientation: e.orientation, coord: coord})
		}
	}

	out := make([]pageEdge, 0)
	for i, grp := range groups {
		k := groupKeys[i]
		joinTol := joinYTolerance
		if k.orientation == "h" {
			joinTol = joinXTolerance
		}
		out = append(out, joinEdgeGroup(grp, k.orientation, joinTol)...)
	}

	return out
}

func wordsToEdgesH(words []pageWord, wordThreshold int) []pageEdge {
	clusters := clusterWords(words, func(w pageWord) float64 { return w.top }, 1)
	largeClusters := make([][]pageWord, 0)
	for _, c := range clusters {
		if len(c) >= wordThreshold {
			largeClusters = append(largeClusters, c)
		}
	}
	if len(largeClusters) == 0 {
		return nil
	}

	rects := make([]tableBBox, 0, len(largeClusters))
	for _, c := range largeClusters {
		rects = append(rects, wordsToBBox(c))
	}

	minX0 := rects[0].x0
	maxX1 := rects[0].x1
	for _, r := range rects[1:] {
		if r.x0 < minX0 {
			minX0 = r.x0
		}
		if r.x1 > maxX1 {
			maxX1 = r.x1
		}
	}

	edges := make([]pageEdge, 0, len(rects)*2)
	for _, r := range rects {
		edges = append(edges, pageEdge{objectType: "line", orientation: "h", x0: minX0, x1: maxX1, top: r.top, bottom: r.top, width: maxX1 - minX0})
		edges = append(edges, pageEdge{objectType: "line", orientation: "h", x0: minX0, x1: maxX1, top: r.bottom, bottom: r.bottom, width: maxX1 - minX0})
	}
	return edges
}

func wordsToEdgesV(words []pageWord, wordThreshold int) []pageEdge {
	byX0 := clusterWords(words, func(w pageWord) float64 { return w.x0 }, 1)
	byX1 := clusterWords(words, func(w pageWord) float64 { return w.x1 }, 1)
	byCenter := clusterWords(words, func(w pageWord) float64 { return (w.x0 + w.x1) / 2 }, 1)

	clusters := append(append(byX0, byX1...), byCenter...)
	sort.Slice(clusters, func(i, j int) bool { return len(clusters[i]) > len(clusters[j]) })

	large := make([][]pageWord, 0)
	for _, c := range clusters {
		if len(c) >= wordThreshold {
			large = append(large, c)
		}
	}

	bboxes := make([]tableBBox, 0, len(large))
	for _, c := range large {
		bboxes = append(bboxes, wordsToBBox(c))
	}

	condensed := make([]tableBBox, 0)
	for _, b := range bboxes {
		overlap := false
		for _, c := range condensed {
			if _, ok := bboxOverlap(b, c); ok {
				overlap = true
				break
			}
		}
		if !overlap {
			condensed = append(condensed, b)
		}
	}
	if len(condensed) == 0 {
		return nil
	}

	sort.Slice(condensed, func(i, j int) bool { return condensed[i].x0 < condensed[j].x0 })

	maxX1 := condensed[0].x1
	minTop := condensed[0].top
	maxBottom := condensed[0].bottom
	for _, c := range condensed[1:] {
		if c.x1 > maxX1 {
			maxX1 = c.x1
		}
		if c.top < minTop {
			minTop = c.top
		}
		if c.bottom > maxBottom {
			maxBottom = c.bottom
		}
	}

	edges := make([]pageEdge, 0, len(condensed)+1)
	for _, b := range condensed {
		edges = append(edges, pageEdge{objectType: "line", orientation: "v", x0: b.x0, x1: b.x0, top: minTop, bottom: maxBottom, height: maxBottom - minTop})
	}
	edges = append(edges, pageEdge{objectType: "line", orientation: "v", x0: maxX1, x1: maxX1, top: minTop, bottom: maxBottom, height: maxBottom - minTop})
	return edges
}

func edgesToIntersections(edges []pageEdge, xTolerance float64, yTolerance float64) tableIntersections {
	intersections := tableIntersections{}
	vEdges := filterEdges(edges, "v", "", 0)
	hEdges := filterEdges(edges, "h", "", 0)

	sort.Slice(vEdges, func(i, j int) bool {
		if vEdges[i].x0 == vEdges[j].x0 {
			return vEdges[i].top < vEdges[j].top
		}
		return vEdges[i].x0 < vEdges[j].x0
	})
	sort.Slice(hEdges, func(i, j int) bool {
		if hEdges[i].top == hEdges[j].top {
			return hEdges[i].x0 < hEdges[j].x0
		}
		return hEdges[i].top < hEdges[j].top
	})

	for _, v := range vEdges {
		for _, h := range hEdges {
			if v.top <= h.top+yTolerance && v.bottom >= h.top-yTolerance && v.x0 >= h.x0-xTolerance && v.x0 <= h.x1+xTolerance {
				vertex := tablePoint{x: v.x0, y: h.top}
				entry := intersections[vertex]
				entry.v = append(entry.v, v)
				entry.h = append(entry.h, h)
				intersections[vertex] = entry
			}
		}
	}

	return intersections
}

func intersectionsToCells(intersections tableIntersections) []tableBBox {
	points := make([]tablePoint, 0, len(intersections))
	for p := range intersections {
		points = append(points, p)
	}
	sort.Slice(points, func(i, j int) bool {
		if points[i].x == points[j].x {
			return points[i].y < points[j].y
		}
		return points[i].x < points[j].x
	})

	edgeConnects := func(p1, p2 tablePoint) bool {
		if almostEqual(p1.x, p2.x, pointEqualityTolerance) {
			set1 := edgeSet(intersections[p1].v)
			set2 := edgeSet(intersections[p2].v)
			for k := range set1 {
				if set2[k] {
					return true
				}
			}
		}
		if almostEqual(p1.y, p2.y, pointEqualityTolerance) {
			set1 := edgeSet(intersections[p1].h)
			set2 := edgeSet(intersections[p2].h)
			for k := range set1 {
				if set2[k] {
					return true
				}
			}
		}
		return false
	}

	findSmallestCell := func(i int) (tableBBox, bool) {
		if i == len(points)-1 {
			return tableBBox{}, false
		}
		pt := points[i]
		rest := points[i+1:]
		below := make([]tablePoint, 0)
		right := make([]tablePoint, 0)
		for _, p := range rest {
			if almostEqual(p.x, pt.x, pointEqualityTolerance) {
				below = append(below, p)
			}
			if almostEqual(p.y, pt.y, pointEqualityTolerance) {
				right = append(right, p)
			}
		}

		for _, belowPt := range below {
			if !edgeConnects(pt, belowPt) {
				continue
			}
			for _, rightPt := range right {
				if !edgeConnects(pt, rightPt) {
					continue
				}
				bottomRight := tablePoint{x: rightPt.x, y: belowPt.y}
				if _, ok := intersections[bottomRight]; ok && edgeConnects(bottomRight, rightPt) && edgeConnects(bottomRight, belowPt) {
					return tableBBox{x0: pt.x, top: pt.y, x1: bottomRight.x, bottom: bottomRight.y}, true
				}
			}
		}

		return tableBBox{}, false
	}

	cells := make([]tableBBox, 0)
	for i := range points {
		if cell, ok := findSmallestCell(i); ok {
			cells = append(cells, cell)
		}
	}

	return cells
}

func cellsToTables(cells []tableBBox) [][]tableBBox {
	bboxCorners := func(b tableBBox) [4]tablePoint {
		return [4]tablePoint{{x: b.x0, y: b.top}, {x: b.x0, y: b.bottom}, {x: b.x1, y: b.top}, {x: b.x1, y: b.bottom}}
	}

	remaining := append([]tableBBox(nil), cells...)
	currentCorners := map[string]bool{}
	currentCells := make([]tableBBox, 0)
	tables := make([][]tableBBox, 0)

	for len(remaining) > 0 {
		initialCount := len(currentCells)
		nextRemaining := make([]tableBBox, 0, len(remaining))

		for _, cell := range remaining {
			corners := bboxCorners(cell)
			if len(currentCells) == 0 {
				for _, c := range corners {
					currentCorners[pointKey(c)] = true
				}
				currentCells = append(currentCells, cell)
				continue
			}

			cornerCount := 0
			for _, c := range corners {
				if currentCorners[pointKey(c)] {
					cornerCount++
				}
			}
			if cornerCount > 0 {
				for _, c := range corners {
					currentCorners[pointKey(c)] = true
				}
				currentCells = append(currentCells, cell)
			} else {
				nextRemaining = append(nextRemaining, cell)
			}
		}

		if len(currentCells) == initialCount {
			tables = append(tables, append([]tableBBox(nil), currentCells...))
			currentCells = currentCells[:0]
			currentCorners = map[string]bool{}
		}
		remaining = nextRemaining
	}

	if len(currentCells) > 0 {
		tables = append(tables, append([]tableBBox(nil), currentCells...))
	}

	sort.Slice(tables, func(i, j int) bool {
		miTop, miX0 := minTableCorner(tables[i])
		mjTop, mjX0 := minTableCorner(tables[j])
		if miTop == mjTop {
			return miX0 < mjX0
		}
		return miTop < mjTop
	})

	filtered := make([][]tableBBox, 0)
	for _, t := range tables {
		if len(t) > 1 {
			filtered = append(filtered, t)
		}
	}
	return filtered
}

func (t tableModel) bbox() tableBBox {
	if len(t.cells) == 0 {
		return tableBBox{}
	}
	b := t.cells[0]
	for _, c := range t.cells[1:] {
		if c.x0 < b.x0 {
			b.x0 = c.x0
		}
		if c.top < b.top {
			b.top = c.top
		}
		if c.x1 > b.x1 {
			b.x1 = c.x1
		}
		if c.bottom > b.bottom {
			b.bottom = c.bottom
		}
	}
	return b
}

func (t tableModel) rows() []cellGroup {
	return t.getRowsOrCols(true)
}

func (t tableModel) getRowsOrCols(rows bool) []cellGroup {
	axis := 0
	antiaxis := 1
	if !rows {
		axis = 1
		antiaxis = 0
	}

	sortedCells := append([]tableBBox(nil), t.cells...)
	sort.Slice(sortedCells, func(i, j int) bool {
		piA := bboxCoord(sortedCells[i], antiaxis)
		pjA := bboxCoord(sortedCells[j], antiaxis)
		if piA == pjA {
			return bboxCoord(sortedCells[i], axis) < bboxCoord(sortedCells[j], axis)
		}
		return piA < pjA
	})

	axisValuesMap := map[float64]bool{}
	for _, c := range t.cells {
		axisValuesMap[bboxCoord(c, axis)] = true
	}
	axisValues := make([]float64, 0, len(axisValuesMap))
	for v := range axisValuesMap {
		axisValues = append(axisValues, v)
	}
	sort.Float64s(axisValues)

	groupsMap := map[float64][]tableBBox{}
	groupOrder := make([]float64, 0)
	for _, c := range sortedCells {
		k := bboxCoord(c, antiaxis)
		if _, ok := groupsMap[k]; !ok {
			groupOrder = append(groupOrder, k)
		}
		groupsMap[k] = append(groupsMap[k], c)
	}

	out := make([]cellGroup, 0, len(groupOrder))
	for _, groupKey := range groupOrder {
		groupCells := groupsMap[groupKey]
		xdict := map[float64]tableBBox{}
		for _, c := range groupCells {
			xdict[bboxCoord(c, axis)] = c
		}
		ordered := make([]*tableBBox, 0, len(axisValues))
		for _, x := range axisValues {
			if c, ok := xdict[x]; ok {
				cc := c
				ordered = append(ordered, &cc)
			} else {
				ordered = append(ordered, nil)
			}
		}
		out = append(out, makeCellGroup(ordered))
	}

	return out
}

func (t tableModel) extract(textTolerance float64) [][]*string {
	rows := t.rows()
	out := make([][]*string, 0, len(rows))

	charInBBox := func(w pageWord, bbox tableBBox) bool {
		vMid := (w.top + w.bottom) / 2
		hMid := (w.x0 + w.x1) / 2
		return hMid >= bbox.x0 && hMid < bbox.x1 && vMid >= bbox.top && vMid < bbox.bottom
	}

	for _, row := range rows {
		rowWords := make([]pageWord, 0)
		for _, w := range t.page.words {
			if charInBBox(w, row.bbox) {
				rowWords = append(rowWords, w)
			}
		}

		rowArr := make([]*string, 0, len(row.cells))
		for _, cell := range row.cells {
			if cell == nil {
				rowArr = append(rowArr, nil)
				continue
			}

			cellWords := make([]pageWord, 0)
			for _, w := range rowWords {
				if charInBBox(w, *cell) {
					cellWords = append(cellWords, w)
				}
			}

			text := extractWordsText(cellWords, textTolerance)
			v := text
			rowArr = append(rowArr, &v)
		}

		out = append(out, rowArr)
	}

	return out
}

func makeCellGroup(cells []*tableBBox) cellGroup {
	valid := make([]*tableBBox, 0)
	for _, c := range cells {
		if c != nil {
			valid = append(valid, c)
		}
	}
	if len(valid) == 0 {
		return cellGroup{cells: cells}
	}
	b := *valid[0]
	for _, c := range valid[1:] {
		if c.x0 < b.x0 {
			b.x0 = c.x0
		}
		if c.top < b.top {
			b.top = c.top
		}
		if c.x1 > b.x1 {
			b.x1 = c.x1
		}
		if c.bottom > b.bottom {
			b.bottom = c.bottom
		}
	}
	return cellGroup{cells: cells, bbox: b}
}

func extractWordsText(words []pageWord, tolerance float64) string {
	if len(words) == 0 {
		return ""
	}
	lines := clusterWords(words, func(w pageWord) float64 { return w.bottom }, tolerance)
	lineText := make([]string, 0, len(lines))
	for _, line := range lines {
		sort.Slice(line, func(i, j int) bool { return line[i].x0 < line[j].x0 })

		avgCharW := 0.0
		charCount := 0
		for _, w := range line {
			r := len([]rune(w.text))
			if r > 0 {
				avgCharW += (w.x1 - w.x0) / float64(r)
				charCount++
			}
		}
		if charCount > 0 {
			avgCharW /= float64(charCount)
		} else {
			avgCharW = 2
		}
		spaceGap := math.Max(1.5, avgCharW*0.8)

		var b strings.Builder
		lastX1 := math.NaN()
		for _, w := range line {
			text := strings.TrimSpace(w.text)
			if text == "" {
				continue
			}
			if !math.IsNaN(lastX1) && w.x0-lastX1 > spaceGap {
				b.WriteByte(' ')
			}
			b.WriteString(text)
			if math.IsNaN(lastX1) || w.x1 > lastX1 {
				lastX1 = w.x1
			}
		}

		text := strings.TrimSpace(b.String())
		if text != "" {
			lineText = append(lineText, text)
		}
	}
	return strings.TrimSpace(strings.Join(lineText, "\n"))
}

func clusterWords(words []pageWord, keyFn func(pageWord) float64, tolerance float64) [][]pageWord {
	if len(words) == 0 {
		return nil
	}
	sortedWords := append([]pageWord(nil), words...)
	sort.Slice(sortedWords, func(i, j int) bool { return keyFn(sortedWords[i]) < keyFn(sortedWords[j]) })

	out := make([][]pageWord, 0)
	cur := []pageWord{sortedWords[0]}
	last := keyFn(sortedWords[0])
	for _, w := range sortedWords[1:] {
		k := keyFn(w)
		if tolerance == 0 {
			if almostEqual(k, last, pointEqualityTolerance) {
				cur = append(cur, w)
			} else {
				out = append(out, cur)
				cur = []pageWord{w}
			}
		} else {
			if k <= last+tolerance {
				cur = append(cur, w)
			} else {
				out = append(out, cur)
				cur = []pageWord{w}
			}
		}
		last = k
	}
	out = append(out, cur)
	return out
}

func wordsToBBox(words []pageWord) tableBBox {
	b := tableBBox{x0: words[0].x0, top: words[0].top, x1: words[0].x1, bottom: words[0].bottom}
	for _, w := range words[1:] {
		if w.x0 < b.x0 {
			b.x0 = w.x0
		}
		if w.top < b.top {
			b.top = w.top
		}
		if w.x1 > b.x1 {
			b.x1 = w.x1
		}
		if w.bottom > b.bottom {
			b.bottom = w.bottom
		}
	}
	return b
}

func bboxOverlap(a, b tableBBox) (tableBBox, bool) {
	oLeft := math.Max(a.x0, b.x0)
	oRight := math.Min(a.x1, b.x1)
	oTop := math.Max(a.top, b.top)
	oBottom := math.Min(a.bottom, b.bottom)
	w := oRight - oLeft
	h := oBottom - oTop
	if h >= 0 && w >= 0 && h+w > 0 {
		return tableBBox{x0: oLeft, top: oTop, x1: oRight, bottom: oBottom}, true
	}
	return tableBBox{}, false
}

func filterEdges(edges []pageEdge, orientation string, edgeType string, minLength float64) []pageEdge {
	out := make([]pageEdge, 0)
	for _, e := range edges {
		if orientation != "" && e.orientation != orientation {
			continue
		}
		if edgeType != "" && e.objectType != edgeType {
			continue
		}
		dim := e.width
		if e.orientation == "v" {
			dim = e.height
		}
		if dim >= minLength {
			out = append(out, e)
		}
	}
	return out
}

func snapEdgesBy(edges []pageEdge, attr string, tolerance float64) []pageEdge {
	if len(edges) == 0 || tolerance <= 0 {
		return append([]pageEdge(nil), edges...)
	}

	sortedEdges := append([]pageEdge(nil), edges...)
	sort.Slice(sortedEdges, func(i, j int) bool {
		return edgeProp(sortedEdges[i], attr) < edgeProp(sortedEdges[j], attr)
	})

	clusters := make([][]pageEdge, 0)
	cur := []pageEdge{sortedEdges[0]}
	last := edgeProp(sortedEdges[0], attr)
	for _, e := range sortedEdges[1:] {
		v := edgeProp(e, attr)
		if v <= last+tolerance {
			cur = append(cur, e)
		} else {
			clusters = append(clusters, cur)
			cur = []pageEdge{e}
		}
		last = v
	}
	clusters = append(clusters, cur)

	out := make([]pageEdge, 0, len(edges))
	for _, cluster := range clusters {
		sum := 0.0
		for _, e := range cluster {
			sum += edgeProp(e, attr)
		}
		avg := sum / float64(len(cluster))
		for _, e := range cluster {
			delta := avg - edgeProp(e, attr)
			if e.orientation == "v" {
				e.x0 += delta
				e.x1 += delta
			} else {
				e.top += delta
				e.bottom += delta
			}
			out = append(out, e)
		}
	}
	return out
}

func resizeEdge(e pageEdge, key string, value float64) pageEdge {
	switch key {
	case "x0":
		e.x0 = value
		e.width = e.x1 - e.x0
	case "x1":
		e.x1 = value
		e.width = e.x1 - e.x0
	case "top":
		e.top = value
		e.height = e.bottom - e.top
	case "bottom":
		e.bottom = value
		e.height = e.bottom - e.top
	}
	return e
}

func edgeProp(e pageEdge, attr string) float64 {
	switch attr {
	case "x0":
		return e.x0
	case "x1":
		return e.x1
	case "top":
		return e.top
	case "bottom":
		return e.bottom
	default:
		return 0
	}
}

func edgeSet(edges []pageEdge) map[string]bool {
	out := map[string]bool{}
	for _, e := range edges {
		out[bboxKey(tableBBox{x0: e.x0, top: e.top, x1: e.x1, bottom: e.bottom})] = true
	}
	return out
}

func bboxCoord(b tableBBox, axis int) float64 {
	if axis == 0 {
		return b.x0
	}
	return b.top
}

func minTableCorner(cells []tableBBox) (float64, float64) {
	minTop := cells[0].top
	minX0 := cells[0].x0
	for _, c := range cells[1:] {
		if c.top < minTop {
			minTop = c.top
		}
		if c.x0 < minX0 {
			minX0 = c.x0
		}
	}
	return minTop, minX0
}

func bboxKey(b tableBBox) string {
	return fmt.Sprintf("%.6f|%.6f|%.6f|%.6f", b.x0, b.top, b.x1, b.bottom)
}

func pointKey(p tablePoint) string {
	return fmt.Sprintf("%.6f|%.6f", p.x, p.y)
}

func almostEqual(a, b, eps float64) bool {
	return math.Abs(a-b) <= eps
}

func tokenInAnyBBox(tok layoutToken, boxes []tableBBox) bool {
	cx := (tok.x0 + tok.x1) / 2
	cy := (tok.top + tok.bottom) / 2
	for _, b := range boxes {
		if cx >= b.x0 && cx < b.x1 && cy >= b.top && cy < b.bottom {
			return true
		}
	}
	return false
}

func rowsToMarkup(rows [][]*string) string {
	var b strings.Builder
	b.WriteString("<table>")
	for _, row := range rows {
		b.WriteString("<tr>")
		for _, cell := range row {
			b.WriteString("<td>")
			if cell != nil {
				b.WriteString(escapeTableText(*cell))
			}
			b.WriteString("</td>")
		}
		b.WriteString("</tr>")
	}
	b.WriteString("</table>")
	return b.String()
}

func escapeTableText(s string) string {
	replaced := strings.ReplaceAll(s, "&", "&amp;")
	replaced = strings.ReplaceAll(replaced, "<", "&lt;")
	replaced = strings.ReplaceAll(replaced, ">", "&gt;")
	return replaced
}

func isLikelyTabular(rows [][]*string) bool {
	if len(rows) < 2 {
		return false
	}

	cols := 0
	for _, row := range rows {
		if len(row) > cols {
			cols = len(row)
		}
	}
	if cols < 2 {
		return false
	}

	totalCells := len(rows) * cols
	nonEmpty := 0
	totalChars := 0
	maxChars := 0

	for _, row := range rows {
		for c := 0; c < cols; c++ {
			if c >= len(row) || row[c] == nil {
				continue
			}
			text := strings.TrimSpace(*row[c])
			if text == "" {
				continue
			}
			nonEmpty++
			n := len([]rune(text))
			totalChars += n
			if n > maxChars {
				maxChars = n
			}
		}
	}

	if nonEmpty < 2 {
		return false
	}
	if totalCells > 0 && float64(nonEmpty)/float64(totalCells) < 0.2 {
		return false
	}
	if totalChars > 0 && nonEmpty <= 2 && float64(maxChars) >= 0.85*float64(totalChars) {
		return false
	}

	return true
}
