import React, { useCallback, useEffect, useState } from 'react';
import {
  AlertTriangle,
  Check,
  CheckCircle2,
  Copy,
  Download,
  FileCheck2,
  KeyRound,
  Link2,
  Loader2,
  Lock,
  LogOut,
  Plus,
  RefreshCw,
  Search,
  Share2,
  ShieldCheck,
  Trash2,
  UserPlus,
  Users,
  X,
} from 'lucide-react';
import {
  Alert,
  Avatar,
  Badge,
  Button,
  ConfirmDialog,
  Dialog,
  Input,
  Segmented,
  Select,
  Switch,
} from '@tokeny/ui';
import {
  api,
  type AuditLogEntry,
  type AuditVerifyResult,
  type InviteLinkItem,
  type InviteLinkPreview,
  type SaaSOverview,
  type SaaSWorkspace,
  type UserSearchItem,
  type WorkspaceMemberItem,
} from '../api';
import { formatDisplayEmail } from '../tokeny';
import { TokenyLogoMark } from './TokenyHeader';

export type WorkspaceAdminTab = 'members' | 'keys' | 'audit' | 'security';

export function isPersonalSpace(ws: Pick<SaaSWorkspace, 'id' | 'kind'> | null | undefined): boolean {
  if (!ws) return true;
  if (ws.kind === 'team') return false;
  return true;
}

export function roleDisplayLabel(role?: string): string {
  const r = (role || '').toLowerCase();
  if (r === 'owner' || r === 'admin') return '所有者';
  if (r === 'viewer') return '只读访客';
  return '编辑者';
}

function roleBadgeTone(role?: string): 'brand' | 'success' | 'neutral' {
  const r = (role || '').toLowerCase();
  if (r === 'owner' || r === 'admin') return 'brand';
  if (r === 'viewer') return 'neutral';
  return 'success';
}

export function formatInviteExpiry(expiresAt: number): string {
  if (!expiresAt) return '永久有效';
  const diff = expiresAt - Date.now();
  if (diff <= 0) return '已过期';
  const hours = Math.round(diff / 3600000);
  if (hours < 24) return `约 ${Math.max(1, hours)} 小时后`;
  return `约 ${Math.round(hours / 24)} 天后`;
}

function formatDateTime(ts?: string | number): string {
  if (!ts) return '—';
  try {
    const d = typeof ts === 'number' ? new Date(ts) : new Date(ts);
    if (Number.isNaN(d.getTime())) return '—';
    return d.toLocaleString('zh-CN', {
      month: '2-digit',
      day: '2-digit',
      hour: '2-digit',
      minute: '2-digit',
      second: '2-digit',
    });
  } catch {
    return '—';
  }
}

export function buildJoinUrl(origin: string, token: string): string {
  return `${origin.replace(/\/+$/, '')}/join#token=${encodeURIComponent(token)}`;
}

const WORKSPACE_ROLE_OPTIONS = [
  { value: 'owner', label: '管理员' },
  { value: 'editor', label: '可编辑' },
  { value: 'viewer', label: '只读' },
];

const EXPIRY_OPTIONS = [
  { value: '24', label: '有效期 24 小时' },
  { value: '168', label: '有效期 7 天' },
  { value: '720', label: '有效期 30 天' },
  { value: '0', label: '永久有效' },
];

const MAX_USES_OPTIONS = [
  { value: '0', label: '不限次数' },
  { value: '1', label: '仅 1 次' },
  { value: '5', label: '最多 5 次' },
  { value: '20', label: '最多 20 次' },
];

const INVITE_ROLE_OPTIONS = [
  { value: 'editor', label: '可编辑' },
  { value: 'viewer', label: '只读' },
];

const KEY_SCOPE_OPTIONS: ReadonlyArray<{ id: 'render' | 'template' | 'ai'; label: string }> = [
  { id: 'render', label: '渲染导出 (render)' },
  { id: 'template', label: '模板读写 (template)' },
  { id: 'ai', label: 'AI 助手 (ai)' },
];

// ============================================================================
// 1. CreateTeamDialog (matches DiagramForge CreateTeamGroupDialog)
// ============================================================================
export const CreateTeamDialog: React.FC<{
  open: boolean;
  onClose: () => void;
  onCreated: (ws: SaaSWorkspace) => void;
}> = ({ open, onClose, onCreated }) => {
  const [name, setName] = useState('');
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState('');

  useEffect(() => {
    if (!open) {
      setName('');
      setError('');
    }
  }, [open]);

  const submit = async (e: React.FormEvent) => {
    e.preventDefault();
    const trimmed = name.trim();
    if (!trimmed || busy) return;
    setBusy(true);
    setError('');
    try {
      const ws = await api.createTeamWorkspace(trimmed);
      onCreated(ws);
      onClose();
    } catch (err) {
      setError(err instanceof Error ? err.message : '创建团队失败，请稍后重试');
    } finally {
      setBusy(false);
    }
  };

  return (
    <Dialog
      open={open}
      onOpenChange={(next) => !next && onClose()}
      size="sm"
      title={
        <span className="inline-flex items-center gap-2">
          <Users className="h-4 w-4 text-brand" />
          新建团队空间
        </span>
      }
      description="独立于你的个人空间，用于团队共享报表、数据源与协作管理。"
      footer={
        <>
          <Button variant="secondary" size="sm" onClick={onClose}>
            取消
          </Button>
          <Button
            variant="primary"
            size="sm"
            loading={busy}
            disabled={!name.trim()}
            onClick={(e) => void submit(e as unknown as React.FormEvent)}
          >
            创建团队
          </Button>
        </>
      }
    >
      <form onSubmit={(e) => void submit(e)} className="space-y-3">
        <Input
          autoFocus
          size="md"
          label="团队名称"
          value={name}
          onChange={(e) => setName(e.target.value)}
          maxLength={64}
          placeholder="例如：财务分析团队 / 供应链单据中心"
        />
        {error && <Alert tone="danger" title={error} />}
      </form>
    </Dialog>
  );
};

