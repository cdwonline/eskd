package eskd

import (
	"bufio"
	"fmt"
	"io"
	"math"
	"strconv"
	"strings"
)

// Point2D represents a 2D point in millimeters.
type Point2D struct {
	X float64 `json:"x"`
	Y float64 `json:"y"`
}

// PolyVertex represents a 2D polyline vertex with optional DXF bulge value.
type PolyVertex struct {
	X     float64 `json:"x"`
	Y     float64 `json:"y"`
	Bulge float64 `json:"bulge,omitempty"`
}

// EntityKind identifies supported cut contour primitives.
type EntityKind string

const (
	KindLine     EntityKind = "LINE"
	KindCircle   EntityKind = "CIRCLE"
	KindArc      EntityKind = "ARC"
	KindPolyline EntityKind = "LWPOLYLINE"
)

// CutEntity represents a kept geometric entity on the laser/CNC cut path.
type CutEntity struct {
	Kind       EntityKind   `json:"kind"`
	Layer      string       `json:"layer,omitempty"`
	X1         float64      `json:"x1,omitempty"`
	Y1         float64      `json:"y1,omitempty"`
	X2         float64      `json:"x2,omitempty"`
	Y2         float64      `json:"y2,omitempty"`
	CX         float64      `json:"cx,omitempty"`
	CY         float64      `json:"cy,omitempty"`
	Radius     float64      `json:"radius,omitempty"`
	StartAngle float64      `json:"start_angle,omitempty"`
	EndAngle   float64      `json:"end_angle,omitempty"`
	Closed     bool         `json:"closed,omitempty"`
	Vertices   []PolyVertex `json:"vertices,omitempty"`
}

// CleanOptions controls contour extraction and DXF export behavior.
type CleanOptions struct {
	ShiftToOrigin bool
	KeepFrame     bool
	ToleranceMM   float64
}

// CleanResult summarizes extracted laser cutting geometry and removed noise.
type CleanResult struct {
	Entities           []CutEntity    `json:"entities"`
	SheetFormat        string         `json:"sheet_format,omitempty"`
	SheetLandscape     bool           `json:"sheet_landscape,omitempty"`
	MinX               float64        `json:"min_x"`
	MinY               float64        `json:"min_y"`
	MaxX               float64        `json:"max_x"`
	MaxY               float64        `json:"max_y"`
	WidthMM            float64        `json:"width_mm"`
	HeightMM           float64        `json:"height_mm"`
	CutLengthMM        float64        `json:"cut_length_mm"`
	EntityCount        int            `json:"entity_count"`
	Pierces            int            `json:"pierces"`
	SkippedAnnotations map[string]int `json:"skipped_annotations,omitempty"`
	SkippedByLayer     int            `json:"skipped_by_layer"`
	SkippedByLinetype  int            `json:"skipped_by_linetype"`
	SkippedFrame       int            `json:"skipped_frame"`
	ShiftToOrigin      bool           `json:"shift_to_origin"`
}

type dxfPair struct {
	code int
	val  string
}

type rect2D struct {
	x0, y0, x1, y1 float64
}

func (r rect2D) width() float64  { return r.x1 - r.x0 }
func (r rect2D) height() float64 { return r.y1 - r.y0 }

func (r rect2D) containsBox(b rect2D, tol float64) bool {
	return b.x0 >= r.x0-tol && b.x1 <= r.x1+tol && b.y0 >= r.y0-tol && b.y1 <= r.y1+tol
}

func (r rect2D) onBorder(x1, y1, x2, y2, tol float64) bool {
	// Horizontal segment on top or bottom edge.
	if math.Abs(y1-y2) <= tol {
		if math.Abs(y1-r.y0) <= tol || math.Abs(y1-r.y1) <= tol {
			lo, hi := math.Min(x1, x2), math.Max(x1, x2)
			return lo >= r.x0-tol && hi <= r.x1+tol
		}
	}
	// Vertical segment on left or right edge.
	if math.Abs(x1-x2) <= tol {
		if math.Abs(x1-r.x0) <= tol || math.Abs(x1-r.x1) <= tol {
			lo, hi := math.Min(y1, y2), math.Max(y1, y2)
			return lo >= r.y0-tol && hi <= r.y1+tol
		}
	}
	return false
}

