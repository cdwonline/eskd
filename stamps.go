package eskd

import "strings"

// StampForm identifies a standard ESKD title block per GOST R 2.104-2023.
type StampForm string

const (
	Form1  StampForm = "1"
	Form2  StampForm = "2"
	Form2a StampForm = "2a"
)

// StampField describes a standard cell or block inside a GOST R 2.104-2023 title block.
type StampField struct {
	Graph    string  `json:"graph"`
	Label    string  `json:"label"`
	WidthMM  float64 `json:"width_mm"`
	HeightMM float64 `json:"height_mm"`
}

// StampSpec defines dimensions and key column widths of a title block.
type StampSpec struct {
	Form      StampForm    `json:"form"`
	Title     string       `json:"title"`
	WidthMM   float64      `json:"width_mm"`
	HeightMM  float64      `json:"height_mm"`
	Purpose   string       `json:"purpose"`
	ColumnsMM []float64    `json:"columns_mm"`
	Fields    []StampField `json:"fields"`
}

var stampSpecs = map[StampForm]StampSpec{
	Form1: {
		Form:      Form1,
		Title:     "Форма 1",
		WidthMM:   185,
		HeightMM:  55,
		Purpose:   "Чертежи и схемы (ГОСТ Р 2.104-2023)",
		ColumnsMM: []float64{7, 10, 23, 15, 10, 70, 15, 17, 18},
		Fields: []StampField{
			{Graph: "1", Label: "Наименование изделия или документа", WidthMM: 70, HeightMM: 40},
			{Graph: "2", Label: "Обозначение документа", WidthMM: 120, HeightMM: 15},
			{Graph: "3", Label: "Обозначение материала детали", WidthMM: 70, HeightMM: 15},
			{Graph: "4", Label: "Литера", WidthMM: 15, HeightMM: 15},
			{Graph: "5", Label: "Масса изделия", WidthMM: 17, HeightMM: 15},
			{Graph: "6", Label: "Масштаб", WidthMM: 18, HeightMM: 15},
			{Graph: "7", Label: "Порядковый номер листа", WidthMM: 20, HeightMM: 5},
			{Graph: "8", Label: "Общее количество листов", WidthMM: 30, HeightMM: 5},
			{Graph: "9", Label: "Наименование организации", WidthMM: 50, HeightMM: 15},
			{Graph: "10", Label: "Характер работы", WidthMM: 17, HeightMM: 30},
			{Graph: "11", Label: "Фамилия лица, подписавшего документ", WidthMM: 23, HeightMM: 30},
		},
	},
	Form2: {
		Form:      Form2,
		Title:     "Форма 2",
		WidthMM:   185,
		HeightMM:  40,
		Purpose:   "Первый лист текстовых документов и спецификаций (ГОСТ Р 2.104-2023)",
		ColumnsMM: []float64{7, 10, 23, 15, 10, 70, 15, 15, 20},
		Fields: []StampField{
			{Graph: "1", Label: "Наименование документа", WidthMM: 70, HeightMM: 25},
			{Graph: "2", Label: "Обозначение документа", WidthMM: 120, HeightMM: 15},
			{Graph: "4", Label: "Литера", WidthMM: 15, HeightMM: 10},
			{Graph: "7", Label: "Порядковый номер листа", WidthMM: 15, HeightMM: 10},
			{Graph: "8", Label: "Общее количество листов", WidthMM: 20, HeightMM: 10},
			{Graph: "9", Label: "Наименование организации", WidthMM: 50, HeightMM: 15},
			{Graph: "10", Label: "Характер работы", WidthMM: 17, HeightMM: 25},
			{Graph: "11", Label: "Фамилия", WidthMM: 23, HeightMM: 25},
		},
	},
	Form2a: {
		Form:      Form2a,
		Title:     "Форма 2а",
		WidthMM:   185,
		HeightMM:  15,
		Purpose:   "Последующие листы чертежей, схем и текстовых документов (ГОСТ Р 2.104-2023)",
		ColumnsMM: []float64{7, 10, 23, 15, 10, 110, 10},
		Fields: []StampField{
			{Graph: "2", Label: "Обозначение документа", WidthMM: 110, HeightMM: 15},
			{Graph: "7", Label: "Порядковый номер листа", WidthMM: 10, HeightMM: 7},
		},
	},
}

// Stamps returns specifications for Form 1, Form 2, and Form 2a.
func Stamps() []StampSpec {
	return []StampSpec{stampSpecs[Form1], stampSpecs[Form2], stampSpecs[Form2a]}
}

// LookupStamp returns the specification for the requested title block form.
func LookupStamp(form StampForm) (StampSpec, bool) {
	norm := strings.ToLower(strings.TrimSpace(string(form)))
	norm = strings.ReplaceAll(norm, "а", "a")
	norm = strings.TrimPrefix(norm, "форма")
	norm = strings.TrimPrefix(norm, "form")
	norm = strings.TrimSpace(norm)
	spec, ok := stampSpecs[StampForm(norm)]
	return spec, ok
}

// StampBox returns the bounding box (x0, y0, x1, y1) of the title block placed
// in the lower-right corner inside the inner frame (bottom-left sheet origin).
func StampBox(sheetW, sheetH float64, form StampForm) (x0, y0, x1, y1 float64, ok bool) {
	spec, found := LookupStamp(form)
	if !found {
		return 0, 0, 0, 0, false
	}
	_, fy0, fx1, _ := InnerFrame(sheetW, sheetH)
	return fx1 - spec.WidthMM, fy0, fx1, fy0 + spec.HeightMM, true
}
