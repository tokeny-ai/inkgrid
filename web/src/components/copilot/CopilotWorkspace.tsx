import React, { useEffect, useLayoutEffect, useRef, useState } from 'react';
import { Sparkles } from 'lucide-react';
import { useWindowSizeClass } from '@tokeny/ui';
import {
  DEFAULT_DOCK_WIDTH,
  MAX_DOCK_WIDTH,
  MIN_DOCK_WIDTH,
  clampDockWidth,
  loadLayout,
  saveLayout,
  type CopilotLayout,
} from '../../lib/copilotPrefs';
import { CopilotPanel, type CopilotPanelProps } from './CopilotPanel';

export type CopilotWorkspaceProps = Omit<CopilotPanelProps, 'docked' | 'onToggleDock' | 'onClose'> & {
  open: boolean;
  onOpenChange: (open: boolean) => void;
};

const EDGE_GAP = 20;

function useInspectorInset(anchorRef: React.RefObject<HTMLElement | null>): number {
  const [inset, setInset] = useState(EDGE_GAP);
  useLayoutEffect(() => {
    const parent = anchorRef.current?.parentElement;
    if (!parent) return;

    const measure = () => {
      const parentRect = parent.getBoundingClientRect();
      let occupied = 0;
      const asides = parent.querySelectorAll('aside');
      for (const el of asides) {
        if (el === anchorRef.current) continue;
        const rect = el.getBoundingClientRect();
        if (rect.width <= 0 || rect.height <= 0) continue;
        if (Math.abs(parentRect.right - rect.right) <= 4) {
          occupied = Math.max(occupied, Math.round(rect.width));
        }
      }
      setInset(occupied + EDGE_GAP);
    };

    measure();
    const ro = new ResizeObserver(measure);
    ro.observe(parent);
    const mo = new MutationObserver(measure);
    mo.observe(parent, { childList: true, subtree: true, attributes: true, attributeFilter: ['class', 'style'] });
    return () => {
      ro.disconnect();
      mo.disconnect();
    };
  }, [anchorRef]);
  return inset;
}

