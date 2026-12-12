// try-formulas.js — evaluate several expressions at once (formula_eval in a loop).
//
// args:
//   exprs   (required) ["ROUND(qty * price, 2)", "${doc.customer}", …]  (max 50)
//   dataset optional dataset whose first sample row provides bare field names
//   row     optional explicit row object (overrides dataset)
//   params  optional parameter values (defaults of the template are used otherwise)
// returns: { ok, results: [{ expr, ok, value?, text?, kind?, error? }] }

const a = args || {};
const exprs = Array.isArray(a.exprs) ? a.exprs : [];
if (!exprs.length) throw new Error("args.exprs is required");
if (exprs.length > 50) throw new Error("at most 50 expressions per run");
const results = exprs.map(e => {
  const req = { expr: String(e) };
  if (a.row) req.row = a.row;
  if (a.params) req.params = a.params;
  if (a.dataset && !a.row) req.dataset = a.dataset;
  try {
    const r = ig.formula(req);
    return Object.assign({ expr: String(e) }, r);
  } catch (err) {
    return { expr: String(e), ok: false, error: String(err.message || err) };
  }
});
return { ok: results.every(r => r.ok), results };
