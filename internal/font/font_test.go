package font

import (
	"bytes"
	"encoding/binary"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"golang.org/x/image/font/gofont/goregular"

	"github.com/tokeny-ai/inkgrid/pkg/layout"
)

// pt10mm is the font size whose em box is exactly 10 mm; with an empty registry the fallback
// metrics make every narrow rune 5.5 mm and every CJK rune 10 mm wide.
var pt10mm = layout.MMToPt(10)

func TestWrapTextContinuationLineDoesNotStartWithSpace(t *testing.T) {
	// "aaaa" is 22 mm and fills the line; the break falls on the space.
	lines, _, _ := WrapText(NewRegistry(), "", "aaaa bbbb", pt10mm, 1.2, 22.5, 0, true, false, "left", "top")
	if len(lines) != 2 || lines[0].Text != "aaaa" || lines[1].Text != "bbbb" {
		t.Fatalf("lines = %+v, want [aaaa bbbb]", lines)
	}
}

func TestWrapTextBreaksAtOverflowingSpaceNotEarlierOne(t *testing.T) {
	// "aaa bbbb" is exactly 44 mm; the next rune is a space, so the whole first line fits.
	lines, _, _ := WrapText(NewRegistry(), "", "aaa bbbb cc", pt10mm, 1.2, 44.5, 0, true, false, "left", "top")
	if len(lines) != 2 || lines[0].Text != "aaa bbbb" || lines[1].Text != "cc" {
		t.Fatalf("lines = %+v, want [aaa bbbb][cc]", lines)
	}
}

func TestWrapTextShrinkToFitWrappedBlockFitsBoxHeight(t *testing.T) {
	const boxW, boxH = 30.0, 15.0
	text := strings.Repeat("中文字", 6) // 18 CJK runes
	lines, eff, _ := WrapText(NewRegistry(), "", text, 12, 1.35, boxW, boxH, true, true, "left", "top")
	if eff >= 12 {
		t.Fatalf("font was not shrunk: eff=%v", eff)
	}
	em := layout.PtToMM(eff)
	last := lines[len(lines)-1]
	if bottom := last.OffsetY + em; bottom > boxH+0.01 {
		t.Fatalf("wrapped text overflows the box: bottom=%.2f > %.2f (eff=%v, %d lines)", bottom, boxH, eff, len(lines))
	}
	for _, l := range lines {
		if l.WidthMm > boxW+0.01 {
			t.Fatalf("line %q wider than box: %.2f", l.Text, l.WidthMm)
		}
	}
}

func TestWrapTextMiddleCentresGlyphBox(t *testing.T) {
	const boxH = 10.0
	fs := 9.0
	lines, _, _ := WrapText(NewRegistry(), "", "合计", fs, 1.35, 40, boxH, false, false, "left", "middle")
	em := layout.PtToMM(fs)
	centre := lines[0].OffsetY + em/2
	if d := centre - boxH/2; d > 0.01 || d < -0.01 {
		t.Fatalf("glyph centre %.3f, want %.3f (offsetY=%.2f)", centre, boxH/2, lines[0].OffsetY)
	}
}

func TestWrapTextBottomPlacesGlyphsOnBoxBottom(t *testing.T) {
	const boxH = 10.0
	fs := 9.0
	lines, _, _ := WrapText(NewRegistry(), "", "页脚", fs, 1.5, 40, boxH, false, false, "left", "bottom")
	if bottom := lines[0].OffsetY + layout.PtToMM(fs); bottom < boxH-0.01 || bottom > boxH+0.01 {
		t.Fatalf("glyph bottom %.3f, want %.1f", bottom, boxH)
	}
}

func TestWrapTextZeroAndNegativeWidthTerminates(t *testing.T) {
	for _, w := range []float64{0, -5} {
		lines, _, _ := WrapText(NewRegistry(), "", "ab中", 9, 1.2, w, 0, true, true, "left", "top")
		if len(lines) != 3 {
			t.Fatalf("width %v: lines = %+v, want one rune per line", w, lines)
		}
	}
}

func TestAutoDiscoverUsesWindowsDirFromEnvironment(t *testing.T) {
	if runtime.GOOS != "windows" {
		t.Skip("Windows font directory lookup")
	}
	winDir := t.TempDir()
	fontsDir := filepath.Join(winDir, "Fonts")
	if err := os.MkdirAll(fontsDir, 0o755); err != nil {
		t.Fatal(err)
	}
	want := filepath.Join(fontsDir, "Deng.ttf")
	if err := os.WriteFile(want, goregular.TTF, 0o644); err != nil {
		t.Fatal(err)
	}
	t.Setenv("WINDIR", winDir)
	t.Chdir(t.TempDir()) // no bundled assets/fonts in the working directory

	reg := NewRegistry()
	reg.AutoDiscover("")
	fe := reg.Get(DefaultFontFamily)
	if fe == nil || fe.Path != want {
		got := "<nil>"
		if fe != nil {
			got = fe.Path
		}
		t.Fatalf("default font from %s, want %s", got, want)
	}
}

