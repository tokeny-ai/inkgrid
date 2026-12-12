import React, { useEffect, useRef, useState } from 'react';
import {
  ChevronLeft,
  ChevronRight,
  Code2,
  Download,
  FileSpreadsheet,
  Image as ImageIcon,
  Printer,
  RefreshCw,
  SlidersHorizontal,
} from 'lucide-react';
import { AgentUnpairedError, api, printAgent, type AgentStatus } from '../api';
import type { LayoutDocument, Template } from '../types';

interface Props {
  template: Template;
  zoom: number;
  agent: AgentStatus;
  cloudMode?: boolean;
  onAgentStatusChange?: (status: AgentStatus) => void;
}

export const LayoutPreview: React.FC<Props> = ({
  template,
  zoom,
  agent,
  cloudMode = false,
  onAgentStatusChange,
}) => {
  const [doc, setDoc] = useState<LayoutDocument | null>(null);
  const [svgMarkup, setSvgMarkup] = useState<string>('');
  const [page, setPage] = useState(1);
  const [loading, setLoading] = useState(false);
  const [error, setError] = useState<string | null>(null);
  const [offsetX, setOffsetX] = useState(0);
  const [offsetY, setOffsetY] = useState(0);
  const [showDataBox, setShowDataBox] = useState(false);
  const [customJson, setCustomJson] = useState(() => {
    const sample: Record<string, unknown> = {};
    for (const ds of template.datasets || []) {
      if (ds.sampleData && ds.sampleData.length > 0) sample[ds.name] = ds.sampleData;
    }
    return JSON.stringify(sample, null, 2);
  });
  // Test data actually used for rendering: set by「刷新预览」, cleared when the data box closes.
  const [appliedData, setAppliedData] = useState<Record<string, unknown> | undefined>(undefined);
  const renderSeq = useRef(0);
  const [printers, setPrinters] = useState<{ name: string; calibration: { offsetXMm: number; offsetYMm: number } }[]>([]);
  const [selectedPrinter, setSelectedPrinter] = useState('');
  const [checkingAgent, setCheckingAgent] = useState(false);
  const [toast, setToast] = useState<string | null>(null);
  // null = not pairing; a string = waiting for the 6-digit code shown by the local agent.
  const [pairCode, setPairCode] = useState<string | null>(null);

  const isFormMode = template.mode === 'form';
  const effectiveOffset = isFormMode ? { x: offsetX, y: offsetY } : { x: 0, y: 0 };
  const silentReady = agent.online && agent.paired;

  /** Re-reads the agent status after a failure (revoked pairing shows up as 403 or a CORS error). */
  const recheckAgent = async () => onAgentStatusChange?.(await printAgent.check());

  const loadPrinters = async () => {
    try {
      const list = await printAgent.listPrinters();
      setPrinters(list);
      if (list.length > 0 && !list.some((p) => p.name === selectedPrinter)) setSelectedPrinter(list[0].name);
    } catch {
      setPrinters([]);
      await recheckAgent();
    }
  };

  useEffect(() => {
    if (silentReady) loadPrinters();
    else setPrinters([]);
  }, [silentReady]);

  const applyTestData = () => {
    if (!customJson.trim()) {
      setAppliedData(undefined);
    } else {
      let parsed: unknown;
      try {
        parsed = JSON.parse(customJson);
      } catch (e) {
        setError(`测试数据不是合法 JSON：${(e as Error).message}`);
        return;
      }
      if (!parsed || typeof parsed !== 'object' || Array.isArray(parsed)) {
        setError('测试数据必须是以数据集名为键的 JSON 对象，例如 {"items": [...]}');
        return;
      }
      setAppliedData(parsed as Record<string, unknown>);
    }
    setPage(1);
  };

  useEffect(() => {
    // Renders overlap while the template changes; only the latest request may update the preview.
    const seq = ++renderSeq.current;
    setLoading(true);
    setError(null);
    Promise.all([
      api.renderInlineIR(template, appliedData, effectiveOffset),
      api.renderInlineSVG(template, page, appliedData, effectiveOffset),
    ])
      .then(([ir, svg]) => {
        if (seq !== renderSeq.current) return;
        setDoc(ir);
        setSvgMarkup(svg);
        if (page > ir.pages.length) setPage(1);
      })
      .catch((e: Error) => {
        if (seq === renderSeq.current) setError(e.message);
      })
      .finally(() => {
        if (seq === renderSeq.current) setLoading(false);
      });
  }, [template, page, offsetX, offsetY, appliedData]);

  const notify = (msg: string) => {
    setToast(msg);
    setTimeout(() => setToast(null), 3200);
  };

  const handleExport = async (fmt: 'pdf' | 'xlsx' | 'png') => {
    try {
      const totalPages = doc?.pages.length || 1;
      const singlePage = fmt === 'png' && totalPages > 10 ? page : undefined;
      const blob = await api.renderInlineBinary(template, fmt, appliedData, effectiveOffset, undefined, singlePage);
      const url = URL.createObjectURL(blob);
      const a = document.createElement('a');
      a.href = url;
      const suffix = singlePage ? `_第${singlePage}页` : '';
      a.download = `${template.name || 'inkgrid'}${suffix}.${fmt}`;
      a.click();
      setTimeout(() => URL.revokeObjectURL(url), 10000);
      const kb = (blob.size / 1024).toFixed(1);
      if (fmt === 'png' && singlePage) {
        notify(`已导出第 ${singlePage} 页高清 PNG（${kb} KB）`);
      } else if (fmt === 'png' && totalPages > 1) {
        notify(`已导出高清长图 PNG（共 ${totalPages} 页 · ${kb} KB）`);
      } else {
        notify(`已导出 ${fmt.toUpperCase()}（${kb} KB）`);
      }
    } catch (e) {
      setError((e as Error).message);
    }
  };

  const handleProbeSilentAgent = async () => {
    if (checkingAgent) return;
    setCheckingAgent(true);
    try {
      const st = await printAgent.check();
      onAgentStatusChange?.(st);
      if (!st.online) {
        notify('未检测到本地静默打印服务，可使用「打印」直接通过浏览器打印');
        return;
      }
      if (!st.paired) {
        await printAgent.requestPairing();
        setPairCode('');
        notify('请输入本机打印代理窗口显示的 6 位配对码');
        return;
      }
      notify('已连接本地静默打印服务');
    } catch (e) {
      setError((e as Error).message);
    } finally {
      setCheckingAgent(false);
    }
  };

  const handleConfirmPair = async () => {
    if (!pairCode || checkingAgent) return;
    setCheckingAgent(true);
    try {
      await printAgent.confirmPairing(pairCode);
      setPairCode(null);
      onAgentStatusChange?.(await printAgent.check());
      notify('已与本机静默打印服务完成配对');
    } catch (e) {
      setError((e as Error).message);
    } finally {
      setCheckingAgent(false);
    }
  };

  const handlePrint = async () => {
    let pdfBlob: Blob;
    try {
      pdfBlob = await api.renderInlineBinary(template, 'pdf', appliedData, effectiveOffset);
    } catch (e) {
      setError((e as Error).message);
      return;
    }
    if (silentReady && selectedPrinter) {
      try {
        await printAgent.silentPrintPDF(pdfBlob, selectedPrinter, 1);
        notify(`已静默送印至：${selectedPrinter}`);
      } catch (e) {
        setError(
          e instanceof AgentUnpairedError
            ? '本机打印代理的配对已失效，请点击「配对静默打印」重新配对'
            : `静默打印失败：${(e as Error).message}`,
        );
        await recheckAgent();
      }
      return;
    }
    // Standard browser vector PDF print
    const url = URL.createObjectURL(pdfBlob);
    const iframe = document.createElement('iframe');
    iframe.style.display = 'none';
    iframe.src = url;
    document.body.appendChild(iframe);
    iframe.onload = () => {
      iframe.contentWindow?.print();
      setTimeout(() => {
        document.body.removeChild(iframe);
        URL.revokeObjectURL(url);
      }, 60000);
    };
  };

  const curPage = doc?.pages?.[page - 1];

  return (
    <div className="flex flex-1 min-h-0 min-w-0 flex-col">
      {/* Preview Toolbar */}
      <div className="bg-white border-b border-slate-200 px-4 py-2 flex flex-wrap items-center justify-between gap-3 text-xs">
        <div className="flex items-center gap-3">
          <div className="flex items-center gap-1 bg-slate-100 rounded-lg p-0.5">
            <button
              type="button"
              disabled={page <= 1}
              onClick={() => setPage((p) => Math.max(1, p - 1))}
              className="p-1 rounded hover:bg-white disabled:opacity-40 cursor-pointer"
            >
              <ChevronLeft className="w-3.5 h-3.5" />
            </button>
            <span className="px-2 font-mono font-medium text-slate-700 tabular-nums">
              {page} / {doc?.pages.length || 1} 页
            </span>
            <button
              type="button"
              disabled={!doc || page >= doc.pages.length}
              onClick={() => setPage((p) => Math.min(doc?.pages.length || 1, p + 1))}
              className="p-1 rounded hover:bg-white disabled:opacity-40 cursor-pointer"
            >
              <ChevronRight className="w-3.5 h-3.5" />
            </button>
          </div>

          {curPage && (
            <span className="text-slate-500 font-mono text-[11px]">
              {curPage.widthMm}×{curPage.heightMm}mm
            </span>
          )}
        </div>

        <div className="flex items-center gap-2">
          {/* Print Offset Fine-Tuning ONLY in Form (Pre-printed) Mode */}
          {isFormMode && (
            <div className="flex items-center gap-1.5 pr-2 mr-0.5 border-r border-slate-200">
              <span className="text-slate-500 flex items-center gap-1">
                <SlidersHorizontal className="w-3.5 h-3.5" /> 进纸偏移(mm):
              </span>
              <label className="flex items-center gap-1">
                <span className="text-slate-400">X</span>
                <input
                  type="number"
                  step="0.2"
                  value={offsetX}
                  onChange={(e) => setOffsetX(Number(e.target.value))}
                  className="w-14 rounded-md border border-slate-200 px-1.5 py-0.5 font-mono text-center"
                />
              </label>
              <label className="flex items-center gap-1">
                <span className="text-slate-400">Y</span>
                <input
                  type="number"
                  step="0.2"
                  value={offsetY}
                  onChange={(e) => setOffsetY(Number(e.target.value))}
                  className="w-14 rounded-md border border-slate-200 px-1.5 py-0.5 font-mono text-center"
                />
              </label>
            </div>
          )}

          <button
            type="button"
            onClick={() => {
              // Closing the box goes back to the template's own sample data.
              if (showDataBox) setAppliedData(undefined);
              setShowDataBox(!showDataBox);
            }}
            className={`px-2.5 py-1 rounded-lg border flex items-center gap-1 cursor-pointer ${
              showDataBox
                ? 'bg-indigo-50 border-indigo-300 text-indigo-700'
                : 'border-slate-200 text-slate-600 hover:bg-slate-50'
            }`}
          >
            <Code2 className="w-3.5 h-3.5" /> 测试数据
          </button>

          {silentReady && printers.length > 0 && (
            <select
              value={selectedPrinter}
              onChange={(e) => {
                setSelectedPrinter(e.target.value);
                const found = printers.find((p) => p.name === e.target.value);
                if (found?.calibration && isFormMode) {
                  setOffsetX(found.calibration.offsetXMm);
                  setOffsetY(found.calibration.offsetYMm);
                }
              }}
              className="rounded-lg border border-slate-200 bg-slate-50 text-slate-700 px-2 py-1"
            >
              {printers.map((p) => (
                <option key={p.name} value={p.name}>
                  🖨 {p.name}
                </option>
              ))}
            </select>
          )}

          {pairCode !== null ? (
            <div className="flex items-center gap-1">
              <input
                autoFocus
                inputMode="numeric"
                maxLength={6}
                value={pairCode}
                onChange={(e) => setPairCode(e.target.value.replace(/\D/g, ''))}
                onKeyDown={(e) => e.key === 'Enter' && handleConfirmPair()}
                placeholder="6 位配对码"
                className="w-24 rounded-md border border-slate-200 px-1.5 py-0.5 font-mono text-center"
              />
              <button
                type="button"
                onClick={handleConfirmPair}
                disabled={pairCode.length !== 6 || checkingAgent}
                className="px-2.5 py-1 rounded-lg bg-indigo-600 text-white disabled:opacity-50 cursor-pointer"
              >
                配对
              </button>
              <button type="button" onClick={() => setPairCode(null)} className="px-1.5 py-1 text-slate-400 hover:text-slate-700 cursor-pointer">
                取消
              </button>
            </div>
          ) : (
            !silentReady && !cloudMode && (isFormMode || agent.online) && (
              <button
                type="button"
                onClick={handleProbeSilentAgent}
                disabled={checkingAgent}
                className="px-2.5 py-1 rounded-lg border border-slate-200 text-slate-600 hover:bg-slate-50 flex items-center gap-1 cursor-pointer"
              >
                <RefreshCw className={`w-3 h-3 ${checkingAgent ? 'animate-spin' : ''}`} />
                <span>{agent.online ? '配对静默打印' : '连接静默打印'}</span>
              </button>
            )
          )}

          <button
            type="button"
            onClick={handlePrint}
            className="px-3 py-1 rounded-lg border border-slate-200 bg-white text-slate-700 hover:bg-slate-50 flex items-center gap-1 font-medium cursor-pointer"
          >
            <Printer className="w-3.5 h-3.5" /> {silentReady ? '静默打印' : '打印'}
          </button>

          {template.mode === 'grid' && (
            <button
              type="button"
              onClick={() => handleExport('xlsx')}
              className="px-3 py-1 rounded-lg border border-slate-200 bg-white text-slate-700 hover:bg-slate-50 flex items-center gap-1 font-medium cursor-pointer"
            >
              <FileSpreadsheet className="w-3.5 h-3.5 text-emerald-600" /> 导出 Excel
            </button>
          )}

          <button
            type="button"
            onClick={() => handleExport('png')}
            className="px-3 py-1 rounded-lg border border-slate-200 bg-white text-slate-700 hover:bg-slate-50 flex items-center gap-1 font-medium cursor-pointer"
          >
            <ImageIcon className="w-3.5 h-3.5 text-indigo-600" /> 导出图片
          </button>

          <button
            type="button"
            onClick={() => handleExport('pdf')}
            className="px-3 py-1 rounded-lg bg-indigo-600 text-white hover:bg-indigo-700 flex items-center gap-1 font-semibold cursor-pointer"
          >
            <Download className="w-3.5 h-3.5" /> 导出 PDF
          </button>
        </div>
      </div>

      {toast && (
        <div className="bg-indigo-600 text-white text-xs px-4 py-1.5 text-center font-medium">
          {toast}
        </div>
      )}
      {error && (
        <div className="bg-rose-50 border-b border-rose-200 text-rose-700 text-xs px-4 py-2">
          渲染提示：{error}
        </div>
      )}

      <div className="flex flex-1 min-h-0 overflow-hidden">
        {showDataBox && (
          <div className="w-80 shrink-0 border-r border-slate-200 bg-white flex flex-col">
            <div className="px-3 py-2 border-b border-slate-100 flex items-center justify-between text-xs">
              <span className="font-semibold text-slate-700">测试数据 (JSON)</span>
              <button
                type="button"
                onClick={applyTestData}
                className="px-2 py-0.5 rounded-md bg-indigo-600 text-white flex items-center gap-1 cursor-pointer"
              >
                <RefreshCw className="w-3 h-3" /> 刷新预览
              </button>
            </div>
            <textarea
              value={customJson}
              onChange={(e) => setCustomJson(e.target.value)}
              className="flex-1 p-3 font-mono text-[11px] text-slate-700 resize-none focus:outline-none"
            />
          </div>
        )}

        {/* Paper Viewport */}
        <div className="flex-1 overflow-auto ig-canvas-bg p-8">
          {loading && !svgMarkup ? (
            <div className="text-sm text-slate-500 py-20 text-center">正在生成预览...</div>
          ) : (
            // CSS zoom (unlike transform: scale) resizes the layout box, so a zoomed page stays fully
            // scrollable instead of being clipped past the left/top edge.
            <div
              className="w-fit mx-auto bg-white shadow-xl border border-slate-200"
              style={{ zoom: zoom / 100 }}
              dangerouslySetInnerHTML={{ __html: svgMarkup }}
            />
          )}
        </div>
      </div>
    </div>
  );
};
