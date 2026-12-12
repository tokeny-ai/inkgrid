---
name: datasource-sql
description: Connecting templates to workspace data — exploring datasources (datasource_list / datasource_schema / datasource_query), writing read-only SQL for SQLite/MySQL/PostgreSQL, sql/http/csv/push datasets, report parameters bound as :name, sample data, auditing bindings against real columns. Load before creating or changing any dataset or when fields print empty.
---

# Datasources and SQL

## Explore first

1. `datasource_list` → `{datasources:[{id, name, type}]}` (`sqlite` | `mysql` | `postgres` | `http` | `csv`).
2. `datasource_schema {datasourceId, tables?}` → tables with column names and types. Large databases: list once,
   then narrow with `tables`.
3. `datasource_query {datasourceId, sql, limit}` (≤ 50 rows) to see real values: codes vs names, date formats,
   NULLs, how many distinct values a group/column field has.
   Script: `run_script {"skill":"datasource-sql","script":"scripts/explore.js","args":{"datasourceId":"…","tables":["orders","order_items"],"rows":3}}`
   returns columns plus sample rows of several tables in one call.

No datasource, or the user just describes the data: use a `push` dataset with realistic `sampleData`; the
caller pushes rows at print time under the dataset name.

## Datasets (`template.datasets[]`)

| type | fields | rows come from |
|---|---|---|
| `sql` | `datasourceId`, `query` | the query, run at every render (read-only) |
| `http` | `datasourceId`, `jsonPath` (`data.items`, dot path) | the HTTP datasource's JSON |
| `csv` | `datasourceId` | the CSV datasource |
| `push` | — | the render request (`datasets: {name: [rows]}`) |

Always keep 3-10 rows of `sampleData` on every dataset (copy them from `datasource_query`): the designer
preview, `formula_eval` and fallbacks use them, and checks need fields to validate bindings. Upsert with
`setDatasets {datasets:[{name, type, datasourceId, query, sampleData}]}` (whole dataset replaced).
`template_check` runs the real queries (≤ 200 rows each) and falls back to sample data with a `datasetNote`
when the query fails.

## SQL rules

- One `SELECT` or `WITH … SELECT` statement; writes, DDL, `INTO`, `PRAGMA`, `ATTACH`, file functions, stacked
  statements are rejected (`inkgrid.datasource.readonly_violation`). Transactions are read-only.
- Name every output column as the template will bind it; keep names ASCII camelCase or snake_case.
  PostgreSQL folds unquoted aliases to lower case (`AS orderNo` → `orderno`): quote them (`AS "orderNo"`) or use
  snake_case.
- Do the heavy lifting in SQL: joins, filters, `GROUP BY` aggregation, `ORDER BY` (group order in the report is
  first-seen order). Cross-tab columns from dates: aggregate to month/quarter in SQL.
- Totals over a whole dataset need no SQL: `SUM(items.amount)` works in grid and form expressions. Compute in SQL
  only what the template cannot: running balances (对账单余额), ranks within partitions, per-document totals in a batch.
- Parameters: write `:paramName` in the query and declare the parameter (`setParams`) with a `defaultValue`.
  Values come from the render request; a parameter the caller leaves out binds its `defaultValue` (renders and
  `template_check` alike), and one without either binds NULL — `WHERE d >= :startDate` then returns no rows.
  Check other values with `template_check {"params":{"startDate":"2026-11-01"}}`.
  `datasource_query` has no parameters: test with literal values.
- Optional filters: `WHERE (:dept IS NULL OR dept = :dept)` (PostgreSQL: `(:dept::text IS NULL OR dept = :dept)`).

Dialect specifics (date functions, concatenation, quoting, type quirks): `references/dialects.md`.

## Binding

- Grid: field cells `binding: {dataset, field}` (skill `grid-report`); header values via a one-row dataset and
  `${head.customer}` text, or `summaryOp:"first"`.
- Form: `${head.field}` text, and `table` elements whose column values are `${field}` of the table's dataset.
- Master-detail on two datasets: grid group cell on the master + detail list cell with
  `binding.filter: "orderId == parent"` — or simpler, one joined SQL query and group on the master key.
- After changing a query: run `scripts/audit-bindings.js` (`run_script {"skill":"datasource-sql","script":"scripts/audit-bindings.js"}`).
  It runs each sql dataset's query (limit 5, literals from parameter defaults) and lists bindings, `${ds.field}`
  references and table columns whose field is not a returned column, with near matches (case/underscore), and
  numbers that arrive as text.

## Pitfalls

- `binding.unknown_field` after switching to SQL is almost always an alias case mismatch.
- MySQL/PostgreSQL `DECIMAL` values arrive as strings — fine for formulas and formats, but keep them numeric in
  `sampleData` too.
- Dates arrive as strings or timestamps; format them with `style.format: "YYYY-MM-DD"` or `FORMAT_DATE`, or in SQL.
- Never put user-specific literal values into the query when they are report inputs: use parameters.
