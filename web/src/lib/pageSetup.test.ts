import { describe, expect, it } from 'vitest';
import { CSS_PX_PER_MM, PT_TO_MM, ptToPx, resolveBorderSides, resolveCellStyle, type PageSetup, type Style } from '../types';
import { fitColumnsToWidth, templateShapeError, usablePageWidthMm, withOrientation, withPaperPreset } from './pageSetup';

const a4Landscape: PageSetup = {
  paper: 'A4',
  widthMm: 297,
  heightMm: 210,
  orientation: 'landscape',
  margins: { top: 10, right: 10, bottom: 10, left: 10 },
};

describe('withPaperPreset', () => {
  it('keeps a landscape page landscape when switching paper', () => {
    expect(withPaperPreset(a4Landscape, 'A5')).toMatchObject({ paper: 'A5', widthMm: 210, heightMm: 148 });
  });
  it('uses native preset dimensions for portrait pages', () => {
    expect(withPaperPreset({ ...a4Landscape, orientation: 'portrait' }, 'INVOICE_VAT')).toMatchObject({ widthMm: 240, heightMm: 140 });
  });
});

describe('withOrientation', () => {
  it('portrait after a landscape preset change ends up tall', () => {
    const ps = withOrientation(withPaperPreset(a4Landscape, 'A3'), 'portrait');
    expect(ps).toMatchObject({ orientation: 'portrait', widthMm: 297, heightMm: 420 });
  });
  it('is idempotent', () => {
    expect(withOrientation(a4Landscape, 'landscape')).toMatchObject({ widthMm: 297, heightMm: 210 });
  });
});

describe('templateShapeError', () => {
  it('rejects JSON that would crash the editor', () => {
    expect(templateShapeError(null)).not.toBeNull();
    expect(templateShapeError([])).not.toBeNull();
    expect(templateShapeError({ name: 'x' })).not.toBeNull();
    expect(templateShapeError({ mode: 'grid', pageSetup: { widthMm: 210, heightMm: 297 } })).not.toBeNull();
    expect(templateShapeError({ mode: 'form', pageSetup: { widthMm: 100, heightMm: 150 }, form: {} })).not.toBeNull();
  });
  it('accepts a minimal valid template', () => {
    expect(
      templateShapeError({
        mode: 'grid',
        pageSetup: { widthMm: 210, heightMm: 297 },
        grid: { columns: [{ widthMm: 20 }], rows: [{ heightMm: 8 }], cells: [] },
      }),
    ).toBeNull();
    expect(templateShapeError({ mode: 'form', pageSetup: { widthMm: 100, heightMm: 150 }, form: { elements: [] } })).toBeNull();
  });
});

describe('resolveCellStyle & resolveBorderSides', () => {
  const styles: Record<string, Style> = {
    td: { fontSize: 9, border: { all: { width: 0.2, color: '#475569', style: 'solid' } } },
    money: { extends: 'td', align: 'right' },
  };

  it('merges per-side inline border thickness overrides onto styleRef all-border without losing other sides', () => {
    const resolved = resolveCellStyle(styles, 'money', {
      border: { left: { width: 0.5, color: '#0F172A', style: 'double' } },
    });
    const sides = resolveBorderSides(resolved);
    expect(sides.left).toEqual({ width: 0.5, color: '#0F172A', style: 'double' });
    expect(sides.top).toEqual({ width: 0.2, color: '#475569', style: 'solid' });
    expect(sides.right).toEqual({ width: 0.2, color: '#475569', style: 'solid' });
    expect(sides.bottom).toEqual({ width: 0.2, color: '#475569', style: 'solid' });
  });

  it('suppresses inherited styleRef borders when inline border width is set to 0', () => {
    const resolved = resolveCellStyle(styles, 'td', {
      border: { all: { width: 0 } },
    });
    const sides = resolveBorderSides(resolved);
    expect(sides).toEqual({ top: undefined, right: undefined, bottom: undefined, left: undefined });
  });
});

describe('physical mm / pt / px parity between Designer and SVG Preview', () => {
  it('converts pt to exact CSS pixels matching W3C 96dpi physical mm SVG at 100% and zoomed scales', () => {
    expect(CSS_PX_PER_MM).toBeCloseTo(96 / 25.4, 8);
    expect(PT_TO_MM).toBeCloseTo(25.4 / 72, 8);
    // At 100% zoom: 9pt === 12px, 16pt === 21.3333px (1pt = 96/72 = 4/3 px)
    expect(ptToPx(9, CSS_PX_PER_MM)).toBeCloseTo(12, 6);
    expect(ptToPx(16, CSS_PX_PER_MM)).toBeCloseTo(64 / 3, 6);
    // At 50% and 150% zoom: scales linearly with zoom just like LayoutPreview CSS zoom
    expect(ptToPx(9, CSS_PX_PER_MM * 0.5)).toBeCloseTo(6, 6);
    expect(ptToPx(16, CSS_PX_PER_MM * 1.5)).toBeCloseTo(32, 6);
  });

  it('scales columns proportionally to exact printable page width with zero right-side blank remainder', () => {
    const ps: PageSetup = {
      paper: 'A4',
      widthMm: 297,
      heightMm: 210,
      orientation: 'landscape',
      margins: { top: 12, right: 12, bottom: 12, left: 12 },
    };
    const target = usablePageWidthMm(ps);
    expect(target).toBe(273);
    const cols = [{ widthMm: 52 }, { widthMm: 34 }, { widthMm: 34 }, { widthMm: 34 }, { widthMm: 34 }, { widthMm: 42 }];
    const fitted = fitColumnsToWidth(cols, target);
    expect(fitted.map((c) => c.widthMm)).toEqual([62, 40, 40, 40, 40, 51]);
    expect(fitted.reduce((s, c) => s + c.widthMm, 0)).toBe(273);
  });
});
