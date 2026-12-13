import React, { useEffect, useMemo, useRef, useState } from 'react';
import {
  ArrowUp,
  ClipboardCheck,
  Coins,
  Database,
  ExternalLink,
  FileImage,
  FileSpreadsheet,
  ImagePlus,
  MousePointerClick,
  Printer,
  Sigma,
  Square,
  Store,
  X,
} from 'lucide-react';
import { api, type AIAgentRequest, type AIModelOption, type AIQuota, type ApiError, type AuthConfig } from '../../api';
import type { Template } from '../../types';
import { DEFAULT_RECHARGE_URL, isInsufficientCreditsError } from '../../tokeny';
import {
  ACCEPTED_IMAGE_TYPES,
  MAX_MESSAGE_IMAGES,
  encodeImageAttachment,
  imagesForRetry,
  thumbnailFromDataUrl,
  type ComposerImage,
} from '../../lib/copilotImages';
import { loadByok, loadManagedModel, saveByok, saveManagedModel, type ByokConfig } from '../../lib/copilotPrefs';
import { readSSEStream } from '../../lib/copilotSSE';
import {
  activeSession,
  appendTurn,
  branchSession,
  clearSession,
  createSession,
  deleteSession,
  makeId,
  patchTurn,
  renameSession,
  switchSession,
  type ChatTurn,
} from '../../lib/copilotSessions';
import {
  blocksText,
  finalizeBlocks,
  initialRunState,
  reduceRunEvent,
  setPreviewThumb,
  type DonePayload,
  type RunEffect,
  type RunState,
} from '../../lib/copilotTimeline';
import { CopilotHeader } from './CopilotHeader';
import { CopilotModelSelect } from './CopilotModelSelect';
import { CopilotSettings } from './CopilotSettings';
import { CopilotTurnList, INSUFFICIENT_CREDITS } from './CopilotTimeline';
import { useCopilotSessions } from './useCopilotSessions';

/** Cells (A1 refs / ranges) or form elements selected in the designer. */
export interface CopilotSelection {
  cells?: string[];
  elements?: string[];
}

export interface CopilotPanelProps {
  /** Conversation storage scope: owner + template (see copilotScopeKey). */
  scopeKey: string;
  /** Scope whose conversations move into `scopeKey` when it changes to it (e.g. an official sample
   * saved as the user's own report keeps its conversation). */
  carryFromScopeKey?: string;
  template: Template | null;
  templateId: string;
  selection: CopilotSelection | null;
  authConfig: AuthConfig | null;
  aiQuota: AIQuota | null;
  onRefreshQuota: () => Promise<void> | void;
  /** Shows a template the agent committed; the first call of a run records one undo snapshot. */
  onApplyTemplate: (tpl: Template, runId: string) => void;
  /** Restores the template as it was before a run (撤销本次修改). */
  onRevertTemplate: (base: Template) => void;
  docked: boolean;
  showDockToggle?: boolean;
  onToggleDock: () => void;
  onClose: () => void;
  onStreamingChange: (streaming: boolean) => void;
}

/** The single in-flight agent run. */
interface ActiveRun {
  id: string;
  controller: AbortController;
  sessionId: string;
  turnId: string;
  scopeKey: string;
  /** Template before the run, for 撤销本次修改. */
  base: Template | null;
  applied: boolean;
  state: RunState;
  frame: number | null;
  done?: DonePayload;
  error?: { code?: string; message: string };
}

interface QueuedMessage {
  id: string;
  prompt: string;
  images: ComposerImage[];
}

interface RevertEntry {
  sessionId: string;
  scopeKey: string;
  base: Template;
}

const IMAGE_ONLY_PROMPT = '请识别图片中的单据或报表，在编辑器里还原成可编辑的模板，保持栏目、版式和比例。';
const NO_VISION_HINT = '当前模型不支持识图，请切换到支持图片的模型';
const NO_CREDITS_MESSAGE = '当前 Tokeny 账户可用积分不足，充值后即可继续使用 AI 助手。';