func (r rect2D) matches(o rect2D, tol float64) bool {
	return math.Abs(r.x0-o.x0) <= tol &&
		math.Abs(r.y0-o.y0) <= tol &&
		math.Abs(r.x1-o.x1) <= tol &&
		math.Abs(r.y1-o.y1) <= tol
}

type rawEntity struct {
	cut      CutEntity
	linetype string
	box      rect2D
	isRect   bool
}

var annotationTypes = map[string]bool{
	"TEXT":      true,
	"MTEXT":     true,
	"DIMENSION": true,
	"LEADER":    true,
	"MLEADER":   true,
	"HATCH":     true,
	"ATTDEF":    true,
	"ATTRIB":    true,
	"INSERT":    true,
	"VIEWPORT":  true,
	"POINT":     true,
	"SOLID":     true,
	"IMAGE":     true,
}

var nonCutLayerPrefixes = []string{
	"DEFPOINTS",
	"DIM",
	"AXIS",
	"AXES",
	"CENTER",
	"CENTRE",
	"TEXT",
	"ANNOT",
	"STAMP",
	"TITLE",
	"FRAME",
	"BORDER",
	"SHEET",
	"HATCH",
	"FORMAT",
	"ОСЬ",
	"ОСИ",
	"РАЗМЕР",
	"ТЕКСТ",
	"ШТАМП",
	"РАМК",
	"ШТРИХ",
	"ОСНОВН",
}

var nonCutLinetypeTokens = []string{
	"CENTER",
	"DASH",
	"HIDDEN",
	"PHANTOM",
	"DOT",
	"BORDER",
	"DIVIDE",
	"ОСЕВ",
	"ШТРИХ",
	"ПУНКТИР",
}

func isNonCutLayer(layer string) bool {
	up := strings.ToUpper(strings.TrimSpace(layer))
	if up == "" || up == "0" {
		return false
	}
	for _, p := range nonCutLayerPrefixes {
		if strings.HasPrefix(up, p) {
			return true
		}
	}
	return false
}

func isNonCutLinetype(lt string) bool {
	up := strings.ToUpper(strings.TrimSpace(lt))
	if up == "" || up == "CONTINUOUS" || up == "BYLAYER" || up == "BYBLOCK" {
		return false
	}
	for _, tok := range nonCutLinetypeTokens {
		if strings.Contains(up, tok) {
			return true
		}
	}
	return false
}

func readDXFPairs(r io.Reader) ([]dxfPair, error) {
	sc := bufio.NewScanner(r)
	sc.Buffer(make([]byte, 64*1024), 4*1024*1024)
	var pairs []dxfPair
	for sc.Scan() {
		codeLine := strings.TrimSpace(sc.Text())
		if codeLine == "" {
			continue
		}
		code, err := strconv.Atoi(codeLine)
		if err != nil {
			return nil, fmt.Errorf("invalid DXF group code %q: %w", codeLine, err)
		}
		if !sc.Scan() {
			break
		}
		val := strings.TrimSpace(sc.Text())
		pairs = append(pairs, dxfPair{code: code, val: val})
	}
	if err := sc.Err(); err != nil {
		return nil, err
	}
	return pairs, nil
}

func parseFloat(s string) float64 {
	v, _ := strconv.ParseFloat(strings.TrimSpace(s), 64)
	return v
}

func parseInt(s string) int {
	v, _ := strconv.Atoi(strings.TrimSpace(s))
	return v
}

