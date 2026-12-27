package eskd_test

import (
	"bytes"
	"math"
	"os"
	"strings"
	"testing"

	"github.com/cdwonline/eskd"
)

func TestDetectSheet(t *testing.T) {
	cases := []struct {
		w, h      float64
		wantName  string
		wantLand  bool
		wantFound bool
	}{
		{210, 297, "A4", false, true},
		{297, 210, "A4", true, true},
		{420, 297, "A3", true, true},
		{594, 841, "A1", false, true},
		{841, 594, "A1", true, true},
		{1189, 841, "A0", true, true},
		{1471, 297, "A4x7", true, true},
		{209.2, 297.8, "A4", false, true},
		{300, 300, "", false, false},
		{0, 297, "", false, false},
	}
	for _, tc := range cases {
		f, land, ok := eskd.DetectSheet(tc.w, tc.h, 2.0)
		if ok != tc.wantFound || f.Name != tc.wantName || land != tc.wantLand {
			t.Errorf("DetectSheet(%v, %v) = (%q, %v, %v), want (%q, %v, %v)",
				tc.w, tc.h, f.Name, land, ok, tc.wantName, tc.wantLand, tc.wantFound)
		}
	}
}

func TestLookupFormatNormalization(t *testing.T) {
	for _, name := range []string{"A4", "a4", "А4", "а4", "A3x4", "А3х4", "A3×4"} {
		if _, ok := eskd.LookupFormat(name); !ok {
			t.Errorf("LookupFormat(%q) returned false", name)
		}
	}
}

func TestInnerFrameAndStampBox(t *testing.T) {
	x0, y0, x1, y1 := eskd.InnerFrame(210, 297)
	if x0 != 20 || y0 != 5 || x1 != 205 || y1 != 292 {
		t.Fatalf("InnerFrame(210,297) = (%v,%v,%v,%v), want (20,5,205,292)", x0, y0, x1, y1)
	}
	sx0, sy0, sx1, sy1, ok := eskd.StampBox(210, 297, eskd.Form1)
	if !ok || sx0 != 20 || sy0 != 5 || sx1 != 205 || sy1 != 60 {
		t.Fatalf("StampBox A4 Form1 = (%v,%v,%v,%v,%v), want (20,5,205,60,true)", sx0, sy0, sx1, sy1, ok)
	}
	for _, f := range eskd.Stamps() {
		sum := 0.0
		for _, c := range f.ColumnsMM {
			sum += c
		}
		if sum != 185 {
			t.Errorf("Stamp %s columns sum = %v, want 185", f.Form, sum)
		}
	}
}

func TestFitScale(t *testing.T) {
	s, ok := eskd.FitScale(80, 50, "A4", false, 10)
	if !ok || s.Label != "2:1" {
		t.Fatalf("FitScale(80,50,A4) = (%q, %v), want (\"2:1\", true)", s.Label, ok)
	}
	s2, ok := eskd.FitScale(160, 100, "A4", false, 10)
	if !ok || s2.Label != "1:1" {
		t.Fatalf("FitScale(160,100,A4) = (%q, %v), want (\"1:1\", true)", s2.Label, ok)
	}
	s3, ok := eskd.FitScale(400, 200, "A4", false, 10)
	if !ok || s3.Label != "1:2.5" {
		t.Fatalf("FitScale(400,200,A4) = (%q, %v), want (\"1:2.5\", true)", s3.Label, ok)
	}
}

func TestCleanDXFFlangeFixture(t *testing.T) {
	data, err := os.ReadFile("testdata/flange_a4.dxf")
	if err != nil {
		t.Fatalf("read fixture: %v", err)
	}
	res, err := eskd.CleanDXF(bytes.NewReader(data), eskd.CleanOptions{ShiftToOrigin: true})
	if err != nil {
		t.Fatalf("CleanDXF: %v", err)
	}
	if res.SheetFormat != "A4" || res.SheetLandscape {
		t.Errorf("sheet = (%q, landscape=%v), want (A4, false)", res.SheetFormat, res.SheetLandscape)
	}
	if res.EntityCount != 4 {
		t.Fatalf("EntityCount = %d, want 4", res.EntityCount)
	}
	if res.Pierces != 4 {
		t.Errorf("Pierces = %d, want 4", res.Pierces)
	}
	if math.Abs(res.WidthMM-80) > 1e-6 || math.Abs(res.HeightMM-50) > 1e-6 {
		t.Errorf("part size = %.4f x %.4f, want 80 x 50", res.WidthMM, res.HeightMM)
	}
	wantLen := 260.0 + 2*math.Pi*(10+4+4)
	if math.Abs(res.CutLengthMM-wantLen) > 0.01 {
		t.Errorf("CutLengthMM = %.4f, want %.4f", res.CutLengthMM, wantLen)
	}
	if res.SkippedAnnotations["TEXT"] != 1 || res.SkippedAnnotations["DIMENSION"] != 1 {
		t.Errorf("SkippedAnnotations = %#v, want TEXT=1 and DIMENSION=1", res.SkippedAnnotations)
	}
	if res.SkippedByLinetype != 1 || res.SkippedByLayer != 1 {
		t.Errorf("skipped linetype=%d layer=%d, want 1 and 1", res.SkippedByLinetype, res.SkippedByLayer)
	}
	if res.SkippedFrame != 7 {
		t.Errorf("SkippedFrame = %d, want 7 (outer, inner, 5 stamp lines)", res.SkippedFrame)
	}

	// Verify WriteLaserDXF produces a clean re-parseable shifted contour with zero noise.
	var out bytes.Buffer
	if err := eskd.WriteLaserDXF(&out, res); err != nil {
		t.Fatalf("WriteLaserDXF: %v", err)
	}
	text := out.String()
	if !strings.Contains(text, "AC1015") || !strings.Contains(text, "$INSUNITS\n70\n4") {
		t.Errorf("output DXF missing AC1015 or mm units header")
	}
	re, err := eskd.CleanDXF(bytes.NewReader(out.Bytes()), eskd.CleanOptions{})
	if err != nil {
		t.Fatalf("re-parse CleanDXF: %v", err)
	}
	if re.EntityCount != 4 || math.Abs(re.MinX) > 1e-4 || math.Abs(re.MinY) > 1e-4 {
		t.Errorf("re-parsed count=%d min=(%v,%v), want 4 (0,0)", re.EntityCount, re.MinX, re.MinY)
	}
	if math.Abs(re.CutLengthMM-wantLen) > 0.01 {
		t.Errorf("re-parsed CutLengthMM = %.4f, want %.4f", re.CutLengthMM, wantLen)
	}
}
