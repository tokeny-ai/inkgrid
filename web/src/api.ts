import type { LayoutDocument, Template, TemplateSummary } from './types';

const API_BASE = '';
const AGENT_BASE = 'http://127.0.0.1:19527';

const LS_TOKEN_KEY = 'inkgrid_saas_token';
const LS_WORKSPACE_KEY = 'inkgrid_saas_workspace';

export const saasSession = {
  getToken: () => localStorage.getItem(LS_TOKEN_KEY) || '',
  setToken: (tok: string) => {
    if (tok) localStorage.setItem(LS_TOKEN_KEY, tok);
    else localStorage.removeItem(LS_TOKEN_KEY);
  },
  getWorkspaceId: () => localStorage.getItem(LS_WORKSPACE_KEY) || '',
  setWorkspaceId: (id: string) => {
    if (id) localStorage.setItem(LS_WORKSPACE_KEY, id);
    else localStorage.removeItem(LS_WORKSPACE_KEY);
  },
  clear: () => {
    localStorage.removeItem(LS_TOKEN_KEY);
    localStorage.removeItem(LS_WORKSPACE_KEY);
  },
};

function tenantHeaders(extra?: HeadersInit): Record<string, string> {
  const out: Record<string, string> = {};
  const tok = saasSession.getToken();
  const ws = saasSession.getWorkspaceId();
  if (tok) out['Authorization'] = `Bearer ${tok}`;
  if (ws) out['X-Workspace-ID'] = ws;
  if (extra && !Array.isArray(extra) && !(extra instanceof Headers)) {
    Object.assign(out, extra);
  }
  return out;
}

/** Fired on window when the server rejects the session (401) so the app can send the user to login. */
export const AUTH_EXPIRED_EVENT = 'inkgrid:auth-expired';

// 401 from these means "wrong credentials / not logged in yet", not an expired session.
const AUTH_PROBE_PATHS = ['/api/v1/auth/me', '/api/v1/auth/login', '/api/v1/auth/register'];

/** fetch against the InkGrid API with session cookie + tenant headers; reports expired sessions. */
async function apiFetch(url: string, init?: RequestInit): Promise<Response> {
  const resp = await fetch(API_BASE + url, {
    credentials: 'same-origin',
    ...init,
    headers: tenantHeaders(init?.headers),
  });
  if (resp.status === 401 && !AUTH_PROBE_PATHS.some((p) => url.startsWith(p))) {
    window.dispatchEvent(new CustomEvent(AUTH_EXPIRED_EVENT));
  }
  return resp;
}

export type ApiError = Error & { code?: string; status?: number };

/** Builds an Error from a failed response's `{error: {code, message}}` body (or `fallback` when absent). */
async function responseError(resp: Response, fallback: string): Promise<ApiError> {
  const data = await resp.json().catch(() => null);
  const err: ApiError = new Error(data?.error?.message || `${fallback} (HTTP ${resp.status})`);
  err.code = data?.error?.code;
  err.status = resp.status;
  return err;
}

async function jsonFetch<T>(
  url: string,
  init?: Omit<RequestInit, 'headers'> & { headers?: Record<string, string> },
): Promise<T> {
  const resp = await apiFetch(url, { ...init, headers: { 'Content-Type': 'application/json', ...init?.headers } });
  if (!resp.ok) throw await responseError(resp, '请求失败');
  return (await resp.json().catch(() => ({}))) as T;
}

export interface AuthConfig {
  ssoEnabled: boolean;
  saasMode: boolean;
  providerName: string;
  managedAiOnly: boolean;
  defaultAiModel: string;
  rechargeUrl: string;
}

export interface AuthUser {
  id: string;
  name: string;
  displayName: string;
  email: string;
  avatarUrl?: string;
  mobileMasked?: string;
  provider?: string;
  keyLast4?: string;
}

export interface AuthMeResponse {
  authenticated: boolean;
  user?: AuthUser;
  workspace?: SaaSWorkspace;
}

export interface AIModelOption {
  id: string;
  owned_by?: string;
  /** Gateway catalog flags, e.g. `input_image` (accepts images). */
  capabilities?: Record<string, boolean>;
  /** Context window in tokens. */
  maxContext?: number;
}

