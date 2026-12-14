import React, { useCallback, useEffect, useRef, useState } from 'react';
import {
  ArrowLeft,
  ChevronDown,
  Code,
  Code2,
  Database,
  Download,
  FileJson,
  FileSpreadsheet,
  Cloud,
  CloudOff,
  Copy,
  FileText,
  History,
  Image as ImageIcon,
  KeyRound,
  LayoutGrid,
  Loader2,
  Moon,
  PanelLeft,
  Plus,
  Printer,
  Redo2,
  Save,
  Search,
  SlidersHorizontal,
  Sparkles,
  Store,
  Sun,
  Trash2,
  Undo2,
  Upload,
} from 'lucide-react';
import {
  Badge,
  Button,
  ConfirmDialog,
  Dialog,
  DropdownMenu,
  EditorStatusBar,
  ErrorBoundary,
  IconButton,
  Input,
  Segmented,
  ThemeProvider,
  ZoomControlBar,
  useWindowSizeClass,
  type DropdownMenuItem,
} from '@tokeny/ui';
import {
  api,
  AUTH_EXPIRED_EVENT,
  printAgent,
  saasSession,
  type AgentStatus,
  type AIQuota,
  type ApiError,
  type AuthConfig,
  type AuthUser,
  type SaaSWorkspace,
} from './api';
import {
  CreateTeamDialog,
  JoinTeamPage,
  TeamMembersModal,
  type WorkspaceAdminTab,
} from './components/TeamManagement';
import { CopilotWorkspace } from './components/copilot/CopilotWorkspace';
import type { CopilotSelection } from './components/copilot/CopilotPanel';
import { DatasourceModal } from './components/DatasourceModal';
import { EmbedModal } from './components/EmbedModal';
import { ExcelBatchModal } from './components/ExcelBatchModal';
import { FormDesigner } from './components/FormDesigner';
import { GridDesigner } from './components/GridDesigner';
import { LayoutPreview } from './components/LayoutPreview';
import { MarketplaceModal } from './components/MarketplaceModal';
import { SaaSConsoleModal } from './components/SaaSConsoleModal';
import {
  TokenyAppSwitcher,
  TokenyCreditsPill,
  TokenyUserMenu,
} from './components/TokenyHeader';
import { LandingPage } from './pages/LandingPage';
import { WorkspacePage, type WorkspaceSection } from './pages/WorkspacePage';
import { DEFAULT_RECHARGE_URL, ssoLoginUrl } from './tokeny';
import type { Template, TemplateSummary } from './types';
import { templateShapeError } from './lib/pageSetup';
import { copilotScopeKey } from './lib/copilotSessions';
import { loadLayout } from './lib/copilotPrefs';

const DISCARD_PROMPT = '当前模板有未保存的修改，确定放弃这些修改吗？';
/** Idle time after the last edit before the open report syncs to the server. */
const AUTOSYNC_DELAY_MS = 1500;
/** Wait before retrying a failed sync. */
const AUTOSYNC_RETRY_MS = 8000;

function makeBlankGridTemplate(): Template {
  return {
    schemaVersion: '1.0',
    mode: 'grid',
    name: '新建中式报表',
    description: '自定义中国式网格财务报表',
    pageSetup: {
      paper: 'A4',
      widthMm: 210,
      heightMm: 297,
      orientation: 'portrait',
      margins: { top: 10, right: 10, bottom: 10, left: 10 },
    },
    datasets: [
      {
        name: 'items',
        type: 'push',
        sampleData: [
          { name: '示例物料 A', qty: 10, price: '98.50' },
          { name: '示例物料 B', qty: 5, price: '240.00' },
        ],
      },
    ],
    styles: {
      title: { fontSize: 15, bold: true, align: 'center', valign: 'middle' },
      th: {
        fontSize: 9.5,
        bold: true,
        align: 'center',
        valign: 'middle',
        bgColor: '#F1F5F9',
        border: { all: { width: 0.25, color: '#334155', style: 'solid' } },
      },
      td: {
        fontSize: 9,
        align: 'left',
        valign: 'middle',
        border: { all: { width: 0.2, color: '#475569', style: 'solid' } },
      },
      money: { extends: 'td', align: 'right', format: '#,##0.00' },
    },
    grid: {
      columns: [{ widthMm: 16 }, { widthMm: 74 }, { widthMm: 28 }, { widthMm: 34 }, { widthMm: 38 }],
      rows: [
        { heightMm: 12, band: 'reportHeader' },
        { heightMm: 9, band: 'pageHeader' },
        { heightMm: 8, band: 'detail' },
        { heightMm: 9, band: 'reportFooter' },
      ],
      cells: [
        { row: 0, col: 0, colSpan: 5, kind: 'text', value: '新建业务明细报表', styleRef: 'title' },
        { row: 1, col: 0, kind: 'text', value: '序号', styleRef: 'th' },
        { row: 1, col: 1, kind: 'text', value: '名称', styleRef: 'th' },
        { row: 1, col: 2, kind: 'text', value: '数量', styleRef: 'th' },
        { row: 1, col: 3, kind: 'text', value: '单价', styleRef: 'th' },
        { row: 1, col: 4, kind: 'text', value: '金额', styleRef: 'th' },
        { row: 2, col: 0, kind: 'formula', formula: '=ROW_NUM()', leftParent: 'B3', styleRef: 'td' },
        { row: 2, col: 1, kind: 'field', binding: { dataset: 'items', field: 'name', mode: 'list' }, expand: 'down', styleRef: 'td' },
        { row: 2, col: 2, kind: 'field', binding: { dataset: 'items', field: 'qty', mode: 'list' }, leftParent: 'B3', styleRef: 'money' },
        { row: 2, col: 3, kind: 'field', binding: { dataset: 'items', field: 'price', mode: 'list' }, leftParent: 'B3', styleRef: 'money' },
        { row: 2, col: 4, kind: 'formula', formula: '=C3 * D3', leftParent: 'B3', styleRef: 'money' },
        { row: 3, col: 0, colSpan: 4, kind: 'formula', formula: '="合计人民币（大写）：" + RMB(SUM(E3))', styleRef: 'th' },
        { row: 3, col: 4, kind: 'formula', formula: '=SUM(E3)', styleRef: 'money' },
      ],
    },
  };
}

function makeBlankFormTemplate(): Template {
  return {
    schemaVersion: '1.0',
    mode: 'form',
    name: '新建套打单据',
    description: '自定义单据套打与标签模板',
    pageSetup: { paper: 'LABEL_100_150', widthMm: 100, heightMm: 150, margins: { top: 0, right: 0, bottom: 0, left: 0 } },
    datasets: [{ name: 'doc', type: 'push', sampleData: [{ title: '仓储物料标签', code: 'IG20261206001' }] }],
    form: {
      elements: [
        { id: 'el_frame', kind: 'rect', xMm: 4, yMm: 4, widthMm: 92, heightMm: 142, lineWidthMm: 0.4, strokeColor: '#0f172a', zIndex: 1 },
        { id: 'el_title', kind: 'text', xMm: 8, yMm: 10, widthMm: 84, heightMm: 10, value: '${doc.title}', style: { fontSize: 14, bold: true, align: 'center' } },
        { id: 'el_bc', kind: 'barcode', xMm: 10, yMm: 26, widthMm: 80, heightMm: 20, barcodeFormat: 'code128', value: '${doc.code}', showText: true },
        { id: 'el_qr', kind: 'qrcode', xMm: 35, yMm: 56, widthMm: 30, heightMm: 30, value: 'https://inkgrid.tokeny-ai.com/${doc.code}' },
      ],
    },
  };
}

type AppRoute =
  | { page: 'landing' }
  | { page: 'join'; token: string }
  | { page: 'workspace'; section: WorkspaceSection }
  | { page: 'editor'; templateId?: string };

/** The editor opens the user's own reports first; official samples only when there are none. */
function firstOwnOrAny(list: TemplateSummary[]): TemplateSummary | undefined {
  return list.find((t) => !t.isBuiltin) ?? list[0];
}

