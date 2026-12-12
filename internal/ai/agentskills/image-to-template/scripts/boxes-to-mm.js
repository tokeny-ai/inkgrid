// boxes-to-mm.js — turn field boxes estimated on a photo/scan into form elements in mm, optionally
// placing the image itself as the (non-printing) background.
//
// args:
//   paper        preset ("DOT_241_2", "A4", …) or { widthMm, heightMm }; default: the template's page
//   orientation  ("portrait") for presets
//   unit         "fraction" (0-1, default) | "pct" (0-100) | "px" (needs image)
//   image        { widthPx, heightPx } when unit is "px"
//   paperInImage { left, top, right, bottom } where the paper's edges are in the image, same unit;
//                default the whole image (a scan cropped to the paper)
//   boxes        (required) [{ id, x, y, w, h, kind?: "text", value?, align?, valign?, fontSizePt?, bold?,
//                  barcodeFormat?, showText?, style? }]  x/y = top-left of the box in the image
//   snapMm       (0.5) round positions and sizes to this step
//   background   attachment number of the image (e.g. 1) to set it as background "attachment:N"; omit for none
//   opacity      (0.45) background opacity in the designer
//   dryRun       (false)
// returns: { paper, elements: [{id, kind, xMm, yMm, widthMm, heightMm, fontSizePt}], background?, check? }

const a = args || {};
const boxes = Array.isArray(a.boxes) ? a.boxes : [];
if (!boxes.length) throw new Error("args.boxes is required");
const v = ig.read({ sections: ["meta", "page"] });
if (v.meta.mode !== "form") throw new Error("the template is not in form mode: template_write a form template (mode \"form\") first");

// ---- paper
let paperW = v.page.widthMm, paperH = v.page.heightMm;
const ops = [];
if (typeof a.paper === "string") {
  const p = ig.paper({ preset: a.paper, orientation: a.orientation || "portrait" });
  paperW = p.widthMm; paperH = p.heightMm;
  if (paperW !== v.page.widthMm || paperH !== v.page.heightMm) ops.push({ op: "setPage", paper: a.paper.toUpperCase(), orientation: a.orientation || "portrait" });
} else if (a.paper && a.paper.widthMm && a.paper.heightMm) {
  paperW = a.paper.widthMm; paperH = a.paper.heightMm;
  if (paperW !== v.page.widthMm || paperH !== v.page.heightMm) ops.push({ op: "setPage", paper: "CUSTOM", widthMm: paperW, heightMm: paperH });
}

// ---- image units → fractions of the image
const unit = a.unit || "fraction";
let fx, fy;
if (unit === "px") {
  if (!a.image || !a.image.widthPx || !a.image.heightPx) throw new Error("unit px needs args.image {widthPx, heightPx}");
  fx = n => n / a.image.widthPx; fy = n => n / a.image.heightPx;
} else if (unit === "pct") {
  fx = n => n / 100; fy = fx;
} else {
  fx = n => n; fy = n => n;
}
const pin = a.paperInImage || null;
const L = pin ? fx(pin.left) : 0, T = pin ? fy(pin.top) : 0;
const R = pin ? fx(pin.right) : 1, B = pin ? fy(pin.bottom) : 1;
if (!(R > L && B > T)) throw new Error("paperInImage must have right > left and bottom > top");
const snap = a.snapMm === undefined ? 0.5 : a.snapMm;
const sn = n => (snap > 0 ? Math.round(n / snap) * snap : Math.round(n * 100) / 100);
const mmX = n => ((fx(n) - L) / (R - L)) * paperW;
const mmY = n => ((fy(n) - T) / (B - T)) * paperH;
const mmW = n => (fx(n) / (R - L)) * paperW;
const mmH = n => (fy(n) / (B - T)) * paperH;

// font size that fills ~80% of a one-line box: height = size × 1.35 × 0.3528mm
const fontFor = hMm => Math.max(7, Math.min(16, Math.round(((hMm * 0.8) / (1.35 * 0.3528)) * 2) / 2));

const elements = [];
const summary = [];
const seen = {};
boxes.forEach((b, i) => {
  const id = b.id || "field_" + (i + 1);
  if (seen[id]) throw new Error("duplicate box id " + id);
  seen[id] = true;
  const kind = b.kind || "text";
  const el = { id, kind, xMm: sn(mmX(b.x)), yMm: sn(mmY(b.y)), widthMm: sn(mmW(b.w)), heightMm: sn(mmH(b.h)) };
  el.xMm = Math.max(0, el.xMm); el.yMm = Math.max(0, el.yMm);
  el.widthMm = Math.min(el.widthMm, paperW - el.xMm); el.heightMm = Math.min(el.heightMm, paperH - el.yMm);
  if (b.value !== undefined) el.value = String(b.value);
  let fs;
  if (kind === "text") {
    fs = b.fontSizePt || fontFor(el.heightMm);
    el.style = Object.assign({ fontSize: fs, align: b.align || "left", valign: b.valign || "middle", wrap: false, shrinkToFit: true }, b.bold ? { bold: true } : {}, b.style || {});
  } else if (kind === "barcode") {
    el.barcodeFormat = b.barcodeFormat || "code128";
    el.showText = b.showText !== false;
  } else if (kind === "qrcode") {
    el.widthMm = el.heightMm = Math.min(el.widthMm, el.heightMm);
  } else if (b.style) {
    el.style = b.style;
  }
  elements.push(el);
  summary.push({ id, kind, xMm: el.xMm, yMm: el.yMm, widthMm: el.widthMm, heightMm: el.heightMm, fontSizePt: fs });
});
ops.push({ op: "setElements", elements });

const out = { paper: { widthMm: paperW, heightMm: paperH }, elements: summary };
if (a.background) {
  // the whole image is drawn so that the paper area lands on the page
  const bgW = paperW / (R - L), bgH = paperH / (B - T);
  const bg = { dataUri: "attachment:" + Number(a.background), opacity: a.opacity || 0.45, printBackground: false,
    offsetXMm: Math.round(-L * bgW * 100) / 100, offsetYMm: Math.round(-T * bgH * 100) / 100,
    widthMm: Math.round(bgW * 100) / 100, heightMm: Math.round(bgH * 100) / 100 };
  ops.push(Object.assign({ op: "setBackground" }, bg));
  out.background = bg;
}
if (!a.dryRun) {
  const res = ig.edit({ ops, stepLabel: "按图片换算字段位置" });
  if (res && res.check) out.check = { score: res.check.score, passed: res.check.passed, findings: res.check.findings };
}
return out;
