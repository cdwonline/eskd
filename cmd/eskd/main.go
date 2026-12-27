package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"strconv"

	"github.com/cdwonline/eskd"
)

func main() {
	if len(os.Args) < 2 {
		usage()
		os.Exit(2)
	}
	switch os.Args[1] {
	case "formats":
		cmdFormats()
	case "detect":
		cmdDetect(os.Args[2:])
	case "scale":
		cmdScale(os.Args[2:])
	case "stamp":
		cmdStamp(os.Args[2:])
	case "dxf-clean":
		cmdDXFClean(os.Args[2:])
	case "-h", "--help", "help":
		usage()
	default:
		fmt.Fprintf(os.Stderr, "unknown command: %s\n", os.Args[1])
		usage()
		os.Exit(2)
	}
}

func usage() {
	fmt.Fprintln(os.Stderr, `eskd — справочник ЕСКД (ГОСТ 2.301, 2.302, Р 2.104-2023) и очистка DXF под лазер

Команды:
  eskd formats
  eskd detect <width_mm> <height_mm>
  eskd scale <part_w_mm> <part_h_mm> [A4|A3|A2|A1|A0]
  eskd stamp [1|2|2a]
  eskd dxf-clean <input.dxf> [-o output.dxf] [--keep-origin] [--keep-frame] [--json]`)
}

func cmdFormats() {
	for _, f := range eskd.Formats() {
		kind := "основной"
		if f.Derived {
			kind = "производный"
		}
		fmt.Printf("%-6s %4d x %-4d мм  (%s)\n", f.Name, f.WidthMM, f.HeightMM, kind)
	}
}

func cmdDetect(args []string) {
	if len(args) < 2 {
		fmt.Fprintln(os.Stderr, "usage: eskd detect <width_mm> <height_mm>")
		os.Exit(2)
	}
	w, err1 := strconv.ParseFloat(args[0], 64)
	h, err2 := strconv.ParseFloat(args[1], 64)
	if err1 != nil || err2 != nil {
		fmt.Fprintln(os.Stderr, "width and height must be numbers in millimeters")
		os.Exit(2)
	}
	f, landscape, ok := eskd.DetectSheet(w, h, 2.0)
	if !ok {
		fmt.Println("Формат ГОСТ 2.301 не распознан")
		os.Exit(1)
	}
	orient := "книжный"
	if landscape {
		orient = "альбомный"
	}
	sw, sh := f.Dimensions(landscape)
	x0, y0, x1, y1 := eskd.InnerFrame(sw, sh)
	fmt.Printf("%s (%s, %d x %d мм), внутреннее поле %.0f x %.0f мм\n",
		f.Name, orient, f.WidthMM, f.HeightMM, x1-x0, y1-y0)
}

func cmdScale(args []string) {
	if len(args) < 2 {
		fmt.Fprintln(os.Stderr, "usage: eskd scale <part_w_mm> <part_h_mm> [format]")
		os.Exit(2)
	}
	pw, err1 := strconv.ParseFloat(args[0], 64)
	ph, err2 := strconv.ParseFloat(args[1], 64)
	if err1 != nil || err2 != nil {
		fmt.Fprintln(os.Stderr, "part dimensions must be numbers in millimeters")
		os.Exit(2)
	}
	fmtName := "A4"
	if len(args) >= 3 {
		fmtName = args[2]
	}
	f, ok := eskd.LookupFormat(fmtName)
	if !ok {
		fmt.Fprintf(os.Stderr, "unknown format: %s\n", fmtName)
		os.Exit(2)
	}
	landscape := f.Name != "A4" && f.Name != "A5"
	s, ok := eskd.FitScale(pw, ph, f.Name, landscape, 10)
	if !ok {
		fmt.Println("Подходящий стандартный масштаб ГОСТ 2.302 не найден")
		os.Exit(1)
	}
	fmt.Printf("Формат %s, рекомендуемый масштаб %s\n", f.Name, s.Label)
}

