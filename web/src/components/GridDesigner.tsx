import React, { useEffect, useId, useMemo, useRef, useState } from 'react';
import {
  AlignCenter,
  AlignLeft,
  AlignRight,
  ArrowDown,
  ArrowRight,
  BarChart3,
  Bold,
  Combine,
  Database,
  Eraser,
  Eye,
  Layers,
  Pencil,
  Plus,
  SlidersHorizontal,
  Split,
  Trash2,
} from 'lucide-react';
import { Button, Select, Switch, useWindowSizeClass } from '@tokeny/ui';
import {
  BandType,
  BorderSet,
  BorderSide,
  CSS_PX_PER_MM,
  GridCellDef,
  PAPER_PRESETS,
  PaperPreset,
  SortSpec,
  Style,
  Template,
  colToLetters,
  coordToA1,
  mergeBorderSets,
  parseA1,
  ptToPx,
  resolveBorderSides,
  resolveCellStyle,
} from '../types';
import { deleteLines, expandRangeToMerges, exprNames, insertLines, mergeCells } from '../lib/gridOps';
import { fitColumnsToWidth, usablePageWidthMm, withOrientation, withPaperPreset } from '../lib/pageSetup';
import { GridCellVisual } from './GridCellVisual';
import { WatermarkSettings } from './WatermarkSettings';

const BORDER_WIDTH_PRESETS = [
  { label: '极细', value: 0.15 },
  { label: '细', value: 0.25 },
  { label: '中粗', value: 0.35 },
  { label: '粗', value: 0.5 },
  { label: '特粗', value: 0.75 },
];

function cssCellBorder(b: BorderSide | undefined, scale: number): string {
  if (!b || b.width <= 0) return '1px dashed #e2e8f0';
  const style = b.style === 'double' ? 'double' : b.style === 'dashed' ? 'dashed' : 'solid';
  const minPx = style === 'double' ? 3 : 1;
  const px = Math.max(minPx, Math.round(b.width * scale));
  return `${px}px ${style} ${b.color || '#334155'}`;
}

const BAND_META: Record<BandType, { label: string; cls: string }> = {
  reportHeader: { label: '报头', cls: 'bg-indigo-100 text-indigo-700 border-indigo-200' },
  pageHeader: { label: '页眉', cls: 'bg-sky-100 text-sky-700 border-sky-200' },
  detail: { label: '明细', cls: 'bg-emerald-100 text-emerald-700 border-emerald-200' },
  pageFooter: { label: '页尾', cls: 'bg-amber-100 text-amber-700 border-amber-200' },
  reportFooter: { label: '报尾', cls: 'bg-purple-100 text-purple-700 border-purple-200' },
};

const BAND_ORDER: BandType[] = ['reportHeader', 'pageHeader', 'detail', 'pageFooter', 'reportFooter'];
const PX_PER_MM = CSS_PX_PER_MM;

interface Props {
  template: Template;
  onChange: (next: Template) => void;
  zoom: number;
  /** The selected range in A1 notation (["B3"] or ["B3:D5"]) once the user selects; null on unmount. */
  onSelectionChange?: (cells: string[] | null) => void;
}

