import React, { useEffect, useMemo, useRef, useState } from 'react';
import {
  AlignCenterHorizontal,
  AlignCenterVertical,
  ArrowDownToLine,
  ArrowUpToLine,
  Barcode,
  Copy,
  Eye,
  EyeOff,
  Image as ImageIcon,
  Layers,
  Lock,
  Minus,
  Pencil,
  Plus,
  QrCode,
  Search,
  SlidersHorizontal,
  Square,
  Table2,
  Trash2,
  Type,
  Unlock,
  Upload,
} from 'lucide-react';
import { api } from '../api';
import { CSS_PX_PER_MM, FormElement, PAPER_PRESETS, PaperPreset, Template, ptToPx } from '../types';
import { withPaperPreset } from '../lib/pageSetup';
import { Button, ProSlider, Switch, useWindowSizeClass } from '@tokeny/ui';
import { WatermarkSettings } from './WatermarkSettings';

const PX_PER_MM = CSS_PX_PER_MM;

interface Props {
  template: Template;
  onChange: (next: Template, opts?: { skipHistory?: boolean }) => void;
  onSnapshot?: (snapshot: Template) => void;
  zoom: number;
  /** Ids of the selected elements once the user selects ([] when none); null on unmount. */
  onSelectionChange?: (elementIds: string[] | null) => void;
}

interface CtxMenu {
  x: number;
  y: number;
  elementId: string | null; // null = canvas background click
  canvasMmX: number;
  canvasMmY: number;
}

