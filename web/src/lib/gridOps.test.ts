import { describe, expect, it } from 'vitest';
import type { GridDef } from '../types';
import {
  deleteLines,
  expandRangeToMerges,
  exprNames,
  insertLines,
  mergeCells,
  remapExprRefs,
  remapTemplateRefs,
} from './gridOps';

const NO_NAMES: ReadonlySet<string> = new Set();

// Same layout as the editor's blank grid template: title, header, one detail row (B3 expands down), totals.
function sampleGrid(): GridDef {
  return {
    columns: [{ widthMm: 16 }, { widthMm: 74 }, { widthMm: 28 }, { widthMm: 34 }, { widthMm: 38 }],
    rows: [
      { heightMm: 12, band: 'reportHeader' },
      { heightMm: 9, band: 'pageHeader' },
      { heightMm: 8, band: 'detail' },
      { heightMm: 9, band: 'reportFooter' },
    ],
    pagination: { blankRowTemplateRow: 2, pageBreakAfterGroupCell: 'B3' },
    cells: [
      { row: 0, col: 0, colSpan: 5, kind: 'text', value: '标题' },
      { row: 1, col: 0, kind: 'text', value: '序号' },
      { row: 2, col: 1, kind: 'field', binding: { dataset: 'items', field: 'name' }, expand: 'down' },
      { row: 2, col: 2, kind: 'field', binding: { dataset: 'items', field: 'qty' }, leftParent: 'B3' },
      { row: 2, col: 4, kind: 'formula', formula: '=C3 * D3', leftParent: 'B3' },
      { row: 3, col: 0, colSpan: 4, kind: 'formula', formula: '="合计 C3：" + RMB(SUM(E3))' },
      { row: 3, col: 4, kind: 'formula', formula: '=SUM(E3)' },
      { row: 3, col: 3, kind: 'text', value: '共 ${COUNT(E3)} 行，items.C3 不变' },
    ],
  };
}

const cellAt = (g: GridDef, r: number, c: number) => g.cells.find((x) => x.row === r && x.col === c);

describe('remapExprRefs', () => {
  const down = (r: number, c: number) => ({ row: r + 1, col: c });
  it('shifts bare A1 references only', () => {
    expect(remapExprRefs('C3 * D3 + SUM(e3)', down, NO_NAMES)).toBe('C4 * D4 + SUM(E4)');
  });
  it('leaves strings, member names and function names alone', () => {
    expect(remapExprRefs('"C3" + items.C3 + LOG10(2) + \'A1\'', down, NO_NAMES)).toBe('"C3" + items.C3 + LOG10(2) + \'A1\'');
  });
  it('writes #REF! for deleted cells', () => {
    expect(remapExprRefs('A1 + B2', (r, c) => (r === 0 ? null : { row: r, col: c }), NO_NAMES)).toBe('#REF! + B2');
  });
  it('never shifts parameter or dataset names, matched case-sensitively like the engine', () => {
    // The engine looks "Q1" up as a parameter first; "q1" is no name, so it falls through to cell Q1.
    expect(remapExprRefs('Q1 + q1 + C3', down, new Set(['Q1']))).toBe('Q1 + Q2 + C4');
  });
});

describe('remapTemplateRefs', () => {
  const down = (r: number, c: number) => ({ row: r + 1, col: c });
  it('finds the placeholder end like the engine: a quoted "}" does not close it', () => {
    expect(remapTemplateRefs('共 ${IF(C3 > 0, "}", D3)} 件', down, NO_NAMES)).toBe('共 ${IF(C4 > 0, "}", D4)} 件');
  });
  it('leaves literal text and an unterminated placeholder untouched', () => {
    expect(remapTemplateRefs('${A1}{B1} 与 ${C3', down, NO_NAMES)).toBe('${A2}{B1} 与 ${C3');
  });
  it('skips names inside placeholders', () => {
    expect(remapTemplateRefs('${Q1}/${C3}', down, new Set(['Q1']))).toBe('${Q1}/${C4}');
  });
});

describe('insertLines', () => {
  it('inserting a row above the detail row moves formulas, parents and pagination anchors with it', () => {
    const g = insertLines(sampleGrid(), 'row', 2, NO_NAMES);
    expect(g.rows).toHaveLength(5);
    expect(g.rows[2].band).toBe('detail');
    expect(cellAt(g, 3, 4)?.formula).toBe('=C4 * D4');
    expect(cellAt(g, 3, 2)?.leftParent).toBe('B4');
    expect(cellAt(g, 4, 4)?.formula).toBe('=SUM(E4)');
    expect(cellAt(g, 4, 0)?.formula).toBe('="合计 C3：" + RMB(SUM(E4))');
    expect(cellAt(g, 4, 3)?.value).toBe('共 ${COUNT(E4)} 行，items.C3 不变');
    expect(g.pagination).toMatchObject({ blankRowTemplateRow: 3, pageBreakAfterGroupCell: 'B4' });
  });

  it('inserting a column inside a merged cell widens the merge', () => {
    const g = insertLines(sampleGrid(), 'col', 2, NO_NAMES);
    expect(cellAt(g, 0, 0)?.colSpan).toBe(6);
    expect(cellAt(g, 2, 5)?.formula).toBe('=D3 * E3');
    expect(cellAt(g, 3, 5)?.formula).toBe('=SUM(F3)');
    expect(g.columns).toHaveLength(6);
  });

  it('keeps a formula on a parameter named like a cell pointing at the parameter', () => {
    const tpl = { parameters: [{ name: 'Q1', type: 'number' }], datasets: [{ name: 'items', type: 'push' as const }] };
    const grid = { ...sampleGrid(), cells: [{ row: 2, col: 0, kind: 'formula' as const, formula: '=Q1 * C3 + COUNT(items)' }] };
    const g = insertLines(grid, 'row', 0, exprNames(tpl));
    expect(cellAt(g, 3, 0)?.formula).toBe('=Q1 * C4 + COUNT(items)');
  });
});

