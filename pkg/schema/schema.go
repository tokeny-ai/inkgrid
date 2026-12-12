package schema

import (
	"encoding/json"
	"strings"
)

const CurrentSchemaVersion = "1.0"

// Mode distinguishes Chinese Grid Report mode vs Precision Pre-printed Form (套打) mode.
type Mode string

const (
	ModeGrid Mode = "grid"
	ModeForm Mode = "form"
)

// Template is the canonical .ig.json definition shared across engine, designer, SDK, and AI.
type Template struct {
	SchemaVersion string           `json:"schemaVersion"`
	Mode          Mode             `json:"mode"`
	Name          string           `json:"name"`
	Description   string           `json:"description,omitempty"`
	PageSetup     PageSetup        `json:"pageSetup"`
	Parameters    []Parameter      `json:"parameters,omitempty"`
	Datasets      []DatasetDef     `json:"datasets,omitempty"`
	Styles        map[string]Style `json:"styles,omitempty"`
	Grid          *GridDef         `json:"grid,omitempty"`
	Form          *FormDef         `json:"form,omitempty"`
}

type PaperPreset string

const (
	PaperA4          PaperPreset = "A4"
	PaperA5          PaperPreset = "A5"
	PaperA3          PaperPreset = "A3"
	PaperDot241_2    PaperPreset = "DOT_241_2"
	PaperDot241_3    PaperPreset = "DOT_241_3"
	PaperThermal80   PaperPreset = "THERMAL_80"
	PaperThermal58   PaperPreset = "THERMAL_58"
	PaperLabel100150 PaperPreset = "LABEL_100_150"
	PaperInvoiceVAT  PaperPreset = "INVOICE_VAT"
	PaperCustom      PaperPreset = "CUSTOM"
)

// PaperDimensions returns standard (widthMm, heightMm, continuous) for a preset.
func PaperDimensions(p PaperPreset) (float64, float64, bool, bool) {
	switch p {
	case PaperA4:
		return 210, 297, false, true
	case PaperA5:
		return 148, 210, false, true
	case PaperA3:
		return 297, 420, false, true
	case PaperDot241_2:
		return 241, 140, false, true
	case PaperDot241_3:
		return 241, 93.1, false, true
	case PaperThermal80:
		return 80, 200, true, true
	case PaperThermal58:
		return 58, 200, true, true
	case PaperLabel100150:
		return 100, 150, false, true
	case PaperInvoiceVAT:
		return 240, 140, false, true
	default:
		return 0, 0, false, false
	}
}

type PageSetup struct {
	Paper       PaperPreset `json:"paper"`
	WidthMm     float64     `json:"widthMm"`
	HeightMm    float64     `json:"heightMm"`
	Orientation string      `json:"orientation,omitempty"` // portrait | landscape
	Continuous  bool        `json:"continuous,omitempty"`
	Margins     Margins     `json:"margins"`
	PrintOffset OffsetMm    `json:"printOffset,omitempty"`
	Watermark   *Watermark  `json:"watermark,omitempty"`
}

type Margins struct {
	Top    float64 `json:"top"`
	Right  float64 `json:"right"`
	Bottom float64 `json:"bottom"`
	Left   float64 `json:"left"`
}

type OffsetMm struct {
	X float64 `json:"x"`
	Y float64 `json:"y"`
}

type Watermark struct {
	Enabled  bool    `json:"enabled"`
	Text     string  `json:"text"`
	FontSize float64 `json:"fontSize,omitempty"`
	Color    string  `json:"color,omitempty"`
	Opacity  float64 `json:"opacity,omitempty"`
	Angle    float64 `json:"angle,omitempty"`
}

type Parameter struct {
	Name         string   `json:"name"`
	Label        string   `json:"label,omitempty"`
	Type         string   `json:"type"` // string | number | date | boolean | enum
	Required     bool     `json:"required,omitempty"`
	DefaultValue any      `json:"defaultValue,omitempty"`
	Options      []string `json:"options,omitempty"`
}

