package eskd

// Scale describes a standard drawing scale per GOST 2.302-68.
// Factor equals Num / Den (for example, 1:2 has Factor = 0.5, 2:1 has Factor = 2.0).
type Scale struct {
	Label string  `json:"label"`
	Num   float64 `json:"num"`
	Den   float64 `json:"den"`
}

// Factor returns the multiplier converting model millimeters to paper millimeters.
func (s Scale) Factor() float64 {
	return s.Num / s.Den
}

var scales = []Scale{
	// Reduction scales (ascending factor).
	{Label: "1:1000", Num: 1, Den: 1000},
	{Label: "1:800", Num: 1, Den: 800},
	{Label: "1:500", Num: 1, Den: 500},
	{Label: "1:400", Num: 1, Den: 400},
	{Label: "1:200", Num: 1, Den: 200},
	{Label: "1:100", Num: 1, Den: 100},
	{Label: "1:75", Num: 1, Den: 75},
	{Label: "1:50", Num: 1, Den: 50},
	{Label: "1:40", Num: 1, Den: 40},
	{Label: "1:25", Num: 1, Den: 25},
	{Label: "1:20", Num: 1, Den: 20},
	{Label: "1:15", Num: 1, Den: 15},
	{Label: "1:10", Num: 1, Den: 10},
	{Label: "1:5", Num: 1, Den: 5},
	{Label: "1:4", Num: 1, Den: 4},
	{Label: "1:2.5", Num: 1, Den: 2.5},
	{Label: "1:2", Num: 1, Den: 2},

	// Natural size.
	{Label: "1:1", Num: 1, Den: 1},

	// Enlargement scales.
	{Label: "2:1", Num: 2, Den: 1},
	{Label: "2.5:1", Num: 2.5, Den: 1},
	{Label: "4:1", Num: 4, Den: 1},
	{Label: "5:1", Num: 5, Den: 1},
	{Label: "10:1", Num: 10, Den: 1},
	{Label: "20:1", Num: 20, Den: 1},
	{Label: "40:1", Num: 40, Den: 1},
	{Label: "50:1", Num: 50, Den: 1},
	{Label: "100:1", Num: 100, Den: 1},
}

// Scales returns all standard GOST 2.302-68 scales ordered from 1:1000 to 100:1.
func Scales() []Scale {
	out := make([]Scale, len(scales))
	copy(out, scales)
	return out
}

// FitScale picks the largest standard GOST 2.302-68 scale that fits a part of
// partWidthMM by partHeightMM inside the usable field above the Form 1 title block
// (185×55 mm) with padMM spacing on each side.
func FitScale(partWidthMM, partHeightMM float64, formatName string, landscape bool, padMM float64) (Scale, bool) {
	if partWidthMM <= 0 || partHeightMM <= 0 {
		return Scale{}, false
	}
	f, ok := LookupFormat(formatName)
	if !ok {
		return Scale{}, false
	}
	if padMM < 0 {
		padMM = 0
	}
	sw, sh := f.Dimensions(landscape)
	x0, y0, x1, y1 := InnerFrame(sw, sh)
	spec, _ := LookupStamp(Form1)
	availW := (x1 - x0) - 2*padMM
	availH := (y1 - y0 - spec.HeightMM) - 2*padMM
	if availW <= 0 || availH <= 0 {
		return Scale{}, false
	}
	maxFactor := availW / partWidthMM
	if fh := availH / partHeightMM; fh < maxFactor {
		maxFactor = fh
	}
	var best Scale
	var found bool
	for _, s := range scales {
		if s.Factor() <= maxFactor+1e-9 {
			best = s
			found = true
		}
	}
	return best, found
}
