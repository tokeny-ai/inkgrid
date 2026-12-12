---
name: grid-report
description: Grid-mode reports (清单/明细表、分组小计、主子表、多数据集并排): bands, field cells that expand down, parent cells, group and summary rows, totals, column widths. Load before building or restructuring any grid report; cross-tabs additionally need cross-tab.
---

# Grid reports

A grid template is a small sheet of template cells. At render time cells bound to data **expand** into
many rows/columns, every other cell follows its **parent** cell, then the paginator cuts pages by **band**.
You design the template sheet, never the printed result row by row.

## Coordinates (the #1 source of broken templates)

| where | rows/columns | example |
|---|---|---|
| raw `.ig.json` (`template_write`, `marketplace_get`) | cell `row`/`col` are **0-based integers** | `{"row":3,"col":1}` is B4 |
| everything else, also inside raw JSON | **A1 strings** | `leftParent:"B4"`, `=SUM(G4)`, `pageBreakAfterGroupCell:"B4"` |
| `template_edit` ops, `template_read` output | A1 (`"B4"`, rows `"4"`, columns `"B"`) | `setCells {cells:[{ref:"B4",…}]}` |
| `pagination.blankRowTemplateRow` | raw JSON: 0-based int; `setPagination`/`template_read`: 1-based row | raw `4` = edit `"5"` |

Merges: `rowSpan`/`colSpan` on the anchor cell (raw JSON or `setCells`), or `merge {range:"A1:G1"}`.
Never put a cell inside another cell's merge area.

## Bands (`grid.rows[].band`)

| band | prints | typical content |
|---|---|---|
| `reportHeader` | once, top of page 1 | title, query conditions |
| `pageHeader` | top of every page | column headers, 承前页 row |
| `detail` (default) | the body; the only band that expands and paginates | data rows, group subtotal rows |
| `pageFooter` | bottom of every page | 本页小计, 过次页, page number, signatures |
| `reportFooter` | once, after the last detail row (last page) | 总计, 人民币大写, signatures, chart |

Header/footer rows keep their template order; on the last page page footers and report footers interleave
in template order. Rows default to 7.5mm; `autoHeight: true` grows a row to fit wrapped text (long
names/addresses in detail rows).

## Cells

`kind`: `text` (static; may contain `${expr}`), `field` (binding), `formula` (expression, leading `=` optional),
`diagonal`, `image`, `barcode`, `qrcode`, `chart`. Kind is inferred when omitted (formula → formula,
binding → field, else text).

Field binding: `{dataset, field, mode?, summaryOp?, sort?, filter?}`
- `mode: "list"` — one instance per data row (default for `expand:"down"`).
- `mode: "group"` — one instance per distinct value, in first-seen order (or `sort`) (default for `expand:"right"`).
- `mode: "summary"` / `summaryOp` (`sum|avg|count|min|max|first`) — aggregate the rows in scope (non-expanding cells).
- A non-expanding field cell next to a list cell prints that row's value; next to a group cell it **sums**
  the group's numbers (text fields show the first row's value; `summaryOp:"first"` for the first number).
- `sort: [{field, dir:"asc"|"desc"}]` orders rows before list/group.
- `filter`: boolean expression per row over the row's fields, parameters and `parent` (the parent instance's
  value). On an expanding cell it selects the rows to expand (its children see only those rows):
  `"status == '已审核' && amount > minAmount"`, master-detail join `"orderNo == parent"`.
  On a non-expanding summary cell it is SUMIF/COUNTIF: rows in scope (the parent instance's rows, or the whole
  dataset with `leftParent:"none"`) are filtered, then sorted, then aggregated —
  `{"kind":"field","leftParent":"B4","binding":{"dataset":"orders","field":"amount","mode":"summary","summaryOp":"sum","filter":"status == '已付'"}}`
  = paid amount per region; `"summaryOp":"count","filter":"amount >= threshold"` counts with a parameter.
  No matching row prints empty: add `"emptyValue":"0"`. A filter that does not parse fails the render.

## Expansion and parents

- `expand: "down"` repeats the cell per row/group; `"right"` per column (cross-tab).
- `leftParent`/`topParent`: `"auto"` (default), `"none"`, or an A1 ref. `auto` = nearest cell **to the left
  in the same row** with `expand:"down"` (resp. nearest cell above in the same column with `expand:"right"`).
- A cell **left of** the expanding cell (序号 column) finds no parent automatically: set `leftParent` explicitly
  (`A4.leftParent = "C4"`), otherwise it prints once.