type DatasetDef struct {
	Name         string           `json:"name"`
	Type         string           `json:"type"` // push | sql | http | csv
	DatasourceID string           `json:"datasourceId,omitempty"`
	Query        string           `json:"query,omitempty"`
	JSONPath     string           `json:"jsonPath,omitempty"`
	AssetID      string           `json:"assetId,omitempty"`
	SampleData   []map[string]any `json:"sampleData,omitempty"`
}

type Style struct {
	Extends       string     `json:"extends,omitempty"`
	FontFamily    string     `json:"fontFamily,omitempty"`
	FontSize      float64    `json:"fontSize,omitempty"` // pt
	Bold          *bool      `json:"bold,omitempty"`
	Italic        *bool      `json:"italic,omitempty"`
	Underline     *bool      `json:"underline,omitempty"`
	Strikethrough *bool      `json:"strikethrough,omitempty"`
	Color         string     `json:"color,omitempty"`
	BgColor       string     `json:"bgColor,omitempty"`
	Align         string     `json:"align,omitempty"`  // left | center | right
	Valign        string     `json:"valign,omitempty"` // top | middle | bottom
	Wrap          *bool      `json:"wrap,omitempty"`
	ShrinkToFit   *bool      `json:"shrinkToFit,omitempty"`
	LineHeight    float64    `json:"lineHeight,omitempty"`
	Padding       *Padding   `json:"padding,omitempty"`
	Border        *BorderSet `json:"border,omitempty"`
	Format        string     `json:"format,omitempty"`
}

type Padding struct {
	Top    float64 `json:"top"`
	Right  float64 `json:"right"`
	Bottom float64 `json:"bottom"`
	Left   float64 `json:"left"`
}

type BorderSet struct {
	All    *BorderSide `json:"all,omitempty"`
	Top    *BorderSide `json:"top,omitempty"`
	Right  *BorderSide `json:"right,omitempty"`
	Bottom *BorderSide `json:"bottom,omitempty"`
	Left   *BorderSide `json:"left,omitempty"`
}

type BorderSide struct {
	Width float64 `json:"width"`           // mm
	Color string  `json:"color,omitempty"` // #RRGGBB
	Style string  `json:"style,omitempty"` // solid | dashed | double
}

// ResolvedStyle is a flattened, concrete style ready for layout & rendering.
type ResolvedStyle struct {
	FontFamily    string
	FontSize      float64
	Bold          bool
	Italic        bool
	Underline     bool
	Strikethrough bool
	Color         string
	BgColor       string
	Align         string
	Valign        string
	Wrap          bool
	ShrinkToFit   bool
	LineHeight    float64
	Padding       Padding
	BorderTop     *BorderSide
	BorderRight   *BorderSide
	BorderBottom  *BorderSide
	BorderLeft    *BorderSide
	Format        string
}

func DefaultResolvedStyle() ResolvedStyle {
	return ResolvedStyle{
		FontFamily: "NotoSansSC",
		FontSize:   9.5,
		Color:      "#0F172A",
		Align:      "left",
		Valign:     "middle",
		Wrap:       true,
		LineHeight: 1.35,
		Padding:    Padding{Top: 1.0, Right: 1.2, Bottom: 1.0, Left: 1.2},
	}
}

// ResolveStyle merges named styles (including single/multi-hop extends) and inline overrides.
func ResolveStyle(styles map[string]Style, styleRef string, inline *Style) ResolvedStyle {
	res := DefaultResolvedStyle()
	if styleRef != "" && styles != nil {
		chain := collectStyleChain(styles, styleRef, map[string]bool{})
		for _, s := range chain {
			applyStyle(&res, s)
		}
	}
	if inline != nil {
		applyStyle(&res, *inline)
	}
	return res
}

func collectStyleChain(styles map[string]Style, name string, seen map[string]bool) []Style {
	if seen[name] {
		return nil
	}
	s, ok := styles[name]
	if !ok {
		return nil
	}
	seen[name] = true
	var out []Style
	if s.Extends != "" {
		out = append(out, collectStyleChain(styles, s.Extends, seen)...)
	}
	out = append(out, s)
	return out
}

func ApplyStyleOverlay(base ResolvedStyle, overlay Style) ResolvedStyle {
	res := base
	applyStyle(&res, overlay)
	return res
}

