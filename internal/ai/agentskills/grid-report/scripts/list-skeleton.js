// list-skeleton.js — replace the current grid with a complete list report built from a column spec.
//
// args:
//   dataset     (required) existing dataset name
//   columns     (required) [{ title, field? | formula?, widthMm?, format?, align?, total? }]
//               formula may use {field} placeholders for other columns' detail cells: "={qty} * {price}"
//               total: true adds group subtotal / page sum / grand total for that column
//   title       report title (default: template name)
//   subtitle    second header line, may contain ${param}
//   groupField  optional field to group by (left column, merged per group, subtotal row after each group)
//   groupTitle  header of the group column (default groupField)
//   rowNumber   (true) leading 序号 column
//   pageSums    (true) page footer 本页小计 with PAGE_SUM for total columns
//   rmbTotal    (true) grand total label in 人民币大写 of the last total column formatted with 2 decimals
//   fixedRows   (0) > 0: fixed detail rows per page, padded with blank rows (needs no group)
//   fitWidth    (true) scale widths to the printable width
// returns: { refs: {field: "C4"}, rows, columns, check }

const a = args || {};
if (!a.dataset || !Array.isArray(a.columns) || a.columns.length === 0) {
  throw new Error("args.dataset and args.columns are required");
}
const v = ig.read({ sections: ["meta", "page", "datasets", "grid"] });
if (v.meta.mode !== "grid" || !v.grid) throw new Error("the template is not in grid mode: template_write a grid template first");
const ds = (v.datasets || []).filter(d => d.name === a.dataset)[0];
if (!ds) throw new Error("dataset " + a.dataset + " not found; datasets: " + (v.datasets || []).map(d => d.name).join(", "));

const colName = i => { let s = ""; i++; while (i > 0) { const m = (i - 1) % 26; s = String.fromCharCode(65 + m) + s; i = Math.floor((i - 1) / 26); } return s; };
const rowNumber = a.rowNumber !== false;
const group = a.groupField || "";
const fixedRows = group ? 0 : (a.fixedRows || 0);