// CleanDXF extracts 1:1 cutting geometry from an ASCII DXF stream, removing
// annotations, center/dashed construction lines, non-cut layers, and detected
// ESKD sheet borders, inner frames, and bottom-right title blocks.
func CleanDXF(r io.Reader, opts CleanOptions) (*CleanResult, error) {
	pairs, err := readDXFPairs(r)
	if err != nil {
		return nil, err
	}
	tol := opts.ToleranceMM
	if tol <= 0 {
		tol = 1.0
	}

	res := &CleanResult{
		SkippedAnnotations: make(map[string]int),
		ShiftToOrigin:      opts.ShiftToOrigin,
	}

	// Collect ENTITIES section records.
	var entities [][]dxfPair
	inSection := false
	inEntities := false
	for i := 0; i < len(pairs); i++ {
		p := pairs[i]
		if p.code == 0 && strings.EqualFold(p.val, "SECTION") {
			inSection = true
			inEntities = false
			continue
		}
		if inSection && p.code == 2 && !inEntities {
			if strings.EqualFold(p.val, "ENTITIES") {
				inEntities = true
			}
			inSection = false
			continue
		}
		if p.code == 0 && strings.EqualFold(p.val, "ENDSEC") {
			inEntities = false
			continue
		}
		if !inEntities {
			continue
		}
		if p.code == 0 {
			rec := []dxfPair{p}
			for i+1 < len(pairs) && pairs[i+1].code != 0 {
				i++
				rec = append(rec, pairs[i])
			}
			entities = append(entities, rec)
		}
	}

	var candidates []rawEntity
	for i := 0; i < len(entities); i++ {
		rec := entities[i]
		etype := strings.ToUpper(rec[0].val)
		if annotationTypes[etype] {
			res.SkippedAnnotations[etype]++
			continue
		}

		layer := ""
		linetype := ""
		for _, p := range rec[1:] {
			switch p.code {
			case 8:
				layer = p.val
			case 6:
				linetype = p.val
			}
		}

		if etype == "POLYLINE" {
			var verts []PolyVertex
			flags := 0
			for _, p := range rec[1:] {
				if p.code == 70 {
					flags = parseInt(p.val)
				}
			}
			for i+1 < len(entities) {
				nextType := strings.ToUpper(entities[i+1][0].val)
				if nextType == "VERTEX" {
					i++
					var v PolyVertex
					for _, vp := range entities[i][1:] {
						switch vp.code {
						case 10:
							v.X = parseFloat(vp.val)
						case 20:
							v.Y = parseFloat(vp.val)
						case 42:
							v.Bulge = parseFloat(vp.val)
						}
					}
					verts = append(verts, v)
				} else if nextType == "SEQEND" {
					i++
					break
				} else {
					break
				}
			}
			if len(verts) < 2 {
				continue
			}
			if isNonCutLayer(layer) {
				res.SkippedByLayer++
				continue
			}
			if isNonCutLinetype(linetype) {
				res.SkippedByLinetype++
				continue
			}
			ce := CutEntity{Kind: KindPolyline, Layer: layer, Closed: (flags & 1) != 0, Vertices: verts}
			box := entityBox(ce)
			candidates = append(candidates, rawEntity{cut: ce, linetype: linetype, box: box, isRect: isAxisAlignedRect(ce, tol)})
			continue
		}

		if etype != "LINE" && etype != "CIRCLE" && etype != "ARC" && etype != "LWPOLYLINE" {
			continue
		}
		if isNonCutLayer(layer) {
			res.SkippedByLayer++
			continue
		}
		if isNonCutLinetype(linetype) {
			res.SkippedByLinetype++
			continue
		}

		switch etype {
		case "LINE":
			var x1, y1, x2, y2 float64
			for _, p := range rec[1:] {
				switch p.code {
				case 10:
					x1 = parseFloat(p.val)
				case 20:
					y1 = parseFloat(p.val)
				case 11:
					x2 = parseFloat(p.val)
				case 21:
					y2 = parseFloat(p.val)
				}
			}
			if math.Hypot(x2-x1, y2-y1) < 1e-6 {
				continue
			}
			ce := CutEntity{Kind: KindLine, Layer: layer, X1: x1, Y1: y1, X2: x2, Y2: y2}
			candidates = append(candidates, rawEntity{cut: ce, linetype: linetype, box: entityBox(ce)})
		case "CIRCLE":
			var cx, cy, rad float64
			for _, p := range rec[1:] {
				switch p.code {
				case 10:
					cx = parseFloat(p.val)
				case 20:
					cy = parseFloat(p.val)
				case 40:
					rad = parseFloat(p.val)
				}
			}
			if rad <= 1e-6 {
				continue
			}
			ce := CutEntity{Kind: KindCircle, Layer: layer, CX: cx, CY: cy, Radius: rad}
			candidates = append(candidates, rawEntity{cut: ce, linetype: linetype, box: entityBox(ce)})
		case "ARC":
			var cx, cy, rad, sa, ea float64
			for _, p := range rec[1:] {
				switch p.code {
				case 10:
					cx = parseFloat(p.val)
				case 20:
					cy = parseFloat(p.val)
				case 40:
					rad = parseFloat(p.val)
				case 50:
					sa = parseFloat(p.val)
				case 51:
					ea = parseFloat(p.val)
				}
			}
			if rad <= 1e-6 {
				continue
			}
			ce := CutEntity{Kind: KindArc, Layer: layer, CX: cx, CY: cy, Radius: rad, StartAngle: sa, EndAngle: ea}
			candidates = append(candidates, rawEntity{cut: ce, linetype: linetype, box: entityBox(ce)})
		case "LWPOLYLINE":
			var verts []PolyVertex
			var cur *PolyVertex
			flags := 0
			for _, p := range rec[1:] {
				switch p.code {
				case 70:
					flags = parseInt(p.val)
				case 10:
					if cur != nil {
						verts = append(verts, *cur)
					}
					v := PolyVertex{X: parseFloat(p.val)}
					cur = &v
				case 20:
					if cur != nil {
						cur.Y = parseFloat(p.val)
					}
				case 42:
					if cur != nil {
						cur.Bulge = parseFloat(p.val)
					}
				}
			}
			if cur != nil {
				verts = append(verts, *cur)
			}
			if len(verts) < 2 {
				continue
			}
			ce := CutEntity{Kind: KindPolyline, Layer: layer, Closed: (flags & 1) != 0, Vertices: verts}
			candidates = append(candidates, rawEntity{cut: ce, linetype: linetype, box: entityBox(ce), isRect: isAxisAlignedRect(ce, tol)})
		}
	}

	// Detect ESKD sheet outer border and inner frame/title-block zones.
	var outerRect, innerRect *rect2D
	var stampRects []rect2D
	if !opts.KeepFrame {
		outerRect, res.SheetFormat, res.SheetLandscape = detectOuterSheet(candidates, math.Max(tol, 2.5))
		if outerRect != nil {
			m := Margins()
			ir := rect2D{
				x0: outerRect.x0 + m.LeftMM,
				y0: outerRect.y0 + m.BottomMM,
				x1: outerRect.x1 - m.RightMM,
				y1: outerRect.y1 - m.TopMM,
			}
			innerRect = &ir
			for _, f := range []StampForm{Form1, Form2, Form2a} {
				spec, _ := LookupStamp(f)
				stampRects = append(stampRects, rect2D{
					x0: ir.x1 - spec.WidthMM,
					y0: ir.y0,
					x1: ir.x1,
					y1: ir.y0 + spec.HeightMM,
				})
			}
		}
	}

	// Determine whether any candidate geometry lives outside frame/title block.
	hasPartOutside := false
	if outerRect != nil {
		for _, c := range candidates {
			if isFrameOrStampEntity(c, *outerRect, innerRect, stampRects, tol) {
				continue
			}
			hasPartOutside = true
			break
		}
	}

	var kept []CutEntity
	for _, c := range candidates {
		if outerRect != nil && hasPartOutside && isFrameOrStampEntity(c, *outerRect, innerRect, stampRects, tol) {
			res.SkippedFrame++
			continue
		}
		kept = append(kept, c.cut)
	}

	res.Entities = kept
	res.EntityCount = len(kept)
	if len(kept) == 0 {
		if len(res.SkippedAnnotations) == 0 {
			res.SkippedAnnotations = nil
		}
		return res, nil
	}

	minX, minY := math.Inf(1), math.Inf(1)
	maxX, maxY := math.Inf(-1), math.Inf(-1)
	totalLen := 0.0
	for _, e := range kept {
		b := entityBox(e)
		if b.x0 < minX {
			minX = b.x0
		}
		if b.y0 < minY {
			minY = b.y0
		}
		if b.x1 > maxX {
			maxX = b.x1
		}
		if b.y1 > maxY {
			maxY = b.y1
		}
		totalLen += entityLength(e)
	}
	res.MinX = minX
	res.MinY = minY
	res.MaxX = maxX
	res.MaxY = maxY
	res.WidthMM = maxX - minX
	res.HeightMM = maxY - minY
	res.CutLengthMM = totalLen
	res.Pierces = estimatePierces(kept, 0.1)
	if len(res.SkippedAnnotations) == 0 {
		res.SkippedAnnotations = nil
	}
	return res, nil
}