func applyStyle(res *ResolvedStyle, s Style) {
	if s.FontFamily != "" {
		res.FontFamily = s.FontFamily
	}
	if s.FontSize > 0 {
		res.FontSize = s.FontSize
	}
	if s.Bold != nil {
		res.Bold = *s.Bold
	}
	if s.Italic != nil {
		res.Italic = *s.Italic
	}
	if s.Underline != nil {
		res.Underline = *s.Underline
	}
	if s.Strikethrough != nil {
		res.Strikethrough = *s.Strikethrough
	}
	if s.Color != "" {
		res.Color = s.Color
	}
	if s.BgColor != "" {
		res.BgColor = s.BgColor
	}
	if s.Align != "" {
		res.Align = s.Align
	}
	if s.Valign != "" {
		res.Valign = s.Valign
	}
	if s.Wrap != nil {
		res.Wrap = *s.Wrap
	}
	if s.ShrinkToFit != nil {
		res.ShrinkToFit = *s.ShrinkToFit
	}
	if s.LineHeight > 0 {
		res.LineHeight = s.LineHeight
	}
	if s.Padding != nil {
		res.Padding = *s.Padding
	}
	if s.Border != nil {
		if s.Border.All != nil {
			b := cloneBorder(s.Border.All)
			res.BorderTop = b
			res.BorderRight = cloneBorder(s.Border.All)
			res.BorderBottom = cloneBorder(s.Border.All)
			res.BorderLeft = cloneBorder(s.Border.All)
		}
		if s.Border.Top != nil {
			res.BorderTop = cloneBorder(s.Border.Top)
		}
		if s.Border.Right != nil {
			res.BorderRight = cloneBorder(s.Border.Right)
		}
		if s.Border.Bottom != nil {
			res.BorderBottom = cloneBorder(s.Border.Bottom)
		}
		if s.Border.Left != nil {
			res.BorderLeft = cloneBorder(s.Border.Left)
		}
	}
	if s.Format != "" {
		res.Format = s.Format
	}
}

func cloneBorder(b *BorderSide) *BorderSide {
	if b == nil {
		return nil
	}
	cp := *b
	if cp.Color == "" {
		cp.Color = "#334155"
	}
	if cp.Style == "" {
		cp.Style = "solid"
	}
	return &cp
}

// GridDef describes Chinese-style cell-expansion grid reports.
type GridDef struct {
	Columns    []ColumnDef    `json:"columns"`
	Rows       []RowDef       `json:"rows"`
	Pagination PaginationDef  `json:"pagination,omitempty"`
	Cells      []GridCellDef  `json:"cells"`
}

type ColumnDef struct {
	WidthMm float64 `json:"widthMm"`
}

type BandType string

const (
	BandReportHeader BandType = "reportHeader"
	BandPageHeader   BandType = "pageHeader"
	BandDetail       BandType = "detail"
	BandPageFooter   BandType = "pageFooter"
	BandReportFooter BandType = "reportFooter"
)

type RowDef struct {
	HeightMm   float64  `json:"heightMm"`
	Band       BandType `json:"band,omitempty"` // defaults to detail
	AutoHeight bool     `json:"autoHeight,omitempty"`
}

type PaginationDef struct {
	FixedDetailRowsPerPage     int    `json:"fixedDetailRowsPerPage,omitempty"`
	PadBlankRows               bool   `json:"padBlankRows,omitempty"`
	BlankRowTemplateRow        int    `json:"blankRowTemplateRow,omitempty"`
	RepeatHorizontalHeaderCols int    `json:"repeatHorizontalHeaderCols,omitempty"`
	PageBreakAfterGroupCell    string `json:"pageBreakAfterGroupCell,omitempty"`
}

type ExpandDir string

const (
	ExpandNone  ExpandDir = "none"
	ExpandDown  ExpandDir = "down"
	ExpandRight ExpandDir = "right"
)

type CellKind string

const (
	CellText     CellKind = "text"
	CellField    CellKind = "field"
	CellFormula  CellKind = "formula"
	CellDiagonal CellKind = "diagonal"
	CellImage    CellKind = "image"
	CellBarcode  CellKind = "barcode"
	CellQRCode   CellKind = "qrcode"
	CellChart    CellKind = "chart"
)

