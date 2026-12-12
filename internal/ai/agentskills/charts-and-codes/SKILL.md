---
name: charts-and-codes
description: Charts (bar/line chart cells), barcodes (Code128/Code39/EAN-13), QR codes and images/logos in grid and form templates — per-row codes, sizes that scan, chart data rules. Load when a report needs a chart, a barcode, a QR code, a logo or a picture.
---

# Charts, barcodes, QR codes, images

## Barcode

| | grid cell | form element |
|---|---|---|
| shape | `{"kind":"barcode","barcode":{"format":"code128","value":"${doc.no}","showText":true}}` | `{"kind":"barcode","barcodeFormat":"code128","value":"${doc.no}","showText":true,"rotation":0}` |
| box | the cell minus 1mm padding | the element box |

- `code128` (default): any ASCII; best density. `code39`: any ASCII (full-ASCII mode), wider. `ean13`: 12 digits
  (check digit added) or 13 with a valid check digit; anything else silently prints as Code128.
- Values are `${…}` text: datasets, parameters and, in grid, cell refs (`"${A3}"` in a detail row = this row's A3).
- Scannable size: height ≥ 10mm (+3mm for `showText`), width ≈ 2.5-3mm per character (digit-only values ≈ half),
  keep 2-3mm white space left and right. Long values → wider box or a QR code instead.
- Vertical barcode on a label edge (form): `rotation: 90` rotates about the element's centre; give the element its
  unrotated (wide) size and position the centre where the code should be.

## QR code

Grid `{"kind":"qrcode","qrcode":{"value":"https://…/${A3}","ecLevel":"M"}}` (drawn as the largest centred
square), form `{"kind":"qrcode","value":"…","ecLevel":"M"}` with equal width and height.
`ecLevel` L/M/Q/H (default M; H when the code may get dirty or overprinted). ≥ 15mm for phones, ≥ 20mm for long
URLs (> 80 characters). Typical contents: tracking URL, invoice verification string, `SKU:…|LOT:…|QTY:…`.

## Per-row codes (labels, asset lists)

In a grid detail row, a barcode/qrcode cell to the right of the expanding cell follows it (auto `leftParent`)
and repeats per row; reference the row's cells in the value: `"${A3}"`. Make the row tall enough (≥ 16mm for QR).
Label sheets with one label per page: form mode with a one-row dataset, printed in batch by the caller.

## Charts (grid only)

`{"kind":"chart","chart":{"type":"bar"|"line","dataset":"sales","labelField":"region","valueField":"amount","title":"…","color":"#2563EB","filter":"amount > 0","sort":[{"field":"amount","dir":"desc"}]}}`
- The chart sums `valueField` per distinct `labelField`; labels keep first-seen order **after** `sort`.
- Rows: the whole dataset in a header/footer row; when the chart cell has a parent expanding the same dataset
  (e.g. in a group subtotal row with `leftParent` = the group cell) only that group's rows → one chart per group.
- `filter` works like a binding filter (row fields, parameters, `parent` = the parent instance's value).
- Other aggregations (average, count, month buckets): give the chart its own SQL dataset
  (`SELECT month, SUM(x) AS total … GROUP BY month ORDER BY month`).
- One series. Put it in a `reportFooter` row 50-70mm high, merged across the columns; `style.bgColor`/`border`
  style the frame; the axis font follows the cell style.
- Form mode has no chart element; render a chart in a grid template.

## Images and logos

- Grid: `{"kind":"image","image":{"dataUri":"attachment:1","fit":"contain","opacity":1}}` in a merged area.
- Form: `{"kind":"image","dataUri":"attachment:1","fit":"contain","xMm":…,"widthMm":…}`; `zIndex` above text for
  stamps, below for watermarks/backgrounds.
- `attachment:N` = the user's N-th attached image; `assetId` = an image already uploaded to the workspace;
  `embedded:N` = an image already in a template (tool output shows embedded images this way) — keep or copy the
  string unchanged to keep the image. Never invent base64. `fit`: `contain` (keep ratio, default for logos), `cover`, `stretch`.

## Example

`references/examples/asset-list-codes-chart.ig.json`: asset list with a Code128 and a QR code per row (values
from the row's A3), totals, and a bar chart of cost per department in the report footer.

## Check

Codes and charts have no overflow lint and their content is not part of `template_check {page}` text; look at
them with `template_preview` (vision) and test code values with `formula_eval` (form values, `${…}` text). An
empty value prints nothing — `expr.unknown_name` usually explains why.
