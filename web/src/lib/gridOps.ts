import { coordToA1, parseA1, type GridCellDef, type GridDef, type Template } from '../types';

/**
 * Structural grid edits (insert/delete rows and columns, merge) that keep the grid consistent the way a
 * spreadsheet does: spans that cross the edited line grow or shrink, and every A1 reference in the grid
 * (formulas, ${...} placeholders, conditional styles, left/top parents, pagination anchors) follows the
 * cells it points at. All functions are pure: they return a new GridDef and never mutate their input.
 */

export type GridAxis = 'row' | 'col';

/** Marker written into formulas whose referenced cell was deleted (Excel convention). */
export const REF_ERROR = '#REF!';

type RefMap = (row: number, col: number) => { row: number; col: number } | null;

/**
 * Identifiers the engine resolves as values before trying them as cells: parameter and dataset names
 * (exact, case-sensitive lookup — internal/grid buildBaseVars + expr IdentNode). A parameter called
 * "Q1" is a name, not cell Q1, so it must never be shifted.
 */
export function exprNames(template: Pick<Template, 'parameters' | 'datasets'>): Set<string> {
  return new Set([...(template.parameters || []).map((p) => p.name), ...(template.datasets || []).map((d) => d.name)]);
}

const A1_IDENT = /^[A-Za-z]+[0-9]+$/;
const IDENT_START = /[\p{L}_$]/u;
const IDENT_PART = /[\p{L}\p{N}_]/u;

/**
 * Rewrites the A1 cell references of one expression (InkGrid expression language: bare identifiers,
 * "..." / '...' strings, `obj.field` members, `FN(...)` calls). Member names, function names, string
 * contents and `names` (parameters / datasets) are never touched. A reference whose cell was deleted
 * becomes #REF!.
 */
export function remapExprRefs(src: string, map: RefMap, names: ReadonlySet<string>): string {
  let out = '';
  let i = 0;
  let prevSignificant = '';
  while (i < src.length) {
    const ch = src[i];
    if (ch === '"' || ch === "'") {
      let j = i + 1;
      while (j < src.length && src[j] !== ch) j += src[j] === '\\' ? 2 : 1;
      j = Math.min(j + 1, src.length);
      out += src.slice(i, j);
      prevSignificant = ch;
      i = j;
      continue;
    }
    if (/[0-9]/.test(ch)) {
      // Numbers (including 1.5) are consumed whole so their digits never start an identifier.
      let j = i;
      while (j < src.length && /[0-9.]/.test(src[j])) j++;
      out += src.slice(i, j);
      prevSignificant = '0';
      i = j;
      continue;
    }
    if (IDENT_START.test(ch)) {
      let j = i + 1;
      while (j < src.length && IDENT_PART.test(src[j])) j++;
      const ident = src.slice(i, j);
      let k = j;
      while (k < src.length && /\s/.test(src[k])) k++;
      const isCall = src[k] === '(';
      const isMember = prevSignificant === '.';
      if (!isCall && !isMember && !names.has(ident) && A1_IDENT.test(ident)) {
        const p = parseA1(ident);
        if (p) {
          const to = map(p.row, p.col);
          out += to ? coordToA1(to.row, to.col) : REF_ERROR;
        } else {
          out += ident;
        }
      } else {
        out += ident;
      }
      prevSignificant = 'a';
      i = j;
      continue;
    }
    out += ch;
    if (!/\s/.test(ch)) prevSignificant = ch;
    i++;
  }
  return out;
}

/**
 * Index of the `}` closing a placeholder whose body starts at `start`, or -1. Port of the engine's
 * findClosingBrace (internal/expr/eval.go): nested braces count, quoted strings (with backslash escapes)
 * are skipped.
 */
function findClosingBrace(s: string, start: number): number {
  let depth = 1;
  let inQuote = '';
  for (let i = start; i < s.length; i++) {
    const c = s[i];
    if (inQuote) {
      if (c === '\\') i++;
      else if (c === inQuote) inQuote = '';
      continue;
    }
    if (c === '"' || c === "'") inQuote = c;
    else if (c === '{') depth++;
    else if (c === '}' && --depth === 0) return i;
  }
  return -1;
}

/**
 * Rewrites references inside every ${...} placeholder of a text template, with the engine's placeholder
 * boundaries; literal text (and an unterminated "${", which the engine prints verbatim) is kept as is.
 */
