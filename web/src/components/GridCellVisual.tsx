import React from 'react';
import { PT_TO_MM, type DatasetDef, type GridCellDef, type Style } from '../types';

const CHART_PALETTE = ['#4F46E5', '#0EA5E9', '#10B981', '#F59E0B', '#8B5CF6', '#EC4899'];

interface VisualProps {
  cell: GridCellDef;
  style: Style;
  widthMm: number;
  heightMm: number;
  lineColor?: string;
  datasets?: DatasetDef[];
}

function extractChartData(
  chart: NonNullable<GridCellDef['chart']>,
  datasets?: DatasetDef[],
): { points: { label: string; value: number }[]; isPlaceholder: boolean } {
  const ds = (datasets || []).find((d) => d.name === chart.dataset);
  const rows = ds?.sampleData || [];
  const pts: { label: string; value: number }[] = [];
  for (const r of rows) {
    const rawVal = r[chart.valueField];
    const num = typeof rawVal === 'number' ? rawVal : Number(String(rawVal ?? '').replace(/,/g, ''));
    if (!Number.isFinite(num)) continue;
    const lbl = String(r[chart.labelField] ?? '');
    pts.push({ label: lbl || `#${pts.length + 1}`, value: num });
    if (pts.length >= 12) break;
  }
  if (pts.length > 0) {
    return { points: pts, isPlaceholder: false };
  }
  return {
    points: [
      { label: '示例 A', value: 82 },
      { label: '示例 B', value: 96 },
      { label: '示例 C', value: 74 },
      { label: '示例 D', value: 91 },
    ],
    isPlaceholder: true,
  };
}

function formatCompactVal(v: number): string {
  const av = Math.abs(v);
  if (av >= 100000000) return `${(v / 100000000).toFixed(1)}亿`;
  if (av >= 10000) return `${(v / 10000).toFixed(1)}万`;
  if (Math.abs(v - Math.round(v)) < 0.001) return String(Math.round(v));
  return v.toFixed(1);
}

