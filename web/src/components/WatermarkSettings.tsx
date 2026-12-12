import React from 'react';
import { Input, Switch } from '@tokeny/ui';
import type { PageSetup } from '../types';

type WatermarkConfig = NonNullable<PageSetup['watermark']>;

interface Props {
  watermark?: PageSetup['watermark'];
  onChange: (next: WatermarkConfig) => void;
}

const SIZE_PRESETS = [
  { label: '小', value: 20 },
  { label: '标准', value: 30 },
  { label: '大', value: 44 },
  { label: '特大', value: 60 },
];

const ANGLE_PRESETS = [
  { label: '-45°', value: -45 },
  { label: '-30°', value: -30 },
  { label: '0°', value: 0 },
  { label: '+30°', value: 30 },
];

const COLOR_PRESETS = [
  { label: '浅灰', value: '#94A3B8' },
  { label: '深灰', value: '#475569' },
  { label: '警示红', value: '#DC2626' },
  { label: '政务蓝', value: '#2563EB' },
];

export const WatermarkSettings: React.FC<Props> = ({ watermark, onChange }) => {
  const enabled = !!watermark?.enabled;
  const current: WatermarkConfig = {
    enabled,
    text: watermark?.text ?? '墨格内部机密 · 严禁外传',
    fontSize: watermark?.fontSize ?? 30,
    color: watermark?.color || '#94A3B8',
    opacity: watermark?.opacity ?? 0.2,
    angle: watermark?.angle ?? -28,
  };

  const patch = (partial: Partial<WatermarkConfig>) => {
    onChange({ ...current, ...partial });
  };

  return (
    <div className="p-3 rounded-xl bg-canvas border border-line space-y-3 text-xs">
      <div className="flex items-center justify-between gap-2">
        <span className="font-semibold text-fg">防伪平铺水印</span>
        <Switch size="sm" checked={enabled} onChange={(v) => patch({ enabled: v })} />
      </div>

      {enabled && (
        <div className="space-y-3 pt-1">
          <Input
            size="sm"
            label="水印文字"
            value={current.text}
            onChange={(e) => patch({ text: e.target.value })}
            placeholder="例如：内部机密 · 严禁外传"
          />

          <div className="space-y-1">
            <div className="text-[11px] font-medium text-fg-secondary">字号</div>
            <div className="grid grid-cols-4 gap-1">
              {SIZE_PRESETS.map((p) => (
                <button
                  key={p.value}
                  type="button"
                  onClick={() => patch({ fontSize: p.value })}
                  className={`h-7 rounded-lg border text-[11px] font-medium transition-colors cursor-pointer ${
                    current.fontSize === p.value
                      ? 'border-brand bg-brand-soft text-brand'
                      : 'border-line bg-surface text-fg-secondary hover:text-fg'
                  }`}
                >
                  {p.label}
                </button>
              ))}
            </div>
          </div>

          <div className="space-y-1">
            <div className="text-[11px] font-medium text-fg-secondary">倾斜角度</div>
            <div className="grid grid-cols-4 gap-1">
              {ANGLE_PRESETS.map((p) => (
                <button
                  key={p.value}
                  type="button"
                  onClick={() => patch({ angle: p.value })}
                  className={`h-7 rounded-lg border text-[11px] font-medium transition-colors cursor-pointer ${
                    current.angle === p.value
                      ? 'border-brand bg-brand-soft text-brand'
                      : 'border-line bg-surface text-fg-secondary hover:text-fg'
                  }`}
                >
                  {p.label}
                </button>
              ))}
            </div>
          </div>

          <div className="space-y-1">
            <div className="text-[11px] font-medium text-fg-secondary">颜色</div>
            <div className="grid grid-cols-4 gap-1">
              {COLOR_PRESETS.map((p) => (
                <button
                  key={p.value}
                  type="button"
                  onClick={() => patch({ color: p.value })}
                  className={`h-7 rounded-lg border text-[11px] font-medium inline-flex items-center justify-center gap-1 transition-colors cursor-pointer ${
                    current.color === p.value
                      ? 'border-brand bg-brand-soft text-brand'
                      : 'border-line bg-surface text-fg-secondary hover:text-fg'
                  }`}
                >
                  <span className="h-2.5 w-2.5 rounded-full" style={{ background: p.value }} />
                  <span>{p.label}</span>
                </button>
              ))}
            </div>
          </div>

          <div className="space-y-1">
            <div className="flex items-center justify-between text-[11px] text-fg-secondary">
              <span>透明度</span>
              <span className="font-mono tabular-nums">{Math.round((current.opacity ?? 0.2) * 100)}%</span>
            </div>
            <input
              type="range"
              min={5}
              max={60}
              value={Math.round((current.opacity ?? 0.2) * 100)}
              onChange={(e) => patch({ opacity: Number(e.target.value) / 100 })}
              className="w-full accent-indigo-600 cursor-pointer"
            />
          </div>
        </div>
      )}
    </div>
  );
};
