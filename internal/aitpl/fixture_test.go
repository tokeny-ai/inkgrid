package aitpl

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/tokeny-ai/inkgrid/internal/font"
	"github.com/tokeny-ai/inkgrid/pkg/schema"
)

// gridJSON is a small, clean sales report: merged title, header row, a grouped detail row,
// a footer with a sum, an interpolated total and a page-break anchor.
const gridJSON = `{
  "schemaVersion": "1.0", "mode": "grid", "name": "销售报表",
  "pageSetup": {"paper": "A4", "margins": {"top": 10, "right": 10, "bottom": 10, "left": 10}},
  "parameters": [{"name": "year", "type": "number"}],
  "datasets": [{"name": "orders", "type": "push", "sampleData": [
    {"region": "华东", "product": "甲", "amount": 100},
    {"region": "华东", "product": "乙", "amount": 50},
    {"region": "华北", "product": "甲", "amount": 70}
  ]}],
  "styles": {"head": {"fontSize": 11, "bold": true, "align": "center"}},
  "grid": {
    "columns": [{"widthMm": 30}, {"widthMm": 40}, {"widthMm": 30}, {"widthMm": 30}],
    "rows": [
      {"heightMm": 12, "band": "reportHeader"},
      {"heightMm": 8, "band": "pageHeader"},
      {"heightMm": 8, "band": "detail"},
      {"heightMm": 8, "band": "reportFooter"}
    ],
    "pagination": {"pageBreakAfterGroupCell": "A3"},
    "cells": [
      {"row": 0, "col": 0, "colSpan": 4, "kind": "text", "value": "销售报表", "styleRef": "head"},
      {"row": 1, "col": 0, "kind": "text", "value": "区域", "styleRef": "head"},
      {"row": 1, "col": 1, "kind": "text", "value": "产品", "styleRef": "head"},
      {"row": 1, "col": 2, "kind": "text", "value": "金额", "styleRef": "head"},
      {"row": 1, "col": 3, "kind": "text", "value": "双倍", "styleRef": "head"},
      {"row": 2, "col": 0, "kind": "field", "binding": {"dataset": "orders", "field": "region", "mode": "group"}, "expand": "down"},
      {"row": 2, "col": 1, "kind": "field", "binding": {"dataset": "orders", "field": "product"}, "expand": "down", "leftParent": "A3"},
      {"row": 2, "col": 2, "kind": "field", "binding": {"dataset": "orders", "field": "amount", "mode": "summary", "summaryOp": "sum"}},
      {"row": 2, "col": 3, "kind": "formula", "formula": "=C3*2", "conditionalStyles": [{"when": "C3 > 60", "style": {"bold": true}}]},
      {"row": 3, "col": 0, "kind": "text", "value": "合计"},
      {"row": 3, "col": 2, "kind": "formula", "formula": "=SUM(C3)"},
      {"row": 3, "col": 3, "kind": "text", "value": "合计：${C4}"}
    ]
  }
}`

const formJSON = `{
  "schemaVersion": "1.0", "mode": "form", "name": "快递单",
  "pageSetup": {"paper": "CUSTOM", "widthMm": 200, "heightMm": 100, "margins": {"top": 0, "right": 0, "bottom": 0, "left": 0}},
  "parameters": [{"name": "sender", "type": "string", "defaultValue": "张三"}],
  "datasets": [{"name": "items", "type": "push", "sampleData": [{"name": "苹果", "qty": 2}, {"name": "梨", "qty": 3}]}],
  "form": {
    "elements": [
      {"id": "title", "kind": "text", "xMm": 10, "yMm": 5, "widthMm": 80, "heightMm": 10, "value": "寄件人：${sender}"},
      {"id": "frame", "kind": "rect", "xMm": 5, "yMm": 3, "widthMm": 190, "heightMm": 90},
      {"id": "code", "kind": "barcode", "xMm": 120, "yMm": 5, "widthMm": 60, "heightMm": 15, "value": "SF123"},
      {"id": "list", "kind": "table", "xMm": 10, "yMm": 30, "widthMm": 100, "heightMm": 40, "dataset": "items", "showHeader": true,
       "columns": [{"title": "品名", "widthMm": 60, "value": "${name}"}, {"title": "数量", "widthMm": 40, "value": "${qty}"}]}
    ]
  }
}`

func mustParse(t *testing.T, src string) *schema.Template {
	t.Helper()
	tpl, err := schema.Parse([]byte(src))
	if err != nil {
		t.Fatalf("parse fixture: %v", err)
	}
	return tpl
}

func gridFixture(t *testing.T) *schema.Template { return mustParse(t, gridJSON) }
func formFixture(t *testing.T) *schema.Template { return mustParse(t, formJSON) }

// ops builds the raw op list from JSON objects.
func ops(t *testing.T, src ...string) []json.RawMessage {
	t.Helper()
	out := make([]json.RawMessage, len(src))
	for i, s := range src {
		if !json.Valid([]byte(s)) {
			t.Fatalf("invalid op JSON %s", s)
		}
		out[i] = json.RawMessage(s)
	}
	return out
}

func mustApply(t *testing.T, tpl *schema.Template, src ...string) (*schema.Template, *EditResult) {
	t.Helper()
	nt, res, err := Apply(tpl, ops(t, src...))
	if err != nil {
		t.Fatalf("Apply: %v", err)
	}
	return nt, res
}

func cellByRef(t *testing.T, tpl *schema.Template, ref string) *schema.GridCellDef {
	t.Helper()
	r, c, ok := schema.ParseA1(ref)
	if !ok {
		t.Fatalf("bad ref %s", ref)
	}
	if i := cellAt(tpl.Grid, r, c); i >= 0 {
		return &tpl.Grid.Cells[i]
	}
	return nil
}

func element(tpl *schema.Template, id string) *schema.FormElement {
	if i := elementIndex(tpl.Form, id); i >= 0 {
		return &tpl.Form.Elements[i]
	}
	return nil
}

// testFonts is an empty registry: deterministic fallback metrics (CJK 1em, others 0.55em).
func testFonts() *font.Registry { return font.NewRegistry() }

func check(t *testing.T, tpl *schema.Template) *Report {
	t.Helper()
	return Check(tpl, CheckInput{Fonts: testFonts()})
}

func findingsWith(rep *Report, code string) []Finding {
	var out []Finding
	for _, f := range rep.Findings {
		if f.Code == code {
			out = append(out, f)
		}
	}
	return out
}

func describe(rep *Report) string {
	var sb strings.Builder
	for _, f := range rep.Findings {
		sb.WriteString("\n  " + f.Severity + " " + f.Code + " " + strings.Join(f.Refs, ",") + " " + f.Message)
	}
	return sb.String()
}