export const GridDesigner: React.FC<Props> = ({ template, onChange, zoom, onSelectionChange }) => {
  const grid = template.grid!;
  const [sel, setSel] = useState<{ r1: number; c1: number; r2: number; c2: number }>({ r1: 0, c1: 0, r2: 0, c2: 0 });
  const [draggingSel, setDraggingSel] = useState(false);
  const [editingCell, setEditingCell] = useState<{ r: number; c: number } | null>(null);
  const [inlineVal, setInlineVal] = useState('');
  const [leftTab, setLeftTab] = useState<'tree' | 'fields'>('tree');
  const [rightTab, setRightTab] = useState<'cell' | 'page'>('cell');
  const [showSampleValues, setShowSampleValues] = useState(false);
  const [ctxMenu, setCtxMenu] = useState<{ x: number; y: number; r: number; c: number } | null>(null);
  const rootRef = useRef<HTMLDivElement>(null);
  const theadRowRef = useRef<HTMLTableRowElement>(null);
  const tbodyRef = useRef<HTMLTableSectionElement>(null);

  const pointToGridCoord = (clientX: number, clientY: number, fallbackR = 0, fallbackC = 0) => {
    let col = fallbackC;
    const hCells = theadRowRef.current?.cells;
    if (hCells && hCells.length > 1) {
      col = hCells.length - 2;
      for (let i = 1; i < hCells.length; i++) {
        if (clientX < hCells[i].getBoundingClientRect().right) {
          col = i - 1;
          break;
        }
      }
    }
    let row = fallbackR;
    const tRows = tbodyRef.current?.rows;
    if (tRows && tRows.length > 0) {
      row = tRows.length - 1;
      for (let i = 0; i < tRows.length; i++) {
        if (clientY < tRows[i].getBoundingClientRect().bottom) {
          row = i;
          break;
        }
      }
    }
    return { row, col };
  };

  const scale = (PX_PER_MM * zoom) / 100;

  // Map occupied coordinates -> owning cell
  const cellLookup = useMemo(() => {
    const map = new Map<string, { cell: GridCellDef; index: number; isOrigin: boolean }>();
    grid.cells.forEach((cell, idx) => {
      const rs = cell.rowSpan || 1;
      const cs = cell.colSpan || 1;
      for (let r = cell.row; r < cell.row + rs; r++) {
        for (let c = cell.col; c < cell.col + cs; c++) {
          map.set(`${r}:${c}`, { cell, index: idx, isOrigin: r === cell.row && c === cell.col });
        }
      }
    });
    return map;
  }, [grid.cells]);

  const activeEntry = cellLookup.get(`${sel.r1}:${sel.c1}`);
  const activeCell = activeEntry?.cell;
  const activeRow = activeCell ? activeCell.row : sel.r1;
  const activeCol = activeCell ? activeCell.col : sel.c1;
  // Effective style (styleRef chain + inline) so the toolbar shows and toggles what is actually rendered.
  const activeStyle = resolveCellStyle(template.styles, activeCell?.styleRef, activeCell?.style);
  const activeBorders = useMemo(() => resolveBorderSides(activeStyle), [activeStyle]);
  const firstActiveSide = activeBorders.top || activeBorders.right || activeBorders.bottom || activeBorders.left;
  const [borderDraft, setBorderDraft] = useState<{ width: number; color: string; style: 'solid' | 'dashed' | 'double' }>({
    width: 0.35,
    color: '#1e293b',
    style: 'solid',
  });

  useEffect(() => {
    const s = activeBorders.top || activeBorders.right || activeBorders.bottom || activeBorders.left;
    if (s && s.width > 0) {
      setBorderDraft({
        width: Number(s.width.toFixed(2)),
        color: s.color || '#1e293b',
        style: s.style || 'solid',
      });
    }
  }, [activeRow, activeCol, activeBorders.top?.width, activeBorders.right?.width, activeBorders.bottom?.width, activeBorders.left?.width, activeBorders.top?.color, activeBorders.top?.style]);

  // Undo/redo or row/column deletion can shrink the grid under the current selection.
  useEffect(() => {
    const maxR = grid.rows.length - 1;
    const maxC = grid.columns.length - 1;
    if (Math.max(sel.r1, sel.r2) > maxR || Math.max(sel.c1, sel.c2) > maxC) {
      setSel((s) => ({ r1: Math.min(s.r1, maxR), c1: Math.min(s.c1, maxC), r2: Math.min(s.r2, maxR), c2: Math.min(s.c2, maxC) }));
    }
    if (editingCell && (editingCell.r > maxR || editingCell.c > maxC)) setEditingCell(null);
  }, [grid.rows.length, grid.columns.length, sel, editingCell]);

  // Expand any selection touching a merged cell to the closed bounding rectangle (Excel/WPS behavior).
  const mergedSel = useMemo(() => expandRangeToMerges(grid, sel), [grid, sel]);
  const minR = mergedSel.r1;
  const maxR = mergedSel.r2;
  const minC = mergedSel.c1;
  const maxC = mergedSel.c2;
  const isSingleLogicalCell = activeCell
    ? minR === activeCell.row &&
      minC === activeCell.col &&
      maxR === activeCell.row + (activeCell.rowSpan || 1) - 1 &&
      maxC === activeCell.col + (activeCell.colSpan || 1) - 1
    : minR === maxR && minC === maxC;

  const selStart = coordToA1(minR, minC);
  const selEnd = coordToA1(maxR, maxC);
  const selA1 = isSingleLogicalCell ? coordToA1(activeRow, activeCol) : `${selStart}:${selEnd}`;
  const onSelectionChangeRef = useRef(onSelectionChange);
  onSelectionChangeRef.current = onSelectionChange;
  const initialSelRef = useRef(selA1);
  const selTouchedRef = useRef(false);
  // Reports selections the user makes (not the initial A1), once a drag-select ends.
  useEffect(() => {
    if (draggingSel || (!selTouchedRef.current && selA1 === initialSelRef.current)) return;
    selTouchedRef.current = true;
    onSelectionChangeRef.current?.([selA1]);
  }, [selA1, draggingSel]);
  useEffect(() => () => onSelectionChangeRef.current?.(null), []);

  const colX = useMemo(() => {
    const xs: number[] = [0];
    for (const c of grid.columns) xs.push(xs[xs.length - 1] + c.widthMm * scale);
    return xs;
  }, [grid.columns, scale]);

  const margins = template.pageSetup.margins || { top: 10, right: 10, bottom: 10, left: 10 };
  const usableWidthMm = usablePageWidthMm(template.pageSetup);
  const totalColWidthMm = Number(grid.columns.reduce((s, c) => s + c.widthMm, 0).toFixed(1));
  const hasRightExpand = useMemo(() => grid.cells.some((c) => c.expand === 'right'), [grid.cells]);
  const widthGapMm = Number((usableWidthMm - totalColWidthMm).toFixed(1));

  const handleFitPageWidth = () => {
    mutateGrid((d) => {
      d.grid!.columns = fitColumnsToWidth(d.grid!.columns, usablePageWidthMm(d.pageSetup));
    });
  };

  const rowY = useMemo(() => {
    const ys: number[] = [0];
    for (const r of grid.rows) ys.push(ys[ys.length - 1] + r.heightMm * scale);
    return ys;
  }, [grid.rows, scale]);

  const parentArrows = useMemo(() => {
    if (!activeCell) return [];
    const arrows: { from: { r: number; c: number }; to: { r: number; c: number }; color: string; label: string }[] = [];
    const findAutoLeft = (): { r: number; c: number } | null => {
      for (let cc = activeCell.col - 1; cc >= 0; cc--) {
        const ent = cellLookup.get(`${activeCell.row}:${cc}`);
        if (ent?.isOrigin && ent.cell.expand === 'down') return { r: ent.cell.row, c: ent.cell.col };
      }
      return null;
    };
    const findAutoTop = (): { r: number; c: number } | null => {
      for (let rr = activeCell.row - 1; rr >= 0; rr--) {
        const ent = cellLookup.get(`${rr}:${activeCell.col}`);
        if (ent?.isOrigin && ent.cell.expand === 'right') return { r: ent.cell.row, c: ent.cell.col };
      }
      return null;
    };
    const lp = activeCell.leftParent || 'auto';
    if (lp !== 'none') {
      const target = lp === 'auto' ? findAutoLeft() : (() => { const p = parseA1(lp); return p ? { r: p.row, c: p.col } : null; })();
      if (target) arrows.push({ from: { r: activeCell.row, c: activeCell.col }, to: target, color: '#2563eb', label: `左父格 ${coordToA1(target.r, target.c)}` });
    }
    const tp = activeCell.topParent || 'auto';
    if (tp !== 'none') {
      const target = tp === 'auto' ? findAutoTop() : (() => { const p = parseA1(tp); return p ? { r: p.row, c: p.col } : null; })();
      if (target) arrows.push({ from: { r: activeCell.row, c: activeCell.col }, to: target, color: '#9333ea', label: `上父格 ${coordToA1(target.r, target.c)}` });
    }
    return arrows;
  }, [activeCell, cellLookup]);

  const mutateGrid = (fn: (draft: Template) => void) => {
    const next: Template = structuredClone(template);
    fn(next);
    onChange(next);
  };

  const upsertCell = (r: number, c: number, patch: Partial<GridCellDef>) => {
    mutateGrid((draft) => {
      const g = draft.grid!;
      const idx = g.cells.findIndex((x) => x.row === r && x.col === c);
      if (idx >= 0) {
        g.cells[idx] = { ...g.cells[idx], ...patch };
      } else {
        g.cells.push({
          row: r,
          col: c,
          rowSpan: 1,
          colSpan: 1,
          kind: 'text',
          expand: 'none',
          leftParent: 'auto',
          topParent: 'auto',
          ...patch,
        });
      }
    });
  };

  const clearRange = (r1: number, c1: number, r2: number, c2: number) => {
    mutateGrid((draft) => {
      const g = draft.grid!;
      g.cells = g.cells.map((x) =>
        x.row >= r1 && x.row <= r2 && x.col >= c1 && x.col <= c2
          ? {
              ...x,
              kind: 'text',
              value: '',
              formula: undefined,
              binding: undefined,
              diagonal: undefined,
              chart: undefined,
              barcode: undefined,
              qrcode: undefined,
              image: undefined,
            }
          : x,
      );
    });
  };

  /**
   * Applies a style/border mutation to every cell in the current selection [minR..maxR, minC..maxC],
   * materializing empty grid slots when needed so drag-selected ranges behave like Excel/WPS.
   */
  const updateSelectionStyle = (
    fn: (curInline: Style, resolved: Style, r: number, c: number, rs: number, cs: number) => Style,
  ) => {
    const r1 = minR;
    const r2 = maxR;
    const c1 = minC;
    const c2 = maxC;
    mutateGrid((draft) => {
      const g = draft.grid!;
      const occupied = new Set<string>();
      const targetIdx = new Set<number>();
      g.cells.forEach((cell, idx) => {
        const rs = cell.rowSpan || 1;
        const cs = cell.colSpan || 1;
        let hits = false;
        for (let rr = cell.row; rr < cell.row + rs; rr++) {
          for (let cc = cell.col; cc < cell.col + cs; cc++) {
            occupied.add(`${rr}:${cc}`);
            if (rr >= r1 && rr <= r2 && cc >= c1 && cc <= c2) hits = true;
          }
        }
        if (hits) targetIdx.add(idx);
      });
      for (let rr = r1; rr <= r2; rr++) {
        for (let cc = c1; cc <= c2; cc++) {
          if (!occupied.has(`${rr}:${cc}`)) {
            g.cells.push({
              row: rr,
              col: cc,
              rowSpan: 1,
              colSpan: 1,
              kind: 'text',
              expand: 'none',
              leftParent: 'auto',
              topParent: 'auto',
            });
            targetIdx.add(g.cells.length - 1);
          }
        }
      }
      targetIdx.forEach((idx) => {
        const cell = g.cells[idx];
        const rs = cell.rowSpan || 1;
        const cs = cell.colSpan || 1;
        const resolved = resolveCellStyle(draft.styles, cell.styleRef, cell.style);
        g.cells[idx] = {
          ...cell,
          style: fn(cell.style || {}, resolved, cell.row, cell.col, rs, cs),
        };
      });
    });
  };

  const applyBorderPreset = (mode: 'all' | 'outer' | 'topBottom' | 'bottom' | 'none') => {
    const r1 = minR;
    const r2 = maxR;
    const c1 = minC;
    const c2 = maxC;
    const side: BorderSide = { width: borderDraft.width, color: borderDraft.color, style: borderDraft.style };
    const zero: BorderSide = { width: 0, color: borderDraft.color, style: 'solid' };

    updateSelectionStyle((curInline, resolved, r, c, rs, cs) => {
      if (mode === 'none') {
        return { ...curInline, border: { all: zero } };
      }
      if (mode === 'all') {
        return { ...curInline, border: { all: side } };
      }
      const curSides = resolveBorderSides(resolved);
      const nextBorder: BorderSet = {
        top: curSides.top || zero,
        right: curSides.right || zero,
        bottom: curSides.bottom || zero,
        left: curSides.left || zero,
      };
      if (mode === 'outer') {
        if (r === r1) nextBorder.top = side;
        if (r + rs - 1 === r2) nextBorder.bottom = side;
        if (c === c1) nextBorder.left = side;
        if (c + cs - 1 === c2) nextBorder.right = side;
      } else if (mode === 'topBottom') {
        if (r === r1) nextBorder.top = side;
        if (r + rs - 1 === r2) nextBorder.bottom = side;
      } else if (mode === 'bottom') {
        nextBorder.bottom = side;
      }
      return { ...curInline, border: nextBorder };
    });
  };

  const toggleBorderSide = (key: 'top' | 'right' | 'bottom' | 'left') => {
    const turningOff = !!activeBorders[key];
    const side: BorderSide = turningOff
      ? { width: 0, color: borderDraft.color, style: 'solid' }
      : { width: borderDraft.width, color: borderDraft.color, style: borderDraft.style };
    const zero: BorderSide = { width: 0, color: borderDraft.color, style: 'solid' };
    updateSelectionStyle((curInline, resolved) => {
      const curSides = resolveBorderSides(resolved);
      const base: BorderSet = {
        top: curSides.top || zero,
        right: curSides.right || zero,
        bottom: curSides.bottom || zero,
        left: curSides.left || zero,
      };
      return { ...curInline, border: mergeBorderSets(base, { [key]: side }) };
    });
  };

  const updateBorderAppearance = (
    patch: Partial<{ width: number; color: string; style: 'solid' | 'dashed' | 'double' }>,
    autoApplyIfEmpty = false,
  ) => {
    const next = { ...borderDraft, ...patch };
    setBorderDraft(next);
    const nextSide: BorderSide = { width: next.width, color: next.color, style: next.style };
    const zero: BorderSide = { width: 0, color: next.color, style: 'solid' };
    updateSelectionStyle((curInline, resolved) => {
      const curSides = resolveBorderSides(resolved);
      const hasAny = !!(curSides.top || curSides.right || curSides.bottom || curSides.left);
      if (!hasAny) {
        return autoApplyIfEmpty ? { ...curInline, border: { all: nextSide } } : curInline;
      }
      return {
        ...curInline,
        border: {
          top: curSides.top ? nextSide : zero,
          right: curSides.right ? nextSide : zero,
          bottom: curSides.bottom ? nextSide : zero,
          left: curSides.left ? nextSide : zero,
        },
      };
    });
  };

  const beginInlineEdit = (r: number, c: number) => {
    const cell = cellLookup.get(`${r}:${c}`)?.cell;
    setInlineVal(cellEditText(cell));
    setEditingCell({ r: cell ? cell.row : r, c: cell ? cell.col : c });
  };

  const commitInlineEdit = (r: number, c: number, raw: string) => {
    setEditingCell(null);
    // An unchanged commit must not rewrite the cell: a field cell's edit text is "dataset.field", which
    // would otherwise turn the binding into static text.
    if (raw === cellEditText(cellLookup.get(`${r}:${c}`)?.cell)) return;
    upsertCell(r, c, cellContentPatch(raw));
  };

  // Global mousemove tracks true (row, col) across merged cells & beyond table edges; mouseup ends drag-select!
  useEffect(() => {
    if (!draggingSel) return;
    const onMouseMove = (e: MouseEvent) => {
      if ((e.buttons & 1) === 0) {
        setDraggingSel(false);
        return;
      }
      const pt = pointToGridCoord(e.clientX, e.clientY);
      setSel((s) => (s.r2 === pt.row && s.c2 === pt.col ? s : { ...s, r2: pt.row, c2: pt.col }));
    };
    window.addEventListener('mousemove', onMouseMove);
    return () => window.removeEventListener('mousemove', onMouseMove);
  }, [draggingSel]);

  useEffect(() => {
    const onMouseUp = () => setDraggingSel(false);
    const onClick = () => setCtxMenu(null);
    window.addEventListener('mouseup', onMouseUp);
    window.addEventListener('click', onClick);
    return () => {
      window.removeEventListener('mouseup', onMouseUp);
      window.removeEventListener('click', onClick);
    };
  }, []);

  useEffect(() => {
    const onKeyDown = (e: KeyboardEvent) => {
      if (editingCell) return;
      const target = e.target as HTMLElement;
      // Only react to keys aimed at the sheet, not at modals, drawers or menus outside the designer.
      if (target !== document.body && !rootRef.current?.contains(target)) return;
      if (target.tagName === 'INPUT' || target.tagName === 'TEXTAREA' || target.tagName === 'SELECT') return;
      if ((e.ctrlKey || e.metaKey) && !e.altKey && e.key.toLowerCase() === 'a') {
        e.preventDefault();
        setSel({ r1: 0, c1: 0, r2: grid.rows.length - 1, c2: grid.columns.length - 1 });
        return;
      }
      if (e.ctrlKey || e.metaKey || e.altKey) return;
      const rs = activeCell?.rowSpan || 1;
      const cs = activeCell?.colSpan || 1;
      const go = (r: number, c: number) => setSel({ r1: r, c1: c, r2: r, c2: c });
      if (e.key === 'Delete' || e.key === 'Backspace') {
        e.preventDefault();
        clearRange(minR, minC, maxR, maxC);
      } else if (e.key === 'Enter' || e.key === 'F2') {
        e.preventDefault();
        beginInlineEdit(activeRow, activeCol);
      } else if (e.key === 'ArrowDown') {
        e.preventDefault();
        if (e.shiftKey) setSel((s) => ({ ...s, r2: Math.min(grid.rows.length - 1, s.r2 + 1) }));
        else go(Math.min(grid.rows.length - 1, activeRow + rs), activeCol);
      } else if (e.key === 'ArrowUp') {
        e.preventDefault();
        if (e.shiftKey) setSel((s) => ({ ...s, r2: Math.max(0, s.r2 - 1) }));
        else go(Math.max(0, activeRow - 1), activeCol);
      } else if (e.key === 'ArrowRight') {
        e.preventDefault();
        if (e.shiftKey) setSel((s) => ({ ...s, c2: Math.min(grid.columns.length - 1, s.c2 + 1) }));
        else go(activeRow, Math.min(grid.columns.length - 1, activeCol + cs));
      } else if (e.key === 'ArrowLeft') {
        e.preventDefault();
        if (e.shiftKey) setSel((s) => ({ ...s, c2: Math.max(0, s.c2 - 1) }));
        else go(activeRow, Math.max(0, activeCol - 1));
      }
    };
    window.addEventListener('keydown', onKeyDown);
    return () => window.removeEventListener('keydown', onKeyDown);
  });

  const handleMerge = () => {
    const res = mergeCells(grid, sel);
    if (!res) return;
    mutateGrid((draft) => {
      draft.grid = res.grid;
    });
    setSel({ r1: res.range.r1, c1: res.range.c1, r2: res.range.r1, c2: res.range.c1 });
  };

  const handleUnmerge = () => {
    const rs = activeCell?.rowSpan || 1;
    const cs = activeCell?.colSpan || 1;
    if (!activeCell || (rs <= 1 && cs <= 1)) return;
    const r0 = activeCell.row;
    const c0 = activeCell.col;
    upsertCell(r0, c0, { rowSpan: 1, colSpan: 1 });
    setSel({ r1: r0, c1: c0, r2: r0 + rs - 1, c2: c0 + cs - 1 });
  };

  const insertRowAt = (at: number) => {
    mutateGrid((draft) => {
      draft.grid = insertLines(draft.grid!, 'row', at, exprNames(draft));
    });
    setSel({ r1: at, c1: sel.c1, r2: at, c2: sel.c1 });
  };

  const insertColAt = (at: number) => {
    mutateGrid((draft) => {
      draft.grid = insertLines(draft.grid!, 'col', at, exprNames(draft));
    });
    setSel({ r1: sel.r1, c1: at, r2: sel.r1, c2: at });
  };

  const handleDeleteRow = (r: number) => {
    if (grid.rows.length <= 1) return;
    mutateGrid((draft) => {
      draft.grid = deleteLines(draft.grid!, 'row', r, exprNames(draft));
    });
    const nr = Math.min(r, grid.rows.length - 2);
    setSel({ r1: nr, c1: sel.c1, r2: nr, c2: sel.c1 });
  };

  const handleDeleteCol = (colIdx: number) => {
    if (grid.columns.length <= 1) return;
    mutateGrid((draft) => {
      draft.grid = deleteLines(draft.grid!, 'col', colIdx, exprNames(draft));
    });
    const nc = Math.min(colIdx, grid.columns.length - 2);
    setSel({ r1: sel.r1, c1: nc, r2: sel.r1, c2: nc });
  };

  const setRowBand = (r: number, band: BandType) => {
    mutateGrid((draft) => { draft.grid!.rows[r].band = band; });
  };

  const cycleRowBand = (r: number) => {
    const cur = grid.rows[r].band || 'detail';
    setRowBand(r, BAND_ORDER[(BAND_ORDER.indexOf(cur) + 1) % BAND_ORDER.length]);
  };

  const datasetFields = useMemo(() => {
    return (template.datasets || []).map((ds) => ({
      name: ds.name,
      fields: Object.keys(ds.sampleData?.[0] || {}),
    }));
  }, [template.datasets]);

  // Structured Cell Outline grouped by Band for fast navigation
  const cellOutlineByBand = useMemo(() => {
    const groups = new Map<BandType, GridCellDef[]>();
    for (const b of BAND_ORDER) groups.set(b, []);
    const sorted = [...grid.cells].sort((a, b) => a.row - b.row || a.col - b.col);
    for (const c of sorted) {
      const b = grid.rows[c.row]?.band || 'detail';
      groups.get(b)?.push(c);
    }
    return BAND_ORDER.map((b) => ({ band: b, cells: groups.get(b) || [] })).filter((g) => g.cells.length > 0);
  }, [grid.cells, grid.rows]);

  const { isExpanded: isDesktop } = useWindowSizeClass();
  const [mobilePane, setMobilePane] = useState<'left' | 'right' | null>(null);
  const fxBarValue = cellEditText(activeCell);

  return (
    <div ref={rootRef} className="relative flex flex-1 min-h-0 overflow-hidden">
      {!isDesktop && mobilePane && (
        <div
          className="fixed inset-0 z-30 bg-black/40 backdrop-blur-[1px]"
          onClick={() => setMobilePane(null)}
        />
      )}
      {/* Left Panel: Cell Outline Tree + Dataset Field Tree */}
      <aside
        className={
          isDesktop
            ? 'w-56 xl:w-64 shrink-0 border-r border-line bg-surface flex flex-col'
            : mobilePane === 'left'
              ? 'fixed inset-y-12 left-0 z-40 w-[min(300px,85vw)] border-r border-line bg-surface flex flex-col shadow-2xl'
              : 'hidden'
        }
      >
        <div className="flex border-b border-slate-200 text-xs font-semibold">
          <button
            onClick={() => setLeftTab('tree')}
            className={`flex-1 py-2.5 flex items-center justify-center gap-1.5 ${leftTab === 'tree' ? 'text-indigo-600 border-b-2 border-indigo-600 bg-indigo-50/30' : 'text-slate-500'}`}
          >
            <Layers className="w-3.5 h-3.5" /> 单元格大纲 ({grid.cells.length})
          </button>
          <button
            onClick={() => setLeftTab('fields')}
            className={`flex-1 py-2.5 flex items-center justify-center gap-1.5 ${leftTab === 'fields' ? 'text-indigo-600 border-b-2 border-indigo-600 bg-indigo-50/30' : 'text-slate-500'}`}
          >
            <Database className="w-3.5 h-3.5" /> 数据字段
          </button>
        </div>

        <div className="flex-1 overflow-y-auto p-2 space-y-2.5">
          {leftTab === 'tree' ? (
            cellOutlineByBand.map(({ band, cells }) => {
              const bm = BAND_META[band];
              return (
                <div key={band} className="space-y-0.5">
                  <div className="px-1.5 py-0.5 text-[10px] font-bold flex items-center gap-1.5 text-slate-500">
                    <span className={`px-1.5 py-0.2 rounded border ${bm.cls}`}>{bm.label}</span>
                    <span>{cells.length} 格</span>
                  </div>
                  {cells.map((c) => {
                    const isAct = activeRow === c.row && activeCol === c.col;
                    const txt =
                      c.kind === 'field' && c.binding ? `${c.binding.dataset}.${c.binding.field}` :
                      c.kind === 'formula' ? c.formula || '=' :
                      c.kind === 'diagonal' ? (c.diagonal?.titles || []).join(' / ') :
                      c.kind === 'chart' ? c.chart?.title || '统计图表' :
                      c.kind === 'barcode' ? `条码 ${c.barcode?.value || ''}` :
                      c.value || '(空)';
                    return (
                      <button
                        key={`${c.row}:${c.col}`}
                        onClick={() => { setSel({ r1: c.row, c1: c.col, r2: c.row, c2: c.col }); setRightTab('cell'); }}
                        className={`w-full text-left px-2 py-1 rounded-md text-[11px] flex items-center gap-1.5 border transition-colors ${
                          isAct ? 'bg-indigo-50 border-indigo-300 text-indigo-900 font-semibold' : 'border-transparent hover:bg-slate-50 text-slate-700'
                        }`}
                      >
                        <span className="font-mono text-[10px] text-slate-400 w-6 shrink-0">{coordToA1(c.row, c.col)}</span>
                        <span className="truncate flex-1">{txt}</span>
                        {c.expand === 'down' && <ArrowDown className="w-3 h-3 text-emerald-600 shrink-0" />}
                        {c.expand === 'right' && <ArrowRight className="w-3 h-3 text-purple-600 shrink-0" />}
                        {c.kind === 'chart' && <BarChart3 className="w-3 h-3 text-indigo-600 shrink-0" />}
                      </button>
                    );
                  })}
                </div>
              );
            })
          ) : (
            <>
              {datasetFields.length === 0 && <p className="text-xs text-slate-400 px-1">当前模板暂无数据集字段</p>}
              {datasetFields.map((ds) => (
                <div key={ds.name} className="rounded-lg border border-slate-100 bg-slate-50/70 p-2">
                  <div className="text-xs font-semibold text-slate-700 mb-1.5 flex items-center justify-between">
                    <span>{ds.name}</span>
                    <span className="text-[10px] text-slate-400">{ds.fields.length} 字段</span>
                  </div>
                  <div className="flex flex-wrap gap-1">
                    {ds.fields.map((f) => (
                      <button
                        key={f}
                        draggable
                        onDragStart={(e) => e.dataTransfer.setData('application/inkgrid-field', JSON.stringify({ dataset: ds.name, field: f }))}
                        onClick={() => {
                          const band = grid.rows[activeRow]?.band || 'detail';
                          upsertCell(activeRow, activeCol, {
                            kind: 'field',
                            binding: { dataset: ds.name, field: f, mode: 'list' },
                            expand: band === 'detail' ? 'down' : 'none',
                          });
                        }}
                        title="拖拽到单元格或点击直接绑定"
                        className="text-[11px] px-2 py-0.5 rounded bg-white border border-slate-200 text-slate-700 hover:border-indigo-400 hover:text-indigo-700 cursor-grab active:cursor-grabbing shadow-2xs"
                      >
                        {f}
                      </button>
                    ))}
                  </div>
                </div>
              ))}
            </>
          )}
        </div>
        <div className="p-2.5 border-t border-slate-100 text-[10px] text-slate-400 leading-relaxed bg-slate-50/70">
          鼠标拖选区域合并 · 双击就地改格<br />
          右键单元格快速插行/插列/切行带 · Ctrl+Z 撤销
        </div>
      </aside>

      {/* Center Column: Excel-style Formula Bar + Mini Formatting Toolbar + Grid Sheet */}
      <div className="flex-1 flex flex-col min-w-0 overflow-hidden">
        {/* Excel-style Formula Bar & Quick Toolbar */}
        <div className="ig-toolbar bg-surface border-b border-line px-3 py-1.5 flex flex-wrap items-center gap-1.5 text-xs shrink-0">
          {!isDesktop && (
            <div className="flex items-center gap-1 shrink-0">
              <Button
                size="sm"
                variant={mobilePane === 'left' ? 'soft' : 'secondary'}
                leadingIcon={<Layers className="w-3.5 h-3.5" />}
                onClick={() => setMobilePane((p) => (p === 'left' ? null : 'left'))}
              >
                大纲
              </Button>
              <Button
                size="sm"
                variant={mobilePane === 'right' ? 'soft' : 'secondary'}
                leadingIcon={<SlidersHorizontal className="w-3.5 h-3.5" />}
                onClick={() => setMobilePane((p) => (p === 'right' ? null : 'right'))}
              >
                属性
              </Button>
            </div>
          )}
          <div className="flex items-center gap-1.5 flex-1 min-w-[200px]">
            <span className="font-mono font-bold text-indigo-700 bg-indigo-50 px-2 py-0.5 rounded min-w-[40px] text-center shrink-0">
              {coordToA1(activeRow, activeCol)}
            </span>
            <span className="font-serif italic font-bold text-slate-400 select-none shrink-0">fx</span>
            <input
              value={fxBarValue}
              onChange={(e) => upsertCell(activeRow, activeCol, cellContentPatch(e.target.value))}
              placeholder="输入文本、${数据集.字段} 或 =SUM(...) 公式..."
              className="flex-1 min-w-[100px] rounded border border-slate-200 px-2.5 py-1 font-mono text-xs bg-slate-50 focus:bg-white focus:outline-none focus:ring-1 focus:ring-indigo-500"
            />
          </div>
          <div className="flex items-center gap-1 shrink-0">
            <button onClick={() => updateSelectionStyle((cur) => ({ ...cur, bold: !activeStyle.bold }))} title="加粗" className={`p-1 rounded ${activeStyle.bold ? 'bg-slate-900 text-white' : 'hover:bg-slate-100 text-slate-600'}`}><Bold className="w-3.5 h-3.5" /></button>
            <button onClick={() => updateSelectionStyle((cur) => ({ ...cur, align: 'left' }))} title="左对齐" className={`p-1 rounded ${(activeStyle.align || 'left') === 'left' ? 'bg-slate-100 text-slate-900' : 'hover:bg-slate-100 text-slate-600'}`}><AlignLeft className="w-3.5 h-3.5" /></button>
            <button onClick={() => updateSelectionStyle((cur) => ({ ...cur, align: 'center' }))} title="居中" className={`p-1 rounded ${activeStyle.align === 'center' ? 'bg-slate-100 text-slate-900' : 'hover:bg-slate-100 text-slate-600'}`}><AlignCenter className="w-3.5 h-3.5" /></button>
            <button onClick={() => updateSelectionStyle((cur) => ({ ...cur, align: 'right' }))} title="右对齐" className={`p-1 rounded ${activeStyle.align === 'right' ? 'bg-slate-100 text-slate-900' : 'hover:bg-slate-100 text-slate-600'}`}><AlignRight className="w-3.5 h-3.5" /></button>
            <div className="h-4 w-px bg-slate-200 mx-0.5" />
            <button onClick={handleMerge} title="合并选中区域" className="px-2 py-1 rounded border border-slate-200 hover:bg-slate-50 flex items-center gap-1 text-[11px]"><Combine className="w-3 h-3" /> 合并</button>
            <button onClick={handleUnmerge} title="拆分合并单元格" className="px-2 py-1 rounded border border-slate-200 hover:bg-slate-50 flex items-center gap-1 text-[11px]"><Split className="w-3 h-3" /> 拆分</button>
            <button onClick={() => insertRowAt(grid.rows.length)} title="末尾加一行" className="px-2 py-1 rounded border border-slate-200 hover:bg-slate-50 flex items-center gap-1 text-[11px]"><Plus className="w-3 h-3" /> 行</button>
            <button onClick={() => insertColAt(grid.columns.length)} title="末尾加一列" className="px-2 py-1 rounded border border-slate-200 hover:bg-slate-50 flex items-center gap-1 text-[11px]"><Plus className="w-3 h-3" /> 列</button>
            <button
              type="button"
              onClick={() => setShowSampleValues((v) => !v)}
              title="在设计画布中预填第一行示例数据值"
              className={`px-2 py-1 rounded border flex items-center gap-1 text-[11px] transition-colors cursor-pointer ${
                showSampleValues
                  ? 'bg-indigo-50 border-indigo-300 text-indigo-700 font-semibold'
                  : 'border-slate-200 text-slate-600 hover:bg-slate-50'
              }`}
            >
              <Eye className="w-3 h-3" /> 示例值
            </button>
          </div>
        </div>

        <main className="flex-1 overflow-auto ig-canvas-bg p-3 sm:p-6">
          <div className="ig-paper-sheet inline-block bg-white rounded-xl shadow-md border border-slate-200/90 p-4 sm:p-5">
            <div className="mb-3 flex items-center justify-between text-xs text-slate-500">
              <div className="flex items-center gap-2">
                <span className="font-mono font-semibold text-indigo-700 bg-indigo-50 px-2 py-0.5 rounded">
                  {selA1}
                </span>
                {parentArrows.map((a, idx) => (
                  <span key={idx} className="inline-flex items-center gap-1 px-2 py-0.5 rounded-full text-[11px] font-medium" style={{ backgroundColor: a.color + '15', color: a.color }}>
                    ● {a.label}
                  </span>
                ))}
              </div>
              <div className="flex items-center gap-2">
                {!hasRightExpand && Math.abs(widthGapMm) > 0.5 && (
                  <button
                    type="button"
                    onClick={handleFitPageWidth}
                    title={`按当前列宽比例自动伸缩至可打印页宽 ${usableWidthMm}mm，消除右侧留白`}
                    className="px-2 py-0.5 rounded border border-amber-300 bg-amber-50 hover:bg-amber-100 text-amber-800 text-[11px] font-medium transition-colors cursor-pointer"
                  >
                    铺满页宽 ({usableWidthMm}mm)
                  </button>
                )}
                <span className="text-[11px] text-slate-400">
                  {PAPER_PRESETS[template.pageSetup.paper]?.label || `${template.pageSetup.widthMm}×${template.pageSetup.heightMm}mm`}
                  {template.pageSetup.orientation === 'landscape' ? ' · 横向' : ' · 纵向'}
                  {hasRightExpand
                    ? ` · 可印页宽 ${usableWidthMm}mm`
                    : ` · 列宽 ${totalColWidthMm}/${usableWidthMm}mm`}
                </span>
              </div>
            </div>

            <div
              className="relative select-none"
              style={{
                minWidth: (!hasRightExpand ? Math.max(colX[colX.length - 1], usableWidthMm * scale) : colX[colX.length - 1]) + 92,
              }}
            >
              <table className="border-collapse table-fixed" style={{ width: colX[colX.length - 1] + 92 }}>
                <thead>
                  <tr ref={theadRowRef}>
                    <th
                      onClick={() => setSel({ r1: 0, c1: 0, r2: grid.rows.length - 1, c2: grid.columns.length - 1 })}
                      title="点击全选表格 (Ctrl+A)"
                      className="w-[92px] bg-slate-100 hover:bg-indigo-50 border border-slate-200 text-[10px] text-slate-400 hover:text-indigo-600 font-normal cursor-pointer transition-colors"
                    >
                      行带 / 行
                    </th>
                    {grid.columns.map((col, ci) => (
                      <th
                        key={ci}
                        onClick={() => setSel({ r1: 0, c1: ci, r2: grid.rows.length - 1, c2: ci })}
                        title={`点击整列选中 ${colToLetters(ci)} 列`}
                        style={{ width: col.widthMm * scale }}
                        className={`border border-slate-200 text-[11px] font-medium py-1 group relative cursor-pointer transition-colors ${
                          ci >= minC && ci <= maxC ? 'bg-indigo-50/70 text-indigo-700' : 'bg-slate-100 text-slate-600 hover:bg-slate-200/60'
                        }`}
                      >
                        <div className="flex items-center justify-center gap-1">
                          <span>{colToLetters(ci)}</span>
                          <span className="text-[10px] text-slate-400 font-normal">{col.widthMm}mm</span>
                          {grid.columns.length > 1 && (
                            <button
                              onClick={(e) => {
                                e.stopPropagation();
                                handleDeleteCol(ci);
                              }}
                              title="删除该列"
                              className="opacity-0 group-hover:opacity-100 text-rose-500 hover:text-rose-700 ml-0.5"
                            >
                              <Trash2 className="w-3 h-3" />
                            </button>
                          )}
                        </div>
                      </th>
                    ))}
                  </tr>
                </thead>
                <tbody ref={tbodyRef}>
                  {grid.rows.map((row, ri) => {
                    const band = row.band || 'detail';
                    const bm = BAND_META[band];
                    return (
                      <tr key={ri} style={{ height: row.heightMm * scale }}>
                        <td
                          onClick={() => setSel({ r1: ri, c1: 0, r2: ri, c2: grid.columns.length - 1 })}
                          title={`点击整行选中第 ${ri + 1} 行`}
                          className={`border border-slate-200 px-1.5 text-[10px] align-middle group cursor-pointer transition-colors ${
                            ri >= minR && ri <= maxR ? 'bg-indigo-50/60' : 'bg-slate-50 hover:bg-slate-100/80'
                          }`}
                        >
                          <div className="flex items-center justify-between gap-1">
                            <button
                              onClick={(e) => {
                                e.stopPropagation();
                                cycleRowBand(ri);
                              }}
                              title="点击切换行带"
                              className={`px-1.5 py-0.5 rounded border text-[10px] font-medium cursor-pointer ${bm.cls}`}
                            >
                              {bm.label}
                            </button>
                            <span className={`font-mono ${ri >= minR && ri <= maxR ? 'text-indigo-700 font-semibold' : 'text-slate-400'}`}>{ri + 1}</span>
                            {grid.rows.length > 1 && (
                              <button
                                onClick={(e) => {
                                  e.stopPropagation();
                                  handleDeleteRow(ri);
                                }}
                                className="opacity-0 group-hover:opacity-100 text-rose-500"
                                title="删除该行"
                              >
                                <Trash2 className="w-3 h-3" />
                              </button>
                            )}
                          </div>
                        </td>
                        {grid.columns.map((_, ci) => {
                          const entry = cellLookup.get(`${ri}:${ci}`);
                          if (entry && !entry.isOrigin) return null;
                          const cell = entry?.cell;
                          const rs = cell?.rowSpan || 1;
                          const cs = cell?.colSpan || 1;
                          let cellWidthMm = 0;
                          for (let cc = ci; cc < ci + cs && cc < grid.columns.length; cc++) {
                            cellWidthMm += grid.columns[cc].widthMm;
                          }
                          let cellHeightMm = 0;
                          for (let rr = ri; rr < ri + rs && rr < grid.rows.length; rr++) {
                            cellHeightMm += grid.rows[rr].heightMm;
                          }
                          const isSelected = ri >= minR && ri <= maxR && ci >= minC && ci <= maxC;
                          const isEditing = editingCell?.r === ri && editingCell?.c === ci;
                          const st = resolveCellStyle(template.styles, cell?.styleRef, cell?.style);
                          const bSides = resolveBorderSides(st);
                          const isVisualCell =
                            !!cell &&
                            (cell.kind === 'diagonal' ||
                              cell.kind === 'chart' ||
                              cell.kind === 'barcode' ||
                              cell.kind === 'qrcode' ||
                              cell.kind === 'image');

                          let display = '';
                          let showingSample = false;
                          if (cell && !isVisualCell) {
                            if (cell.kind === 'field' && cell.binding) {
                              if (showSampleValues) {
                                const ds = (template.datasets || []).find((d) => d.name === cell.binding?.dataset);
                                const first = ds?.sampleData?.[0];
                                if (first && cell.binding.field in first) {
                                  display = String(first[cell.binding.field] ?? '');
                                  showingSample = true;
                                }
                              }
                              if (!showingSample) display = `${cell.binding.dataset}.${cell.binding.field}`;
                            } else if (cell.kind === 'formula') {
                              display = cell.formula || '=';
                            } else {
                              const rawTxt = cell.value || '';
                              if (showSampleValues && rawTxt.includes('${')) {
                                display = rawTxt.replace(/\$\{([a-zA-Z0-9_]+)\.([a-zA-Z0-9_]+)\}/g, (_m, dsName, fld) => {
                                  const ds = (template.datasets || []).find((d) => d.name === dsName);
                                  const v = ds?.sampleData?.[0]?.[fld];
                                  return v !== undefined ? String(v) : `\${${dsName}.${fld}}`;
                                });
                                showingSample = true;
                              } else {
                                display = rawTxt;
                              }
                            }
                          }

                          return (
                            <td
                              key={ci}
                              rowSpan={rs}
                              colSpan={cs}
                              onMouseDown={(e) => {
                                if (e.button !== 0 || isEditing) return;
                                e.preventDefault();
                                const activeEl = document.activeElement as HTMLElement | null;
                                if (activeEl && (activeEl.tagName === 'INPUT' || activeEl.tagName === 'TEXTAREA' || activeEl.tagName === 'SELECT')) {
                                  activeEl.blur();
                                }
                                setCtxMenu(null);
                                const pt = pointToGridCoord(e.clientX, e.clientY, ri, ci);
                                if (e.shiftKey) {
                                  setSel((s) => ({ ...s, r2: pt.row, c2: pt.col }));
                                } else {
                                  setSel({ r1: pt.row, c1: pt.col, r2: pt.row, c2: pt.col });
                                  setDraggingSel(true);
                                  setRightTab('cell');
                                }
                              }}
                              onDoubleClick={() => beginInlineEdit(ri, ci)}
                              onContextMenu={(e) => {
                                e.preventDefault();
                                // Keep a multi-cell selection the click falls in, so "合并选中区域" can act on it.
                                if (!isSelected) setSel({ r1: ri, c1: ci, r2: ri, c2: ci });
                                setCtxMenu({ x: e.clientX, y: e.clientY, r: ri, c: ci });
                              }}
                              onDragOver={(e) => e.preventDefault()}
                              onDrop={(e) => {
                                e.preventDefault();
                                const raw = e.dataTransfer.getData('application/inkgrid-field');
                                if (!raw) return;
                                const { dataset, field } = JSON.parse(raw);
                                upsertCell(ri, ci, {
                                  kind: 'field',
                                  binding: { dataset, field, mode: 'list' },
                                  expand: band === 'detail' ? 'down' : 'none',
                                });
                                setSel({ r1: ri, c1: ci, r2: ri, c2: ci });
                              }}
                              style={{
                                backgroundColor: st.bgColor || '#ffffff',
                                color: st.color || '#0f172a',
                                fontWeight: st.bold ? 700 : 400,
                                fontSize: Math.max(5, ptToPx(st.fontSize || 9.5, scale)),
                                textAlign: st.align || 'left',
                                borderTop: cssCellBorder(bSides.top, scale),
                                borderRight: cssCellBorder(bSides.right, scale),
                                borderBottom: cssCellBorder(bSides.bottom, scale),
                                borderLeft: cssCellBorder(bSides.left, scale),
                              }}
                              className={`${isVisualCell && !isEditing ? 'p-0' : 'px-1.5 py-0.5'} relative cursor-cell overflow-hidden text-ellipsis whitespace-nowrap transition-shadow ${
                                isSelected ? 'ring-2 ring-inset ring-indigo-600 z-10 bg-indigo-50/20' : 'hover:bg-indigo-50/30'
                              }`}
                            >
                              {isSelected && !isSingleLogicalCell && !isEditing && (
                                <span className="pointer-events-none absolute inset-0 bg-indigo-600/[0.06]" />
                              )}
                              {isEditing ? (
                                <input
                                  autoFocus
                                  value={inlineVal}
                                  onChange={(e) => setInlineVal(e.target.value)}
                                  onBlur={() => commitInlineEdit(ri, ci, inlineVal)}
                                  onKeyDown={(e) => {
                                    if (e.key === 'Enter') commitInlineEdit(ri, ci, inlineVal);
                                    if (e.key === 'Escape') setEditingCell(null);
                                  }}
                                  className="w-full h-full bg-white text-slate-900 font-mono text-xs outline-none px-1.5"
                                />
                              ) : isVisualCell && cell ? (
                                <GridCellVisual
                                  cell={cell}
                                  style={st}
                                  widthMm={cellWidthMm}
                                  heightMm={cellHeightMm}
                                  lineColor={bSides.bottom?.color || bSides.top?.color || '#1e293b'}
                                  datasets={template.datasets}
                                />
                              ) : (
                                <span
                                  className={
                                    cell?.kind === 'field' && !showingSample
                                      ? 'text-emerald-700 font-mono'
                                      : cell?.kind === 'formula'
                                        ? 'text-indigo-700 font-mono'
                                        : ''
                                  }
                                >
                                  {display}
                                </span>
                              )}
                              {cell?.expand === 'down' && (
                                <span title="纵向扩展" className="absolute top-0.5 left-0.5 text-emerald-600 bg-emerald-50 rounded-xs">
                                  <ArrowDown className="w-2.5 h-2.5" />
                                </span>
                              )}
                              {cell?.expand === 'right' && (
                                <span title="横向扩展" className="absolute top-0.5 right-0.5 text-purple-600 bg-purple-50 rounded-xs">
                                  <ArrowRight className="w-2.5 h-2.5" />
                                </span>
                              )}
                            </td>
                          );
                        })}
                      </tr>
                    );
                  })}
                </tbody>
              </table>

              {/* Printable Page Width Visual Boundary: surfaces right-side blank space or horizontal page break directly in Design mode */}
              {!hasRightExpand && widthGapMm > 0.5 && (
                <div
                  style={{
                    left: colX[colX.length - 1] + 92,
                    top: 0,
                    bottom: 0,
                    width: widthGapMm * scale,
                  }}
                  className="absolute border border-l-0 border-dashed border-amber-300/90 bg-amber-50/35 flex flex-col items-center justify-center gap-1.5 px-2 text-center"
                >
                  <span className="text-[11px] font-medium text-amber-800/90">
                    页内右侧留白 {widthGapMm}mm
                  </span>
                  <button
                    type="button"
                    onClick={handleFitPageWidth}
                    className="px-2.5 py-1 rounded-md bg-white hover:bg-amber-50 border border-amber-300 text-amber-800 text-[11px] font-medium shadow-2xs cursor-pointer"
                  >
                    一键铺满页宽
                  </button>
                </div>
              )}
              {!hasRightExpand && widthGapMm < -0.5 && (
                <div
                  style={{ left: usableWidthMm * scale + 92 }}
                  title={`超出单页可打印宽度 ${usableWidthMm}mm，超出列将横向分页`}
                  className="pointer-events-none absolute top-0 bottom-0 border-l-2 border-dashed border-indigo-400/80 z-20"
                >
                  <span className="absolute top-1 left-1 px-1.5 py-0.5 rounded bg-indigo-50 text-indigo-600 text-[10px] font-medium whitespace-nowrap border border-indigo-200">
                    分页线 {usableWidthMm}mm
                  </span>
                </div>
              )}

              {/* Visual Parent-Child Dependency Arrows */}
              {parentArrows.length > 0 && (
                <svg
                  className="pointer-events-none absolute top-[26px] left-[92px] overflow-visible z-20"
                  width={colX[colX.length - 1]}
                  height={rowY[rowY.length - 1]}
                >
                  <defs>
                    <marker id="arrow-blue" markerWidth="6" markerHeight="6" refX="5" refY="3" orient="auto">
                      <path d="M0,0 L6,3 L0,6 Z" fill="#2563eb" />
                    </marker>
                    <marker id="arrow-purple" markerWidth="6" markerHeight="6" refX="5" refY="3" orient="auto">
                      <path d="M0,0 L6,3 L0,6 Z" fill="#9333ea" />
                    </marker>
                  </defs>
                  {parentArrows.map((a, i) => {
                    const x1 = (colX[a.from.c] + colX[a.from.c + 1]) / 2;
                    const y1 = (rowY[a.from.r] + rowY[a.from.r + 1]) / 2;
                    const x2 = (colX[a.to.c] + colX[a.to.c + 1]) / 2;
                    const y2 = (rowY[a.to.r] + rowY[a.to.r + 1]) / 2;
                    const mx = (x1 + x2) / 2;
                    const my = Math.min(y1, y2) - 18;
                    return (
                      <path
                        key={i}
                        d={`M ${x1} ${y1} Q ${mx} ${my} ${x2} ${y2}`}
                        fill="none"
                        stroke={a.color}
                        strokeWidth="1.8"
                        strokeDasharray="4 3"
                        markerEnd={a.color === '#2563eb' ? 'url(#arrow-blue)' : 'url(#arrow-purple)'}
                      />
                    );
                  })}
                </svg>
              )}
            </div>
          </div>
        </main>
      </div>

      {/* Right Property Inspector */}
      <aside
        className={
          isDesktop
            ? 'w-64 xl:w-72 shrink-0 border-l border-line bg-surface flex flex-col'
            : mobilePane === 'right'
              ? 'fixed inset-y-12 right-0 z-40 w-[min(300px,85vw)] border-l border-line bg-surface flex flex-col shadow-2xl'
              : 'hidden'
        }
      >
        <div className="flex border-b border-slate-200 text-xs font-medium">
          <button onClick={() => setRightTab('cell')} className={`flex-1 py-2.5 ${rightTab === 'cell' ? 'text-indigo-600 border-b-2 border-indigo-600' : 'text-slate-500'}`}>
            单元格 ({coordToA1(activeRow, activeCol)})
          </button>
          <button onClick={() => setRightTab('page')} className={`flex-1 py-2.5 ${rightTab === 'page' ? 'text-indigo-600 border-b-2 border-indigo-600' : 'text-slate-500'}`}>
            页面与水印
          </button>
        </div>

        <div className="flex-1 overflow-y-auto p-3.5 space-y-4 text-xs">
          {rightTab === 'cell' ? (
            <>
              <div>
                <label className="block text-fg-muted mb-1 font-medium">单元格类型</label>
                <Select
                  size="sm"
                  value={activeCell?.kind || 'text'}
                  onValueChange={(val) => {
                    if (!val) return;
                    const kind = val as GridCellDef['kind'];
                    const patch: Partial<GridCellDef> = { kind };
                    if (kind === 'diagonal' && !activeCell?.diagonal) patch.diagonal = { titles: ['行维度', '列维度'] };
                    if (kind === 'formula' && !activeCell?.formula) patch.formula = '=SUM(C3)';
                    if (kind === 'barcode' && !activeCell?.barcode) patch.barcode = { format: 'code128', value: 'IG2026001', showText: true };
                    if (kind === 'qrcode' && !activeCell?.qrcode) patch.qrcode = { value: 'https://inkgrid.dev' };
                    if (kind === 'chart' && !activeCell?.chart) {
                      const ds = datasetFields[0];
                      patch.chart = {
                        type: 'bar',
                        dataset: ds?.name || '',
                        labelField: ds?.fields[0] || '',
                        valueField: ds?.fields[1] || ds?.fields[0] || '',
                      };
                    }
                    upsertCell(activeRow, activeCol, patch);
                  }}
                  options={[
                    { value: 'text', label: '普通文本' },
                    { value: 'field', label: '数据字段' },
                    { value: 'formula', label: '计算公式' },
                    { value: 'diagonal', label: '斜线表头' },
                    { value: 'barcode', label: '条形码' },
                    { value: 'qrcode', label: '二维码' },
                    { value: 'chart', label: '统计图表' },
                  ]}
                />
              </div>

              {(!activeCell || activeCell.kind === 'text') && (
                <div>
                  <label className="block text-slate-500 mb-1 font-medium">文本内容（可用 {'${数据集.字段}'} 引用数据）</label>
                  <textarea rows={3} value={activeCell?.value || ''} onChange={(e) => upsertCell(activeRow, activeCol, { kind: 'text', value: e.target.value })} className="w-full rounded-md border border-slate-200 p-2 font-mono text-[11px]" />
                </div>
              )}

              {activeCell?.kind === 'formula' && (
                <div className="space-y-2">
                  <label className="block text-slate-500 font-medium">计算公式</label>
                  <textarea rows={3} value={activeCell.formula || ''} onChange={(e) => upsertCell(activeRow, activeCol, { formula: e.target.value })} className="w-full rounded-md border border-slate-200 p-2 font-mono text-[11px] text-indigo-700" />
                  <div className="flex flex-wrap gap-1">
                    {['=SUM(F4)', '=RMB(SUM(F4))', '=PAGE_SUM(F4)', '=ROW_NUM()', '=RATIO(D4, D4)'].map((fn) => (
                      <button key={fn} onClick={() => upsertCell(activeRow, activeCol, { formula: fn })} className="px-1.5 py-0.5 text-[10px] rounded bg-indigo-50 text-indigo-700 hover:bg-indigo-100 font-mono">
                        {fn}
                      </button>
                    ))}
                  </div>
                </div>
              )}

              {activeCell?.kind === 'field' && (
                <div className="space-y-2.5 p-2.5 rounded-lg bg-slate-50 border border-slate-200/80">
                  <div className="grid grid-cols-2 gap-2">
                    <div>
                      <label className="block text-[11px] text-slate-500 mb-1">数据集</label>
                      <input value={activeCell.binding?.dataset || ''} onChange={(e) => upsertCell(activeRow, activeCol, { binding: { ...(activeCell.binding || { dataset: '', field: '' }), dataset: e.target.value } })} className="w-full rounded border border-slate-200 px-2 py-1 bg-white" />
                    </div>
                    <div>
                      <label className="block text-[11px] text-slate-500 mb-1">字段名</label>
                      <input value={activeCell.binding?.field || ''} onChange={(e) => upsertCell(activeRow, activeCol, { binding: { ...(activeCell.binding || { dataset: '', field: '' }), field: e.target.value } })} className="w-full rounded border border-slate-200 px-2 py-1 bg-white" />
                    </div>
                  </div>
                  <div className="grid grid-cols-2 gap-2">
                    <div>
                      <label className="block text-[11px] text-fg-muted mb-1">取数模式</label>
                      <Select
                        size="sm"
                        value={activeCell.binding?.mode || 'list'}
                        onValueChange={(v) => v && upsertCell(activeRow, activeCol, { binding: { ...(activeCell.binding!), mode: v as 'list' | 'group' | 'summary' } })}
                        options={[
                          { value: 'list', label: '列表展开' },
                          { value: 'group', label: '分组去重' },
                          { value: 'summary', label: '交叉汇总' },
                        ]}
                      />
                    </div>
                    <div>
                      <label className="block text-[11px] text-fg-muted mb-1">汇总方式</label>
                      <Select
                        size="sm"
                        value={activeCell.binding?.summaryOp || 'sum'}
                        onValueChange={(v) => v && upsertCell(activeRow, activeCol, { binding: { ...(activeCell.binding!), summaryOp: v as 'sum' } })}
                        options={[
                          { value: 'sum', label: '求和 (SUM)' },
                          { value: 'avg', label: '均值 (AVG)' },
                          { value: 'count', label: '计数 (COUNT)' },
                          { value: 'min', label: '最小 (MIN)' },
                          { value: 'max', label: '最大 (MAX)' },
                        ]}
                      />
                    </div>
                  </div>
                  <FilterSortEditor
                    filter={activeCell.binding?.filter}
                    sort={activeCell.binding?.sort}
                    fields={datasetFields.find((d) => d.name === activeCell.binding?.dataset)?.fields || []}
                    onChange={(fs) => upsertCell(activeRow, activeCol, { binding: { ...(activeCell.binding || { dataset: '', field: '' }), ...fs } })}
                  />
                </div>
              )}

              {activeCell?.kind === 'diagonal' && (
                <div>
                  <label className="block text-slate-500 mb-1 font-medium">斜线标题（逗号分隔，2 或 3 项）</label>
                  <input
                    value={(activeCell.diagonal?.titles || []).join(',')}
                    onChange={(e) => upsertCell(activeRow, activeCol, { diagonal: { titles: e.target.value.split(/[,，]/).map((s) => s.trim()).filter(Boolean) } })}
                    className="w-full rounded-md border border-slate-200 px-2 py-1.5"
                  />
                </div>
              )}

              {activeCell?.kind === 'chart' && (
                <div className="space-y-2.5 p-2.5 rounded-lg bg-slate-50 border border-slate-200/80">
                  {(() => {
                    const ch = activeCell.chart || { type: 'bar', dataset: '', labelField: '', valueField: '' };
                    const setChart = (patch: Partial<NonNullable<GridCellDef['chart']>>) =>
                      upsertCell(activeRow, activeCol, { chart: { ...ch, ...patch } });
                    const fields = datasetFields.find((d) => d.name === ch.dataset)?.fields || [];
                    const listId = `chart-fields-${activeRow}-${activeCol}`;
                    return (
                      <>
                        <datalist id={listId}>
                          {fields.map((f) => <option key={f} value={f} />)}
                        </datalist>
                        <div className="grid grid-cols-2 gap-2">
                          <div>
                            <label className="block text-[11px] text-fg-muted mb-1">图表类型</label>
                            <Select
                              size="sm"
                              value={ch.type || 'bar'}
                              onValueChange={(v) => v && setChart({ type: v })}
                              options={[
                                { value: 'bar', label: '柱状图' },
                                { value: 'line', label: '折线图' },
                              ]}
                            />
                          </div>
                          <div>
                            <label className="block text-[11px] text-fg-muted mb-1">数据集</label>
                            <Select
                              size="sm"
                              value={ch.dataset || '__empty__'}
                              onValueChange={(v) => setChart({ dataset: !v || v === '__empty__' ? '' : v })}
                              options={[
                                ...(!datasetFields.some((d) => d.name === ch.dataset)
                                  ? [{ value: ch.dataset || '__empty__', label: ch.dataset || '（未选择）' }]
                                  : []),
                                ...datasetFields.map((d) => ({ value: d.name, label: d.name })),
                              ]}
                            />
                          </div>
                          <div>
                            <label className="block text-[11px] text-slate-500 mb-1">分类字段 (X)</label>
                            <input list={listId} value={ch.labelField} onChange={(e) => setChart({ labelField: e.target.value })} className="w-full rounded border border-slate-200 px-2 py-1 bg-white font-mono" />
                          </div>
                          <div>
                            <label className="block text-[11px] text-slate-500 mb-1">数值字段 (Y)</label>
                            <input list={listId} value={ch.valueField} onChange={(e) => setChart({ valueField: e.target.value })} className="w-full rounded border border-slate-200 px-2 py-1 bg-white font-mono" />
                          </div>
                          <div>
                            <label className="block text-[11px] text-slate-500 mb-1">标题</label>
                            <input value={ch.title || ''} onChange={(e) => setChart({ title: e.target.value || undefined })} className="w-full rounded border border-slate-200 px-2 py-1 bg-white" />
                          </div>
                          <div>
                            <label className="block text-[11px] text-slate-500 mb-1">颜色</label>
                            <input type="color" value={ch.color || '#4f46e5'} onChange={(e) => setChart({ color: e.target.value })} className="w-full h-7 rounded border border-slate-200 cursor-pointer" />
                          </div>
                        </div>
                        <FilterSortEditor filter={ch.filter} sort={ch.sort} fields={fields} onChange={setChart} />
                        <p className="text-[10px] text-slate-400 leading-relaxed">父格展开同一数据集时，图表只统计所在分组的行。</p>
                      </>
                    );
                  })()}
                </div>
              )}

              <div className="space-y-2.5 pt-2 border-t border-slate-100">
                <div className="font-semibold text-slate-700">父子格与动态扩展</div>
                <div className="grid grid-cols-3 gap-1.5">
                  {(['none', 'down', 'right'] as const).map((dir) => (
                    <button key={dir} onClick={() => upsertCell(activeRow, activeCol, { expand: dir })} className={`py-1 rounded border text-[11px] ${(activeCell?.expand || 'none') === dir ? 'bg-indigo-600 text-white border-indigo-600' : 'border-slate-200 text-slate-600 hover:bg-slate-50'}`}>
                      {dir === 'none' ? '不扩展' : dir === 'down' ? '↓ 纵向' : '→ 横向'}
                    </button>
                  ))}
                </div>
                <div className="grid grid-cols-2 gap-2">
                  <div>
                    <label className="block text-[11px] text-blue-600 mb-1">左父格</label>
                    <input value={activeCell?.leftParent || 'auto'} onChange={(e) => upsertCell(activeRow, activeCol, { leftParent: e.target.value })} className="w-full rounded border border-slate-200 px-2 py-1 font-mono" />
                  </div>
                  <div>
                    <label className="block text-[11px] text-purple-600 mb-1">上父格</label>
                    <input value={activeCell?.topParent || 'auto'} onChange={(e) => upsertCell(activeRow, activeCol, { topParent: e.target.value })} className="w-full rounded border border-slate-200 px-2 py-1 font-mono" />
                  </div>
                </div>
              </div>

              <div className="space-y-2.5 pt-2 border-t border-slate-100">
                <div className="flex items-center justify-between">
                  <span className="font-semibold text-slate-700">样式与数字格式</span>
                  {!isSingleLogicalCell && (
                    <span className="text-[10px] font-mono text-indigo-600 bg-indigo-50 px-1.5 py-0.5 rounded">
                      选区 {selA1}
                    </span>
                  )}
                </div>
                <div className="grid grid-cols-3 gap-2">
                  <div>
                    <label className="block text-[11px] text-slate-500 mb-1">字号(pt)</label>
                    <input type="number" step="0.5" value={activeStyle.fontSize || 9.5} onChange={(e) => updateSelectionStyle((cur) => ({ ...cur, fontSize: Number(e.target.value) }))} className="w-full rounded border border-slate-200 px-1.5 py-1 text-center font-mono" />
                  </div>
                  <div>
                    <label className="block text-[11px] text-fg-muted mb-1">对齐</label>
                    <Select
                      size="sm"
                      value={activeStyle.align || 'left'}
                      onValueChange={(v) => v && updateSelectionStyle((cur) => ({ ...cur, align: v as 'left' | 'center' | 'right' }))}
                      options={[
                        { value: 'left', label: '居左' },
                        { value: 'center', label: '居中' },
                        { value: 'right', label: '居右' },
                      ]}
                    />
                  </div>
                  <div className="flex items-end">
                    <button onClick={() => updateSelectionStyle((cur) => ({ ...cur, bold: !activeStyle.bold }))} className={`w-full py-1 rounded border font-bold ${activeStyle.bold ? 'bg-slate-900 text-white border-slate-900' : 'border-slate-200'}`}>
                      B
                    </button>
                  </div>
                </div>
                <div className="grid grid-cols-2 gap-2">
                  <div>
                    <label className="block text-[11px] text-slate-500 mb-1">文字色</label>
                    <input type="color" value={activeStyle.color || '#0f172a'} onChange={(e) => updateSelectionStyle((cur) => ({ ...cur, color: e.target.value }))} className="w-full h-7 rounded border border-slate-200 cursor-pointer" />
                  </div>
                  <div>
                    <label className="block text-[11px] text-slate-500 mb-1">背景色</label>
                    <input type="color" value={activeStyle.bgColor || '#ffffff'} onChange={(e) => updateSelectionStyle((cur) => ({ ...cur, bgColor: e.target.value }))} className="w-full h-7 rounded border border-slate-200 cursor-pointer" />
                  </div>
                </div>
                <div>
                  <label className="block text-[11px] text-fg-muted mb-1">数字/会计格式</label>
                  <Select
                    size="sm"
                    value={activeStyle.format || '__raw__'}
                    onValueChange={(v) => updateSelectionStyle((cur) => ({ ...cur, format: !v || v === '__raw__' ? '' : v }))}
                    options={[
                      { value: '__raw__', label: '默认原样' },
                      { value: '#,##0.00', label: '千分位 (#,##0.00)' },
                      { value: '¥#,##0.00', label: '人民币 (¥#,##0.00)' },
                      { value: '0.0%', label: '百分比 (0.0%)' },
                      { value: 'YYYY-MM-DD', label: '日期 (YYYY-MM-DD)' },
                    ]}
                  />
                </div>
              </div>

              <div className="space-y-2.5 pt-2 border-t border-slate-100">
                <div className="flex items-center justify-between">
                  <span className="font-semibold text-slate-700">表格边线与粗细</span>
                  <span className="text-[10px] font-mono text-slate-400">
                    {firstActiveSide ? `${firstActiveSide.width}mm` : '无边线'}
                  </span>
                </div>

                <div>
                  <label className="block text-[11px] text-slate-500 mb-1">快捷边框（作用于当前选区）</label>
                  <div className="grid grid-cols-5 gap-1">
                    {([
                      ['all', '全框'],
                      ['outer', '外框'],
                      ['topBottom', '上下'],
                      ['bottom', '底线'],
                      ['none', '清除'],
                    ] as const).map(([mode, label]) => (
                      <button
                        key={mode}
                        type="button"
                        onClick={() => applyBorderPreset(mode)}
                        className={`py-1 rounded border text-[11px] font-medium transition-colors ${
                          mode === 'none'
                            ? 'border-rose-200 text-rose-600 hover:bg-rose-50'
                            : 'border-slate-200 text-slate-700 hover:border-indigo-400 hover:bg-indigo-50/50 hover:text-indigo-700'
                        }`}
                      >
                        {label}
                      </button>
                    ))}
                  </div>
                </div>

                <div>
                  <label className="block text-[11px] text-slate-500 mb-1">四边独立开关</label>
                  <div className="grid grid-cols-4 gap-1">
                    {([
                      ['top', '上边'],
                      ['bottom', '下边'],
                      ['left', '左边'],
                      ['right', '右边'],
                    ] as const).map(([sideKey, label]) => {
                      const on = !!activeBorders[sideKey];
                      return (
                        <button
                          key={sideKey}
                          type="button"
                          onClick={() => toggleBorderSide(sideKey)}
                          className={`py-1 rounded border text-[11px] transition-colors ${
                            on
                              ? 'bg-indigo-600 text-white border-indigo-600 font-medium'
                              : 'border-slate-200 text-slate-600 hover:bg-slate-50'
                          }`}
                        >
                          {label}
                        </button>
                      );
                    })}
                  </div>
                </div>

                <div>
                  <div className="flex items-center justify-between mb-1">
                    <label className="text-[11px] text-slate-500">边线粗细 (mm)</label>
                    <div className="flex items-center gap-1">
                      {BORDER_WIDTH_PRESETS.map((p) => (
                        <button
                          key={p.value}
                          type="button"
                          onClick={() => updateBorderAppearance({ width: p.value }, true)}
                          className={`px-1.5 py-0.5 rounded text-[10px] border ${
                            Math.abs(borderDraft.width - p.value) < 0.01
                              ? 'bg-slate-900 text-white border-slate-900'
                              : 'bg-white text-slate-600 border-slate-200 hover:border-indigo-300'
                          }`}
                        >
                          {p.label}
                        </button>
                      ))}
                    </div>
                  </div>
                  <div className="grid grid-cols-3 gap-1.5">
                    <input
                      type="number"
                      min={0.05}
                      max={3}
                      step={0.05}
                      value={borderDraft.width}
                      onChange={(e) => {
                        const v = Math.max(0.05, Math.min(3, Number(e.target.value) || 0.25));
                        updateBorderAppearance({ width: Number(v.toFixed(2)) }, true);
                      }}
                      title="边线粗细 (mm)"
                      className="w-full rounded border border-slate-200 px-1.5 py-1 text-center font-mono"
                    />
                    <Select
                      size="sm"
                      value={borderDraft.style}
                      onValueChange={(v) => v && updateBorderAppearance({ style: v as 'solid' | 'dashed' | 'double' }, true)}
                      options={[
                        { value: 'solid', label: '实线' },
                        { value: 'dashed', label: '虚线' },
                        { value: 'double', label: '双线' },
                      ]}
                    />
                    <input
                      type="color"
                      value={borderDraft.color}
                      onChange={(e) => updateBorderAppearance({ color: e.target.value }, true)}
                      title="边线颜色"
                      className="w-full h-7 rounded border border-slate-200 cursor-pointer"
                    />
                  </div>
                </div>
              </div>

              <div className="space-y-2 pt-2 border-t border-slate-100">
                <div className="font-semibold text-slate-700">行列物理尺寸 (mm)</div>
                <div className="grid grid-cols-2 gap-2">
                  <div>
                    <label className="block text-[11px] text-slate-500 mb-1">第 {activeRow + 1} 行高</label>
                    <input type="number" step="0.5" value={grid.rows[activeRow]?.heightMm || 8} onChange={(e) => mutateGrid((d) => { d.grid!.rows[activeRow].heightMm = Math.max(4, Number(e.target.value)); })} className="w-full rounded border border-slate-200 px-1.5 py-1 text-center font-mono" />
                  </div>
                  <div>
                    <label className="block text-[11px] text-slate-500 mb-1">{colToLetters(activeCol)} 列宽</label>
                    <input type="number" step="1" value={grid.columns[activeCol]?.widthMm || 25} onChange={(e) => mutateGrid((d) => { d.grid!.columns[activeCol].widthMm = Math.max(6, Number(e.target.value)); })} className="w-full rounded border border-slate-200 px-1.5 py-1 text-center font-mono" />
                  </div>
                </div>
              </div>
            </>
          ) : (
            <div className="space-y-4">
              <div>
                <label className="block text-fg-muted mb-1 font-medium">纸张预设</label>
                <Select
                  size="sm"
                  value={template.pageSetup.paper}
                  onValueChange={(val) => {
                    if (!val) return;
                    const p = val as PaperPreset;
                    const wasFitted = !hasRightExpand && Math.abs(totalColWidthMm - usableWidthMm) <= 1;
                    mutateGrid((d) => {
                      d.pageSetup = withPaperPreset(d.pageSetup, p);
                      if (wasFitted) {
                        d.grid!.columns = fitColumnsToWidth(d.grid!.columns, usablePageWidthMm(d.pageSetup));
                      }
                    });
                  }}
                  options={Object.entries(PAPER_PRESETS).map(([k, v]) => ({ value: k, label: v.label }))}
                />
              </div>
              <div className="grid grid-cols-2 gap-2">
                <div>
                  <label className="block text-[11px] text-fg-muted mb-1">纸张方向</label>
                  <Select
                    size="sm"
                    value={template.pageSetup.orientation || 'portrait'}
                    onValueChange={(val) => {
                      if (!val) return;
                      const wasFitted = !hasRightExpand && Math.abs(totalColWidthMm - usableWidthMm) <= 1;
                      mutateGrid((d) => {
                        d.pageSetup = withOrientation(d.pageSetup, val as 'portrait' | 'landscape');
                        if (wasFitted) {
                          d.grid!.columns = fitColumnsToWidth(d.grid!.columns, usablePageWidthMm(d.pageSetup));
                        }
                      });
                    }}
                    options={[
                      { value: 'portrait', label: '纵向' },
                      { value: 'landscape', label: '横向' },
                    ]}
                  />
                </div>
                <div>
                  <label className="block text-[11px] text-slate-500 mb-1">固定每页明细行数</label>
                  <input type="number" min={0} value={grid.pagination?.fixedDetailRowsPerPage || 0} onChange={(e) => mutateGrid((d) => { d.grid!.pagination = { ...(d.grid!.pagination || {}), fixedDetailRowsPerPage: Math.max(0, Number(e.target.value)) }; })} className="w-full rounded border border-slate-200 px-2 py-1" />
                </div>
              </div>
              <div className="space-y-1.5">
                <label className="block text-[11px] text-slate-500 font-medium">页边距 (mm)</label>
                <div className="grid grid-cols-4 gap-1.5">
                  {([
                    ['top', '上'],
                    ['bottom', '下'],
                    ['left', '左'],
                    ['right', '右'],
                  ] as const).map(([side, label]) => (
                    <div key={side}>
                      <span className="block text-[10px] text-slate-400 text-center mb-0.5">{label}</span>
                      <input
                        type="number"
                        min={0}
                        max={50}
                        step={1}
                        value={margins[side] ?? 10}
                        onChange={(e) => {
                          const v = Math.max(0, Math.min(50, Number(e.target.value) || 0));
                          mutateGrid((d) => {
                            const curM = d.pageSetup.margins || { top: 10, right: 10, bottom: 10, left: 10 };
                            d.pageSetup.margins = { ...curM, [side]: v };
                          });
                        }}
                        className="w-full rounded border border-slate-200 px-1 py-1 text-center font-mono text-[11px]"
                      />
                    </div>
                  ))}
                </div>
              </div>
              {!hasRightExpand && (
                <div className="p-2.5 rounded-lg bg-slate-50 border border-slate-200/80 space-y-2">
                  <div className="flex items-center justify-between text-[11px]">
                    <span className="text-slate-600">列宽合计 / 可打印页宽</span>
                    <span className="font-mono font-semibold text-slate-800">
                      {totalColWidthMm} / {usableWidthMm} mm
                    </span>
                  </div>
                  <button
                    type="button"
                    onClick={handleFitPageWidth}
                    className="w-full py-1.5 rounded-md border border-indigo-200 bg-white hover:bg-indigo-50 text-indigo-700 font-medium text-[11px] transition-colors cursor-pointer"
                  >
                    按比例铺满可打印页宽 ({usableWidthMm}mm)
                  </button>
                </div>
              )}
              <div className="flex items-center justify-between gap-2 p-2.5 rounded-lg bg-brand-soft border border-brand-border">
                <span className="text-fg font-medium">末页不足固定行数时自动补带边框空行</span>
                <Switch
                  size="sm"
                  checked={!!grid.pagination?.padBlankRows}
                  onChange={(v) => mutateGrid((d) => { d.grid!.pagination = { ...(d.grid!.pagination || {}), padBlankRows: v }; })}
                />
              </div>
              <WatermarkSettings
                watermark={template.pageSetup.watermark}
                onChange={(wm) =>
                  mutateGrid((d) => {
                    d.pageSetup.watermark = wm;
                  })
                }
              />
            </div>
          )}
        </div>
      </aside>

      {/* Grid Right-Click Context Menu */}
      {ctxMenu && (
        <div
          onClick={(e) => e.stopPropagation()}
          style={{ left: Math.min(ctxMenu.x, window.innerWidth - 200), top: Math.min(ctxMenu.y, window.innerHeight - 310) }}
          className="fixed z-50 w-48 bg-white rounded-xl shadow-2xl border border-slate-200 py-1.5 text-xs text-slate-700"
        >
          <div className="px-3 py-1 text-[10px] text-slate-400 font-mono">单元格 {coordToA1(ctxMenu.r, ctxMenu.c)}</div>
          <button onClick={() => { beginInlineEdit(ctxMenu.r, ctxMenu.c); setCtxMenu(null); }} className="w-full px-3 py-1.5 text-left hover:bg-indigo-50 hover:text-indigo-700 flex items-center gap-2">
            <Pencil className="w-3.5 h-3.5" /> 就地编辑内容
          </button>
          <button onClick={() => { handleMerge(); setCtxMenu(null); }} className="w-full px-3 py-1.5 text-left hover:bg-slate-50 flex items-center gap-2">
            <Combine className="w-3.5 h-3.5" /> 合并选中区域
          </button>
          <button onClick={() => { handleUnmerge(); setCtxMenu(null); }} className="w-full px-3 py-1.5 text-left hover:bg-slate-50 flex items-center gap-2">
            <Split className="w-3.5 h-3.5" /> 拆分合并单元格
          </button>
          <div className="my-1 border-t border-slate-100" />
          <button onClick={() => { insertRowAt(ctxMenu.r); setCtxMenu(null); }} className="w-full px-3 py-1.5 text-left hover:bg-slate-50 flex items-center gap-2">
            <Plus className="w-3.5 h-3.5 text-indigo-600" /> 在上方插入一行
          </button>
          <button onClick={() => { insertRowAt(ctxMenu.r + 1); setCtxMenu(null); }} className="w-full px-3 py-1.5 text-left hover:bg-slate-50 flex items-center gap-2">
            <Plus className="w-3.5 h-3.5 text-indigo-600" /> 在下方插入一行
          </button>
          <button onClick={() => { insertColAt(ctxMenu.c); setCtxMenu(null); }} className="w-full px-3 py-1.5 text-left hover:bg-slate-50 flex items-center gap-2">
            <Plus className="w-3.5 h-3.5 text-emerald-600" /> 在左侧插入一列
          </button>
          <button onClick={() => { insertColAt(ctxMenu.c + 1); setCtxMenu(null); }} className="w-full px-3 py-1.5 text-left hover:bg-slate-50 flex items-center gap-2">
            <Plus className="w-3.5 h-3.5 text-emerald-600" /> 在右侧插入一列
          </button>
          <div className="my-1 border-t border-slate-100" />
          <div className="px-3 py-1 flex items-center gap-1 flex-wrap">
            {BAND_ORDER.map((b) => (
              <button key={b} onClick={() => { setRowBand(ctxMenu.r, b); setCtxMenu(null); }} className={`px-1.5 py-0.5 rounded border text-[10px] ${BAND_META[b].cls}`}>
                {BAND_META[b].label}
              </button>
            ))}
          </div>
          <div className="my-1 border-t border-slate-100" />
          <button onClick={() => { clearRange(minR, minC, maxR, maxC); setCtxMenu(null); }} className="w-full px-3 py-1.5 text-left hover:bg-slate-50 flex items-center gap-2">
            <Eraser className="w-3.5 h-3.5" /> 清空单元格内容
          </button>
          {grid.rows.length > 1 && (
            <button onClick={() => { handleDeleteRow(ctxMenu.r); setCtxMenu(null); }} className="w-full px-3 py-1.5 text-left hover:bg-rose-50 text-rose-600 flex items-center gap-2">
              <Trash2 className="w-3.5 h-3.5" /> 删除第 {ctxMenu.r + 1} 行
            </button>
          )}
          {grid.columns.length > 1 && (
            <button onClick={() => { handleDeleteCol(ctxMenu.c); setCtxMenu(null); }} className="w-full px-3 py-1.5 text-left hover:bg-rose-50 text-rose-600 flex items-center gap-2">
              <Trash2 className="w-3.5 h-3.5" /> 删除 {colToLetters(ctxMenu.c)} 列
            </button>
          )}
        </div>
      )}
    </div>
  );
};

