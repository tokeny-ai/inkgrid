// fit-columns.js — fit grid column widths to their content with real font metrics, then fill the
// printable width.
//
// args (all optional):
//   minMm   (10)    narrowest column
//   maxMm   (80)    widest column before fill
//   fill    (true)  spread spare printable width over the columns, proportionally to their need
//   shrink  (false) when the content needs more than the printable width, scale down anyway (text may
//                   wrap or shrink); default is to report the overflow and change nothing
//   columns (all)   only these column letters, e.g. ["B","C"]; others keep their width
//   headroom (1.15) factor on data-driven needs (only the first sample row is visible to the script)
//   dryRun  (false) compute and return, do not edit
// returns: { printableWidthMm, neededMm, applied, overflowMm?, columns: [{col, needMm, widthMm, basis}], check? }

const a = args || {};
const minMm = a.minMm || 10;
const maxMm = a.maxMm || 80;
const headroom = a.headroom || 1.15;
const v = ig.read({ sections: ["meta", "page", "styles", "datasets", "grid"] });
if (!v.grid) throw new Error("fit-columns works on grid templates (mode grid)");
const printable = v.grid.printableWidthMm;
const letters = Object.keys(v.grid.columns);
const only = Array.isArray(a.columns) && a.columns.length ? a.columns.map(c => String(c).toUpperCase()) : null;

// ---- styles: the view gives one-line summaries ("继承td 9pt 粗体 内边距1/1.2/1/1.2 格式#,##0.00")
const styleText = name => (v.styles && v.styles[name]) || "";
function styleProp(name, re, seen) {
  seen = seen || {};
  if (!name || seen[name]) return null;
  seen[name] = true;
  const s = styleText(name);
  const m = s.match(re);
  if (m) return m;
  const ext = s.match(/继承(\S+)/);
  return ext ? styleProp(ext[1], re, seen) : null;
}
function resolve(cell) {
  const st = cell.style || {};
  const sizeM = styleProp(cell.styleRef, /(?:^|\s)(\d+(?:\.\d+)?)pt/);
  const padM = styleProp(cell.styleRef, /内边距([\d.]+)\/([\d.]+)\/([\d.]+)\/([\d.]+)/);
  const fmtM = styleProp(cell.styleRef, /格式(\S+)/);
  const boldM = styleProp(cell.styleRef, /(非粗体|粗体)/);
  const pad = st.padding ? st.padding.left + st.padding.right
    : padM ? parseFloat(padM[2]) + parseFloat(padM[4]) : 2.4;
  return {
    size: st.fontSize || (sizeM ? parseFloat(sizeM[1]) : 9.5),
    family: st.fontFamily,
    bold: st.bold !== undefined ? st.bold : !!(boldM && boldM[1] === "粗体"),
    pad: pad,
    format: st.format !== undefined ? st.format : fmtM ? fmtM[1] : "",
  };
}