type GridCellDef struct {
	Row               int                `json:"row"`
	Col               int                `json:"col"`
	RowSpan           int                `json:"rowSpan,omitempty"`
	ColSpan           int                `json:"colSpan,omitempty"`
	Kind              CellKind           `json:"kind"`
	Value             string             `json:"value,omitempty"`
	Formula           string             `json:"formula,omitempty"`
	Binding           *FieldBinding      `json:"binding,omitempty"`
	Diagonal          *DiagonalDef       `json:"diagonal,omitempty"`
	Image             *ImageSpec         `json:"image,omitempty"`
	Barcode           *BarcodeSpec       `json:"barcode,omitempty"`
	QRCode            *QRCodeSpec        `json:"qrcode,omitempty"`
	Chart             *ChartSpec         `json:"chart,omitempty"`
	Expand            ExpandDir          `json:"expand,omitempty"`     // none | down | right
	LeftParent        string             `json:"leftParent,omitempty"` // auto | none | A1 ref
	TopParent         string             `json:"topParent,omitempty"`  // auto | none | A1 ref
	MergeSameValue    bool               `json:"mergeSameValue,omitempty"`
	EmptyValue        string             `json:"emptyValue,omitempty"`
	StyleRef          string             `json:"styleRef,omitempty"`
	Style             *Style             `json:"style,omitempty"`
	ConditionalStyles []ConditionalStyle `json:"conditionalStyles,omitempty"`
}

type FieldBinding struct {
	Dataset   string     `json:"dataset"`
	Field     string     `json:"field"`
	Mode      string     `json:"mode,omitempty"`      // list | group | summary
	SummaryOp string     `json:"summaryOp,omitempty"` // sum | avg | count | min | max | first
	Sort      []SortSpec `json:"sort,omitempty"`
	Filter    string     `json:"filter,omitempty"`
}

type SortSpec struct {
	Field string `json:"field"`
	Dir   string `json:"dir,omitempty"` // asc | desc
}

type DiagonalDef struct {
	Titles    []string `json:"titles"`              // 2 or 3 titles
	Direction string   `json:"direction,omitempty"` // topLeftToBottomRight
}

type ImageSpec struct {
	AssetID string  `json:"assetId,omitempty"`
	DataURI string  `json:"dataUri,omitempty"`
	Fit     string  `json:"fit,omitempty"` // contain | cover | stretch
	Opacity float64 `json:"opacity,omitempty"`
}

type BarcodeSpec struct {
	Format   string `json:"format"` // code128 | ean13 | code39
	Value    string `json:"value"`  // static or ${expr}
	ShowText bool   `json:"showText,omitempty"`
}

type QRCodeSpec struct {
	Value   string `json:"value"` // static or ${expr}
	ECLevel string `json:"ecLevel,omitempty"`
}

type ChartSpec struct {
	Type       string `json:"type"` // bar | line
	Dataset    string `json:"dataset"`
	LabelField string `json:"labelField"`
	ValueField string `json:"valueField"`
	Title      string `json:"title,omitempty"`
	Color      string `json:"color,omitempty"`
	// Filter and Sort select and order the rows like a field binding's filter/sort; points keep
	// the first-seen order of their labels after sorting. Rows are also limited to the chart
	// cell's parent instance when the parent expands the same dataset.
	Filter string     `json:"filter,omitempty"`
	Sort   []SortSpec `json:"sort,omitempty"`
}

type ConditionalStyle struct {
	When  string `json:"when"`
	Style Style  `json:"style"`
}

// FormDef describes millimeter-precision pre-printed form / label printing (套打).
type FormDef struct {
	Background *FormBackground `json:"background,omitempty"`
	Elements   []FormElement   `json:"elements"`
}

type FormBackground struct {
	AssetID         string  `json:"assetId,omitempty"`
	DataURI         string  `json:"dataUri,omitempty"`
	Opacity         float64 `json:"opacity,omitempty"`
	PrintBackground bool    `json:"printBackground,omitempty"`
	OffsetXMm       float64 `json:"offsetXMm,omitempty"`
	OffsetYMm       float64 `json:"offsetYMm,omitempty"`
	WidthMm         float64 `json:"widthMm,omitempty"`
	HeightMm        float64 `json:"heightMm,omitempty"`
}

