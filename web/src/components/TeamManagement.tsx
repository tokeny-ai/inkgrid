import React, { useCallback, useEffect, useState } from 'react';
import {
  Check,
  CheckCircle2,
  Copy,
  Link2,
  Loader2,
  RefreshCw,
  Trash2,
  UserCheck,
  Users,
} from 'lucide-react';
import { Alert, Badge, Button, Card, Dialog, Input, Select } from '@tokeny/ui';
import {
  api,
  type InviteLinkItem,
  type InviteLinkPreview,
  type SaaSWorkspace,
  type WorkspaceMemberItem,
} from '../api';
import { formatDisplayEmail } from '../tokeny';
import { TokenyLogoMark } from './TokenyHeader';

export function isPersonalSpace(ws: Pick<SaaSWorkspace, 'id' | 'kind'> | null | undefined): boolean {
  if (!ws) return true;
  if (ws.kind === 'team') return false;
  if (ws.kind === 'personal') return true;
  return ws.id === 'ws_default';
}

export function roleDisplayLabel(role?: string): string {
  if (role === 'owner') return '管理员';
  if (role === 'editor') return '可编辑';
  if (role === 'viewer') return '只读';
  return '成员';
}

export function formatInviteExpiry(expiresAt: number): string {
  if (!expiresAt) return '永久有效';
  const diff = expiresAt - Date.now();
  if (diff <= 0) return '已过期';
  const hours = Math.round(diff / 3_600_000);
  if (hours < 24) return `约 ${Math.max(1, hours)} 小时后过期`;
  const days = Math.round(hours / 24);
  return `约 ${days} 天后过期`;
}

export function buildJoinUrl(origin: string, token: string): string {
  return `${origin.replace(/\/+$/, '')}/join#token=${encodeURIComponent(token)}`;
}

// ============================================================================
// 1. CreateTeamDialog (matches DiagramForge CreateTeamGroupDialog)
// ============================================================================
export const CreateTeamDialog: React.FC<{
  open: boolean;
  onClose: () => void;
  onCreated: (ws: SaaSWorkspace) => void;
}> = ({ open, onClose, onCreated }) => {
  const [name, setName] = useState('');
  const [saving, setSaving] = useState(false);
  const [err, setErr] = useState('');

  useEffect(() => {
    if (open) {
      setName('');
      setErr('');
    }
  }, [open]);

  const submit = async (e: React.FormEvent) => {
    e.preventDefault();
    const trimmed = name.trim();
    if (!trimmed || saving) return;
    setSaving(true);
    setErr('');
    try {
      const ws = await api.createTeamWorkspace(trimmed);
      onCreated(ws);
      onClose();
    } catch (ex) {
      setErr(ex instanceof Error ? ex.message : '创建团队空间失败');
    } finally {
      setSaving(false);
    }
  };

  return (
    <Dialog
      open={open}
      onOpenChange={(v) => { if (!v) onClose(); }}
      title="新建团队空间"
      description="创建独立的团队协作空间，支持多人协同编辑报表并通过邀请链接管理成员。"
      size="sm"
      footer={
        <>
          <Button variant="secondary" onClick={onClose}>
            取消
          </Button>
          <Button variant="primary" loading={saving} disabled={!name.trim()} onClick={submit}>
            创建团队空间
          </Button>
        </>
      }
    >
      <form onSubmit={submit} className="space-y-3">
        {err && <Alert tone="danger" title={err} />}
        <Input
          label="团队空间名称"
          required
          autoFocus
          value={name}
          onChange={(e) => setName(e.target.value)}
          placeholder="例如：财务分析小组、供应链单据团队"
          hint="创建后可随时在左下角空间切换器中于「个人空间」与「团队空间」间切换。"
        />
      </form>
    </Dialog>
  );
};

