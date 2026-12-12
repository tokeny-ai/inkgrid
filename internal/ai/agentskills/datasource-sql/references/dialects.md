# SQL dialect cheat sheet (read-only reporting queries)

All three: one `SELECT`/`WITH` statement, `LIMIT n`, `COALESCE`, `CASE WHEN`, `GROUP BY`, window functions
(`SUM(x) OVER (…)`, SQLite ≥ 3.25), CTEs. Parameters are `:name` in every dialect (InkGrid rewrites them to
`?` / `$n`); a parameter inside quotes (`':name'`) is **not** bound.

| task | SQLite | MySQL 8 | PostgreSQL |
|---|---|---|---|
| identifier quoting | `"col"` | `` `col` `` | `"col"` (unquoted names fold to lower case) |
| string concat | `a \|\| b` | `CONCAT(a, b)` | `a \|\| b` / `CONCAT(a, b)` |
| month bucket | `strftime('%Y-%m', d)` | `DATE_FORMAT(d, '%Y-%m')` | `to_char(d, 'YYYY-MM')` |
| quarter | `strftime('%Y', d) \|\| ' Q' \|\| ((CAST(strftime('%m', d) AS INTEGER) + 2) / 3)` | `CONCAT(YEAR(d), ' Q', QUARTER(d))` | `to_char(d, 'YYYY "Q"Q')` |
| date only | `date(d)` | `DATE(d)` | `d::date` |
| today | `date('now', 'localtime')` | `CURDATE()` | `CURRENT_DATE` |
| first day of month | `date(d, 'start of month')` | `DATE_FORMAT(d, '%Y-%m-01')` | `date_trunc('month', d)::date` |
| add days | `date(d, '+7 day')` | `DATE_ADD(d, INTERVAL 7 DAY)` | `d + INTERVAL '7 day'` |
| null default | `IFNULL(x, 0)` | `IFNULL(x, 0)` | `COALESCE(x, 0)` |
| decimal cast | `CAST(x AS REAL)` (floating) | `CAST(x AS DECIMAL(18,2))` | `x::numeric(18,2)` |
| row number | `ROW_NUMBER() OVER (ORDER BY …)` | same | same |
| case-insensitive like | `LIKE` (ASCII only) | `LIKE` (collation) | `ILIKE` |
| typed parameter | `:d` | `:d` | `:d::date`, `:n::numeric`, `:s::text` (needed in `IS NULL` tests) |

## Type quirks seen by templates

- MySQL / PostgreSQL `DECIMAL`/`NUMERIC` arrive as strings (`"1234.50"`); InkGrid formulas and formats read
  them as numbers. SQLite money stored as REAL can show binary noise — `ROUND(x, 2)` in SQL.
- Dates: SQLite returns text; MySQL `DATE`/`DATETIME` usually text; PostgreSQL timestamps arrive as timestamps.
  Format in the template (`style.format: "YYYY-MM-DD"`) or in SQL.
- Booleans: SQLite 0/1, MySQL 0/1, PostgreSQL true/false. Map to 是/否 in SQL (`CASE WHEN flag THEN '是' ELSE '否' END`).

## Patterns

Header + detail of one document (form or grid 单据):
```sql
-- dataset "doc" (one row): totals computed in SQL
SELECT o.no AS "no", o.order_date AS "date", c.name AS customer,
       (SELECT SUM(qty * price) FROM order_items i WHERE i.order_id = o.id) AS total
FROM orders o JOIN customers c ON c.id = o.customer_id
WHERE o.no = :orderNo
-- dataset "items"
SELECT sku, name, unit, qty, price, qty * price AS amount
FROM order_items WHERE order_id = (SELECT id FROM orders WHERE no = :orderNo) ORDER BY line_no
```

Cross-tab source (keep it long/narrow; the grid pivots):
```sql
SELECT region, city, strftime('%Y', d) || ' Q' || ((CAST(strftime('%m', d) AS INTEGER) + 2) / 3) AS quarter,
       SUM(amount) AS amount
FROM sales WHERE d BETWEEN :startDate AND :endDate
GROUP BY region, city, quarter ORDER BY region, city, quarter
```

Optional filter parameter: `WHERE (:dept IS NULL OR dept = :dept)`.
Opening balance + movements (对账单): a `UNION ALL` of a balance row and detail rows with a `sort` column, ordered by it.