// ---- sample text per cell
const samples = {};
(v.datasets || []).forEach(d => { samples[d.name] = d.sample || {}; });
function formatNum(n, fmt) {
  const core = (fmt.match(/[#0,.]+/) || [""])[0];
  const dot = core.indexOf(".");
  const dec = dot >= 0 ? core.length - dot - 1 : 0;
  let s = Math.abs(n).toFixed(dec);
  if (core.indexOf(",") >= 0) {
    const p = s.split(".");
    p[0] = p[0].replace(/\B(?=(\d{3})+(?!\d))/g, ",");
    s = p.join(".");
  }
  return fmt.replace(core, s);
}
function display(val, fmt) {
  if (val === null || val === undefined) return "";
  const n = Number(val);
  if (fmt && /[#0]/.test(fmt) && val !== "" && !isNaN(n)) return formatNum(fmt.indexOf("%") >= 0 ? n * 100 : n, fmt);
  return String(val);
}
function textOf(cell, st) {
  const kind = cell.kind || "text";
  if (kind === "text") {
    const s = String(cell.value || "");
    // dynamic parts are unknown: count each ${…} as 6 wide characters
    return { text: s.replace(/\$\{[^}]*\}/g, "某某某某某某"), data: s.indexOf("${") >= 0 };
  }
  if (kind === "field" && cell.binding) {
    const row = samples[cell.binding.dataset] || {};
    return { text: display(row[cell.binding.field], st.format), data: true };
  }
  if (kind === "formula") {
    // numeric formula columns: assume a 7-digit amount in the cell's format
    if (st.format && /[#0]/.test(st.format)) return { text: display(1234567.89, st.format), data: true };
    return null;
  }
  return null;
}
const estimate = (s, size) => {
  let w = 0;
  for (const ch of s) w += ch.charCodeAt(0) > 0x2e7f ? 1 : 0.56;
  return w * size * 0.3528;
};

// ---- collect the widest candidate per column
const cand = {};
const rightExpanding = {};
Object.keys(v.grid.cells || {}).forEach(r => {
  const row = v.grid.cells[r];
  Object.keys(row).forEach(ref => {
    const cell = row[ref];
    const col = ref.replace(/\d+$/, "");
    if (cell.expand === "right") rightExpanding[col] = true;
    if (cell.merge || cell.kind === "diagonal" || cell.kind === "image" || cell.kind === "chart") return;
    const st = resolve(cell);
    const t = textOf(cell, st);
    if (!t || !t.text) return;
    const lines = t.text.split("\n");
    lines.forEach(line => {
      const est = estimate(line, st.size) * (t.data ? headroom : 1);
      if (!cand[col] || est > cand[col].est) cand[col] = { est, text: line, st, data: t.data, ref };
    });
  });
});

let calls = 0;
const cols = letters.map(col => {
  const cur = v.grid.columns[col];
  const c = cand[col];
  if (!c || (only && only.indexOf(col) < 0)) return { col, needMm: cur, widthMm: cur, basis: only && only.indexOf(col) < 0 ? "kept" : "no content", fixed: true };
  let w = c.est;
  if (calls < 45) {
    calls++;
    const m = ig.measure({ text: c.text, fontFamily: c.st.family, fontSizePt: c.st.size });
    w = m.widthMm * (c.data ? headroom : 1);
  }
  if (c.st.bold) w *= 1.06;
  const need = Math.min(maxMm, Math.max(minMm, w + c.st.pad + 1));
  return { col, needMm: Math.round(need * 10) / 10, widthMm: need, basis: c.ref + " “" + c.text + "”", fixed: false };
});

const needed = cols.reduce((s, c) => s + c.widthMm, 0);
const flexible = cols.filter(c => !c.fixed && !rightExpanding[c.col]);
const result = { printableWidthMm: printable, neededMm: Math.round(needed * 10) / 10, applied: false, columns: [] };
if (Object.keys(rightExpanding).length) {
  result.note = "columns " + Object.keys(rightExpanding).join(", ") + " expand right: their width repeats per instance; template_check reports the expanded width";
}

const flexSum = flexible.reduce((s, c) => s + c.widthMm, 0);
if (needed > printable + 0.5) {
  result.overflowMm = Math.round((needed - printable) * 10) / 10;
  if (!a.shrink) {
    result.advice = "content needs " + result.neededMm + "mm but only " + printable + "mm is printable: switch to landscape / a larger paper, reduce margins, or rerun with shrink:true";
    result.columns = cols.map(c => ({ col: c.col, needMm: c.needMm, widthMm: v.grid.columns[c.col], basis: c.basis }));
    return result;
  }
  const k = Math.max(0, (printable - (needed - flexSum)) / flexSum);
  flexible.forEach(c => { c.widthMm = Math.max(minMm, c.widthMm * k); });
} else if (a.fill !== false && flexSum > 0) {
  const k = 1 + (printable - needed) / flexSum;
  flexible.forEach(c => { c.widthMm = c.widthMm * k; });
}

// round to 0.5mm and put the rounding drift on the widest flexible column
cols.forEach(c => { if (!c.fixed) c.widthMm = Math.round(c.widthMm * 2) / 2; });
const total = cols.reduce((s, c) => s + c.widthMm, 0);
if (flexible.length && a.fill !== false && total > printable) {
  const widest = flexible.reduce((m, c) => (c.widthMm > m.widthMm ? c : m), flexible[0]);
  widest.widthMm = Math.round((widest.widthMm - (total - printable)) * 100) / 100;
}

const widths = {};
cols.forEach(c => { if (!c.fixed && c.widthMm !== v.grid.columns[c.col]) widths[c.col] = c.widthMm; });
result.columns = cols.map(c => ({ col: c.col, needMm: c.needMm, widthMm: c.widthMm, basis: c.basis }));
if (!a.dryRun && Object.keys(widths).length) {
  const res = ig.edit({ ops: [{ op: "setCols", widths }], stepLabel: "按内容适配列宽" });
  result.applied = true;
  if (res && res.check) result.check = { score: res.check.score, passed: res.check.passed, findings: (res.check.findings || []).length };
}
return result;