export const GridCellVisual: React.FC<VisualProps> = ({
  cell,
  style,
  widthMm,
  heightMm,
  lineColor = '#1e293b',
  datasets,
}) => {
  const w = Math.max(8, widthMm);
  const h = Math.max(6, heightMm);

  if (cell.kind === 'diagonal') {
    const titles = cell.diagonal?.titles || [];
    const textColor = style.color || '#0f172a';
    const baseSize = style.fontSize && style.fontSize > 0 ? style.fontSize : 9.0;
    const fsPt = Math.min(baseSize, Math.max(7.5, baseSize - 0.5));
    const fsMm = fsPt * PT_TO_MM;
    const weight = style.bold === false ? 400 : 700;

    return (
      <svg
        viewBox={`0 0 ${w} ${h}`}
        className="w-full h-full block select-none pointer-events-none"
      >
        {titles.length <= 2 ? (
          <>
            <line x1={0} y1={0} x2={w} y2={h} stroke={lineColor} strokeWidth={0.24} />
            <text
              x={w * 0.29}
              y={h * 0.72}
              fill={textColor}
              fontSize={fsMm}
              fontWeight={weight}
              textAnchor="middle"
              dominantBaseline="central"
            >
              {titles[0] || ''}
            </text>
            <text
              x={w * 0.71}
              y={h * 0.28}
              fill={textColor}
              fontSize={fsMm}
              fontWeight={weight}
              textAnchor="middle"
              dominantBaseline="central"
            >
              {titles[1] || ''}
            </text>
          </>
        ) : (
          <>
            <line x1={0} y1={0} x2={w * 0.52} y2={h} stroke={lineColor} strokeWidth={0.24} />
            <line x1={0} y1={0} x2={w} y2={h * 0.52} stroke={lineColor} strokeWidth={0.24} />
            <text
              x={w * 0.19}
              y={h * 0.73}
              fill={textColor}
              fontSize={fsMm}
              fontWeight={weight}
              textAnchor="middle"
              dominantBaseline="central"
            >
              {titles[0] || ''}
            </text>
            <text
              x={w * 0.62}
              y={h * 0.65}
              fill={textColor}
              fontSize={fsMm}
              fontWeight={weight}
              textAnchor="middle"
              dominantBaseline="central"
            >
              {titles[1] || ''}
            </text>
            <text
              x={w * 0.82}
              y={h * 0.24}
              fill={textColor}
              fontSize={fsMm}
              fontWeight={weight}
              textAnchor="middle"
              dominantBaseline="central"
            >
              {titles[2] || ''}
            </text>
          </>
        )}
      </svg>
    );
  }

  if (cell.kind === 'chart') {
    const ch = cell.chart || { type: 'bar', dataset: '', labelField: '', valueField: '' };
    const { points, isPlaceholder } = extractChartData(ch, datasets);
    const accent = ch.color || '#4F46E5';
    const large = h >= 45.0;
    const titleMm = (large ? 9.5 : 8.5) * PT_TO_MM;
    const valMm = (large ? 8.0 : 6.8) * PT_TO_MM;
    const labelMm = (large ? 8.5 : 7.2) * PT_TO_MM;
    const padL = 6.0;
    const padR = 4.0;
    const padT = ch.title ? (large ? 8.5 : 7.0) : 4.5;
    const padB = large ? 9.0 : 8.0;
    const headroom = large ? 4.5 : 3.5;

    const plotX = padL;
    const plotY = padT;
    const plotW = Math.max(10, w - padL - padR);
    const plotH = Math.max(10, h - padT - padB);
    const maxVal = Math.max(1, ...points.map((p) => (p.value > 0 ? p.value : 0)));
    const slotW = plotW / Math.max(1, points.length);
    const palette = [accent, ...CHART_PALETTE.slice(1)];

    return (
      <div className="w-full h-full relative select-none pointer-events-none">
        <svg viewBox={`0 0 ${w} ${h}`} className="w-full h-full block">
          {ch.title && (
            <text
              x={w / 2}
              y={1.5 + titleMm * 0.88}
              fill="#0F172A"
              fontSize={titleMm}
              fontWeight={700}
              textAnchor="middle"
            >
              {ch.title}
            </text>
          )}

          {/* Exact physical mm axes & mid dashed gridline matching paginator.go emitChartOps */}
          <line x1={plotX} y1={plotY} x2={plotX} y2={plotY + plotH} stroke="#CBD5E1" strokeWidth={0.2} />
          <line
            x1={plotX}
            y1={plotY + plotH * 0.5}
            x2={plotX + plotW}
            y2={plotY + plotH * 0.5}
            stroke="#E2E8F0"
            strokeWidth={0.15}
            strokeDasharray="1.5 1"
          />
          <line x1={plotX} y1={plotY + plotH} x2={plotX + plotW} y2={plotY + plotH} stroke="#64748B" strokeWidth={0.25} />

          {ch.type === 'line' ? (
            (() => {
              const coords = points.map((pt, i) => {
                const ratio = Math.max(0, pt.value) / maxVal;
                const barH = ratio * Math.max(4, plotH - headroom);
                const cx = plotX + (i + 0.5) * slotW;
                const topY = plotY + plotH - barH;
                return { cx, topY, pt };
              });
              const poly = coords.map((c) => `${c.cx.toFixed(2)},${c.topY.toFixed(2)}`).join(' ');
              return (
                <>
                  <polyline fill="none" stroke={accent} strokeWidth={0.55} points={poly} />
                  {coords.map(({ cx, topY, pt }, i) => (
                    <g key={i}>
                      <circle cx={cx} cy={topY} r={1.0} fill={accent} />
                      <text
                        x={cx}
                        y={Math.max(plotY + valMm * 0.5, topY - 1.0)}
                        fill="#334155"
                        fontSize={valMm}
                        textAnchor="middle"
                      >
                        {formatCompactVal(pt.value)}
                      </text>
                      <text
                        x={cx}
                        y={plotY + plotH + 1.4 + labelMm * 0.88}
                        fill="#475569"
                        fontSize={labelMm}
                        textAnchor="middle"
                      >
                        {pt.label}
                      </text>
                    </g>
                  ))}
                </>
              );
            })()
          ) : (
            (() => {
              const bw = Math.min(slotW * 0.58, 16.0);
              return points.map((pt, i) => {
                const ratio = Math.max(0, pt.value) / maxVal;
                const barH = ratio * Math.max(4, plotH - headroom);
                const cx = plotX + (i + 0.5) * slotW;
                const bx = cx - bw / 2;
                const topY = plotY + plotH - barH;
                const fill = ch.color ? ch.color : palette[i % palette.length];
                return (
                  <g key={i}>
                    <rect x={bx} y={topY} width={bw} height={barH} rx={0.6} fill={fill} />
                    <text
                      x={cx}
                      y={Math.max(plotY + valMm * 0.5, topY - 1.0)}
                      fill="#334155"
                      fontSize={valMm}
                      textAnchor="middle"
                    >
                      {formatCompactVal(pt.value)}
                    </text>
                    <text
                      x={cx}
                      y={plotY + plotH + 1.4 + labelMm * 0.88}
                      fill="#475569"
                      fontSize={labelMm}
                      textAnchor="middle"
                    >
                      {pt.label}
                    </text>
                  </g>
                );
              });
            })()
          )}
        </svg>
        {isPlaceholder && (
          <span className="absolute top-1.5 right-2 text-[10px] px-1.5 py-0.5 rounded bg-slate-100 text-slate-500">
            示例图表
          </span>
        )}
      </div>
    );
  }

  if (cell.kind === 'barcode') {
    const val = cell.barcode?.value || 'CODE128';
    const showText = cell.barcode?.showText !== false;
    const bars: { x: number; w: number }[] = [];
    let cursor = 6;
    for (let i = 0; i < 28; i++) {
      const chCode = val.charCodeAt(i % val.length) + i * 17;
      const bwBar = (chCode % 3) + 1.2;
      const gap = ((chCode >> 2) % 2) + 1.1;
      bars.push({ x: cursor, w: bwBar });
      cursor += bwBar + gap;
    }
    const totalW = cursor + 6;
    const textMm = 7.5 * PT_TO_MM;
    return (
      <div className="w-full h-full flex flex-col items-center justify-center px-1.5 py-0.5 select-none pointer-events-none">
        <svg viewBox={`0 0 ${totalW} 32`} preserveAspectRatio="none" className="w-full flex-1 max-h-8">
          {bars.map((b, idx) => (
            <rect key={idx} x={b.x} y={1} width={b.w} height={30} fill="#0f172a" />
          ))}
        </svg>
        {showText && (
          <span
            style={{ fontSize: `${(textMm * 96) / 25.4}px` }}
            className="font-mono text-slate-600 leading-none mt-0.5 truncate max-w-full"
          >
            {val}
          </span>
        )}
      </div>
    );
  }

  if (cell.kind === 'qrcode') {
    const val = cell.qrcode?.value || 'QR';
    const modules: { r: number; c: number }[] = [];
    for (let r = 0; r < 11; r++) {
      for (let c = 0; c < 11; c++) {
        const inFinder = (r < 4 && c < 4) || (r < 4 && c > 6) || (r > 6 && c < 4);
        if (inFinder) continue;
        const hash = (val.charCodeAt((r * 11 + c) % val.length) * (r + 3) * (c + 5)) % 7;
        if (hash < 3) modules.push({ r, c });
      }
    }
    return (
      <div className="w-full h-full flex items-center justify-center p-1 select-none pointer-events-none">
        <svg viewBox="0 0 13 13" className="h-full max-h-full aspect-square">
          {[
            [1, 1],
            [9, 1],
            [1, 9],
          ].map(([fx, fy], i) => (
            <g key={i}>
              <rect x={fx} y={fy} width={3} height={3} fill="none" stroke="#0f172a" strokeWidth={0.7} />
              <rect x={fx + 0.9} y={fy + 0.9} width={1.2} height={1.2} fill="#0f172a" />
            </g>
          ))}
          {modules.map((m, i) => (
            <rect key={i} x={m.c + 1} y={m.r + 1} width={0.82} height={0.82} fill="#0f172a" />
          ))}
        </svg>
      </div>
    );
  }

  if (cell.kind === 'image') {
    const src = cell.image?.dataUri || (cell.image?.assetId ? `/api/v1/assets/${cell.image.assetId}` : '');
    return (
      <div className="w-full h-full flex items-center justify-center p-0.5 select-none pointer-events-none">
        {src ? (
          <img
            src={src}
            alt=""
            className="max-w-full max-h-full object-contain"
            style={{ opacity: cell.image?.opacity ?? 1 }}
          />
        ) : (
          <span className="text-[10px] text-slate-400">图片</span>
        )}
      </div>
    );
  }

  return null;
};