func detectOuterSheet(candidates []rawEntity, tol float64) (*rect2D, string, bool) {
	var bestRect rect2D
	var bestFmt Format
	var bestLand bool
	bestArea := 0.0

	consider := func(r rect2D) {
		f, land, ok := DetectSheet(r.width(), r.height(), tol)
		if !ok {
			return
		}
		area := r.width() * r.height()
		if area > bestArea {
			bestArea = area
			bestRect = r
			bestFmt = f
			bestLand = land
		}
	}

	// Strategy 1: closed 4-vertex axis-aligned polylines.
	for _, c := range candidates {
		if c.isRect {
			consider(c.box)
		}
	}
	if bestArea > 0 {
		return &bestRect, bestFmt.Name, bestLand
	}

	// Strategy 2: overall bounds of axis-aligned LINE segments matching a GOST sheet.
	minX, minY := math.Inf(1), math.Inf(1)
	maxX, maxY := math.Inf(-1), math.Inf(-1)
	foundLine := false
	for _, c := range candidates {
		if c.cut.Kind == KindLine {
			foundLine = true
			if c.box.x0 < minX {
				minX = c.box.x0
			}
			if c.box.y0 < minY {
				minY = c.box.y0
			}
			if c.box.x1 > maxX {
				maxX = c.box.x1
			}
			if c.box.y1 > maxY {
				maxY = c.box.y1
			}
		}
	}
	if foundLine {
		cand := rect2D{x0: minX, y0: minY, x1: maxX, y1: maxY}
		f, land, ok := DetectSheet(cand.width(), cand.height(), tol)
		if ok {
			// Confirm at least 3 edges actually have segments on the sheet boundary.
			var hits [4]bool
			for _, c := range candidates {
				if c.cut.Kind != KindLine {
					continue
				}
				if math.Abs(c.cut.Y1-c.cut.Y2) <= tol && math.Abs(c.cut.Y1-cand.y0) <= tol {
					hits[0] = true
				}
				if math.Abs(c.cut.Y1-c.cut.Y2) <= tol && math.Abs(c.cut.Y1-cand.y1) <= tol {
					hits[1] = true
				}
				if math.Abs(c.cut.X1-c.cut.X2) <= tol && math.Abs(c.cut.X1-cand.x0) <= tol {
					hits[2] = true
				}
				if math.Abs(c.cut.X1-c.cut.X2) <= tol && math.Abs(c.cut.X1-cand.x1) <= tol {
					hits[3] = true
				}
			}
			count := 0
			for _, h := range hits {
				if h {
					count++
				}
			}
			if count >= 3 {
				return &cand, f.Name, land
			}
		}
	}
	return nil, "", false
}