// ============================================================================
// 2. InviteLinksPanel (matches DiagramForge InviteLinksSection)
// ============================================================================
const EXPIRY_OPTIONS = [
  { value: '24', label: '24 小时' },
  { value: '168', label: '7 天' },
  { value: '720', label: '30 天' },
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

export const InviteLinksPanel: React.FC<{ workspaceId: string }> = ({ workspaceId }) => {
  const [links, setLinks] = useState<InviteLinkItem[]>([]);
  const [loading, setLoading] = useState(false);
  const [role, setRole] = useState<'editor' | 'viewer'>('editor');
  const [expiry, setExpiry] = useState('168');
  const [maxUses, setMaxUses] = useState('0');
  const [creating, setCreating] = useState(false);
  const [freshUrl, setFreshUrl] = useState('');
  const [copied, setCopied] = useState(false);
  const [err, setErr] = useState('');

  const load = useCallback(async () => {
    setLoading(true);
    setErr('');
    try {
      setLinks(await api.listInviteLinks(workspaceId));
    } catch (ex) {
      setLinks([]);
      setErr(ex instanceof Error ? ex.message : '加载邀请链接失败');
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
      window.setTimeout(() => setCopied(false), 1800);
    } catch {
      setErr('复制失败，请手动选中链接复制');
    }
  };

  const create = async () => {
    if (creating) return;
    setCreating(true);
    setErr('');
    try {
      const created = await api.createInviteLink(workspaceId, {
        role,
        expiresInHours: Number(expiry),
        maxUses: Number(maxUses),
      });
      if (created.token) {
        const url = buildJoinUrl(window.location.origin, created.token);
        setFreshUrl(url);
        void copy(url);
      }
      setLinks((prev) => [created, ...prev.filter((l) => l.id !== created.id)]);
    } catch (ex) {
      setErr(ex instanceof Error ? ex.message : '生成邀请链接失败');
    } finally {
      setCreating(false);
    }
  };

  const revoke = async (linkId: string) => {
    try {
      await api.revokeInviteLink(workspaceId, linkId);
      setLinks((prev) => prev.map((l) => (l.id === linkId ? { ...l, revoked: true } : l)));
    } catch (ex) {
      setErr(ex instanceof Error ? ex.message : '撤销失败');
    }
  };

  return (
    <div className="rounded-xl border border-line bg-canvas p-4 space-y-3">
      <div className="flex items-center justify-between gap-2">
        <div className="flex items-center gap-1.5 text-xs font-semibold text-fg">
          <Link2 className="h-3.5 w-3.5 text-brand" />
          <span>团队邀请链接</span>
          <span className="font-normal text-[11px] text-fg-muted">发送给同事即可一键加入本团队空间</span>
        </div>
        <Button size="sm" variant="ghost" onClick={() => void load()} leadingIcon={<RefreshCw className={`h-3 w-3 ${loading ? 'animate-spin' : ''}`} />}>
          刷新
        </Button>
      </div>

      {err && <Alert tone="danger" title={err} />}

      <div className="grid grid-cols-1 gap-2 sm:grid-cols-[1fr_1fr_1fr_auto]">
        <Select size="sm" value={role} onValueChange={(v) => setRole(v as 'editor' | 'viewer')} options={INVITE_ROLE_OPTIONS} />
        <Select size="sm" value={expiry} onValueChange={(v) => { if (v !== null) setExpiry(v); }} options={EXPIRY_OPTIONS} />
        <Select size="sm" value={maxUses} onValueChange={(v) => { if (v !== null) setMaxUses(v); }} options={MAX_USES_OPTIONS} />
        <Button size="sm" variant="primary" loading={creating} onClick={() => void create()}>
          生成邀请链接
        </Button>
      </div>

      {freshUrl && (
        <div className="flex items-center gap-2 rounded-lg border border-brand-border bg-brand-soft/60 px-3 py-2">
          <span className="flex-1 truncate font-mono text-[11px] text-fg">{freshUrl}</span>
          <Button
            size="sm"
            variant="secondary"
            onClick={() => void copy(freshUrl)}
            leadingIcon={copied ? <Check className="h-3.5 w-3.5 text-emerald-500" /> : <Copy className="h-3.5 w-3.5" />}
          >
            {copied ? '已复制' : '复制'}
          </Button>
        </div>
      )}

      {links.length > 0 && (
        <div className="divide-y divide-line rounded-lg border border-line bg-surface">
          {links.map((l) => {
            const expired = l.expiresAt > 0 && Date.now() >= l.expiresAt;
            const exhausted = l.maxUses > 0 && l.useCount >= l.maxUses;
            const active = !l.revoked && !expired && !exhausted;
            return (
              <div key={l.id} className="flex items-center justify-between gap-2 px-3 py-2 text-xs">
                <div className="flex flex-wrap items-center gap-2 min-w-0">
                  <Badge size="sm" tone={active ? 'brand' : 'neutral'}>
                    {roleDisplayLabel(l.role)}
                  </Badge>
                  <span className="text-[11px] text-fg-secondary">
                    已用 {l.useCount}
                    {l.maxUses > 0 ? ` / ${l.maxUses}` : ' 次'}
                  </span>
                  <span className="text-[11px] text-fg-muted">
                    {l.revoked ? '已撤销' : formatInviteExpiry(l.expiresAt)}
                  </span>
                </div>
                {active && (
                  <Button
                    size="sm"
                    variant="ghost"
                    onClick={() => void revoke(l.id)}
                    leadingIcon={<Trash2 className="h-3.5 w-3.5 text-rose-500" />}
                  >
                    撤销
                  </Button>
                )}
              </div>
            );
          })}
        </div>
      )}
    </div>
  );
};

// ============================================================================
// 3. TeamMembersModal (unified Team Management Modal with Invite Links)
// ============================================================================
export const TeamMembersModal: React.FC<{
  open: boolean;
  onClose: () => void;
  workspace: SaaSWorkspace | null;
  currentUserId?: string;
  onCreateTeam: () => void;
}> = ({ open, onClose, workspace, currentUserId, onCreateTeam }) => {
  const [members, setMembers] = useState<WorkspaceMemberItem[]>([]);
  const [loading, setLoading] = useState(false);
  const [err, setErr] = useState('');

  const personal = isPersonalSpace(workspace);
  const isOwner = !workspace?.myRole || workspace.myRole === 'owner';

  const loadMembers = useCallback(async () => {
    if (!workspace?.id) return;
    setLoading(true);
    setErr('');
    try {
      setMembers(await api.listWorkspaceMembers(workspace.id));
    } catch (ex) {
      setErr(ex instanceof Error ? ex.message : '加载成员列表失败');
    } finally {
      setLoading(false);
    }
  }, [workspace?.id]);

  useEffect(() => {
    if (open && workspace?.id) void loadMembers();
  }, [open, workspace?.id, loadMembers]);

  const handleRoleChange = async (userId: string, role: 'owner' | 'editor' | 'viewer') => {
    if (!workspace?.id) return;
    setErr('');
    try {
      await api.updateWorkspaceMemberRole(workspace.id, userId, role);
      setMembers((prev) => prev.map((m) => (m.userId === userId ? { ...m, role } : m)));
    } catch (ex) {
      setErr(ex instanceof Error ? ex.message : '修改角色失败');
    }
  };

  const handleRemove = async (userId: string) => {
    if (!workspace?.id) return;
    setErr('');
    try {
      await api.removeWorkspaceMember(workspace.id, userId);
      setMembers((prev) => prev.filter((m) => m.userId !== userId));
    } catch (ex) {
      setErr(ex instanceof Error ? ex.message : '移除成员失败');
    }
  };

  return (
    <Dialog
      open={open}
      onOpenChange={(v) => { if (!v) onClose(); }}
      title={personal ? '个人空间' : `团队成员与邀请 · ${workspace?.name || ''}`}
      description={
        personal
          ? '个人空间仅归你本人使用；需要邀请同事协同制作报表时，请创建或切换到团队空间。'
          : '生成邀请链接发给同事加入团队，并统一管理成员编辑权限。'
      }
      size="lg"
    >
      <div className="space-y-4">
        {err && <Alert tone="danger" title={err} />}

        {personal ? (
          <div className="rounded-xl border border-dashed border-line bg-canvas p-6 text-center space-y-3">
            <div className="mx-auto flex h-11 w-11 items-center justify-center rounded-full bg-brand-soft text-brand">
              <Users className="h-5 w-5" />
            </div>
            <div className="text-sm font-semibold text-fg">当前位于「个人空间」</div>
            <p className="mx-auto max-w-md text-xs text-fg-muted">
              个人空间中的报表与数据源仅自己可见。点击下方按钮创建一个团队空间，即可生成邀请链接与同事共享报表和模板。
            </p>
            <Button
              variant="primary"
              onClick={() => {
                onClose();
                onCreateTeam();
              }}
              leadingIcon={<Users className="h-4 w-4" />}
            >
              新建团队空间
            </Button>
          </div>
        ) : (
          <>
            {isOwner && workspace && <InviteLinksPanel workspaceId={workspace.id} />}

            <div className="space-y-2">
              <div className="flex items-center justify-between text-xs font-semibold text-fg">
                <span className="inline-flex items-center gap-1.5">
                  <UserCheck className="h-3.5 w-3.5 text-brand" />
                  空间成员 ({members.length})
                </span>
              </div>

              {loading ? (
                <div className="flex items-center justify-center gap-2 py-8 text-xs text-fg-muted">
                  <Loader2 className="h-4 w-4 animate-spin text-brand" />
                  加载成员中...
                </div>
              ) : members.length === 0 ? (
                <div className="rounded-xl border border-line bg-canvas py-6 text-center text-xs text-fg-muted">
                  暂无已加入成员，使用上方邀请链接邀请第一位协作者。
                </div>
              ) : (
                <div className="divide-y divide-line rounded-xl border border-line bg-surface">
                  {members.map((m) => {
                    const isSelf = currentUserId && m.userId === currentUserId;
                    return (
                      <div key={m.userId} className="flex flex-wrap items-center justify-between gap-2 px-3.5 py-2.5 text-xs">
                        <div className="min-w-0">
                          <div className="flex items-center gap-2 font-semibold text-fg">
                            <span className="truncate">{m.displayName || '团队成员'}</span>
                            {isSelf && <Badge size="sm" tone="brand">我</Badge>}
                          </div>
                          <div className="text-[11px] text-fg-muted">{formatDisplayEmail(m.email)}</div>
                        </div>
                        <div className="flex items-center gap-2">
                          {isOwner && !isSelf ? (
                            <>
                              <div className="w-[104px]">
                                <Select
                                  size="sm"
                                  value={m.role}
                                  onValueChange={(v) => void handleRoleChange(m.userId, v as 'owner' | 'editor' | 'viewer')}
                                  options={[
                                    { value: 'owner', label: '管理员' },
                                    { value: 'editor', label: '可编辑' },
                                    { value: 'viewer', label: '只读' },
                                  ]}
                                />
                              </div>
                              <Button
                                size="sm"
                                variant="ghost"
                                onClick={() => void handleRemove(m.userId)}
                                leadingIcon={<Trash2 className="h-3.5 w-3.5 text-rose-500" />}
                              >
                                移除
                              </Button>
                            </>
                          ) : (
                            <Badge size="sm" tone={m.role === 'owner' ? 'brand' : 'neutral'}>
                              {roleDisplayLabel(m.role)}
                            </Badge>
                          )}
                        </div>
                      </div>
                    );
                  })}
                </div>
              )}
            </div>
          </>
        )}
      </div>
    </Dialog>
  );
};

// ============================================================================
// 4. JoinTeamPage (/join#token=...) — matches DiagramForge JoinTeamGroupPage
// ============================================================================
export const JoinTeamPage: React.FC<{
  token: string;
  loggedIn: boolean;
  ssoEnabled: boolean;
  onRequireLogin: () => void;
  onJoined: (workspaceId: string) => Promise<void>;
  onGoHome: () => void;
}> = ({ token, loggedIn, ssoEnabled, onRequireLogin, onJoined, onGoHome }) => {
  const [preview, setPreview] = useState<InviteLinkPreview | null>(null);
  const [loading, setLoading] = useState(Boolean(token));
  const [joining, setJoining] = useState(false);
  const [err, setErr] = useState(token ? '' : '邀请链接不完整，请检查复制的地址。');

  useEffect(() => {
    if (!token) return;
    let cancelled = false;
    setLoading(true);
    api
      .previewInviteLink(token)
      .then((res) => {
        if (!cancelled) setPreview(res);
      })
      .catch((ex: unknown) => {
        if (!cancelled) setErr(ex instanceof Error ? ex.message : '邀请链接无效、已过期或已撤销。');
      })
      .finally(() => {
        if (!cancelled) setLoading(false);
      });
    return () => {
      cancelled = true;
    };
  }, [token]);

  const handleJoin = async () => {
    if (!loggedIn) {
      onRequireLogin();
      return;
    }
    setJoining(true);
    setErr('');
    try {
      const res = await api.joinInviteLink(token);
      await onJoined(res.workspaceId);
    } catch (ex) {
      setErr(ex instanceof Error ? ex.message : '加入团队空间失败');
    } finally {
      setJoining(false);
    }
  };

  return (
    <div className="flex min-h-screen w-screen flex-col items-center justify-center bg-canvas px-4 py-8 text-fg">
      <Card variant="elevated" className="w-full max-w-md p-6">
        <div className="flex items-center gap-2.5">
          <TokenyLogoMark size={32} className="shrink-0" />
          <div>
            <div className="text-sm font-bold text-fg">加入团队空间</div>
            <div className="text-[11px] text-fg-muted">墨格 InkGrid 团队协作邀请</div>
          </div>
        </div>

        <div className="mt-5">
          {loading ? (
            <div className="flex items-center justify-center gap-2 py-10 text-xs text-fg-muted">
              <Loader2 className="h-4 w-4 animate-spin text-brand" />
              正在验证邀请链接...
            </div>
          ) : err ? (
            <Alert tone="danger" title={err} />
          ) : preview ? (
            <div className="space-y-4">
              <div className="rounded-xl border border-brand-border/70 bg-brand-soft/45 p-4">
                <div className="flex items-center gap-2.5">
                  <span className="inline-flex h-9 w-9 shrink-0 items-center justify-center rounded-xl bg-brand text-white">
                    <Users className="h-4 w-4" />
                  </span>
                  <div className="min-w-0">
                    <div className="truncate text-sm font-bold text-fg">
                      {preview.workspaceName || '团队空间'}
                    </div>
                    <div className="text-[11px] text-fg-muted">
                      {preview.inviterName ? `${preview.inviterName} 邀请你加入` : '你收到了团队协作邀请'}
                    </div>
                  </div>
                </div>
                <dl className="mt-3 grid grid-cols-2 gap-2 text-[11px]">
                  <div>
                    <dt className="text-fg-muted">加入后的角色</dt>
                    <dd className="mt-0.5 font-semibold text-fg">{roleDisplayLabel(preview.role)}</dd>
                  </div>
                  <div>
                    <dt className="text-fg-muted">链接有效期</dt>
                    <dd className="mt-0.5 font-semibold text-fg">{formatInviteExpiry(preview.expiresAt)}</dd>
                  </div>
                </dl>
              </div>
              {preview.alreadyMember && (
                <div className="flex items-center gap-1.5 text-[11px] text-emerald-600 dark:text-emerald-400">
                  <CheckCircle2 className="h-3.5 w-3.5" />
                  你已是该团队空间成员，可直接进入
                </div>
              )}
              <Button variant="primary" loading={joining} onClick={() => void handleJoin()} className="w-full">
                {!loggedIn
                  ? ssoEnabled
                    ? '登录 Tokeny 账号并加入'
                    : '登录账号后加入'
                  : preview.alreadyMember
                    ? '进入团队空间'
                    : '加入团队空间'}
              </Button>
            </div>
          ) : null}
        </div>

        <div className="mt-5 border-t border-line pt-4 text-center">
          <Button variant="ghost" size="sm" onClick={onGoHome}>
            返回墨格工作台
          </Button>
        </div>
      </Card>
    </div>
  );
};
