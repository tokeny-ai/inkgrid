---
name: form-printing
description: Form mode (套打) — millimetre-positioned elements on pre-printed or blank paper: 发票/送货单/三联单/快递面单/标签/小票/证书/合同页; paper presets (针式二等分/三等分, 热敏 80/58, 100×150 面单, 增值税发票), scanned background alignment, printer offset calibration, inline detail tables, barcodes and QR codes, continuous thermal paper. Load before creating or editing any form-mode template.
---

# Form printing (套打)

Form mode places every element at an absolute position in **mm from the paper's top-left corner**
(`pageSetup.margins` do not move elements; keep them 0). Use it when positions are dictated by paper:
pre-printed forms, labels, receipts, certificates. Use grid mode instead for tables whose length follows
the data and must paginate with headers/footers (skill `grid-report`).

## Paper

| `paper` | size (mm) | use |
|---|---|---|
| `A4` / `A5` / `A3` | 210×297 / 148×210 / 297×420 | certificates, contract pages, 回单 |
| `DOT_241_2` | 241×140 | 针式打印 二等分连续纸 (送货单, 出库单, 凭证) |
| `DOT_241_3` | 241×93.1 | 针式打印 三等分 (三联单, 收据) |
| `INVOICE_VAT` | 240×140 | 增值税发票 / 机打票据 |
| `LABEL_100_150` | 100×150 | 热敏快递面单 |
| `THERMAL_80` / `THERMAL_58` | 80 / 58 wide, continuous | 小票: page height grows to the content |
| `CUSTOM` + `widthMm`/`heightMm` | any (10-2000) | labels 70×40, 100×70, 60×40, 凭证纸 210×120, … |

`orientation: "landscape"` swaps width/height. `ig.paper({preset, orientation})` returns the size in scripts.
Switching paper: `{"op":"setPage","paper":"DOT_241_2"}` sets the preset's natural size (241×140).
Measure a real form with a ruler when the size is not a preset; give `widthMm`/`heightMm` to 0.1mm.

## Elements (`form.elements[]`, every one needs a unique `id`)

| kind | key fields |
|---|---|
| `text` | `value` (static text with `${…}`), `style` / `styleRef` (fontSize pt, bold, align, valign, wrap, shrinkToFit, lineHeight, color, bgColor, border, format), `rotation` (degrees, about the centre) |
| `line` | from (xMm,yMm) to (xMm+widthMm, yMm+heightMm): horizontal `heightMm:0`, vertical `widthMm:0`; `lineWidthMm` (0.25), `strokeColor`, `lineStyle` solid/dashed |
| `rect` | frame/fill: `strokeColor`, `fillColor`, `lineWidthMm`, `borderRadiusMm` |
| `barcode` | `value`, `barcodeFormat` `code128` (default) / `code39` / `ean13` (bad check digit falls back to code128), `showText`, `rotation` |
| `qrcode` | `value`, `ecLevel` L/M/Q/H; keep it square, ≥ 15mm for phone scanning |
| `image` | `dataUri` (`"attachment:N"` for a user image; an existing image shows as `"embedded:N"` — keep it unchanged) or `assetId`, `fit` contain/cover/stretch, `opacity` (logos, seals) |
| `table` | inline detail table, see below |

Common: `zIndex` (draw order), `visibleWhen` (expression; element prints only when true),
`repeatOnEveryPage: false` (print only on page 1). Text has no inner padding: leave ≥ 0.5mm between a printed
box line and the text element. Font size ≈ box height: 5mm → 9pt, 6mm → 10.5pt, 8mm → 14pt (1pt = 0.353mm,
line height 1.35). Long names: `shrinkToFit: true` + `wrap: false` keeps one line.

Values: `${ds.field}` reads the **first row** of a dataset — put header data (单号, 客户, 日期) in a one-row
dataset or in parameters. Inside an aggregate a field is the whole column, so totals of the detail dataset work
directly: `${RMB(SUM(items.amount))}`, `${SUM(items.qty)}`, `${COUNT(items.sku)}` (over all rows, not per page).
Formats apply to the whole text of an element: a text element whose value is a number with
`style.format:"#,##0.00"`; inside a sentence use `FORMAT_NUM(x,'#,##0.00')`, `RMB(x)`,
`FORMAT_DATE(d,'YYYY年MM月DD日')`, `MASK_PHONE(p)`.

## Inline detail table (明细子表)

