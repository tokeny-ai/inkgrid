package marketplace

import (
	"bytes"
	"encoding/json"
	"math"
	"strings"
	"testing"

	"github.com/tokeny-ai/inkgrid/internal/font"
	"github.com/tokeny-ai/inkgrid/pkg/engine"
	"github.com/tokeny-ai/inkgrid/pkg/layout"
	"github.com/tokeny-ai/inkgrid/pkg/schema"
)

func TestAll39MarketplaceTemplatesValidateAndRenderPDF(t *testing.T) {
	items := All()
	if len(items) < 35 {
		t.Fatalf("expected >= 35 marketplace templates, got %d", len(items))
	}
	embeddedOnly := font.NewRegistry()
	if err := embeddedOnly.RegisterEmbeddedFallback(); err != nil {
		t.Fatalf("RegisterEmbeddedFallback: %v", err)
	}
	for _, it := range items {
		if err := schema.Validate(it.Template); err != nil {
			t.Fatalf("marketplace template %s (%s) failed Validate: %v", it.ID, it.Name, err)
		}
		pdfBytes, doc, err := engine.RenderPDF(engine.RenderInput{
			Template: it.Template,
			Fonts:    embeddedOnly,
		})
		if err != nil {
			t.Fatalf("marketplace template %s (%s) failed RenderPDF: %v", it.ID, it.Name, err)
		}
		if !bytes.HasPrefix(pdfBytes, []byte("%PDF-")) || len(doc.Pages) == 0 {
			t.Fatalf("marketplace template %s produced invalid PDF", it.ID)
		}
		if !bytes.Contains(pdfBytes, []byte("/FontFile2")) || !bytes.Contains(pdfBytes, []byte("/ToUnicode")) {
			t.Fatalf("marketplace template %s (%s) exported PDF without embedded TrueType text subset", it.ID, it.Name)
		}
		if it.Mode == schema.ModeGrid {
			if _, err := engine.RenderExcel(engine.RenderInput{Template: it.Template}); err != nil {
				t.Fatalf("marketplace grid template %s failed RenderExcel: %v", it.ID, err)
			}
		}
	}
	t.Logf("ALL %d marketplace templates validated & rendered to Vector PDF with embedded CJK text (+ Excel for grid)!", len(items))
}

func TestAllMarketplaceTemplatesFreeOfDeveloperJargon(t *testing.T) {
	banned := []string{
		"纯 Go", "纯Go", "矢量", "ShrinkToFit", "ZIndex", "SQLite", "CGO", "Chromium",
		"continuous: true", "内联子表", "内联明细", "双向父子格", "多数据源并排", "文件哈希", "高级 Go ",
	}
	for _, it := range All() {
		raw, err := json.Marshal(it.Template)
		if err != nil {
			t.Fatalf("marshal %s: %v", it.ID, err)
		}
		hay := it.Name + "\n" + it.Description + "\n" + strings.Join(it.Tags, ",") + "\n" + string(raw)
		for _, term := range banned {
			if strings.Contains(hay, term) {
				t.Errorf("marketplace item %s (%s) still contains developer jargon %q", it.ID, it.Name, term)
			}
		}
	}
}

func TestAllMarketplaceGridTemplatesFillPrintableWidth(t *testing.T) {
	for _, it := range All() {
		if it.Mode != schema.ModeGrid {
			continue
		}
		out, err := engine.RenderLayout(engine.RenderInput{Template: it.Template})
		if err != nil || len(out.Document.Pages) == 0 {
			t.Fatalf("render %s: %v", it.ID, err)
		}
		ps := it.Template.PageSetup
		maxX := 0.0
		for _, op := range out.Document.Pages[0].Ops {
			x2 := op.X + op.W
			if op.Kind == layout.OpLine {
				x2 = math.Max(op.X, op.X2)
			}
			if x2 > maxX {
				maxX = x2
			}
		}
		rightBlank := ps.WidthMm - maxX
		if math.Abs(rightBlank-ps.Margins.Right) > 0.5 {
			t.Errorf("grid template %s (%s) leaves asymmetric right blank %.1fmm (expected %.1fmm matching right margin)",
				it.ID, it.Name, rightBlank, ps.Margins.Right)
		}
	}
}
