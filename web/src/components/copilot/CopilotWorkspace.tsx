import React, { useEffect, useLayoutEffect, useRef, useState } from 'react';
import { Sparkles } from 'lucide-react';
import { useWindowSizeClass } from '@tokeny/ui';
import { loadLayout, saveLayout } from '../../lib/copilotPrefs';
import { CopilotPanel, type CopilotPanelProps } from './CopilotPanel';

export type CopilotWorkspaceProps = Omit<CopilotPanelProps, 'docked' | 'onToggleDock' | 'showDockToggle' | 'onClose'> & {
  open: boolean;
  onOpenChange: (open: boolean) => void;
};

const EDGE_GAP = 20;

/**
 * Right offset from the canvas edge: sits EDGE_GAP past the designer's right
 * inspector panel when one is open, so the floating launcher & dialog never cover it.
 */
function useInspectorInset(anchorRef: React.RefObject<HTMLElement | null>): number {
  const [inset, setInset] = useState(EDGE_GAP);
  useLayoutEffect(() => {
    const parent = anchorRef.current?.parentElement;
    if (!parent) return;
    const findInspector = (): HTMLElement | null => {
      for (let i = parent.children.length - 1; i >= 0; i--) {
        const el = parent.children[i];
        if (el === anchorRef.current || !(el instanceof HTMLElement)) continue;
        if (el.tagName === 'ASIDE') return el;
        const inner = el.querySelector(':scope > aside:last-of-type');
        if (inner instanceof HTMLElement) return inner;
      }
      return null;
    };
    const measure = () => {
      const insp = findInspector();
      const w = insp && getComputedStyle(insp).display !== 'none' ? insp.getBoundingClientRect().width : 0;
      setInset(Math.round(w) + EDGE_GAP);
    };
    measure();
    const mo = new MutationObserver(measure);
    mo.observe(parent, { childList: true, subtree: true, attributes: true, attributeFilter: ['class', 'style'] });
    const ro = new ResizeObserver(measure);
    ro.observe(parent);
    return () => {
      mo.disconnect();
      ro.disconnect();
    };
  }, [anchorRef]);
  return inset;
}

/**
 * Unified InkGrid AI Copilot surface:
 * - Always floating (right-docking removed across all Tokeny apps).
 * - Desktop (>=768px): floating launcher & card positioned neatly left of the right inspector.
 * - Mobile/Tablet (<768px): compact circular brand FAB & symmetric centered floating sheet.
 */
export const CopilotWorkspace: React.FC<CopilotWorkspaceProps> = ({ open, onOpenChange, onStreamingChange, ...panelProps }) => {
  const [streaming, setStreaming] = useState(false);
  const asideRef = useRef<HTMLElement>(null);
  const { width: viewportWidth } = useWindowSizeClass();
  const isCompact = viewportWidth < 768;
  const rightInset = useInspectorInset(asideRef);

  useEffect(() => {
    const prev = loadLayout();
    saveLayout({ ...prev, openMode: 'floating', mode: open ? 'floating' : 'closed' });
  }, [open]);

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
            className="group absolute z-30 flex h-[52px] w-[52px] items-center justify-center rounded-full border border-white/25 bg-[image:var(--tk-brand-gradient)] text-white shadow-[0_12px_30px_-6px_rgba(79,70,229,0.65)] ring-4 ring-indigo-500/15 transition-all active:scale-95 cursor-pointer"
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
              : 'absolute z-40 flex h-[680px] max-h-[calc(100%-40px)] w-[412px] max-w-[calc(100%-40px)] flex-col overflow-hidden rounded-2xl border border-line bg-surface shadow-[0_20px_50px_-12px_rgba(15,23,42,0.28)]'
        }
        style={!open || isCompact ? undefined : { right: rightInset, bottom: EDGE_GAP }}
      >
        <CopilotPanel
          {...panelProps}
          docked={false}
          showDockToggle={false}
          onToggleDock={() => {}}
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
