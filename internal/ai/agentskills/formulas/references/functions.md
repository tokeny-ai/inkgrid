# Function reference (internal/expr, complete list)

Names are case-insensitive. Arguments that are lists (a cell ref with several instances, a dataset) are
flattened by the aggregate functions, and inside an aggregate `dataset.field` is the field of **every** row
(`SUM(items.amount)`, `MAX(sales.price)`, `JOIN(items.sku, '/')`); elsewhere `dataset.field` is the first row.
Results below were produced by the engine.

## Aggregates

| function | result | example → value |
|---|---|---|
| `SUM(x, …)` | sum of the numeric values (text that parses as a number counts; others skipped) | `SUM(G4)` → group/report total |
| `AVG(x, …)` | mean of the numeric values, 6 decimals; 0 when none | `AVG(1,2,4)` → 2.333333 |
| `COUNT(x, …)` | number of values that are not null and not "" | `COUNT(1, null, '')` → 1 |
| `MIN(x, …)` / `MAX(x, …)` | smallest / largest number; null when none | `MAX(G4)` |
| `FIRST(x, …)` / `LAST(x, …)` | first / last value | `FIRST(C4)` |
| `JOIN(list, sep=",")` | non-null values joined | `JOIN(C4, '、')` → 上海、杭州 |

## Grid-only scope functions

| function | result |
|---|---|
| `ROW_NUM()` | 1-based number of this cell's instance in the report (序号) |
| `GROUP_ROW_NUM()` | number within the parent group (restarts per group) |
| `RATIO(part, CELL)` | `part` ÷ sum of all instances of CELL in the same column scope (6 decimals); 0 when the sum is 0 |
| `RANK(part, CELL)` | 1-based rank of `part` among CELL's instances, largest first, ties share (1,2,2,4) |
| `PAGE_NUM()` / `TOTAL_PAGES()` | page number / page count (also in form mode) |
| `PAGE_SUM(CELL)` | sum of CELL's instances on this page |
| `PAGE_COUNT(CELL)` | non-empty instances of CELL on this page |
| `BROUGHT_FORWARD(CELL)` | sum on all previous pages (承前) |
| `CARRY_FORWARD(CELL)` | sum up to and including this page (过次) |

`CELL` must be a bare A1 reference (`G4`), not an expression. Page functions print 0 / 1 in `formula_eval`.

## Numbers

| function | example → value |
|---|---|
| `ROUND(x, places=0)` (half away from zero) | `ROUND(2.345, 2)` → 2.35 |
| `CEIL(x)` / `FLOOR(x)` | `CEIL(1.2)` → 2, `FLOOR(-1.2)` → -2 |
| `ABS(x)` | `ABS(-3)` → 3 |
| `SAFE_DIV(a, b, fallback=0)` | `SAFE_DIV(1, 0, '—')` → — ; 6 decimals |
| `PCT(part, total)` | `PCT(1, 4)` → 0.25 (format `0.0%` to print 25.0%) |
| `FORMAT_NUM(x, pattern)` | `FORMAT_NUM(-1234.567, '¥#,##0.00')` → -¥1,234.57 |
| `RMB(x)` | `RMB(100000.07)` → 壹拾万元零柒分, `RMB(1234.5)` → 壹仟贰佰叁拾肆元伍角整, `RMB(-0.5)` → 负伍角整 |

Division by zero with `/` or `%` yields 0 (no error). `/` keeps 8 decimals.

## Text

| function | example → value |
|---|---|
| `CONCAT(a, b, …)` | `CONCAT('a', 1, true)` → a1true |
| `LEN(s)` (characters; list length for lists) | `LEN('中文ab')` → 4 |
| `SUBSTR(s, start, len?)` (0-based start) | `SUBSTR('ABCDE', 1, 2)` → BC |
| `LPAD(s, n, pad='0')` | `LPAD(42, 6)` → 000042 |
| `TRIM(s)` / `UPPER(s)` / `LOWER(s)` | `UPPER('ab')` → AB |
| `REPLACE(s, old, new)` (all occurrences) | `REPLACE('a-b', '-', '/')` → a/b |
| `MASK_PHONE(s)` | `MASK_PHONE('13918886621')` → 139****6621 |
| `MASK_ID(s)` | `MASK_ID('310115199001011234')` → 310115********1234 |

## Logic and nulls

| function | example → value |
|---|---|
| `IF(cond, a, b?)` (lazy; null when false and no b) | `IF(x > 1, 'a')` → a |
| `cond ? a : b` | `x > 1 ? 'big' : 'small'` |
| `SWITCH(v, k1, r1, k2, r2, …, default?)` | `SWITCH(2, 1, 'a', 2, 'b', 'z')` → b |
| `COALESCE(a, b, …)` (first non-null, non-empty) | `COALESCE(null, '', 'x')` → x |
| `IS_EMPTY(x)` (null or blank) | `IS_EMPTY('  ')` → true |

## Dates

Strings `YYYY-MM-DD`, `YYYY-MM-DD HH:mm:ss`, `YYYY/MM/DD`, RFC 3339 are read as dates.

| function | example → value |
|---|---|
| `TODAY()` / `NOW()` | date at 00:00 / current time |
| `FORMAT_DATE(d, pattern)` | `FORMAT_DATE('2026-12-03', 'YYYY年MM月DD日')` → 2026年12月03日 |
| `YEAR(d)` / `MONTH(d)` / `DAY(d)` | `MONTH('2026/12/03')` → 12 |
| `DATE_ADD(d, n, unit='day')` | `DATE_ADD('2026-01-31', 1, 'month')` → 2026-02-28 (month end clamped) |
| `DATE_DIFF(start, end, unit='day')` | `DATE_DIFF('2026-01-01', '2026-12-03', 'day')` → 336 |

Units: `year/y/年`, `month/m/月`, `week/w/周`, `day/d/日/天`, `hour/h/小时`, `minute/mi/分钟`, `second/s/秒`.
Date pattern tokens: `YYYY YY MM M DD D HH H hh h mm m ss s`; `MM` = month, `mm` = minute; `'text'` is literal.
A date printed without a pattern shows `2026-02-28 00:00:00`.

## Format patterns (`style.format`, `FORMAT_NUM`)

`#,##0.00` thousands + 2 decimals · `#,##0` · `0.000` · `¥#,##0.00` / `#,##0.00元` (prefix/suffix kept) ·
`0.0%` (× 100) · values that round to zero print unsigned. A pattern without `#`/`0` is a date pattern.
