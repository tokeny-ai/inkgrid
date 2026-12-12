---
name: image-to-template
description: Rebuild a template from a photo, scan or screenshot of a paper form or report (拍照/扫描件/截图识别): choosing grid vs form, paper size, converting positions to mm, using the image as a non-printing form background for 套打, transcribing sample data, verifying alignment. Load whenever the user attaches an image of a document to recreate.
---

# Image to template

You see the image; the engine needs millimetres. Work out the paper, estimate every box as a fraction of the
paper, convert with the script, then compare a preview against the image.

## 1. Decide the mode

| the user wants to… | mode |
|---|---|
| print **onto** the paper in the photo (pre-printed 发票, 快递单, 支票, 银行回单, 入库单, 证书, 三联单) | form; image as background with `printBackground:false`; only the variable fields become elements |
| print the whole document on blank paper, fixed boxes and lines (证明, 合同签署页, 标签) | form with `text`/`line`/`rect` elements reproducing static text too |
| a table whose rows grow with data (Excel/报表截图, 明细清单, 汇总表, 交叉表) | grid (skills `grid-report`, `cross-tab`) |
| a 单据 with a header block and a detail table of varying length on blank paper | grid with fixed rows (skill `chinese-report-features`), or form + inline table when the paper is pre-printed |

Ask only when the intent is genuinely ambiguous (套打 on pre-printed paper vs reproduce on blank paper); state
your assumption otherwise.

## 2. Paper size

- Known forms: 增值税发票 240×140 (`INVOICE_VAT`), 针式二等分 241×140 (`DOT_241_2`), 三等分 241×93.1 (`DOT_241_3`),
  快递面单 100×150 (`LABEL_100_150`), A4 210×297, A5 148×210, 小票 80/58 wide.
- Check the image aspect ratio (width ÷ height) against the candidate; A-series = 1.414 (or 0.707 portrait).
- Unknown size: ask the user for the paper width and height measured with a ruler — 套打 needs ±0.5mm. If they
  cannot, assume the closest standard size and say so.
- Photos: perspective and curl distort positions by several mm. Ask for a flat scan for 套打 precision, or
  calibrate from known lines afterwards.

## 3. Measure boxes

For every variable field estimate the **blank area where the value goes** (not the printed label) as fractions of
the paper: `x, y` (top-left) and `w, h`, 0-1 (or percent, or pixels with the image size). Typical scale: a 241mm
form → 0.01 = 2.4mm. Read printed grid lines and labels as anchors; values usually start 1-2mm after the label.
Detail tables: measure the first data row's top, the row pitch (distance between row lines) and each column's
left/right lines — they become one `table` element (skill `form-printing`).

## 4. Convert and place

1. `template_write` a form template: paper, datasets with field names (English camelCase) and one sample row
   transcribed from the image (real-looking values, not 'xxx'), plus empty `form.elements`.
2. `run_script {"skill":"image-to-template","script":"scripts/boxes-to-mm.js","args":{…}}` with
   `boxes:[{id:"customer",x:0.152,y:0.121,w:0.46,h:0.045,value:"${doc.customer}"}, …]`, `background:1` (the
   attachment number) to set the photo as background, and `paperInImage:{left,top,right,bottom}` when the photo
   shows more than the paper. It snaps to 0.5mm, derives font sizes from box heights (one line ≈ 80% of the box)
   and returns the elements in mm.
3. Add the detail `table`, barcodes/QR (`kind:"barcode"` boxes) and static text if printing on blank paper.
4. Background by hand: `setBackground {"dataUri":"attachment:1","opacity":0.45,"printBackground":false,"widthMm":241,"heightMm":140}`.

## 5. Verify

- `template_check`: no `form.out_of_page`; `form.overlap` usually means two boxes estimated on top of each other.
- Vision models: `template_preview` and compare with the photo field by field — the value text must sit inside
  its printed blank. Fix with `moveElements {ids, dxMm, dyMm}` (several fields drifting the same way = the
  background is offset: adjust `background.offsetXMm/offsetYMm` instead).
- Tell the user to print one test page on plain paper, hold it against the form, and report the offset; then use
  `scripts/calibrate-offset.js` of skill `form-printing`.

## Grid rebuild from a screenshot

Count the columns and estimate their widths in mm from the column boundaries (fraction × printable width).
Identify header rows (merged cells → `colSpan`/`rowSpan`, diagonal header), the repeating detail row (→ one
template row with an expanding field cell), subtotal/total rows, and footers. Transcribe 5-10 data rows as
`sampleData`. Recreate visual style: header fill, borders, number formats (`#,##0.00`), bold totals.

## Pitfalls

- Do not convert pixels of a phone photo as if it were a flat scan; warn the user about ±2-3mm accuracy.
- Never encode the photo yourself; reference it as `"attachment:N"`. Once placed, tool output shows it as
  `"embedded:N"`: keep that string when rewriting the template, or the background is lost.
- Leave printed content out of elements in 套打 mode — it would print twice.
- Elements must stay inside the paper; boxes near the edge of a scan often exceed it by rounding.