func isFrameOrStampEntity(c rawEntity, outer rect2D, inner *rect2D, stamps []rect2D, tol float64) bool {
	if c.isRect {
		if c.box.matches(outer, math.Max(tol, 1.5)) {
			return true
		}
		if inner != nil && c.box.matches(*inner, math.Max(tol, 1.5)) {
			return true
		}
		for _, sr := range stamps {
			if c.box.matches(sr, math.Max(tol, 1.5)) {
				return true
			}
		}
	}
	if c.cut.Kind == KindLine {
		if outer.onBorder(c.cut.X1, c.cut.Y1, c.cut.X2, c.cut.Y2, tol) {
			return true
		}
		if inner != nil && inner.onBorder(c.cut.X1, c.cut.Y1, c.cut.X2, c.cut.Y2, tol) {
			return true
		}
	}
	// Strip entities lying entirely inside the Form 1 title block zone.
	if len(stamps) > 0 {
		form1 := stamps[0]
		if form1.containsBox(c.box, 0.5) {
			return true
		}
	}
	return false
}

func isAxisAlignedRect(e CutEntity, tol float64) bool {
	if e.Kind != KindPolyline || !e.Closed || len(e.Vertices) != 4 {
		return false
	}
	for _, v := range e.Vertices {
		if math.Abs(v.Bulge) > 1e-6 {
			return false
		}
	}
	for i := 0; i < 4; i++ {
		a := e.Vertices[i]
		b := e.Vertices[(i+1)%4]
		dx := math.Abs(a.X - b.X)
		dy := math.Abs(a.Y - b.Y)
		if dx > tol && dy > tol {
			return false
		}
	}
	b := entityBox(e)
	return b.width() > tol && b.height() > tol
}