/** Body of `POST /api/v1/ai/agent`. */
export interface AIAgentRequest {
  prompt: string;
  history?: { role: 'user' | 'assistant'; content: string }[];
  /** The live editor template. */
  template?: Template;
  templateId?: string;
  selection?: { cells?: string[]; elements?: string[] };
  /** Image data URLs, at most 4. */
  images?: string[];
  model?: string;
  /** Own model key (BYOK); ignored when AI is managed. */
  provider?: { baseUrl: string; apiKey: string; model: string };
  modelVision?: boolean;
  contextWindow?: number;
}

export interface AIQuota {
  enabled: boolean;
  activated?: boolean;
  status?: string;
  pointsBalance?: number;
  subscriptionAvailablePoints?: number;
  totalAvailablePoints?: number;
  pointsPerCny?: number;
  /** Ledger points per displayed credit (100 on tokeny-ai.com). */
  pointsPerCredit?: number;
  rechargeUrl?: string;
  defaultModel?: string;
  models?: (AIModelOption | string)[];
}

export interface SaaSPlanSpec {
  tier: 'free' | 'pro' | 'team' | 'enterprise';
  name: string;
  priceMonthlyCny: number;
  monthlyRenderLimit: number;
  maxCustomTemplates: number;
  maxBatchSize: number;
  maxApiKeys: number;
  rpmLimit: number;
  aiMonthlyLimit: number;
  watermarkEnabled: boolean;
  allowPrivateSql: boolean;
  highlights: string[];
}

export interface SaaSWorkspace {
  id: string;
  name: string;
  slug: string;
  kind?: 'personal' | 'team';
  myRole?: 'owner' | 'editor' | 'viewer';
  memberCount?: number;
  plan: 'free' | 'pro' | 'team' | 'enterprise';
  monthlyRenderLimit: number;
  maxCustomTemplates: number;
  maxBatchSize: number;
  maxApiKeys: number;
  rpmLimit: number;
  aiMonthlyLimit: number;
  watermarkEnabled: boolean;
  watermarkText?: string;
  watermarkOpacity?: number;
  watermarkAngle?: number;
  createdAt: string;
}

export interface SaaSOverview {
  saasMode: boolean;
  ssoEnabled?: boolean;
  authMode: string;
  user: { id: string; email: string; displayName: string } | null;
  workspace: SaaSWorkspace;
  workspaces: SaaSWorkspace[];
  usage: {
    workspaceId: string;
    month: string;
    renderCount: number;
    pagesCount: number;
    aiCalls: number;
    batchJobs: number;
    customTemplates: number;
    activeApiKeys: number;
  };
  plans: SaaSPlanSpec[];
  apiKeys: {
    id: string;
    name: string;
    keyPrefix: string;
    scopes: string;
    status: string;
    lastUsedAt?: string;
    createdAt: string;
  }[];
  recentAudits: {
    id: string;
    templateId: string;
    format: string;
    pages: number;
    durationMs: number;
    status: string;
    createdAt: string;
  }[];
}

export interface WorkspaceMemberItem {
  userId: string;
  displayName: string;
  email: string;
  role: 'owner' | 'editor' | 'viewer';
  joinedAt: string;
}

export interface UserSearchItem {
  id: string;
  displayName: string;
  email: string;
  memberRole?: string;
}

export interface AuditLogEntry {
  id: string;
  workspaceId: string;
  chainSeq: number;
  eventType: string;
  riskLevel: 'L1' | 'L2' | 'L3' | string;
  actorId: string;
  actorName?: string;
  actorKind: string;
  targetType?: string;
  targetId?: string;
  result: string;
  detail?: string;
  prevHash?: string;
  entryHash?: string;
  createdAt: string;
}

export interface AuditVerifyResult {
  intact: boolean;
  verifiedCount: number;
  brokenAtSeq?: number;
  reason?: string;
}

export interface InviteLinkItem {
  id: string;
  workspaceId: string;
  role: 'editor' | 'viewer';
  createdBy: string;
  createdByName: string;
  expiresAt: number;
  maxUses: number;
  useCount: number;
  revoked: boolean;
  createdAt: string;
  token?: string;
}

