import React, { useEffect, useRef, useState } from 'react';
import {
  CheckCircle2,
  Database,
  Play,
  Plus,
  ShieldAlert,
  Table,
  Trash2,
  X,
} from 'lucide-react';
import { api } from '../api';
import { Button, ConfirmDialog, Dialog, Input, Select } from '@tokeny/ui';

interface DSItem {
  id: string;
  name: string;
  type: string;
  settings: Record<string, unknown>;
}

interface Props {
  open: boolean;
  onClose: () => void;
  saasMode?: boolean;
}

export const DatasourceModal: React.FC<Props> = ({ open, onClose, saasMode = false }) => {
  const [list, setList] = useState<DSItem[]>([]);
  const [selected, setSelected] = useState<DSItem | null>(null);
  const [tables, setTables] = useState<{ name: string; columns: { name: string; type: string }[] }[]>([]);
  const [sql, setSql] = useState('SELECT * FROM purchase_orders ORDER BY order_date DESC LIMIT 20');
  const [rows, setRows] = useState<Record<string, unknown>[]>([]);
  const [msg, setMsg] = useState<{ ok: boolean; text: string } | null>(null);
  const [adding, setAdding] = useState(false);
  const [newName, setNewName] = useState('');
  const [newType, setNewType] = useState<'sqlite' | 'mysql' | 'postgres' | 'http'>('postgres');
  const [newDsn, setNewDsn] = useState('');
  const [pendingDelete, setPendingDelete] = useState<DSItem | null>(null);

  // Async handlers read the current selection through refs; closures would see a stale one.
  const selectedIdRef = useRef<string | null>(null);
  const selectSeq = useRef(0);

  const selectDS = async (ds: DSItem | null) => {
    const seq = ++selectSeq.current;
    selectedIdRef.current = ds?.id ?? null;
    setSelected(ds);
    setMsg(null);
    setRows([]);
    setTables([]);
    if (!ds) return;
    try {
      const info = await api.introspectDatasource(ds.id);
      if (seq !== selectSeq.current) return; // the user picked another datasource meanwhile
      setTables(info.tables || []);
      if (info.tables?.[0]) {
        setSql(`SELECT * FROM ${info.tables[0].name} LIMIT 20`);
      }
    } catch {
      // introspection is optional (HTTP sources have no schema)
    }
  };

  /** Reloads the list, keeping `preferId` (default: the current selection) selected when it still exists. */
  const refresh = async (preferId?: string) => {
    let items: DSItem[];
    try {
      items = await api.listDatasources();
    } catch (e) {
      setList([]);
      selectDS(null);
      setMsg({ ok: false, text: `加载数据源失败：${(e as Error).message}` });
      return;
    }
    setList(items);
    const wanted = preferId ?? selectedIdRef.current;
    const next = items.find((x) => x.id === wanted) || items[0] || null;
    if ((next?.id ?? null) !== selectedIdRef.current) selectDS(next);
  };

  useEffect(() => {
    if (open) {
      if (saasMode && newType === 'sqlite') {
        setNewType('postgres');
      }
      refresh();
    }
  }, [open, saasMode]);

  if (!open) return null;

  const handleTest = async () => {
    if (!selected) return;
    try {
      await api.testDatasource(selected.id);
      setMsg({ ok: true, text: `数据源「${selected.name}」连通性正常` });
    } catch (e) {
      setMsg({ ok: false, text: (e as Error).message });
    }
  };

  const handleRunSQL = async () => {
    if (!selected) return;
    setMsg(null);
    try {
      const res = await api.previewDatasource(selected.id, sql);
      setRows(res.rows || []);
      setMsg({ ok: true, text: `查询完成，共返回 ${res.count} 条记录` });
    } catch (e) {
      setRows([]);
      setMsg({ ok: false, text: (e as Error).message });
    }
  };

  const handleCreate = async () => {
    if (!newName.trim() || !newDsn.trim()) return;
    const effectiveType = saasMode && newType === 'sqlite' ? 'postgres' : newType;
    const settings =
      effectiveType === 'http'
        ? { url: newDsn }
        : effectiveType === 'sqlite'
          ? { path: newDsn }
          : { dsn: newDsn };
    let created: { id: string };
    try {
      created = await api.saveDatasource(newName.trim(), effectiveType, settings);
    } catch (e) {
      setMsg({ ok: false, text: `保存连接失败：${(e as Error).message}` });
      return;
    }
    setAdding(false);
    setNewName('');
    setNewDsn('');
    await refresh(created.id);
  };

  const dsnPlaceholder =
    newType === 'http'
      ? 'https://api.example.com/data'
      : newType === 'sqlite' && !saasMode
        ? 'SQLite 文件路径'
        : newType === 'mysql'
          ? 'user:pass@tcp(host:3306)/dbname'
          : 'postgres://user:pass@host:5432/dbname';

  void X;
  return (
    <Dialog
      open={open}
      onOpenChange={(v) => { if (!v) onClose(); }}
      size="xl"
      title="数据源管理"
      description="管理报表取数连接并在线预览只读查询结果。"
      bodyClassName="!p-0 flex flex-col h-[72vh] overflow-hidden"
    >
      <div className="flex flex-1 min-h-0 overflow-hidden text-xs bg-surface text-fg">
          {/* Left DS List */}
          <div className="w-64 shrink-0 border-r border-slate-200 p-3 flex flex-col gap-2 bg-slate-50/70 overflow-y-auto">
            <Button
              size="sm"
              variant="primary"
              className="w-full"
              leadingIcon={<Plus className="w-3.5 h-3.5" />}
              onClick={() => setAdding((v) => !v)}
            >
              新增数据源连接
            </Button>

            {adding && (
              <div className="p-2.5 rounded-xl bg-surface border border-brand-border space-y-2">
                <Input
                  size="sm"
                  value={newName}
                  onChange={(e) => setNewName(e.target.value)}
                  placeholder="连接名称（如：订单业务库）"
                />
                <Select
                  size="sm"
                  value={saasMode && newType === 'sqlite' ? 'postgres' : newType}
                  onValueChange={(v) => setNewType(v as typeof newType)}
                  options={[
                    { value: 'postgres', label: 'PostgreSQL' },
                    { value: 'mysql', label: 'MySQL' },
                    ...(!saasMode ? [{ value: 'sqlite', label: 'SQLite' }] : []),
                    { value: 'http', label: 'HTTP REST 接口' },
                  ]}
                />
                <Input
                  size="sm"
                  value={newDsn}
                  onChange={(e) => setNewDsn(e.target.value)}
                  placeholder={dsnPlaceholder}
                  className="font-mono text-[11px]"
                />
                <Button size="sm" variant="primary" className="w-full" onClick={handleCreate}>
                  保存连接
                </Button>
              </div>
            )}

            {list.map((ds) => (
              <div
                key={ds.id}
                onClick={() => selectDS(ds)}
                className={`p-2.5 rounded-xl border cursor-pointer flex items-center justify-between transition-colors ${
                  selected?.id === ds.id
                    ? 'bg-indigo-50 border-indigo-300'
                    : 'bg-white border-slate-200 hover:border-slate-300'
                }`}
              >
                <div className="min-w-0">
                  <div className="font-semibold text-slate-800 truncate">{ds.name}</div>
                  <div className="text-[10px] text-slate-400 uppercase font-mono">{ds.type} · {ds.id}</div>
                </div>
                {ds.id !== 'ds_demo_erp' && (
                  <button
                    type="button"
                    onClick={(e) => {
                      e.stopPropagation();
                      setPendingDelete(ds);
                    }}
                    className="text-slate-400 hover:text-rose-600 cursor-pointer"
                  >
                    <Trash2 className="w-3.5 h-3.5" />
                  </button>
                )}
              </div>
            ))}
          </div>

          {/* Right Inspector & Read-Only SQL Preview */}
          <div className="flex-1 flex flex-col p-4 gap-3 overflow-y-auto">
            {selected ? (
              <>
                <div className="flex items-center justify-between">
                  <div>
                    <div className="font-bold text-slate-900 text-sm">{selected.name}</div>
                    <div className="text-[11px] text-slate-500">仅允许只读查询语句（自动拒绝写入或结构变更操作）</div>
                  </div>
                  <Button size="sm" variant="secondary" onClick={handleTest}>
                    测试连通性
                  </Button>
                </div>

                {tables.length > 0 && (
                  <div className="flex flex-wrap gap-2">
                    {tables.map((t) => (
                      <button
                        key={t.name}
                        type="button"
                        onClick={() => setSql(`SELECT ${t.columns.map((c) => c.name).join(', ')} FROM ${t.name} LIMIT 20`)}
                        className="px-2.5 py-1 rounded-lg bg-slate-100 hover:bg-indigo-50 hover:text-indigo-700 border border-slate-200 flex items-center gap-1.5 cursor-pointer"
                      >
                        <Table className="w-3 h-3 text-indigo-500" />
                        <span className="font-mono font-semibold">{t.name}</span>
                        <span className="text-[10px] text-slate-400">({t.columns.length}列)</span>
                      </button>
                    ))}
                  </div>
                )}

                <div className="space-y-1.5">
                  <div className="flex items-center justify-between">
                    <span className="font-semibold text-slate-700">只读查询预览（支持 `:paramName` 参数占位）</span>
                    <Button size="sm" variant="primary" leadingIcon={<Play className="w-3 h-3" />} onClick={handleRunSQL}>
                      执行查询
                    </Button>
                  </div>
                  <textarea
                    rows={3}
                    value={sql}
                    onChange={(e) => setSql(e.target.value)}
                    className="w-full rounded-xl border border-slate-200 p-2.5 font-mono text-xs bg-slate-950 text-emerald-300"
                  />
                </div>

                {msg && (
                  <div className={`p-2.5 rounded-xl flex items-center gap-2 ${msg.ok ? 'bg-emerald-50 text-emerald-800 border border-emerald-200' : 'bg-rose-50 text-rose-700 border border-rose-200'}`}>
                    {msg.ok ? <CheckCircle2 className="w-4 h-4 shrink-0" /> : <ShieldAlert className="w-4 h-4 shrink-0" />}
                    <span>{msg.text}</span>
                  </div>
                )}

                {rows.length > 0 && (
                  <div className="border border-slate-200 rounded-xl overflow-auto flex-1">
                    <table className="w-full border-collapse text-left">
                      <thead className="bg-slate-100 sticky top-0">
                        <tr>
                          {Object.keys(rows[0]).map((col) => (
                            <th key={col} className="px-3 py-1.5 font-mono font-semibold text-slate-700 border-b border-slate-200">
                              {col}
                            </th>
                          ))}
                        </tr>
                      </thead>
                      <tbody>
                        {rows.map((r, ri) => (
                          <tr key={ri} className="border-b border-slate-100 hover:bg-slate-50">
                            {Object.keys(rows[0]).map((col) => (
                              <td key={col} className="px-3 py-1.5 font-mono text-slate-700 whitespace-nowrap">
                                {String(r[col] ?? '')}
                              </td>
                            ))}
                          </tr>
                        ))}
                      </tbody>
                    </table>
                  </div>
                )}
              </>
            ) : (
              <div className="flex-1 flex flex-col items-center justify-center gap-3 text-slate-400">
                {msg && !msg.ok && (
                  <div className="p-2.5 rounded-xl flex items-center gap-2 bg-rose-50 text-rose-700 border border-rose-200">
                    <ShieldAlert className="w-4 h-4 shrink-0" />
                    <span>{msg.text}</span>
                  </div>
                )}
                <span>请在左侧选择或新增数据源连接</span>
              </div>
            )}
          </div>
        </div>
      <ConfirmDialog
        open={!!pendingDelete}
        onClose={() => setPendingDelete(null)}
        title="确认删除数据源"
        message={pendingDelete ? `确定删除数据源「${pendingDelete.name}」吗？引用它的模板将无法取数。` : ''}
        confirmLabel="确认删除"
        danger
        onConfirm={async () => {
          if (!pendingDelete) return;
          const target = pendingDelete;
          setPendingDelete(null);
          try {
            await api.deleteDatasource(target.id);
          } catch (err) {
            setMsg({ ok: false, text: `删除失败：${(err as Error).message}` });
            return;
          }
          refresh();
        }}
      />
    </Dialog>
  );
};