func arcSweepRad(startDeg, endDeg float64) (startRad, sweepRad float64) {
	sa := math.Mod(startDeg, 360)
	if sa < 0 {
		sa += 360
	}
	ea := math.Mod(endDeg, 360)
	if ea < 0 {
		ea += 360
	}
	sweep := ea - sa
	if sweep <= 0 {
		sweep += 360
	}
	return sa * math.Pi / 180, sweep * math.Pi / 180
}

func angleInCCWArc(angle, start, sweep float64) bool {
	twoPi := 2 * math.Pi
	rel := math.Mod(angle-start, twoPi)
	if rel < 0 {
		rel += twoPi
	}
	return rel <= sweep+1e-9
}

func arcBounds(cx, cy, r, startRad, sweepRad float64) rect2D {
	endRad := startRad + sweepRad
	pts := []Point2D{
		{cx + r*math.Cos(startRad), cy + r*math.Sin(startRad)},
		{cx + r*math.Cos(endRad), cy + r*math.Sin(endRad)},
	}
	for _, card := range []float64{0, math.Pi / 2, math.Pi, 3 * math.Pi / 2} {
		if angleInCCWArc(card, startRad, sweepRad) {
			pts = append(pts, Point2D{cx + r*math.Cos(card), cy + r*math.Sin(card)})
		}
	}
	b := rect2D{x0: pts[0].X, y0: pts[0].Y, x1: pts[0].X, y1: pts[0].Y}
	for _, p := range pts[1:] {
		if p.X < b.x0 {
			b.x0 = p.X
		}
		if p.Y < b.y0 {
			b.y0 = p.Y
		}
		if p.X > b.x1 {
			b.x1 = p.X
		}
		if p.Y > b.y1 {
			b.y1 = p.Y
		}
	}
	return b
}

func bulgeArc(a, b PolyVertex) (cx, cy, r, startRad, sweepRad float64, ok bool) {
	chord := math.Hypot(b.X-a.X, b.Y-a.Y)
	if chord < 1e-9 || math.Abs(a.Bulge) < 1e-9 {
		return 0, 0, 0, 0, 0, false
	}
	theta := 4 * math.Atan(math.Abs(a.Bulge))
	r = chord / (2 * math.Sin(theta/2))
	mx, my := (a.X+b.X)/2, (a.Y+b.Y)/2
	dx, dy := (b.X-a.X)/chord, (b.Y-a.Y)/chord
	// Signed distance from midpoint to center along left normal (-dy, dx).
	dist := r * math.Cos(theta/2)
	if math.Abs(a.Bulge) > 1 {
		dist = -dist
	}
	if a.Bulge < 0 {
		dist = -dist
	}
	cx = mx - dy*dist
	cy = my + dx*dist
	sa := math.Atan2(a.Y-cy, a.X-cx)
	if a.Bulge > 0 {
		return cx, cy, r, sa, theta, true
	}
	ea := math.Atan2(b.Y-cy, b.X-cx)
	return cx, cy, r, ea, theta, true
}