export interface InviteLinkPreview {
  workspaceId: string;
  workspaceName: string;
  role: 'editor' | 'viewer';
  inviterName: string;
  alreadyMember: boolean;
  expiresAt: number;
}

export interface ExcelBatchPreview {
  filename: string;
  headers: string[];
  totalRows: number;
  maxBatchSize: number;
  primaryDS: string;
  templateFields: string[];
  autoMapping: Record<string, string>;
  previewRows: Record<string, unknown>[];
}

export const api = {
  health: () => jsonFetch<{ status: string; version: string; fonts: string[] }>('/api/v1/health'),

  listTemplates: async (mode?: string): Promise<TemplateSummary[]> => {
    const q = mode ? `?mode=${encodeURIComponent(mode)}` : '';
    const res = await jsonFetch<{ items: TemplateSummary[] }>(`/api/v1/templates${q}`);
    return res.items || [];
  },

  getTemplate: (id: string) => jsonFetch<TemplateSummary>(`/api/v1/templates/${id}`),

  createTemplate: (tpl: Template) =>
    jsonFetch<TemplateSummary>('/api/v1/templates', { method: 'POST', body: JSON.stringify(tpl) }),

  updateTemplate: (id: string, tpl: Template) =>
    jsonFetch<TemplateSummary>(`/api/v1/templates/${id}`, { method: 'PUT', body: JSON.stringify(tpl) }),

  deleteTemplate: (id: string) => jsonFetch<{ deleted: boolean }>(`/api/v1/templates/${id}`, { method: 'DELETE' }),

  renderInlineIR: (
    template: Template,
    datasets?: Record<string, unknown>,
    printOffset?: { x: number; y: number },
  ) =>
    jsonFetch<LayoutDocument>('/api/v1/render/inline', {
      method: 'POST',
      body: JSON.stringify({ format: 'ir', template, datasets, printOffset }),
    }),

  renderInlineSVG: async (
    template: Template,
    page: number,
    datasets?: Record<string, unknown>,
    printOffset?: { x: number; y: number },
  ): Promise<string> => {
    const resp = await apiFetch('/api/v1/render/inline', {
      method: 'POST',
      headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify({ format: 'svg', page, template, datasets, printOffset }),
    });
    if (!resp.ok) throw await responseError(resp, '预览渲染失败');
    return resp.text();
  },

  renderInlineBinary: async (
    template: Template,
    format: 'pdf' | 'xlsx' | 'png',
    datasets?: Record<string, unknown>,
    printOffset?: { x: number; y: number },
    printBackground?: boolean,
    page?: number,
  ): Promise<Blob> => {
    const resp = await apiFetch('/api/v1/render/inline', {
      method: 'POST',
      headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify({ format, page, template, datasets, printOffset, printBackground }),
    });
    if (!resp.ok) throw await responseError(resp, `${format.toUpperCase()} 导出失败`);
    return resp.blob();
  },

  uploadAsset: async (file: File): Promise<{ id: string; name: string; contentType: string }> => {
    const fd = new FormData();
    fd.append('file', file);
    const resp = await apiFetch('/api/v1/assets', { method: 'POST', body: fd });
    if (resp.status === 415) throw new Error('不支持的文件格式：图片仅支持 PNG / JPEG / GIF，字体仅支持 TTF');
    if (!resp.ok) throw await responseError(resp, '上传失败');
    return resp.json();
  },

  listDatasources: async () => {
    const res = await jsonFetch<{ items: { id: string; name: string; type: string; settings: Record<string, unknown> }[] }>('/api/v1/datasources');
    return res.items || [];
  },

  saveDatasource: (name: string, type: string, settings: Record<string, unknown>) =>
    jsonFetch<{ id: string; name: string; type: string }>('/api/v1/datasources', {
      method: 'POST',
      body: JSON.stringify({ name, type, settings }),
    }),

  testDatasource: (id: string) => jsonFetch<{ ok: boolean }>(`/api/v1/datasources/${id}/test`, { method: 'POST' }),

  deleteDatasource: (id: string) => jsonFetch<{ deleted: boolean }>(`/api/v1/datasources/${id}`, { method: 'DELETE' }),

  introspectDatasource: (id: string) =>
    jsonFetch<{ tables: { name: string; columns: { name: string; type: string }[] }[] }>(`/api/v1/datasources/${id}/introspect`, { method: 'POST' }),

  previewDatasource: (id: string, query: string) =>
    jsonFetch<{ rows: Record<string, unknown>[]; count: number }>(`/api/v1/datasources/${id}/preview`, {
      method: 'POST',
      body: JSON.stringify({ query }),
    }),

  listVersions: async (templateId: string) => {
    const res = await jsonFetch<{ items: { id: string; version: number; createdAt: string }[] }>(`/api/v1/templates/${templateId}/versions`);
    return res.items || [];
  },

  restoreVersion: (templateId: string, version: number) =>
    jsonFetch<TemplateSummary>(`/api/v1/templates/${templateId}/versions/${version}/restore`, { method: 'POST' }),

  generateRedSeal: () => jsonFetch<{ assetId: string; dataUri: string }>('/api/v1/tools/seal', { method: 'POST' }),

  listMarketplace: (params?: { category?: string; mode?: string; tag?: string; q?: string }) => {
    const sp = new URLSearchParams();
    if (params?.category) sp.set('category', params.category);
    if (params?.mode) sp.set('mode', params.mode);
    if (params?.tag) sp.set('tag', params.tag);
    if (params?.q) sp.set('q', params.q);
    return jsonFetch<{
      items: {
        id: string;
        name: string;
        description: string;
        category: string;
        mode: 'grid' | 'form';
        paper: string;
        sizeLabel: string;
        tags: string[];
        featured: boolean;
      }[];
      categories: { name: string; count: number }[];
      total: number;
    }>(`/api/v1/marketplace?${sp.toString()}`);
  },

  installMarketplace: (id: string) => jsonFetch<TemplateSummary>(`/api/v1/marketplace/${id}/install`, { method: 'POST' }),

  /** Starts an agent run; resolves to the SSE body (events per the agent protocol) or throws the request error. */
  aiAgentStream: async (body: AIAgentRequest, signal: AbortSignal): Promise<ReadableStream<Uint8Array>> => {
    const resp = await apiFetch('/api/v1/ai/agent', {
      method: 'POST',
      headers: { 'Content-Type': 'application/json', Accept: 'text/event-stream' },
      body: JSON.stringify(body),
      signal,
    });
    if (!resp.ok) throw await responseError(resp, '智能体启动失败');
    if (!resp.body) throw new Error('浏览器不支持流式响应');
    return resp.body;
  },

  // ---- SSO & Managed AI Quota APIs ----
  authConfig: () => jsonFetch<AuthConfig>('/api/v1/auth/config'),

  authMe: async (): Promise<AuthMeResponse> => {
    const resp = await fetch(`${API_BASE}/api/v1/auth/me`, {
      credentials: 'same-origin',
      headers: tenantHeaders(),
    });
    if (resp.status === 401) {
      return { authenticated: false };
    }
    const data = await resp.json().catch(() => ({}));
    if (!resp.ok) {
      return { authenticated: false };
    }
    return data as AuthMeResponse;
  },

  authLogout: () => jsonFetch<{ ok: boolean }>('/api/v1/auth/logout', { method: 'POST' }),

  aiQuota: () => jsonFetch<AIQuota>('/api/v1/ai/quota'),

  // ---- SaaS Cloud Console APIs ----
  saasOverview: () => jsonFetch<SaaSOverview>('/api/v1/saas/overview'),

  authRegister: (payload: { email: string; displayName: string; password: string; workspaceName?: string }) =>
    jsonFetch<{ token: string; user: { id: string; email: string; displayName: string }; workspace: SaaSWorkspace }>('/api/v1/auth/register', {
      method: 'POST',
      body: JSON.stringify(payload),
    }),

  authLogin: (payload: { email: string; password: string }) =>
    jsonFetch<{ token: string; user: { id: string; email: string; displayName: string }; workspace: SaaSWorkspace; workspaces: SaaSWorkspace[] }>('/api/v1/auth/login', {
      method: 'POST',
      body: JSON.stringify(payload),
    }),

  createWorkspace: (name: string, plan: SaaSWorkspace['plan']) =>
    jsonFetch<SaaSWorkspace>('/api/v1/saas/workspaces', {
      method: 'POST',
      body: JSON.stringify({ name, plan }),
    }),

  updateWorkspacePlan: (plan: SaaSWorkspace['plan']) =>
    jsonFetch<SaaSWorkspace>('/api/v1/saas/plan', {
      method: 'POST',
      body: JSON.stringify({ plan }),
    }),

  createAPIKey: (name: string, scopes: string) =>
    jsonFetch<{ key: SaaSOverview['apiKeys'][0]; rawKey: string }>('/api/v1/saas/api-keys', {
      method: 'POST',
      body: JSON.stringify({ name, scopes }),
    }),

  revokeAPIKey: (id: string) => jsonFetch<{ revoked: boolean }>(`/api/v1/saas/api-keys/${id}`, { method: 'DELETE' }),

  // ---- Workspaces, Team Members & Invite Links (Unified Standard with DiagramForge) ----
  createTeamWorkspace: (name: string) =>
    jsonFetch<SaaSWorkspace>('/api/v1/workspaces', {
      method: 'POST',
      body: JSON.stringify({ name, kind: 'team' }),
    }),

  listWorkspaceMembers: async (workspaceId: string): Promise<WorkspaceMemberItem[]> => {
    const res = await jsonFetch<{ items: WorkspaceMemberItem[] }>(
      `/api/v1/workspaces/${encodeURIComponent(workspaceId)}/members`,
    );
    return res.items || [];
  },

  updateWorkspaceMemberRole: (workspaceId: string, userId: string, role: 'owner' | 'editor' | 'viewer') =>
    jsonFetch<{ updated: boolean }>(
      `/api/v1/workspaces/${encodeURIComponent(workspaceId)}/members/${encodeURIComponent(userId)}`,
      { method: 'PATCH', body: JSON.stringify({ role }) },
    ),

  removeWorkspaceMember: (workspaceId: string, userId: string) =>
    jsonFetch<{ removed: boolean }>(
      `/api/v1/workspaces/${encodeURIComponent(workspaceId)}/members/${encodeURIComponent(userId)}`,
      { method: 'DELETE' },
    ),

  listInviteLinks: async (workspaceId: string): Promise<InviteLinkItem[]> => {
    const res = await jsonFetch<{ items: InviteLinkItem[] }>(
      `/api/v1/workspaces/${encodeURIComponent(workspaceId)}/invite-links`,
    );
    return res.items || [];
  },

  createInviteLink: (
    workspaceId: string,
    payload: { role: 'editor' | 'viewer'; expiresInHours: number; maxUses: number },
  ) =>
    jsonFetch<InviteLinkItem>(`/api/v1/workspaces/${encodeURIComponent(workspaceId)}/invite-links`, {
      method: 'POST',
      body: JSON.stringify(payload),
    }),

  revokeInviteLink: (workspaceId: string, linkId: string) =>
    jsonFetch<{ revoked: boolean }>(
      `/api/v1/workspaces/${encodeURIComponent(workspaceId)}/invite-links/${encodeURIComponent(linkId)}`,
      { method: 'DELETE' },
    ),

  previewInviteLink: (token: string) =>
    jsonFetch<InviteLinkPreview>(`/api/v1/invite-links/${encodeURIComponent(token)}`),

  joinInviteLink: (token: string) =>
    jsonFetch<{ workspaceId: string; role: string; joined: boolean; changed: boolean }>(
      `/api/v1/invite-links/${encodeURIComponent(token)}/join`,
      { method: 'POST', body: JSON.stringify({}) },
    ),

  searchUsers: async (query: string, workspaceId?: string): Promise<UserSearchItem[]> => {
    const qs = new URLSearchParams({ q: query });
    if (workspaceId) qs.set('workspaceId', workspaceId);
    const res = await jsonFetch<{ items: UserSearchItem[] }>(`/api/v1/users/search?${qs.toString()}`);
    return res.items || [];
  },

  addWorkspaceMember: (workspaceId: string, userId: string, role: 'owner' | 'editor' | 'viewer') =>
    jsonFetch<WorkspaceMemberItem>(`/api/v1/workspaces/${encodeURIComponent(workspaceId)}/members`, {
      method: 'POST',
      body: JSON.stringify({ userId, role }),
    }),

  leaveWorkspace: (workspaceId: string) =>
    jsonFetch<{ left: boolean }>(`/api/v1/workspaces/${encodeURIComponent(workspaceId)}/leave`, {
      method: 'POST',
      body: JSON.stringify({}),
    }),

  updateWorkspaceSettings: (
    workspaceId: string,
    payload: {
      name?: string;
      watermarkEnabled?: boolean;
      watermarkText?: string;
      watermarkOpacity?: number;
      watermarkAngle?: number;
    },
  ) =>
    jsonFetch<SaaSWorkspace>(`/api/v1/workspaces/${encodeURIComponent(workspaceId)}/settings`, {
      method: 'PATCH',
      body: JSON.stringify(payload),
    }),

  listAuditLogs: async (workspaceId: string, action?: string, limit = 50): Promise<AuditLogEntry[]> => {
    const qs = new URLSearchParams({ limit: String(limit) });
    if (action?.trim()) qs.set('action', action.trim());
    const res = await jsonFetch<{ items: AuditLogEntry[] }>(
      `/api/v1/workspaces/${encodeURIComponent(workspaceId)}/audit-logs?${qs.toString()}`,
    );
    return res.items || [];
  },

  verifyAuditChain: (workspaceId: string) =>
    jsonFetch<AuditVerifyResult>(`/api/v1/workspaces/${encodeURIComponent(workspaceId)}/audit-logs/verify`, {
      method: 'POST',
      body: JSON.stringify({}),
    }),

  downloadAuditLogsCsv: async (workspaceId: string): Promise<void> => {
    const resp = await apiFetch(`/api/v1/workspaces/${encodeURIComponent(workspaceId)}/audit-logs/export.csv`);
    if (!resp.ok) throw await responseError(resp, '导出合规审计 CSV 失败');
    const blob = await resp.blob();
    const url = URL.createObjectURL(blob);
    const a = document.createElement('a');
    a.href = url;
    a.download = 'inkgrid-audit-logs.csv';
    a.click();
    setTimeout(() => URL.revokeObjectURL(url), 5000);
  },

  // ---- Excel / CSV Batch Print APIs ----
  /** Page-1 SVG preview of a saved template (sample data), for workspace thumbnails. */
  templatePreviewSVG: async (templateId: string, version: number): Promise<string> => {
    const resp = await apiFetch(`/api/v1/templates/${encodeURIComponent(templateId)}/preview.svg?v=${version}`);
    if (!resp.ok) throw await responseError(resp, '模板缩略图获取失败');
    return resp.text();
  },

  downloadSampleCSV: async (templateId: string, filename?: string, triggerDownload = true): Promise<Blob> => {
    const resp = await apiFetch(`/api/v1/templates/${templateId}/sample.csv`);
    if (!resp.ok) throw await responseError(resp, '获取示例 CSV 数据失败');
    const blob = await resp.blob();
    if (triggerDownload) {
      const url = URL.createObjectURL(blob);
      const a = document.createElement('a');
      a.href = url;
      a.download = `${filename || 'template'}_示例数据.csv`;
      a.click();
      setTimeout(() => URL.revokeObjectURL(url), 5000);
    }
    return blob;
  },

  previewExcelBatch: async (templateId: string, file: File): Promise<ExcelBatchPreview> => {
    const fd = new FormData();
    fd.append('file', file);
    const resp = await apiFetch(`/api/v1/templates/${templateId}/excel-batch/preview`, { method: 'POST', body: fd });
    if (!resp.ok) throw await responseError(resp, '解析表格失败');
    return (await resp.json()) as ExcelBatchPreview;
  },

  renderExcelBatchPDF: async (
    templateId: string,
    file: File,
    opts?: { mapping?: Record<string, string>; datasetName?: string; offsetX?: number; offsetY?: number },
  ): Promise<{ blob: Blob; pages: number; rows: number }> => {
    const fd = new FormData();
    fd.append('file', file);
    if (opts?.mapping) fd.append('mapping', JSON.stringify(opts.mapping));
    if (opts?.datasetName) fd.append('datasetName', opts.datasetName);
    if (opts?.offsetX) fd.append('offsetX', String(opts.offsetX));
    if (opts?.offsetY) fd.append('offsetY', String(opts.offsetY));
    const resp = await apiFetch(`/api/v1/templates/${templateId}/render/excel-batch`, { method: 'POST', body: fd });
    if (!resp.ok) throw await responseError(resp, 'Excel 批量套打渲染失败');
    const pages = Number(resp.headers.get('X-InkGrid-Pages') || '1');
    const rows = Number(resp.headers.get('X-InkGrid-Rows') || '1');
    return { blob: await resp.blob(), pages, rows };
  },
};