func cmdStamp(args []string) {
	form := eskd.Form1
	if len(args) >= 1 {
		form = eskd.StampForm(args[0])
	}
	spec, ok := eskd.LookupStamp(form)
	if !ok {
		fmt.Fprintf(os.Stderr, "unknown stamp form: %s (expected 1, 2 or 2a)\n", form)
		os.Exit(2)
	}
	fmt.Printf("%s — %.0f x %.0f мм\n", spec.Title, spec.WidthMM, spec.HeightMM)
	fmt.Printf("%s\n", spec.Purpose)
	for _, field := range spec.Fields {
		fmt.Printf("  графа %-2s  %-42s %.0f x %.0f мм\n", field.Graph, field.Label, field.WidthMM, field.HeightMM)
	}
}

func cmdDXFClean(args []string) {
	if len(args) < 1 {
		fmt.Fprintln(os.Stderr, "usage: eskd dxf-clean <input.dxf> [-o output.dxf] [--keep-origin] [--keep-frame] [--json]")
		os.Exit(2)
	}
	inputPath := args[0]
	fs := flag.NewFlagSet("dxf-clean", flag.ExitOnError)
	outPath := fs.String("o", "", "output DXF path")
	keepOrigin := fs.Bool("keep-origin", false, "keep original DXF coordinates instead of shifting to (0, 0)")
	keepFrame := fs.Bool("keep-frame", false, "do not strip detected ESKD sheet border and title block")
	asJSON := fs.Bool("json", false, "print summary as JSON")
	_ = fs.Parse(args[1:])

	f, err := os.Open(inputPath)
	if err != nil {
		fmt.Fprintf(os.Stderr, "open input: %v\n", err)
		os.Exit(1)
	}
	defer f.Close()

	res, err := eskd.CleanDXF(f, eskd.CleanOptions{
		ShiftToOrigin: !*keepOrigin,
		KeepFrame:     *keepFrame,
	})
	if err != nil {
		fmt.Fprintf(os.Stderr, "clean dxf: %v\n", err)
		os.Exit(1)
	}

	if *outPath != "" {
		out, err := os.Create(*outPath)
		if err != nil {
			fmt.Fprintf(os.Stderr, "create output: %v\n", err)
			os.Exit(1)
		}
		if err := eskd.WriteLaserDXF(out, res); err != nil {
			out.Close()
			fmt.Fprintf(os.Stderr, "write output: %v\n", err)
			os.Exit(1)
		}
		if err := out.Close(); err != nil {
			fmt.Fprintf(os.Stderr, "close output: %v\n", err)
			os.Exit(1)
		}
	}

	if *asJSON {
		summary := struct {
			SheetFormat        string         `json:"sheet_format,omitempty"`
			SheetLandscape     bool           `json:"sheet_landscape,omitempty"`
			WidthMM            float64        `json:"width_mm"`
			HeightMM           float64        `json:"height_mm"`
			CutLengthMM        float64        `json:"cut_length_mm"`
			EntityCount        int            `json:"entity_count"`
			Pierces            int            `json:"pierces"`
			SkippedFrame       int            `json:"skipped_frame"`
			SkippedByLayer     int            `json:"skipped_by_layer"`
			SkippedByLinetype  int            `json:"skipped_by_linetype"`
			SkippedAnnotations map[string]int `json:"skipped_annotations,omitempty"`
		}{
			SheetFormat:        res.SheetFormat,
			SheetLandscape:     res.SheetLandscape,
			WidthMM:            res.WidthMM,
			HeightMM:           res.HeightMM,
			CutLengthMM:        res.CutLengthMM,
			EntityCount:        res.EntityCount,
			Pierces:            res.Pierces,
			SkippedFrame:       res.SkippedFrame,
			SkippedByLayer:     res.SkippedByLayer,
			SkippedByLinetype:  res.SkippedByLinetype,
			SkippedAnnotations: res.SkippedAnnotations,
		}
		enc := json.NewEncoder(os.Stdout)
		enc.SetIndent("", "  ")
		_ = enc.Encode(summary)
		return
	}

	if res.SheetFormat != "" {
		fmt.Printf("Лист %s (рамка и штамп удалены: %d объектов)\n", res.SheetFormat, res.SkippedFrame)
	}
	fmt.Printf("Габариты детали %.2f x %.2f мм\n", res.WidthMM, res.HeightMM)
	fmt.Printf("Длина реза %.2f мм\n", res.CutLengthMM)
	fmt.Printf("Объектов в контуре %d, врезок %d\n", res.EntityCount, res.Pierces)
}