func entityBox(e CutEntity) rect2D {
	switch e.Kind {
	case KindLine:
		return rect2D{
			x0: math.Min(e.X1, e.X2),
			y0: math.Min(e.Y1, e.Y2),
			x1: math.Max(e.X1, e.X2),
			y1: math.Max(e.Y1, e.Y2),
		}
	case KindCircle:
		return rect2D{x0: e.CX - e.Radius, y0: e.CY - e.Radius, x1: e.CX + e.Radius, y1: e.CY + e.Radius}
	case KindArc:
		sa, sw := arcSweepRad(e.StartAngle, e.EndAngle)
		return arcBounds(e.CX, e.CY, e.Radius, sa, sw)
	case KindPolyline:
		b := rect2D{x0: math.Inf(1), y0: math.Inf(1), x1: math.Inf(-1), y1: math.Inf(-1)}
		include := func(sb rect2D) {
			if sb.x0 < b.x0 {
				b.x0 = sb.x0
			}
			if sb.y0 < b.y0 {
				b.y0 = sb.y0
			}
			if sb.x1 > b.x1 {
				b.x1 = sb.x1
			}
			if sb.y1 > b.y1 {
				b.y1 = sb.y1
			}
		}
		for _, v := range e.Vertices {
			include(rect2D{x0: v.X, y0: v.Y, x1: v.X, y1: v.Y})
		}
		n := len(e.Vertices)
		segs := n - 1
		if e.Closed {
			segs = n
		}
		for i := 0; i < segs; i++ {
			a := e.Vertices[i]
			bPt := e.Vertices[(i+1)%n]
			if cx, cy, r, sa, sw, ok := bulgeArc(a, bPt); ok {
				include(arcBounds(cx, cy, r, sa, sw))
			}
		}
		return b
	default:
		return rect2D{}
	}
}

func entityLength(e CutEntity) float64 {
	switch e.Kind {
	case KindLine:
		return math.Hypot(e.X2-e.X1, e.Y2-e.Y1)
	case KindCircle:
		return 2 * math.Pi * e.Radius
	case KindArc:
		_, sw := arcSweepRad(e.StartAngle, e.EndAngle)
		return e.Radius * sw
	case KindPolyline:
		n := len(e.Vertices)
		segs := n - 1
		if e.Closed {
			segs = n
		}
		sum := 0.0
		for i := 0; i < segs; i++ {
			a := e.Vertices[i]
			b := e.Vertices[(i+1)%n]
			if _, _, r, _, sw, ok := bulgeArc(a, b); ok {
				sum += r * sw
			} else {
				sum += math.Hypot(b.X-a.X, b.Y-a.Y)
			}
		}
		return sum
	default:
		return 0
	}
}

func estimatePierces(entities []CutEntity, joinTol float64) int {
	pierces := 0
	type segEnd struct {
		a, b Point2D
	}
	var open []segEnd
	for _, e := range entities {
		switch e.Kind {
		case KindCircle:
			pierces++
		case KindPolyline:
			if e.Closed {
				pierces++
			} else if len(e.Vertices) >= 2 {
				first := e.Vertices[0]
				last := e.Vertices[len(e.Vertices)-1]
				if math.Hypot(last.X-first.X, last.Y-first.Y) <= joinTol {
					pierces++
				} else {
					open = append(open, segEnd{Point2D{first.X, first.Y}, Point2D{last.X, last.Y}})
				}
			}
		case KindLine:
			open = append(open, segEnd{Point2D{e.X1, e.Y1}, Point2D{e.X2, e.Y2}})
		case KindArc:
			sa, sw := arcSweepRad(e.StartAngle, e.EndAngle)
			ea := sa + sw
			open = append(open, segEnd{
				Point2D{e.CX + e.Radius*math.Cos(sa), e.CY + e.Radius*math.Sin(sa)},
				Point2D{e.CX + e.Radius*math.Cos(ea), e.CY + e.Radius*math.Sin(ea)},
			})
		}
	}
	if len(open) == 0 {
		return pierces
	}
	parent := make([]int, len(open))
	for i := range parent {
		parent[i] = i
	}
	var find func(int) int
	find = func(x int) int {
		for parent[x] != x {
			parent[x] = parent[parent[x]]
			x = parent[x]
		}
		return x
	}
	union := func(a, b int) {
		ra, rb := find(a), find(b)
		if ra != rb {
			parent[ra] = rb
		}
	}
	touch := func(p, q Point2D) bool {
		return math.Hypot(p.X-q.X, p.Y-q.Y) <= joinTol
	}
	for i := 0; i < len(open); i++ {
		for j := i + 1; j < len(open); j++ {
			if touch(open[i].a, open[j].a) || touch(open[i].a, open[j].b) ||
				touch(open[i].b, open[j].a) || touch(open[i].b, open[j].b) {
				union(i, j)
			}
		}
	}
	roots := make(map[int]bool)
	for i := range open {
		roots[find(i)] = true
	}
	return pierces + len(roots)
}

