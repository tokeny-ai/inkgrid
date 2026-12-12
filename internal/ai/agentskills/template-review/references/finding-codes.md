# Check finding codes

| code | severity | meaning | usual fix |
|---|---|---|---|
| `template.empty` | error | no grid cells / no form elements: prints a blank page | add content (`setCells` / `setElements`) |
| `schema.invalid` | error | structure invalid; message names the JSON path (`$.grid.cells[3]`) and refs the cell/element | overlapping merges, cell outside the sheet (raw `row`/`col` are 0-based), duplicate element id, unknown `kind`/`expand`/`mode`/`summaryOp`, diagonal without 2-3 titles, field cell without dataset/field, `pageBreakAfterGroupCell` not an expand-down cell, margins larger than paper |
| `render.failed` | error | render error (refs from the message) | cyclic parents (`inkgrid.grid.cyclic_parent`: A's parent is B and B's is A), parent ref without a cell, formula/filter syntax error, > 500 000 expanded cells (a cross-tab on a high-cardinality field) |
| `binding.unknown_dataset` | error | binding/table/chart names a dataset that does not exist | fix the name or `setDatasets` |
| `binding.unknown_field` | error | field not in the data (lists available fields) | alias/case mismatch (PostgreSQL folds to lower case), typo; run `audit-bindings.js` of `datasource-sql` |
| `expr.syntax_error` | error | expression does not parse (message has the position) | quotes, parentheses, `:` of `? :`; test with `formula_eval` |
| `expr.unknown_function` | error | a function name the engine does not have (`VLOOKUP`, `SUMIF`, `COUNTIF`, `TEXT`, `DATEDIF`…) | use a built-in (`references/functions.md` of skill `formulas`): `SUMIF`/`COUNTIF` → a field cell with `mode:"summary"`, `summaryOp` and `binding.filter` (skill `grid-report`), `TEXT` → `FORMAT_NUM`/`FORMAT_DATE`, `DATEDIF` → `DATE_DIFF`, `VLOOKUP` → join in SQL |
| `expr.broken_ref` | error | expression contains `#REF!`: a referenced row/column was deleted | rewrite the reference |
| `expr.eval_error` | error | form expression fails (e.g. bad DATE_ADD unit) | fix with `formula_eval` |
| `expr.error_output` | error | the page prints `#ERR` or `#REF!`: an expression failed at render time (often a page function) | page functions take a bare cell ref; check the text with `template_check {page}` |
| `form.out_of_page` | error | element exceeds the paper | `moveElements` or shrink; check paper size/orientation |
| `grid.width_overflow` | warning (info with `repeatHorizontalHeaderCols`) | columns (or expanded columns) wider than printable width → extra horizontal pages | `setCols`, fit-columns script, landscape/A3, smaller margins, `repeatHorizontalHeaderCols` for wide cross-tabs |
| `text.overflow` | warning | content is **lost**: even at the 6pt minimum the text did not fit and was cut with “…” (message: needed vs available mm, count) | widen the column/element, more row height or `autoHeight`, shorter text, wrap |
| `text.shrunk` | warning when shrunk below 75% of the designed size, else info | text did not fit and the engine shrank it (message: from → to pt); cells with `shrinkToFit: true` are exempt | give it room (column width, row height); accept small shrinking by setting `shrinkToFit: true` on that style — only for single-line names/addresses, not to silence real crowding |
| `font.too_small` | warning | font < 6pt (set, or shrunk) | more room; ≥ 7.5pt for print |
| `data.empty` | warning (info when unused) | a used dataset has no rows (no sampleData, query returned nothing) | add sampleData, pass `params` to the check, fix the WHERE clause |
| `expr.unknown_ref` | warning | a cell ref points where no cell starts (empty or inside a merge) | refer to the anchor cell of the merge or the real cell |
| `expr.unknown_name` | warning | a name is not a parameter, dataset, field or cell: evaluates to null | grid formulas cannot use bare field names — bind a field cell and reference it, or `ds.field`; declare parameters |
| `form.overlap` | warning | two text/barcode/qr/table elements overlap (> 0.3mm) | move/resize; mutually exclusive elements get `visibleWhen` |
| `style.unknown` | warning | `styleRef` names a missing style | `setStyles` or fix the name |

Score: 100 − 30 × errors − 8 × warnings (info free). `passed` needs no errors and no warnings.