const QUICK_PROMPTS: ReadonlyArray<{
  label: string;
  prompt: string;
  icon: React.ComponentType<{ className?: string }>;
  needsImage?: boolean;
}> = [
  {
    label: '新建采购订单报表',
    icon: FileSpreadsheet,
    prompt:
      '新建一张采购订单报表：表头有订单号、供应商、下单日期；明细按行扩展（物料编码、名称、规格、数量、单价、金额）；表尾合计金额并显示人民币大写，A4 纵向。',
  },
  {
    label: '按图片还原单据',
    icon: FileImage,
    needsImage: true,
    prompt: '按图片还原这张单据：保持栏目、版式和比例，生成可编辑的模板，能绑定数据的栏位用字段代替。',
  },
  {
    label: '检查当前模板问题',
    icon: ClipboardCheck,
    prompt: '检查当前模板的问题（列宽是否超出纸张、公式与字段是否有误、分页与合计是否正确），说明发现的问题并修好。',
  },
  {
    label: '加分页小计与大写合计',
    icon: Sigma,
    prompt: '给明细表加上每页小计（承前页、过次页）和报表总计，总金额同时显示人民币大写。',
  },
  {
    label: '用数据源做汇总表',
    icon: Database,
    prompt: '看看工作空间里的数据源，挑一张合适的业务表做一张按月汇总的报表，并说明用了哪些字段。',
  },
  {
    label: '从行业模板起步',
    icon: Store,
    prompt: '在模板市场里找一个最接近我需求的行业模板作为起点，改成适合当前业务的样子。',
  },
  {
    label: '改为针式套打',
    icon: Printer,
    prompt: '把当前单据改成针式打印机套打：241×140mm 连续纸，元素按毫米对齐预印底版，并留出打印偏移调整。',
  },
];

const CELL_ACTIONS = ['把选中单元格设为千分位金额格式', '把选中区域改成按行扩展的明细', '解释选中单元格的公式和数据来源'];
const ELEMENT_ACTIONS = ['把选中元素对齐到同一基线', '把选中元素绑定到合适的数据字段', '调整选中元素的字号使文字不溢出'];

function formatRunError(err: unknown, run: ActiveRun): { message: string; code?: string } {
  const e = (err ?? {}) as ApiError;
  const code = run.error?.code ?? e.code;
  const message = run.error?.message ?? (err instanceof Error ? err.message : String(err));
  if (isInsufficientCreditsError(message, code, e.status)) return { code: INSUFFICIENT_CREDITS, message: NO_CREDITS_MESSAGE };
  if (err instanceof TypeError && !run.error) return { code, message: '无法连接 InkGrid 服务，请检查网络后重试。' };
  return { code, message: message || '智能体执行失败，请重试。' };
}

function describeSelection(sel: CopilotSelection, template: Template | null): string {
  if (sel.cells && sel.cells.length > 0) return `单元格 ${sel.cells.join('、')}`;
  const ids = sel.elements ?? [];
  if (ids.length === 1) {
    const el = template?.form?.elements.find((e) => e.id === ids[0]);
    if (el?.value) return `元素「${el.value.length > 12 ? `${el.value.slice(0, 12)}…` : el.value}」`;
    return `元素 ${ids[0]}`;
  }
  return `${ids.length} 个元素`;
}

