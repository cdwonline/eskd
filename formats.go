// Package eskd provides standard ESKD sheet formats (GOST 2.301-68),
// drawing scales (GOST 2.302-68), title-block geometry (GOST R 2.104-2023),
// and pure ASCII DXF cleaning for 1:1 laser and CNC cutting contours.
package eskd

import (
	"math"
	"strings"
)

// Format describes an ESKD drawing sheet format in millimeters.
// WidthMM is the shorter side and HeightMM is the longer side.
type Format struct {
	Name     string `json:"name"`
	WidthMM  int    `json:"width_mm"`
	HeightMM int    `json:"height_mm"`
	Derived  bool   `json:"derived"`
	Multiple int    `json:"multiple"`
}

// FrameMargins defines the standard ESKD border margins per GOST R 2.104-2023.
type FrameMargins struct {
	LeftMM   float64 `json:"left_mm"`
	TopMM    float64 `json:"top_mm"`
	RightMM  float64 `json:"right_mm"`
	BottomMM float64 `json:"bottom_mm"`
}

// Margins returns the standard binding and edge margins (20, 5, 5, 5 mm).
func Margins() FrameMargins {
	return FrameMargins{
		LeftMM:   20,
		TopMM:    5,
		RightMM:  5,
		BottomMM: 5,
	}
}

// InnerFrame returns the usable inner border rectangle (x0, y0, x1, y1)
// in millimeters for a sheet of width w and height h (bottom-left origin).
func InnerFrame(w, h float64) (x0, y0, x1, y1 float64) {
	m := Margins()
	return m.LeftMM, m.BottomMM, w - m.RightMM, h - m.TopMM
}

var formats = []Format{
	// Basic formats (GOST 2.301-68, table 1).
	{Name: "A0", WidthMM: 841, HeightMM: 1189, Derived: false, Multiple: 1},
	{Name: "A1", WidthMM: 594, HeightMM: 841, Derived: false, Multiple: 1},
	{Name: "A2", WidthMM: 420, HeightMM: 594, Derived: false, Multiple: 1},
	{Name: "A3", WidthMM: 297, HeightMM: 420, Derived: false, Multiple: 1},
	{Name: "A4", WidthMM: 210, HeightMM: 297, Derived: false, Multiple: 1},
	{Name: "A5", WidthMM: 148, HeightMM: 210, Derived: false, Multiple: 1},

	// Derived formats (GOST 2.301-68, table 2).
	{Name: "A0x2", WidthMM: 1189, HeightMM: 1682, Derived: true, Multiple: 2},
	{Name: "A0x3", WidthMM: 1189, HeightMM: 2523, Derived: true, Multiple: 3},
	{Name: "A1x3", WidthMM: 841, HeightMM: 1783, Derived: true, Multiple: 3},
	{Name: "A1x4", WidthMM: 841, HeightMM: 2378, Derived: true, Multiple: 4},
	{Name: "A2x3", WidthMM: 594, HeightMM: 1261, Derived: true, Multiple: 3},
	{Name: "A2x4", WidthMM: 594, HeightMM: 1682, Derived: true, Multiple: 4},
	{Name: "A2x5", WidthMM: 594, HeightMM: 2102, Derived: true, Multiple: 5},
	{Name: "A3x3", WidthMM: 420, HeightMM: 891, Derived: true, Multiple: 3},
	{Name: "A3x4", WidthMM: 420, HeightMM: 1189, Derived: true, Multiple: 4},
	{Name: "A3x5", WidthMM: 420, HeightMM: 1486, Derived: true, Multiple: 5},
	{Name: "A3x6", WidthMM: 420, HeightMM: 1783, Derived: true, Multiple: 6},
	{Name: "A3x7", WidthMM: 420, HeightMM: 2080, Derived: true, Multiple: 7},
	{Name: "A4x3", WidthMM: 297, HeightMM: 630, Derived: true, Multiple: 3},
	{Name: "A4x4", WidthMM: 297, HeightMM: 841, Derived: true, Multiple: 4},
	{Name: "A4x5", WidthMM: 297, HeightMM: 1051, Derived: true, Multiple: 5},
	{Name: "A4x6", WidthMM: 297, HeightMM: 1261, Derived: true, Multiple: 6},
	{Name: "A4x7", WidthMM: 297, HeightMM: 1471, Derived: true, Multiple: 7},
	{Name: "A4x8", WidthMM: 297, HeightMM: 1682, Derived: true, Multiple: 8},
	{Name: "A4x9", WidthMM: 297, HeightMM: 1892, Derived: true, Multiple: 9},
}

// Formats returns a copy of all basic and derived GOST 2.301-68 formats.
func Formats() []Format {
	out := make([]Format, len(formats))
	copy(out, formats)
	return out
}

// BasicFormats returns only the basic formats A0 through A5.
func BasicFormats() []Format {
	out := make([]Format, 0, 6)
	for _, f := range formats {
		if !f.Derived {
			out = append(out, f)
		}
	}
	return out
}

// LookupFormat finds a format by name (accepts Latin/Cyrillic "A"/"А" and "x"/"х"/"×").
func LookupFormat(name string) (Format, bool) {
	norm := strings.TrimSpace(strings.ToUpper(name))
	norm = strings.ReplaceAll(norm, "А", "A")
	norm = strings.ReplaceAll(norm, "Х", "X")
	norm = strings.ReplaceAll(norm, "×", "X")
	norm = strings.ReplaceAll(norm, "*", "X")
	norm = strings.ReplaceAll(norm, " ", "")
	for _, f := range formats {
		if strings.ToUpper(f.Name) == norm {
			return f, true
		}
	}
	return Format{}, false
}

// Dimensions returns the sheet width and height for the format and orientation.
// Per GOST R 2.104-2023, A4 is portrait by default when landscape is false.
func (f Format) Dimensions(landscape bool) (w, h float64) {
	if landscape {
		return float64(f.HeightMM), float64(f.WidthMM)
	}
	return float64(f.WidthMM), float64(f.HeightMM)
}

// DetectSheet matches sheet dimensions in millimeters against GOST 2.301-68 formats
// within tolMM (defaults to 2.0 mm when tolMM <= 0).
func DetectSheet(widthMM, heightMM, tolMM float64) (format Format, landscape bool, ok bool) {
	if widthMM <= 0 || heightMM <= 0 {
		return Format{}, false, false
	}
	if tolMM <= 0 {
		tolMM = 2.0
	}
	bestDist := math.Inf(1)
	for _, f := range formats {
		fw, fh := float64(f.WidthMM), float64(f.HeightMM)
		// Portrait match.
		if math.Abs(widthMM-fw) <= tolMM && math.Abs(heightMM-fh) <= tolMM {
			d := math.Hypot(widthMM-fw, heightMM-fh)
			if d < bestDist {
				bestDist = d
				format, landscape, ok = f, false, true
			}
		}
		// Landscape match.
		if math.Abs(widthMM-fh) <= tolMM && math.Abs(heightMM-fw) <= tolMM {
			d := math.Hypot(widthMM-fh, heightMM-fw)
			if d < bestDist {
				bestDist = d
				format, landscape, ok = f, true, true
			}
		}
	}
	return format, landscape, ok
}