type FormElement struct {
	ID                string         `json:"id"`
	Kind              string         `json:"kind"` // text | line | rect | barcode | qrcode | image | table
	XMm               float64        `json:"xMm"`
	YMm               float64        `json:"yMm"`
	WidthMm           float64        `json:"widthMm"`
	HeightMm          float64        `json:"heightMm"`
	Rotation          float64        `json:"rotation,omitempty"`
	ZIndex            int            `json:"zIndex,omitempty"`
	RepeatOnEveryPage *bool          `json:"repeatOnEveryPage,omitempty"`
	VisibleWhen       string         `json:"visibleWhen,omitempty"`
	Value             string         `json:"value,omitempty"`
	StyleRef          string         `json:"styleRef,omitempty"`
	Style             *Style         `json:"style,omitempty"`
	// Line / Rect
	LineWidthMm    float64 `json:"lineWidthMm,omitempty"`
	LineStyle      string  `json:"lineStyle,omitempty"` // solid | dashed
	StrokeColor    string  `json:"strokeColor,omitempty"`
	FillColor      string  `json:"fillColor,omitempty"`
	BorderRadiusMm float64 `json:"borderRadiusMm,omitempty"`
	// Barcode / QR
	BarcodeFormat string `json:"barcodeFormat,omitempty"`
	ShowText      bool   `json:"showText,omitempty"`
	ECLevel       string `json:"ecLevel,omitempty"`
	// Image
	AssetID string  `json:"assetId,omitempty"`
	DataURI string  `json:"dataUri,omitempty"`
	Opacity float64 `json:"opacity,omitempty"`
	Fit     string  `json:"fit,omitempty"`
	// Inline Table (明细子表)
	Dataset          string            `json:"dataset,omitempty"`
	ShowHeader       bool              `json:"showHeader,omitempty"`
	HeaderHeightMm   float64           `json:"headerHeightMm,omitempty"`
	HeaderStyle      *Style            `json:"headerStyle,omitempty"`
	RowHeightMm      float64           `json:"rowHeightMm,omitempty"`
	MaxRowsPerPage   int               `json:"maxRowsPerPage,omitempty"`
	PadBlankRows     bool              `json:"padBlankRows,omitempty"`
	OverflowBehavior string            `json:"overflowBehavior,omitempty"` // paginate | grow
	Columns          []FormTableColumn `json:"columns,omitempty"`
}

type FormTableColumn struct {
	Title   string  `json:"title,omitempty"`
	WidthMm float64 `json:"widthMm"`
	Value   string  `json:"value"`
	Style   *Style  `json:"style,omitempty"`
}

// Parse decodes raw JSON into Template with defaults normalized.
func Parse(raw []byte) (*Template, error) {
	var tpl Template
	dec := json.NewDecoder(strings.NewReader(string(raw)))
	dec.UseNumber()
	if err := dec.Decode(&tpl); err != nil {
		return nil, &ValidationError{
			Code:    "inkgrid.schema.invalid_json",
			Message: "模板 JSON 解析失败: " + err.Error(),
		}
	}
	tpl.Normalize()
	return &tpl, nil
}