describe('deleteLines', () => {
  it('deleting a row shifts later references up', () => {
    const g = deleteLines(sampleGrid(), 'row', 1, NO_NAMES);
    expect(cellAt(g, 1, 4)?.formula).toBe('=C2 * D2');
    expect(cellAt(g, 1, 2)?.leftParent).toBe('B2');
    expect(cellAt(g, 2, 4)?.formula).toBe('=SUM(E2)');
    expect(g.pagination).toMatchObject({ blankRowTemplateRow: 1, pageBreakAfterGroupCell: 'B2' });
  });

  it('deleting the referenced row writes #REF! and clears row anchors pointing at it', () => {
    const g = deleteLines(sampleGrid(), 'row', 2, NO_NAMES);
    expect(cellAt(g, 2, 4)?.formula).toBe('=SUM(#REF!)');
    expect(g.pagination?.blankRowTemplateRow).toBeUndefined();
    expect(g.pagination?.pageBreakAfterGroupCell).toBeUndefined();
  });

  it('deleting a column inside a merge shrinks the merge instead of dropping it', () => {
    const g = deleteLines(sampleGrid(), 'col', 0, NO_NAMES);
    expect(cellAt(g, 0, 0)).toMatchObject({ value: '标题', colSpan: 4 });
    expect(cellAt(g, 3, 0)?.colSpan).toBe(3);
    expect(cellAt(g, 2, 3)?.formula).toBe('=B3 * C3');
  });
});

describe('mergeCells', () => {
  it('grows the range to cover merges it partially overlaps so no two merges overlap', () => {
    const g = sampleGrid();
    // A4:D4 is merged; selecting D3:E4 touches it.
    expect(expandRangeToMerges(g, { r1: 2, c1: 3, r2: 3, c2: 4 })).toEqual({ r1: 2, c1: 0, r2: 3, c2: 4 });
    const res = mergeCells(g, { r1: 3, c1: 3, r2: 3, c2: 4 })!;
    expect(res.range).toEqual({ r1: 3, c1: 0, r2: 3, c2: 4 });
    const covering = res.grid.cells.filter((c) => c.row <= 3 && c.row + (c.rowSpan || 1) > 3);
    expect(covering).toHaveLength(1);
    expect(covering[0]).toMatchObject({ row: 3, col: 0, colSpan: 5 });
  });

  it('keeps the top-left cell content', () => {
    const res = mergeCells(sampleGrid(), { r1: 2, c1: 2, r2: 2, c2: 1 })!;
    expect(cellAt(res.grid, 2, 1)).toMatchObject({ colSpan: 2, binding: { field: 'name' } });
    expect(cellAt(res.grid, 2, 2)).toBeUndefined();
  });

  it('expands top-left to bottom-right drag selections across full-width merged title/chart rows (no L-shaped drop)', () => {
    const attendanceGrid: GridDef = {
      columns: [{ widthMm: 52 }, { widthMm: 34 }, { widthMm: 34 }, { widthMm: 34 }, { widthMm: 34 }, { widthMm: 42 }],
      rows: [
        { heightMm: 14, band: 'reportHeader' },
        { heightMm: 14, band: 'pageHeader' },
        { heightMm: 9, band: 'detail' },
        { heightMm: 10, band: 'reportFooter' },
        { heightMm: 62, band: 'reportFooter' },
      ],
      cells: [
        { row: 0, col: 0, colSpan: 6, kind: 'text', value: '月报标题' },
        { row: 1, col: 0, kind: 'diagonal', diagonal: { titles: ['部门', '统计', '指标'] } },
        { row: 4, col: 0, colSpan: 6, kind: 'chart', chart: { type: 'bar', dataset: 'dept', labelField: 'name', valueField: 'score' } },
      ],
    };
    // Dragging from A2 (1,0) into merged chart cell A5:F5 (origin 4,0) expands to full A2:F5 (1..4, 0..5)
    expect(expandRangeToMerges(attendanceGrid, { r1: 1, c1: 0, r2: 4, c2: 0 })).toEqual({
      r1: 1,
      c1: 0,
      r2: 4,
      c2: 5,
    });
    // Dragging from A1 (0,0) to bottom-right selects entire A1:F5 (0..4, 0..5)
    expect(expandRangeToMerges(attendanceGrid, { r1: 0, c1: 0, r2: 4, c2: 2 })).toEqual({
      r1: 0,
      c1: 0,
      r2: 4,
      c2: 5,
    });
    // Partial selection A2:D4 not touching row 0 or row 4 stays exact A2:D4
    expect(expandRangeToMerges(attendanceGrid, { r1: 1, c1: 0, r2: 3, c2: 3 })).toEqual({
      r1: 1,
      c1: 0,
      r2: 3,
      c2: 3,
    });
  });
});