/** Text shown when editing a cell inline or in the formula bar. */
function cellEditText(cell: GridCellDef | undefined): string {
  if (!cell) return '';
  if (cell.kind === 'formula') return cell.formula || '=';
  if (cell.kind === 'field' && cell.binding) return `${cell.binding.dataset}.${cell.binding.field}`;
  return cell.value || '';
}

/** Cell content written from typed text: "=..." is a formula, anything else static text. */
function cellContentPatch(raw: string): Partial<GridCellDef> {
  const f = raw.trimStart();
  return f.startsWith('=')
    ? { kind: 'formula', formula: f, value: undefined, binding: undefined }
    : { kind: 'text', value: raw, formula: undefined, binding: undefined };
}

/**
 * Row filter + sort keys shared by field bindings and charts (engine FieldBinding / ChartSpec
 * `filter` and `sort`). The filter sees the row's fields, report parameters and `parent`.
 * Empty values are written as undefined so they drop out of the saved template.
 */
function FilterSortEditor({
  filter,
  sort,
  fields,
  onChange,
}: {
  filter?: string;
  sort?: SortSpec[];
  fields: string[];
  onChange: (patch: { filter?: string; sort?: SortSpec[] }) => void;
}) {
  const listId = useId();
  const keys = sort || [];
  const setKeys = (next: SortSpec[]) => onChange({ sort: next.length ? next : undefined });
  return (
    <div className="space-y-2">
      <datalist id={listId}>
        {fields.map((f) => <option key={f} value={f} />)}
      </datalist>
      <div>
        <label className="block text-[11px] text-slate-500 mb-1">过滤条件</label>
        <input
          value={filter || ''}
          onChange={(e) => onChange({ filter: e.target.value || undefined })}
          placeholder='如 qty > 0 && region == "华东"'
          className="w-full rounded border border-slate-200 px-2 py-1 bg-white font-mono"
        />
      </div>
      <div>
        <label className="block text-[11px] text-slate-500 mb-1">排序</label>
        <div className="space-y-1">
          {keys.map((k, i) => (
            <div key={i} className="flex items-center gap-1">
              <input
                list={listId}
                value={k.field}
                onChange={(e) => setKeys(keys.map((x, j) => (j === i ? { ...x, field: e.target.value } : x)))}
                placeholder="字段名"
                className="flex-1 min-w-0 rounded border border-slate-200 px-2 py-1 bg-white font-mono"
              />
              <div className="w-[74px] shrink-0">
                <Select
                  size="sm"
                  value={k.dir || 'asc'}
                  onValueChange={(v) => v && setKeys(keys.map((x, j) => (j === i ? { ...x, dir: v as 'asc' | 'desc' } : x)))}
                  options={[
                    { value: 'asc', label: '升序' },
                    { value: 'desc', label: '降序' },
                  ]}
                />
              </div>
              <button onClick={() => setKeys(keys.filter((_, j) => j !== i))} title="移除排序字段" className="p-1 text-slate-400 hover:text-rose-600">
                <Trash2 className="w-3 h-3" />
              </button>
            </div>
          ))}
          <button
            onClick={() => setKeys([...keys, { field: fields[0] || '', dir: 'asc' }])}
            className="px-2 py-0.5 rounded border border-dashed border-slate-300 text-[11px] text-slate-600 hover:border-indigo-400 hover:text-indigo-700"
          >
            + 排序字段
          </button>
        </div>
      </div>
    </div>
  );
}