// ============================================================================
// 2. UserSearchAddSection (matches DiagramForge UserSearchAdd)
// ============================================================================
const UserSearchAddSection: React.FC<{
  workspaceId: string;
  existingMemberIds: Set<string>;
  onAdded: () => Promise<void>;
  onNotice: (msg: string) => void;
  onError: (msg: string) => void;
}> = ({ workspaceId, existingMemberIds, onAdded, onNotice, onError }) => {
  const [query, setQuery] = useState('');
  const [role, setRole] = useState<'owner' | 'editor' | 'viewer'>('editor');
  const [results, setResults] = useState<UserSearchItem[]>([]);
  const [searching, setSearching] = useState(false);
  const [addingId, setAddingId] = useState<string | null>(null);
  const [addedIds, setAddedIds] = useState<string[]>([]);

  const trimmed = query.trim();
  useEffect(() => {
    if (!trimmed) {
      setResults([]);
      setSearching(false);
      return;
    }
    let cancelled = false;
    setSearching(true);
    const timer = window.setTimeout(() => {
      void api
        .searchUsers(trimmed, workspaceId)
        .then((items) => {
          if (!cancelled) setResults(items);
        })
        .catch(() => {
          if (!cancelled) setResults([]);
        })
        .finally(() => {
          if (!cancelled) setSearching(false);
        });
    }, 260);
    return () => {
      cancelled = true;
      window.clearTimeout(timer);
    };
  }, [trimmed, workspaceId]);

  const handleAdd = async (u: UserSearchItem) => {
    if (addingId) return;
    setAddingId(u.id);
    try {
      await api.addWorkspaceMember(workspaceId, u.id, role);
      setAddedIds((prev) => [...prev, u.id]);
      await onAdded();
      onNotice(`已添加成员「${u.displayName || u.email || '成员'}」（${roleDisplayLabel(role)}）`);
    } catch (err) {
      onError(err instanceof Error ? err.message : '添加成员失败');
    } finally {
      setAddingId(null);
    }
  };

  return (
    <div className="rounded-xl border border-line bg-subtle/40 p-3.5 space-y-2.5">
      <div className="flex items-center gap-1.5 text-xs font-semibold text-fg">
        <UserPlus className="h-3.5 w-3.5 text-brand" />
        <span>添加成员</span>
        <span className="font-normal text-[11px] text-fg-muted">
          搜索同组织的用户，直接加入当前团队空间
        </span>
      </div>
      <div className="flex flex-wrap items-center gap-2">
        <div className="min-w-[220px] flex-1">
          <Input
            size="sm"
            value={query}
            onChange={(e) => setQuery(e.target.value)}
            leadingIcon={<Search className="h-3.5 w-3.5" />}
            placeholder="搜索姓名或邮箱"
            clearable
            onClear={() => setQuery('')}
          />
        </div>
        <div className="w-28 shrink-0">
          <Select
            size="sm"
            aria-label="添加成员角色"
            value={role}
            onValueChange={(v) => setRole((v as 'owner' | 'editor' | 'viewer') || 'editor')}
            options={WORKSPACE_ROLE_OPTIONS}
          />
        </div>
      </div>

      {trimmed && (
        <div className="overflow-hidden rounded-lg border border-line bg-surface">
          {searching ? (
            <div className="flex items-center justify-center gap-1.5 py-3 text-[11px] text-fg-muted">
              <Loader2 className="h-3.5 w-3.5 animate-spin text-brand" />
              正在搜索成员...
            </div>
          ) : results.length === 0 ? (
            <div className="py-3 text-center text-[11px] text-fg-muted">
              未找到匹配「{trimmed}」的用户，可改用下方邀请链接邀请加入
            </div>
          ) : (
            <div className="divide-y divide-line">
              {results.map((u) => {
                const name = u.displayName || u.email || '用户';
                const already = !!u.memberRole || existingMemberIds.has(u.id) || addedIds.includes(u.id);
                return (
                  <div
                    key={u.id}
                    className="flex items-center justify-between gap-2 px-3 py-2 text-xs hover:bg-subtle/60"
                  >
                    <div className="flex min-w-0 items-center gap-2">
                      <Avatar name={name} size="sm" />
                      <div className="min-w-0">
                        <div className="truncate font-medium text-fg">{name}</div>
                        <div className="truncate text-[11px] text-fg-muted">
                          {formatDisplayEmail(u.email) || 'Tokeny 统一账号'}
                        </div>
                      </div>
                    </div>
                    {already ? (
                      <Badge tone="neutral" size="sm">
                        {u.memberRole ? `已是${roleDisplayLabel(u.memberRole)}` : '已是成员'}
                      </Badge>
                    ) : (
                      <Button
                        variant="secondary"
                        size="sm"
                        loading={addingId === u.id}
                        onClick={() => void handleAdd(u)}
                      >
                        <UserPlus className="h-3.5 w-3.5" />
                        加入团队
                      </Button>
                    )}
                  </div>
                );
              })}
            </div>
          )}
        </div>
      )}
    </div>
  );
};

// ============================================================================
// 3. InviteLinksPanel (table layout matching DiagramForge InviteLinksSection)
// ============================================================================
export const InviteLinksPanel: React.FC<{
  workspaceId: string;
  onChanged?: () => void;
}> = ({ workspaceId, onChanged }) => {
  const [links, setLinks] = useState<InviteLinkItem[]>([]);
  const [loading, setLoading] = useState(false);
  const [role, setRole] = useState<'editor' | 'viewer'>('editor');
  const [expiry, setExpiry] = useState('168');
  const [maxUses, setMaxUses] = useState('0');
  const [creating, setCreating] = useState(false);
  const [freshUrl, setFreshUrl] = useState('');
  const [copied, setCopied] = useState(false);
  const [revokingId, setRevokingId] = useState<string | null>(null);
  const [error, setError] = useState('');

  const load = useCallback(async () => {
    setLoading(true);
    setError('');
    try {
      const items = await api.listInviteLinks(workspaceId);
      setLinks(items);
    } catch (err) {
      setError(err instanceof Error ? err.message : '加载邀请链接失败');
    } finally {
      setLoading(false);
    }
  }, [workspaceId]);

  useEffect(() => {
    setFreshUrl('');
    void load();
  }, [load]);

  const copy = async (url: string) => {
    try {
      await navigator.clipboard.writeText(url);
      setCopied(true);
      window.setTimeout(() => setCopied(false), 2000);
    } catch {
      setError('无法访问剪贴板，请手动复制链接');
    }
  };

  const create = async () => {
    if (creating) return;
    setCreating(true);
    setError('');
    try {
      const created = await api.createInviteLink(workspaceId, {
        role,
        expiresInHours: Number(expiry),
        maxUses: Number(maxUses),
      });
      setLinks((prev) => [created, ...prev.filter((item) => item.id !== created.id)]);
      if (created.token) {
        const url = buildJoinUrl(window.location.origin, created.token);
        setFreshUrl(url);
        void copy(url);
      }
      onChanged?.();
    } catch (err) {
      setError(err instanceof Error ? err.message : '生成邀请链接失败');
    } finally {
      setCreating(false);
    }
  };

  const revoke = async (link: InviteLinkItem) => {
    if (revokingId) return;
    setRevokingId(link.id);
    setError('');
    try {
      await api.revokeInviteLink(workspaceId, link.id);
      setLinks((prev) => prev.filter((item) => item.id !== link.id));
      onChanged?.();
    } catch (err) {
      setError(err instanceof Error ? err.message : '撤销邀请链接失败');
    } finally {
      setRevokingId(null);
    }
  };

  const activeLinks = links.filter((l) => !l.revoked);

  return (
    <div className="rounded-xl border border-line bg-subtle/40 p-3.5 space-y-3">
      <div className="flex items-center justify-between gap-2">
        <div className="flex items-center gap-1.5 text-xs font-semibold text-fg">
          <Link2 className="h-3.5 w-3.5 text-brand" />
          <span>邀请链接</span>
          <span className="font-normal text-[11px] text-fg-muted">任何持链接的同组织用户都可加入</span>
        </div>
        <Button variant="ghost" size="sm" onClick={() => void load()} disabled={loading}>
          <RefreshCw className={`h-3 w-3 ${loading ? 'animate-spin' : ''}`} />
          刷新
        </Button>
      </div>

      <div className="flex flex-wrap items-center gap-2">
        <div className="w-28">
          <Select
            size="sm"
            value={role}
            onValueChange={(v) => setRole((v as 'editor' | 'viewer') || 'editor')}
            options={INVITE_ROLE_OPTIONS}
          />
        </div>
        <div className="w-36">
          <Select size="sm" value={expiry} onValueChange={(v) => setExpiry(v || '168')} options={EXPIRY_OPTIONS} />
        </div>
        <div className="w-32">
          <Select size="sm" value={maxUses} onValueChange={(v) => setMaxUses(v || '0')} options={MAX_USES_OPTIONS} />
        </div>
        <Button variant="primary" size="sm" loading={creating} onClick={() => void create()}>
          <Link2 className="h-3.5 w-3.5" />
          生成邀请链接
        </Button>
      </div>

      {error && <Alert tone="danger" title={error} />}

      {freshUrl && (
        <div className="flex flex-wrap items-center justify-between gap-2 rounded-lg border border-emerald-500/30 bg-emerald-500/10 px-3 py-2">
          <div className="min-w-0 flex-1">
            <div className="text-[11px] font-semibold text-emerald-700 dark:text-emerald-300">
              邀请链接已就绪（出于安全策略仅展示一次）
            </div>
            <div className="mt-0.5 truncate font-mono text-[11px] text-fg select-all">{freshUrl}</div>
          </div>
          <Button variant="secondary" size="sm" onClick={() => void copy(freshUrl)}>
            {copied ? <Check className="h-3.5 w-3.5 text-emerald-500" /> : <Copy className="h-3.5 w-3.5" />}
            {copied ? '已复制' : '复制链接'}
          </Button>
        </div>
      )}

      <div className="overflow-hidden rounded-lg border border-line bg-surface">
        <table className="w-full text-left text-xs">
          <thead className="bg-subtle/60 text-[11px] font-semibold text-fg-muted">
            <tr>
              <th className="px-3.5 py-2">角色</th>
              <th className="px-3.5 py-2">已使用</th>
              <th className="px-3.5 py-2">有效期</th>
              <th className="px-3.5 py-2 text-right">操作</th>
            </tr>
          </thead>
          <tbody className="divide-y divide-line">
            {activeLinks.map((link) => (
              <tr key={link.id} className="hover:bg-subtle/40">
                <td className="px-3.5 py-2">
                  <Badge tone={roleBadgeTone(link.role)} size="sm">
                    {roleDisplayLabel(link.role)}
                  </Badge>
                </td>
                <td className="px-3.5 py-2 text-fg-secondary">
                  {link.useCount}
                  {link.maxUses > 0 ? ` / ${link.maxUses} 次` : ' 次（不限）'}
                </td>
                <td className="px-3.5 py-2 text-fg-muted">{formatInviteExpiry(link.expiresAt)}</td>
                <td className="px-3.5 py-2 text-right">
                  <Button
                    variant="ghost"
                    size="sm"
                    loading={revokingId === link.id}
                    onClick={() => void revoke(link)}
                    className="text-rose-600 hover:bg-rose-500/10 hover:text-rose-600 dark:text-rose-400"
                  >
                    <Trash2 className="h-3.5 w-3.5" />
                    撤销
                  </Button>
                </td>
              </tr>
            ))}
            {activeLinks.length === 0 && (
              <tr>
                <td colSpan={4} className="px-3.5 py-5 text-center text-[11px] text-fg-muted">
                  暂无邀请链接
                </td>
              </tr>
            )}
          </tbody>
        </table>
      </div>
    </div>
  );
};

