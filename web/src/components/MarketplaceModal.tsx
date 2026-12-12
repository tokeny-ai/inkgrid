import React, { useEffect, useState } from 'react';
import {
  Check,
  ExternalLink,
  FileSpreadsheet,
  LayoutGrid,
  Loader2,
  Plus,
  Search,
  Sparkles,
  Store,
  X,
} from 'lucide-react';
import { api } from '../api';
import { Badge, Button, Dialog, Input, Segmented } from '@tokeny/ui';

interface MarketItem {
  id: string;
  name: string;
  description: string;
  category: string;
  mode: 'grid' | 'form';
  paper: string;
  sizeLabel: string;
  tags: string[];
  featured: boolean;
}

interface Props {
  open: boolean;
  onClose: () => void;
  onInstalled: (templateId: string) => void;
}

const HOT_TAGS = ['补空行', '电子红章', '统计图表', '套打', '条码', '二维码', '斜线表头', '条件高亮', '水印', '人民币大写'];

export const MarketplaceModal: React.FC<Props> = ({ open, onClose, onInstalled }) => {
  const [items, setItems] = useState<MarketItem[]>([]);
  const [categories, setCategories] = useState<{ name: string; count: number }[]>([]);
  const [total, setTotal] = useState(0);
  const [category, setCategory] = useState('全部');
  const [mode, setMode] = useState<'all' | 'grid' | 'form'>('all');
  const [tag, setTag] = useState('');
  const [query, setQuery] = useState('');
  const [loading, setLoading] = useState(false);
  const [installingId, setInstallingId] = useState<string | null>(null);
  const [installedIds, setInstalledIds] = useState<Set<string>>(new Set());
  const [err, setErr] = useState<string | null>(null);

  useEffect(() => {
    if (!open) return;
    let active = true;
    setLoading(true);
    setErr(null);
    api
      .listMarketplace({
        category: category === '全部' ? undefined : category,
        mode: mode === 'all' ? undefined : mode,
        tag: tag || undefined,
        q: query.trim() || undefined,
      })
      .then((res) => {
        if (!active) return;
        setItems(res.items || []);
        setCategories(res.categories || []);
        setTotal(res.total || 0);
      })
      .catch((e: Error) => {
        if (!active) return;
        setItems([]);
        setErr(`加载模板市场失败：${e.message}`);
      })
      .finally(() => active && setLoading(false));
    return () => {
      active = false;
    };
  }, [open, category, mode, tag, query]);

  if (!open) return null;

  const handleInstall = async (id: string) => {
    setInstallingId(id);
    setErr(null);
    try {
      const rec = await api.installMarketplace(id);
      setInstalledIds((prev) => new Set(prev).add(id));
      onInstalled(rec.id);
      onClose();
    } catch (e) {
      setErr(`添加模板失败：${(e as Error).message}`);
    } finally {
      setInstallingId(null);
    }
  };

  void Store;
  void X;
  return (
    <Dialog
      open={open}
      onOpenChange={(v) => { if (!v) onClose(); }}
      size="xl"
      title={`行业模板市场（共 ${total} 套）`}
      description="覆盖财务票据、进销存、物流标签、生产制造、医疗检验、人力行政与公文单据等常见场景。"
      bodyClassName="!p-0 flex flex-col max-h-[78vh] overflow-hidden"
    >
      <div className="flex flex-col flex-1 min-h-0 bg-canvas">
        <div className="bg-surface border-b border-line px-5 py-3 flex flex-wrap items-center justify-between gap-3">
          <div className="w-full sm:w-72">
            <Input
              size="sm"
              value={query}
              onChange={(e) => setQuery(e.target.value)}
              placeholder="搜索发票、送货单、公文、标签..."
              leadingIcon={<Search className="w-4 h-4" />}
              clearable
              onClear={() => setQuery('')}
            />
          </div>
          <Segmented
            size="sm"
            value={mode}
            onValueChange={(v) => setMode(v as 'all' | 'grid' | 'form')}
            options={[
              { value: 'all', label: '全部' },
              { value: 'grid', label: '网格报表' },
              { value: 'form', label: '单据套打' },
            ]}
          />
        </div>

        {/* Category & Tag Filters */}
        <div className="bg-surface border-b border-line px-5 py-2.5 space-y-2">
          <div className="flex flex-wrap items-center gap-1.5">
            <button
              type="button"
              onClick={() => setCategory('全部')}
              className={`px-3 py-1 rounded-full text-xs font-medium transition-colors cursor-pointer ${
                category === '全部' ? 'bg-brand text-white' : 'bg-muted text-fg-secondary hover:text-fg'
              }`}
            >
              全部行业 ({total})
            </button>
            {categories.map((c) => (
              <button
                key={c.name}
                type="button"
                onClick={() => setCategory(c.name)}
                className={`px-3 py-1 rounded-full text-xs font-medium transition-colors cursor-pointer ${
                  category === c.name ? 'bg-brand text-white' : 'bg-muted text-fg-secondary hover:text-fg'
                }`}
              >
                {c.name} ({c.count})
              </button>
            ))}
          </div>
          <div className="flex flex-wrap items-center gap-1.5 text-[11px]">
            <span className="text-fg-muted mr-1">特性筛选：</span>
            {HOT_TAGS.map((tg) => (
              <button
                key={tg}
                type="button"
                onClick={() => setTag((cur) => (cur === tg ? '' : tg))}
                className={`px-2 py-0.5 rounded border transition-colors cursor-pointer ${
                  tag === tg
                    ? 'bg-brand-soft border-brand-border text-brand font-semibold'
                    : 'bg-surface border-line text-fg-muted hover:border-brand-border'
                }`}
              >
                #{tg}
              </button>
            ))}
            {tag && (
              <button
                type="button"
                onClick={() => setTag('')}
                className="text-indigo-600 hover:underline ml-1 cursor-pointer"
              >
                清除标签
              </button>
            )}
          </div>
        </div>

        {/* Template Grid */}
        <div className="flex-1 overflow-y-auto p-5">
          {err && (
            <div className="mb-4 p-3 rounded-xl bg-rose-50 border border-rose-200 text-rose-700 text-xs font-medium">{err}</div>
          )}
          {loading && items.length === 0 ? (
            <div className="flex items-center justify-center py-24 text-slate-400 gap-2 text-sm">
              <Loader2 className="w-5 h-5 animate-spin" /> 正在加载模板市场...
            </div>
          ) : items.length === 0 ? (
            <div className="text-center py-24 text-slate-400 text-sm">
              未找到匹配模板，可尝试切换分类或通过 AI 助手生成专属模板。
            </div>
          ) : (
            <div className="grid grid-cols-1 sm:grid-cols-2 lg:grid-cols-3 xl:grid-cols-4 gap-4">
              {items.map((it) => (
                <div
                  key={it.id}
                  className="group bg-white rounded-xl border border-slate-200 hover:border-indigo-400 hover:shadow-lg transition-all flex flex-col overflow-hidden"
                >
                  <div className="relative h-44 bg-slate-100/90 border-b border-slate-100 p-3 flex items-center justify-center overflow-hidden">
                    <img
                      src={`/api/v1/marketplace/${it.id}/preview.svg`}
                      alt={it.name}
                      loading="lazy"
                      className="max-h-full max-w-full object-contain bg-white shadow-sm border border-slate-200/80 group-hover:scale-[1.03] transition-transform"
                    />
                    <span
                      className={`absolute top-2 left-2 text-[10px] font-semibold px-2 py-0.5 rounded-full shadow-2xs flex items-center gap-1 ${
                        it.mode === 'grid'
                          ? 'bg-indigo-600/90 text-white'
                          : 'bg-slate-700/90 text-white'
                      }`}
                    >
                      {it.mode === 'grid' ? <FileSpreadsheet className="w-2.5 h-2.5" /> : <LayoutGrid className="w-2.5 h-2.5" />}
                      {it.mode === 'grid' ? '网格报表' : '单据套打'}
                    </span>
                    {it.featured && (
                      <span className="absolute top-2 right-2 text-[10px] font-semibold px-1.5 py-0.5 rounded bg-indigo-600 text-white flex items-center gap-0.5">
                        <Sparkles className="w-2.5 h-2.5" /> 精选
                      </span>
                    )}
                  </div>

                  {/* Card Body */}
                  <div className="p-3.5 flex-1 flex flex-col">
                    <div className="flex items-center justify-between gap-1 text-[10px] text-slate-400 mb-1">
                      <span className="font-medium text-indigo-600">{it.category}</span>
                      <span className="font-mono">{it.sizeLabel}</span>
                    </div>
                    <h3 className="text-xs font-bold text-slate-900 line-clamp-1">{it.name}</h3>
                    <p className="text-[11px] text-slate-500 line-clamp-2 mt-1 leading-relaxed flex-1">
                      {it.description}
                    </p>
                    <div className="flex flex-wrap gap-1 mt-2">
                      {it.tags.slice(0, 3).map((tg) => (
                        <span key={tg} className="text-[10px] px-1.5 py-0.5 rounded bg-slate-100 text-slate-600">
                          {tg}
                        </span>
                      ))}
                    </div>

                    <div className="mt-3 pt-2.5 border-t border-slate-100 flex items-center gap-1.5">
                      <a
                        href={`/api/v1/marketplace/${it.id}/preview.pdf`}
                        target="_blank"
                        rel="noreferrer"
                        className="flex-1 py-1.5 rounded-lg border border-slate-200 hover:bg-slate-50 text-slate-700 text-[11px] font-medium flex items-center justify-center gap-1"
                      >
                        <ExternalLink className="w-3 h-3" /> 预览 PDF
                      </a>
                      <button
                        type="button"
                        disabled={installingId === it.id}
                        onClick={() => handleInstall(it.id)}
                        className="flex-1 py-1.5 rounded-lg bg-indigo-600 hover:bg-indigo-700 text-white text-[11px] font-semibold flex items-center justify-center gap-1 disabled:opacity-50 cursor-pointer"
                      >
                        {installingId === it.id ? (
                          <Loader2 className="w-3 h-3 animate-spin" />
                        ) : installedIds.has(it.id) ? (
                          <Check className="w-3 h-3" />
                        ) : (
                          <Plus className="w-3 h-3" />
                        )}
                        添加使用
                      </button>
                    </div>
                  </div>
                </div>
              ))}
            </div>
          )}
        </div>
      </div>
    </Dialog>
  );
};
