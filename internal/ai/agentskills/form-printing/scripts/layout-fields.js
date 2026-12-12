// layout-fields.js — lay out label/value field pairs in rows × columns inside an area of a form.
// Label widths are measured with the real font so the values of each column line up.
//
// args:
//   area        (required) { xMm, yMm, widthMm }   top-left corner and width of the block
//   fields      (required) [{ label, value, span?: 1, id?, align? }]   value may contain ${…}
//   columns     (1)    field columns per row
//   rowHeightMm (6)    gapMm (3) horizontal gap between columns
//   fontSizePt  (9)    labelSuffix ("：")
//   idPrefix    ("f_") element ids are <idPrefix><n> (value) and <idPrefix><n>_lbl (label) unless field.id is given
//   underline   (false) draw a thin line under each value (blank forms to fill in)
//   labelStyle / valueStyle  extra style fields merged into the generated styles
//   dryRun      (false)
// returns: { elements: [ids], bottomMm, rows, check? }

const a = args || {};
const area = a.area || {};
const fields = Array.isArray(a.fields) ? a.fields : [];
if (area.xMm === undefined || area.yMm === undefined || !area.widthMm || !fields.length) {
  throw new Error("args.area {xMm, yMm, widthMm} and args.fields are required");
}
const ncol = Math.max(1, a.columns || 1);
const rowH = a.rowHeightMm || 6;
const gap = a.gapMm === undefined ? 3 : a.gapMm;
const size = a.fontSizePt || 9;
const suffix = a.labelSuffix === undefined ? "：" : a.labelSuffix;
const prefix = a.idPrefix || "f_";
const colW = (area.widthMm - gap * (ncol - 1)) / ncol;
if (colW < 10) throw new Error("columns too narrow: " + colW.toFixed(1) + "mm each");

// ---- place fields on a row/column grid
const placed = [];
let r = 0, c = 0;
fields.forEach((f, i) => {
  const span = Math.min(ncol, Math.max(1, f.span || 1));
  if (c + span > ncol) { r++; c = 0; }
  placed.push({ f, i, row: r, col: c, span });
  c += span;
  if (c >= ncol) { r++; c = 0; }
});
const rows = placed.length ? placed[placed.length - 1].row + 1 : 0;

// ---- label width per starting column (measured)
const cache = {};
let calls = 0;
const measure = text => {
  if (cache[text] !== undefined) return cache[text];
  let w;
  if (calls < 50) {
    calls++;
    w = ig.measure({ text, fontSizePt: size }).widthMm;
  } else {
    w = 0;
    for (const ch of text) w += (ch.charCodeAt(0) > 0x2e7f ? 1 : 0.56) * size * 0.3528;
  }
  cache[text] = w;
  return w;
};
const labelW = {};
placed.forEach(p => {
  if (!p.f.label) return;
  const w = measure(p.f.label + suffix) + 0.6;
  labelW[p.col] = Math.max(labelW[p.col] || 0, w);
});

// ---- elements
const round = n => Math.round(n * 100) / 100;
const elements = [];
placed.forEach(p => {
  const id = p.f.id || prefix + (p.i + 1);
  const x = area.xMm + p.col * (colW + gap);
  const y = area.yMm + p.row * rowH;
  const w = colW * p.span + gap * (p.span - 1);
  const lw = p.f.label ? Math.min(labelW[p.col], w * 0.6) : 0;
  if (p.f.label) {
    elements.push({ id: id + "_lbl", kind: "text", xMm: round(x), yMm: round(y), widthMm: round(lw), heightMm: rowH,
      value: p.f.label + suffix, style: Object.assign({ fontSize: size, valign: "middle", color: "#334155", wrap: false }, a.labelStyle || {}) });
  }
  elements.push({ id, kind: "text", xMm: round(x + lw), yMm: round(y), widthMm: round(w - lw), heightMm: rowH,
    value: p.f.value === undefined ? "" : String(p.f.value),
    style: Object.assign({ fontSize: size, valign: "middle", align: p.f.align || "left", wrap: false, shrinkToFit: true }, a.valueStyle || {}) });
  if (a.underline) {
    elements.push({ id: id + "_ul", kind: "line", xMm: round(x + lw), yMm: round(y + rowH - 0.4), widthMm: round(w - lw), heightMm: 0, lineWidthMm: 0.2, strokeColor: "#334155" });
  }
});

const out = { elements: elements.map(e => e.id), bottomMm: round(area.yMm + rows * rowH), rows };
if (!a.dryRun) {
  const res = ig.edit({ ops: [{ op: "setElements", elements }], stepLabel: "排布字段" });
  if (res && res.check) {
    out.check = { score: res.check.score, passed: res.check.passed,
      findings: (res.check.findings || []).filter(f => (f.refs || []).some(ref => out.elements.indexOf(ref) >= 0)) };
  }
} else {
  out.preview = elements;
}
return out;