```json
{"id":"items","kind":"table","xMm":8,"yMm":19,"widthMm":227,"heightMm":36,"dataset":"items",
 "showHeader":true,"headerHeightMm":6,"rowHeightMm":6,"maxRowsPerPage":5,"padBlankRows":true,"overflowBehavior":"paginate",
 "headerStyle":{"fontSize":8.5,"bold":true,"align":"center","border":{"all":{"width":0.3}}},
 "columns":[{"title":"序号","widthMm":12,"value":"${ROW_NUM()}","style":{"align":"center","border":{"all":{"width":0.2}}}},
            {"title":"金额","widthMm":40,"value":"${amount}","style":{"align":"right","format":"#,##0.00","border":{"all":{"width":0.2}}}}]}
```
- Column `value` sees the row's fields by bare name plus parameters; `ROW_NUM()` numbers rows across pages.
- Column widths should add up to the table's `widthMm`; `heightMm` = header + rows × rowHeight.
- `paginate` (default): `maxRowsPerPage` rows per page (else as many as fit `heightMm`); more rows create more
  pages and **every other element repeats on each page**. Show totals only on the last page
  (`visibleWhen: "PAGE_NUM() == TOTAL_PAGES()"`) and a “续下页” text with `PAGE_NUM() < TOTAL_PAGES()`.
- `padBlankRows: true` draws empty bordered rows up to `maxRowsPerPage` (fixed-height forms).
- Pre-printed table lines: omit borders and `showHeader:false`; match `rowHeightMm` to the printed row pitch.
- `grow` (continuous thermal paper): the table takes all rows and elements whose `yMm` is at/below the table's
  bottom edge move down by the extra height. Use one growing table per template.

## Pre-printed paper and scanned backgrounds

1. Get the exact paper size (preset or measured).
2. Put the scan/photo as background: `setBackground {"dataUri":"attachment:1","opacity":0.45,"printBackground":false,"widthMm":241,"heightMm":93.1}`
   (`attachment:N` = the user's N-th attached image; or `assetId`; an existing background reads as `"embedded:N"`
   and stays as long as you keep that string). `printBackground:false` shows it in the
   designer and previews only — the paper already has it. `offsetXMm`/`offsetYMm`/`widthMm`/`heightMm` scale and
   place the scan: if a printed line at 30mm appears at 31.2mm on the scan, the scan is offset — fix the
   background, not every element.
3. Position each field box inside its printed blank, left-aligned 1-2mm after the printed label; keep 0.5mm
   clear of printed lines. For a photo, see skill `image-to-template`.
4. Do not reproduce printed text/lines of a pre-printed form as elements unless the user prints on blank paper.

## Printer calibration (套打偏移)

Printers feed paper with a constant offset. Print a test, measure how far the printed content lies from the
target (right/down positive), then
`run_script {"skill":"form-printing","script":"scripts/calibrate-offset.js","args":{"dxMm":1.5,"dyMm":-0.8}}`
which subtracts it from `pageSetup.printOffset` (positive x = shift right, y = down; applies to the whole page).
Use `moveElements {ids, dxMm, dyMm}` instead when only some fields are off (wrong position, not printer drift).
Calibrate per printer; the print agent can add a per-printer offset at print time.

## Laying out fields

`scripts/layout-fields.js` lays out label/value pairs in rows and columns inside an area with measured label
widths: `{"area":{"xMm":8,"yMm":13,"widthMm":225},"columns":3,"rowHeightMm":6,"fontSizePt":9,
"fields":[{"label":"购货单位","value":"${doc.customer}","span":2},{"label":"日期","value":"${doc.date}"}]}`.
Options: `idPrefix`, `labelStyle`, `valueStyle`, `underline` (draws a line under each value), `dryRun`.

## Checks

`template_check` reports `form.out_of_page` (error), `form.overlap` between text/barcode/qr/table (warning; elements
with `visibleWhen` are skipped), `text.overflow`, unknown fields. Vision models: `template_preview` and compare
against the scan.

## Examples

- `references/examples/three-part-delivery-note.ig.json` — 三联出库单 on `DOT_241_3`: header fields, paginating
  table with blank-row padding, last-page totals from `SUM(items.amount)` with 人民币大写, 续下页, page numbers, printOffset.
- `references/examples/shipping-label-100x150.ig.json` — 快递面单: three-segment code, Code128 with text, masked
  phones, tracking QR, COD block shown only when `waybill.cod > 0`.

## Pitfalls

- `x/y` are relative to the paper, not to margins; `printOffset` shifts every element but not the background scan.
- Barcode width: Code128 needs roughly 2.5-3mm per character (about half for long all-digit values) plus quiet
  zones, so an 84mm code holds ~25 characters; EAN-13 needs exactly 12-13 digits.
- `${items.name}` outside a table prints only the first item; use a `table` element for detail rows.
- A table without `maxRowsPerPage` computes rows from `heightMm`; a too-small height gives 1 row per page.
