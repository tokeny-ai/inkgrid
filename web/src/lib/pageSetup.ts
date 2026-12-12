import { PAPER_PRESETS, type PageSetup, type PaperPreset, type Template } from '../types';

/**
 * Page geometry helpers. The server normalizes a landscape page to width >= height (schema.Normalize)
 * and leaves portrait pages as given, so the designer must store the same width/height or its canvas
 * and the rendered output disagree.
 */

/** Selects a paper preset, keeping the current orientation. CUSTOM keeps the current dimensions. */
export function withPaperPreset(ps: PageSetup, paper: PaperPreset): PageSetup {
  const info = PAPER_PRESETS[paper];
  if (paper === 'CUSTOM' || !info) return { ...ps, paper };
  let { widthMm, heightMm } = info;
  if (ps.orientation === 'landscape' && widthMm < heightMm) [widthMm, heightMm] = [heightMm, widthMm];
  return { ...ps, paper, widthMm, heightMm, continuous: !!info.continuous };
}

/** Switches orientation, making width/height agree with it (landscape: wide, portrait: tall). */
export function withOrientation(ps: PageSetup, orientation: 'portrait' | 'landscape'): PageSetup {
  const long = Math.max(ps.widthMm, ps.heightMm);
  const short = Math.min(ps.widthMm, ps.heightMm);
  return orientation === 'landscape'
    ? { ...ps, orientation, widthMm: long, heightMm: short }
    : { ...ps, orientation, widthMm: short, heightMm: long };
}

/** Printable horizontal width in millimeters (page width minus left and right margins). */
export function usablePageWidthMm(ps: PageSetup): number {
  const m = ps.margins || { top: 0, right: 0, bottom: 0, left: 0 };
  return Math.max(20, Number((ps.widthMm - (m.left || 0) - (m.right || 0)).toFixed(1)));
}

/**
 * Proportionally scales grid column widths so their sum equals `targetWidthMm` cleanly (0.0mm remainder),
 * keeping integer millimeter widths whenever `targetWidthMm` is an integer and columns have room.
 */
export function fitColumnsToWidth<T extends { widthMm: number }>(columns: T[], targetWidthMm: number): T[] {
  if (columns.length === 0 || !(targetWidthMm > 0)) return columns;
  const minCol = Math.min(6, Number((targetWidthMm / columns.length).toFixed(1)));
  const curTotal = columns.reduce((s, c) => s + Math.max(0.1, c.widthMm || 0), 0);
  const useInt = Number.isInteger(targetWidthMm) && targetWidthMm >= columns.length * 10;
  const roundStep = (v: number) => (useInt ? Math.round(v) : Math.round(v * 2) / 2);

  const widths = columns.map((c) => Math.max(minCol, roundStep(((c.widthMm || 1) / curTotal) * targetWidthMm)));
  const diff = Number((targetWidthMm - widths.reduce((a, b) => a + b, 0)).toFixed(1));
  let adjustIdx = widths.length - 1;
  if (widths[adjustIdx] + diff < minCol) {
    adjustIdx = widths.reduce((best, w, i) => (w > widths[best] ? i : best), 0);
  }
  widths[adjustIdx] = Math.max(minCol, Number((widths[adjustIdx] + diff).toFixed(1)));
  return columns.map((c, i) => ({ ...c, widthMm: widths[i] }));
}

/**
 * Checks that a parsed JSON value has the minimal shape the editor needs to render it. Returns a
 * Chinese error message, or null when the value can be applied. Full validation stays on the server.
 */
export function templateShapeError(value: unknown): string | null {
  if (!value || typeof value !== 'object' || Array.isArray(value)) return '模板必须是 JSON 对象';
  const t = value as Partial<Template>;
  if (t.mode !== 'grid' && t.mode !== 'form') return 'mode 必须是 "grid" 或 "form"';
  const ps = t.pageSetup;
  if (!ps || typeof ps !== 'object') return '缺少 pageSetup';
  if (!(Number(ps.widthMm) > 0) || !(Number(ps.heightMm) > 0)) return 'pageSetup.widthMm / heightMm 必须为正数';
  if (t.mode === 'grid') {
    const g = t.grid;
    if (!g || !Array.isArray(g.columns) || !Array.isArray(g.rows) || !Array.isArray(g.cells)) {
      return '网格模板需要 grid.columns、grid.rows、grid.cells 数组';
    }
    if (g.columns.length === 0 || g.rows.length === 0) return '网格模板至少需要一行一列';
  } else if (!t.form || !Array.isArray(t.form.elements)) {
    return '套打模板需要 form.elements 数组';
  }
  return null;
}
