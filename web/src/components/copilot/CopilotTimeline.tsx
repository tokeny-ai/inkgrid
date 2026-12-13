import React, { useEffect, useState } from 'react';
import { createPortal } from 'react-dom';
import {
  AlertTriangle,
  BookOpen,
  Brain,
  Check,
  ChevronRight,
  Coins,
  Copy,
  Database,
  ExternalLink,
  Eye,
  FileSearch,
  GitBranch,
  KeyRound,
  Layers,
  Loader2,
  Minimize2,
  PencilLine,
  RefreshCw,
  RotateCcw,
  ShieldCheck,
  Store,
  Terminal,
  Wrench,
  XCircle,
} from 'lucide-react';
import type { ChatTurn } from '../../lib/copilotSessions';
import type { CheckFinding, ProcessItem, TimelineBlock, ToolKind, UsageMeta } from '../../lib/copilotTimeline';

export const INSUFFICIENT_CREDITS = 'INSUFFICIENT_CREDITS';

// ---------------------------------------------------------------------------------------------
// Reply prose: headings, bullet / numbered lists, **bold** and `code`
// ---------------------------------------------------------------------------------------------

function renderInline(text: string, keyBase: string): React.ReactNode[] {
  const out: React.ReactNode[] = [];
  const re = /\*\*([^*\n]+)\*\*|`([^`\n]+)`/g;
  let last = 0;
  for (let m = re.exec(text); m; m = re.exec(text)) {
    if (m.index > last) out.push(text.slice(last, m.index));
    const key = `${keyBase}_${m.index}`;
    out.push(
      m[1] !== undefined ? (
        <strong key={key} className="font-semibold text-fg">
          {m[1]}
        </strong>
      ) : (
        <code key={key} className="rounded bg-muted px-1 py-px font-mono text-[11.5px] text-fg-secondary">
          {m[2]}
        </code>
      ),
    );
    last = re.lastIndex;
  }
  if (last < text.length) out.push(text.slice(last));
  return out;
}

const LIST_RE = /^\s*(?:([-*•])|(\d+)[.)、])\s+(.*)$/;

export function AgentProse({ text }: { text: string }) {
  const lines = text.split('\n');
  return (
    <>
      {lines.map((line, i) => {
        const key = `l${i}`;
        // List items are blocks: a newline right before one would show as an empty line.
        const nl = i < lines.length - 1 && !LIST_RE.test(lines[i + 1]) ? '\n' : '';
        const heading = /^#{1,6}\s+(.*)$/.exec(line);
        if (heading) {
          return (
            <span key={key} className="font-semibold text-fg">
              {renderInline(heading[1], key)}
              {nl}
            </span>
          );
        }
        const item = LIST_RE.exec(line);
        if (item) {
          return (
            <span key={key} className="block pl-4 -indent-3">
              <span className="text-slate-400">{item[1] ? '• ' : `${item[2]}. `}</span>
              {renderInline(item[3], key)}
            </span>
          );
        }
        return (
          <React.Fragment key={key}>
            {renderInline(line, key)}
            {nl}
          </React.Fragment>
        );
      })}
    </>
  );
}

// ---------------------------------------------------------------------------------------------
// Formatting
// ---------------------------------------------------------------------------------------------

function formatDuration(ms?: number): string {
  if (typeof ms !== 'number' || !Number.isFinite(ms) || ms <= 0) return '';
  return ms >= 1000 ? `${(ms / 1000).toFixed(1)}s` : `${Math.round(ms)}ms`;
}

function formatUsage(usage?: UsageMeta): string {
  if (!usage) return '';
  const parts: string[] = [];
  if (usage.model) parts.push(usage.model);
  if (typeof usage.totalTokens === 'number' && usage.totalTokens > 0) parts.push(`${usage.totalTokens.toLocaleString()} tok`);
  const dur = formatDuration(usage.elapsedMs);
  if (dur) parts.push(dur);
  return parts.join(' · ');
}

function formatHHMM(ts: number): string {
  const d = new Date(ts);
  return `${String(d.getHours()).padStart(2, '0')}:${String(d.getMinutes()).padStart(2, '0')}`;
}

const LiveClock: React.FC<{ startedAt?: number }> = ({ startedAt }) => {
  const [now, setNow] = useState(() => Date.now());
  useEffect(() => {
    const id = window.setInterval(() => setNow(Date.now()), 500);
    return () => window.clearInterval(id);
  }, []);
  return <span className="tabular-nums">{Math.max(0, Math.floor((now - (startedAt ?? now)) / 1000))}s</span>;
};

// ---------------------------------------------------------------------------------------------
// Process rows
// ---------------------------------------------------------------------------------------------

const TOOL_ICONS: Record<ToolKind, React.ComponentType<{ className?: string }>> = {
  skill: BookOpen,
  script: Terminal,
  read: FileSearch,
  edit: PencilLine,
  check: ShieldCheck,
  view: Eye,
  data: Database,
  market: Store,
  tool: Wrench,
};

const SEVERITY_CLS: Record<string, string> = {
  error: 'bg-rose-500',
  warning: 'bg-amber-500',
  info: 'bg-slate-300',
};

function FindingList({ findings }: { findings: CheckFinding[] }) {
  return (
    <ul className="space-y-1">
      {findings.map((f, idx) => (
        <li key={`${f.code}_${idx}`} className="flex items-start gap-1.5 leading-snug">
          <span className={`mt-[5px] h-1.5 w-1.5 shrink-0 rounded-full ${SEVERITY_CLS[f.severity] ?? 'bg-slate-300'}`} />
          <span className="min-w-0 text-slate-700">
            {f.message}
            {f.refs && f.refs.length > 0 && (
              <span className="ml-1 font-mono text-[10px] text-slate-400">{f.refs.slice(0, 6).join(' ')}</span>
            )}
          </span>
        </li>
      ))}
    </ul>
  );
}

const ProcessRow: React.FC<{ item: ProcessItem; onPreview: (url: string) => void }> = ({ item, onPreview }) => {
  const isThinking = item.kind === 'thinking';
  const findings = item.findings?.filter((f) => f.severity !== 'info') ?? [];
  const hasBody =
    Boolean(item.bodyText && item.bodyText.trim()) ||
    (isThinking && item.status === 'running') ||
    Boolean(item.chips && item.chips.length > 1) ||
    Boolean(item.issues && item.issues.length > 0) ||
    findings.length > 0;
  const [open, setOpen] = useState(false);

  let icon: React.ReactNode;
  if (item.status === 'running') {
    icon = <Loader2 className={`h-3 w-3 shrink-0 animate-spin ${isThinking ? 'text-violet-500' : 'text-indigo-600'}`} />;
  } else if (isThinking) {
    icon = <Brain className="h-3 w-3 shrink-0 text-violet-500" />;
  } else if (item.kind === 'notice' || item.status === 'warning' || item.status === 'error') {
    icon = <AlertTriangle className="h-3 w-3 shrink-0 text-amber-500" />;
  } else if (item.kind === 'template_step') {
    icon = <Layers className="h-3 w-3 shrink-0 text-indigo-600" />;
  } else if (item.kind === 'verify') {
    icon = <ShieldCheck className="h-3 w-3 shrink-0 text-emerald-600" />;
  } else if (item.kind === 'compact') {
    icon = <Minimize2 className="h-3 w-3 shrink-0 text-slate-400" />;
  } else {
    const Icon = TOOL_ICONS[item.toolKind ?? 'tool'];
    icon = <Icon className="h-3 w-3 shrink-0 text-slate-400" />;
  }

  return (
    <div className="text-[11.5px]">
      <div
        onClick={hasBody ? () => setOpen((v) => !v) : undefined}
        className={`-mx-1.5 flex min-h-[24px] items-center gap-1.5 rounded-md px-1.5 py-0.5 transition-colors ${
          hasBody ? 'cursor-pointer hover:bg-slate-100/80' : ''
        }`}
      >
        {icon}
        <span className="min-w-0 flex-1 truncate text-slate-600">
          {isThinking ? (
            <span className="inline-flex items-center gap-1 font-medium text-slate-700">
              <span>{item.status === 'running' ? '思考中' : '已思考'}</span>
              <span className="font-mono text-[11px] text-slate-500">
                {item.status === 'running' ? <LiveClock startedAt={item.startedAt} /> : formatDuration(item.durationMs)}
              </span>
            </span>
          ) : (
            <>
              <span className="font-medium text-slate-700">{item.title}</span>
              {item.subtitle && <span className="ml-1.5 text-[11px] text-slate-400">{item.subtitle}</span>}
            </>
          )}
        </span>
        {typeof item.score === 'number' && (
          <span
            className={`shrink-0 rounded px-1.5 font-mono text-[10px] font-semibold ${
              item.passed === false ? 'bg-amber-50 text-amber-700' : 'bg-emerald-50 text-emerald-700'
            }`}
          >
            {item.score}/100{item.pages ? ` · ${item.pages}页` : ''}
          </span>
        )}
        {!isThinking && item.status !== 'running' && item.durationMs ? (
          <span className="shrink-0 font-mono text-[10px] text-slate-400">{formatDuration(item.durationMs)}</span>
        ) : null}
        {hasBody && (
          <ChevronRight className={`h-3 w-3 shrink-0 text-slate-400 transition-transform ${open ? 'rotate-90' : ''}`} />
        )}
      </div>

      {item.previews && item.previews.length > 0 && (
        <div className="mt-1 mb-1 flex flex-wrap gap-1.5 pl-[18px]">
          {item.previews.map((p) => {
            const src = p.thumbUrl ?? p.dataUrl;
            return src ? (
              <button
                key={p.page}
                type="button"
                title={`第 ${p.page} 页 · 点击放大`}
                onClick={() => onPreview(p.dataUrl ?? p.thumbUrl!)}
                className="relative h-20 overflow-hidden rounded-md border border-slate-200 bg-white shadow-xs cursor-zoom-in"
              >
                <img src={src} alt={`第 ${p.page} 页预览`} className="h-full w-auto object-contain" />
                <span className="absolute right-0.5 bottom-0.5 rounded bg-slate-900/60 px-1 text-[9px] text-white">
                  P{p.page}
                </span>
              </button>
            ) : (
              <span key={p.page} className="text-[10.5px] text-slate-400">
                已查看第 {p.page} 页
              </span>
            );
          })}
        </div>
      )}

      {hasBody && open && (
        <div className="mt-1 mb-1.5 cursor-text select-text space-y-1.5 rounded-lg border border-line bg-canvas px-2.5 py-2 text-[11px] text-fg-secondary">
          {item.bodyText ? (
            <p className="max-h-[240px] overflow-y-auto whitespace-pre-wrap break-words leading-relaxed text-fg-secondary">
              {item.bodyText}
            </p>
          ) : isThinking && item.status === 'running' ? (
            <p className="text-fg-muted">正在等待模型输出思考过程...</p>
          ) : null}
          {item.chips && item.chips.length > 1 && (
            <div className="flex flex-wrap gap-1">
              {item.chips.map((label, idx) => (
                <span
                  key={`${label}_${idx}`}
                  className="inline-flex items-center rounded-md border border-line bg-surface px-1.5 py-0.5 text-[10.5px] font-medium text-fg-secondary"
                >
                  {label}
                </span>
              ))}
            </div>
          )}
          {findings.length > 0 && <FindingList findings={findings} />}
          {findings.length === 0 && item.issues && item.issues.length > 0 && (
            <ul className="space-y-1 text-[10.5px] text-amber-800">
              {item.issues.map((issue, idx) => (
                <li key={idx} className="flex items-start gap-1 leading-snug">
                  <span className="mt-0.5 shrink-0 text-amber-500">•</span>
                  <span>{issue}</span>
                </li>
              ))}
            </ul>
          )}
        </div>
      )}
    </div>
  );
};

// ---------------------------------------------------------------------------------------------
// Conversation
// ---------------------------------------------------------------------------------------------

type Segment = { kind: 'text'; id: string; text: string } | { kind: 'group'; id: string; items: ProcessItem[] };

function groupBlocks(blocks: TimelineBlock[]): Segment[] {
  const out: Segment[] = [];
  for (const b of blocks) {
    if (b.kind === 'text') {
      out.push({ kind: 'text', id: b.id, text: b.text });
      continue;
    }
    const prev = out[out.length - 1];
    if (prev && prev.kind === 'group') prev.items.push(b.item);
    else out.push({ kind: 'group', id: b.id, items: [b.item] });
  }
  return out;
}

export interface CopilotTurnListProps {
  turns: ChatTurn[];
  liveHeadline: string;
  managed: boolean;
  rechargeUrl: string;
  canRevert: (turnId: string) => boolean;
  /** Resends a user message with the images it carried. */
  onRetry: (userTurn: ChatTurn) => void;
  onBranch: (turnId: string) => void;
  onRevert: (turnId: string) => void;
  onOpenSettings: () => void;
  onRefreshQuota?: () => void;
}

export const CopilotTurnList: React.FC<CopilotTurnListProps> = ({
  turns,
  liveHeadline,
  managed,
  rechargeUrl,
  canRevert,
  onRetry,
  onBranch,
  onRevert,
  onOpenSettings,
  onRefreshQuota,
}) => {
  const [copiedId, setCopiedId] = useState<string | null>(null);
  const [previewUrl, setPreviewUrl] = useState<string | null>(null);

  useEffect(() => {
    if (!previewUrl) return;
    // Capture phase: Escape closes the preview without also stopping a running agent.
    const onKeyDown = (e: KeyboardEvent) => {
      if (e.key !== 'Escape') return;
      e.preventDefault();
      e.stopPropagation();
      setPreviewUrl(null);
    };
    window.addEventListener('keydown', onKeyDown, true);
    return () => window.removeEventListener('keydown', onKeyDown, true);
  }, [previewUrl]);

  const copyText = async (id: string, text: string) => {
    try {
      await navigator.clipboard?.writeText(text);
      setCopiedId(id);
      window.setTimeout(() => setCopiedId((cur) => (cur === id ? null : cur)), 1500);
    } catch {
      // Clipboard permission denied.
    }
  };

  const precedingUser = (idx: number): ChatTurn | undefined => {
    for (let i = idx - 1; i >= 0; i--) if (turns[i].role === 'user') return turns[i];
    return undefined;
  };

  return (
    <div className="space-y-4">
      {turns.map((turn, idx) => {
        if (turn.role === 'user') {
          return (
            <div key={turn.id} className="group flex flex-col items-end">
              {turn.images && turn.images.length > 0 && (
                <div className="mb-1 flex max-w-[88%] flex-wrap justify-end gap-1.5">
                  {turn.images.map((img, imgIdx) => (
                    <button
                      key={imgIdx}
                      type="button"
                      title="查看大图"
                      onClick={() => setPreviewUrl(img.dataUrl ?? img.thumbUrl)}
                      className="h-14 w-14 overflow-hidden rounded-lg border border-slate-200 bg-white cursor-zoom-in"
                    >
                      <img src={img.thumbUrl} alt={`附图 ${imgIdx + 1}`} className="h-full w-full object-cover" />
                    </button>
                  ))}
                </div>
              )}
              <div className="max-w-[88%] whitespace-pre-wrap break-words rounded-2xl rounded-tr-sm bg-[var(--tk-brand)] px-3.5 py-2 text-[12.5px] leading-relaxed text-white">
                {turn.text}
              </div>
              <div className="mt-1 flex items-center gap-2 px-1 opacity-0 transition-opacity group-hover:opacity-100">
                <button
                  type="button"
                  onClick={() => void copyText(turn.id, turn.text)}
                  className="inline-flex items-center gap-0.5 text-[10.5px] text-slate-400 hover:text-slate-700 cursor-pointer"
                >
                  {copiedId === turn.id ? <Check className="h-2.5 w-2.5 text-emerald-600" /> : <Copy className="h-2.5 w-2.5" />}
                  <span>复制</span>
                </button>
                <button
                  type="button"
                  onClick={() => onRetry(turn)}
                  className="inline-flex items-center gap-0.5 text-[10.5px] text-slate-400 hover:text-slate-700 cursor-pointer"
                >
                  <RefreshCw className="h-2.5 w-2.5" />
                  <span>重新发送</span>
                </button>
                <button
                  type="button"
                  title="从这里分出一个新对话"
                  onClick={() => onBranch(turn.id)}
                  className="inline-flex items-center gap-0.5 text-[10.5px] text-slate-400 hover:text-indigo-600 cursor-pointer"
                >
                  <GitBranch className="h-2.5 w-2.5" />
                  <span>分支</span>
                </button>
                <span className="font-mono text-[10px] text-slate-300">{formatHHMM(turn.timestamp)}</span>
              </div>
            </div>
          );
        }

        const isStreaming = turn.status === 'streaming';
        const segments = groupBlocks(turn.blocks ?? []);
        const hasRunning = (turn.blocks ?? []).some((b) => b.kind === 'process' && b.item.status === 'running');
        const lastSeg = segments[segments.length - 1];
        const userTurn = precedingUser(idx);
        const usage = formatUsage(turn.usage);
        const noCredits = turn.errorCode === INSUFFICIENT_CREDITS;

        return (
          <div key={turn.id} className="group py-0.5">
            {segments.length === 0 && isStreaming && (
              <div className="inline-flex items-center gap-1.5 py-0.5 text-[11.5px] font-medium text-slate-500">
                <Loader2 className="h-3.5 w-3.5 shrink-0 animate-spin text-violet-500" />
                <span className="truncate">{liveHeadline || '正在连接模型...'}</span>
                <span className="font-mono text-[11px] text-slate-400">
                  <LiveClock startedAt={turn.timestamp} />
                </span>
              </div>
            )}

            {segments.length > 0 && (
              <div className="space-y-2">
                {segments.map((seg, segIdx) => {
                  const isLast = segIdx === segments.length - 1;
                  if (seg.kind === 'text') {
                    if (!seg.text.trim() && !(isStreaming && isLast)) return null;
                    return (
                      <div key={seg.id} className="whitespace-pre-wrap break-words text-[12.5px] leading-[1.68] text-slate-800">
                        <AgentProse text={seg.text} />
                        {isStreaming && isLast && !hasRunning && (
                          <span className="ml-0.5 inline-block h-[13px] w-[2px] translate-y-[2px] animate-pulse rounded-full bg-indigo-600" />
                        )}
                      </div>
                    );
                  }
                  return (
                    <div key={seg.id} className="space-y-0.5 py-0.5 select-none">
                      {seg.items.map((item) => (
                        <ProcessRow key={item.id} item={item} onPreview={setPreviewUrl} />
                      ))}
                    </div>
                  );
                })}
                {isStreaming && !hasRunning && lastSeg?.kind === 'group' && (
                  <div className="inline-flex max-w-full items-center gap-1.5 text-[11.5px] text-slate-500">
                    <Loader2 className="h-3 w-3 shrink-0 animate-spin text-indigo-600" />
                    <span className="truncate">{liveHeadline || '正在继续...'}</span>
                  </div>
                )}
              </div>
            )}

            {turn.status === 'error' && (
              <div
                className={`mt-2 space-y-2 rounded-xl border px-3 py-2.5 text-[12px] ${
                  noCredits ? 'border-amber-200 bg-amber-50 text-amber-900' : 'border-rose-200/90 bg-rose-50/70 text-rose-800'
                }`}
              >
                <div className="flex items-start gap-1.5">
                  {noCredits ? (
                    <Coins className="mt-0.5 h-3.5 w-3.5 shrink-0 text-amber-500" />
                  ) : (
                    <XCircle className="mt-0.5 h-3.5 w-3.5 shrink-0 text-rose-600" />
                  )}
                  <div className="min-w-0 flex-1 leading-relaxed">{turn.text}</div>
                </div>
                <div className="flex flex-wrap items-center gap-1.5 pl-5">
                  {noCredits && (
                    <a
                      href={rechargeUrl}
                      target="_blank"
                      rel="noopener noreferrer"
                      className="inline-flex items-center gap-1 rounded-lg bg-[var(--tk-brand)] px-2.5 py-1 text-[11px] font-semibold text-white hover:bg-[var(--tk-brand-hover)]"
                    >
                      <span>去充值</span>
                      <ExternalLink className="h-3 w-3" />
                    </a>
                  )}
                  {noCredits && onRefreshQuota && (
                    <button
                      type="button"
                      onClick={onRefreshQuota}
                      className="inline-flex items-center gap-1 rounded-lg border border-amber-300/60 bg-surface px-2.5 py-1 text-[11px] font-medium text-amber-700 dark:text-amber-300 hover:bg-amber-500/10 cursor-pointer"
                    >
                      <RefreshCw className="h-3 w-3" />
                      <span>刷新积分</span>
                    </button>
                  )}
                  {userTurn && (
                    <button
                      type="button"
                      onClick={() => onRetry(userTurn)}
                      className={`inline-flex items-center gap-1 rounded-lg px-2.5 py-1 text-[11px] font-semibold cursor-pointer ${
                        noCredits
                          ? 'border border-amber-300/60 bg-surface text-amber-700 dark:text-amber-300 hover:bg-amber-500/10'
                          : 'bg-rose-600 text-white hover:bg-rose-500'
                      }`}
                    >
                      <RefreshCw className="h-3 w-3" />
                      <span>重试</span>
                    </button>
                  )}
                  {turn.changed && !turn.undone && canRevert(turn.id) && (
                    <button
                      type="button"
                      onClick={() => onRevert(turn.id)}
                      className="inline-flex items-center gap-1 rounded-lg border border-line bg-surface px-2.5 py-1 text-[11px] font-medium text-fg-secondary hover:border-line-strong hover:bg-muted hover:text-fg cursor-pointer"
                    >
                      <RotateCcw className="h-3 w-3" />
                      <span>撤销本次修改</span>
                    </button>
                  )}
                  {!managed && !noCredits && (
                    <button
                      type="button"
                      onClick={onOpenSettings}
                      className="inline-flex items-center gap-1 rounded-lg border border-line bg-surface px-2.5 py-1 text-[11px] font-medium text-fg-secondary hover:border-brand hover:text-brand cursor-pointer"
                    >
                      <KeyRound className="h-3 w-3" />
                      <span>检查模型配置</span>
                    </button>
                  )}
                  {turn.errorCode && !noCredits && (
                    <span className="ml-auto font-mono text-[10px] text-rose-400">{turn.errorCode}</span>
                  )}
                </div>
              </div>
            )}

            {turn.status !== 'error' && turn.text && segments.length === 0 && !isStreaming && (
              <div className="whitespace-pre-wrap break-words text-[12.5px] leading-[1.68] text-fg">
                <AgentProse text={turn.text} />
              </div>
            )}

            {!isStreaming && turn.status !== 'error' && (
              <div className="mt-2 flex flex-wrap items-center justify-between gap-2">
                <div className="flex flex-wrap items-center gap-1.5">
                  {turn.check && (
                    <span
                      className={`inline-flex items-center gap-1 rounded-md px-1.5 py-0.5 font-mono text-[10px] font-semibold ${
                        turn.check.passed ? 'bg-emerald-50 text-emerald-700' : 'bg-amber-50 text-amber-700'
                      }`}
                    >
                      <ShieldCheck className="h-2.5 w-2.5" />
                      自检 {turn.check.score}/100 · {turn.check.pages} 页
                    </span>
                  )}
                  {turn.changed && !turn.undone && canRevert(turn.id) && (
                    <button
                      type="button"
                      onClick={() => onRevert(turn.id)}
                      className="inline-flex items-center gap-1 rounded-md border border-slate-200 bg-white px-2 py-0.5 text-[10.5px] font-medium text-slate-600 transition-colors hover:border-slate-300 hover:bg-slate-50 hover:text-slate-900 cursor-pointer"
                    >
                      <RotateCcw className="h-2.5 w-2.5" />
                      <span>撤销本次修改</span>
                    </button>
                  )}
                  {turn.undone && <span className="text-[10.5px] text-slate-400">已撤销本次修改</span>}
                </div>
                <div className="flex items-center gap-2 text-[10.5px] text-slate-400">
                  {usage && <span className="font-mono text-[10px]">{usage}</span>}
                  {turn.text && (
                    <button
                      type="button"
                      title="复制回复"
                      onClick={() => void copyText(turn.id, turn.text)}
                      className="opacity-0 transition-opacity hover:text-slate-700 group-hover:opacity-100 cursor-pointer"
                    >
                      {copiedId === turn.id ? <Check className="h-3 w-3 text-emerald-600" /> : <Copy className="h-3 w-3" />}
                    </button>
                  )}
                </div>
              </div>
            )}
          </div>
        );
      })}
      {/* Portaled: the floating panel would otherwise clip a fixed overlay. */}
      {previewUrl &&
        createPortal(
          <div
            role="dialog"
            aria-label="图片预览"
            onClick={() => setPreviewUrl(null)}
            className="fixed inset-0 z-[100] flex items-center justify-center bg-slate-900/70 p-6 cursor-zoom-out"
          >
            <img src={previewUrl} alt="图片预览" className="max-h-full max-w-full rounded-lg bg-white shadow-xl" />
          </div>,
          document.body,
        )}
    </div>
  );
};
