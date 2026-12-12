package font

import (
	"encoding/binary"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"unicode"

	xfont "golang.org/x/image/font"
	"golang.org/x/image/font/sfnt"
	"golang.org/x/image/math/fixed"

	"github.com/tokeny-ai/inkgrid/pkg/layout"
)

const DefaultFontFamily = "NotoSansSC"

type FontEntry struct {
	Family   string
	Path     string
	Data     []byte
	sfntFont *sfnt.Font
	units    fixed.Int26_6
	mu       sync.RWMutex
	advCache map[rune]float64 // normalized advance width in em units
	ascentEm float64          // baseline below the em box top, in em
}

type Registry struct {
	mu    sync.RWMutex
	fonts map[string]*FontEntry
	order []string
}

var (
	defaultRegOnce sync.Once
	defaultReg     *Registry
)

// Default returns the process-wide font registry with auto-discovered CJK TTF fonts.
// INKGRID_FONT_DIR, when set, is searched before the system font locations.
func Default() *Registry {
	defaultRegOnce.Do(func() {
		r := NewRegistry()
		r.AutoDiscover(os.Getenv("INKGRID_FONT_DIR"))
		defaultReg = r
	})
	return defaultReg
}

func NewRegistry() *Registry {
	return &Registry{fonts: make(map[string]*FontEntry)}
}