export const CopilotPanel: React.FC<CopilotPanelProps> = (props) => {
  const { scopeKey, template, selection, authConfig, aiQuota, onRefreshQuota, docked, onToggleDock, onClose } = props;
  const managed = Boolean(authConfig?.managedAiOnly);
  const rechargeUrl = aiQuota?.rechargeUrl || authConfig?.rechargeUrl || DEFAULT_RECHARGE_URL;

  const { bucket, bucketKey, carriedFrom, update } = useCopilotSessions(scopeKey, props.carryFromScopeKey);
  const session = activeSession(bucket);

  const [prompt, setPrompt] = useState('');
  const [attachments, setAttachments] = useState<ComposerImage[]>([]);
  const [dragActive, setDragActive] = useState(false);
  const [busy, setBusy] = useState(false);
  const [headline, setHeadline] = useState('');
  const [notice, setNotice] = useState<string | null>(null);
  const [settingsOpen, setSettingsOpen] = useState(false);
  const [byok, setByok] = useState<ByokConfig>(loadByok);
  const [pendingAfterSetup, setPendingAfterSetup] = useState<{ prompt: string; images: ComposerImage[] } | null>(null);
  const [managedModel, setManagedModel] = useState(loadManagedModel);
  const [followUps, setFollowUps] = useState<QueuedMessage[]>([]);
  const [excludedSelection, setExcludedSelection] = useState('');

  const runRef = useRef<ActiveRun | null>(null);
  const revertRef = useRef(new Map<string, RevertEntry>());
  const followUpsRef = useRef<QueuedMessage[]>([]);
  const imageInputRef = useRef<HTMLInputElement>(null);
  const scrollRef = useRef<HTMLDivElement>(null);
  const stickToBottomRef = useRef(true);
  const noticeTimerRef = useRef<number | null>(null);

  // Async run code reads the latest props and scope through these.
  const propsRef = useRef(props);
  propsRef.current = props;
  const bucketRef = useRef(bucket);
  bucketRef.current = bucket;
  const scopeRef = useRef({ key: bucketKey, carriedFrom });
  scopeRef.current = { key: bucketKey, carriedFrom };

  const byokReady = Boolean(byok.apiKey && byok.baseUrl && byok.model);

  const managedModels = useMemo<AIModelOption[]>(() => {
    const list = (aiQuota?.models ?? [])
      .map((m) => (typeof m === 'string' ? { id: m } : m))
      .filter((m) => Boolean(m.id));
    return list.length > 0 ? list : [{ id: aiQuota?.defaultModel || authConfig?.defaultAiModel || 'deepseek-chat' }];
  }, [aiQuota, authConfig?.defaultAiModel]);
  const defaultModel = aiQuota?.defaultModel || authConfig?.defaultAiModel || '';
  const model = managedModels.some((m) => m.id === managedModel)
    ? managedModel
    : managedModels.some((m) => m.id === defaultModel)
      ? defaultModel
      : managedModels[0].id;
  const modelInfo = managedModels.find((m) => m.id === model);
  const modelRejectsImages = managed && modelInfo?.capabilities?.input_image === false;
  const points = aiQuota?.totalAvailablePoints;
  const depleted = managed && Boolean(aiQuota?.enabled) && typeof points === 'number' && points <= 0;

  const selectionKey = selection ? JSON.stringify(selection) : '';
  const hasSelection = Boolean(selection && ((selection.cells?.length ?? 0) > 0 || (selection.elements?.length ?? 0) > 0));
  const activeSelection = hasSelection && selectionKey !== excludedSelection ? selection : null;

  const showNotice = (text: string) => {
    setNotice(text);
    if (noticeTimerRef.current !== null) window.clearTimeout(noticeTimerRef.current);
    noticeTimerRef.current = window.setTimeout(() => setNotice(null), 3600);
  };

  const setFollowUpQueue = (next: QueuedMessage[]) => {
    followUpsRef.current = next;
    setFollowUps(next);
  };

  /** Moves queued messages back into the composer (ahead of any draft). */
  const restoreFollowUps = () => {
    const queued = followUpsRef.current;
    if (queued.length === 0) return;
    setFollowUpQueue([]);
    const restored = queued.map((q) => q.prompt).join('\n\n');
    setPrompt((cur) => (cur.trim() ? `${restored}\n\n${cur}` : restored));
    const images = queued.flatMap((q) => q.images);
    if (images.length > 0) setAttachments((cur) => [...images, ...cur].slice(0, MAX_MESSAGE_IMAGES));
  };

  const refreshQuota = async () => {
    await onRefreshQuota();
  };

  // ------------------------------------------------------------------------------------------
  // Run lifecycle
  // ------------------------------------------------------------------------------------------

  const inScope = (run: ActiveRun) => run.scopeKey === scopeRef.current.key || run.scopeKey === scopeRef.current.carriedFrom;

  const flushRun = (run: ActiveRun) => {
    if (run.frame !== null) {
      cancelAnimationFrame(run.frame);
      run.frame = null;
    }
    const { blocks } = run.state;
    update((b) => patchTurn(b, run.sessionId, run.turnId, (t) => ({ ...t, blocks })));
    setHeadline(run.state.headline);
  };

  // At most one transcript write per animation frame, so token deltas do not re-render per token.
  const scheduleFlush = (run: ActiveRun) => {
    if (run.frame !== null) return;
    run.frame = requestAnimationFrame(() => {
      run.frame = null;
      if (runRef.current === run) flushRun(run);
    });
  };

  const releaseRun = (run: ActiveRun) => {
    if (run.frame !== null) cancelAnimationFrame(run.frame);
    run.frame = null;
    runRef.current = null;
    setBusy(false);
    setHeadline('');
    propsRef.current.onStreamingChange(false);
    if (managed) void propsRef.current.onRefreshQuota();
  };

  const handleEffect = (run: ActiveRun, effect: RunEffect) => {
    switch (effect.type) {
      case 'template_step':
        if (!inScope(run)) return;
        if (!run.applied) {
          run.applied = true;
          if (run.base) {
            revertRef.current.set(run.turnId, { sessionId: run.sessionId, scopeKey: run.scopeKey, base: run.base });
          }
        }
        propsRef.current.onApplyTemplate(effect.template, run.id);
        return;
      case 'preview':
        void thumbnailFromDataUrl(effect.dataUrl)
          .then((thumb) => {
            if (runRef.current === run) {
              run.state = { ...run.state, blocks: setPreviewThumb(run.state.blocks, effect.rowId, effect.page, thumb)! };
              scheduleFlush(run);
            } else {
              update((b) =>
                patchTurn(b, run.sessionId, run.turnId, (t) => ({
                  ...t,
                  blocks: setPreviewThumb(t.blocks, effect.rowId, effect.page, thumb),
                })),
              );
            }
          })
          .catch(() => {});
        return;
      case 'done':
        run.done = effect.payload;
        return;
      case 'error':
        run.error = { code: effect.code, message: effect.message };
    }
  };

  /**
   * Stops the active run right away and leaves the transcript consistent: partial text and steps
   * stay, running steps close, the turn is marked aborted. Committed template steps stay applied
   * (the turn offers 撤销本次修改).
   */
  const abortRun = (reason: 'user' | 'scope' | 'unmount') => {
    const run = runRef.current;
    if (!run) return;
    run.controller.abort();
    if (reason !== 'unmount') {
      const note = run.applied ? '已停止。本次已应用的修改仍保留，可点击「撤销本次修改」恢复。' : '已停止。';
      const blocks = finalizeBlocks(run.state.blocks, 'done', Date.now()) ?? [];
      const withNote = [...blocks, { id: makeId('txt'), kind: 'text' as const, text: note }];
      update((b) =>
        patchTurn(b, run.sessionId, run.turnId, (t) => ({
          ...t,
          blocks: withNote,
          text: blocksText(withNote),
          changed: run.applied,
          status: 'aborted',
        })),
      );
    }
    releaseRun(run);
    if (reason === 'user') restoreFollowUps();
  };
  const abortRef = useRef(abortRun);
  abortRef.current = abortRun;

  useEffect(() => () => abortRef.current('unmount'), []);

  // A run belongs to the template it started on: opening another template stops it.
  useEffect(() => {
    const run = runRef.current;
    if (run && run.scopeKey !== bucketKey && run.scopeKey !== carriedFrom) abortRef.current('scope');
  }, [bucketKey, carriedFrom]);

  const send = async (rawPrompt: string, images: ComposerImage[]) => {
    const effective = rawPrompt.trim() || (images.length > 0 ? IMAGE_ONLY_PROMPT : '');
    if (!effective) return;
    if (images.length > 0 && modelRejectsImages) {
      showNotice(NO_VISION_HINT);
      return;
    }
    if (runRef.current) {
      setFollowUpQueue([...followUpsRef.current, { id: makeId('fu'), prompt: effective, images }]);
      return;
    }
    if (!managed && !byokReady) {
      setPendingAfterSetup({ prompt: effective, images });
      setSettingsOpen(true);
      return;
    }

    const p = propsRef.current;
    const current = activeSession(bucketRef.current);
    const sessionId = current.id;
    const history = current.turns
      .filter((t) => (t.status === 'done' || t.status === 'aborted') && t.text.trim())
      .slice(-8)
      .map((t) => ({ role: t.role, content: t.text }));
    const now = Date.now();
    const userTurn: ChatTurn = {
      id: makeId('turn'),
      role: 'user',
      text: effective,
      ...(images.length > 0 ? { images: images.map(({ thumbUrl, dataUrl }) => ({ thumbUrl, dataUrl })) } : {}),
      timestamp: now,
      status: 'done',
    };
    const assistantTurn: ChatTurn = { id: makeId('turn'), role: 'assistant', text: '', blocks: [], timestamp: now, status: 'streaming' };
    update((b) => appendTurn(appendTurn(b, sessionId, userTurn), sessionId, assistantTurn));
    stickToBottomRef.current = true;

    const run: ActiveRun = {
      id: makeId('run'),
      controller: new AbortController(),
      sessionId,
      turnId: assistantTurn.id,
      scopeKey: scopeRef.current.key,
      base: p.template,
      applied: false,
      state: initialRunState(p.template ? '正在读取当前模板...' : '正在规划报表...'),
      frame: null,
    };
    runRef.current = run;
    setBusy(true);
    setHeadline(run.state.headline);
    p.onStreamingChange(true);

    const body: AIAgentRequest = {
      prompt: effective,
      ...(history.length > 0 ? { history } : {}),
      ...(p.template ? { template: p.template } : {}),
      ...(p.templateId ? { templateId: p.templateId } : {}),
      ...(activeSelection ? { selection: activeSelection } : {}),
      ...(images.length > 0 ? { images: images.map((img) => img.dataUrl) } : {}),
      ...(managed
        ? {
            model,
            ...(typeof modelInfo?.capabilities?.input_image === 'boolean' ? { modelVision: modelInfo.capabilities.input_image } : {}),
            ...(modelInfo?.maxContext ? { contextWindow: modelInfo.maxContext } : {}),
          }
        : { model: byok.model, provider: byok }),
    };

    try {
      const stream = await api.aiAgentStream(body, run.controller.signal);
      await readSSEStream(stream, (msg) => {
        if (runRef.current !== run) return;
        const { state, effects } = reduceRunEvent(run.state, msg, Date.now());
        run.state = state;
        for (const effect of effects) handleEffect(run, effect);
        scheduleFlush(run);
      });
      if (runRef.current !== run) return;
      if (run.error) throw new Error(run.error.message);
      const done = run.done;
      if (!done) throw new Error('连接中断，没有收到完成信号，请重试。');

      // Steps already showed every change; apply the final template only if none streamed.
      if (done.changed && done.template && !run.applied) {
        handleEffect(run, { type: 'template_step', stepIndex: 0, toolCallId: '', stageLabel: '', template: done.template });
      }
      flushRun(run);
      let blocks = finalizeBlocks(run.state.blocks, 'done', Date.now()) ?? [];
      if (!blocksText(blocks).trim() && done.summary) {
        blocks = [...blocks, { id: makeId('txt'), kind: 'text', text: done.summary }];
      }
      update((b) =>
        patchTurn(b, sessionId, run.turnId, (t) => ({
          ...t,
          blocks,
          text: blocksText(blocks),
          changed: run.applied,
          ...(done.check ? { check: done.check } : {}),
          ...(done.usage ? { usage: done.usage } : {}),
          ...(done.warnings && done.warnings.length > 0 ? { warnings: done.warnings } : {}),
          status: 'done',
        })),
      );
      releaseRun(run);
      // Deferred so the next queued message reads the props of the finished run's render.
      window.setTimeout(() => {
        if (runRef.current) return;
        const [next, ...rest] = followUpsRef.current;
        if (!next) return;
        setFollowUpQueue(rest);
        void sendRef.current(next.prompt, next.images);
      }, 0);
    } catch (err) {
      if (runRef.current !== run) return;
      flushRun(run);
      const { message, code } = formatRunError(err, run);
      const blocks = finalizeBlocks(run.state.blocks, 'error', Date.now());
      update((b) =>
        patchTurn(b, sessionId, run.turnId, (t) => ({
          ...t,
          ...(blocks ? { blocks } : {}),
          text: message,
          changed: run.applied,
          ...(code ? { errorCode: code } : {}),
          status: 'error',
        })),
      );
      releaseRun(run);
      restoreFollowUps();
    }
  };
  const sendRef = useRef(send);
  sendRef.current = send;

  /** Sends `text` (the composer draft by default) with the attached images and clears the composer. */
  const sendFromComposer = (text = prompt) => {
    if (!text.trim() && attachments.length === 0) return;
    const images = attachments;
    setPrompt('');
    setAttachments([]);
    void send(text, images);
  };

  // ------------------------------------------------------------------------------------------
  // Images
  // ------------------------------------------------------------------------------------------

  const addImageFiles = async (files: File[]) => {
    if (files.length === 0) return;
    if (modelRejectsImages) {
      showNotice(NO_VISION_HINT);
      return;
    }
    const accepted = files.filter((f) => ACCEPTED_IMAGE_TYPES.includes(f.type));
    if (accepted.length < files.length) showNotice('仅支持 PNG、JPEG、WebP 图片');
    const room = MAX_MESSAGE_IMAGES - attachments.length;
    if (accepted.length > room) showNotice(`每条消息最多附带 ${MAX_MESSAGE_IMAGES} 张图片`);
    for (const file of accepted.slice(0, Math.max(0, room))) {
      try {
        const image = await encodeImageAttachment(file);
        setAttachments((cur) => (cur.length < MAX_MESSAGE_IMAGES ? [...cur, image] : cur));
      } catch (err) {
        showNotice(`图片处理失败：${err instanceof Error ? err.message : file.name}`);
      }
    }
  };

  // ------------------------------------------------------------------------------------------
  // Turn actions
  // ------------------------------------------------------------------------------------------

  const retry = (userTurn: ChatTurn) => {
    const images = imagesForRetry(userTurn.images);
    if (images === null) {
      setPrompt(userTurn.text);
      showNotice('原图未保留（页面刷新过），请重新添加图片后发送');
      imageInputRef.current?.click();
      return;
    }
    void send(userTurn.text, images);
  };

  const canRevert = (turnId: string) => {
    const entry = revertRef.current.get(turnId);
    return Boolean(entry && (entry.scopeKey === bucketKey || entry.scopeKey === carriedFrom));
  };

  const revert = (turnId: string) => {
    const entry = revertRef.current.get(turnId);
    if (!entry) return;
    if (runRef.current) {
      showNotice('AI 正在修改模板，请先停止当前任务');
      return;
    }
    propsRef.current.onRevertTemplate(entry.base);
    revertRef.current.delete(turnId);
    update((b) => patchTurn(b, entry.sessionId, turnId, (t) => ({ ...t, undone: true })));
  };

  const runQuickPrompt = (q: (typeof QUICK_PROMPTS)[number]) => {
    if (q.needsImage && attachments.length === 0) {
      setPrompt(q.prompt);
      showNotice('请添加单据照片或扫描件，然后发送');
      imageInputRef.current?.click();
      return;
    }
    if (q.needsImage) sendFromComposer(q.prompt);
    else void send(q.prompt, []);
  };

  // ------------------------------------------------------------------------------------------
  // Scrolling
  // ------------------------------------------------------------------------------------------

  const lastTurn = session.turns[session.turns.length - 1];
  useEffect(() => {
    const el = scrollRef.current;
    if (el && stickToBottomRef.current) el.scrollTop = el.scrollHeight;
  }, [session.id, session.turns.length, lastTurn?.blocks, headline]);

  const settingsVisible = !managed && (settingsOpen || !byokReady);

  return (
    <div
      className="flex min-h-0 flex-1 flex-col overflow-hidden bg-surface text-xs text-fg"
      onKeyDown={(e) => {
        if (e.key === 'Escape' && !e.nativeEvent.isComposing && runRef.current) {
          e.preventDefault();
          e.stopPropagation();
          abortRun('user');
        }
      }}
    >
      <CopilotHeader
        sessions={bucket.sessions}
        activeId={session.id}
        streaming={busy}
        showSettings={!managed}
        settingsOpen={settingsOpen}
        needsSetup={!managed && !byokReady}
        docked={docked}
        showDockToggle={props.showDockToggle ?? true}
        onSwitch={(id) => update((b) => switchSession(b, id))}
        onCreate={() => update(createSession)}
        onDelete={(id) => {
          if (runRef.current?.sessionId === id) abortRun('user');
          update((b) => deleteSession(b, id));
        }}
        onRename={(id, title) => update((b) => renameSession(b, id, title))}
        onClear={() => {
          if (runRef.current?.sessionId === session.id) abortRun('user');
          update((b) => clearSession(b, session.id));
        }}
        onToggleSettings={() => setSettingsOpen((v) => !v)}
        onToggleDock={onToggleDock}
        onClose={onClose}
      />

      {depleted && (
        <div className="mx-3 mt-2.5 flex shrink-0 items-center justify-between gap-2 rounded-xl border border-amber-200 bg-amber-50 dark:border-amber-500/40 dark:bg-amber-500/15 p-2.5 text-[11px] text-amber-900 dark:text-amber-200">
          <span className="inline-flex items-center gap-1.5 font-medium leading-snug">
            <Coins className="h-3.5 w-3.5 shrink-0 text-amber-500" />
            Tokeny 积分不足，充值后继续使用 AI 助手
          </span>
          <a
            href={rechargeUrl}
            target="_blank"
            rel="noopener noreferrer"
            className="inline-flex shrink-0 items-center gap-1 rounded-lg bg-[var(--tk-brand)] px-2.5 py-1 text-[11px] font-semibold text-white hover:bg-[var(--tk-brand-hover)]"
          >
            去充值
            <ExternalLink className="h-3 w-3" />
          </a>
        </div>
      )}

      <div
        ref={scrollRef}
        onScroll={(e) => {
          const el = e.currentTarget;
          stickToBottomRef.current = el.scrollHeight - el.scrollTop - el.clientHeight < 80;
        }}
        className="min-h-0 flex-1 space-y-4 overflow-y-auto px-3.5 py-3.5"
      >
        {settingsVisible && (
          <CopilotSettings
            initial={byok}
            pendingPrompt={pendingAfterSetup?.prompt}
            onClose={byokReady ? () => setSettingsOpen(false) : undefined}
            onSave={(cfg) => {
              saveByok(cfg);
              setByok(cfg);
              setSettingsOpen(false);
              const pending = pendingAfterSetup;
              setPendingAfterSetup(null);
              // Sent once the saved key is in the send closure.
              if (pending) window.setTimeout(() => void sendRef.current(pending.prompt, pending.images), 0);
            }}
          />
        )}

        {session.turns.length === 0 && (
          <div className="space-y-3">
            <div className="space-y-1">
              <div className="text-[13px] font-semibold text-fg">墨格 AI 报表助手</div>
              <p className="text-[11.5px] leading-relaxed text-slate-500">
                {template
                  ? `直接描述需求，我会读取「${template.name}」并在编辑器里逐步修改；也可以上传纸质单据的照片，按图还原成模板。`
                  : '描述你要做的报表或套打单据，我会从零搭建模板；也可以上传纸质单据的照片，按图还原。'}
              </p>
            </div>
            <div className="grid grid-cols-2 gap-1.5">
              {QUICK_PROMPTS.map((q) => (
                <button
                  key={q.label}
                  type="button"
                  disabled={busy}
                  title={q.prompt}
                  onClick={() => runQuickPrompt(q)}
                  className="tk-ai-chip flex items-center gap-1.5 !px-2.5 !py-2 text-[11.5px] disabled:opacity-50"
                >
                  <q.icon className="h-3.5 w-3.5 shrink-0" />
                  <span className="truncate">{q.label}</span>
                </button>
              ))}
            </div>
          </div>
        )}

        <CopilotTurnList
          turns={session.turns}
          liveHeadline={headline}
          managed={managed}
          rechargeUrl={rechargeUrl}
          canRevert={canRevert}
          onRetry={retry}
          onBranch={(turnId) => update((b) => branchSession(b, session.id, turnId))}
          onRevert={revert}
          onOpenSettings={() => setSettingsOpen(true)}
          onRefreshQuota={managed ? () => void refreshQuota() : undefined}
        />
      </div>

      <form
        onSubmit={(e) => {
          e.preventDefault();
          sendFromComposer();
        }}
        className="tk-ai-input-wrap !p-2.5"
      >
        {notice && (
          <div className="mb-2 flex items-center justify-between gap-2 rounded-lg bg-slate-900/85 px-2.5 py-1.5 text-[11px] text-white">
            <span>{notice}</span>
            <button type="button" onClick={() => setNotice(null)} className="shrink-0 text-white/70 hover:text-white cursor-pointer">
              <X className="h-3 w-3" />
            </button>
          </div>
        )}
        <div
          onDragOver={(e) => {
            if (!e.dataTransfer.types.includes('Files')) return;
            e.preventDefault();
            setDragActive(true);
          }}
          onDragLeave={(e) => {
            if (!e.currentTarget.contains(e.relatedTarget as Node | null)) setDragActive(false);
          }}
          onDrop={(e) => {
            if (!e.dataTransfer.types.includes('Files')) return;
            e.preventDefault();
            setDragActive(false);
            void addImageFiles(Array.from(e.dataTransfer.files));
          }}
          className={`tk-ai-inputbox ${dragActive ? '!border-[var(--tk-brand)] !bg-indigo-50/60' : ''}`}
        >
          {activeSelection && (
            <div className="mb-2 space-y-1.5 border-b border-line pb-2">
              <div className="flex items-center justify-between gap-2 text-[11px]">
                <span className="inline-flex min-w-0 items-center gap-1 font-semibold text-indigo-600">
                  <MousePointerClick className="h-3 w-3 shrink-0" />
                  <span className="truncate">已选 {describeSelection(activeSelection, template)}</span>
                </span>
                <button
                  type="button"
                  title="本次不附带选区"
                  onClick={() => setExcludedSelection(selectionKey)}
                  className="shrink-0 text-[10.5px] text-slate-400 hover:text-slate-700 cursor-pointer"
                >
                  不附带
                </button>
              </div>
              <div className="flex items-center gap-1 overflow-x-auto">
                {(activeSelection.cells?.length ? CELL_ACTIONS : ELEMENT_ACTIONS).map((action) => (
                  <button
                    key={action}
                    type="button"
                    disabled={busy}
                    onClick={() => void send(action, [])}
                    className="shrink-0 rounded-lg border border-line bg-surface px-2 py-0.5 text-[10.5px] font-medium text-fg-secondary hover:border-brand-border hover:text-brand disabled:opacity-45 cursor-pointer"
                  >
                    {action.replace(/^把选中(单元格|区域|元素)?/, '')}
                  </button>
                ))}
              </div>
            </div>
          )}

          {followUps.length > 0 && (
            <div className="mb-2 space-y-1 border-b border-line pb-2">
              {followUps.map((item) => (
                <div
                  key={item.id}
                  className="flex items-center gap-1.5 rounded-lg border border-line bg-surface px-2 py-1 text-[11px] text-fg-secondary"
                >
                  <span className="shrink-0 font-semibold text-indigo-600">排队中</span>
                  <span className="min-w-0 flex-1 truncate" title={item.prompt}>
                    {item.prompt}
                  </span>
                  {item.images.length > 0 && (
                    <span className="inline-flex shrink-0 items-center gap-0.5 text-slate-400">
                      <ImagePlus className="h-3 w-3" />
                      {item.images.length}
                    </span>
                  )}
                  <button
                    type="button"
                    title="移除"
                    onClick={() => setFollowUpQueue(followUpsRef.current.filter((f) => f.id !== item.id))}
                    className="flex h-4 w-4 shrink-0 items-center justify-center rounded text-slate-400 hover:bg-slate-200/70 hover:text-slate-700 cursor-pointer"
                  >
                    <X className="h-3 w-3" />
                  </button>
                </div>
              ))}
            </div>
          )}

          {attachments.length > 0 && (
            <div className="mb-2 flex flex-wrap gap-1.5">
              {attachments.map((img) => (
                <div key={img.id} className="relative h-12 w-12 overflow-hidden rounded-lg border border-slate-200 bg-white">
                  <img src={img.thumbUrl} alt="待发送图片" className="h-full w-full object-cover" />
                  <button
                    type="button"
                    title="移除图片"
                    onClick={() => setAttachments((cur) => cur.filter((a) => a.id !== img.id))}
                    className="absolute right-0.5 top-0.5 flex h-4 w-4 items-center justify-center rounded bg-white/90 text-slate-500 hover:text-slate-800 cursor-pointer"
                  >
                    <X className="h-3 w-3" />
                  </button>
                </div>
              ))}
            </div>
          )}

          <textarea
            rows={3}
            value={prompt}
            onChange={(e) => setPrompt(e.target.value)}
            onPaste={(e) => {
              const files = Array.from(e.clipboardData.files).filter((f) => f.type.startsWith('image/'));
              if (files.length === 0) return;
              e.preventDefault();
              void addImageFiles(files);
            }}
            onKeyDown={(e) => {
              if (e.key === 'Enter' && !e.shiftKey && !e.nativeEvent.isComposing) {
                e.preventDefault();
                // While a run is active this queues the message.
                sendFromComposer();
              }
            }}
            placeholder={
              busy
                ? '执行中…继续输入的消息会在本次完成后自动发送（Esc 停止）'
                : '描述要做的报表、要改的地方，或粘贴单据照片…'
            }
            className="tk-ai-textarea max-h-40 placeholder:text-slate-400"
          />

          <div className="mt-1.5 flex items-center justify-between gap-1.5">
            <div className="flex min-w-0 items-center gap-1">
              <CopilotModelSelect
                managed={managed}
                models={managedModels}
                model={model}
                onModelChange={(id) => {
                  setManagedModel(id);
                  saveManagedModel(id);
                }}
                byokModel={byokReady ? byok.model : ''}
                onOpenSettings={() => setSettingsOpen(true)}
              />
              <span title={modelRejectsImages ? NO_VISION_HINT : '添加图片：单据照片、扫描件、截图（最多 4 张）'}>
                <button
                  type="button"
                  disabled={modelRejectsImages || attachments.length >= MAX_MESSAGE_IMAGES}
                  onClick={() => imageInputRef.current?.click()}
                  className="inline-flex h-7 items-center gap-1 rounded-lg px-1.5 text-[11px] font-medium text-fg-muted transition-colors hover:bg-muted hover:text-fg disabled:opacity-45 disabled:hover:bg-transparent cursor-pointer disabled:cursor-not-allowed"
                >
                  <ImagePlus className="h-3.5 w-3.5" />
                  <span>识图</span>
                </button>
              </span>
              <input
                ref={imageInputRef}
                type="file"
                accept={ACCEPTED_IMAGE_TYPES.join(',')}
                multiple
                className="hidden"
                onChange={(e) => {
                  const files = Array.from(e.target.files ?? []);
                  e.target.value = '';
                  void addImageFiles(files);
                }}
              />
            </div>
            {busy ? (
              <button
                type="button"
                onClick={() => abortRun('user')}
                title="停止 (Esc)"
                className="inline-flex h-7 w-7 shrink-0 items-center justify-center rounded-full bg-rose-600 text-white transition-colors hover:bg-rose-500 cursor-pointer"
              >
                <Square className="h-2.5 w-2.5 fill-current" />
              </button>
            ) : (
              <button
                type="submit"
                disabled={!prompt.trim() && attachments.length === 0}
                title="发送 (Enter)"
                className="inline-flex h-7 w-7 shrink-0 items-center justify-center rounded-full bg-[var(--tk-brand)] text-white transition-all hover:bg-[var(--tk-brand-hover)] disabled:bg-muted disabled:text-fg-muted cursor-pointer disabled:cursor-not-allowed"
              >
                <ArrowUp className="h-3.5 w-3.5 stroke-[2.5]" />
              </button>
            )}
          </div>
        </div>
      </form>
    </div>
  );
};
