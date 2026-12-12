// explore.js — columns and a few sample rows of several tables of a datasource in one call.
//
// args: { datasourceId (required), tables?: ["orders", …] (default: the first `max` tables), rows?: 3, max?: 8 }
// returns: { datasource, tableCount, tables: [{ name, columns: ["id:INTEGER", …], rows?, error? }] }

const a = args || {};
if (!a.datasourceId) throw new Error("args.datasourceId is required (see datasource_list)");
const n = Math.min(Math.max(a.rows === undefined ? 3 : a.rows, 0), 10);
const max = Math.min(a.max || 8, 20);
const sch = ig.schema({ datasourceId: a.datasourceId, tables: a.tables || [] });
const ds = sch.datasource || {};
const tables = (sch.tables || []).slice(0, max);
const quote = name => {
  if (/^[A-Za-z_][A-Za-z0-9_]*$/.test(name)) return name;
  if (ds.type === "mysql") return "`" + name.replace(/`/g, "``") + "`";
  return "\"" + name.replace(/"/g, "\"\"") + "\"";
};
const out = { datasource: ds, tableCount: (sch.tables || []).length, tables: [] };
tables.forEach(t => {
  const entry = { name: t.name, columns: (t.columns || []).map(c => c.name + ":" + c.type) };
  if (n > 0 && ds.type !== "http" && ds.type !== "csv") {
    try {
      entry.rows = ig.query({ datasourceId: a.datasourceId, sql: "SELECT * FROM " + quote(t.name) + " LIMIT " + n, limit: n }).rows;
    } catch (e) {
      entry.error = String(e.message || e);
    }
  }
  out.tables.push(entry);
});
if ((sch.tables || []).length > tables.length) {
  out.more = (sch.tables || []).slice(max).map(t => t.name);
}
return out;
