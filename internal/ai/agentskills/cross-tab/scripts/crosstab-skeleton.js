// crosstab-skeleton.js — replace the current grid with a cross-tab (row groups ↓ × column groups →).
//
// args:
//   dataset     (required) existing dataset name
//   rowFields   (required) 1-3 fields expanding down, outermost first, e.g. ["region","city"]
//   colField    (required) field expanding right, e.g. "quarter" (sorted ascending)
//   valueField  (required) field aggregated at each intersection
//   summaryOp   ("sum") sum | avg | count | min | max
//   rowTitles   header titles of the row fields (default: field names)
//   colTitle    / valueTitle   diagonal header titles (default colField / none)
//   valueFormat ("#,##0.00")   emptyValue ("—")
//   rowTotal (true)  colTotal (true)  subtotals (true when 2+ rowFields)  ratio (false)  rmbTotal (false)
//   title       report title (default: template name)
//   valueWidthMm (26)
// returns: { refs, rows, columns, check }

const a = args || {};
const rowFields = Array.isArray(a.rowFields) ? a.rowFields : [];
if (!a.dataset || !rowFields.length || !a.colField || !a.valueField) {
  throw new Error("args.dataset, rowFields, colField and valueField are required");
}
if (rowFields.length > 3) throw new Error("use at most 3 row fields");
const v = ig.read({ sections: ["meta", "page", "datasets", "grid"] });
if (v.meta.mode !== "grid" || !v.grid) throw new Error("the template is not in grid mode: template_write a grid template first");
if (!(v.datasets || []).some(d => d.name === a.dataset)) {
  throw new Error("dataset " + a.dataset + " not found; datasets: " + (v.datasets || []).map(d => d.name).join(", "));
}

const colName = i => { let s = ""; i++; while (i > 0) { const m = (i - 1) % 26; s = String.fromCharCode(65 + m) + s; i = Math.floor((i - 1) / 26); } return s; };
const op = a.summaryOp || "sum";
const valueFormat = a.valueFormat === undefined ? "#,##0.00" : a.valueFormat;
const rowTotal = a.rowTotal !== false;
const colTotal = a.colTotal !== false;
const subtotals = rowFields.length > 1 && a.subtotals !== false;
const ratio = !!a.ratio && rowTotal;
const rowTitles = a.rowTitles || rowFields;

// ---- columns
const cols = rowFields.map((f, i) => ({ role: "row", field: f, title: rowTitles[i] || f, widthMm: 28 }));
cols.push({ role: "value", widthMm: a.valueWidthMm || 26 });
if (rowTotal) cols.push({ role: "total", title: "合计", widthMm: 30 });
if (ratio) cols.push({ role: "ratio", title: "占比", widthMm: 18 });
cols.forEach((c, i) => { c.letter = colName(i); });
const nRow = rowFields.length;
const V = cols[nRow];
const T = cols.filter(c => c.role === "total")[0];
const R = cols.filter(c => c.role === "ratio")[0];

// ---- rows (1-based)
const rows = [{ band: "reportHeader", h: 12, key: "title" }, { band: "pageHeader", h: 14, key: "header" }, { band: "detail", h: 8, key: "detail" }];
if (subtotals) rows.push({ band: "detail", h: 8, key: "subtotal" });
if (colTotal) rows.push({ band: "reportFooter", h: 9, key: "total" });
if (colTotal && a.rmbTotal) rows.push({ band: "reportFooter", h: 9, key: "rmb" });
const rowNo = key => rows.findIndex(r => r.key === key) + 1;
const rH = rowNo("header"), rD = rowNo("detail"), rS = rowNo("subtotal"), rT = rowNo("total"), rM = rowNo("rmb");
const at = (c, r) => c.letter + r;
const vRef = at(V, rD);
const tRef = T ? at(T, rD) : "";
const rRef = R ? at(R, rD) : "";
const outer = at(cols[0], rD);

// ---- cells
const cells = [];
const put = (c, r, o) => cells.push(Object.assign({ ref: at(c, r) }, o));
const fmt = f => (f ? { format: f } : undefined);
put(cols[0], 1, { kind: "text", value: a.title || v.meta.name || "交叉汇总表", colSpan: cols.length, styleRef: "ctTitle" });

const diagTitles = [rowTitles.join(" / "), a.colTitle || a.colField];
if (a.valueTitle) diagTitles.splice(1, 0, a.valueTitle);
put(cols[0], rH, { kind: "diagonal", diagonal: { titles: diagTitles }, colSpan: nRow, styleRef: "ctHead" });
put(V, rH, { kind: "field", binding: { dataset: a.dataset, field: a.colField, mode: "group", sort: [{ field: a.colField, dir: "asc" }] }, expand: "right", styleRef: "ctHead" });
if (T) put(T, rH, { kind: "text", value: T.title, styleRef: "ctHead" });
if (R) put(R, rH, { kind: "text", value: R.title, styleRef: "ctHead" });

cols.slice(0, nRow).forEach((c, i) => put(c, rD, {
  kind: "field", binding: { dataset: a.dataset, field: c.field, mode: "group" }, expand: "down", styleRef: i === 0 ? "ctGroup" : "ctItem",
}));
put(V, rD, { kind: "field", binding: { dataset: a.dataset, field: a.valueField, mode: "summary", summaryOp: op }, emptyValue: a.emptyValue === undefined ? "—" : a.emptyValue, styleRef: "ctNum", style: fmt(valueFormat) });
if (T) put(T, rD, { kind: "formula", formula: "=SUM(" + vRef + ")", topParent: "none", styleRef: "ctRowSum", style: fmt(valueFormat) });
if (R) put(R, rD, { kind: "formula", formula: "=RATIO(" + tRef + ", " + tRef + ")", topParent: "none", styleRef: "ctPct" });

