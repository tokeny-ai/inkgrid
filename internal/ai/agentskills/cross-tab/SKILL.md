---
name: cross-tab
description: Cross-tab / pivot reports (交叉表、矩阵报表、透视表): row groups expanding down × column groups expanding right, intersection aggregates, row/column totals, subtotals, ratios, diagonal headers, wide-sheet slicing. Load with grid-report when the user wants dimensions across the top.
---

# Cross-tabs

A cross-tab is a grid template where one header cell expands **right** (one column per distinct value) and
one or more cells in the detail row expand **down**; the cell at their intersection aggregates the rows that
belong to both. Read skill `grid-report` first for coordinates, bands and parents.

## Anatomy (template rows/cols, 1-based A1)

```
        A                 B              C                     D          E
  3  [diagonal A3:B3: 品类/产品 · 季度]  quarter →(group,right)  年度合计     占比
  4  category ↓(group)  product ↓(group) amount (summary sum)   =SUM(C4)   =RATIO(D4, D4)
  5  (merged by A4)     =A4+" 小计"      =SUM(C4)               =SUM(D4)   =SUM(E4)      ← leftParent A4
  6  季度总计 (A6:B6)                    =SUM(C4)               =SUM(D4)   =SUM(E4)      ← leftParent none
```

- C3: `{"kind":"field","binding":{"dataset":"sales","field":"quarter","mode":"group","sort":[{"field":"quarter"}]},"expand":"right"}`.
  Right-expanding cells default to `mode:"group"`; always `sort` time-like columns (first-seen order otherwise).
- A4/B4: `expand:"down"`, `mode:"group"`; B4 nests under A4 automatically (`leftParent` auto).
- C4: `{"kind":"field","binding":{"dataset":"sales","field":"amount","mode":"summary","summaryOp":"sum"},"emptyValue":"—"}` —
  `leftParent` auto = B4, `topParent` auto = C3. Its rows = rows(B4 instance) ∩ rows(C3 instance).
  `summaryOp`: `sum|avg|count|min|max|first`. Add `binding.filter` (`"status == '已付'"`) to aggregate only matching
  rows of each intersection, e.g. a second value column 其中已付.
- Cells to the right of the expanding column that must **not** repeat per column (row total, ratio) need
  `topParent:"none"`; cells in the total row that must not follow a row group need `leftParent:"none"`.
- Cells in a column under C3 inherit `topParent` C3 automatically and repeat per column (subtotal/total rows).
- Headers above or beside a right-expanding cell without a parent stretch across all its instances.
- Several header levels (年 → 季度): put the outer group in row 3 (`expand:"right"`) and the inner in row 4 of
  the **same column** (`expand:"right"`, `topParent` auto); the outer merges over its children.

## Totals and ratios

- Row total: `=SUM(C4)` in D4 (`topParent:"none"`) sums C4 instances of the same row.
- Column total row (no left parent): `=SUM(C4)` per column; grand total `=SUM(D4)`.
- Group subtotal row: any cell of the row with `leftParent` = the outer group cell (A4) makes the row repeat
  after each group (see grid-report). Its column cells keep `topParent` auto.
- `RATIO(D4, D4)` = this row's D4 ÷ sum of all D4 (share of total); `RANK(D4, D4)` = 1-based rank, largest first.
  Share within a column: `RATIO(C4, C4)` in a cell under C3.
- Percent display: `style.format: "0.0%"` (value is a fraction).

## Diagonal header (斜线表头)

`kind:"diagonal"`, `diagonal.titles`: 2 titles `[rowDimension, columnDimension]` (bottom-left, top-right) or 3
titles `[rowDimension, measure, columnDimension]` (bottom-left, bottom-right, top-right). Usually merged over
the row-dimension columns (`colSpan`) in the header row; give the row ≥ 12mm height and the cell ≥ 35mm width
for 3 titles, otherwise the titles shrink. The line colour follows the style's bottom border colour.

## Width

Expanded width = fixed columns + (instances × width of the expanding column). Estimate instances from the
data (`datasource_query` with `SELECT COUNT(DISTINCT quarter)`, or the sample). When it does not fit:
narrow the expanding column, landscape, A3, or `pagination.repeatHorizontalHeaderCols: <number of row
dimension columns>` so each horizontal slice repeats the row headers. `template_check` reports
`expandedCols` and `grid.width_overflow` with the expanded width.

## Script

`scripts/crosstab-skeleton.js` replaces the current grid with a cross-tab:
`run_script {"skill":"cross-tab","script":"scripts/crosstab-skeleton.js","args":{"dataset":"sales","rowFields":["category","product"],"colField":"quarter","valueField":"amount"}}`.
More args: `rowTitles`, `colTitle`, `valueTitle`, `summaryOp` ("sum"), `valueFormat` ("#,##0.00"),
`emptyValue` ("—"), `rowTotal` (true), `colTotal` (true), `subtotals` (true when 2+ row fields), `ratio` (false),
`rmbTotal` (false), `title`, `valueWidthMm` (26). Then adjust wording/styles and run `template_check`.

## Example

`references/examples/category-quarter-crosstab.ig.json`: two row levels, sorted quarter columns, 3-title diagonal
header, empty intersections as “—”, conditional colours, category subtotal rows, row totals, shares, column
totals and 人民币大写 grand total.

## Pitfalls

- Forgetting `topParent:"none"` on the row-total column makes it repeat under every quarter.
- A value cell bound with `mode:"list"` prints only the first row of the intersection; use `summary`.
- Do not bind the value cell to another dataset than its parents: the intersection only works on one dataset.
- Data where the column field has many values (dates) explodes the width: aggregate in SQL first (month, quarter).