export function remapTemplateRefs(text: string, map: RefMap, names: ReadonlySet<string>): string {
  let out = '';
  let i = 0;
  while (i < text.length) {
    const idx = text.indexOf('${', i);
    if (idx < 0) break;
    const start = idx + 2;
    const end = findClosingBrace(text, start);
    if (end < 0) break;
    out += text.slice(i, start) + remapExprRefs(text.slice(start, end), map, names) + '}';
    i = end + 1;
  }
  return out + text.slice(i);
}

function remapParentRef(ref: string | undefined, map: RefMap): string | undefined {
  if (!ref) return ref;
  const p = parseA1(ref);
  if (!p) return ref; // auto | none
  const to = map(p.row, p.col);
  return to ? coordToA1(to.row, to.col) : 'auto';
}

function remapCellRefs(cell: GridCellDef, map: RefMap, names: ReadonlySet<string>): GridCellDef {
  const next: GridCellDef = { ...cell };
  if (next.formula) {
    next.formula = next.formula.startsWith('=')
      ? '=' + remapExprRefs(next.formula.slice(1), map, names)
      : remapExprRefs(next.formula, map, names);
  }
  if (next.value) next.value = remapTemplateRefs(next.value, map, names);
  if (next.barcode?.value) next.barcode = { ...next.barcode, value: remapTemplateRefs(next.barcode.value, map, names) };
  if (next.qrcode?.value) next.qrcode = { ...next.qrcode, value: remapTemplateRefs(next.qrcode.value, map, names) };
  if (next.conditionalStyles) {
    next.conditionalStyles = next.conditionalStyles.map((cs) => ({ ...cs, when: remapExprRefs(cs.when, map, names) }));
  }
  next.leftParent = remapParentRef(next.leftParent, map);
  next.topParent = remapParentRef(next.topParent, map);
  return next;
}

function remapGridRefs(
  grid: GridDef,
  map: RefMap,
  names: ReadonlySet<string>,
  rowIndexMap?: (r: number) => number | null,
): GridDef {
  const cells = grid.cells.map((c) => remapCellRefs(c, map, names));
  let pagination = grid.pagination;
  if (pagination) {
    pagination = { ...pagination };
    const pb = pagination.pageBreakAfterGroupCell;
    if (pb) {
      const p = parseA1(pb);
      const to = p ? map(p.row, p.col) : null;
      pagination.pageBreakAfterGroupCell = to ? coordToA1(to.row, to.col) : undefined;
    }
    if (rowIndexMap && pagination.blankRowTemplateRow !== undefined) {
      const r = rowIndexMap(pagination.blankRowTemplateRow);
      if (r === null) delete pagination.blankRowTemplateRow;
      else pagination.blankRowTemplateRow = r;
    }
  }
  return { ...grid, cells, pagination };
}

const pos = (c: GridCellDef, axis: GridAxis) => (axis === 'row' ? c.row : c.col);
const span = (c: GridCellDef, axis: GridAxis) => (axis === 'row' ? c.rowSpan || 1 : c.colSpan || 1);

function withAxis(c: GridCellDef, axis: GridAxis, p: number, s: number): GridCellDef {
  return axis === 'row' ? { ...c, row: p, rowSpan: s } : { ...c, col: p, colSpan: s };
}

/**
 * Inserts `count` empty rows/columns before index `at` (at === length appends). `names` are the
 * template's parameter/dataset names (see exprNames), which are never treated as cell references.
 */
export function insertLines(
  grid: GridDef,
  axis: GridAxis,
  at: number,
  names: ReadonlySet<string>,
  count = 1,
  line?: { heightMm?: number; widthMm?: number; band?: GridDef['rows'][number]['band'] },
): GridDef {
  const shift = (i: number) => (i >= at ? i + count : i);
  const cells = grid.cells.map((c) => {
    const p = pos(c, axis);
    const s = span(c, axis);
    if (p >= at) return withAxis(c, axis, p + count, s);
    if (p + s > at) return withAxis(c, axis, p, s + count); // span crosses the insertion point
    return c;
  });
  const next: GridDef = { ...grid, cells };
  if (axis === 'row') {
    const band = line?.band ?? grid.rows[Math.min(at, grid.rows.length - 1)]?.band ?? 'detail';
    const added = Array.from({ length: count }, () => ({ heightMm: line?.heightMm ?? 8, band }));
    next.rows = [...grid.rows.slice(0, at), ...added, ...grid.rows.slice(at)];
  } else {
    const added = Array.from({ length: count }, () => ({ widthMm: line?.widthMm ?? 26 }));
    next.columns = [...grid.columns.slice(0, at), ...added, ...grid.columns.slice(at)];
  }
  const map: RefMap = (r, c) => (axis === 'row' ? { row: shift(r), col: c } : { row: r, col: shift(c) });
  return remapGridRefs(next, map, names, axis === 'row' ? shift : undefined);
}