// RegisterBytes registers a TrueType font (or unpacks the first TrueType face from a .ttc
// collection) from memory, verifying compatibility with both sfnt metrics and gopdf subsetting.
func (r *Registry) RegisterBytes(family string, data []byte, path string) error {
	ttfData, err := normalizeTTFBytes(data)
	if err != nil {
		return fmt.Errorf("validate font %s: %w", family, err)
	}
	f, err := sfnt.Parse(ttfData)
	if err != nil {
		return fmt.Errorf("parse font %s: %w", family, err)
	}
	entry := &FontEntry{
		Family:   family,
		Path:     path,
		Data:     ttfData,
		sfntFont: f,
		units:    fixed.Int26_6(f.UnitsPerEm()),
		advCache: make(map[rune]float64, 512),
		ascentEm: ascentEm(f, ttfData),
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	if _, exists := r.fonts[family]; !exists {
		r.order = append(r.order, family)
	}
	r.fonts[family] = entry
	return nil
}

// RegisterFile loads a TTF file from disk.
func (r *Registry) RegisterFile(family, path string) error {
	data, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	return r.RegisterBytes(family, data, path)
}

// fallbackAscentEm is the typical CJK typographic ascender, used when no font is available.
const fallbackAscentEm = 0.88

// AscentEm returns how far the baseline sits below the top of the em box, in em: the OS/2
// typographic ascender, which is what gopdf uses to place PDF text. Renderers drawing a TextLine
// put the baseline at OffsetY + AscentEm × font size so all outputs agree.
func (f *FontEntry) AscentEm() float64 {
	if f == nil || f.ascentEm <= 0 {
		return fallbackAscentEm
	}
	return f.ascentEm
}

func ascentEm(f *sfnt.Font, data []byte) float64 {
	upem := float64(f.UnitsPerEm())
	if upem <= 0 {
		return fallbackAscentEm
	}
	if asc, ok := typoAscender(data); ok && asc > 0 {
		return float64(asc) / upem
	}
	var buf sfnt.Buffer
	if m, err := f.Metrics(&buf, fixed.I(int(upem)), xfont.HintingNone); err == nil && m.Ascent > 0 {
		return float64(m.Ascent) / 64 / upem
	}
	return fallbackAscentEm
}

// typoAscender reads sTypoAscender from the OS/2 table of a TrueType/OpenType font.
func typoAscender(data []byte) (int, bool) {
	if len(data) < 12 {
		return 0, false
	}
	n := int(binary.BigEndian.Uint16(data[4:]))
	for i := range n {
		rec := 12 + 16*i
		if rec+16 > len(data) {
			break
		}
		if string(data[rec:rec+4]) != "OS/2" {
			continue
		}
		off := int(binary.BigEndian.Uint32(data[rec+8:]))
		if off < 0 || off+70 > len(data) {
			return 0, false
		}
		return int(int16(binary.BigEndian.Uint16(data[off+68:]))), true
	}
	return 0, false
}

// AutoDiscover locates TrueType CJK fonts (.ttf or unpacked .ttc) compatible with gopdf UTF-8
// subsetting. extraDir (optional) is searched first; then bundled/data font directories, the
// Windows fonts directory (%WINDIR% / %SystemRoot%), and common Linux/Alpine/Debian/RHEL/macOS
// locations. CFF OpenType ("OTTO") files are automatically skipped, and if no host/container CJK
// TrueType font is present, the built-in SIL OFL NotoSansSC subset is registered so PDF/raster
// rendering never loses text in minimal containers.
func (r *Registry) AutoDiscover(extraDir string) {
	winFonts := windowsFontsDir()
	candidates := []struct {
		family string
		local  []string // file names looked up in extraDir
		paths  []string
	}{
		{
			family: DefaultFontFamily,
			local: []string{
				"NotoSansSC-Regular.ttf",
				"NotoSansSC.ttf",
				"wqy-zenhei.ttc",
				"wqy-microhei.ttc",
			},
			paths: []string{
				"assets/fonts/NotoSansSC-Regular.ttf",
				"data/fonts/NotoSansSC-Regular.ttf",
				join(winFonts, "Deng.ttf"),
				join(winFonts, "msyh.ttc"),
				join(winFonts, "simhei.ttf"),
				join(winFonts, "simsun.ttc"),
				"/usr/share/fonts/truetype/noto/NotoSansSC-Regular.ttf",
				"/usr/share/fonts/noto/NotoSansSC-Regular.ttf",
				"/usr/share/fonts/wqy-zenhei/wqy-zenhei.ttc",
				"/usr/share/fonts/wenquanyi/wqy-zenhei/wqy-zenhei.ttc",
				"/usr/share/fonts/truetype/wqy/wqy-zenhei.ttc",
				"/usr/share/fonts/truetype/wqy/wqy-microhei.ttc",
				"/usr/share/fonts/wqy-microhei/wqy-microhei.ttc",
				"/usr/share/fonts/wenquanyi/wqy-microhei/wqy-microhei.ttc",
				"/usr/share/fonts/truetype/arphic/uming.ttc",
				"/usr/share/fonts/truetype/arphic-gbsn00lp/gbsn00lp.ttf",
				"/System/Library/Fonts/STHeiti Light.ttc",
				"/System/Library/Fonts/STHeiti Medium.ttc",
				"/System/Library/Fonts/Supplemental/Songti.ttc",
				"/System/Library/Fonts/Supplemental/Arial Unicode.ttf",
				"/Library/Fonts/Arial Unicode.ttf",
			},
		},
		{
			family: "SimHei",
			local:  []string{"simhei.ttf", "wqy-zenhei.ttc"},
			paths: []string{
				join(winFonts, "simhei.ttf"),
				"/usr/share/fonts/wqy-zenhei/wqy-zenhei.ttc",
				"/usr/share/fonts/wenquanyi/wqy-zenhei/wqy-zenhei.ttc",
				"/usr/share/fonts/truetype/wqy/wqy-zenhei.ttc",
			},
		},
		{
			family: "SimSun",
			local:  []string{"simsun.ttc", "simsun.ttf"},
			paths: []string{
				join(winFonts, "simsun.ttc"),
				"/usr/share/fonts/truetype/arphic/uming.ttc",
			},
		},
		{family: "MicrosoftYaHei", local: []string{"msyh.ttc", "msyh.ttf"}, paths: []string{join(winFonts, "msyh.ttc")}},
		{family: "FangSong", local: []string{"simfang.ttf"}, paths: []string{join(winFonts, "simfang.ttf")}},
		{
			family: "KaiTi",
			local:  []string{"simkai.ttf"},
			paths: []string{
				join(winFonts, "simkai.ttf"),
				"/usr/share/fonts/truetype/arphic/ukai.ttc",
			},
		},
	}

	for _, c := range candidates {
		paths := c.paths
		if extraDir != "" {
			local := make([]string, 0, len(c.local)+len(c.paths))
			for _, name := range c.local {
				local = append(local, filepath.Join(extraDir, name))
			}
			paths = append(local, c.paths...)
		}
		for _, p := range paths {
			if p == "" {
				continue
			}
			if _, err := os.Stat(p); err == nil {
				if err := r.registerCandidateFile(c.family, p); err == nil {
					break
				}
			}
		}
	}

	// Discover any custom .ttf/.ttc files dropped into INKGRID_FONT_DIR, data/fonts, or assets/fonts.
	for _, dir := range []string{extraDir, "data/fonts", "assets/fonts"} {
		r.discoverDir(dir)
	}

	// Guaranteed zero-dependency CJK TrueType fallback for minimal containers / bare Linux hosts.
	if !r.Has(DefaultFontFamily) {
		_ = r.RegisterEmbeddedFallback()
	}
}

// hasBasicASCII checks that a candidate font actually defines digits, Latin letters, and common
// ASCII punctuation; CJK-only fallback fonts such as Android's DroidSansFallbackFull.ttf omit all
// ASCII glyphs and would drop numbers/English/slashes/parentheses if used as a standalone PDF font.
func (f *FontEntry) hasBasicASCII() bool {
	if f == nil {
		return false
	}
	for _, ch := range "09AZaz/%()." {
		if !f.HasGlyph(ch) {
			return false
		}
	}
	return true
}

func (r *Registry) registerCandidateFile(family, path string) error {
	data, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	ttfData, err := normalizeTTFBytes(data)
	if err != nil {
		return err
	}
	parsed, err := sfnt.Parse(ttfData)
	if err != nil {
		return err
	}
	probe := &FontEntry{sfntFont: parsed}
	if !probe.hasBasicASCII() {
		return fmt.Errorf("font %s lacks basic ASCII digits/letters/punctuation", path)
	}
	return r.RegisterBytes(family, ttfData, path)
}

func (r *Registry) discoverDir(dir string) {
	if strings.TrimSpace(dir) == "" {
		return
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		return
	}
	for _, e := range entries {
		if e.IsDir() {
			continue
		}
		ext := strings.ToLower(filepath.Ext(e.Name()))
		if ext != ".ttf" && ext != ".ttc" {
			continue
		}
		stem := strings.TrimSuffix(e.Name(), filepath.Ext(e.Name()))
		if stem == "" {
			continue
		}
		full := filepath.Join(dir, e.Name())
		if !r.Has(stem) {
			_ = r.registerCandidateFile(stem, full)
		}
		if !r.Has(DefaultFontFamily) {
			if fe := r.fonts[stem]; fe != nil && fe.hasBasicASCII() && fe.HasGlyph('中') {
				_ = r.RegisterBytes(DefaultFontFamily, fe.Data, full)
			}
		}
	}
}

// windowsFontsDir returns the system fonts directory on Windows, or "" elsewhere.
func windowsFontsDir() string {
	if runtime.GOOS != "windows" {
		return ""
	}
	dir := os.Getenv("WINDIR")
	if dir == "" {
		dir = os.Getenv("SystemRoot")
	}
	if dir == "" {
		dir = `C:\Windows`
	}
	return filepath.Join(dir, "Fonts")
}

func join(dir, name string) string {
	if dir == "" {
		return ""
	}
	return filepath.Join(dir, name)
}

// Has reports whether an exact family name is registered (without falling back to DefaultFontFamily).
func (r *Registry) Has(family string) bool {
	r.mu.RLock()
	defer r.mu.RUnlock()
	_, ok := r.fonts[family]
	return ok
}

// HasGlyph reports whether the font defines a non-.notdef glyph for ch.
func (f *FontEntry) HasGlyph(ch rune) bool {
	if f == nil || f.sfntFont == nil {
		return false
	}
	var buf sfnt.Buffer
	gi, err := f.sfntFont.GlyphIndex(&buf, ch)
	return err == nil && gi != 0
}

func (r *Registry) Get(family string) *FontEntry {
	r.mu.RLock()
	defer r.mu.RUnlock()
	if f, ok := r.fonts[family]; ok {
		return f
	}
	if f, ok := r.fonts[DefaultFontFamily]; ok {
		return f
	}
	if len(r.order) > 0 {
		return r.fonts[r.order[0]]
	}
	return nil
}

func (r *Registry) List() []string {
	r.mu.RLock()
	defer r.mu.RUnlock()
	return append([]string(nil), r.order...)
}

// MeasureRuneMm measures a single rune advance width in physical millimeters at fontSizePt.
func (f *FontEntry) MeasureRuneMm(r rune, fontSizePt float64) float64 {
	if f == nil {
		// Deterministic fallback when no TTF is registered
		em := 0.55
		if isWideRune(r) {
			em = 1.0
		}
		return em * layout.PtToMM(fontSizePt)
	}
	f.mu.RLock()
	em, ok := f.advCache[r]
	f.mu.RUnlock()
	if !ok {
		var buf sfnt.Buffer
		gi, err := f.sfntFont.GlyphIndex(&buf, r)
		if err != nil || gi == 0 {
			em = 0.55
			if isWideRune(r) {
				em = 1.0
			}
		} else {
			adv, err := f.sfntFont.GlyphAdvance(&buf, gi, f.units, 0)
			if err != nil {
				em = 1.0
			} else {
				em = float64(adv) / float64(f.units)
			}
		}
		f.mu.Lock()
		f.advCache[r] = em
		f.mu.Unlock()
	}
	return em * layout.PtToMM(fontSizePt)
}

func (f *FontEntry) MeasureStringMm(s string, fontSizePt float64) float64 {
	total := 0.0
	for _, r := range s {
		total += f.MeasureRuneMm(r, fontSizePt)
	}
	return total
}

func isWideRune(r rune) bool {
	return r > 0x2E7F
}

// Chinese punctuation prohibition rules (避头尾)
func isNoLineStart(r rune) bool {
	switch r {
	case '，', '。', '！', '？', '；', '：', '、', '）', '》', '】', '”', '’', ',', '.', '!', '?', ';', ':', ')', ']', '%':
		return true
	}
	return false
}

func isNoLineEnd(r rune) bool {
	switch r {
	case '（', '《', '【', '“', '‘', '(', '[':
		return true
	}
	return false
}

// minShrinkPt is the smallest font size shrinkToFit may reduce text to.
const minShrinkPt = 5.0

// WrapText performs authoritative CJK-aware line wrapping and alignment in mm coordinates.
// Returns wrapped TextLines, effective fontSizePt (may shrink if shrinkToFit), and total text block
// heightMm (line count × line step, used for row auto-height).
//
// Each TextLine.OffsetY is the top of the line's em box: the line's half-leading is distributed
// around the glyphs (CSS line-height semantics), so a renderer drawing a glyph box of fontSizePt at
// OffsetY gets text that is truly centred for valign "middle" and flush for "top"/"bottom".
// shrinkToFit reduces the size (down to 5pt) until the text fits the box: every line must fit
// boxWidthMm, and with boxHeightMm > 0 the wrapped block must also fit boxHeightMm.
func WrapText(
	reg *Registry,
	family string,
	text string,
	fontSizePt float64,
	lineHeight float64,
	boxWidthMm float64,
	boxHeightMm float64,
	wrap bool,
	shrinkToFit bool,
	align string,
	valign string,
) ([]layout.TextLine, float64, float64) {
	if text == "" {
		return nil, fontSizePt, 0
	}
	if lineHeight <= 0 {
		lineHeight = 1.35
	}
	if boxWidthMm < 1 {
		boxWidthMm = 1
	}
	fe := reg.Get(family)
	paragraphs := strings.Split(strings.ReplaceAll(text, "\r\n", "\n"), "\n")

	effSize := fontSizePt
	rawLines, lineWidths := breakLines(fe, paragraphs, effSize, boxWidthMm, wrap)
	fits := func(n int, widths []float64, size float64) bool {
		for _, w := range widths {
			if w > boxWidthMm+1e-6 {
				return false
			}
		}
		return boxHeightMm <= 0 || blockHeightMm(n, size, lineHeight) <= boxHeightMm+1e-6
	}
	if shrinkToFit && fontSizePt > minShrinkPt && !fits(len(rawLines), lineWidths, fontSizePt) {
		// Binary search the largest size in [minShrinkPt, fontSizePt] whose layout fits the box.
		lo, hi := minShrinkPt, fontSizePt
		for range 12 {
			mid := (lo + hi) / 2
			l, w := breakLines(fe, paragraphs, mid, boxWidthMm, wrap)
			if fits(len(l), w, mid) {
				lo = mid
			} else {
				hi = mid
			}
		}
		effSize = math.Floor(lo*2) / 2 // quantize down to 0.5pt
		if effSize < minShrinkPt {
			effSize = minShrinkPt
		}
		rawLines, lineWidths = breakLines(fe, paragraphs, effSize, boxWidthMm, wrap)
	}

	lineStepMm := layout.PtToMM(effSize) * lineHeight
	totalH := float64(len(rawLines)) * lineStepMm
	blockH := blockHeightMm(len(rawLines), effSize, lineHeight)

	// Vertical offset of the first glyph box inside boxHeightMm
	startY := 0.0
	if boxHeightMm > 0 {
		switch valign {
		case "bottom":
			startY = boxHeightMm - blockH
		case "middle", "":
			startY = (boxHeightMm - blockH) / 2.0
		default: // top
			startY = 0
		}
		if startY < 0 {
			startY = 0
		}
	}

	lines := make([]layout.TextLine, len(rawLines))
	for i, s := range rawLines {
		w := lineWidths[i]
		ox := 0.0
		switch align {
		case "center":
			ox = (boxWidthMm - w) / 2.0
		case "right":
			ox = boxWidthMm - w
		default:
			ox = 0
		}
		if ox < 0 {
			ox = 0
		}
		lines[i] = layout.TextLine{
			Text:    s,
			OffsetX: layout.Quantize(ox),
			OffsetY: layout.Quantize(startY + float64(i)*lineStepMm),
			WidthMm: layout.Quantize(w),
		}
	}
	return lines, effSize, layout.Quantize(totalH)
}

// blockHeightMm is the visible height of n lines: n-1 line steps plus one em box.
func blockHeightMm(n int, sizePt, lineHeight float64) float64 {
	if n == 0 {
		return 0
	}
	em := layout.PtToMM(sizePt)
	return float64(n-1)*em*lineHeight + em
}

// breakLines splits paragraphs into lines no wider than boxWidthMm (when wrap is set) and returns
// each line with its measured width.
func breakLines(fe *FontEntry, paragraphs []string, sizePt, boxWidthMm float64, wrap bool) ([]string, []float64) {
	var lines []string
	var widths []float64
	for _, para := range paragraphs {
		if para == "" {
			lines = append(lines, "")
			widths = append(widths, 0)
			continue
		}
		if !wrap {
			lines = append(lines, para)
			widths = append(widths, fe.MeasureStringMm(para, sizePt))
			continue
		}
		runes := []rune(para)
		start := 0
		for start < len(runes) {
			if start > 0 {
				// A wrapped continuation line never starts with the whitespace it broke at.
				for start < len(runes) && unicode.IsSpace(runes[start]) {
					start++
				}
				if start == len(runes) {
					break
				}
			}
			curW := 0.0
			end := start
			lastSpace := -1
			for end < len(runes) {
				rw := fe.MeasureRuneMm(runes[end], sizePt)
				if end > start && curW+rw > boxWidthMm {
					break
				}
				curW += rw
				if unicode.IsSpace(runes[end]) {
					lastSpace = end
				}
				end++
			}
			if end < len(runes) {
				switch {
				case unicode.IsSpace(runes[end]):
					// The overflow falls on whitespace: break right there, the whole line fits.
				case !isWideRune(runes[end]) && !isWideRune(runes[end-1]) && lastSpace > start:
					// Avoid breaking inside an ASCII word when a space was seen on this line.
					end = lastSpace + 1
				case isNoLineStart(runes[end]) && end-start > 1:
					// Chinese punctuation prohibition (避头尾): closing punctuation never starts a line.
					end--
				case isNoLineEnd(runes[end-1]) && end-start > 1:
					// Opening punctuation never ends a line.
					end--
				}
			}
			line := strings.TrimRightFunc(string(runes[start:end]), unicode.IsSpace)
			lines = append(lines, line)
			widths = append(widths, fe.MeasureStringMm(line, sizePt))
			start = end
		}
	}
	return lines, widths
}