export const FormDesigner: React.FC<Props> = ({ template, onChange, onSnapshot, zoom, onSelectionChange }) => {
  const form = template.form!;
  const [selectedId, setSelectedId] = useState<string | null>(form.elements[0]?.id || null);
  const onSelectionChangeRef = useRef(onSelectionChange);
  onSelectionChangeRef.current = onSelectionChange;
  const initialSelectedRef = useRef(selectedId);
  const selTouchedRef = useRef(false);
  // Reports selections the user makes (not the initially selected first element).
  useEffect(() => {
    if (!selTouchedRef.current && selectedId === initialSelectedRef.current) return;
    selTouchedRef.current = true;
    onSelectionChangeRef.current?.(selectedId ? [selectedId] : []);
  }, [selectedId]);
  useEffect(() => () => onSelectionChangeRef.current?.(null), []);
  const [editingId, setEditingId] = useState<string | null>(null);
  const [leftTab, setLeftTab] = useState<'tree' | 'add'>('tree');
  const [treeQuery, setTreeQuery] = useState('');
  const [lockedIds, setLockedIds] = useState<Set<string>>(() => {
    // Auto-lock giant outer frame rects so users never accidentally drag borders while editing!
    const s = new Set<string>();
    for (const el of form.elements) {
      if (el.kind === 'rect' && !el.fillColor && el.widthMm > template.pageSetup.widthMm * 0.7 && el.heightMm > template.pageSetup.heightMm * 0.6) {
        s.add(el.id);
      }
    }
    return s;
  });
  const [hiddenIds, setHiddenIds] = useState<Set<string>>(new Set());
  const [showBg, setShowBg] = useState(true);
  const [guides, setGuides] = useState<{ x?: number; y?: number }>({});
  const [ctxMenu, setCtxMenu] = useState<CtxMenu | null>(null);
  const [err, setErr] = useState<string | null>(null);
  const rootRef = useRef<HTMLDivElement>(null);

  const dragRef = useRef<{
    id: string;
    mode: 'move' | 'resize';
    startMouseX: number;
    startMouseY: number;
    origX: number;
    origY: number;
    origW: number;
    origH: number;
    snapshotPushed: boolean;
    startTemplate: Template;
  } | null>(null);

  const scale = (PX_PER_MM * zoom) / 100;
  const pageW = template.pageSetup.widthMm;
  const pageH = template.pageSetup.heightMm;
  const selected = form.elements.find((e) => e.id === selectedId) || null;

  const mutateForm = (fn: (draft: Template) => void, skipHistory = false) => {
    const next: Template = structuredClone(template);
    fn(next);
    onChange(next, { skipHistory });
  };

  const updateEl = (id: string, patch: Partial<FormElement>, skipHistory = false) => {
    mutateForm((d) => {
      const idx = d.form!.elements.findIndex((x) => x.id === id);
      if (idx >= 0) d.form!.elements[idx] = { ...d.form!.elements[idx], ...patch };
    }, skipHistory);
  };

  const duplicateEl = (id: string) => {
    const src = form.elements.find((x) => x.id === id);
    if (!src) return;
    const copy: FormElement = {
      ...structuredClone(src),
      id: newElementId(src.kind, form.elements),
      xMm: round2(Math.min(pageW - 5, src.xMm + 4)),
      yMm: round2(Math.min(pageH - 5, src.yMm + 4)),
    };
    mutateForm((d) => { d.form!.elements.push(copy); });
    setSelectedId(copy.id);
  };

  const deleteEl = (id: string) => {
    mutateForm((d) => { d.form!.elements = d.form!.elements.filter((x) => x.id !== id); });
    if (selectedId === id) setSelectedId(null);
  };

  const toggleLock = (id: string) => {
    setLockedIds((prev) => {
      const next = new Set(prev);
      if (next.has(id)) next.delete(id);
      else next.add(id);
      return next;
    });
  };

  const toggleHide = (id: string) => {
    setHiddenIds((prev) => {
      const next = new Set(prev);
      if (next.has(id)) next.delete(id);
      else next.add(id);
      return next;
    });
  };

  // Same stacking rule as the renderer: ascending zIndex (missing = 0), ties in element order.
  const bringToFront = (id: string) => {
    const maxZ = Math.max(...form.elements.map((e) => e.zIndex ?? 0));
    updateEl(id, { zIndex: maxZ + 1 });
  };

  const sendToBack = (id: string) => {
    const minZ = Math.min(...form.elements.map((e) => e.zIndex ?? 0));
    updateEl(id, { zIndex: minZ - 1 });
  };

  const centerHorizontally = (id: string) => {
    const el = form.elements.find((x) => x.id === id);
    if (!el) return;
    updateEl(id, { xMm: round2((pageW - el.widthMm) / 2) });
  };

  const centerVertically = (id: string) => {
    const el = form.elements.find((x) => x.id === id);
    if (!el) return;
    updateEl(id, { yMm: round2((pageH - el.heightMm) / 2) });
  };

  // Close context menu on any outside click / Esc
  useEffect(() => {
    const close = () => setCtxMenu(null);
    // A drag released outside the designer (topbar, another window) must still end.
    const endDrag = () => {
      dragRef.current = null;
      setGuides({});
    };
    window.addEventListener('click', close);
    window.addEventListener('mouseup', endDrag);
    return () => {
      window.removeEventListener('click', close);
      window.removeEventListener('mouseup', endDrag);
    };
  }, []);

  // Keyboard shortcuts: 0.1mm nudge, Ctrl+D duplicate, Delete, B background toggle
  useEffect(() => {
    const onKeyDown = (e: KeyboardEvent) => {
      const target = e.target as HTMLElement;
      // Only react to keys aimed at the canvas, not at modals, drawers or menus outside the designer.
      if (target !== document.body && !rootRef.current?.contains(target)) return;
      if (target.tagName === 'INPUT' || target.tagName === 'TEXTAREA' || target.tagName === 'SELECT') return;
      if (e.key === 'Escape') {
        setEditingId(null);
        setCtxMenu(null);
        return;
      }
      if ((e.key === 'b' || e.key === 'B') && !e.ctrlKey && !e.metaKey && !e.altKey) {
        setShowBg((v) => !v);
        return;
      }
      if (!selectedId) return;
      if ((e.ctrlKey || e.metaKey) && e.key.toLowerCase() === 'd') {
        e.preventDefault();
        duplicateEl(selectedId);
        return;
      }
      if (e.key === 'Delete' || e.key === 'Backspace') {
        e.preventDefault();
        deleteEl(selectedId);
        return;
      }
      if (lockedIds.has(selectedId)) return;
      const step = e.shiftKey ? 1.0 : 0.1;
      const el = form.elements.find((x) => x.id === selectedId);
      if (!el) return;
      if (e.key === 'ArrowLeft') { e.preventDefault(); updateEl(selectedId, { xMm: round2(el.xMm - step) }); }
      if (e.key === 'ArrowRight') { e.preventDefault(); updateEl(selectedId, { xMm: round2(el.xMm + step) }); }
      if (e.key === 'ArrowUp') { e.preventDefault(); updateEl(selectedId, { yMm: round2(el.yMm - step) }); }
      if (e.key === 'ArrowDown') { e.preventDefault(); updateEl(selectedId, { yMm: round2(el.yMm + step) }); }
    };
    window.addEventListener('keydown', onKeyDown);
    return () => window.removeEventListener('keydown', onKeyDown);
  });

  const handleMouseMove = (e: React.MouseEvent) => {
    const d = dragRef.current;
    if (!d) return;
    if (e.buttons === 0) {
      dragRef.current = null;
      setGuides({});
      return;
    }
    const dxMm = (e.clientX - d.startMouseX) / scale;
    const dyMm = (e.clientY - d.startMouseY) / scale;
    if (!d.snapshotPushed && (Math.abs(dxMm) > 0.2 || Math.abs(dyMm) > 0.2)) {
      d.snapshotPushed = true;
      onSnapshot?.(d.startTemplate);
    }

    if (d.mode === 'move') {
      let nx = round2(d.origX + dxMm);
      let ny = round2(d.origY + dyMm);
      let gx: number | undefined;
      let gy: number | undefined;
      for (const other of form.elements) {
        if (other.id === d.id) continue;
        if (Math.abs(nx - other.xMm) < 1.2) { nx = other.xMm; gx = other.xMm; }
        if (Math.abs(ny - other.yMm) < 1.2) { ny = other.yMm; gy = other.yMm; }
      }
      setGuides({ x: gx, y: gy });
      updateEl(d.id, { xMm: nx, yMm: ny }, true);
    } else if (form.elements.find((x) => x.id === d.id)?.kind === 'line') {
      // A line runs from (x, y) to (x + w, y + h): a horizontal/vertical line keeps its zero axis, or the
      // resize would tilt it in the printed output.
      updateEl(d.id, {
        widthMm: Math.abs(d.origW) < LINE_AXIS_EPS ? d.origW : round2(d.origW + dxMm),
        heightMm: Math.abs(d.origH) < LINE_AXIS_EPS ? d.origH : round2(d.origH + dyMm),
      }, true);
    } else {
      updateEl(d.id, {
        widthMm: Math.max(2, round2(d.origW + dxMm)),
        heightMm: Math.max(0.5, round2(d.origH + dyMm)),
      }, true);
    }
  };

  const addElement = (kind: FormElement['kind'], atX = 15, atY = 15) => {
    const id = newElementId(kind, form.elements);
    const defaults: Record<FormElement['kind'], Partial<FormElement>> = {
      text: { widthMm: 54, heightMm: 7, value: '双击编辑或填 ${字段}', style: { fontSize: 9.5 }, zIndex: 15 },
      line: { widthMm: 60, heightMm: 0, lineWidthMm: 0.3, strokeColor: '#0f172a', lineStyle: 'solid', zIndex: 8 },
      rect: { widthMm: 50, heightMm: 22, lineWidthMm: 0.3, strokeColor: '#0f172a', zIndex: 2 },
      barcode: { widthMm: 58, heightMm: 16, barcodeFormat: 'code128', value: 'IG20261203001', showText: true, zIndex: 15 },
      qrcode: { widthMm: 22, heightMm: 22, value: 'https://inkgrid.dev', zIndex: 15 },
      image: { widthMm: 28, heightMm: 28, opacity: 0.9, zIndex: 20 },
      table: {
        widthMm: 120,
        heightMm: 36,
        dataset: template.datasets?.[0]?.name || 'items',
        showHeader: true,
        rowHeightMm: 6.5,
        maxRowsPerPage: 5,
        overflowBehavior: 'paginate',
        zIndex: 14,
        columns: [
          { title: '名称', widthMm: 60, value: '${name}', style: { fontSize: 8.5 } },
          { title: '数量', widthMm: 25, value: '${qty}', style: { fontSize: 8.5, align: 'right' } },
          { title: '金额', widthMm: 35, value: '${amount}', style: { fontSize: 8.5, align: 'right', format: '#,##0.00' } },
        ],
      },
    };
    const el: FormElement = {
      id,
      kind,
      xMm: round2(atX),
      yMm: round2(atY),
      widthMm: 40,
      heightMm: 10,
      ...defaults[kind],
    };
    mutateForm((d) => { d.form!.elements.push(el); });
    setSelectedId(id);
    setLeftTab('tree');
  };

  const addRedSeal = async (atX?: number, atY?: number) => {
    setErr(null);
    let dataUri: string;
    try {
      dataUri = (await api.generateRedSeal()).dataUri;
    } catch (e) {
      setErr(`生成电子红章失败：${(e as Error).message}`);
      return;
    }
    const id = newElementId('seal', form.elements);
    mutateForm((d) => {
      d.form!.elements.push({
        id,
        kind: 'image',
        xMm: round2(atX ?? Math.max(10, d.pageSetup.widthMm - 50)),
        yMm: round2(atY ?? Math.max(10, d.pageSetup.heightMm - 50)),
        widthMm: 38,
        heightMm: 38,
        dataUri,
        opacity: 0.88,
        zIndex: 26,
      });
    });
    setSelectedId(id);
  };

  const uploadImage = async (file: File): Promise<string | null> => {
    setErr(null);
    if (!IMAGE_ACCEPT.split(',').includes(file.type)) {
      setErr(`不支持的图片格式「${file.name}」：请上传 PNG / JPEG / GIF 图片`);
      return null;
    }
    try {
      return (await api.uploadAsset(file)).id;
    } catch (e) {
      setErr(`图片上传失败：${(e as Error).message}`);
      return null;
    }
  };

  const handleUploadBg = async (file: File) => {
    const assetId = await uploadImage(file);
    if (!assetId) return;
    mutateForm((d) => {
      d.form!.background = {
        assetId,
        opacity: 0.45,
        printBackground: false,
        offsetXMm: 0,
        offsetYMm: 0,
        widthMm: d.pageSetup.widthMm,
        heightMm: d.pageSetup.heightMm,
      };
    });
    setShowBg(true);
  };

  const bgSrc = form.background?.dataUri || (form.background?.assetId ? `/api/v1/assets/${form.background.assetId}` : '');
  const xTicks = Array.from({ length: Math.floor(pageW / 10) + 1 }, (_, i) => i * 10);
  const yTicks = Array.from({ length: Math.floor(pageH / 10) + 1 }, (_, i) => i * 10);

  const filteredTree = useMemo(() => {
    const q = treeQuery.trim().toLowerCase();
    return [...form.elements]
      .sort((a, b) => a.yMm - b.yMm || a.xMm - b.xMm)
      .filter((el) => {
        if (!q) return true;
        return (el.id + ' ' + el.kind + ' ' + (el.value || '') + ' ' + (el.dataset || '')).toLowerCase().includes(q);
      });
  }, [form.elements, treeQuery]);

  const startMove = (e: React.MouseEvent, el: FormElement) => {
    e.stopPropagation();
    setCtxMenu(null);
    setSelectedId(el.id);
    if (lockedIds.has(el.id)) return;
    dragRef.current = {
      id: el.id,
      mode: 'move',
      startMouseX: e.clientX,
      startMouseY: e.clientY,
      origX: el.xMm,
      origY: el.yMm,
      origW: el.widthMm,
      origH: el.heightMm,
      snapshotPushed: false,
      startTemplate: structuredClone(template),
    };
  };

  const openElCtx = (e: React.MouseEvent, el: FormElement) => {
    e.preventDefault();
    e.stopPropagation();
    setSelectedId(el.id);
    setCtxMenu({ x: e.clientX, y: e.clientY, elementId: el.id, canvasMmX: el.xMm, canvasMmY: el.yMm });
  };

  const { isExpanded: isDesktop } = useWindowSizeClass();
  const [mobilePane, setMobilePane] = useState<'left' | 'right' | null>(null);

  return (
    <div
      ref={rootRef}
      className="relative flex flex-1 min-h-0 overflow-hidden"
      onMouseMove={handleMouseMove}
    >
      {!isDesktop && mobilePane && (
        <div
          className="fixed inset-0 z-30 bg-black/40 backdrop-blur-[1px]"
          onClick={() => setMobilePane(null)}
        />
      )}
      {/* Left Panel: Switchable Component Layer Tree & Element Toolbox */}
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
            className={`flex-1 py-2.5 flex items-center justify-center gap-1.5 ${leftTab === 'tree' ? 'text-indigo-600 border-b-2 border-indigo-600 bg-indigo-50/30' : 'text-slate-500 hover:text-slate-800'}`}
          >
            <Layers className="w-3.5 h-3.5" /> 组件树 ({form.elements.length})
          </button>
          <button
            onClick={() => setLeftTab('add')}
            className={`flex-1 py-2.5 flex items-center justify-center gap-1.5 ${leftTab === 'add' ? 'text-indigo-600 border-b-2 border-indigo-600 bg-indigo-50/30' : 'text-slate-500 hover:text-slate-800'}`}
          >
            <Plus className="w-3.5 h-3.5" /> 添加组件
          </button>
        </div>

        {leftTab === 'tree' ? (
          <div className="flex-1 flex flex-col min-h-0">
            <div className="p-2 border-b border-slate-100">
              <div className="relative">
                <Search className="w-3.5 h-3.5 text-slate-400 absolute left-2.5 top-1/2 -translate-y-1/2" />
                <input
                  value={treeQuery}
                  onChange={(e) => setTreeQuery(e.target.value)}
                  placeholder="快速检索图层 / 字段..."
                  className="w-full pl-8 pr-2 py-1 text-xs rounded-md border border-slate-200 bg-slate-50 focus:bg-white focus:outline-none"
                />
              </div>
            </div>
            <div className="flex-1 overflow-y-auto p-1.5 space-y-0.5">
              {filteredTree.map((el) => {
                const isSel = el.id === selectedId;
                const isLocked = lockedIds.has(el.id);
                const isHidden = hiddenIds.has(el.id);
                const label = elementSummary(el);
                return (
                  <div
                    key={el.id}
                    onClick={() => setSelectedId(el.id)}
                    onContextMenu={(e) => openElCtx(e, el)}
                    className={`group flex items-center gap-1.5 px-2 py-1.5 rounded-md cursor-pointer text-xs border transition-colors ${
                      isSel
                        ? 'bg-indigo-50 border-indigo-300 text-indigo-900 font-medium'
                        : 'border-transparent hover:bg-slate-50 text-slate-700'
                    } ${isHidden ? 'opacity-45' : ''}`}
                  >
                    <KindIcon kind={el.kind} />
                    <div className="flex-1 min-w-0">
                      <div className="truncate text-[11px]">{label}</div>
                      <div className="text-[9px] font-mono text-slate-400">
                        ({el.xMm}, {el.yMm}) · {el.widthMm}×{el.heightMm}mm
                      </div>
                    </div>
                    <div className="flex items-center gap-0.5 shrink-0">
                      <button
                        onClick={(e) => { e.stopPropagation(); toggleLock(el.id); }}
                        title={isLocked ? '已锁定（点击解锁）' : '锁定防止误拖'}
                        className={`p-0.5 rounded ${isLocked ? 'text-amber-600' : 'opacity-0 group-hover:opacity-100 text-slate-400 hover:text-slate-700'}`}
                      >
                        {isLocked ? <Lock className="w-3 h-3" /> : <Unlock className="w-3 h-3" />}
                      </button>
                      <button
                        onClick={(e) => { e.stopPropagation(); toggleHide(el.id); }}
                        title={isHidden ? '显示' : '暂时隐藏'}
                        className={`p-0.5 rounded ${isHidden ? 'text-slate-600' : 'opacity-0 group-hover:opacity-100 text-slate-400 hover:text-slate-700'}`}
                      >
                        {isHidden ? <EyeOff className="w-3 h-3" /> : <Eye className="w-3 h-3" />}
                      </button>
                      <button
                        onClick={(e) => { e.stopPropagation(); deleteEl(el.id); }}
                        title="删除"
                        className="opacity-0 group-hover:opacity-100 p-0.5 rounded text-slate-400 hover:text-rose-600"
                      >
                        <Trash2 className="w-3 h-3" />
                      </button>
                    </div>
                  </div>
                );
              })}
            </div>
          </div>
        ) : (
          <div className="flex-1 overflow-y-auto p-2.5 space-y-3">
            <div className="grid grid-cols-2 gap-1.5">
              {[
                { kind: 'text', label: '文本 / 字段', Icon: Type },
                { kind: 'line', label: '分割线条', Icon: Minus },
                { kind: 'rect', label: '矩形边框', Icon: Square },
                { kind: 'barcode', label: '条形码', Icon: Barcode },
                { kind: 'qrcode', label: '二维码', Icon: QrCode },
                { kind: 'image', label: '图片 / 印章', Icon: ImageIcon },
                { kind: 'table', label: '明细表格', Icon: Table2 },
              ].map(({ kind, label, Icon }) => (
                <button
                  key={kind}
                  onClick={() => addElement(kind as FormElement['kind'])}
                  className="flex flex-col items-center justify-center gap-1 py-2.5 px-2 rounded-lg border border-slate-200 hover:border-indigo-400 hover:bg-indigo-50/40 text-slate-700 text-[11px] font-medium transition-colors"
                >
                  <Icon className="w-4 h-4 text-indigo-600" />
                  <span>{label}</span>
                </button>
              ))}
              <button
                onClick={() => addRedSeal()}
                className="col-span-2 flex items-center justify-center gap-1.5 py-2 px-2 rounded-lg border border-rose-200 bg-rose-50 hover:bg-rose-100 text-rose-700 text-[11px] font-semibold"
              >
                🔴 一键生成透明电子红章
              </button>
            </div>

            {/* Scanned Background Calibration Box */}
            <div className="p-2.5 rounded-lg bg-slate-50 border border-slate-200 space-y-2 text-xs">
              <div className="font-semibold text-slate-700 flex items-center justify-between">
                <span>套打底图校准</span>
                <button onClick={() => setShowBg((v) => !v)} title="快捷键 B 切换显隐" className="text-slate-500 hover:text-indigo-600">
                  {showBg ? <Eye className="w-3.5 h-3.5" /> : <EyeOff className="w-3.5 h-3.5" />}
                </button>
              </div>
              <label className="flex items-center justify-center gap-1.5 py-1.5 rounded-md border border-dashed border-slate-300 bg-white hover:border-indigo-400 cursor-pointer text-[11px] text-slate-600">
                <Upload className="w-3.5 h-3.5 text-indigo-500" />
                <span>上传纸质单据扫描图</span>
                <input
                  type="file"
                  accept={IMAGE_ACCEPT}
                  className="hidden"
                  onChange={(e) => {
                    const f = e.target.files?.[0];
                    e.target.value = '';
                    if (f) handleUploadBg(f);
                  }}
                />
              </label>
              {form.background && (
                <div className="space-y-2.5 pt-1">
                  <ProSlider
                    label="底图透明度"
                    min={10}
                    max={100}
                    step={5}
                    defaultValue={45}
                    unit="%"
                    value={Math.round((form.background.opacity ?? 0.45) * 100)}
                    onChange={(v) => mutateForm((d) => { d.form!.background!.opacity = v / 100; })}
                  />
                  <div className="flex items-center justify-between gap-2 text-[11px] text-fg-secondary">
                    <span>打印 PDF 时隐藏底图</span>
                    <Switch
                      size="sm"
                      checked={!form.background.printBackground}
                      onChange={(v) => mutateForm((d) => { d.form!.background!.printBackground = !v; })}
                    />
                  </div>
                </div>
              )}
            </div>
          </div>
        )}

        <div className="p-2.5 border-t border-slate-100 text-[10px] text-slate-400 leading-relaxed bg-slate-50/70">
          双击文本直接改字 · 右键弹出快捷菜单<br />
          方向键 <strong>0.1mm</strong> · Ctrl+Z 撤销 · Ctrl+D 复制
        </div>
      </aside>

      {/* Center Column: Quick Action Bar + Millimeter Canvas */}
      <div className="flex-1 flex flex-col min-w-0 overflow-hidden">
        {/* Contextual Quick Action Strip */}
        <div className="ig-toolbar min-h-9 shrink-0 bg-surface border-b border-line px-3 py-1 flex flex-wrap items-center justify-between gap-2 text-xs">
          {!isDesktop && (
            <div className="flex items-center gap-1 shrink-0">
              <Button
                size="sm"
                variant={mobilePane === 'left' ? 'soft' : 'secondary'}
                leadingIcon={<Layers className="w-3.5 h-3.5" />}
                onClick={() => setMobilePane((p) => (p === 'left' ? null : 'left'))}
              >
                组件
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
          {selected ? (
            <div className="flex items-center gap-1.5">
              <span className="font-mono text-[11px] px-2 py-0.5 rounded bg-indigo-50 text-indigo-700 font-semibold">
                {selected.id}
              </span>
              <span className="text-[11px] text-slate-400 font-mono mr-1">
                X:{selected.xMm} Y:{selected.yMm} · {selected.widthMm}×{selected.heightMm}mm
              </span>
              <div className="h-4 w-px bg-slate-200 mx-0.5" />
              <button onClick={() => centerHorizontally(selected.id)} title="水平居中画布" className="p-1 rounded hover:bg-slate-100 text-slate-600"><AlignCenterHorizontal className="w-3.5 h-3.5" /></button>
              <button onClick={() => centerVertically(selected.id)} title="垂直居中画布" className="p-1 rounded hover:bg-slate-100 text-slate-600"><AlignCenterVertical className="w-3.5 h-3.5" /></button>
              <button onClick={() => bringToFront(selected.id)} title="置于顶层" className="p-1 rounded hover:bg-slate-100 text-slate-600"><ArrowUpToLine className="w-3.5 h-3.5" /></button>
              <button onClick={() => sendToBack(selected.id)} title="置于底层" className="p-1 rounded hover:bg-slate-100 text-slate-600"><ArrowDownToLine className="w-3.5 h-3.5" /></button>
              <button onClick={() => duplicateEl(selected.id)} title="复制 (Ctrl+D)" className="p-1 rounded hover:bg-slate-100 text-slate-600"><Copy className="w-3.5 h-3.5" /></button>
              <button
                onClick={() => toggleLock(selected.id)}
                title={lockedIds.has(selected.id) ? '解锁' : '锁定防止误拖'}
                className={`p-1 rounded ${lockedIds.has(selected.id) ? 'bg-amber-100 text-amber-700' : 'hover:bg-slate-100 text-slate-600'}`}
              >
                {lockedIds.has(selected.id) ? <Lock className="w-3.5 h-3.5" /> : <Unlock className="w-3.5 h-3.5" />}
              </button>
              <button onClick={() => deleteEl(selected.id)} title="删除 (Delete)" className="p-1 rounded hover:bg-rose-50 text-rose-600"><Trash2 className="w-3.5 h-3.5" /></button>
            </div>
          ) : (
            <span className="text-slate-400 text-[11px]">点击任意组件或左侧「组件树」快速选中，右键画布可就地添加组件</span>
          )}
          <span className="text-[11px] font-mono text-slate-400">{pageW}×{pageH}mm</span>
        </div>
        {err && (
          <div className="shrink-0 bg-rose-50 border-b border-rose-200 text-rose-700 text-xs px-3 py-1.5 flex items-center justify-between">
            <span>{err}</span>
            <button onClick={() => setErr(null)} className="text-rose-400 hover:text-rose-700">✕</button>
          </div>
        )}

        <main className="flex-1 overflow-auto ig-canvas-bg p-8">
          <div className="inline-block relative" style={{ paddingLeft: 24, paddingTop: 24 }}>
            {/* Top mm Ruler */}
            <div
              className="absolute top-0 left-6 h-6 bg-white/95 border-b border-slate-300 overflow-hidden text-[9px] font-mono text-slate-500 select-none"
              style={{ width: pageW * scale }}
            >
              {xTicks.map((mm) => (
                <div key={mm} className="absolute bottom-0 border-l border-slate-300 pl-0.5 leading-none pb-1" style={{ left: mm * scale, height: mm % 50 === 0 ? 18 : 12 }}>
                  {mm}
                </div>
              ))}
            </div>

            {/* Left mm Ruler */}
            <div
              className="absolute top-6 left-0 w-6 bg-white/95 border-r border-slate-300 overflow-hidden text-[9px] font-mono text-slate-500 select-none"
              style={{ height: pageH * scale }}
            >
              {yTicks.map((mm) => (
                <div key={mm} className="absolute right-0 border-t border-slate-300 pr-0.5 leading-none pt-0.5 text-right" style={{ top: mm * scale, width: mm % 50 === 0 ? 22 : 12 }}>
                  {mm}
                </div>
              ))}
            </div>

            {/* Paper Surface */}
            <div
              onClick={() => { setSelectedId(null); setEditingId(null); }}
              onContextMenu={(e) => {
                e.preventDefault();
                const rect = e.currentTarget.getBoundingClientRect();
                const mmX = round2((e.clientX - rect.left) / scale);
                const mmY = round2((e.clientY - rect.top) / scale);
                setCtxMenu({ x: e.clientX, y: e.clientY, elementId: null, canvasMmX: mmX, canvasMmY: mmY });
              }}
              className="ig-paper-sheet relative isolate bg-white shadow-lg border border-slate-300 overflow-hidden select-none"
              style={{ width: pageW * scale, height: pageH * scale }}
            >
              {showBg && bgSrc && (
                <img
                  src={bgSrc}
                  alt="套打校准底图"
                  className="absolute pointer-events-none object-fill"
                  style={{
                    left: (form.background?.offsetXMm || 0) * scale,
                    top: (form.background?.offsetYMm || 0) * scale,
                    width: (form.background?.widthMm || pageW) * scale,
                    height: (form.background?.heightMm || pageH) * scale,
                    opacity: form.background?.opacity ?? 0.45,
                    // The scan sits under every element, including ones sent below zIndex 0.
                    zIndex: Math.min(0, ...form.elements.map((e) => e.zIndex ?? 0)) - 1,
                  }}
                />
              )}

              {guides.x !== undefined && (
                <div className="absolute top-0 bottom-0 border-l border-dashed border-fuchsia-500 pointer-events-none" style={{ left: guides.x * scale, zIndex: SELECTED_Z + 1 }} />
              )}
              {guides.y !== undefined && (
                <div className="absolute left-0 right-0 border-t border-dashed border-fuchsia-500 pointer-events-none" style={{ top: guides.y * scale, zIndex: SELECTED_Z + 1 }} />
              )}

              {/* Elements with click-through hollow frames & generous line hit-targets */}
              {form.elements.map((el) => {
                if (hiddenIds.has(el.id)) return null;
                const isSel = el.id === selectedId;
                const isLocked = lockedIds.has(el.id);
                const isHollowRect = el.kind === 'rect' && !el.fillColor;
                const isLine = el.kind === 'line';
                // Lines are drawn from (x, y) to (x + w, y + h) like the renderer, inside a padded hit box.
                const lw = isLine && Math.abs(el.widthMm) >= LINE_AXIS_EPS ? el.widthMm : 0;
                const lh = isLine && Math.abs(el.heightMm) >= LINE_AXIS_EPS ? el.heightMm : 0;
                const left = isLine ? Math.min(el.xMm, el.xMm + lw) * scale - LINE_HIT_PAD : el.xMm * scale;
                const top = isLine ? Math.min(el.yMm, el.yMm + lh) * scale - LINE_HIT_PAD : el.yMm * scale;
                const boxW = isLine ? Math.abs(lw) * scale + 2 * LINE_HIT_PAD : Math.max(10, el.widthMm * scale);
                const boxH = isLine ? Math.abs(lh) * scale + 2 * LINE_HIT_PAD : Math.max(10, el.heightMm * scale);
                const zIdx = isSel ? SELECTED_Z : (el.zIndex ?? 0);

                return (
                  <div
                    key={el.id}
                    onMouseDown={isHollowRect ? undefined : (e) => startMove(e, el)}
                    onClick={isHollowRect ? undefined : (e) => e.stopPropagation()}
                    onDoubleClick={(e) => {
                      if (el.kind === 'text') {
                        e.stopPropagation();
                        setSelectedId(el.id);
                        setEditingId(el.id);
                      }
                    }}
                    onContextMenu={isHollowRect ? undefined : (e) => openElCtx(e, el)}
                    style={{
                      left,
                      top,
                      width: boxW,
                      height: boxH,
                      zIndex: zIdx,
                    }}
                    className={`absolute ${isHollowRect ? 'pointer-events-none' : isLocked ? 'cursor-default' : 'cursor-move'} ${
                      isSel ? (isLocked ? 'ring-2 ring-amber-500' : 'ring-2 ring-indigo-600') : isHollowRect ? '' : 'hover:ring-1 hover:ring-indigo-400'
                    }`}
                  >
                    {/* Hollow Rect: interior is click-through, 4 clickable 6px edge strips! */}
                    {isHollowRect && (
                      <>
                        <div
                          className="w-full h-full pointer-events-none"
                          style={{
                            border: `${Math.max(1, (el.lineWidthMm || 0.25) * scale)}px solid ${el.strokeColor || '#0f172a'}`,
                            borderRadius: (el.borderRadiusMm || 0) * scale,
                          }}
                        />
                        {(['top', 'bottom', 'left', 'right'] as const).map((edge) => (
                          <div
                            key={edge}
                            onMouseDown={(e) => startMove(e, el)}
                            onClick={(e) => e.stopPropagation()}
                            onContextMenu={(e) => openElCtx(e, el)}
                            className={`absolute pointer-events-auto ${isLocked ? 'cursor-pointer' : 'cursor-move'}`}
                            style={
                              edge === 'top' ? { top: -3, left: 0, right: 0, height: 7 } :
                              edge === 'bottom' ? { bottom: -3, left: 0, right: 0, height: 7 } :
                              edge === 'left' ? { left: -3, top: 0, bottom: 0, width: 7 } :
                              { right: -3, top: 0, bottom: 0, width: 7 }
                            }
                          />
                        ))}
                      </>
                    )}

                    {el.kind === 'rect' && el.fillColor && (
                      <div
                        className="w-full h-full"
                        style={{
                          border: el.strokeColor ? `${Math.max(1, (el.lineWidthMm || 0.25) * scale)}px solid ${el.strokeColor}` : undefined,
                          backgroundColor: el.fillColor,
                          borderRadius: (el.borderRadiusMm || 0) * scale,
                        }}
                      />
                    )}

                    {el.kind === 'text' && (
                      editingId === el.id ? (
                        <textarea
                          autoFocus
                          value={el.value || ''}
                          onMouseDown={(e) => e.stopPropagation()}
                          onChange={(e) => updateEl(el.id, { value: e.target.value })}
                          onBlur={() => setEditingId(null)}
                          onKeyDown={(e) => {
                            if (e.key === 'Escape') setEditingId(null);
                          }}
                          className="w-full h-full bg-white/95 border border-indigo-500 p-0.5 text-xs outline-none resize-none"
                        />
                      ) : (
                        <div
                          className="w-full h-full overflow-hidden whitespace-pre-wrap leading-tight px-0.5 flex items-center"
                          style={{
                            fontSize: Math.max(5, ptToPx(el.style?.fontSize || 9.5, scale)),
                            fontWeight: el.style?.bold ? 700 : 400,
                            color: el.style?.color || '#0f172a',
                            backgroundColor: el.style?.bgColor || 'transparent',
                            justifyContent: el.style?.align === 'center' ? 'center' : el.style?.align === 'right' ? 'flex-end' : 'flex-start',
                          }}
                        >
                          {el.value || '双击编辑'}
                        </div>
                      )
                    )}

                    {isLine && (
                      <svg className="absolute inset-0 overflow-visible pointer-events-none" width={boxW} height={boxH}>
                        <line
                          x1={el.xMm * scale - left}
                          y1={el.yMm * scale - top}
                          x2={(el.xMm + lw) * scale - left}
                          y2={(el.yMm + lh) * scale - top}
                          stroke={el.strokeColor || '#1E293B'}
                          strokeWidth={Math.max(1, (el.lineWidthMm || 0.25) * scale)}
                          strokeDasharray={el.lineStyle === 'dashed' ? '4 3' : undefined}
                        />
                      </svg>
                    )}

                    {el.kind === 'barcode' && (
                      <div className="w-full h-full border border-dashed border-slate-400 bg-slate-50/85 flex flex-col items-center justify-center text-[10px] text-slate-600 font-mono">
                        <Barcode className="w-6 h-6 text-slate-800" />
                        <span className="truncate max-w-full px-1">{el.value}</span>
                      </div>
                    )}

                    {el.kind === 'qrcode' && (
                      <div className="w-full h-full border border-dashed border-slate-400 bg-slate-50/85 flex items-center justify-center">
                        <QrCode className="w-3/4 h-3/4 text-slate-800" />
                      </div>
                    )}

                    {el.kind === 'image' && (
                      <div className="w-full h-full flex items-center justify-center text-[10px] text-rose-500">
                        {el.assetId || el.dataUri ? (
                          <img src={el.dataUri || `/api/v1/assets/${el.assetId}`} className="w-full h-full object-contain pointer-events-none" style={{ opacity: el.opacity ?? 0.9 }} alt="" />
                        ) : <span className="border border-dashed border-rose-300 w-full h-full flex items-center justify-center bg-rose-50/40">图片/红章</span>}
                      </div>
                    )}

                    {el.kind === 'table' && (
                      <div
                        className="w-full h-full border border-indigo-300 bg-white/95 flex flex-col overflow-hidden"
                        style={{ fontSize: Math.max(5, ptToPx(el.style?.fontSize || 8.5, scale)) }}
                      >
                        {el.showHeader !== false && (
                          <div
                            className="flex bg-indigo-50/90 border-b border-indigo-200 font-semibold text-indigo-900 shrink-0"
                            style={{ fontSize: Math.max(5, ptToPx(el.headerStyle?.fontSize || el.style?.fontSize || 8.5, scale)) }}
                          >
                            {(el.columns || []).map((c, i) => (
                              <div key={i} style={{ width: c.widthMm * scale }} className="px-1 py-0.5 truncate border-r border-indigo-200/70 last:border-0">
                                {c.title || `列${i + 1}`}
                              </div>
                            ))}
                          </div>
                        )}
                        {(() => {
                          const ds = (template.datasets || []).find((d) => d.name === el.dataset);
                          const sampleRows = (ds?.sampleData || []).slice(0, 3);
                          if (sampleRows.length === 0) {
                            return (
                              <div className="flex-1 flex items-center justify-center text-indigo-600/80">
                                明细表格 · {el.dataset || '未绑定'}
                              </div>
                            );
                          }
                          return (
                            <div className="flex-1 overflow-hidden divide-y divide-slate-100">
                              {sampleRows.map((row, rIdx) => (
                                <div key={rIdx} className="flex text-slate-700" style={{ minHeight: (el.rowHeightMm || 6) * scale }}>
                                  {(el.columns || []).map((c, cIdx) => {
                                    const cellTxt = (c.value || '').replace(/\$\{([a-zA-Z0-9_]+)\}/g, (_m, fld) =>
                                      row[fld] !== undefined ? String(row[fld]) : `\${${fld}}`,
                                    );
                                    return (
                                      <div
                                        key={cIdx}
                                        style={{
                                          width: c.widthMm * scale,
                                          fontSize: Math.max(5, ptToPx(c.style?.fontSize || el.style?.fontSize || 8.5, scale)),
                                          textAlign: c.style?.align || 'left',
                                        }}
                                        className="px-1 py-0.5 truncate border-r border-slate-100 last:border-0"
                                      >
                                        {cellTxt}
                                      </div>
                                    );
                                  })}
                                </div>
                              ))}
                            </div>
                          );
                        })()}
                      </div>
                    )}

                    {/* Resize handle */}
                    {isSel && !isLocked && (
                      <div
                        onMouseDown={(e) => {
                          e.stopPropagation();
                          dragRef.current = {
                            id: el.id,
                            mode: 'resize',
                            startMouseX: e.clientX,
                            startMouseY: e.clientY,
                            origX: el.xMm,
                            origY: el.yMm,
                            origW: el.widthMm,
                            origH: el.heightMm,
                            snapshotPushed: false,
                            startTemplate: structuredClone(template),
                          };
                        }}
                        className="w-3 h-3 bg-indigo-600 border-2 border-white rounded-xs absolute -right-1.5 -bottom-1.5 cursor-nwse-resize pointer-events-auto shadow-xs"
                      />
                    )}
                  </div>
                );
              })}
            </div>
          </div>
        </main>
      </div>

      {/* Right Precision Inspector */}
      <aside
        className={
          isDesktop
            ? 'w-64 xl:w-72 shrink-0 border-l border-line bg-surface flex flex-col'
            : mobilePane === 'right'
              ? 'fixed inset-y-12 right-0 z-40 w-[min(300px,85vw)] border-l border-line bg-surface flex flex-col shadow-2xl'
              : 'hidden'
        }
      >
        <div className="px-3.5 py-2.5 border-b border-slate-200 flex items-center justify-between text-xs font-semibold text-slate-700">
          <span>{selected ? `组件属性 · ${kindLabel(selected.kind)}` : '纸张与打印设置'}</span>
          {selected && (
            <button onClick={() => deleteEl(selected.id)} className="text-rose-500 hover:text-rose-700" title="删除元素">
              <Trash2 className="w-3.5 h-3.5" />
            </button>
          )}
        </div>

        <div className="flex-1 overflow-y-auto p-3.5 space-y-3.5 text-xs">
          {selected ? (
            <>
              <div className="grid grid-cols-2 gap-2">
                {([
                  ['X (mm)', 'xMm'],
                  ['Y (mm)', 'yMm'],
                  ['宽 (mm)', 'widthMm'],
                  ['高 (mm)', 'heightMm'],
                ] as const).map(([lbl, key]) => (
                  <div key={key}>
                    <label className="block text-[11px] text-slate-500 mb-1">{lbl}</label>
                    <input
                      type="number"
                      step="0.1"
                      value={selected[key]}
                      onChange={(e) => updateEl(selected.id, { [key]: Number(e.target.value) })}
                      className="w-full rounded border border-slate-200 px-2 py-1 font-mono"
                    />
                  </div>
                ))}
              </div>

              {(selected.kind === 'text' || selected.kind === 'barcode' || selected.kind === 'qrcode') && (
                <div>
                  <label className="block text-slate-500 mb-1 font-medium">内容（可用 {'${数据集.字段}'} 引用数据）</label>
                  <textarea
                    rows={3}
                    value={selected.value || ''}
                    onChange={(e) => updateEl(selected.id, { value: e.target.value })}
                    className="w-full rounded border border-slate-200 p-2 font-mono text-[11px]"
                  />
                </div>
              )}

              {selected.kind === 'text' && (
                <div className="space-y-2.5 pt-2 border-t border-slate-100">
                  <div className="grid grid-cols-3 gap-2">
                    <div>
                      <label className="block text-[11px] text-slate-500 mb-1">字号(pt)</label>
                      <input
                        type="number"
                        step="0.5"
                        value={selected.style?.fontSize || 9.5}
                        onChange={(e) => updateEl(selected.id, { style: { ...(selected.style || {}), fontSize: Number(e.target.value) } })}
                        className="w-full rounded border border-slate-200 px-1.5 py-1 text-center font-mono"
                      />
                    </div>
                    <div>
                      <label className="block text-[11px] text-slate-500 mb-1">对齐</label>
                      <select
                        value={selected.style?.align || 'left'}
                        onChange={(e) => updateEl(selected.id, { style: { ...(selected.style || {}), align: e.target.value as 'left' | 'center' | 'right' } })}
                        className="w-full rounded border border-slate-200 px-1 py-1 bg-white"
                      >
                        <option value="left">左</option>
                        <option value="center">中</option>
                        <option value="right">右</option>
                      </select>
                    </div>
                    <div className="flex items-end">
                      <button
                        onClick={() => updateEl(selected.id, { style: { ...(selected.style || {}), bold: !selected.style?.bold } })}
                        className={`w-full py-1 rounded border font-bold ${selected.style?.bold ? 'bg-slate-900 text-white' : 'border-slate-200'}`}
                      >
                        B
                      </button>
                    </div>
                  </div>
                  <div className="grid grid-cols-2 gap-2">
                    <div>
                      <label className="block text-[11px] text-slate-500 mb-1">文字色</label>
                      <input
                        type="color"
                        value={selected.style?.color || '#0f172a'}
                        onChange={(e) => updateEl(selected.id, { style: { ...(selected.style || {}), color: e.target.value } })}
                        className="w-full h-7 rounded border border-slate-200 cursor-pointer"
                      />
                    </div>
                    <div>
                      <label className="block text-[11px] text-slate-500 mb-1">图层顺序</label>
                      <input
                        type="number"
                        value={selected.zIndex ?? 0}
                        onChange={(e) => updateEl(selected.id, { zIndex: Number(e.target.value) })}
                        className="w-full rounded border border-slate-200 px-2 py-1 font-mono"
                      />
                    </div>
                  </div>
                  <label className="flex items-center gap-2 text-slate-700 cursor-pointer">
                    <input
                      type="checkbox"
                      checked={!!selected.style?.shrinkToFit}
                      onChange={(e) => updateEl(selected.id, { style: { ...(selected.style || {}), shrinkToFit: e.target.checked } })}
                    />
                    <span>文字超宽时自动缩小字号</span>
                  </label>
                </div>
              )}

              {(selected.kind === 'line' || selected.kind === 'rect') && (
                <div className="space-y-2.5 pt-2 border-t border-slate-100">
                  <div className="font-semibold text-slate-700">线条与边框粗细</div>
                  <div>
                    <div className="flex items-center justify-between mb-1">
                      <label className="text-[11px] text-slate-500">边线粗细 (mm)</label>
                      <div className="flex items-center gap-1">
                        {[0.2, 0.35, 0.5, 0.8].map((w) => (
                          <button
                            key={w}
                            type="button"
                            onClick={() => updateEl(selected.id, { lineWidthMm: w })}
                            className={`px-1.5 py-0.5 rounded text-[10px] border ${
                              Math.abs((selected.lineWidthMm ?? 0.3) - w) < 0.01
                                ? 'bg-slate-900 text-white border-slate-900'
                                : 'bg-white text-slate-600 border-slate-200 hover:border-indigo-300'
                            }`}
                          >
                            {w}
                          </button>
                        ))}
                      </div>
                    </div>
                    <div className="grid grid-cols-3 gap-1.5">
                      <input
                        type="number"
                        min={0.05}
                        max={4}
                        step={0.05}
                        value={selected.lineWidthMm ?? 0.3}
                        onChange={(e) =>
                          updateEl(selected.id, {
                            lineWidthMm: Math.max(0.05, Math.min(4, Number(e.target.value) || 0.3)),
                          })
                        }
                        className="w-full rounded border border-slate-200 px-1.5 py-1 text-center font-mono"
                      />
                      <select
                        value={selected.lineStyle || 'solid'}
                        onChange={(e) =>
                          updateEl(selected.id, { lineStyle: e.target.value as 'solid' | 'dashed' | 'double' })
                        }
                        className="w-full rounded border border-slate-200 px-1 py-1 bg-white"
                      >
                        <option value="solid">实线</option>
                        <option value="dashed">虚线</option>
                        <option value="double">双线</option>
                      </select>
                      <input
                        type="color"
                        value={selected.strokeColor || '#0f172a'}
                        onChange={(e) => updateEl(selected.id, { strokeColor: e.target.value })}
                        title="边线颜色"
                        className="w-full h-7 rounded border border-slate-200 cursor-pointer"
                      />
                    </div>
                  </div>
                  {selected.kind === 'rect' && (
                    <div className="grid grid-cols-2 gap-2">
                      <div>
                        <label className="block text-[11px] text-slate-500 mb-1">填充背景</label>
                        <div className="flex items-center gap-1">
                          <input
                            type="color"
                            value={selected.fillColor || '#ffffff'}
                            onChange={(e) => updateEl(selected.id, { fillColor: e.target.value })}
                            className="flex-1 h-7 rounded border border-slate-200 cursor-pointer"
                          />
                          <button
                            type="button"
                            onClick={() => updateEl(selected.id, { fillColor: undefined })}
                            className="px-1.5 py-1 rounded border border-slate-200 text-[10px] text-slate-500 hover:bg-slate-50"
                          >
                            透明
                          </button>
                        </div>
                      </div>
                      <div>
                        <label className="block text-[11px] text-slate-500 mb-1">圆角 (mm)</label>
                        <input
                          type="number"
                          min={0}
                          max={20}
                          step={0.5}
                          value={selected.borderRadiusMm || 0}
                          onChange={(e) => updateEl(selected.id, { borderRadiusMm: Math.max(0, Number(e.target.value)) })}
                          className="w-full rounded border border-slate-200 px-2 py-1 font-mono"
                        />
                      </div>
                    </div>
                  )}
                </div>
              )}

              {selected.kind === 'barcode' && (
                <div className="grid grid-cols-2 gap-2 pt-2 border-t border-slate-100">
                  <div>
                    <label className="block text-[11px] text-slate-500 mb-1">条码制式</label>
                    <select
                      value={selected.barcodeFormat || 'code128'}
                      onChange={(e) => updateEl(selected.id, { barcodeFormat: e.target.value })}
                      className="w-full rounded border border-slate-200 px-1.5 py-1 bg-white"
                    >
                      <option value="code128">Code128</option>
                      <option value="ean13">EAN-13</option>
                      <option value="code39">Code39</option>
                    </select>
                  </div>
                  <label className="flex items-center gap-1.5 pt-4 cursor-pointer">
                    <input
                      type="checkbox"
                      checked={!!selected.showText}
                      onChange={(e) => updateEl(selected.id, { showText: e.target.checked })}
                    />
                    <span>显示底部码值</span>
                  </label>
                </div>
              )}

              {selected.kind === 'image' && (
                <div className="pt-2 border-t border-slate-100 space-y-2">
                  <label className="flex items-center justify-center gap-1.5 py-2 rounded-md border border-dashed border-slate-300 hover:border-indigo-400 cursor-pointer text-slate-600">
                    <Upload className="w-3.5 h-3.5 text-indigo-500" />
                    <span>上传 Logo / 透明红章 PNG</span>
                    <input
                      type="file"
                      accept={IMAGE_ACCEPT}
                      className="hidden"
                      onChange={async (e) => {
                        const f = e.target.files?.[0];
                        e.target.value = '';
                        if (!f) return;
                        const assetId = await uploadImage(f);
                        if (assetId) updateEl(selected.id, { assetId, dataUri: undefined });
                      }}
                    />
                  </label>
                </div>
              )}
            </>
          ) : (
            <div className="space-y-3">
              <div>
                <label className="block text-slate-500 mb-1 font-medium">单据纸张规格</label>
                <select
                  value={template.pageSetup.paper}
                  onChange={(e) => {
                    const p = e.target.value as PaperPreset;
                    mutateForm((d) => {
                      d.pageSetup = withPaperPreset(d.pageSetup, p);
                    });
                  }}
                  className="w-full rounded border border-slate-200 px-2 py-1.5 bg-white"
                >
                  {Object.entries(PAPER_PRESETS).map(([k, v]) => (
                    <option key={k} value={k}>{v.label}</option>
                  ))}
                </select>
              </div>
              <div className="grid grid-cols-2 gap-2">
                <div>
                  <label className="block text-[11px] text-slate-500 mb-1">纸宽 (mm)</label>
                  <input type="number" value={template.pageSetup.widthMm} onChange={(e) => mutateForm((d) => { d.pageSetup.paper = 'CUSTOM'; d.pageSetup.widthMm = Number(e.target.value); })} className="w-full rounded border border-slate-200 px-2 py-1 font-mono" />
                </div>
                <div>
                  <label className="block text-[11px] text-slate-500 mb-1">纸高 (mm)</label>
                  <input type="number" value={template.pageSetup.heightMm} onChange={(e) => mutateForm((d) => { d.pageSetup.paper = 'CUSTOM'; d.pageSetup.heightMm = Number(e.target.value); })} className="w-full rounded border border-slate-200 px-2 py-1 font-mono" />
                </div>
              </div>
              <div className="p-2.5 rounded-lg bg-amber-50 border border-amber-200 space-y-2">
                <div className="font-semibold text-amber-900">模板默认进纸偏移 (mm)</div>
                <div className="grid grid-cols-2 gap-2">
                  <div>
                    <label className="block text-[11px] text-amber-800 mb-0.5">X 偏移</label>
                    <input type="number" step="0.1" value={template.pageSetup.printOffset?.x || 0} onChange={(e) => mutateForm((d) => { d.pageSetup.printOffset = { x: Number(e.target.value), y: d.pageSetup.printOffset?.y || 0 }; })} className="w-full rounded border border-amber-300 bg-white px-2 py-1 font-mono" />
                  </div>
                  <div>
                    <label className="block text-[11px] text-amber-800 mb-0.5">Y 偏移</label>
                    <input type="number" step="0.1" value={template.pageSetup.printOffset?.y || 0} onChange={(e) => mutateForm((d) => { d.pageSetup.printOffset = { x: d.pageSetup.printOffset?.x || 0, y: Number(e.target.value) }; })} className="w-full rounded border border-amber-300 bg-white px-2 py-1 font-mono" />
                  </div>
                </div>
              </div>
              <WatermarkSettings
                watermark={template.pageSetup.watermark}
                onChange={(wm) =>
                  mutateForm((d) => {
                    d.pageSetup.watermark = wm;
                  })
                }
              />
            </div>
          )}
        </div>
      </aside>

      {/* Right-Click Context Menu */}
      {ctxMenu && (
        <div
          onClick={(e) => e.stopPropagation()}
          style={{ left: Math.min(ctxMenu.x, window.innerWidth - 200), top: Math.min(ctxMenu.y, window.innerHeight - 280) }}
          className="fixed z-50 w-48 bg-white rounded-xl shadow-2xl border border-slate-200 py-1.5 text-xs text-slate-700"
        >
          {ctxMenu.elementId ? (
            <>
              {form.elements.find((e) => e.id === ctxMenu.elementId)?.kind === 'text' && (
                <button
                  onClick={() => { setEditingId(ctxMenu.elementId); setCtxMenu(null); }}
                  className="w-full px-3 py-1.5 text-left hover:bg-indigo-50 hover:text-indigo-700 flex items-center gap-2"
                >
                  <Pencil className="w-3.5 h-3.5" /> 就地编辑文本
                </button>
              )}
              <button onClick={() => { duplicateEl(ctxMenu.elementId!); setCtxMenu(null); }} className="w-full px-3 py-1.5 text-left hover:bg-indigo-50 hover:text-indigo-700 flex items-center justify-between">
                <span className="flex items-center gap-2"><Copy className="w-3.5 h-3.5" /> 复制组件</span>
                <span className="text-[10px] text-slate-400">Ctrl+D</span>
              </button>
              <div className="my-1 border-t border-slate-100" />
              <button onClick={() => { bringToFront(ctxMenu.elementId!); setCtxMenu(null); }} className="w-full px-3 py-1.5 text-left hover:bg-slate-50 flex items-center gap-2">
                <ArrowUpToLine className="w-3.5 h-3.5" /> 置于顶层
              </button>
              <button onClick={() => { sendToBack(ctxMenu.elementId!); setCtxMenu(null); }} className="w-full px-3 py-1.5 text-left hover:bg-slate-50 flex items-center gap-2">
                <ArrowDownToLine className="w-3.5 h-3.5" /> 置于底层
              </button>
              <button onClick={() => { centerHorizontally(ctxMenu.elementId!); setCtxMenu(null); }} className="w-full px-3 py-1.5 text-left hover:bg-slate-50 flex items-center gap-2">
                <AlignCenterHorizontal className="w-3.5 h-3.5" /> 水平居中画布
              </button>
              <button onClick={() => { centerVertically(ctxMenu.elementId!); setCtxMenu(null); }} className="w-full px-3 py-1.5 text-left hover:bg-slate-50 flex items-center gap-2">
                <AlignCenterVertical className="w-3.5 h-3.5" /> 垂直居中画布
              </button>
              <div className="my-1 border-t border-slate-100" />
              <button onClick={() => { toggleLock(ctxMenu.elementId!); setCtxMenu(null); }} className="w-full px-3 py-1.5 text-left hover:bg-slate-50 flex items-center gap-2">
                {lockedIds.has(ctxMenu.elementId) ? <Unlock className="w-3.5 h-3.5 text-amber-600" /> : <Lock className="w-3.5 h-3.5" />}
                {lockedIds.has(ctxMenu.elementId) ? '解锁组件' : '锁定防止误拖'}
              </button>
              <button onClick={() => { deleteEl(ctxMenu.elementId!); setCtxMenu(null); }} className="w-full px-3 py-1.5 text-left hover:bg-rose-50 text-rose-600 flex items-center justify-between">
                <span className="flex items-center gap-2"><Trash2 className="w-3.5 h-3.5" /> 删除组件</span>
                <span className="text-[10px] opacity-60">Del</span>
              </button>
            </>
          ) : (
            <>
              <div className="px-3 py-1 text-[10px] text-slate-400 font-mono">在 ({ctxMenu.canvasMmX}, {ctxMenu.canvasMmY})mm 插入</div>
              <button onClick={() => { addElement('text', ctxMenu.canvasMmX, ctxMenu.canvasMmY); setCtxMenu(null); }} className="w-full px-3 py-1.5 text-left hover:bg-indigo-50 flex items-center gap-2"><Type className="w-3.5 h-3.5 text-indigo-600" /> 文本 / 字段</button>
              <button onClick={() => { addElement('line', ctxMenu.canvasMmX, ctxMenu.canvasMmY); setCtxMenu(null); }} className="w-full px-3 py-1.5 text-left hover:bg-indigo-50 flex items-center gap-2"><Minus className="w-3.5 h-3.5 text-indigo-600" /> 分割线条</button>
              <button onClick={() => { addElement('rect', ctxMenu.canvasMmX, ctxMenu.canvasMmY); setCtxMenu(null); }} className="w-full px-3 py-1.5 text-left hover:bg-indigo-50 flex items-center gap-2"><Square className="w-3.5 h-3.5 text-indigo-600" /> 矩形边框</button>
              <button onClick={() => { addElement('barcode', ctxMenu.canvasMmX, ctxMenu.canvasMmY); setCtxMenu(null); }} className="w-full px-3 py-1.5 text-left hover:bg-indigo-50 flex items-center gap-2"><Barcode className="w-3.5 h-3.5 text-indigo-600" /> 条形码</button>
              <button onClick={() => { addElement('qrcode', ctxMenu.canvasMmX, ctxMenu.canvasMmY); setCtxMenu(null); }} className="w-full px-3 py-1.5 text-left hover:bg-indigo-50 flex items-center gap-2"><QrCode className="w-3.5 h-3.5 text-indigo-600" /> 二维码</button>
              <button onClick={() => { addRedSeal(ctxMenu.canvasMmX, ctxMenu.canvasMmY); setCtxMenu(null); }} className="w-full px-3 py-1.5 text-left hover:bg-rose-50 text-rose-700 flex items-center gap-2">🔴 盖透明电子红章</button>
            </>
          )}
        </div>
      )}
    </div>
  );
};

function KindIcon({ kind }: { kind: FormElement['kind'] }) {
  const cls = 'w-3.5 h-3.5 shrink-0';
  switch (kind) {
    case 'text': return <Type className={`${cls} text-indigo-600`} />;
    case 'line': return <Minus className={`${cls} text-slate-500`} />;
    case 'rect': return <Square className={`${cls} text-amber-600`} />;
    case 'barcode': return <Barcode className={`${cls} text-slate-800`} />;
    case 'qrcode': return <QrCode className={`${cls} text-slate-800`} />;
    case 'image': return <ImageIcon className={`${cls} text-rose-600`} />;
    case 'table': return <Table2 className={`${cls} text-emerald-600`} />;
  }
}

function kindLabel(kind: FormElement['kind']): string {
  switch (kind) {
    case 'text': return '文本';
    case 'line': return '线条';
    case 'rect': return '矩形框';
    case 'barcode': return '条形码';
    case 'qrcode': return '二维码';
    case 'image': return '图片 / 印章';
    case 'table': return '明细表格';
  }
}

function elementSummary(el: FormElement): string {
  if (el.kind === 'text') return (el.value || '空文本').replace(/\n/g, ' ').slice(0, 22);
  if (el.kind === 'table') return `明细表格 (${el.dataset || 'items'})`;
  if (el.kind === 'barcode') return `条码 ${el.value || ''}`.slice(0, 22);
  if (el.kind === 'qrcode') return `二维码 ${el.value || ''}`.slice(0, 22);
  if (el.kind === 'image') return `图片/红章 (${el.id})`;
  if (el.kind === 'line') return `分割线 (${el.id})`;
  return `矩形框 (${el.id})`;
}

function round2(n: number): number {
  return Math.round(n * 100) / 100;
}

/** Below this a line's width/height counts as zero, as in the renderer (internal/form). */
const LINE_AXIS_EPS = 0.05;
/** Extra px around a line so thin lines stay easy to grab. */
const LINE_HIT_PAD = 6;
/** The selected element is lifted above everything while editing. */
const SELECTED_Z = 1_000_000;
/** Image formats the asset store accepts (it answers 415 for anything else, e.g. WebP / SVG / BMP). */
const IMAGE_ACCEPT = 'image/png,image/jpeg,image/gif';

/** Element ids must be unique (the server rejects duplicates), so never derive them from the clock alone. */
function newElementId(kind: string, elements: FormElement[]): string {
  const taken = new Set(elements.map((e) => e.id));
  let id: string;
  do {
    id = `el_${kind}_${Math.random().toString(36).slice(2, 7)}`;
  } while (taken.has(id));
  return id;
}