- A child expanding cell in the same row nests: B4 group region → C4 list customer (auto-parent B4) → rows per
  customer within each region. The parent instance merges vertically over its children automatically
  (no `mergeSameValue` needed for group columns).
- Child cells with the same dataset see only the parent's rows. A child on another dataset sees all rows —
  join with `filter: "key == parent"`.
- Several unrelated expand-down roots in one row print side by side (资产 | 负债 balance sheet); the row block
  is as tall as the longest.
- `mergeSameValue: true` merges equal adjacent values of a list column within its parent group.
- `emptyValue` prints when the value is null (no data at a cross-tab intersection, missing field).

## Group subtotal rows (组内小计)

A row **below** the detail row whose cells have `leftParent` pointing at the group cell becomes a subtotal row
repeated after each group instance (e.g. row 5 with `leftParent:"B4"`). The group cell's merge covers its
subtotal row, so leave that column empty there. In it, `=SUM(G4)` sums G4 within the group,
`=COUNT(C4)` counts rows, `=B4 + " 小计"` reads the group value. Nest by pointing a lower row at the outer group.

## Formulas and scope

Cell refs in formulas mean "the instances of that template cell **in my scope**": same row instance when both
share the parent (`=E4 * F4`), the group's instances in a subtotal row, all instances in a header/footer row
with no parent (`=SUM(G4)`). Text cells interpolate `${…}`; datasets are lists, so `${order.customer}` reads
the first row of `order` (header data: put it in its own one-row dataset), while inside an aggregate
`SUM(order.amount)` reads every row. Bare field names are **not** available in formulas — bind them with field
cells and refer to the cell. Full language: skill `formulas`.

## Build workflow

1. Data first: `datasource_list` → `datasource_schema` → a dataset (skill `datasource-sql`), or a `push`
   dataset with 5-12 realistic `sampleData` rows covering every group and edge case (nulls, long names).
2. Pick paper and orientation from the content width; printable width = paper − left − right margin.
3. `template_write` the whole template (layout below), or `template_edit` ops for an existing one.
4. Fit columns: `run_script {"skill":"grid-report","script":"scripts/fit-columns.js"}`.
5. `template_check`; fix errors then warnings (skill `template-review`). Vision models: `template_preview` once.

Standard list layout: row 1 title (reportHeader, merged across), row 2 conditions/unit (reportHeader),
row 3 headers (pageHeader), row 4 detail (expanding cell + followers), optional subtotal row, page footer
(本页小计 / 页码), report footer (合计 + 人民币大写 + 签字栏). Styles: a few named styles (`title`, `th`, `td`,
`money` with `format:"#,##0.00"`, `sum`) referenced by `styleRef`; `extends` to derive variants.

## Scripts

- `scripts/list-skeleton.js` — writes a complete list report into the current grid from a column spec
  (optional group column with subtotal rows, totals, page sums, 人民币大写). Args:
  `{dataset, title?, columns:[{title, field?|formula?, widthMm?, format?, align?, total?}], groupField?, groupTitle?, rowNumber?, pageSums?, rmbTotal?}`.
  Requires the dataset to exist (with sampleData or a query) and mode grid; replaces all grid cells.
- `scripts/fit-columns.js` — measures headers and sample values with real font metrics and sets column
  widths to fill the printable width. Args: `{minMm?:10, maxMm?:80, fill?:true, columns?:["B","C"], dryRun?}`.
  Returns per-column needs and an overflow note (then switch to landscape or a larger paper).

## Example

`references/examples/sales-detail-grouped.ig.json` (`read_skill {"name":"grid-report","file":"references/examples/sales-detail-grouped.ig.json"}`):
grouped list with explicit 序号 parent, sorted list inside groups, subtotal rows, conditional highlight,
本页小计 with `PAGE_SUM`, total with `RMB`, and a COUNTIF-style filtered summary cell (大单笔数) read by a
label formula. Reuse its structure; replace data and wording.

## Pitfalls

- Field names are case-sensitive and must exist in the data (`binding.unknown_field`).
- Don't name datasets, parameters or fields like cell refs (`q1`, `A2`, `ab12`): a bare `q1` in a formula is cell Q1.
- Number formats apply to formula cells and to text cells that are exactly one `${…}`; in mixed text
  (`本页 ${PAGE_SUM(G4)} 元`) use `FORMAT_NUM(PAGE_SUM(G4), '#,##0.00')`.
- A wide sheet is sliced into extra horizontal pages (`grid.width_overflow`): fit columns, go landscape, or set
  `pagination.repeatHorizontalHeaderCols`.
- Formulas fail the whole render when they do not parse; verify new ones with `formula_eval` first.
