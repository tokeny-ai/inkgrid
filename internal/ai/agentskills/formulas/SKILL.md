---
name: formulas
description: The InkGrid expression language — formula cells, ${…} text interpolation, binding filters, conditional-style `when`, form `visibleWhen`; operators, cell references and their scope, every built-in function with signature and example, number/date formats; verifying with formula_eval. Load before writing or fixing any non-trivial expression.
---

# Formulas and expressions

One small, safe expression language (no loops, no assignments, decimal arithmetic) is used everywhere:

| where | written as | names available |
|---|---|---|
| grid `formula` cell | `=E4 * F4` (leading `=` optional) | cell refs (scoped), parameters, datasets (lists), `ROW_NUM()`, page functions |
| grid `text` cell, barcode/qrcode value | `合计：${SUM(G4)} 元` | same as formula cells |
| `binding.filter` | `status == '已审核' && amount > minAmount` | the row's fields (bare), parameters, `parent` |
| `conditionalStyles[].when` | `value < 0` | `value` (this cell), cell refs, parameters, `ROW_NUM()` |
| form text / barcode / qrcode `value` | `${doc.customer}` | parameters, datasets (lists), `PAGE_NUM()`, `TOTAL_PAGES()` |
| form `visibleWhen` | `PAGE_NUM() == TOTAL_PAGES()` | same as form values |
| form table column `value` | `${qty * price}` | the row's fields (bare), parameters, datasets, `ROW_NUM()` |

## Syntax

- Literals: numbers `12.5`, strings `'text'` or `"text"` (`\n`, `\'` escapes), `true`, `false`, `null`.
  No list/array literals.
- Operators (low → high): `? :` · `||` · `&&` · `==` `=` `!=` `<>` · `<` `<=` `>` `>=` · `+` `-` · `*` `/` `%` · unary `-` `!`.
  `=` compares (same as `==`). `+` adds numbers and numeric text (`'1234.50' + '650'` → 1884.5) and concatenates
  only when one side is non-numeric text (`"No." + 5` → No.5). Join digit strings with `CONCAT('00', '12')`.
- Members: `doc.customer` (a dataset's **first row**), `items[2].name` (0-based row), `doc[0]['客户 名称']` for
  names with spaces. Chinese identifiers work bare (`数量 * 单价` in a filter or table column).
- Inside `SUM AVG COUNT MIN MAX FIRST LAST JOIN`, `dataset.field` is the **whole column**:
  `SUM(items.amount)` totals every row, `JOIN(items.sku, '、')` lists them; outside an aggregate it is the first row.
- Comparisons are numeric when both sides parse as numbers, otherwise text; null is smallest.
- Division by zero gives 0. Unknown names evaluate to null (check reports `expr.unknown_name`).
- Unknown functions and syntax errors fail the render — always verify new expressions.

## Cell references (grid)

`G4` means the instances of template cell G4 visible from the current cell:
- same parent instance (same data row) → the single value: `=E4 * F4`;
- the current cell's group (subtotal row with `leftParent` = the group cell) → all G4 of that group: `=SUM(G4)`;
- no parent (header/footer rows) → every instance: `=SUM(G4)`, `=COUNT(C4)`, `=MAX(G4)`;
- cross-tab: also restricted by the column instance (`topParent`).
A list of instances used where one value is expected prints joined with ", " — wrap it in an aggregate.
Evaluation order follows references, so a header may show `${SUM(G4)}` computed from detail cells below it.

## Functions

Aggregates `SUM AVG COUNT MIN MAX FIRST LAST JOIN` · scope `ROW_NUM GROUP_ROW_NUM RATIO RANK` · pages
`PAGE_NUM TOTAL_PAGES PAGE_SUM PAGE_COUNT BROUGHT_FORWARD CARRY_FORWARD` · numbers `ROUND CEIL FLOOR ABS SAFE_DIV PCT FORMAT_NUM RMB` ·
text `CONCAT LEN SUBSTR LPAD TRIM UPPER LOWER REPLACE MASK_PHONE MASK_ID` · logic `IF SWITCH COALESCE IS_EMPTY` ·
dates `TODAY NOW FORMAT_DATE YEAR MONTH DAY DATE_ADD DATE_DIFF`.
Signatures, edge cases and tested examples: `references/functions.md`.

Common recipes:
- 金额 = 数量 × 单价, 2 decimals: `=ROUND(E4 * F4, 2)` with `style.format: "#,##0.00"`
- 含税: `=ROUND(G4 * (1 + taxRate), 2)` (parameter `taxRate` = 0.13)
- 占比: `=RATIO(G4, G4)` with format `0.0%`; 环比: `=SAFE_DIV(C4 - B4, B4)`
- 大写: `="人民币（大写）：" + RMB(SUM(G4))` (grid) · `${RMB(SUM(items.amount))}` (form)
- SUMIF / COUNTIF (grid): not a function — a summary field cell with a filter,
  `{"kind":"field","binding":{"dataset":"orders","field":"amount","mode":"summary","summaryOp":"sum","filter":"status == '已付'"}}`
  (per group with a `leftParent`, whole report with `leftParent:"none"`; see skill `grid-report`)
- 状态文字: `=SWITCH(E4, 1, '待审核', 2, '已审核', '未知')`
- 账龄: `=DATE_DIFF(D4, TODAY(), 'day')`; 到期日: `=FORMAT_DATE(DATE_ADD(D4, 30), 'YYYY-MM-DD')`
- 隔行底色 when: `ROW_NUM() % 2 == 0`
- 单号补零: `="SO" + LPAD(no, 6)`

## Verify with formula_eval

`formula_eval {expr, row?, params?, dataset?}` evaluates with the working template's parameters (defaults) and
sample datasets; `dataset` uses that dataset's first sample row as `row` (bare field names); `${…}` text is
interpolated. Cell references (`G4`) do not exist outside a rendered report: check those with
`template_check` (findings `expr.*`, or `template_check {page}` to read the printed text).
Batch check: `run_script {"skill":"formulas","script":"scripts/try-formulas.js","args":{"dataset":"sales","exprs":["ROUND(qty * price, 2)","RMB(1234.5)"]}}`.

## Pitfalls

- `FORMAT_NUM`/`FORMAT_DATE` return text: aggregate before formatting, never `SUM(FORMAT_NUM(…))`.
- A text cell that is exactly one `${…}` keeps the number, so `style.format` applies (`${PAGE_SUM(G4)}`); text
  mixed with `${…}` is plain text — format inside: `合计 ${FORMAT_NUM(SUM(G4), '#,##0.00')} 元`.
- Page functions need a bare cell ref: `PAGE_SUM(G4)`, not `PAGE_SUM(E4 * F4)` — make a cell for the product.
- Names that look like cell refs (`q1`, `ab12`) are cell references; avoid them as fields/parameters.
- Text compared to numbers: `'10' > '9'` is numeric (both parse); `'A10' > 'A9'` is text order.
- `+` with numeric text adds: concatenating codes/numbers like `'2026' + '12'` gives 2038 — use `CONCAT`.
