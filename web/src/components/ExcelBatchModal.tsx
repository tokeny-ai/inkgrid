import React, { useEffect, useState } from 'react';
import {
  ArrowRight,
  CheckCircle2,
  Download,
  FileSpreadsheet,
  Loader2,
  Printer,
  Sparkles,
  Upload,
  X,
} from 'lucide-react';
import { api, type ExcelBatchPreview } from '../api';
import { Dialog } from '@tokeny/ui';

interface Props {
  open: boolean;
  onClose: () => void;
  templateId: string;
  templateName: string;
}

export const ExcelBatchModal: React.FC<Props> = ({ open, onClose, templateId, templateName }) => {
  const [file, setFile] = useState<File | null>(null);
  const [preview, setPreview] = useState<ExcelBatchPreview | null>(null);
  const [mapping, setMapping] = useState<Record<string, string>>({});
  const [offsetX, setOffsetX] = useState(0);
  const [offsetY, setOffsetY] = useState(0);
  const [parsing, setParsing] = useState(false);
  const [rendering, setRendering] = useState(false);
  const [err, setErr] = useState<string | null>(null);
  const [pdfUrl, setPdfUrl] = useState<string | null>(null);
  const [pdfStats, setPdfStats] = useState<{ pages: number; rows: number } | null>(null);

  // Everything below belongs to one template and one upload: closing the dialog or switching template
  // must not carry the previous file / mapping / dataset name into the next batch render.
  useEffect(() => {
    if (open) return;
    if (pdfUrl) URL.revokeObjectURL(pdfUrl);
    setPdfUrl(null);
    setPdfStats(null);
    setErr(null);
    setFile(null);
    setPreview(null);
    setMapping({});
  }, [open, templateId]);

  if (!open) return null;

  const inspectFile = async (f: File) => {
    setErr(null);
    setParsing(true);
    setFile(f);
    if (pdfUrl) {
      URL.revokeObjectURL(pdfUrl);
      setPdfUrl(null);
    }
    try {
      const pv = await api.previewExcelBatch(templateId, f);
      setPreview(pv);
      setMapping(pv.autoMapping || {});
    } catch (e) {
      setErr((e as Error).message);
      setPreview(null);
    } finally {
      setParsing(false);
    }
  };

  // Uses authenticated api.downloadSampleCSV (carries tenantHeaders & session cookie)
  const loadDemoCSV = async () => {
    setErr(null);
    setParsing(true);
    try {
      const blob = await api.downloadSampleCSV(templateId, templateName, false);
      const demoFile = new File([blob], `${templateName || 'sample'}_示例数据.csv`, { type: 'text/csv' });
      await inspectFile(demoFile);
    } catch (e) {
      setErr((e as Error).message);
      setParsing(false);
    }
  };

  const handleGenerateBatchPDF = async () => {
    if (!file) return;
    setErr(null);
    setRendering(true);
    try {
      const res = await api.renderExcelBatchPDF(templateId, file, {
        mapping,
        datasetName: preview?.primaryDS,
        offsetX,
        offsetY,
      });
      if (pdfUrl) URL.revokeObjectURL(pdfUrl);
      const url = URL.createObjectURL(res.blob);
      setPdfUrl(url);
      setPdfStats({ pages: res.pages, rows: res.rows });
    } catch (e) {
      setErr((e as Error).message);
    } finally {
      setRendering(false);
    }
  };

  const handleDownloadPDF = () => {
    if (!pdfUrl) return;
    const a = document.createElement('a');
    a.href = pdfUrl;
    a.download = `${templateName || 'batch'}_批量套打_${pdfStats?.rows || 1}份.pdf`;
    a.click();
  };

  void X;
  return (
    <Dialog
      open={open}
      onOpenChange={(v) => { if (!v) onClose(); }}
      size="xl"
      title="Excel / CSV 批量套打"
      description={`当前模板：${templateName} · 上传表格按行生成单据并合并为多页 PDF`}
      bodyClassName="!p-0 flex flex-col max-h-[80vh] overflow-hidden"
    >
      <div className="flex flex-col flex-1 min-h-0 bg-surface text-fg">

        {/* Body */}
        <div className="flex-1 overflow-y-auto p-5 space-y-4">
          {err && (
            <div className="p-3 rounded-xl bg-rose-50 border border-rose-200 text-rose-700 text-xs font-medium">
              {err}
            </div>
          )}

          {/* Step 1: Upload or Sample */}
          <div className="grid grid-cols-1 md:grid-cols-3 gap-3">
            <div className="rounded-xl border border-slate-200 p-3.5 bg-slate-50/60 flex flex-col justify-between">
              <div>
                <div className="text-xs font-semibold text-slate-800">1. 下载模板表头</div>
                <p className="text-[11px] text-slate-500 mt-1">
                  导出与当前模板绑定字段一致的示例 CSV，填入业务数据后上传即可。
                </p>
              </div>
              <button
                type="button"
                onClick={() => api.downloadSampleCSV(templateId, templateName)}
                className="mt-3 w-full py-1.5 rounded-lg border border-slate-200 bg-white hover:bg-slate-50 text-slate-700 text-xs font-semibold flex items-center justify-center gap-1.5 cursor-pointer"
              >
                <Download className="w-3.5 h-3.5 text-indigo-600" /> 下载示例 CSV
              </button>
            </div>

            <label className="rounded-xl border-2 border-dashed border-indigo-200 bg-indigo-50/30 hover:bg-indigo-50/60 p-3.5 flex flex-col items-center justify-center text-center cursor-pointer transition-colors">
              <Upload className="w-5 h-5 text-indigo-600 mb-1.5" />
              <div className="text-xs font-semibold text-slate-900">
                {file ? file.name : '2. 上传 .xlsx 或 .csv 文件'}
              </div>
              <div className="text-[11px] text-slate-500 mt-0.5">
                自动识别表头并匹配模板字段
              </div>
              <input
                type="file"
                accept=".xlsx,.csv"
                className="hidden"
                onChange={(e) => {
                  const f = e.target.files?.[0];
                  if (f) inspectFile(f);
                  e.target.value = '';
                }}
              />
            </label>

            <div className="rounded-xl border border-slate-200 bg-slate-50/60 p-3.5 flex flex-col justify-between">
              <div>
                <div className="text-xs font-semibold text-slate-800 flex items-center gap-1">
                  <Sparkles className="w-3.5 h-3.5 text-indigo-600" /> 示例数据快速试跑
                </div>
                <p className="text-[11px] text-slate-500 mt-1">
                  一键载入当前模板的示例记录，立即预览多页合并输出效果。
                </p>
              </div>
              <button
                type="button"
                onClick={loadDemoCSV}
                disabled={parsing}
                className="mt-3 w-full py-1.5 rounded-lg bg-indigo-600 hover:bg-indigo-700 text-white text-xs font-semibold flex items-center justify-center gap-1.5 cursor-pointer disabled:opacity-50"
              >
                {parsing ? <Loader2 className="w-3.5 h-3.5 animate-spin" /> : <Sparkles className="w-3.5 h-3.5" />}
                载入示例数据试跑
              </button>
            </div>
          </div>

          {/* Step 2: Preview & Column Mapping */}
          {preview && (
            <div className="rounded-xl border border-slate-200 overflow-hidden">
              <div className="px-4 py-2.5 bg-slate-50 border-b border-slate-200 flex flex-wrap items-center justify-between gap-2 text-xs">
                <div className="flex items-center gap-2">
                  <CheckCircle2 className="w-4 h-4 text-emerald-600" />
                  <span className="font-semibold text-slate-800">
                    已解析 <b>{preview.totalRows}</b> 行数据（共 {preview.headers.length} 列）
                  </span>
                  <span className="text-[11px] px-2 py-0.5 rounded-full bg-white border border-slate-200 text-slate-600">
                    单批上限：{preview.maxBatchSize} 份
                  </span>
                </div>
                <div className="flex items-center gap-2 text-[11px]">
                  <span className="text-slate-500">进纸偏移(mm)：</span>
                  <label className="flex items-center gap-1">
                    X
                    <input
                      type="number"
                      step="0.5"
                      value={offsetX}
                      onChange={(e) => setOffsetX(Number(e.target.value))}
                      className="w-14 rounded border border-slate-300 px-1.5 py-0.5 font-mono bg-white"
                    />
                  </label>
                  <label className="flex items-center gap-1">
                    Y
                    <input
                      type="number"
                      step="0.5"
                      value={offsetY}
                      onChange={(e) => setOffsetY(Number(e.target.value))}
                      className="w-14 rounded border border-slate-300 px-1.5 py-0.5 font-mono bg-white"
                    />
                  </label>
                </div>
              </div>

              {/* Field Mapping Chips */}
              {preview.templateFields.length > 0 && (
                <div className="p-3 bg-white border-b border-slate-100">
                  <div className="text-[11px] font-semibold text-slate-600 mb-2">
                    字段映射（模板字段 <ArrowRight className="w-3 h-3 inline mx-0.5" /> 表格列名，数据集：{preview.primaryDS}）
                  </div>
                  <div className="grid grid-cols-2 md:grid-cols-4 gap-2">
                    {preview.templateFields.slice(0, 12).map((tf) => (
                      <div key={tf} className="flex items-center gap-1.5 text-[11px] bg-slate-50 border border-slate-200 rounded-lg px-2 py-1">
                        <span className="font-mono text-indigo-700 truncate flex-1" title={tf}>{tf}</span>
                        <select
                          value={mapping[tf] || ''}
                          onChange={(e) => setMapping((prev) => ({ ...prev, [tf]: e.target.value }))}
                          className="rounded border border-slate-200 bg-white px-1 py-0.5 text-[10px] max-w-[95px]"
                        >
                          <option value="">(保持默认)</option>
                          {preview.headers.map((h) => (
                            <option key={h} value={h}>{h}</option>
                          ))}
                        </select>
                      </div>
                    ))}
                  </div>
                </div>
              )}

              {/* Data Table Preview */}
              <div className="overflow-x-auto max-h-40">
                <table className="w-full text-[11px]">
                  <thead className="bg-slate-50 text-slate-500">
                    <tr>
                      <th className="px-2.5 py-1.5 text-left font-mono">#</th>
                      {preview.headers.map((h) => (
                        <th key={h} className="px-2.5 py-1.5 text-left font-semibold whitespace-nowrap">{h}</th>
                      ))}
                    </tr>
                  </thead>
                  <tbody className="divide-y divide-slate-100">
                    {preview.previewRows.map((r, idx) => (
                      <tr key={idx}>
                        <td className="px-2.5 py-1.5 font-mono text-slate-400">{idx + 1}</td>
                        {preview.headers.map((h) => (
                          <td key={h} className="px-2.5 py-1.5 text-slate-700 whitespace-nowrap max-w-[160px] truncate">
                            {String(r[h] ?? '')}
                          </td>
                        ))}
                      </tr>
                    ))}
                  </tbody>
                </table>
              </div>

              <div className="px-4 py-3 bg-slate-50 border-t border-slate-200 flex items-center justify-between">
                <span className="text-[11px] text-slate-500">
                  按行套用当前模板，合并输出为单份多页 PDF 文件
                </span>
                <button
                  type="button"
                  onClick={handleGenerateBatchPDF}
                  disabled={rendering}
                  className="px-5 py-2 rounded-xl bg-indigo-600 hover:bg-indigo-700 disabled:opacity-60 text-white text-xs font-semibold flex items-center gap-1.5 cursor-pointer"
                >
                  {rendering ? <Loader2 className="w-4 h-4 animate-spin" /> : <Printer className="w-4 h-4" />}
                  {rendering ? '正在生成合并 PDF...' : `生成 ${preview.totalRows} 份合并 PDF`}
                </button>
              </div>
            </div>
          )}

          {/* Step 3: Live Multi-Page PDF Preview */}
          {pdfUrl && pdfStats && (
            <div className="rounded-xl border border-slate-200 overflow-hidden bg-slate-900">
              <div className="px-4 py-2.5 bg-slate-900 text-slate-100 border-b border-slate-800 flex items-center justify-between text-xs">
                <span className="font-medium">
                  已生成合并 PDF：共处理 <b>{pdfStats.rows}</b> 行数据，合计 <b>{pdfStats.pages}</b> 页
                </span>
                <button
                  type="button"
                  onClick={handleDownloadPDF}
                  className="px-3 py-1.5 rounded-lg bg-indigo-600 hover:bg-indigo-500 text-white font-semibold text-xs flex items-center gap-1 cursor-pointer"
                >
                  <Download className="w-3.5 h-3.5" /> 下载合并 PDF
                </button>
              </div>
              <iframe src={pdfUrl} title="Excel Batch PDF Preview" className="w-full h-[380px] bg-white" />
            </div>
          )}
        </div>
      </div>
    </Dialog>
  );
};
