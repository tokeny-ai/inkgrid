// calibrate-offset.js — correct the printer feed offset after a test print.
//
// Measure on the test print how far the printed content lies from where it should be:
//   dxMm > 0 printed too far right, < 0 too far left; dyMm > 0 printed too low, < 0 too high.
// The script subtracts that from pageSetup.printOffset (which shifts the whole page) and applies it.
//
// args: { dxMm, dyMm, dryRun? }
// returns: { before: {x, y}, after: {x, y}, applied, check? }

const a = args || {};
const dx = Number(a.dxMm || 0);
const dy = Number(a.dyMm || 0);
if (isNaN(dx) || isNaN(dy)) throw new Error("dxMm / dyMm must be numbers (mm)");
if (Math.abs(dx) > 20 || Math.abs(dy) > 20) {
  throw new Error("an offset over 20mm is not printer drift: check the paper size or move the elements instead");
}
const v = ig.read({ sections: ["page"] });
const before = v.page.printOffset || { x: 0, y: 0 };
const round = n => Math.round(n * 10) / 10;
const after = { x: round((before.x || 0) - dx), y: round((before.y || 0) - dy) };
const out = { before, after, applied: false };
if (!a.dryRun && (after.x !== (before.x || 0) || after.y !== (before.y || 0))) {
  const res = ig.edit({ ops: [{ op: "setPage", printOffset: after }], stepLabel: "校准套打偏移" });
  out.applied = true;
  if (res && res.check) out.check = { score: res.check.score, passed: res.check.passed };
}
return out;