// ============================================================================
// 4. TeamMembersModal — Unified 4-Tab Workspace Admin Modal
//    1:1 aligned with DiagramForge EnterpriseAdminModal standard
// ============================================================================
export const TeamMembersModal: React.FC<{
  open: boolean;
  initialTab?: WorkspaceAdminTab;
  onClose: () => void;
  workspace: SaaSWorkspace | null;
  currentUserId?: string;
  ssoEnabled?: boolean;
  onCreateTeam: () => void;
  onTeamCreated?: (ws: SaaSWorkspace) => Promise<void> | void;
  onWorkspaceLeft?: () => Promise<void> | void;
  onWorkspaceUpdated?: (ws: SaaSWorkspace) => Promise<void> | void;
  onOpenLegacySaaS?: () => void;
}> = ({
  open,
  initialTab = 'members',
  onClose,
  workspace,
  currentUserId,
  ssoEnabled,
  onTeamCreated,
  onWorkspaceLeft,
  onWorkspaceUpdated,
  onOpenLegacySaaS,
}) => {
  const [tab, setTab] = useState<WorkspaceAdminTab>(initialTab);
  const [notice, setNotice] = useState<string | null>(null);
  const [error, setError] = useState<string | null>(null);

  // Quick create team inside personal space notice
  const [newTeamName, setNewTeamName] = useState('');
  const [creatingTeam, setCreatingTeam] = useState(false);

  // Tab 1: Members
  const [members, setMembers] = useState<WorkspaceMemberItem[]>([]);
  const [loadingMembers, setLoadingMembers] = useState(false);
  const [memberBusyId, setMemberBusyId] = useState<string | null>(null);
  const [confirmAction, setConfirmAction] = useState<
    { kind: 'leave' } | { kind: 'remove'; member: WorkspaceMemberItem } | null
  >(null);

  // Tab 2: API / MCP Keys
  const [overview, setOverview] = useState<SaaSOverview | null>(null);
  const [loadingKeys, setLoadingKeys] = useState(false);
  const [newKeyName, setNewKeyName] = useState('');
  const [newKeyScopes, setNewKeyScopes] = useState<Array<'render' | 'template' | 'ai'>>([
    'render',
    'template',
    'ai',
  ]);
  const [creatingKey, setCreatingKey] = useState(false);
  const [issuedKey, setIssuedKey] = useState<{ name: string; rawKey: string } | null>(null);
  const [copiedId, setCopiedId] = useState<string | null>(null);
  const [confirmRevokeKeyId, setConfirmRevokeKeyId] = useState<string | null>(null);
  const [codeLang, setCodeLang] = useState<'curl' | 'node' | 'go'>('curl');

  // Tab 3: Audit Logs
  const [auditLogs, setAuditLogs] = useState<AuditLogEntry[]>([]);
  const [loadingAudit, setLoadingAudit] = useState(false);
  const [auditActionFilter, setAuditActionFilter] = useState('');
  const [verifyingChain, setVerifyingChain] = useState(false);
  const [verifyResult, setVerifyResult] = useState<AuditVerifyResult | null>(null);
  const [exportingCsv, setExportingCsv] = useState(false);

  // Tab 4: Quota & Watermark Policies
  const [wmEnabled, setWmEnabled] = useState(false);
  const [wmText, setWmText] = useState('');
  const [wmOpacity, setWmOpacity] = useState(14);
  const [wmAngle, setWmAngle] = useState(-24);
  const [savingSettings, setSavingSettings] = useState(false);

  const personal = isPersonalSpace(workspace);
  const isOwner = !workspace?.myRole || workspace.myRole === 'owner';
  const wsId = workspace?.id || '';

  const showNotice = useCallback((msg: string) => {
    setError(null);
    setNotice(msg);
    window.setTimeout(() => setNotice((cur) => (cur === msg ? null : cur)), 3200);
  }, []);

  const copyText = async (text: string, markerId: string, msg: string) => {
    try {
      await navigator.clipboard.writeText(text);
      setCopiedId(markerId);
      showNotice(msg);
      window.setTimeout(() => setCopiedId((cur) => (cur === markerId ? null : cur)), 2000);
    } catch {
      setError('复制失败，请手动选中内容复制');
    }
  };

  const loadMembers = useCallback(async () => {
    if (!wsId || personal) return;
    setLoadingMembers(true);
    try {
      const items = await api.listWorkspaceMembers(wsId);
      setMembers(items);
    } catch (err) {
      setError(err instanceof Error ? err.message : '加载成员列表失败');
    } finally {
      setLoadingMembers(false);
    }
  }, [wsId, personal]);

  const loadOverview = useCallback(async () => {
    setLoadingKeys(true);
    try {
      const ov = await api.saasOverview();
      setOverview(ov);
    } catch (err) {
      setError(err instanceof Error ? err.message : '加载空间密钥与配额失败');
    } finally {
      setLoadingKeys(false);
    }
  }, []);

  const loadAuditLogs = useCallback(
    async (filterOverride?: string) => {
      if (!wsId) return;
      setLoadingAudit(true);
      try {
        const list = await api.listAuditLogs(wsId, filterOverride !== undefined ? filterOverride : auditActionFilter, 50);
        setAuditLogs(list);
      } catch (err) {
        setError(err instanceof Error ? err.message : '加载操作审计日志失败');
      } finally {
        setLoadingAudit(false);
      }
    },
    [wsId, auditActionFilter],
  );

  useEffect(() => {
    if (!open) {
      setIssuedKey(null);
      setConfirmRevokeKeyId(null);
      setConfirmAction(null);
      setVerifyResult(null);
      setError(null);
      setNotice(null);
      return;
    }
    setTab(initialTab);
  }, [open, initialTab]);

  useEffect(() => {
    if (!workspace) return;
    setWmEnabled(!!workspace.watermarkEnabled);
    setWmText(workspace.watermarkText || '');
    setWmOpacity(Math.round((workspace.watermarkOpacity ?? 0.14) * 100));
    setWmAngle(workspace.watermarkAngle ?? -24);
  }, [workspace]);

  useEffect(() => {
    if (!open || !wsId) return;
    if (tab === 'members' && !personal) void loadMembers();
    else if (tab === 'keys' || tab === 'security') void loadOverview();
    else if (tab === 'audit') void loadAuditLogs();
  }, [open, tab, wsId, personal, loadMembers, loadOverview, loadAuditLogs]);

  if (!open || !workspace) return null;

  const handleQuickCreateTeam = async (e: React.FormEvent) => {
    e.preventDefault();
    const trimmed = newTeamName.trim();
    if (!trimmed || creatingTeam) return;
    setCreatingTeam(true);
    setError(null);
    try {
      const created = await api.createTeamWorkspace(trimmed);
      setNewTeamName('');
      await onTeamCreated?.(created);
      showNotice(`已创建并切换至团队「${created.name}」，现在可以添加成员或生成邀请链接`);
    } catch (err) {
      setError(err instanceof Error ? err.message : '创建团队失败');
    } finally {
      setCreatingTeam(false);
    }
  };

  const handleRoleChange = async (member: WorkspaceMemberItem, role: 'owner' | 'editor' | 'viewer') => {
    if (member.role === role || memberBusyId) return;
    setMemberBusyId(member.userId);
    setError(null);
    try {
      await api.updateWorkspaceMemberRole(wsId, member.userId, role);
      setMembers((prev) => prev.map((m) => (m.userId === member.userId ? { ...m, role } : m)));
      showNotice(`已将「${member.displayName || member.email || '成员'}」的角色调整为${roleDisplayLabel(role)}`);
    } catch (err) {
      setError(err instanceof Error ? err.message : '修改角色失败');
    } finally {
      setMemberBusyId(null);
    }
  };

  const handleRemoveMember = async (member: WorkspaceMemberItem) => {
    setError(null);
    try {
      await api.removeWorkspaceMember(wsId, member.userId);
      setMembers((prev) => prev.filter((m) => m.userId !== member.userId));
      setConfirmAction(null);
      showNotice(`已移除成员「${member.displayName || member.email || '成员'}」`);
    } catch (err) {
      setError(err instanceof Error ? err.message : '移除成员失败');
    }
  };

  const handleLeaveWorkspace = async () => {
    setError(null);
    try {
      await api.leaveWorkspace(wsId);
      setConfirmAction(null);
      onClose();
      await onWorkspaceLeft?.();
    } catch (err) {
      setConfirmAction(null);
      setError(err instanceof Error ? err.message : '退出团队失败');
    }
  };

  const toggleScope = (sc: 'render' | 'template' | 'ai') => {
    setNewKeyScopes((prev) =>
      prev.includes(sc) ? (prev.length > 1 ? prev.filter((x) => x !== sc) : prev) : [...prev, sc],
    );
  };

  const handleCreateApiKey = async (e: React.FormEvent) => {
    e.preventDefault();
    const name = newKeyName.trim();
    if (!name || creatingKey) return;
    setCreatingKey(true);
    setError(null);
    try {
      const res = await api.createAPIKey(name, newKeyScopes.join(','));
      setIssuedKey({ name: res.key.name, rawKey: res.rawKey });
      setNewKeyName('');
      await loadOverview();
      showNotice('API 密钥已签发，请立即复制保存');
    } catch (err) {
      setError(err instanceof Error ? err.message : '签发密钥失败');
    } finally {
      setCreatingKey(false);
    }
  };

  const handleRevokeApiKey = async (keyId: string) => {
    setError(null);
    try {
      await api.revokeAPIKey(keyId);
      await loadOverview();
      showNotice('密钥已吊销');
    } catch (err) {
      setError(err instanceof Error ? err.message : '吊销密钥失败');
    }
  };

  const handleVerifyAuditChain = async () => {
    if (verifyingChain) return;
    setVerifyingChain(true);
    setError(null);
    try {
      const res = await api.verifyAuditChain(wsId);
      setVerifyResult(res);
    } catch (err) {
      setError(err instanceof Error ? err.message : '校验哈希链失败');
    } finally {
      setVerifyingChain(false);
    }
  };

  const handleExportAuditCsv = async () => {
    if (exportingCsv) return;
    setExportingCsv(true);
    setError(null);
    try {
      await api.downloadAuditLogsCsv(wsId);
      showNotice('已导出合规审计 CSV（inkgrid-audit-logs.csv）');
    } catch (err) {
      setError(err instanceof Error ? err.message : '导出审计 CSV 失败');
    } finally {
      setExportingCsv(false);
    }
  };

  const handleSaveWatermarkSettings = async () => {
    if (savingSettings) return;
    setSavingSettings(true);
    setError(null);
    try {
      const updated = await api.updateWorkspaceSettings(wsId, {
        watermarkEnabled: wmEnabled,
        watermarkText: wmText,
        watermarkOpacity: Math.max(0.04, Math.min(0.5, wmOpacity / 100)),
        watermarkAngle: wmAngle,
      });
      await onWorkspaceUpdated?.(updated);
      await loadOverview();
      showNotice('空间水印策略已保存并记录审计日志');
    } catch (err) {
      setError(err instanceof Error ? err.message : '保存水印策略失败');
    } finally {
      setSavingSettings(false);
    }
  };

  const apiKeys = overview?.apiKeys || [];
  const usage = overview?.usage;
  const activeWs = overview?.workspace || workspace;
  const isSso = !!(ssoEnabled || overview?.ssoEnabled);
  const existingMemberIds = new Set(members.map((m) => m.userId));

  const apiBase = typeof window !== 'undefined' ? window.location.origin : 'https://inkgrid.tokeny-ai.com';
  const codeSnippets: Record<'curl' | 'node' | 'go', string> = {
    curl: `curl -X POST "${apiBase}/api/v1/templates/tpl_xxx/render" \\\n  -H "X-API-Key: <YOUR_API_KEY>" \\\n  -H "Content-Type: application/json" \\\n  -d '{"format":"pdf","datasets":{"order":[{"orderNo":"SO-2026-001"}]}}' \\\n  --output report.pdf`,
    node: `const res = await fetch('${apiBase}/api/v1/templates/tpl_xxx/render', {\n  method: 'POST',\n  headers: { 'X-API-Key': process.env.INKGRID_API_KEY!, 'Content-Type': 'application/json' },\n  body: JSON.stringify({ format: 'pdf', datasets: { order: [{ orderNo: 'SO-2026-001' }] } }),\n});\nconst pdf = Buffer.from(await res.arrayBuffer());`,
    go: `req, _ := http.NewRequest("POST", "${apiBase}/api/v1/templates/tpl_xxx/render", body)\nreq.Header.Set("X-API-Key", os.Getenv("INKGRID_API_KEY"))\nreq.Header.Set("Content-Type", "application/json")\nresp, err := http.DefaultClient.Do(req)`,
  };

  const TABS: ReadonlyArray<{ id: WorkspaceAdminTab; label: string; icon: React.ReactNode }> = [
    { id: 'members', label: '成员管理', icon: <Users className="h-3.5 w-3.5" /> },
    { id: 'keys', label: 'API / MCP 密钥', icon: <KeyRound className="h-3.5 w-3.5" /> },
    { id: 'audit', label: '操作审计日志', icon: <FileCheck2 className="h-3.5 w-3.5" /> },
    { id: 'security', label: '空间配额与水印', icon: <Lock className="h-3.5 w-3.5" /> },
  ];

  return (
    <Dialog
      open={open}
      onOpenChange={(next) => !next && onClose()}
      size="xl"
      className="h-[80vh]"
      bodyClassName="flex min-h-0 flex-1 flex-col p-0 overflow-hidden"
      title={
        <span className="inline-flex items-center gap-2.5">
          <span className="inline-flex h-8 w-8 shrink-0 items-center justify-center rounded-xl bg-brand-soft text-brand">
            <ShieldCheck className="h-4 w-4" />
          </span>
          <span>{personal ? '个人空间设置与安全' : '团队成员与空间设置'}</span>
        </span>
      }
      description={
        personal
          ? '当前空间：个人空间（私有报表 · 仅自己可见）'
          : `当前团队：${workspace.name}`
      }
    >
      {/* Top 4-Tab Bar matching DiagramForge EnterpriseAdminModal */}
      <div className="flex shrink-0 items-center justify-between gap-2 border-b border-line bg-subtle/60 px-5 py-2">
        <Segmented
          size="sm"
          value={tab}
          onValueChange={(next) => setTab(next as WorkspaceAdminTab)}
          options={TABS.map((t) => ({
            value: t.id,
            label: (
              <span className="inline-flex items-center gap-1.5">
                {t.icon}
                <span>{t.label}</span>
              </span>
            ),
          }))}
        />
        {!isSso && onOpenLegacySaaS && (
          <Button variant="ghost" size="sm" onClick={() => { onClose(); onOpenLegacySaaS(); }}>
            套餐与账号
          </Button>
        )}
      </div>

      {/* Scrollable Body */}
      <div className="min-h-0 flex-1 overflow-y-auto p-5 text-xs space-y-4">
        {notice && <Alert tone="success" title={notice} />}
        {error && <Alert tone="danger" title={error} />}

        {/* ==================== TAB 1: MEMBERS ==================== */}
        {tab === 'members' && personal && (
          <div className="space-y-4">
            <div className="rounded-2xl border border-brand/25 bg-brand-soft/60 p-5">
              <div className="flex items-start gap-3">
                <div className="flex h-10 w-10 shrink-0 items-center justify-center rounded-xl bg-brand text-white">
                  <Lock className="h-5 w-5" />
                </div>
                <div className="min-w-0 flex-1">
                  <h3 className="text-sm font-bold text-fg">
                    个人空间仅自己可见，不支持拉人协作
                  </h3>
                  <p className="mt-1.5 text-xs leading-relaxed text-fg-secondary">
                    个人空间用于存放你的私人报表与数据源，不会作为团队空间共享。只有新建独立团队后，才可以搜索同事或生成邀请链接共同管理报表与套打模板，确保个人数据与团队数据严格隔离。
                  </p>
                  <form
                    onSubmit={(e) => void handleQuickCreateTeam(e)}
                    className="mt-4 flex flex-wrap items-center gap-2"
                  >
                    <div className="min-w-[220px] flex-1">
                      <Input
                        size="sm"
                        value={newTeamName}
                        onChange={(e) => setNewTeamName(e.target.value)}
                        maxLength={64}
                        placeholder="输入新团队名称，例如：财务分析与单据中心"
                      />
                    </div>
                    <Button
                      type="submit"
                      variant="primary"
                      size="sm"
                      loading={creatingTeam}
                      disabled={!newTeamName.trim()}
                    >
                      <Plus className="h-3.5 w-3.5" />
                      新建团队并邀请成员
                    </Button>
                  </form>
                </div>
              </div>
            </div>

            <div className="flex flex-wrap items-center justify-between gap-3 rounded-xl border border-line bg-subtle/40 p-4">
              <div className="min-w-0 flex-1">
                <div className="flex items-center gap-1.5 text-xs font-semibold text-fg">
                  <Share2 className="h-3.5 w-3.5 text-brand" />
                  <span>需要把单份报表接入业务系统？</span>
                </div>
                <p className="mt-1 text-[11px] leading-relaxed text-fg-muted">
                  无需创建团队。切换到上方「API / MCP 密钥」签发专用密钥，或在报表编辑器中点击「嵌入集成」获取单模板渲染代码，不会暴露个人空间里的其他报表。
                </p>
              </div>
              <Button variant="secondary" size="sm" onClick={() => setTab('keys')}>
                <KeyRound className="h-3.5 w-3.5" />
                管理 API 密钥
              </Button>
            </div>
          </div>
        )}

        {tab === 'members' && !personal && (
          <div className="space-y-4">
            {/* 1. Search & Add User */}
            {isOwner && (
              <UserSearchAddSection
                workspaceId={wsId}
                existingMemberIds={existingMemberIds}
                onAdded={loadMembers}
                onNotice={showNotice}
                onError={setError}
              />
            )}

            {/* 2. Invite Links Table */}
            {isOwner && <InviteLinksPanel workspaceId={wsId} />}

            {/* 3. Collaboration Info Banner (matches DiagramForge) */}
            <div className="flex flex-wrap items-center justify-between gap-3 rounded-xl border border-brand/25 bg-brand-soft/60 p-4">
              <div className="min-w-0 flex-1">
                <div className="flex items-center gap-1.5 text-xs font-bold text-brand">
                  <Share2 className="h-3.5 w-3.5 shrink-0" />
                  <span>团队报表实时协作与数据隔离说明</span>
                </div>
                <p className="mt-1 text-[11px] leading-relaxed text-fg-secondary">
                  {isSso
                    ? '当前空间使用 Tokeny 统一账号认证，无需单独创建本地密码邀请。团队空间管理员可在本页搜索同事直接加入或生成邀请链接；所有报表模板、数据源连接与 API 密钥均按团队空间独立隔离。'
                    : '团队空间管理员可在本页搜索已注册成员直接加入或生成多用途邀请链接；成员加入后按分配角色（所有者 / 编辑者 / 只读访客）协作维护空间内的报表模板与数据源。'}
                </p>
              </div>
            </div>

            {/* 4. Members Table + Leave Team Button */}
            <div>
              <div className="mb-2 flex items-center justify-between gap-2">
                <h3 className="text-xs font-bold text-fg">团队成员 ({members.length})</h3>
                <div className="flex items-center gap-1.5">
                  <Button variant="ghost" size="sm" onClick={() => void loadMembers()} disabled={loadingMembers}>
                    <RefreshCw className={`h-3 w-3 ${loadingMembers ? 'animate-spin' : ''}`} />
                    刷新
                  </Button>
                  <Button
                    variant="secondary"
                    size="sm"
                    onClick={() => setConfirmAction({ kind: 'leave' })}
                    className="hover:border-rose-500/40 hover:text-rose-600 dark:hover:text-rose-400"
                  >
                    <LogOut className="h-3.5 w-3.5" />
                    退出团队空间
                  </Button>
                </div>
              </div>

              {loadingMembers && members.length === 0 ? (
                <div className="flex items-center justify-center gap-2 py-8 text-fg-muted">
                  <Loader2 className="h-4 w-4 animate-spin text-brand" />
                  正在加载成员列表...
                </div>
              ) : (
                <div className="overflow-hidden rounded-xl border border-line bg-surface">
                  <table className="w-full text-left text-xs">
                    <thead className="bg-subtle/60 text-[11px] font-semibold text-fg-muted">
                      <tr>
                        <th className="px-3.5 py-2">成员</th>
                        <th className="px-3.5 py-2">账号标识</th>
                        <th className="px-3.5 py-2">角色</th>
                        <th className="px-3.5 py-2 text-right">加入时间</th>
                        {isOwner && <th className="px-3.5 py-2 text-right">操作</th>}
                      </tr>
                    </thead>
                    <tbody className="divide-y divide-line">
                      {members.map((m) => {
                        const isSelf = !!currentUserId && m.userId === currentUserId;
                        const safeEmailPrefix =
                          m.email && !m.email.toLowerCase().endsWith('@sso.tokeny.local')
                            ? m.email.split('@')[0]
                            : '';
                        const name = m.displayName || safeEmailPrefix || '成员';
                        return (
                          <tr key={m.userId} className="hover:bg-subtle/40">
                            <td className="px-3.5 py-2.5">
                              <div className="flex items-center gap-2">
                                <Avatar name={name} size="sm" />
                                <span className="font-medium text-fg">
                                  {name}
                                  {isSelf && <span className="ml-1.5 text-[10px] text-fg-muted">(我)</span>}
                                </span>
                              </div>
                            </td>
                            <td className="px-3.5 py-2.5 text-fg-secondary">
                              {formatDisplayEmail(m.email) || (isSso ? 'Tokeny 统一账号' : '—')}
                            </td>
                            <td className="px-3.5 py-2.5">
                              {isOwner && !isSelf ? (
                                <div className="w-28">
                                  <Select
                                    size="sm"
                                    disabled={memberBusyId === m.userId}
                                    value={m.role}
                                    onValueChange={(v) =>
                                      void handleRoleChange(m, (v as 'owner' | 'editor' | 'viewer') || 'editor')
                                    }
                                    options={WORKSPACE_ROLE_OPTIONS}
                                  />
                                </div>
                              ) : (
                                <Badge tone={roleBadgeTone(m.role)} size="sm">
                                  {roleDisplayLabel(m.role)}
                                </Badge>
                              )}
                            </td>
                            <td className="px-3.5 py-2.5 text-right text-[11px] text-fg-muted">
                              {formatDateTime(m.joinedAt)}
                            </td>
                            {isOwner && (
                              <td className="px-3.5 py-2.5 text-right">
                                {!isSelf && (
                                  <Button
                                    variant="ghost"
                                    size="sm"
                                    onClick={() => setConfirmAction({ kind: 'remove', member: m })}
                                    className="text-fg-muted hover:bg-rose-500/10 hover:text-rose-600 dark:hover:text-rose-400"
                                    title="移除成员"
                                  >
                                    <Trash2 className="h-3.5 w-3.5" />
                                  </Button>
                                )}
                              </td>
                            )}
                          </tr>
                        );
                      })}
                      {members.length === 0 && (
                        <tr>
                          <td colSpan={isOwner ? 5 : 4} className="px-3.5 py-6 text-center text-fg-muted">
                            暂无工作区成员记录
                          </td>
                        </tr>
                      )}
                    </tbody>
                  </table>
                </div>
              )}
            </div>
          </div>
        )}

        {/* ==================== TAB 2: API / MCP KEYS ==================== */}
        {tab === 'keys' && (
          <div className="space-y-4">
            <form
              onSubmit={(e) => void handleCreateApiKey(e)}
              className="rounded-xl border border-line bg-subtle/40 p-3.5 space-y-3"
            >
              <div className="flex items-center gap-1.5 text-xs font-semibold text-fg">
                <Plus className="h-3.5 w-3.5 text-brand" />
                <span>签发新的 API / MCP 访问密钥</span>
              </div>
              <div className="flex flex-wrap items-center gap-2">
                <div className="min-w-[220px] flex-1">
                  <Input
                    required
                    size="sm"
                    value={newKeyName}
                    onChange={(e) => setNewKeyName(e.target.value)}
                    placeholder="密钥名称，如 ERP 自动打单服务 / CI 报表渲染"
                  />
                </div>
                <Button
                  type="submit"
                  variant="primary"
                  size="sm"
                  loading={creatingKey}
                  disabled={!newKeyName.trim()}
                >
                  <KeyRound className="h-3.5 w-3.5" />
                  创建密钥
                </Button>
              </div>

              <div className="flex flex-wrap items-center gap-1.5">
                <span className="text-[11px] font-medium text-fg-muted">权限范围：</span>
                {KEY_SCOPE_OPTIONS.map((sc) => {
                  const checked = newKeyScopes.includes(sc.id);
                  return (
                    <button
                      key={sc.id}
                      type="button"
                      onClick={() => toggleScope(sc.id)}
                      className={`rounded-md border px-2 py-0.5 text-[11px] font-medium transition-colors cursor-pointer ${
                        checked
                          ? 'border-brand bg-brand-soft text-brand'
                          : 'border-line bg-surface text-fg-secondary hover:border-line-strong'
                      }`}
                    >
                      {sc.label}
                    </button>
                  );
                })}
              </div>

              {issuedKey && (
                <div className="rounded-lg border border-amber-500/40 bg-amber-500/10 p-3 space-y-2">
                  <div className="flex items-start justify-between gap-2">
                    <div>
                      <div className="text-xs font-bold text-amber-700 dark:text-amber-300">
                        一次性明文密钥已签发（{issuedKey.name}）
                      </div>
                      <p className="mt-0.5 text-[11px] text-fg-secondary">
                        出于安全策略，明文密钥仅在此刻显示一次，关闭弹窗后将无法再次查看。
                      </p>
                    </div>
                    <button
                      type="button"
                      onClick={() => setIssuedKey(null)}
                      className="rounded p-1 text-fg-muted hover:bg-subtle cursor-pointer"
                    >
                      <X className="h-3.5 w-3.5" />
                    </button>
                  </div>
                  <div className="flex items-center gap-2">
                    <code className="min-w-0 flex-1 truncate rounded-md border border-line bg-surface px-2.5 py-1.5 font-mono text-[11px] text-fg select-all">
                      {issuedKey.rawKey}
                    </code>
                    <Button
                      variant="primary"
                      size="sm"
                      onClick={() => void copyText(issuedKey.rawKey, 'issued_key', '明文密钥已复制到剪贴板')}
                    >
                      {copiedId === 'issued_key' ? <Check className="h-3.5 w-3.5" /> : <Copy className="h-3.5 w-3.5" />}
                      {copiedId === 'issued_key' ? '已复制' : '复制密钥'}
                    </Button>
                  </div>
                </div>
              )}
            </form>

            <div>
              <div className="mb-2 flex items-center justify-between">
                <h3 className="text-xs font-bold text-fg">现有密钥列表 ({apiKeys.length})</h3>
                <Button variant="ghost" size="sm" onClick={() => void loadOverview()} disabled={loadingKeys}>
                  <RefreshCw className={`h-3 w-3 ${loadingKeys ? 'animate-spin' : ''}`} />
                  刷新
                </Button>
              </div>
              <div className="overflow-hidden rounded-xl border border-line bg-surface">
                <table className="w-full text-left text-xs">
                  <thead className="bg-subtle/60 text-[11px] font-semibold text-fg-muted">
                    <tr>
                      <th className="px-3.5 py-2">名称与前缀</th>
                      <th className="px-3.5 py-2">权限范围</th>
                      <th className="px-3.5 py-2">状态</th>
                      <th className="px-3.5 py-2 text-right">操作</th>
                    </tr>
                  </thead>
                  <tbody className="divide-y divide-line">
                    {apiKeys.map((k) => {
                      const isRevoked = k.status === 'revoked';
                      const isConfirm = confirmRevokeKeyId === k.id;
                      const scopes = (k.scopes || 'render').split(',').filter(Boolean);
                      return (
                        <tr key={k.id} className="hover:bg-subtle/40">
                          <td className="px-3.5 py-2.5">
                            <div className="font-semibold text-fg">{k.name}</div>
                            <div className="mt-0.5 font-mono text-[10px] text-fg-muted">
                              {k.keyPrefix}••• · 创建于 {formatDateTime(k.createdAt)}
                            </div>
                          </td>
                          <td className="px-3.5 py-2.5">
                            <div className="flex flex-wrap gap-1">
                              {scopes.map((sc) => (
                                <Badge key={sc} tone="brand" size="sm">
                                  {sc}
                                </Badge>
                              ))}
                            </div>
                          </td>
                          <td className="px-3.5 py-2.5">
                            <Badge tone={isRevoked ? 'neutral' : 'success'} size="sm">
                              {isRevoked ? '已吊销' : '生效中'}
                            </Badge>
                          </td>
                          <td className="px-3.5 py-2.5 text-right">
                            {!isRevoked ? (
                              isConfirm ? (
                                <Button
                                  variant="danger"
                                  size="sm"
                                  onClick={() => {
                                    setConfirmRevokeKeyId(null);
                                    void handleRevokeApiKey(k.id);
                                  }}
                                >
                                  确认吊销?
                                </Button>
                              ) : (
                                <Button
                                  variant="ghost"
                                  size="sm"
                                  onClick={() => setConfirmRevokeKeyId(k.id)}
                                  className="text-rose-600 hover:bg-rose-500/10 hover:text-rose-600 dark:text-rose-400"
                                >
                                  <Trash2 className="h-3.5 w-3.5" />
                                  吊销
                                </Button>
                              )
                            ) : (
                              <span className="text-[11px] text-fg-muted">—</span>
                            )}
                          </td>
                        </tr>
                      );
                    })}
                    {apiKeys.length === 0 && !loadingKeys && (
                      <tr>
                        <td colSpan={4} className="px-3.5 py-6 text-center text-fg-muted">
                          尚未创建任何 API 访问密钥
                        </td>
                      </tr>
                    )}
                  </tbody>
                </table>
              </div>
            </div>

            {/* Quick integration snippet */}
            <div className="rounded-xl border border-line bg-subtle/40 p-3.5 space-y-2">
              <div className="flex items-center justify-between gap-2">
                <Segmented
                  size="sm"
                  value={codeLang}
                  onValueChange={(v) => setCodeLang(v as 'curl' | 'node' | 'go')}
                  options={[
                    { value: 'curl', label: 'cURL' },
                    { value: 'node', label: 'Node.js' },
                    { value: 'go', label: 'Go' },
                  ]}
                />
                <Button
                  variant="secondary"
                  size="sm"
                  onClick={() => void copyText(codeSnippets[codeLang], `code_${codeLang}`, '接入代码示例已复制')}
                >
                  {copiedId === `code_${codeLang}` ? <Check className="h-3.5 w-3.5" /> : <Copy className="h-3.5 w-3.5" />}
                  {copiedId === `code_${codeLang}` ? '已复制' : '复制代码'}
                </Button>
              </div>
              <pre className="overflow-x-auto rounded-lg border border-line bg-surface p-3 font-mono text-[11px] leading-relaxed text-fg-secondary">
                {codeSnippets[codeLang]}
              </pre>
            </div>
          </div>
        )}

        {/* ==================== TAB 3: AUDIT LOGS ==================== */}
        {tab === 'audit' && (
          <div className="space-y-4">
            <div className="flex flex-wrap items-center justify-between gap-2">
              <div className="flex flex-wrap items-center gap-2">
                <div className="w-64">
                  <Input
                    size="sm"
                    value={auditActionFilter}
                    onChange={(e) => setAuditActionFilter(e.target.value)}
                    onKeyDown={(e) => {
                      if (e.key === 'Enter') void loadAuditLogs(auditActionFilter);
                    }}
                    placeholder="按事件筛选，如 team.invite / apikey"
                  />
                </div>
                <Button variant="secondary" size="sm" onClick={() => void loadAuditLogs(auditActionFilter)}>
                  <RefreshCw className={`h-3.5 w-3.5 ${loadingAudit ? 'animate-spin' : ''}`} />
                  查询
                </Button>
              </div>

              <div className="flex flex-wrap items-center gap-2">
                <Button
                  variant="primary"
                  size="sm"
                  loading={verifyingChain}
                  onClick={() => void handleVerifyAuditChain()}
                  className="bg-emerald-600 hover:bg-emerald-500 border-emerald-600"
                >
                  <ShieldCheck className="h-3.5 w-3.5" />
                  一键校验哈希链完整性
                </Button>
                <Button
                  variant="secondary"
                  size="sm"
                  loading={exportingCsv}
                  onClick={() => void handleExportAuditCsv()}
                >
                  <Download className="h-3.5 w-3.5" />
                  导出合规 CSV
                </Button>
              </div>
            </div>

            {verifyResult && (
              <div
                className={`flex flex-wrap items-center gap-2 rounded-xl border px-3.5 py-2.5 font-semibold ${
                  verifyResult.intact
                    ? 'border-emerald-500/35 bg-emerald-500/10 text-emerald-700 dark:text-emerald-300'
                    : 'border-rose-500/40 bg-rose-500/10 text-rose-700 dark:text-rose-300'
                }`}
              >
                {verifyResult.intact ? (
                  <CheckCircle2 className="h-4 w-4 shrink-0" />
                ) : (
                  <AlertTriangle className="h-4 w-4 shrink-0" />
                )}
                <span>
                  {verifyResult.intact
                    ? `审计记录完整无异常（已校验 ${verifyResult.verifiedCount} 条 SHA-256 哈希链记录）`
                    : `检测到审计记录异常（序号 #${verifyResult.brokenAtSeq ?? '?'}）· ${verifyResult.reason || '请核查日志'}`}
                </span>
              </div>
            )}

            <div className="overflow-x-auto rounded-xl border border-line bg-surface">
              <table className="w-full min-w-[620px] text-left text-xs">
                <thead className="bg-subtle/60 text-[11px] font-semibold text-fg-muted">
                  <tr>
                    <th className="px-3 py-2">时间</th>
                    <th className="px-3 py-2">操作</th>
                    <th className="px-3 py-2">操作者</th>
                    <th className="px-3 py-2">目标</th>
                    <th className="px-3 py-2 text-right">状态</th>
                  </tr>
                </thead>
                <tbody className="divide-y divide-line">
                  {auditLogs.map((log) => (
                    <tr key={log.id} className="hover:bg-subtle/40">
                      <td className="whitespace-nowrap px-3 py-2 text-[11px] text-fg-muted">
                        {formatDateTime(log.createdAt)}
                      </td>
                      <td className="px-3 py-2">
                        <div className="flex items-center gap-1.5">
                          <span className="font-mono text-[11px] font-semibold text-fg">{log.eventType}</span>
                          <Badge
                            tone={log.riskLevel === 'L3' ? 'danger' : log.riskLevel === 'L2' ? 'warning' : 'neutral'}
                            size="sm"
                          >
                            {log.riskLevel === 'L3' ? '高危' : log.riskLevel === 'L2' ? '敏感' : '常规'}
                          </Badge>
                        </div>
                      </td>
                      <td className="px-3 py-2 text-[11px] text-fg-secondary">
                        <span>{log.actorName || log.actorId || '系统'}</span>
                        <span className="ml-1 text-[10px] text-fg-muted">({log.actorKind})</span>
                      </td>
                      <td className="px-3 py-2 font-mono text-[11px] text-fg-secondary">
                        {log.targetType ? `${log.targetType}:` : ''}
                        {log.targetId || '—'}
                      </td>
                      <td className="whitespace-nowrap px-3 py-2 text-right">
                        <Badge tone="success" size="sm">
                          {log.result || '已记录'} · #{log.chainSeq}
                        </Badge>
                      </td>
                    </tr>
                  ))}
                  {auditLogs.length === 0 && !loadingAudit && (
                    <tr>
                      <td colSpan={5} className="px-3 py-10 text-center text-fg-muted">
                        暂无匹配的审计日志记录（成员变更、邀请链接、密钥签发与空间设置更新将自动留痕）
                      </td>
                    </tr>
                  )}
                </tbody>
              </table>
            </div>
          </div>
        )}

        {/* ==================== TAB 4: QUOTA & WATERMARK ==================== */}
        {tab === 'security' && (
          <div className="grid grid-cols-1 gap-4 md:grid-cols-2">
            {/* Left Card: Workspace Quota & Specs */}
            <div className="rounded-xl border border-line bg-surface p-4 space-y-3">
              <div className="flex items-center justify-between">
                <h3 className="text-xs font-bold text-fg">空间配额与规格</h3>
                <Badge tone="brand" size="sm">
                  {isSso ? 'TOKENY CLOUD' : (activeWs.plan || 'pro').toUpperCase()}
                </Badge>
              </div>
              <dl className="space-y-2.5 text-[11px]">
                <div className="flex items-center justify-between border-b border-line pb-2">
                  <dt className="text-fg-muted">服务形态</dt>
                  <dd className="font-semibold text-fg">
                    {isSso ? 'Tokeny 云服务空间' : overview?.saasMode ? '云端托管空间' : '本地独立空间'}
                  </dd>
                </div>
                <div className="flex items-center justify-between border-b border-line pb-2">
                  <dt className="text-fg-muted">本月渲染用量</dt>
                  <dd className="font-mono font-semibold text-fg">
                    {(usage?.renderCount ?? 0).toLocaleString()} / {activeWs.monthlyRenderLimit.toLocaleString()} 次
                  </dd>
                </div>
                <div className="flex items-center justify-between border-b border-line pb-2">
                  <dt className="text-fg-muted">自定义报表模板配额</dt>
                  <dd className="font-mono font-semibold text-fg">
                    {(usage?.customTemplates ?? 0).toLocaleString()} / {activeWs.maxCustomTemplates.toLocaleString()} 份
                  </dd>
                </div>
                <div className="flex items-center justify-between border-b border-line pb-2">
                  <dt className="text-fg-muted">Excel 批量合单上限</dt>
                  <dd className="font-mono font-semibold text-fg">
                    {activeWs.maxBatchSize.toLocaleString()} 份 / 批
                  </dd>
                </div>
                <div className="flex items-center justify-between border-b border-line pb-2">
                  <dt className="text-fg-muted">有效 API 密钥 / 速率</dt>
                  <dd className="font-mono font-semibold text-fg">
                    {usage?.activeApiKeys ?? 0} / {activeWs.maxApiKeys} 个 · {activeWs.rpmLimit} RPM
                  </dd>
                </div>
                <div className="flex items-center justify-between">
                  <dt className="text-fg-muted">产品标识</dt>
                  <dd className="font-semibold text-fg">墨格 InkGrid</dd>
                </div>
              </dl>
            </div>

            {/* Right Card: Watermark Policy */}
            <div className="rounded-xl border border-line bg-surface p-4 space-y-3">
              <div className="flex items-center justify-between">
                <h3 className="text-xs font-bold text-fg">报表与导出水印策略</h3>
                <Badge tone={wmEnabled ? 'success' : 'neutral'} size="sm">
                  {wmEnabled ? '已启用' : '未启用'}
                </Badge>
              </div>

              <div className="space-y-3 text-[11px]">
                <div className="flex items-center justify-between border-b border-line pb-2">
                  <div>
                    <div className="font-semibold text-fg">启用空间全局防伪水印</div>
                    <div className="text-[10px] text-fg-muted">导出 PDF / PNG 时自动叠印水印文字</div>
                  </div>
                  <Switch
                    checked={wmEnabled}
                    disabled={!isOwner}
                    onChange={setWmEnabled}
                  />
                </div>

                <div>
                  <Input
                    size="sm"
                    label="水印文案模板"
                    disabled={!isOwner}
                    value={wmText}
                    onChange={(e) => setWmText(e.target.value)}
                    placeholder="例如：内部机密 · 仅供财务归档"
                  />
                </div>

                <div className="grid grid-cols-2 gap-2.5">
                  <Input
                    size="sm"
                    type="number"
                    label="透明度 (%)"
                    disabled={!isOwner}
                    value={String(wmOpacity)}
                    onChange={(e) => setWmOpacity(Math.max(4, Math.min(50, Number(e.target.value) || 14)))}
                  />
                  <Input
                    size="sm"
                    type="number"
                    label="倾斜角度 (°)"
                    disabled={!isOwner}
                    value={String(wmAngle)}
                    onChange={(e) => setWmAngle(Math.max(-90, Math.min(90, Number(e.target.value) || -24)))}
                  />
                </div>

                <div className="flex items-center justify-between pt-1">
                  <span className="text-[11px] font-medium text-emerald-600 dark:text-emerald-400">
                    {wmEnabled ? '实时防篡改水印保护已启用' : '按需启用'}
                  </span>
                  {isOwner && (
                    <Button
                      variant="primary"
                      size="sm"
                      loading={savingSettings}
                      onClick={() => void handleSaveWatermarkSettings()}
                    >
                      保存水印策略
                    </Button>
                  )}
                </div>
              </div>
            </div>
          </div>
        )}
      </div>

      {/* Confirmations */}
      <ConfirmDialog
        open={confirmAction?.kind === 'leave'}
        onClose={() => setConfirmAction(null)}
        title="退出团队空间"
        danger
        confirmLabel="确认退出"
        message={`退出后你将无法访问「${workspace.name}」中的报表模板与数据源，需重新被邀请才能加入。`}
        onConfirm={() => void handleLeaveWorkspace()}
      />
      <ConfirmDialog
        open={confirmAction?.kind === 'remove'}
        onClose={() => setConfirmAction(null)}
        title="移除成员"
        danger
        confirmLabel="移除"
        message={
          confirmAction?.kind === 'remove'
            ? `确定将「${confirmAction.member.displayName || confirmAction.member.email || '该成员'}」移出团队空间吗？`
            : ''
        }
        onConfirm={() => {
          if (confirmAction?.kind === 'remove') void handleRemoveMember(confirmAction.member);
        }}
      />
    </Dialog>
  );
};