func TestEmbeddedFallbackCoversCJKAndAutoDiscoverUsesItWhenHostHasNoFonts(t *testing.T) {
	t.Setenv("WINDIR", t.TempDir())
	t.Setenv("SystemRoot", t.TempDir())
	t.Chdir(t.TempDir())

	reg := NewRegistry()
	if err := reg.RegisterEmbeddedFallback(); err != nil {
		t.Fatalf("RegisterEmbeddedFallback failed: %v", err)
	}
	fe := reg.Get(DefaultFontFamily)
	if fe == nil || len(fe.Data) == 0 {
		t.Fatal("embedded fallback font was not registered")
	}
	for _, r := range "2026 年 11 月各部门考勤统计与满勤率(%) 迟到/早退 96.4 100.0 Go PDF 墨格采购送货单合计人民币壹贰叁肆伍陆柒捌玖拾佰仟万亿元角分整¥" {
		if !fe.HasGlyph(r) {
			t.Fatalf("embedded fallback font is missing glyph for %q (U+%04X)", r, r)
		}
	}
	if !fe.hasBasicASCII() {
		t.Fatal("embedded fallback font failed hasBasicASCII check")
	}
	if runtime.GOOS == "windows" {
		// On Windows without system fonts in %WINDIR%\Fonts, AutoDiscover must land on the embedded fallback.
		autoReg := NewRegistry()
		autoReg.AutoDiscover("")
		autoFE := autoReg.Get(DefaultFontFamily)
		if autoFE == nil || autoFE.Path != embeddedFallbackPath {
			t.Fatalf("AutoDiscover without host fonts resolved %v, want %s", autoFE, embeddedFallbackPath)
		}
	}
}

func TestTTCUnpacksTrueTypeFaceAndRejectsCFF(t *testing.T) {
	// Reject standalone CFF/OpenType ("OTTO") so AutoDiscover never stops on an unembeddable font.
	fakeCFF := append([]byte("OTTO"), make([]byte, 64)...)
	reg := NewRegistry()
	if err := reg.RegisterBytes(DefaultFontFamily, fakeCFF, "fake.otf"); err == nil {
		t.Fatal("expected OTTO CFF font to be rejected")
	}

	// Build a 2-face TTC where face[0] is an OTTO CFF stub and face[1] is goregular.TTF (+ a BDF table).
	ttc := buildSyntheticTTC(t, goregular.TTF)
	if err := reg.RegisterBytes(DefaultFontFamily, ttc, "collection.ttc"); err != nil {
		t.Fatalf("RegisterBytes failed to unpack TrueType face from TTC: %v", err)
	}
	fe := reg.Get(DefaultFontFamily)
	if fe == nil || !bytes.Equal(fe.Data[:4], []byte{0x00, 0x01, 0x00, 0x00}) {
		t.Fatal("unpacked TTC face is not standalone TrueType 0x00010000")
	}
	if !fe.HasGlyph('A') {
		t.Fatal("unpacked TTC face lost Latin glyphs")
	}
}

func buildSyntheticTTC(t *testing.T, ttf []byte) []byte {
	t.Helper()
	origTables := int(binary.BigEndian.Uint16(ttf[4:6]))
	type rec struct {
		tag     string
		chk     uint32
		origOff uint32
		ln      uint32
	}
	var recs []rec
	for i := range origTables {
		o := 12 + 16*i
		recs = append(recs, rec{
			tag:     string(ttf[o : o+4]),
			chk:     binary.BigEndian.Uint32(ttf[o+4 : o+8]),
			origOff: binary.BigEndian.Uint32(ttf[o+8 : o+12]),
			ln:      binary.BigEndian.Uint32(ttf[o+12 : o+16]),
		})
	}

	// TTC layout:
	// [0..20)    TTC header (ttcf v1.0, 2 faces: face0Off=20, face1Off=32)
	// [20..32)   face[0]: OTTO header with 0 tables
	// [32..base) face[1]: 0x00010000 header + (origTables+1) records (includes dummy "BDF " table)
	// [base..)   dummy BDF bytes + full original ttf payload shifted by ttfShift
	face0Off := uint32(20)
	face1Off := uint32(32)
	nt1 := uint16(len(recs) + 1)
	face1End := face1Off + 12 + 16*uint32(nt1)
	bdfOff := face1End
	bdfData := []byte("BDF-BITMAP-STRIKE!!!")
	ttfShift := (bdfOff + uint32(len(bdfData)) + 3) &^ 3

	var buf bytes.Buffer
	buf.WriteString("ttcf")
	_ = binary.Write(&buf, binary.BigEndian, []uint16{1, 0})
	_ = binary.Write(&buf, binary.BigEndian, []uint32{2, face0Off, face1Off})

	// face[0]: OTTO CFF stub
	buf.WriteString("OTTO")
	_ = binary.Write(&buf, binary.BigEndian, []uint16{0, 0, 0, 0})

	// face[1]: TrueType + extra BDF table pointing to global TTC offsets
	_ = binary.Write(&buf, binary.BigEndian, uint32(0x00010000))
	_ = binary.Write(&buf, binary.BigEndian, []uint16{nt1, 0, 0, 0})
	buf.WriteString("BDF ")
	_ = binary.Write(&buf, binary.BigEndian, []uint32{0, bdfOff, uint32(len(bdfData))})
	for _, r := range recs {
		buf.WriteString(r.tag)
		_ = binary.Write(&buf, binary.BigEndian, []uint32{r.chk, ttfShift + r.origOff, r.ln})
	}
	buf.Write(bdfData)
	for uint32(buf.Len()) < ttfShift {
		buf.WriteByte(0)
	}
	buf.Write(ttf)
	return buf.Bytes()
}