// Normalize fills default fields deterministically.
func (t *Template) Normalize() {
	if t.SchemaVersion == "" {
		t.SchemaVersion = CurrentSchemaVersion
	}
	if t.PageSetup.Paper == "" {
		t.PageSetup.Paper = PaperA4
	}
	if t.PageSetup.Paper != PaperCustom {
		if w, h, cont, ok := PaperDimensions(t.PageSetup.Paper); ok {
			if t.PageSetup.WidthMm <= 0 {
				t.PageSetup.WidthMm = w
			}
			if t.PageSetup.HeightMm <= 0 {
				t.PageSetup.HeightMm = h
			}
			if cont && !t.PageSetup.Continuous {
				t.PageSetup.Continuous = true
			}
		}
	}
	if t.PageSetup.Orientation == "" {
		t.PageSetup.Orientation = "portrait"
	}
	if t.PageSetup.Orientation == "landscape" && t.PageSetup.WidthMm < t.PageSetup.HeightMm {
		t.PageSetup.WidthMm, t.PageSetup.HeightMm = t.PageSetup.HeightMm, t.PageSetup.WidthMm
	}
	if t.Grid != nil {
		for i := range t.Grid.Rows {
			if t.Grid.Rows[i].Band == "" {
				t.Grid.Rows[i].Band = BandDetail
			}
			if t.Grid.Rows[i].HeightMm <= 0 {
				t.Grid.Rows[i].HeightMm = 7.5
			}
		}
		for i := range t.Grid.Columns {
			if t.Grid.Columns[i].WidthMm <= 0 {
				t.Grid.Columns[i].WidthMm = 22
			}
		}
		for i := range t.Grid.Cells {
			c := &t.Grid.Cells[i]
			if c.RowSpan <= 0 {
				c.RowSpan = 1
			}
			if c.ColSpan <= 0 {
				c.ColSpan = 1
			}
			if c.Kind == "" {
				if c.Formula != "" {
					c.Kind = CellFormula
				} else if c.Binding != nil {
					c.Kind = CellField
				} else {
					c.Kind = CellText
				}
			}
			if c.Expand == "" {
				c.Expand = ExpandNone
			}
			c.LeftParent = normalizeParentRef(c.LeftParent)
			c.TopParent = normalizeParentRef(c.TopParent)
		}
		t.Grid.Pagination.PageBreakAfterGroupCell = strings.ToUpper(strings.TrimSpace(t.Grid.Pagination.PageBreakAfterGroupCell))
	}
}

// normalizeParentRef canonicalizes a leftParent/topParent value: "" and any-case "auto" -> "auto",
// any-case "none" -> "none", A1 references trimmed and upper-cased ("  b3" -> "B3").
func normalizeParentRef(ref string) string {
	ref = strings.TrimSpace(ref)
	switch {
	case ref == "" || strings.EqualFold(ref, "auto"):
		return "auto"
	case strings.EqualFold(ref, "none"):
		return "none"
	}
	return strings.ToUpper(ref)
}

// A1 limits match the Excel sheet size (XFD1048576); larger references are rejected instead of overflowing.
const (
	MaxA1Col = 16384
	MaxA1Row = 1048576
)

// CoordToA1 converts 0-indexed (row, col) to Excel-style A1 coordinate (e.g. (2, 1) -> "B3").
func CoordToA1(row, col int) string {
	var colStr strings.Builder
	c := col + 1
	for c > 0 {
		rem := (c - 1) % 26
		colStr.WriteByte(byte('A' + rem))
		c = (c - 1) / 26
	}
	s := colStr.String()
	// reverse
	b := []byte(s)
	for i, j := 0, len(b)-1; i < j; i, j = i+1, j-1 {
		b[i], b[j] = b[j], b[i]
	}
	return string(b) + itoa(row+1)
}

// ParseA1 parses an A1 reference like "B3", "aa12" or "XFD1048576" into 0-indexed (row, col).
func ParseA1(ref string) (row int, col int, ok bool) {
	ref = strings.ToUpper(strings.TrimSpace(ref))
	if len(ref) < 2 {
		return 0, 0, false
	}
	i := 0
	for i < len(ref) && ref[i] >= 'A' && ref[i] <= 'Z' {
		col = col*26 + int(ref[i]-'A'+1)
		if col > MaxA1Col {
			return 0, 0, false
		}
		i++
	}
	if i == 0 || i >= len(ref) {
		return 0, 0, false
	}
	col--
	r := 0
	for i < len(ref) {
		if ref[i] < '0' || ref[i] > '9' {
			return 0, 0, false
		}
		r = r*10 + int(ref[i]-'0')
		if r > MaxA1Row {
			return 0, 0, false
		}
		i++
	}
	if r <= 0 {
		return 0, 0, false
	}
	return r - 1, col, true
}

func itoa(n int) string {
	if n == 0 {
		return "0"
	}
	var buf [20]byte
	i := len(buf)
	for n > 0 {
		i--
		buf[i] = byte('0' + n%10)
		n /= 10
	}
	return string(buf[i:])
}