function parseJoinToken(): string {
  if (typeof window === 'undefined') return '';
  const fromHash = new URLSearchParams(window.location.hash.replace(/^#/, '')).get('token');
  if (fromHash) return fromHash;
  return new URLSearchParams(window.location.search).get('token') || '';
}

function parseRoute(pathname: string): AppRoute {
  const clean = pathname.replace(/\/+$/, '') || '/';
  if (clean === '/') return { page: 'landing' };
  if (clean === '/join') return { page: 'join', token: parseJoinToken() };
  if (clean === '/workspace') return { page: 'workspace', section: 'mine' };
  if (clean === '/workspace/samples') return { page: 'workspace', section: 'samples' };
  if (clean === '/editor') return { page: 'editor' };
  if (clean.startsWith('/editor/')) {
    const rawId = clean.slice('/editor/'.length).split('/')[0];
    return { page: 'editor', templateId: rawId ? decodeURIComponent(rawId) : undefined };
  }
  return { page: 'landing' };
}

export default function App() {
  const [theme, setTheme] = useState<'light' | 'dark'>(() => {
    try {
      const saved = window.localStorage.getItem('inkgrid-theme');
      if (saved === 'dark' || saved === 'light') return saved;
    } catch {
      // ignore storage errors
    }
    return 'light';
  });

  useEffect(() => {
    const root = document.documentElement;
    root.classList.toggle('dark', theme === 'dark');
    root.setAttribute('data-theme', theme);
    try {
      window.localStorage.setItem('inkgrid-theme', theme);
    } catch {
      // ignore
    }
  }, [theme]);

  const toggleTheme = useCallback(() => setTheme((t) => (t === 'dark' ? 'light' : 'dark')), []);

  return (
    <ThemeProvider theme={theme} size="md" syncDocument>
      <ErrorBoundary>
        <InkGridAppInner theme={theme} onToggleTheme={toggleTheme} />
      </ErrorBoundary>
    </ThemeProvider>
  );
}

function InkGridAppInner({
  theme,
  onToggleTheme,
}: {
  theme: 'light' | 'dark';
  onToggleTheme: () => void;
}) {
  const { width: viewportWidth } = useWindowSizeClass();
  const isCompactEditor = viewportWidth < 768;
  const [pathname, setPathname] = useState<string>(() => window.location.pathname || '/');
  const route = parseRoute(pathname);
  const routeTemplateId = route.page === 'editor' ? route.templateId : undefined;

  const navigate = useCallback((to: string, opts?: { replace?: boolean }) => {
    if (opts?.replace) {
      window.history.replaceState(null, '', to);
    } else if (window.location.pathname !== to) {
      window.history.pushState(null, '', to);
    }
    setPathname(window.location.pathname || '/');
    if (to === '/' || to.startsWith('/workspace')) {
      window.scrollTo({ top: 0 });
    }
  }, []);

  useEffect(() => {
    const onPop = () => setPathname(window.location.pathname || '/');
    window.addEventListener('popstate', onPop);
    return () => window.removeEventListener('popstate', onPop);
  }, []);

  const [templates, setTemplates] = useState<TemplateSummary[]>([]);
  const [loadingTemplates, setLoadingTemplates] = useState(false);
  /** Scope of the AI conversation that the next scope switch carries over (sample → own copy). */
  const [copilotCarryFrom, setCopilotCarryFrom] = useState<string | undefined>(undefined);
  /** Editor quick list: the user's own reports, or the official samples. */
  const [sidebarSource, setSidebarSource] = useState<'mine' | 'samples'>('mine');
  const [sidebarQuery, setSidebarQuery] = useState('');
  const [sidebarOpen, setSidebarOpen] = useState(false);

  const [activeId, setActiveId] = useState<string>('');
  const [tpl, setTpl] = useState<Template | null>(null);
  const [history, setHistory] = useState<Template[]>([]);
  const [future, setFuture] = useState<Template[]>([]);
  const [viewMode, setViewMode] = useState<'design' | 'preview' | 'json'>('design');
  const [jsonDraft, setJsonDraft] = useState('');
  const [jsonErr, setJsonErr] = useState<string | null>(null);
  const [zoom, setZoom] = useState(100);
  const [saving, setSaving] = useState(false);
  const [dirty, setDirty] = useState(false);
  // Set when the editor has no template to show (empty workspace, or the requested one failed to load).
  const [editorLoadError, setEditorLoadError] = useState<string | null>(null);
  // Latest template, read after an await to tell whether the user kept editing meanwhile.
  const tplRef = useRef<Template | null>(null);
  tplRef.current = tpl;
  const openingIdRef = useRef<string | null>(null);
  const failedIdRef = useRef<string | null>(null);
  const templatesLoadedRef = useRef(false);

  // Modals & Docked AI Panel
  const [agentOpen, setAgentOpen] = useState(() => loadLayout().mode !== 'closed');
  const [agentBusy, setAgentBusy] = useState(false);
  const [aiSelection, setAiSelection] = useState<CopilotSelection | null>(null);
  // Automatic sync state of the open report.
  const savingRef = useRef(false);
  /** Template content the server rejected; automatic sync skips it until it changes. */
  const rejectedTplRef = useRef<Template | null>(null);
  const [syncError, setSyncError] = useState<string | null>(null);
  const [lastSyncedAt, setLastSyncedAt] = useState<number | null>(null);
  // Run whose first template step already pushed its undo snapshot.
  const aiRunRef = useRef<string | null>(null);
  const [marketOpen, setMarketOpen] = useState(false);
  const [dsOpen, setDsOpen] = useState(false);
  const [embedOpen, setEmbedOpen] = useState(false);
  const [saasOpen, setSaasOpen] = useState(false);
  const [createTeamOpen, setCreateTeamOpen] = useState(false);
  const [teamManageOpen, setTeamManageOpen] = useState(false);
  const [teamManageTab, setTeamManageTab] = useState<WorkspaceAdminTab>('members');
  const openTeamAdmin = (nextTab: WorkspaceAdminTab = 'members') => {
    setTeamManageTab(nextTab);
    setTeamManageOpen(true);
  };
  const [excelBatchOpen, setExcelBatchOpen] = useState(false);
  const [pendingDeleteTpl, setPendingDeleteTpl] = useState<{ id: string; name: string } | null>(null);
  const [versionsOpen, setVersionsOpen] = useState(false);
  const [versions, setVersions] = useState<{ id: string; version: number; createdAt: string }[]>([]);
  const [workspaces, setWorkspaces] = useState<SaaSWorkspace[]>([]);
  const [activeWorkspace, setActiveWorkspace] = useState<SaaSWorkspace | null>(null);
  const importInputRef = useRef<HTMLInputElement>(null);

  const [agentStatus, setAgentStatus] = useState<AgentStatus>({ online: false, paired: false });
  const [statusMsg, setStatusMsg] = useState<string | null>(null);

  // SSO & Managed AI Quota state
  const [authReady, setAuthReady] = useState(false);
  // Why the last Tokeny authorization did not complete (?sso_error= from the callback), shown as a
  // dismissible notice on the landing page; the parameter is removed from the address right away.
  const [ssoError, setSsoError] = useState<string | null>(() => {
    const url = new URL(window.location.href);
    const reason = url.searchParams.get('sso_error');
    if (reason) {
      url.searchParams.delete('sso_error');
      window.history.replaceState(window.history.state, '', url.pathname + url.search + url.hash);
    }
    return reason;
  });
  const [authConfig, setAuthConfig] = useState<AuthConfig | null>(null);
  const [authUser, setAuthUser] = useState<AuthUser | null>(null);
  const [aiQuota, setAiQuota] = useState<AIQuota | null>(null);
  const [refreshingCredits, setRefreshingCredits] = useState(false);

  const flash = (msg: string) => {
    setStatusMsg(msg);
    setTimeout(() => setStatusMsg(null), 3200);
  };

  const refreshWorkspaces = useCallback(async () => {
    try {
      const ov = await api.saasOverview();
      setWorkspaces(ov.workspaces || []);
      setActiveWorkspace(ov.workspace || null);
      if (ov.workspace?.id) {
        saasSession.setWorkspaceId(ov.workspace.id);
      }
    } catch {
      // ignore on unauthenticated/public routes
    }
  }, []);

  const refreshAIQuota = useCallback(async () => {
    try {
      const q = await api.aiQuota();
      if (q.enabled) {
        setAiQuota(q);
      }
    } catch {
      // keep previous quota state on transient network hiccup
    }
  }, []);

  useEffect(() => {
    if (!authReady) return;
    if (authConfig?.ssoEnabled && !authUser) return;
    void refreshWorkspaces();
  }, [authReady, authConfig?.ssoEnabled, authUser, refreshWorkspaces]);

  const openTemplate = useCallback(async (id: string) => {
    const rec = await api.getTemplate(id);
    if (rec.definition) {
      setActiveId(rec.id);
      setTpl(rec.definition);
      setJsonDraft(JSON.stringify(rec.definition, null, 2));
      setJsonErr(null);
      setHistory([]);
      setFuture([]);
      setDirty(false);
      setSyncError(null);
      setLastSyncedAt(Date.parse(rec.updatedAt) || null);
      setEditorLoadError(null);
    }
  }, []);

  // The editor's quick list follows the open template: an official sample shows the sample list.
  useEffect(() => {
    const open = templates.find((t) => t.id === activeId);
    if (open) setSidebarSource(open.isBuiltin ? 'samples' : 'mine');
  }, [activeId, templates]);

  /** Asks before throwing away unsaved edits; true when it is fine to replace the open template. */
  const confirmDiscard = () => !dirty || window.confirm(DISCARD_PROMPT);

  useEffect(() => {
    if (!dirty) return;
    const onBeforeUnload = (e: BeforeUnloadEvent) => {
      e.preventDefault();
      e.returnValue = '';
    };
    window.addEventListener('beforeunload', onBeforeUnload);
    return () => window.removeEventListener('beforeunload', onBeforeUnload);
  }, [dirty]);

  const refreshTemplates = useCallback(async (): Promise<TemplateSummary[]> => {
    setLoadingTemplates(true);
    try {
      const list = await api.listTemplates();
      setTemplates(list);
      templatesLoadedRef.current = true;
      return list;
    } finally {
      setLoadingTemplates(false);
    }
  }, []);

  // Boot auth config & session
  useEffect(() => {
    let cancelled = false;

    const boot = async () => {
      try {
        const cfg = await api.authConfig();
        if (cancelled) return;
        setAuthConfig(cfg);
        const isCloud = !!(cfg.ssoEnabled || cfg.saasMode);

        if (cfg.ssoEnabled) {
          saasSession.clear();
          const me = await api.authMe();
          if (cancelled) return;
          if (!me.authenticated || !me.user) {
            setAuthUser(null);
            setAuthReady(true);
            return;
          }
          setAuthUser(me.user);
          setAuthReady(true);
          refreshTemplates().catch(() => {});
          refreshAIQuota();
          return;
        }

        setAuthReady(true);
        refreshTemplates().catch(() => {});
        if (cfg.managedAiOnly) {
          refreshAIQuota();
        }
        if (!isCloud) {
          printAgent.check().then((st) => !cancelled && setAgentStatus(st));
        }
      } catch {
        if (!cancelled) {
          setAuthReady(true);
          refreshTemplates().catch(() => {});
          if (window.location.protocol !== 'https:') {
            printAgent.check().then((st) => !cancelled && setAgentStatus(st));
          }
        }
      }
    };

    boot();
    return () => {
      cancelled = true;
    };
  }, [navigate, refreshAIQuota, refreshTemplates]);

  // Synchronize Editor active template with URL (/editor or /editor/:id)
  useEffect(() => {
    if (!authReady) return;
    if (authConfig?.ssoEnabled && !authUser) return;
    if (route.page !== 'editor') return;

    let cancelled = false;
    const syncEditor = async () => {
      let currentList = templates;
      // Only the first load: an empty workspace legitimately stays empty (re-fetching would loop forever).
      if (!templatesLoadedRef.current) {
        currentList = await refreshTemplates().catch(() => []);
      }
      if (cancelled) return;

      const wantedId = routeTemplateId || activeId || firstOwnOrAny(currentList)?.id;
      if (!wantedId) {
        setEditorLoadError('当前工作空间还没有模板，请新建一个模板或从行业模板市场添加。');
        return;
      }

      if (!routeTemplateId) {
        navigate(`/editor/${encodeURIComponent(wantedId)}`, { replace: true });
      }
      if ((wantedId === activeId && tpl) || openingIdRef.current === wantedId || failedIdRef.current === wantedId) return;
      // URL-driven switches (sidebar, workspace cards, back/forward) must not silently drop unsaved edits.
      if (tpl && activeId && dirty && !window.confirm(DISCARD_PROMPT)) {
        navigate(`/editor/${encodeURIComponent(activeId)}`, { replace: true });
        return;
      }
      openingIdRef.current = wantedId;
      failedIdRef.current = null;
      try {
        await openTemplate(wantedId);
      } catch (e) {
        if (cancelled) return;
        const fallback = currentList.find((t) => t.id !== wantedId);
        if (fallback) {
          navigate(`/editor/${encodeURIComponent(fallback.id)}`, { replace: true });
        } else {
          failedIdRef.current = wantedId;
          setTpl(null);
          setActiveId('');
          setEditorLoadError(`模板加载失败：${(e as Error).message}`);
        }
      } finally {
        openingIdRef.current = null;
      }
    };

    syncEditor();
    return () => {
      cancelled = true;
    };
  }, [
    activeId,
    authConfig?.ssoEnabled,
    authReady,
    authUser,
    dirty,
    navigate,
    openTemplate,
    refreshTemplates,
    route.page,
    routeTemplateId,
    templates,
    tpl,
  ]);

  // An expired session must lead back to login instead of failing every request with a flash message.
  useEffect(() => {
    const onExpired = () => {
      if (authConfig?.ssoEnabled) {
        setAuthUser(null);
      } else if (authConfig?.saasMode && saasSession.getToken()) {
        saasSession.clear();
        flash('登录已过期，请重新登录');
        setSaasOpen(true);
      }
    };
    window.addEventListener(AUTH_EXPIRED_EVENT, onExpired);
    return () => window.removeEventListener(AUTH_EXPIRED_EVENT, onExpired);
  }, [authConfig?.ssoEnabled, authConfig?.saasMode]);

  const updateTemplate = (next: Template, opts?: { skipHistory?: boolean }) => {
    if (tpl && !opts?.skipHistory) {
      setHistory((h) => [...h.slice(-49), tpl]);
      setFuture([]);
    }
    setTpl(next);
    setJsonDraft(JSON.stringify(next, null, 2));
    setDirty(true);
  };

  const pushHistorySnapshot = (snapshot: Template) => {
    setHistory((h) => [...h.slice(-49), snapshot]);
    setFuture([]);
  };

  /** Shows a template the AI agent committed; the first step of each run records one undo snapshot. */
  const applyAgentTemplate = (next: Template, runId: string) => {
    const current = tplRef.current;
    if (current && aiRunRef.current !== runId) pushHistorySnapshot(current);
    aiRunRef.current = runId;
    tplRef.current = next;
    setTpl(next);
    setJsonDraft(JSON.stringify(next, null, 2));
    setDirty(true);
  };

  const undo = () => {
    if (history.length === 0 || !tpl) return;
    const prev = history[history.length - 1];
    setFuture((f) => [tpl, ...f]);
    setHistory((h) => h.slice(0, -1));
    setTpl(prev);
    setJsonDraft(JSON.stringify(prev, null, 2));
    setDirty(true);
    flash('已撤销上一步操作');
  };

  const redo = () => {
    if (future.length === 0 || !tpl) return;
    const next = future[0];
    setHistory((h) => [...h, tpl]);
    setFuture((f) => f.slice(1));
    setTpl(next);
    setJsonDraft(JSON.stringify(next, null, 2));
    setDirty(true);
    flash('已重做');
  };

  /** Applies the JSON source draft; returns the applied template, or null (with jsonErr set) when invalid. */
  const applyJsonDraft = (): Template | null => {
    let parsed: unknown;
    try {
      parsed = JSON.parse(jsonDraft);
    } catch (e) {
      setJsonErr(`JSON 语法错误：${(e as Error).message}`);
      return null;
    }
    const shapeErr = templateShapeError(parsed);
    if (shapeErr) {
      setJsonErr(`模板结构错误：${shapeErr}`);
      return null;
    }
    const next = parsed as Template;
    updateTemplate(next);
    setJsonErr(null);
    return next;
  };

  /**
   * Saves the open template. A manual save (Ctrl+S / 保存) also applies the source view and reports
   * the result; an automatic sync is quiet and only touches the user's own reports.
   */
  const handleSave = async (auto = false) => {
    if (!tpl || savingRef.current) return;
    let toSave = tpl;
    // Ctrl+S in the source view saves what the user sees there, not the last applied template.
    if (!auto && viewMode === 'json' && jsonDraft !== JSON.stringify(tpl, null, 2)) {
      const applied = applyJsonDraft();
      if (!applied) {
        flash('源码有错误，未保存');
        return;
      }
      toSave = applied;
    }
    savingRef.current = true;
    setSaving(true);
    try {
      const rec = activeId
        ? await api.updateTemplate(activeId, toSave)
        : await api.createTemplate(toSave);
      setActiveId(rec.id);
      setSyncError(null);
      setLastSyncedAt(Date.now());
      // Edits made while the request was in flight are not part of this save.
      if (tplRef.current === toSave) setDirty(false);
      // A new template, or an official sample saved as the user's own copy, has a new id; the AI
      // conversation about the sample moves along with it.
      if (rec.id !== activeId) {
        if (activeId) setCopilotCarryFrom(copilotScopeKey(saasSession.getWorkspaceId() || authUser?.id || '', activeId));
        navigate(`/editor/${encodeURIComponent(rec.id)}`, { replace: true });
        flash(activeId ? `已另存为我的报表「${rec.name}」，官方样板保持不变` : `已保存「${rec.name}」`);
        await refreshTemplates();
        return;
      }
      if (!auto) flash(`已保存「${rec.name}」v${rec.version}`);
      // Same report: update its card in place instead of re-listing every template.
      setTemplates((list) =>
        list.map((t) =>
          t.id === rec.id ? { ...t, name: rec.name, description: rec.description, paper: rec.paper, version: rec.version, updatedAt: rec.updatedAt } : t,
        ),
      );
    } catch (e) {
      const err = e as ApiError;
      const msg = err.message || '网络异常';
      setSyncError(msg);
      // The server rejected this content (e.g. a validation error): retrying it unchanged cannot
      // succeed, so automatic sync waits for the next edit. Network and server errors are retried.
      rejectedTplRef.current = err.status && err.status >= 400 && err.status < 500 ? toSave : null;
      if (!auto) flash(`保存失败：${msg}`);
    } finally {
      savingRef.current = false;
      setSaving(false);
    }
  };

  // Automatic sync: the user's own report is saved a moment after the last edit. Official samples
  // are never synced (saving one creates a copy, which only happens on 另存为我的报表), and an AI
  // run is synced once it finishes rather than after every step. A failed sync is retried later.
  useEffect(() => {
    if (route.page !== 'editor' || !dirty || !tpl || !activeId || saving || agentBusy) return;
    if (templates.find((t) => t.id === activeId)?.isBuiltin) return;
    if (rejectedTplRef.current === tpl) return;
    const delay = syncError ? AUTOSYNC_RETRY_MS : AUTOSYNC_DELAY_MS;
    const timer = window.setTimeout(() => void handleSave(true), delay);
    return () => window.clearTimeout(timer);
    // handleSave reads the state listed here; re-arming on every render would let unrelated
    // re-renders postpone the sync indefinitely.
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [route.page, dirty, tpl, activeId, saving, agentBusy, syncError, templates, viewMode]);

  // Global Editor keyboard shortcuts: Ctrl+Z, Ctrl+Shift+Z / Ctrl+Y, Ctrl+S
  useEffect(() => {
    if (route.page !== 'editor') return;
    const onKeyDown = (e: KeyboardEvent) => {
      const mod = e.ctrlKey || e.metaKey;
      if (!mod) return;
      const key = e.key.toLowerCase();
      if (key === 's') {
        e.preventDefault();
        handleSave();
        return;
      }
      const activeEl = document.activeElement as HTMLElement | null;
      const isTextInput =
        activeEl &&
        (activeEl.tagName === 'INPUT' || activeEl.tagName === 'TEXTAREA' || activeEl.isContentEditable);
      if (isTextInput) return;

      if (key === 'z' && !e.shiftKey) {
        e.preventDefault();
        undo();
      } else if ((key === 'z' && e.shiftKey) || key === 'y') {
        e.preventDefault();
        redo();
      }
    };
    window.addEventListener('keydown', onKeyDown);
    return () => window.removeEventListener('keydown', onKeyDown);
  });

  /** Copies an official sample into 我的报表 and opens the copy; the sample itself never changes. */
  const handleUseSample = async (sampleId: string) => {
    if (!confirmDiscard()) return;
    try {
      const sample = await api.getTemplate(sampleId);
      if (!sample.definition) throw new Error('样板内容为空');
      const rec = await api.createTemplate(sample.definition);
      await refreshTemplates();
      setViewMode('design');
      setDirty(false);
      navigate(`/editor/${encodeURIComponent(rec.id)}`);
      flash(`已用样板创建「${rec.name}」，在「我的报表」中`);
    } catch (e) {
      flash(`创建失败：${(e as Error).message}`);
    }
  };

  const handleCreateNew = async (mode: 'grid' | 'form') => {
    if (!confirmDiscard()) return;
    try {
      const fresh = mode === 'grid' ? makeBlankGridTemplate() : makeBlankFormTemplate();
      const rec = await api.createTemplate(fresh);
      await refreshTemplates();
      setViewMode('design');
      setDirty(false);
      navigate(`/editor/${encodeURIComponent(rec.id)}`);
    } catch (e) {
      flash(`新建失败：${(e as Error).message}`);
    }
  };

  const handleDelete = async (id: string, e: React.MouseEvent) => {
    e.stopPropagation();
    const name = templates.find((t) => t.id === id)?.name || id;
    setPendingDeleteTpl({ id, name });
  };

  const confirmDeleteTemplate = async () => {
    if (!pendingDeleteTpl) return;
    const { id } = pendingDeleteTpl;
    setPendingDeleteTpl(null);
    try {
      await api.deleteTemplate(id);
    } catch (err) {
      flash(`删除失败：${(err as Error).message}`);
      return;
    }
    const list = await refreshTemplates().catch(() => templates.filter((t) => t.id !== id));
    if (id !== activeId) return;
    // The open template is gone: drop it so neither the editor nor a later save keeps using its id.
    setActiveId('');
    setTpl(null);
    setHistory([]);
    setFuture([]);
    setDirty(false);
    if (route.page === 'editor') {
      const next = firstOwnOrAny(list);
      navigate(next ? `/editor/${encodeURIComponent(next.id)}` : '/editor', { replace: true });
    }
  };

  const handleExportBinary = async (fmt: 'pdf' | 'xlsx' | 'png') => {
    if (!tpl) return;
    try {
      let blob: Blob;
      let suffix = '';
      try {
        blob = await api.renderInlineBinary(tpl, fmt);
      } catch (err) {
        if (fmt === 'png' && (err as ApiError)?.code === 'inkgrid.render.png_page_limit_exceeded') {
          blob = await api.renderInlineBinary(tpl, 'png', undefined, undefined, undefined, 1);
          suffix = '_第1页';
        } else {
          throw err;
        }
      }
      const url = URL.createObjectURL(blob);
      const a = document.createElement('a');
      a.href = url;
      a.download = `${tpl.name || 'inkgrid'}${suffix}.${fmt}`;
      a.click();
      setTimeout(() => URL.revokeObjectURL(url), 10000);
      flash(
        suffix
          ? `报表页数较多，已导出第 1 页高清 PNG（${(blob.size / 1024).toFixed(1)} KB）`
          : `已导出 ${fmt.toUpperCase()}（${(blob.size / 1024).toFixed(1)} KB）`,
      );
    } catch (e) {
      flash(`导出失败：${(e as Error).message}`);
    }
  };

  const handleQuickPrint = async () => {
    if (!tpl) return;
    try {
      const pdfBlob = await api.renderInlineBinary(tpl, 'pdf');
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
    } catch (e) {
      flash(`打印失败：${(e as Error).message}`);
    }
  };

  const handleExportJSON = () => {
    if (!tpl) return;
    const blob = new Blob([JSON.stringify(tpl, null, 2)], { type: 'application/json' });
    const url = URL.createObjectURL(blob);
    const a = document.createElement('a');
    a.href = url;
    a.download = `${tpl.name || 'template'}.ig.json`;
    a.click();
    setTimeout(() => URL.revokeObjectURL(url), 5000);
    flash('已导出 .ig.json 模板文件');
  };

  const handleImportJSON = (file: File) => {
    if (!confirmDiscard()) return;
    const reader = new FileReader();
    reader.onload = async () => {
      try {
        const parsed: unknown = JSON.parse(String(reader.result || ''));
        const shapeErr = templateShapeError(parsed);
        if (shapeErr) throw new Error(shapeErr);
        const rec = await api.createTemplate(parsed as Template);
        await refreshTemplates();
        setViewMode('preview');
        setDirty(false);
        navigate(`/editor/${encodeURIComponent(rec.id)}`);
        flash(`已导入模板「${rec.name}」`);
      } catch (e) {
        flash(`导入失败：${(e as Error).message}`);
      }
    };
    reader.readAsText(file);
  };

  const openVersions = async () => {
    if (!activeId) return;
    try {
      setVersions(await api.listVersions(activeId));
      setVersionsOpen(true);
    } catch (e) {
      flash(`获取历史版本失败：${(e as Error).message}`);
    }
  };

  const restoreVersion = async (version: number) => {
    if (!confirmDiscard()) return;
    try {
      const rec = await api.restoreVersion(activeId, version);
      if (rec.definition) updateTemplate(rec.definition);
      setDirty(false);
      setVersionsOpen(false);
      flash(`已回滚至历史版本 v${version}（可 Ctrl+Z 撤销）`);
      await refreshTemplates();
    } catch (e) {
      flash(`回滚失败：${(e as Error).message}`);
    }
  };

  const handleSSOLogout = async () => {
    try {
      await api.authLogout();
    } catch {
      // ignore
    }
    saasSession.clear();
    setAuthUser(null);
    setAiQuota(null);
    window.location.href = '/';
  };

  const handleRefreshTopCredits = async () => {
    if (refreshingCredits) return;
    setRefreshingCredits(true);
    try {
      await refreshAIQuota();
      flash('已同步最新积分余额');
    } finally {
      setRefreshingCredits(false);
    }
  };

  const effectiveRechargeUrl =
    aiQuota?.rechargeUrl || authConfig?.rechargeUrl || DEFAULT_RECHARGE_URL;
  const isCloudMode = !!(authConfig?.ssoEnabled || authConfig?.saasMode);

  const handleLandingNavigate = useCallback(
    (to: string) => {
      if (to !== '/' && authReady && authConfig?.ssoEnabled && !authUser) {
        setSsoError(null);
        window.location.href = ssoLoginUrl(to);
        return;
      }
      navigate(to);
    },
    [authConfig?.ssoEnabled, authReady, authUser, navigate],
  );

  // Direct Tokeny SSO redirect when visiting /workspace or /editor/* unauthenticated under SSO
  useEffect(() => {
    if (!authReady || route.page === 'landing') return;
    if (!authConfig?.ssoEnabled || authUser) return;
    if (ssoError) {
      navigate('/', { replace: true });
      return;
    }
    const nextTarget = `${window.location.pathname || '/workspace'}${window.location.search || ''}`;
    window.location.replace(ssoLoginUrl(nextTarget));
  }, [authConfig?.ssoEnabled, authReady, authUser, navigate, route.page, ssoError]);

  // 0. Team Invite Join Page (`/join#token=...`) — matches DiagramForge JoinTeamGroupPage
  if (route.page === 'join') {
    return (
      <JoinTeamPage
        token={route.token}
        loggedIn={Boolean(authUser || saasSession.getToken())}
        ssoEnabled={!!authConfig?.ssoEnabled}
        onRequireLogin={() => {
          if (authConfig?.ssoEnabled) {
            window.location.href = ssoLoginUrl(window.location.pathname + window.location.search + window.location.hash);
          } else {
            setSaasOpen(true);
            navigate('/workspace');
          }
        }}
        onJoined={async (workspaceId) => {
          saasSession.setWorkspaceId(workspaceId);
          await refreshWorkspaces();
          await refreshTemplates().catch(() => []);
          navigate('/workspace', { replace: true });
        }}
        onGoHome={() => navigate('/workspace')}
      />
    );
  }

  // 1. Public Marketing Landing Page (`/`) renders immediately without login friction
  if (route.page === 'landing') {
    return (
      <LandingPage
        onNavigate={handleLandingNavigate}
        rechargeUrl={effectiveRechargeUrl}
        ssoError={ssoError}
        onDismissSsoError={() => setSsoError(null)}
        theme={theme}
        onToggleTheme={onToggleTheme}
      />
    );
  }

  if (!authReady || (authConfig?.ssoEnabled && !authUser)) {
    const providerLabel = authConfig?.providerName || 'Tokeny';
    return (
      <div className="h-screen w-screen flex items-center justify-center bg-canvas text-fg-secondary text-sm gap-2">
        <Loader2 size={16} className="animate-spin text-brand" />
        <span>
          {!authReady
            ? '正在连接墨格工作台...'
            : `正在跳转至 ${providerLabel} 登录授权...`}
        </span>
      </div>
    );
  }

  // Shared Modals mounted across both Workspace and Editor
  const sharedModals = (
    <>
      <MarketplaceModal
        open={marketOpen}
        onClose={() => setMarketOpen(false)}
        onInstalled={async (newId) => {
          await refreshTemplates().catch(() => []);
          if (!confirmDiscard()) {
            flash('模板已添加到工作台');
            return;
          }
          setViewMode('preview');
          setDirty(false);
          navigate(`/editor/${encodeURIComponent(newId)}`);
          flash('已从模板市场添加并打开模板');
        }}
      />

      <DatasourceModal
        open={dsOpen}
        onClose={() => setDsOpen(false)}
        saasMode={isCloudMode}
      />

      <EmbedModal
        open={embedOpen}
        onClose={() => setEmbedOpen(false)}
        templateId={activeId}
        templateName={tpl?.name || ''}
      />

      <SaaSConsoleModal
        open={saasOpen}
        onClose={() => setSaasOpen(false)}
        activeTemplateId={activeId}
        ssoEnabled={!!authConfig?.ssoEnabled}
        rechargeUrl={effectiveRechargeUrl}
        onWorkspaceChanged={async (ws) => {
          saasSession.setWorkspaceId(ws.id);
          setActiveWorkspace(ws);
          setActiveId('');
          setTpl(null);
          setHistory([]);
          setFuture([]);
          setDirty(false);
          await refreshWorkspaces();
          const list = await refreshTemplates().catch(() => []);
          if (route.page === 'editor') {
            navigate(list[0] ? `/editor/${encodeURIComponent(list[0].id)}` : '/editor', { replace: true });
          }
        }}
      />

      <CreateTeamDialog
        open={createTeamOpen}
        onClose={() => setCreateTeamOpen(false)}
        onCreated={async (ws) => {
          saasSession.setWorkspaceId(ws.id);
          setActiveWorkspace(ws);
          setWorkspaces((prev) => [...prev.filter((x) => x.id !== ws.id), ws]);
          setActiveId('');
          setTpl(null);
          setDirty(false);
          await refreshTemplates().catch(() => []);
          navigate('/workspace');
        }}
      />

      <TeamMembersModal
        open={teamManageOpen}
        initialTab={teamManageTab}
        onClose={() => setTeamManageOpen(false)}
        workspace={activeWorkspace}
        currentUserId={authUser?.id}
        ssoEnabled={!!authConfig?.ssoEnabled}
        onCreateTeam={() => setCreateTeamOpen(true)}
        onOpenLegacySaaS={() => setSaasOpen(true)}
        onTeamCreated={async (ws) => {
          saasSession.setWorkspaceId(ws.id);
          setActiveWorkspace(ws);
          setWorkspaces((prev) => [...prev.filter((x) => x.id !== ws.id), ws]);
          setActiveId('');
          setTpl(null);
          setDirty(false);
          await refreshTemplates().catch(() => []);
        }}
        onWorkspaceUpdated={async (ws) => {
          setActiveWorkspace(ws);
          setWorkspaces((prev) => prev.map((x) => (x.id === ws.id ? { ...x, ...ws } : x)));
        }}
        onWorkspaceLeft={async () => {
          const ov = await api.saasOverview().catch(() => null);
          const list = ov?.workspaces || [];
          const fallback = list.find((w) => w.kind !== 'team') || list[0] || null;
          setWorkspaces(list);
          if (fallback) {
            saasSession.setWorkspaceId(fallback.id);
            setActiveWorkspace(fallback);
          }
          setActiveId('');
          setTpl(null);
          setDirty(false);
          await refreshTemplates().catch(() => []);
          navigate('/workspace');
        }}
      />

      <ExcelBatchModal
        open={excelBatchOpen}
        onClose={() => setExcelBatchOpen(false)}
        templateId={activeId}
        templateName={tpl?.name || ''}
      />

      <ConfirmDialog
        open={!!pendingDeleteTpl}
        onClose={() => setPendingDeleteTpl(null)}
        title="确认删除报表模板"
        message={pendingDeleteTpl ? `确定删除模板「${pendingDeleteTpl.name}」吗？此操作不可撤销。` : ''}
        confirmLabel="确认删除"
        danger
        onConfirm={() => void confirmDeleteTemplate()}
      />
    </>
  );

  const handleSelectWorkspace = async (workspaceId: string) => {
    if (workspaceId === activeWorkspace?.id) return;
    const found = workspaces.find((w) => w.id === workspaceId) || null;
    saasSession.setWorkspaceId(workspaceId);
    if (found) setActiveWorkspace(found);
    setActiveId('');
    setTpl(null);
    setHistory([]);
    setFuture([]);
    setDirty(false);
    await refreshWorkspaces();
    await refreshTemplates().catch(() => []);
  };

  // 2. Workspace Page (`/workspace`)
  if (route.page === 'workspace') {
    return (
      <>
        <WorkspacePage
          section={route.section}
          onUseSample={handleUseSample}
          templates={templates}
          loadingTemplates={loadingTemplates}
          authConfig={authConfig}
          authUser={authUser}
          workspaces={workspaces}
          activeWorkspace={activeWorkspace}
          aiQuota={aiQuota}
          refreshingCredits={refreshingCredits}
          rechargeUrl={effectiveRechargeUrl}
          theme={theme}
          onToggleTheme={onToggleTheme}
          onSelectWorkspace={(id) => void handleSelectWorkspace(id)}
          onCreateTeam={() => setCreateTeamOpen(true)}
          onOpenTeamManage={() => openTeamAdmin('members')}
          onNavigate={navigate}
          onCreateTemplate={handleCreateNew}
          onDeleteTemplate={handleDelete}
          onImportJSON={handleImportJSON}
          onOpenMarketplace={() => setMarketOpen(true)}
          onOpenDatasources={() => setDsOpen(true)}
          onOpenApiKeys={() => openTeamAdmin('keys')}
          onRefreshCredits={handleRefreshTopCredits}
          onLogout={handleSSOLogout}
        />
        {sharedModals}
      </>
    );
  }

  // 3. Operation Workbench (`/editor` & `/editor/:id`)
  const copilotOwner = saasSession.getWorkspaceId() || authUser?.id || '';
  const activeSummary = templates.find((t) => t.id === activeId);
  const activeIsSample = !!activeSummary?.isBuiltin;
  const filteredSidebarTemplates = templates.filter((t) => {
    if (t.isBuiltin !== (sidebarSource === 'samples')) return false;
    if (sidebarQuery.trim()) {
      const q = sidebarQuery.trim().toLowerCase();
      return (t.name + ' ' + t.description + ' ' + t.paper).toLowerCase().includes(q);
    }
    return true;
  });

  const toolsMenuItems: DropdownMenuItem[] = [
    ...(isCompactEditor
      ? [
          {
            id: 'mode-design',
            label: '设计模式',
            icon: <LayoutGrid size={14} />,
            onSelect: () => setViewMode('design'),
          },
          {
            id: 'mode-preview',
            label: '预览模式',
            icon: <FileText size={14} />,
            onSelect: () => setViewMode('preview'),
          },
          {
            id: 'mode-json',
            label: '源码模式',
            icon: <Code size={14} />,
            onSelect: () => {
              setJsonErr(null);
              setViewMode('json');
            },
          },
        ]
      : []),
    {
      id: 'excel-batch',
      label: 'Excel 批量套打',
      icon: <FileSpreadsheet size={14} className="text-brand" />,
      dividerBefore: isCompactEditor,
      disabled: !activeId,
      onSelect: () => setExcelBatchOpen(true),
    },
    {
      id: 'datasources',
      label: '数据源管理',
      icon: <Database size={14} className="text-brand" />,
      onSelect: () => setDsOpen(true),
    },
    {
      id: 'versions',
      label: '历史版本',
      icon: <History size={14} className="text-brand" />,
      disabled: !activeId,
      onSelect: openVersions,
    },
    {
      id: 'market',
      label: '行业模板市场 (39)',
      icon: <Store size={14} className="text-brand" />,
      onSelect: () => setMarketOpen(true),
    },
    {
      id: 'apikeys',
      label: '开放 API 密钥',
      icon: <KeyRound size={14} className="text-brand" />,
      dividerBefore: true,
      onSelect: () => setSaasOpen(true),
    },
    {
      id: 'embed',
      label: '网页嵌入与接口',
      icon: <Code2 size={14} className="text-brand" />,
      onSelect: () => setEmbedOpen(true),
    },
    {
      id: 'import',
      label: '导入模板文件',
      icon: <Upload size={14} className="text-brand" />,
      onSelect: () => importInputRef.current?.click(),
    },
  ];

  const exportMenuItems: DropdownMenuItem[] = [
    {
      id: 'pdf',
      label: '导出 PDF (.pdf)',
      icon: <FileText size={14} className="text-brand" />,
      disabled: !tpl,
      onSelect: () => handleExportBinary('pdf'),
    },
    ...(tpl?.mode === 'grid'
      ? [
          {
            id: 'xlsx',
            label: '导出 Excel (.xlsx)',
            icon: <FileSpreadsheet size={14} className="text-emerald-600" />,
            onSelect: () => handleExportBinary('xlsx'),
          },
        ]
      : []),
    {
      id: 'png',
      label: '导出高清图片 (.png)',
      icon: <ImageIcon size={14} className="text-violet-500" />,
      disabled: !tpl,
      onSelect: () => handleExportBinary('png'),
    },
    {
      id: 'json',
      label: '导出模板文件 (.ig.json)',
      icon: <FileJson size={14} />,
      disabled: !tpl,
      onSelect: handleExportJSON,
    },
    {
      id: 'print',
      label: '直接打印单据',
      icon: <Printer size={14} />,
      dividerBefore: true,
      disabled: !tpl,
      onSelect: handleQuickPrint,
    },
  ];

  return (
    <div className="h-screen w-screen flex flex-col overflow-hidden bg-canvas text-fg">
      <input
        ref={importInputRef}
        type="file"
        accept=".json"
        className="hidden"
        onChange={(e) => {
          const f = e.target.files?.[0];
          if (f) handleImportJSON(f);
          e.target.value = '';
        }}
      />

      {/* Locked 48px Editor Topbar (.tk-editor-topbar) — Adaptive on mobile (< 768px) */}
      <header className="tk-editor-topbar !px-2 sm:!px-3.5 gap-2">
        <div className="flex items-center gap-1.5 sm:gap-2 min-w-0 flex-1">
          {!isCompactEditor && <TokenyAppSwitcher currentAppId="inkgrid" rechargeUrl={effectiveRechargeUrl} />}

          {isCompactEditor ? (
            <IconButton size="sm" variant="secondary" label="返回工作台" onClick={() => navigate('/workspace')}>
              <ArrowLeft size={15} />
            </IconButton>
          ) : (
            <Button size="sm" variant="secondary" leadingIcon={<ArrowLeft size={14} />} onClick={() => navigate('/workspace')}>
              工作台
            </Button>
          )}

          {!isCompactEditor && <span className="tk-v-sep" />}

          <IconButton
            size="sm"
            variant={sidebarOpen ? 'soft' : 'ghost'}
            label={sidebarOpen ? '收起快速模板栏' : '展开快速模板栏'}
            onClick={() => setSidebarOpen((v) => !v)}
          >
            <PanelLeft size={16} />
          </IconButton>

          {tpl && (
            <div className="flex items-center gap-1.5 min-w-0 flex-1">
              <input
                value={tpl.name}
                onChange={(e) => updateTemplate({ ...tpl, name: e.target.value })}
                className="min-w-0 flex-1 max-w-[200px] truncate rounded-md border border-transparent bg-transparent px-1.5 py-1 text-[13px] font-semibold text-fg hover:border-line focus:border-brand focus:bg-surface focus:outline-none"
              />
              {!isCompactEditor &&
                (activeIsSample ? (
                  <Badge size="sm" tone="success">
                    官方样板{dirty ? ' · 未保存' : ''}
                  </Badge>
                ) : (
                  <SyncStatus
                    saving={saving}
                    dirty={dirty}
                    waitingForAI={agentBusy && dirty}
                    error={syncError}
                    lastSyncedAt={lastSyncedAt}
                    onRetry={() => void handleSave()}
                  />
                ))}
            </div>
          )}
        </div>

        {/* Center Zone (Desktop & Tablet >= 768px): Undo/Redo + Segmented (设计 | 预览 | 源码) */}
        {!isCompactEditor && (
          <div className="flex items-center gap-2 shrink-0">
            <div className="flex items-center gap-0.5">
              <IconButton size="sm" variant="ghost" label="撤销 (Ctrl+Z)" disabled={history.length === 0} onClick={undo}>
                <Undo2 size={15} />
              </IconButton>
              <IconButton size="sm" variant="ghost" label="重做 (Ctrl+Shift+Z)" disabled={future.length === 0} onClick={redo}>
                <Redo2 size={15} />
              </IconButton>
            </div>
            <Segmented
              size="sm"
              value={viewMode}
              onValueChange={(v) => {
                if (v === 'json') setJsonErr(null);
                setViewMode(v as 'design' | 'preview' | 'json');
              }}
              options={[
                { value: 'design', label: '设计' },
                { value: 'preview', label: '预览' },
                { value: 'json', label: '源码' },
              ]}
            />
          </div>
        )}

        {/* Right Zone */}
        <div className="flex items-center gap-1.5 shrink-0">
          {!isCompactEditor &&
            (activeIsSample ? (
              <Button size="sm" variant="primary" loading={saving} disabled={!tpl} leadingIcon={<Copy size={14} />} onClick={() => void handleSave()}>
                另存为我的报表
              </Button>
            ) : (
              <Button size="sm" variant="secondary" loading={saving} disabled={!tpl} leadingIcon={<Save size={14} />} onClick={() => void handleSave()}>
                保存
              </Button>
            ))}

          <DropdownMenu
            align="end"
            items={toolsMenuItems}
            trigger={
              isCompactEditor ? (
                <IconButton size="sm" variant="secondary" label="工具">
                  <SlidersHorizontal size={15} />
                </IconButton>
              ) : (
                <Button size="sm" variant="secondary" leadingIcon={<SlidersHorizontal size={14} />}>
                  <span>工具</span>
                  <ChevronDown size={13} />
                </Button>
              )
            }
          />

          <DropdownMenu
            align="end"
            items={exportMenuItems}
            trigger={
              isCompactEditor ? (
                <IconButton size="sm" variant="primary" label="导出">
                  <Download size={15} />
                </IconButton>
              ) : (
                <Button size="sm" variant="secondary" leadingIcon={<Download size={14} />}>
                  导出
                </Button>
              )
            }
          />

          {!isCompactEditor && (
            <Button
              size="sm"
              variant={agentOpen ? 'primary' : 'soft'}
              leadingIcon={<Sparkles size={14} className={agentBusy ? 'animate-pulse' : ''} />}
              onClick={() => setAgentOpen((v) => !v)}
            >
              AI 助手
            </Button>
          )}

          <IconButton
            size="sm"
            variant="ghost"
            label={theme === 'dark' ? '切换浅色主题' : '切换深色主题'}
            onClick={onToggleTheme}
          >
            {theme === 'dark' ? <Sun size={15} /> : <Moon size={15} />}
          </IconButton>

          {!isCompactEditor && <span className="tk-v-sep" />}

          {!isCompactEditor && (
            <TokenyCreditsPill
              points={aiQuota?.totalAvailablePoints}
              pointsPerCredit={aiQuota?.pointsPerCredit}
              refreshing={refreshingCredits}
              rechargeUrl={effectiveRechargeUrl}
              ssoEnabled={!!authConfig?.ssoEnabled}
              onRefresh={handleRefreshTopCredits}
            />
          )}

          <TokenyUserMenu
            user={authUser}
            ssoEnabled={!!authConfig?.ssoEnabled}
            rechargeUrl={effectiveRechargeUrl}
            onLogout={authConfig?.ssoEnabled ? handleSSOLogout : undefined}
            onOpenConsole={() => setSaasOpen(true)}
          />
        </div>
      </header>

      {/* Main Editor Body (Optional Quick Sidebar + Center Stage); anchors the AI launcher */}
      <div className="ig-editor-chrome relative flex flex-1 min-h-0 overflow-hidden">
        {sidebarOpen && (
          <aside
            className={
              isCompactEditor
                ? 'fixed inset-y-12 left-0 z-40 w-[min(280px,84vw)] border-r border-line bg-surface flex flex-col shadow-2xl'
                : 'w-60 shrink-0 border-r border-line bg-surface flex flex-col'
            }
          >
            <div className="p-2.5 border-b border-line space-y-2">
              <div className="grid grid-cols-2 gap-1.5">
                <Button size="sm" variant="soft" leadingIcon={<Plus size={13} />} onClick={() => handleCreateNew('grid')}>
                  网格报表
                </Button>
                <Button size="sm" variant="secondary" leadingIcon={<Plus size={13} />} onClick={() => handleCreateNew('form')}>
                  单据套打
                </Button>
              </div>
              <div className="relative">
                <Search size={14} className="text-fg-muted absolute left-2.5 top-1/2 -translate-y-1/2 pointer-events-none" />
                <input
                  value={sidebarQuery}
                  onChange={(e) => setSidebarQuery(e.target.value)}
                  placeholder={sidebarSource === 'mine' ? '搜索我的报表...' : '搜索官方样板...'}
                  className="w-full h-8 pl-8 pr-2 text-xs rounded-lg border border-line bg-canvas text-fg focus:bg-surface focus:border-brand focus:outline-none"
                />
              </div>
              <Segmented
                size="sm"
                className="w-full"
                value={sidebarSource}
                onValueChange={(v) => setSidebarSource(v as 'mine' | 'samples')}
                options={[
                  { value: 'mine', label: `我的 ${templates.filter((t) => !t.isBuiltin).length}` },
                  { value: 'samples', label: `样板 ${templates.filter((t) => t.isBuiltin).length}` },
                ]}
              />
            </div>

            <div className="flex-1 overflow-y-auto p-2 space-y-1">
              {filteredSidebarTemplates.map((item) => {
                const isAct = item.id === activeId;
                return (
                  <div
                    key={item.id}
                    onClick={() => {
                      navigate(`/editor/${encodeURIComponent(item.id)}`);
                      if (isCompactEditor) setSidebarOpen(false);
                    }}
                    className={`group rounded-lg p-2 cursor-pointer border transition-colors ${
                      isAct
                        ? 'bg-brand-soft border-brand-border'
                        : 'bg-surface border-transparent hover:bg-muted hover:border-line'
                    }`}
                  >
                    <div className="flex items-start justify-between gap-1">
                      <div className="flex items-center gap-1.5 min-w-0">
                        {item.mode === 'grid' ? (
                          <FileSpreadsheet size={14} className="text-brand shrink-0" />
                        ) : (
                          <LayoutGrid size={14} className="text-fg-muted shrink-0" />
                        )}
                        <span className={`text-xs font-semibold truncate ${isAct ? 'text-brand' : 'text-fg'}`}>
                          {item.name}
                        </span>
                      </div>
                      {!item.isBuiltin && (
                        <button
                          type="button"
                          onClick={(e) => handleDelete(item.id, e)}
                          className="opacity-0 group-hover:opacity-100 text-fg-muted hover:text-rose-600 cursor-pointer"
                        >
                          <Trash2 size={12} />
                        </button>
                      )}
                    </div>
                    <div className="mt-1 flex items-center gap-1.5 text-[10px] text-fg-muted">
                      <span className="font-mono">{item.paper}</span>
                    </div>
                  </div>
                );
              })}
            </div>
          </aside>
        )}

        {/* Center Active Stage */}
        {/* Keyed by template so per-template UI state (selection, locks, test data) never leaks across templates. */}
        {tpl ? (
          viewMode === 'design' ? (
            tpl.mode === 'grid' ? (
              <GridDesigner
                key={activeId}
                template={tpl}
                onChange={updateTemplate}
                zoom={zoom}
                onSelectionChange={(cells) => setAiSelection(cells ? { cells } : null)}
              />
            ) : (
              <FormDesigner
                key={activeId}
                template={tpl}
                onChange={updateTemplate}
                onSnapshot={pushHistorySnapshot}
                zoom={zoom}
                onSelectionChange={(ids) => setAiSelection(ids && ids.length > 0 ? { elements: ids } : null)}
              />
            )
          ) : viewMode === 'preview' ? (
            <LayoutPreview
              key={activeId}
              template={tpl}
              zoom={zoom}
              agent={agentStatus}
              cloudMode={isCloudMode}
              onAgentStatusChange={setAgentStatus}
            />
          ) : (
            <div className="flex-1 flex flex-col bg-slate-950 p-4 overflow-hidden min-w-0">
              <div className="flex items-center justify-between mb-2 text-xs">
                <span className="text-slate-400 font-mono flex items-center gap-1.5">
                  <Code size={14} /> 模板定义源码 (.ig.json)
                </span>
                <button
                  type="button"
                  onClick={() => {
                    if (applyJsonDraft()) setViewMode('preview');
                  }}
                  className="px-3 py-1 rounded-lg bg-indigo-600 text-white font-medium hover:bg-indigo-500 cursor-pointer"
                >
                  应用源码并预览
                </button>
              </div>
              {jsonErr && <div className="mb-2 text-xs text-rose-400 font-mono">{jsonErr}</div>}
              <textarea
                value={jsonDraft}
                onChange={(e) => setJsonDraft(e.target.value)}
                spellCheck={false}
                className="flex-1 bg-slate-900 text-emerald-300 font-mono text-xs p-4 rounded-lg border border-slate-800 focus:outline-none resize-none"
              />
            </div>
          )
        ) : editorLoadError ? (
          <div className="flex-1 flex flex-col items-center justify-center gap-3 text-sm text-slate-500">
            <span>{editorLoadError}</span>
            <div className="flex items-center gap-2">
              <button type="button" onClick={() => handleCreateNew('grid')} className="tk-btn-outline">
                <Plus size={14} /> 新建网格报表
              </button>
              <button type="button" onClick={() => handleCreateNew('form')} className="tk-btn-outline">
                <Plus size={14} /> 新建单据套打
              </button>
              <button type="button" onClick={() => setMarketOpen(true)} className="tk-btn-outline">
                <Store size={14} /> 行业模板市场
              </button>
            </div>
          </div>
        ) : (
          <div className="flex-1 flex items-center justify-center text-slate-400 text-sm gap-2">
            <Loader2 size={16} className="animate-spin text-indigo-600" />
            <span>正在加载报表模板...</span>
          </div>
        )}

        {/* Tokeny AI assistant: docked right panel (resizable), floating window or launcher */}
        <CopilotWorkspace
          open={agentOpen}
          onOpenChange={setAgentOpen}
          onStreamingChange={setAgentBusy}
          scopeKey={copilotScopeKey(copilotOwner, activeId)}
          carryFromScopeKey={copilotCarryFrom}
          template={tpl}
          templateId={activeId}
          selection={viewMode === 'design' ? aiSelection : null}
          authConfig={authConfig}
          aiQuota={aiQuota}
          onRefreshQuota={refreshAIQuota}
          onApplyTemplate={applyAgentTemplate}
          onRevertTemplate={(base) => {
            updateTemplate(base);
            flash('已撤销 AI 本次修改（Ctrl+Z 可恢复）');
          }}
        />
      </div>

      {/* Unified 28px EditorStatusBar + ZoomControlBar */}
      <EditorStatusBar
        left={
          <div className="flex items-center gap-2 min-w-0">
            <span className="inline-flex items-center gap-1.5 shrink-0">
              <span className="h-1.5 w-1.5 rounded-full bg-emerald-500" />
              {!isCompactEditor && <span>就绪</span>}
            </span>
            <span className="truncate text-fg-secondary">
              {tpl
                ? `${tpl.mode === 'grid' ? '网格' : '套打'} · ${tpl.pageSetup.paper} (${tpl.pageSetup.widthMm}×${tpl.pageSetup.heightMm}mm)`
                : '准备就绪'}
            </span>
            {statusMsg && !isCompactEditor && (
              <span className="truncate max-w-[240px] font-medium text-brand">{statusMsg}</span>
            )}
          </div>
        }
        right={
          <div className="flex items-center gap-2 shrink-0">
            <ZoomControlBar
              zoom={zoom / 100}
              min={0.5}
              max={2}
              onChange={(z) => setZoom(Math.round(z * 100))}
            />
            {!isCompactEditor && <span className="text-fg-dim">Tokeny · 墨格</span>}
          </div>
        }
      />

      {/* Version History Dialog */}
      <Dialog
        open={versionsOpen}
        onOpenChange={(v) => { if (!v) setVersionsOpen(false); }}
        title="历史版本记录"
        description="点击任意历史快照即可恢复模板内容。"
        size="sm"
      >
        <div className="max-h-80 overflow-y-auto space-y-1.5 text-xs">
          {versions.length === 0 ? (
            <div className="py-8 text-center text-fg-muted">当前模板暂无历史保存记录</div>
          ) : (
            versions.map((v) => (
              <button
                key={v.id}
                type="button"
                onClick={() => restoreVersion(v.version)}
                className="w-full text-left px-3 py-2.5 rounded-xl border border-line hover:border-brand-border hover:bg-brand-soft/50 flex items-center justify-between transition-colors cursor-pointer"
              >
                <span className="font-mono font-semibold text-brand">版本 v{v.version}</span>
                <span className="text-[11px] text-fg-muted font-mono">
                  {v.createdAt.slice(0, 19).replace('T', ' ')}
                </span>
              </button>
            ))
          )}
        </div>
      </Dialog>

      {sharedModals}
    </div>
  );
}

function formatSyncTime(ts: number): string {
  const d = new Date(ts);
  const sameDay = d.toDateString() === new Date().toDateString();
  const hm = `${String(d.getHours()).padStart(2, '0')}:${String(d.getMinutes()).padStart(2, '0')}`;
  return sameDay ? hm : `${d.getMonth() + 1}-${d.getDate()} ${hm}`;
}

/** Sync state of the open report, next to its title: 同步中 / 待同步 / 已同步 / 同步失败（重试）. */
function SyncStatus({
  saving,
  dirty,
  waitingForAI,
  error,
  lastSyncedAt,
  onRetry,
}: {
  saving: boolean;
  dirty: boolean;
  waitingForAI: boolean;
  error: string | null;
  lastSyncedAt: number | null;
  onRetry: () => void;
}) {
  const base = 'shrink-0 inline-flex items-center gap-1 text-[11px] font-medium whitespace-nowrap';
  if (saving) {
    return (
      <span className={`${base} text-indigo-600`}>
        <Loader2 size={12} className="animate-spin" />
        同步中
      </span>
    );
  }
  if (error) {
    return (
      <button
        type="button"
        onClick={onRetry}
        title={`同步失败：${error}\n点击立即重试（稍后也会自动重试）`}
        className={`${base} px-1.5 py-0.5 rounded-md bg-rose-50 text-rose-600 border border-rose-200 hover:bg-rose-100 cursor-pointer`}
      >
        <CloudOff size={12} />
        同步失败 · 重试
      </button>
    );
  }
  if (dirty) {
    return (
      <span className={`${base} text-amber-600`} title={waitingForAI ? 'AI 助手完成后自动同步' : '停止编辑后自动同步，也可按 Ctrl+S'}>
        <span className="h-1.5 w-1.5 rounded-full bg-amber-500" />
        {waitingForAI ? 'AI 修改中 · 完成后同步' : '待同步'}
      </span>
    );
  }
  return (
    <span className={`${base} text-slate-400`} title={lastSyncedAt ? `最近同步 ${new Date(lastSyncedAt).toLocaleString()}` : '已同步'}>
      <Cloud size={12} className="text-emerald-500" />
      {lastSyncedAt ? `已同步 ${formatSyncTime(lastSyncedAt)}` : '已同步'}
    </span>
  );
}