// ---- columns
const cols = [];
if (rowNumber) cols.push({ role: "no", title: "序号", widthMm: 12 });
if (group) cols.push({ role: "group", title: a.groupTitle || group, field: group, widthMm: 24 });
a.columns.forEach(c => cols.push(Object.assign({ role: "data" }, c)));
cols.forEach((c, i) => {
  c.letter = colName(i);
  const numeric = !!c.format && /[#0]/.test(c.format);
  if (!c.widthMm) c.widthMm = numeric ? 24 : c.formula ? 24 : 32;
  if (!c.align) c.align = c.role === "no" || c.role === "group" ? "center" : numeric ? "right" : "left";
});
const dataCols = cols.filter(c => c.role === "data");
const listCol = dataCols.filter(c => c.field)[0];
if (!listCol) throw new Error("at least one column needs a field");
const totals = dataCols.filter(c => c.total);
const firstTotalIdx = totals.length ? cols.indexOf(totals[0]) : cols.length;

// ---- rows (1-based numbers)
const rows = [];
const addRow = (key, band, h) => { rows.push({ key, band, h }); return rows.length; };
const rTitle = addRow("title", "reportHeader", 12);
const rSub = a.subtitle ? addRow("subtitle", "reportHeader", 7) : 0;
const rHead = addRow("header", "pageHeader", 8);
const rDetail = addRow("detail", "detail", 7);
const rSubtotal = group ? addRow("subtotal", "detail", 7) : 0;
const rPage = (a.pageSums !== false && totals.length) || !totals.length ? addRow("page", "pageFooter", 7) : 0;
const rTotal = totals.length ? addRow("total", "reportFooter", 8) : 0;

const ref = (c, r) => c.letter + r;
const refs = {};
cols.forEach(c => { if (c.field) refs[c.field] = ref(c, rDetail); });
const fill = f => String(f).replace(/\{(\w+)\}/g, (m, name) => {
  if (!refs[name]) throw new Error("formula placeholder {" + name + "} is not a field column");
  return refs[name];
});

// ---- widths
const printable = v.page.printableWidthMm;
let total = cols.reduce((s, c) => s + c.widthMm, 0);
if (a.fitWidth !== false && Math.abs(total - printable) > 0.5) {
  const k = printable / total;
  cols.forEach(c => { c.widthMm = Math.round(c.widthMm * k * 2) / 2; });
  total = cols.reduce((s, c) => s + c.widthMm, 0);
  const widest = cols.reduce((m, c) => (c.widthMm > m.widthMm ? c : m), cols[0]);
  widest.widthMm = Math.round((widest.widthMm + printable - total) * 100) / 100;
}

// ---- cells
const cells = [];
const put = (c, r, o) => cells.push(Object.assign({ ref: ref(c, r) }, o));
const last = cols[cols.length - 1];
const span = (from, to) => to - from + 1;
const groupRef = group ? ref(cols.filter(c => c.role === "group")[0], rDetail) : "";
const listRef = ref(listCol, rDetail);
const styleFor = (c, base) => (c.format && /[#0]/.test(c.format) ? base + "N" : base + (c.align === "center" ? "C" : c.align === "right" ? "R" : ""));
const fmt = c => (c.format ? { format: c.format } : undefined);

put(cols[0], rTitle, { kind: "text", value: a.title || v.meta.name || "报表", colSpan: cols.length, styleRef: "title" });
if (rSub) put(cols[0], rSub, { kind: "text", value: a.subtitle, colSpan: cols.length, styleRef: "meta" });
cols.forEach(c => put(c, rHead, { kind: "text", value: c.title || c.field || "", styleRef: "th" }));

cols.forEach(c => {
  if (c.role === "no") put(c, rDetail, { kind: "formula", formula: "=ROW_NUM()", leftParent: listRef, styleRef: "tdC" });
  else if (c.role === "group") put(c, rDetail, { kind: "field", binding: { dataset: a.dataset, field: c.field, mode: "group" }, expand: "down", styleRef: "grp" });
  else if (c === listCol) put(c, rDetail, { kind: "field", binding: { dataset: a.dataset, field: c.field, mode: "list" }, expand: "down", styleRef: styleFor(c, "td"), style: fmt(c) });
  else if (c.formula) put(c, rDetail, { kind: "formula", formula: fill(c.formula), leftParent: listRef, styleRef: styleFor(c, "td"), style: fmt(c) });
  else put(c, rDetail, { kind: "field", binding: { dataset: a.dataset, field: c.field }, leftParent: listRef, styleRef: styleFor(c, "td"), style: fmt(c) });
});

// a label merged over the columns [from, firstTotalIdx), then totals / blanks for the rest
function summaryRow(r, from, label, totalFormula, extra, styleBase) {
  const labelEnd = firstTotalIdx - 1;
  if (labelEnd >= from) {
    const o = Object.assign({ colSpan: span(from, labelEnd), styleRef: styleBase }, extra);
    if (label.charAt(0) === "=") { o.kind = "formula"; o.formula = label; } else { o.kind = "text"; o.value = label; }
    put(cols[from], r, o);
  }
  for (let i = Math.max(from, firstTotalIdx); i < cols.length; i++) {
    const c = cols[i];
    if (c.total) put(c, r, Object.assign({ kind: "formula", formula: totalFormula(ref(c, rDetail)), styleRef: styleBase + "N", style: fmt(c) }, extra));
    else put(c, r, Object.assign({ kind: "text", value: "", styleRef: styleBase }, extra));
  }
}

if (rSubtotal) {
  const groupIdx = cols.findIndex(c => c.role === "group");
  if (rowNumber) put(cols[0], rSubtotal, { kind: "text", value: "", leftParent: groupRef, styleRef: "sub" });
  summaryRow(rSubtotal, groupIdx + 1, "=" + groupRef + " + \" 小计\"", x => "=SUM(" + x + ")", { leftParent: groupRef }, "sub");
}
if (rPage) {
  if (totals.length) summaryRow(rPage, 0, "本页小计（第 ${PAGE_NUM()} / ${TOTAL_PAGES()} 页）", x => "=PAGE_SUM(" + x + ")", {}, "page");
  else put(cols[0], rPage, { kind: "text", value: "第 ${PAGE_NUM()} / ${TOTAL_PAGES()} 页", colSpan: cols.length, styleRef: "pageNo" });
}
if (rTotal) {
  const moneyCol = totals.filter(c => /0\.00/.test(c.format || "")).slice(-1)[0] || totals[totals.length - 1];
  const money = ref(moneyCol, rDetail);
  const label = a.rmbTotal !== false ? "=\"合计（大写）：\" + RMB(SUM(" + money + "))" : "合　计";
  summaryRow(rTotal, 0, label, x => "=SUM(" + x + ")", {}, "sum");
}

// ---- ops: reset the sheet to the new size, then styles and cells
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
ops.push({ op: "setPagination", pagination: fixedRows > 0 ? { fixedDetailRowsPerPage: fixedRows, padBlankRows: true, blankRowTemplateRow: String(rDetail) } : null });
const thin = { width: 0.2, color: "#475569" };
const med = { width: 0.3, color: "#0F172A" };
ops.push({ op: "setStyles", styles: {
  title: { fontSize: 15, bold: true, align: "center", valign: "middle" },
  meta: { fontSize: 8.5, align: "left", valign: "middle", color: "#475569" },
  th: { fontSize: 9, bold: true, align: "center", valign: "middle", bgColor: "#F1F5F9", border: { all: med } },
  td: { fontSize: 9, align: "left", valign: "middle", border: { all: thin } },
  tdC: { extends: "td", align: "center" },
  tdR: { extends: "td", align: "right" },
  tdN: { extends: "td", align: "right", format: "#,##0.00" },
  grp: { extends: "td", align: "center", bold: true, bgColor: "#F8FAFC" },
  sub: { extends: "td", bold: true, bgColor: "#F8FAFC" },
  subN: { extends: "sub", align: "right", format: "#,##0.00" },
  page: { extends: "td", color: "#334155" },
  pageN: { extends: "page", align: "right", format: "#,##0.00" },
  pageNo: { fontSize: 8.5, align: "center", valign: "middle", color: "#64748B" },
  sum: { fontSize: 9.5, bold: true, align: "left", valign: "middle", bgColor: "#EFF6FF", border: { all: med } },
  sumN: { extends: "sum", align: "right", format: "#,##0.00" },
} });
cells.forEach(c => { if (c.style === undefined) delete c.style; });
ops.push({ op: "setCells", cells });

const res = ig.edit({ ops, stepLabel: "生成清单报表骨架" });
return {
  refs,
  rows: rows.map((r, i) => (i + 1) + " " + r.band + " (" + r.key + ")"),
  columns: cols.map(c => c.letter + " " + (c.title || c.field) + " " + c.widthMm + "mm"),
  check: res && res.check ? { score: res.check.score, passed: res.check.passed, findings: res.check.findings } : undefined,
};
