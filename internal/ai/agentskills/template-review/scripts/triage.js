// triage.js — run the check and group its findings into an ordered fix list.
//
// args: { params?: {name: value} }   parameter values for the check (SQL :params)
// returns: { valid, passed, score, pages, widths, groups: [{ order, code, severity, count, refs, lever, sample }] }

const a = args || {};
const rep = ig.check(a.params ? { params: a.params } : {});
const ORDER = [
  "template.empty", "schema.invalid", "render.failed", "binding.unknown_dataset", "binding.unknown_field",
  "expr.syntax_error", "expr.unknown_function", "expr.broken_ref", "expr.eval_error", "expr.error_output",
  "form.out_of_page", "data.empty", "grid.width_overflow", "text.overflow", "text.shrunk", "expr.unknown_ref",
  "expr.unknown_name", "font.too_small", "form.overlap", "style.unknown",
];
const LEVER = {
  "template.empty": "add cells (setCells) or elements (setElements)",
  "schema.invalid": "fix the JSON path named in the message (0-based row/col in raw JSON, merges, ids, enums)",
  "render.failed": "parents cycle / missing parent cell / formula or filter syntax / too many expanded cells",
  "binding.unknown_dataset": "rename to an existing dataset or setDatasets",
  "binding.unknown_field": "use a field from the listed ones; datasource-sql/scripts/audit-bindings.js finds near matches",
  "expr.syntax_error": "fix quotes/parentheses; test with formula_eval",
  "expr.unknown_function": "use a built-in (formulas/references/functions.md); SUMIF/COUNTIF = summary field cell with binding.filter; VLOOKUP = SQL join",
  "expr.broken_ref": "replace #REF! with an existing cell",
  "expr.eval_error": "fix the form expression; test with formula_eval",
  "expr.error_output": "#ERR/#REF! printed: page functions take bare cell refs; read template_check {page} text",
  "form.out_of_page": "moveElements / shrink, or fix paper size and orientation",
  "data.empty": "add sampleData or pass params so the SQL returns rows",
  "grid.width_overflow": "grid-report/scripts/fit-columns.js, landscape/A3, or repeatHorizontalHeaderCols",
  "text.overflow": "content cut with …: widen the column/element, autoHeight rows, wrap or shorter text",
  "text.shrunk": "auto-shrunk text: give it room; shrinkToFit only to accept slight shrinking of single-line names",
  "expr.unknown_ref": "reference the anchor cell of a merge / an existing cell",
  "expr.unknown_name": "bind a field cell and reference it, use ds.field, or declare the parameter",
  "font.too_small": "give the text more room; keep ≥ 7.5pt",
  "form.overlap": "move/resize, or visibleWhen for mutually exclusive elements",
  "style.unknown": "setStyles or fix styleRef",
};
const rank = { error: 0, warning: 1, info: 2 };
const groups = {};
(rep.findings || []).forEach(f => {
  const g = groups[f.code] || (groups[f.code] = { code: f.code, severity: f.severity, count: 0, refs: [], sample: f.message });
  g.count++;
  if (rank[f.severity] < rank[g.severity]) g.severity = f.severity;
  (f.refs || []).forEach(r => { if (g.refs.indexOf(r) < 0 && g.refs.length < 20) g.refs.push(r); });
});
const list = Object.keys(groups).map(k => groups[k]);
list.sort((x, y) => {
  if (rank[x.severity] !== rank[y.severity]) return rank[x.severity] - rank[y.severity];
  const ix = ORDER.indexOf(x.code), iy = ORDER.indexOf(y.code);
  return (ix < 0 ? 99 : ix) - (iy < 0 ? 99 : iy);
});
list.forEach((g, i) => { g.order = i + 1; g.lever = LEVER[g.code] || "see the message"; });
return {
  valid: rep.valid, passed: rep.passed, score: rep.score, pages: rep.pages,
  widths: { page: rep.pageWidthMm, printable: rep.printableWidthMm, content: rep.contentWidthMm, expandedCols: rep.expandedCols },
  datasetNote: rep.datasetNote,
  groups: list,
};