export const CopilotWorkspace: React.FC<CopilotWorkspaceProps> = ({ open, onOpenChange, onStreamingChange, ...panelProps }) => {
  const [layout, setLayout] = useState<CopilotLayout>(loadLayout);
  const [streaming, setStreaming] = useState(false);
  const [drag, setDrag] = useState<{ pointerId: number; startX: number; startWidth: number } | null>(null);
  const asideRef = useRef<HTMLElement>(null);
  const { width: viewportWidth } = useWindowSizeClass();
  const isCompact = viewportWidth < 768;
  const rightInset = useInspectorInset(asideRef);

  // On mobile/narrow viewports, enforce symmetric centered floating sheet and disallow right-docking.
  const floating = isCompact || layout.openMode === 'floating';
  const resizable = open && !floating && !isCompact;
  if (drag && !resizable) setDrag(null);

  useEffect(() => {
    saveLayout({ ...layout, mode: open ? layout.openMode : 'closed' });
  }, [layout, open]);

  useEffect(() => {
    if (!drag) return;
    const prev = document.body.style.userSelect;
    document.body.style.userSelect = 'none';
    return () => {
      document.body.style.userSelect = prev;
    };
  }, [drag]);

  const setWidth = (width: number) => setLayout((l) => ({ ...l, width: clampDockWidth(width) }));

  return (
    <>
      {!open &&
        (isCompact ? (
          <button
            type="button"
            title="打开 AI 报表助手"
            aria-label="打开 AI 报表助手"
            onClick={() => onOpenChange(true)}
            style={{ right: 14, bottom: 14 }}
            className="group absolute z-30 flex h-12 w-12 items-center justify-center rounded-full border border-white/25 bg-[image:var(--tk-brand-gradient)] text-white shadow-[0_12px_30px_-6px_rgba(79,70,229,0.65)] ring-4 ring-indigo-500/15 transition-all active:scale-95 cursor-pointer"
          >
            <Sparkles className="h-5 w-5" />
            {streaming && (
              <span className="absolute -top-0.5 right-0 flex h-3.5 w-3.5" title="AI 正在修改模板">
                <span className="absolute inline-flex h-full w-full animate-ping rounded-full bg-emerald-300 opacity-85" />
                <span className="relative inline-flex h-3.5 w-3.5 rounded-full border-2 border-white bg-emerald-400" />
              </span>
            )}
          </button>
        ) : (
          <button
            type="button"
            title="打开 AI 报表助手"
            onClick={() => onOpenChange(true)}
            style={{ right: rightInset, bottom: EDGE_GAP }}
            className="group absolute z-30 flex h-11 items-center gap-2 rounded-full border border-white/25 bg-[image:var(--tk-brand-gradient)] pr-4 pl-2 text-white shadow-[0_12px_30px_-8px_rgba(79,70,229,0.6)] ring-4 ring-indigo-500/15 transition-all hover:-translate-y-0.5 active:translate-y-0 cursor-pointer"
          >
            <span className="flex h-7 w-7 shrink-0 items-center justify-center rounded-full bg-white/20">
              <Sparkles className="h-4 w-4 transition-transform group-hover:rotate-12" />
            </span>
            <span className="flex flex-col items-start leading-tight">
              <span className="text-[12.5px] font-semibold tracking-wide">AI 助手</span>
              <span className="text-[10px] text-indigo-100/90">一句话做报表 · 按图还原单据</span>
            </span>
            {streaming && (
              <span className="absolute -top-0.5 right-1 flex h-3.5 w-3.5" title="AI 正在修改模板">
                <span className="absolute inline-flex h-full w-full animate-ping rounded-full bg-emerald-300 opacity-85" />
                <span className="relative inline-flex h-3.5 w-3.5 rounded-full border-2 border-white bg-emerald-400" />
              </span>
            )}
          </button>
        ))}

      {open && isCompact && (
        <div
          className="fixed inset-0 z-30 bg-slate-950/35 backdrop-blur-[1px]"
          onClick={() => onOpenChange(false)}
          aria-hidden="true"
        />
      )}

      <aside
        ref={asideRef}
        aria-label="AI 报表助手"
        className={
          !open
            ? 'hidden'
            : isCompact
              ? 'fixed inset-x-3 bottom-3 top-[60px] z-40 flex flex-col overflow-hidden rounded-2xl border border-line bg-surface shadow-[0_24px_60px_-12px_rgba(15,23,42,0.38)]'
              : floating
                ? 'absolute z-40 flex h-[680px] max-h-[calc(100%-40px)] w-[412px] max-w-[calc(100%-40px)] flex-col overflow-hidden rounded-2xl border border-line bg-surface shadow-[0_20px_50px_-12px_rgba(15,23,42,0.28)]'
                : 'tk-ai-panel relative min-h-0'
        }
        style={
          !open || isCompact
            ? undefined
            : floating
              ? { right: rightInset, bottom: EDGE_GAP }
              : { width: layout.width, minWidth: layout.width, maxWidth: layout.width }
        }
      >
        {resizable && (
          <div
            role="separator"
            aria-orientation="vertical"
            aria-label="调整 AI 助手宽度"
            aria-valuenow={layout.width}
            aria-valuemin={MIN_DOCK_WIDTH}
            aria-valuemax={MAX_DOCK_WIDTH}
            tabIndex={0}
            title="拖动调整宽度，双击恢复默认"
            onPointerDown={(e) => {
              if (e.button !== 0) return;
              e.preventDefault();
              e.currentTarget.setPointerCapture(e.pointerId);
              setDrag({ pointerId: e.pointerId, startX: e.clientX, startWidth: layout.width });
            }}
            onPointerMove={(e) => {
              if (drag?.pointerId === e.pointerId) setWidth(drag.startWidth + (drag.startX - e.clientX));
            }}
            onPointerUp={(e) => {
              if (drag?.pointerId !== e.pointerId) return;
              e.currentTarget.releasePointerCapture(e.pointerId);
              setDrag(null);
            }}
            onLostPointerCapture={(e) => {
              if (drag?.pointerId === e.pointerId) setDrag(null);
            }}
            onDoubleClick={() => setWidth(DEFAULT_DOCK_WIDTH)}
            onKeyDown={(e) => {
              if (e.key === 'ArrowLeft' || e.key === 'ArrowRight') {
                e.preventDefault();
                setWidth(layout.width + (e.key === 'ArrowLeft' ? 16 : -16));
              }
            }}
            className="group absolute inset-y-0 -left-[3px] z-30 w-1.5 cursor-col-resize touch-none outline-none"
          >
            <span
              className={`pointer-events-none absolute inset-y-0 left-1/2 -translate-x-1/2 transition-colors ${
                drag ? 'w-0.5 bg-indigo-500' : 'w-px bg-transparent group-hover:w-0.5 group-hover:bg-indigo-400 group-focus-visible:w-0.5 group-focus-visible:bg-indigo-500'
              }`}
            />
          </div>
        )}
        <CopilotPanel
          {...panelProps}
          docked={!floating}
          showDockToggle={!isCompact}
          onToggleDock={() => setLayout((l) => ({ ...l, openMode: l.openMode === 'docked' ? 'floating' : 'docked' }))}
          onClose={() => onOpenChange(false)}
          onStreamingChange={(s) => {
            setStreaming(s);
            onStreamingChange?.(s);
          }}
        />
      </aside>
    </>
  );
};