/** Deletes rows/columns [at, at+count). Merged cells crossing the range shrink instead of vanishing. */
export function deleteLines(grid: GridDef, axis: GridAxis, at: number, names: ReadonlySet<string>, count = 1): GridDef {
  const end = at + count;
  const shift = (i: number): number | null => (i < at ? i : i >= end ? i - count : null);
  const cells: GridCellDef[] = [];
  for (const c of grid.cells) {
    const p = pos(c, axis);
    const s = span(c, axis);
    const last = p + s; // exclusive
    const overlap = Math.max(0, Math.min(last, end) - Math.max(p, at));
    const remaining = s - overlap;
    if (remaining <= 0) continue;
    const newPos = p < at ? p : p >= end ? p - count : at;
    cells.push(withAxis(c, axis, newPos, remaining));
  }
  const next: GridDef = { ...grid, cells };
  if (axis === 'row') next.rows = [...grid.rows.slice(0, at), ...grid.rows.slice(end)];
  else next.columns = [...grid.columns.slice(0, at), ...grid.columns.slice(end)];
  const map: RefMap = (r, c) => {
    const v = shift(axis === 'row' ? r : c);
    if (v === null) return null;
    return axis === 'row' ? { row: v, col: c } : { row: r, col: v };
  };
  return remapGridRefs(next, map, names, axis === 'row' ? shift : undefined);
}

export interface CellRange {
  r1: number;
  c1: number;
  r2: number;
  c2: number;
}

/** Grows a range until every merged cell it touches lies entirely inside it. */
export function expandRangeToMerges(grid: GridDef, range: CellRange): CellRange {
  let { r1, c1, r2, c2 } = {
    r1: Math.min(range.r1, range.r2),
    c1: Math.min(range.c1, range.c2),
    r2: Math.max(range.r1, range.r2),
    c2: Math.max(range.c1, range.c2),
  };
  let changed = true;
  while (changed) {
    changed = false;
    for (const c of grid.cells) {
      const cr2 = c.row + (c.rowSpan || 1) - 1;
      const cc2 = c.col + (c.colSpan || 1) - 1;
      const intersects = c.row <= r2 && cr2 >= r1 && c.col <= c2 && cc2 >= c1;
      if (!intersects) continue;
      if (c.row < r1 || cr2 > r2 || c.col < c1 || cc2 > c2) {
        r1 = Math.min(r1, c.row);
        c1 = Math.min(c1, c.col);
        r2 = Math.max(r2, cr2);
        c2 = Math.max(c2, cc2);
        changed = true;
      }
    }
  }
  return { r1, c1, r2, c2 };
}

/**
 * Merges a range into one cell anchored at its top-left corner, keeping the top-left cell's content.
 * The range is first grown to cover any merged cell it partially overlaps, so merges never overlap.
 * Returns null when the (expanded) range is a single cell.
 */
export function mergeCells(grid: GridDef, range: CellRange): { grid: GridDef; range: CellRange } | null {
  const rg = expandRangeToMerges(grid, range);
  if (rg.r1 === rg.r2 && rg.c1 === rg.c2) return null;
  const inside = (c: GridCellDef) => c.row >= rg.r1 && c.row <= rg.r2 && c.col >= rg.c1 && c.col <= rg.c2;
  const anchor = grid.cells.find((c) => c.row === rg.r1 && c.col === rg.c1);
  const merged: GridCellDef = {
    ...(anchor || { kind: 'text', value: '' }),
    row: rg.r1,
    col: rg.c1,
    rowSpan: rg.r2 - rg.r1 + 1,
    colSpan: rg.c2 - rg.c1 + 1,
  };
  return { grid: { ...grid, cells: [...grid.cells.filter((c) => !inside(c)), merged] }, range: rg };
}
