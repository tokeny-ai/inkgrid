package layout

import "math"

// PtPerMM is the exact typographic conversion factor (72 pt = 1 inch = 25.4 mm).
const PtPerMM = 72.0 / 25.4

func MMToPt(mm float64) float64 {
	return mm * PtPerMM
}

func PtToMM(pt float64) float64 {
	return pt / PtPerMM
}

// Quantize rounds millimeter values to 0.01 mm for deterministic IR and zero drift.
func Quantize(mm float64) float64 {
	return math.Round(mm*100) / 100
}

// LayoutDocument is the single source of truth (R2) consumed by Web Canvas/SVG, Pure-Go PDF, and SVG renderers.
type LayoutDocument struct {
	SchemaVersion string       `json:"schemaVersion"`
	Title         string       `json:"title"`
	Pages         []LayoutPage `json:"pages"`
	FontsUsed     []string     `json:"fontsUsed"`
	Stats         RenderStats  `json:"stats"`
}

type RenderStats struct {
	DurationMs   int64 `json:"durationMs"`
	TotalPages   int   `json:"totalPages"`
	ExpandedRows int   `json:"expandedRows,omitempty"`
	ExpandedCols int   `json:"expandedCols,omitempty"`
}

type LayoutPage struct {
	PageNumber int          `json:"pageNumber"` // 1-indexed
	TotalPages int          `json:"totalPages"`
	WidthMm    float64      `json:"widthMm"`
	HeightMm   float64      `json:"heightMm"`
	Background *PageBg      `json:"background,omitempty"`
	Watermark  *WatermarkOp `json:"watermark,omitempty"`
	Ops        []DrawOp     `json:"ops"`
}

type PageBg struct {
	AssetID         string  `json:"assetId,omitempty"`
	DataURI         string  `json:"dataUri,omitempty"`
	Opacity         float64 `json:"opacity"`
	PrintBackground bool    `json:"printBackground"`
	XMm             float64 `json:"xMm"`
	YMm             float64 `json:"yMm"`
	WidthMm         float64 `json:"widthMm"`
	HeightMm        float64 `json:"heightMm"`
}

type WatermarkOp struct {
	Text       string  `json:"text"`
	FontFamily string  `json:"fontFamily"`
	FontSizePt float64 `json:"fontSizePt"`
	Color      string  `json:"color"`
	Opacity    float64 `json:"opacity"`
	Angle      float64 `json:"angle"`
}

type OpKind string

const (
	OpRect    OpKind = "rect"
	OpLine    OpKind = "line"
	OpText    OpKind = "text"
	OpImage   OpKind = "image"
	OpBarcode OpKind = "barcode"
	OpQRCode  OpKind = "qrcode"
)

// DrawOp represents an atomic, physically positioned drawing primitive in mm coordinates.
type DrawOp struct {
	Kind          OpKind     `json:"kind"`
	ZIndex        int        `json:"zIndex,omitempty"`
	X             float64    `json:"x"`
	Y             float64    `json:"y"`
	W             float64    `json:"w,omitempty"`
	H             float64    `json:"h,omitempty"`
	// Line endpoints
	X2 float64 `json:"x2,omitempty"`
	Y2 float64 `json:"y2,omitempty"`
	// Visual stroke/fill
	FillColor     string  `json:"fillColor,omitempty"`
	StrokeColor   string  `json:"strokeColor,omitempty"`
	StrokeWidth   float64 `json:"strokeWidth,omitempty"` // mm
	LineStyle     string  `json:"lineStyle,omitempty"`   // solid | dashed | double
	Radius        float64 `json:"radius,omitempty"`      // mm
	Opacity       float64 `json:"opacity,omitempty"`
	Rotation      float64 `json:"rotation,omitempty"`
	// Text
	FontFamily    string     `json:"fontFamily,omitempty"`
	FontSizePt    float64    `json:"fontSizePt,omitempty"`
	Bold          bool       `json:"bold,omitempty"`
	Italic        bool       `json:"italic,omitempty"`
	Underline     bool       `json:"underline,omitempty"`
	Strikethrough bool       `json:"strikethrough,omitempty"`
	Color         string     `json:"color,omitempty"`
	Align         string     `json:"align,omitempty"`
	Valign        string     `json:"valign,omitempty"`
	Lines         []TextLine `json:"lines,omitempty"`
	// Image
	AssetID string `json:"assetId,omitempty"`
	DataURI string `json:"dataUri,omitempty"`
	Fit     string `json:"fit,omitempty"`
	// Barcode / QRCode
	Format   string `json:"format,omitempty"`
	Content  string `json:"content,omitempty"`
	ShowText bool   `json:"showText,omitempty"`
	ECLevel  string `json:"ecLevel,omitempty"`
}

// TextLine holds a single pre-wrapped line of text measured using authoritative TTF metrics.
type TextLine struct {
	Text    string  `json:"text"`
	OffsetX float64 `json:"offsetX"` // relative to op.X (mm)
	OffsetY float64 `json:"offsetY"` // relative to op.Y (mm), top of the glyph em box (line box top + half-leading)
	WidthMm float64 `json:"widthMm"`
}