export interface AgentStatus {
  online: boolean;
  /** This page's origin holds a valid pairing token for the local agent. */
  paired: boolean;
  version?: string;
  platform?: string;
}

/** Thrown when the agent rejects this page's token (never paired, or pairing revoked on the agent). */
export class AgentUnpairedError extends Error {}

// The agent binds tokens to the page origin; one token per agent address.
const AGENT_TOKEN_KEY = `inkgrid_agent_token:${AGENT_BASE}`;

function agentTokenHeader(): Record<string, string> {
  const tok = localStorage.getItem(AGENT_TOKEN_KEY);
  return tok ? { 'X-Agent-Token': tok } : {};
}

async function agentFetch(
  path: string,
  init?: Omit<RequestInit, 'headers'> & { headers?: Record<string, string> },
): Promise<Response> {
  const r = await fetch(`${AGENT_BASE}${path}`, { ...init, headers: { ...init?.headers, ...agentTokenHeader() } });
  if (r.status === 401 || r.status === 403) {
    localStorage.removeItem(AGENT_TOKEN_KEY);
    const d = await r.json().catch(() => ({}));
    throw new AgentUnpairedError(d.error || '本机打印代理未配对，请先完成配对');
  }
  return r;
}

// Local silent print agent client (inkgrid-agent on 127.0.0.1:19527). Every call except health and
// pairing needs the X-Agent-Token obtained through the D07 pairing flow.
export const printAgent = {
  check: async (): Promise<AgentStatus> => {
    try {
      const ctrl = new AbortController();
      const t = setTimeout(() => ctrl.abort(), 1200);
      const r = await fetch(`${AGENT_BASE}/v1/health`, { signal: ctrl.signal, headers: agentTokenHeader() });
      clearTimeout(t);
      if (!r.ok) return { online: false, paired: false };
      const d = await r.json();
      if (!d.paired) localStorage.removeItem(AGENT_TOKEN_KEY);
      return { online: true, paired: !!d.paired, version: d.version, platform: d.platform };
    } catch {
      return { online: false, paired: false };
    }
  },
  /** Starts pairing: the agent shows a one-time 6-digit code on this computer. */
  requestPairing: async (): Promise<void> => {
    const r = await fetch(`${AGENT_BASE}/v1/pair`, { method: 'POST' });
    if (r.status !== 202) {
      const d = await r.json().catch(() => ({}));
      throw new Error(d.error || `发起配对失败 (${r.status})`);
    }
  },
  /** Completes pairing with the code shown by the agent and stores the origin-bound token. */
  confirmPairing: async (code: string): Promise<void> => {
    const r = await fetch(`${AGENT_BASE}/v1/pair`, {
      method: 'POST',
      headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify({ code: code.trim() }),
    });
    const d = await r.json().catch(() => ({}));
    if (!r.ok || !d.token) throw new Error(d.error || `配对失败 (${r.status})`);
    localStorage.setItem(AGENT_TOKEN_KEY, d.token);
  },
  listPrinters: async (): Promise<{ name: string; isDefault: boolean; calibration: { offsetXMm: number; offsetYMm: number } }[]> => {
    const r = await agentFetch('/v1/printers');
    if (!r.ok) throw new Error(`获取打印机列表失败 (${r.status})`);
    const d = await r.json();
    return d.printers || [];
  },
  silentPrintPDF: async (pdfBlob: Blob, printer: string, copies = 1) => {
    const q = new URLSearchParams({ printer, copies: String(copies) });
    const r = await agentFetch(`/v1/print/pdf?${q.toString()}`, {
      method: 'POST',
      headers: { 'Content-Type': 'application/pdf' },
      body: pdfBlob,
    });
    const d = await r.json().catch(() => ({}));
    if (!r.ok) throw new Error(d.error || `静默打印失败 (${r.status})`);
    return d;
  },
};