// WriteLaserDXF writes a minimal AutoCAD 2000 (AC1015) ASCII DXF with units
// set to millimeters ($INSUNITS = 4) and all contours placed on layer CUT.
func WriteLaserDXF(w io.Writer, res *CleanResult) error {
	ox, oy := 0.0, 0.0
	if res.ShiftToOrigin && res.EntityCount > 0 {
		ox, oy = res.MinX, res.MinY
	}
	bw := bufio.NewWriter(w)
	put := func(code int, val string) {
		fmt.Fprintf(bw, "%d\n%s\n", code, val)
	}
	putF := func(code int, v float64) {
		put(code, strconv.FormatFloat(v, 'f', 4, 64))
	}

	// Minimal HEADER (AC1015, mm).
	put(0, "SECTION")
	put(2, "HEADER")
	put(9, "$ACADVER")
	put(1, "AC1015")
	put(9, "$INSUNITS")
	put(70, "4")
	put(9, "$MEASUREMENT")
	put(70, "1")
	put(0, "ENDSEC")

	// Minimal TABLES with layer CUT.
	put(0, "SECTION")
	put(2, "TABLES")
	put(0, "TABLE")
	put(2, "LTYPE")
	put(70, "1")
	put(0, "LTYPE")
	put(2, "CONTINUOUS")
	put(70, "0")
	put(3, "Solid line")
	put(72, "65")
	put(73, "0")
	put(40, "0.0")
	put(0, "ENDTAB")
	put(0, "TABLE")
	put(2, "LAYER")
	put(70, "2")
	put(0, "LAYER")
	put(2, "0")
	put(70, "0")
	put(62, "7")
	put(6, "CONTINUOUS")
	put(0, "LAYER")
	put(2, "CUT")
	put(70, "0")
	put(62, "7")
	put(6, "CONTINUOUS")
	put(0, "ENDTAB")
	put(0, "ENDSEC")

	// ENTITIES.
	put(0, "SECTION")
	put(2, "ENTITIES")
	for _, e := range res.Entities {
		switch e.Kind {
		case KindLine:
			put(0, "LINE")
			put(8, "CUT")
			putF(10, e.X1-ox)
			putF(20, e.Y1-oy)
			putF(30, 0)
			putF(11, e.X2-ox)
			putF(21, e.Y2-oy)
			putF(31, 0)
		case KindCircle:
			put(0, "CIRCLE")
			put(8, "CUT")
			putF(10, e.CX-ox)
			putF(20, e.CY-oy)
			putF(30, 0)
			putF(40, e.Radius)
		case KindArc:
			put(0, "ARC")
			put(8, "CUT")
			putF(10, e.CX-ox)
			putF(20, e.CY-oy)
			putF(30, 0)
			putF(40, e.Radius)
			putF(50, e.StartAngle)
			putF(51, e.EndAngle)
		case KindPolyline:
			put(0, "LWPOLYLINE")
			put(8, "CUT")
			put(90, strconv.Itoa(len(e.Vertices)))
			if e.Closed {
				put(70, "1")
			} else {
				put(70, "0")
			}
			for _, v := range e.Vertices {
				putF(10, v.X-ox)
				putF(20, v.Y-oy)
				if math.Abs(v.Bulge) > 1e-9 {
					putF(42, v.Bulge)
				}
			}
		}
	}
	put(0, "ENDSEC")
	put(0, "EOF")
	return bw.Flush()
}
