// audit-bindings.js — compare every field the template uses with the columns its datasets really return.
//
// For each sql dataset the query runs once (limit 5) with :params replaced by their default values (NULL
// when none). Other datasets are compared with their sampleData fields.
// Checked uses: grid field bindings and sort fields, chart fields, ${ds.field} / ds[0].field / ds.field in
// text, formulas and visibleWhen, inline table column ${field}s.
//
// args: { datasets?: ["orders"] (default all), params?: {name: value} overrides for the query literals }
// returns: { ok, datasets: [{ name, source, columns, missing: [{field, usedBy, suggestion?}], textNumbers?, error? }] }

const a = args || {};
const v = ig.read({});
const only = Array.isArray(a.datasets) && a.datasets.length ? a.datasets : null;
const params = {};
(v.params || []).forEach(p => { params[p.name] = p.defaultValue; });
Object.keys(a.params || {}).forEach(k => { params[k] = a.params[k]; });

// ---- collect uses: dataset -> field -> [where]
const uses = {};
const dsNames = (v.datasets || []).map(d => d.name);
const use = (ds, field, where) => {
  if (!ds || !field) return;
  uses[ds] = uses[ds] || {};
  (uses[ds][field] = uses[ds][field] || []).push(where);
};
const scanText = (s, where) => {
  if (!s) return;
  dsNames.forEach(ds => {
    const re = new RegExp("(^|[^A-Za-z0-9_.])" + ds + "(?:\\[\\d+\\])?\\.([A-Za-z_][A-Za-z0-9_]*)", "g");
    let m;
    while ((m = re.exec(s)) !== null) use(ds, m[2], where);
  });
};
const grid = v.grid && v.grid.cells ? v.grid.cells : {};
Object.keys(grid).forEach(r => Object.keys(grid[r]).forEach(ref => {
  const c = grid[r][ref];
  if (c.binding) {
    use(c.binding.dataset, c.binding.field, ref);
    (c.binding.sort || []).forEach(s => use(c.binding.dataset, s.field, ref + " sort"));
  }
  if (c.chart) {
    use(c.chart.dataset, c.chart.labelField, ref + " chart");
    use(c.chart.dataset, c.chart.valueField, ref + " chart");
    (c.chart.sort || []).forEach(s => use(c.chart.dataset, s.field, ref + " chart sort"));
  }
  scanText(c.value, ref);
  scanText(c.formula, ref);
  if (c.barcode) scanText(c.barcode.value, ref);
  if (c.qrcode) scanText(c.qrcode.value, ref);
}));
const els = v.form && v.form.elements ? v.form.elements : {};
Object.keys(els).forEach(id => {
  const e = els[id];
  scanText(e.value, id);
  scanText(e.visibleWhen, id + " visibleWhen");
  if (e.kind === "table" && e.dataset) {
    (e.columns || []).forEach((col, i) => {
      const where = id + " column " + (i + 1) + " (" + (col.title || "") + ")";
      scanText(col.value, where);
      const re = /\$\{([^}]*)\}/g;
      let m;
      while ((m = re.exec(col.value || "")) !== null) {
        // bare identifiers of the expression: not strings, not functions, not after a dot
        const src = m[1].replace(/'[^']*'|"[^"]*"/g, "''");
        const idRe = /(^|[^.A-Za-z0-9_])([A-Za-z_][A-Za-z0-9_]*)\b(?!\s*\()/g;
        let t;
        while ((t = idRe.exec(src)) !== null) {
          const x = t[2];
          if (/^(true|false|null|nil)$/i.test(x) || x === "__row_num") continue;
          if (params.hasOwnProperty(x) || dsNames.indexOf(x) >= 0) continue;
          use(e.dataset, x, where);
        }
      }
    });
  }
});

// ---- query literal for a parameter value
const literal = val => {
  if (val === null || val === undefined) return "NULL";
  if (typeof val === "number" || typeof val === "boolean") return String(val);
  return "'" + String(val).replace(/'/g, "''") + "'";
};
const bindLiterals = q => q.split("'").map((part, i) => (i % 2 === 1 ? part
  : part.replace(/(^|[^:A-Za-z0-9_])(:)([A-Za-z_][A-Za-z0-9_]*)/g, (m, pre, colon, name) => pre + literal(params[name])))).join("'");
const norm = s => String(s).toLowerCase().replace(/[_\s-]/g, "");

const report = [];
let ok = true;
(v.datasets || []).forEach(d => {
  if (only && only.indexOf(d.name) < 0) return;
  const entry = { name: d.name, source: d.type };
  let columns = d.fields || [];
  let rows = null;
  if (d.type === "sql" && d.datasourceId && d.query) {
    try {
      const res = ig.query({ datasourceId: d.datasourceId, sql: bindLiterals(d.query), limit: 5 });
      rows = res.rows || [];
      if (rows.length) {
        const set = {};
        rows.forEach(r => Object.keys(r).forEach(k => { set[k] = true; }));
        columns = Object.keys(set);
        entry.source = "query";
      } else {
        entry.note = "the query returned no rows with these parameter values; compared with sampleData";
        entry.source = "sampleData";
      }
    } catch (e) {
      entry.error = String(e.message || e);
      entry.source = "sampleData";
      ok = false;
    }
  }
  entry.columns = columns;
  const used = uses[d.name] || {};
  entry.missing = [];
  if (columns.length) {
    Object.keys(used).forEach(f => {
      if (columns.indexOf(f) >= 0) return;
      const near = columns.filter(c => norm(c) === norm(f))[0];
      entry.missing.push(Object.assign({ field: f, usedBy: used[f] }, near ? { suggestion: near } : {}));
    });
  } else if (Object.keys(used).length) {
    entry.note = "no rows and no sampleData: fields cannot be verified; add sampleData";
  }
  if (entry.missing.length) ok = false;
  if (rows && rows.length) {
    const textNums = Object.keys(rows[0]).filter(k => typeof rows[0][k] === "string" && /^-?\d+(\.\d+)?$/.test(rows[0][k]));
    if (textNums.length) entry.textNumbers = textNums;
  }
  report.push(entry);
});
Object.keys(uses).forEach(ds => {
  if (dsNames.indexOf(ds) < 0) { ok = false; report.push({ name: ds, error: "dataset is used but not defined", usedBy: uses[ds] }); }
});
return { ok, datasets: report };