// ============================================================================
// 5. JoinTeamPage (/join#token=...) — matches DiagramForge JoinTeamGroupPage
// ============================================================================
export const JoinTeamPage: React.FC<{
  token: string;
  loggedIn: boolean;
  ssoEnabled: boolean;
  onRequireLogin: () => void;
  onJoined: (workspaceId: string) => Promise<void> | void;
  onGoHome: () => void;
}> = ({ token, loggedIn, ssoEnabled, onRequireLogin, onJoined, onGoHome }) => {
  const [preview, setPreview] = useState<InviteLinkPreview | null>(null);
  const [loading, setLoading] = useState(true);
  const [joining, setJoining] = useState(false);
  const [error, setError] = useState('');

  useEffect(() => {
    let active = true;
    setLoading(true);
    setError('');
    if (!token) {
      setError('邀请链接缺少有效的令牌参数');
      setLoading(false);
      return;
    }
    api
      .previewInviteLink(token)
      .then((res) => {
        if (active) setPreview(res);
      })
      .catch((err) => {
        if (active) setError(err instanceof Error ? err.message : '邀请链接无效、已过期或已被撤销');
      })
      .finally(() => {
        if (active) setLoading(false);
      });
    return () => {
      active = false;
    };
  }, [token]);

  const handleJoin = async () => {
    if (!loggedIn) {
      onRequireLogin();
      return;
    }
    if (joining) return;
    setJoining(true);
    setError('');
    try {
      const res = await api.joinInviteLink(token);
      await onJoined(res.workspaceId);
    } catch (err) {
      setError(err instanceof Error ? err.message : '加入团队空间失败');
    } finally {
      setJoining(false);
    }
  };

  return (
    <div className="flex min-h-screen flex-col items-center justify-center bg-canvas px-4 py-10 text-fg">
      <div className="w-full max-w-md rounded-2xl border border-line bg-surface p-6 shadow-panel space-y-5">
        <div className="flex items-center gap-2.5">
          <TokenyLogoMark size={30} />
          <div>
            <div className="text-sm font-bold text-fg">墨格 InkGrid</div>
            <div className="text-[11px] text-fg-muted">团队空间协作邀请</div>
          </div>
        </div>

        {loading ? (
          <div className="flex items-center justify-center gap-2 py-8 text-xs text-fg-muted">
            <Loader2 className="h-4 w-4 animate-spin text-brand" />
            正在校验邀请链接...
          </div>
        ) : error ? (
          <div className="space-y-4">
            <Alert tone="danger" title="无法使用此邀请链接" description={error} />
            <Button variant="secondary" className="w-full" onClick={onGoHome}>
              返回工作台
            </Button>
          </div>
        ) : preview ? (
          <div className="space-y-4">
            <div className="rounded-xl border border-line bg-subtle/50 p-4 space-y-2">
              <div className="text-xs text-fg-muted">
                {preview.inviterName ? `${preview.inviterName} 邀请你加入团队空间` : '你受邀加入团队空间'}
              </div>
              <div className="text-lg font-bold text-fg">{preview.workspaceName}</div>
              <div className="flex flex-wrap items-center gap-2 pt-1 text-[11px] text-fg-secondary">
                <Badge tone="brand" size="sm">
                  分配权限：{roleDisplayLabel(preview.role)}
                </Badge>
                <span>·</span>
                <span>{formatInviteExpiry(preview.expiresAt)}</span>
              </div>
            </div>

            {preview.alreadyMember ? (
              <div className="space-y-3">
                <Alert tone="info" title="你已经是该团队空间的成员，可以直接进入查看和协作报表。" />
                <Button variant="primary" className="w-full" onClick={() => void onJoined(preview.workspaceId)}>
                  立即进入团队空间
                </Button>
              </div>
            ) : (
              <div className="space-y-2.5">
                <Button variant="primary" className="w-full" loading={joining} onClick={() => void handleJoin()}>
                  <UserPlus className="h-4 w-4" />
                  {loggedIn ? '接受邀请并加入团队' : ssoEnabled ? '使用 Tokeny 账号登录并加入' : '登录后加入团队'}
                </Button>
                <Button variant="ghost" className="w-full" onClick={onGoHome}>
                  暂不加入，返回首页
                </Button>
              </div>
            )}
          </div>
        ) : null}
      </div>
    </div>
  );
};