if (subtotals) {
  // the outer group cell merges over its subtotal row; label in the next row-field column
  put(cols[1], rS, { kind: "formula", formula: "=" + outer + " + \" 小计\"", leftParent: outer, colSpan: nRow - 1, styleRef: "ctSubL" });
  put(V, rS, { kind: "formula", formula: "=SUM(" + vRef + ")", leftParent: outer, styleRef: "ctSub", style: fmt(valueFormat) });
  if (T) put(T, rS, { kind: "formula", formula: "=SUM(" + tRef + ")", leftParent: outer, topParent: "none", styleRef: "ctSub", style: fmt(valueFormat) });
  if (R) put(R, rS, { kind: "formula", formula: "=SUM(" + rRef + ")", leftParent: outer, topParent: "none", styleRef: "ctSubPct" });
}
if (colTotal) {
  put(cols[0], rT, { kind: "text", value: "合　计", colSpan: nRow, styleRef: "ctTotalL" });
  put(V, rT, { kind: "formula", formula: "=SUM(" + vRef + ")", leftParent: "none", styleRef: "ctTotal", style: fmt(valueFormat) });
  if (T) put(T, rT, { kind: "formula", formula: "=SUM(" + tRef + ")", leftParent: "none", topParent: "none", styleRef: "ctTotal", style: fmt(valueFormat) });
  if (R) put(R, rT, { kind: "formula", formula: "=SUM(" + rRef + ")", leftParent: "none", topParent: "none", styleRef: "ctTotalPct" });
  if (rM) put(cols[0], rM, { kind: "formula", formula: "=\"合计人民币（大写）：\" + RMB(SUM(" + (T ? tRef : vRef) + "))", colSpan: cols.length, leftParent: "none", topParent: "none", styleRef: "ctTotalL", style: { align: "left" } });
}

// ---- ops
const oldRows = Object.keys(v.grid.rows || {}).length;
const oldCols = Object.keys(v.grid.columns || {}).length;
const ops = [];
if (oldRows && oldCols) ops.push({ op: "clearCells", refs: ["A1:" + colName(oldCols - 1) + oldRows] });
if (oldRows > rows.length) ops.push({ op: "deleteRows", at: String(rows.length + 1), count: oldRows - rows.length });
if (oldRows < rows.length) ops.push({ op: "insertRows", at: String(oldRows + 1), count: rows.length - oldRows });
if (oldCols > cols.length) ops.push({ op: "deleteCols", at: colName(cols.length), count: oldCols - cols.length });
if (oldCols < cols.length) ops.push({ op: "insertCols", at: colName(oldCols), count: cols.length - oldCols });
const rowPatch = {};
rows.forEach((r, i) => { rowPatch[String(i + 1)] = { band: r.band, heightMm: r.h }; });
const widths = {};
cols.forEach(c => { widths[c.letter] = c.widthMm; });
ops.push({ op: "setRows", rows: rowPatch });
ops.push({ op: "setCols", widths });
ops.push({ op: "setPagination", pagination: { repeatHorizontalHeaderCols: nRow } });
const thin = { width: 0.2, color: "#475569" };
const med = { width: 0.3, color: "#1E293B" };
ops.push({ op: "setStyles", styles: {
  ctTitle: { fontSize: 15, bold: true, align: "center", valign: "middle" },
  ctHead: { fontSize: 9.5, bold: true, align: "center", valign: "middle", bgColor: "#EFF6FF", color: "#1E3A8A", border: { all: med } },
  ctGroup: { fontSize: 9.5, bold: true, align: "center", valign: "middle", bgColor: "#F8FAFC", border: { all: thin } },
  ctItem: { fontSize: 9, align: "left", valign: "middle", border: { all: thin } },
  ctNum: { fontSize: 9, align: "right", valign: "middle", border: { all: thin } },
  ctRowSum: { extends: "ctNum", bold: true, bgColor: "#F8FAFC" },
  ctPct: { extends: "ctNum", format: "0.0%", color: "#0369A1" },
  ctSub: { extends: "ctNum", bold: true, bgColor: "#F1F5F9" },
  ctSubL: { extends: "ctSub", align: "center" },
  ctSubPct: { extends: "ctSub", format: "0.0%" },
  ctTotal: { fontSize: 9.5, bold: true, align: "right", valign: "middle", bgColor: "#DBEAFE", color: "#1E3A8A", border: { all: med } },
  ctTotalL: { extends: "ctTotal", align: "center" },
  ctTotalPct: { extends: "ctTotal", format: "0.0%" },
} });
cells.forEach(c => { if (c.style === undefined) delete c.style; });
ops.push({ op: "setCells", cells });

const res = ig.edit({ ops, stepLabel: "生成交叉表骨架" });
return {
  refs: { colHeader: at(V, rH), value: vRef, rowTotal: tRef || undefined, ratio: rRef || undefined, rowGroups: cols.slice(0, nRow).map(c => at(c, rD)) },
  rows: rows.map((r, i) => (i + 1) + " " + r.band + " (" + r.key + ")"),
  columns: cols.map(c => c.letter + " " + (c.title || c.field || "value") + " " + c.widthMm + "mm"),
  check: res && res.check ? { score: res.check.score, passed: res.check.passed, expandedCols: res.check.expandedCols, findings: res.check.findings } : undefined,
};
