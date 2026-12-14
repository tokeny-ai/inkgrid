import React, { useEffect, useMemo, useRef, useState } from 'react';
import {
  ArrowRight,
  BookCopy,
  ChevronDown,
  Copy,
  Database,
  Eye,
  FileSpreadsheet,
  FolderKanban,
  KeyRound,
  LayoutGrid,
  Loader2,
  Menu,
  Moon,
  Plus,
  Search,
  Store,
  Sun,
  Trash2,
  Upload,
  Users,
} from 'lucide-react';
import {
  Badge,
  BottomNavigationBar,
  Button,
  Dialog,
  Drawer,
  DropdownMenu,
  EmptyState,
  IconButton,
  Input,
  NavigationRail,
  Segmented,
  SpaceSwitcher,
  useWindowSizeClass,
  type DropdownMenuItem,
  type WorkspaceSpaceItem,
} from '@tokeny/ui';
import { api, type AIQuota, type AuthConfig, type AuthUser, type SaaSWorkspace } from '../api';
import {
  TokenyAppSwitcher,
  TokenyCreditsPill,
  TokenyLogoMark,
  TokenyUserMenu,
} from '../components/TokenyHeader';
import { isPersonalSpace, roleDisplayLabel } from '../components/TeamManagement';
import type { TemplateSummary } from '../types';

/** 我的报表 (the workspace's own reports) vs 官方样板 (read-only samples shared by every workspace). */
export type WorkspaceSection = 'mine' | 'samples';

type ModeFilter = 'all' | 'grid' | 'form';

interface WorkspacePageProps {
  section: WorkspaceSection;
  templates: TemplateSummary[];
  loadingTemplates?: boolean;
  authConfig: AuthConfig | null;
  authUser: AuthUser | null;
  workspaces: SaaSWorkspace[];
  activeWorkspace: SaaSWorkspace | null;
  aiQuota: AIQuota | null;
  refreshingCredits: boolean;
  rechargeUrl: string;
  theme: 'light' | 'dark';
  onToggleTheme: () => void;
  onSelectWorkspace: (workspaceId: string) => void;
  onCreateTeam: () => void;
  onOpenTeamManage: () => void;
  onNavigate: (path: string) => void;
  onCreateTemplate: (mode: 'grid' | 'form') => Promise<void>;
  /** Copies an official sample into 我的报表 and opens the copy. */
  onUseSample: (sampleId: string) => Promise<void>;
  onDeleteTemplate: (id: string, e: React.MouseEvent) => Promise<void>;
  onImportJSON: (file: File) => void;
  onOpenMarketplace: () => void;
  onOpenDatasources: () => void;
  onOpenApiKeys: () => void;
  onRefreshCredits: () => void;
  onLogout: () => void;
}

function formatUpdated(iso: string): string {
  const t = Date.parse(iso);
  if (!Number.isFinite(t)) return '';
  const diff = Date.now() - t;
  if (diff < 60_000) return '刚刚更新';
  if (diff < 3_600_000) return `${Math.floor(diff / 60_000)} 分钟前`;
  if (diff < 86_400_000) return `${Math.floor(diff / 3_600_000)} 小时前`;
  const d = new Date(t);
  return `${d.getFullYear()}-${String(d.getMonth() + 1).padStart(2, '0')}-${String(d.getDate()).padStart(2, '0')}`;
}

export const WorkspacePage: React.FC<WorkspacePageProps> = ({
  section,
  templates,
  loadingTemplates = false,
  authConfig,
  authUser,
  workspaces,
  activeWorkspace,
  aiQuota,
  refreshingCredits,
  rechargeUrl,
  theme,
  onToggleTheme,
  onSelectWorkspace,
  onCreateTeam,
  onOpenTeamManage,
  onNavigate,
  onCreateTemplate,
  onUseSample,
  onDeleteTemplate,
  onImportJSON,
  onOpenMarketplace,
  onOpenDatasources,
  onOpenApiKeys,
  onRefreshCredits,
  onLogout,
}) => {
  const [modeFilter, setModeFilter] = useState<ModeFilter>('all');
  const [query, setQuery] = useState('');
  const [creatingMode, setCreatingMode] = useState<'grid' | 'form' | null>(null);
  const [usingId, setUsingId] = useState<string | null>(null);
  const [previewSample, setPreviewSample] = useState<TemplateSummary | null>(null);
  const [drawerOpen, setDrawerOpen] = useState(false);

  const { isCompact, isMedium } = useWindowSizeClass();
  const isDesktop = !isCompact && !isMedium;

  useEffect(() => {
    setQuery('');
    setModeFilter('all');
  }, [section]);

  const myReports = useMemo(
    () =>
      templates
        .filter((t) => !t.isBuiltin)
        .sort((a, b) => (Date.parse(b.updatedAt) || 0) - (Date.parse(a.updatedAt) || 0)),
    [templates],
  );
  const samples = useMemo(() => templates.filter((t) => t.isBuiltin), [templates]);
  const source = section === 'mine' ? myReports : samples;

  const modeCounts = useMemo(
    () => ({
      all: source.length,
      grid: source.filter((t) => t.mode === 'grid').length,
      form: source.filter((t) => t.mode === 'form').length,
    }),
    [source],
  );

  const visible = useMemo(() => {
    const q = query.trim().toLowerCase();
    return source.filter((t) => {
      if (modeFilter !== 'all' && t.mode !== modeFilter) return false;
      if (q) return (t.name + ' ' + (t.description || '') + ' ' + t.paper).toLowerCase().includes(q);
      return true;
    });
  }, [source, modeFilter, query]);

  const spaceItems = useMemo<WorkspaceSpaceItem[]>(() => {
    const list = workspaces.length > 0 ? workspaces : activeWorkspace ? [activeWorkspace] : [];
    return list.map((w) => {
      const personal = isPersonalSpace(w);
      return {
        id: w.id,
        name: personal ? '个人空间' : w.name,
        kind: personal ? 'personal' : 'team',
        roleLabel: !personal && w.myRole ? roleDisplayLabel(w.myRole) : undefined,
        memberCount: !personal ? w.memberCount : undefined,
      };
    });
  }, [workspaces, activeWorkspace]);

  const activeIsPersonal = isPersonalSpace(activeWorkspace);

  const handleQuickCreate = async (mode: 'grid' | 'form') => {
    setCreatingMode(mode);
    try {
      await onCreateTemplate(mode);
    } finally {
      setCreatingMode(null);
    }
  };

  const handleUseSample = async (id: string) => {
    if (usingId) return;
    setUsingId(id);
    try {
      await onUseSample(id);
    } finally {
      setUsingId(null);
      setPreviewSample(null);
    }
  };

  const createMenuItems: DropdownMenuItem[] = [
    {
      id: 'grid',
      label: '空白网格报表',
      icon: <FileSpreadsheet size={15} className="text-brand" />,
      onSelect: () => void handleQuickCreate('grid'),
    },
    {
      id: 'form',
      label: '空白单据套打',
      icon: <LayoutGrid size={15} className="text-brand" />,
      onSelect: () => void handleQuickCreate('form'),
    },
    {
      id: 'samples',
      label: '从官方样板创建',
      icon: <BookCopy size={15} className="text-emerald-600" />,
      dividerBefore: true,
      onSelect: () => {
        setDrawerOpen(false);
        onNavigate('/workspace/samples');
      },
    },
    {
      id: 'market',
      label: '从行业模板市场创建 (39)',
      icon: <Store size={15} className="text-emerald-600" />,
      onSelect: () => {
        setDrawerOpen(false);
        onOpenMarketplace();
      },
    },
  ];

  const isMine = section === 'mine';
  const filtering = query.trim() !== '' || modeFilter !== 'all';

  const renderSidebarBody = (inDrawer = false) => (
    <>
      {!inDrawer && (
        <div className="tk-ws-rail-hdr">
          <TokenyAppSwitcher currentAppId="inkgrid" rechargeUrl={rechargeUrl} />
          <a
            href="/"
            onClick={(e) => {
              e.preventDefault();
              onNavigate('/');
            }}
            className="inline-flex items-center gap-2 no-underline min-w-0"
            title="返回墨格产品首页"
          >
            <TokenyLogoMark size={24} />
            <span className="text-[15px] font-bold text-fg truncate">墨格</span>
            <span className="text-[12px] font-medium text-fg-dim truncate">InkGrid</span>
          </a>
        </div>
      )}

      <div className="p-3">
        <DropdownMenu
          align="start"
          items={createMenuItems}
          trigger={
            <Button
              variant="primary"
              loading={creatingMode !== null}
              leadingIcon={<Plus size={15} />}
              className="w-full justify-center"
            >
              <span>新建报表</span>
              <ChevronDown size={13} className="opacity-80 ml-0.5" />
            </Button>
          }
        />
      </div>

      <nav className="tk-ws-nav">
        <button
          type="button"
          onClick={() => {
            setDrawerOpen(false);
            onNavigate('/workspace');
          }}
          className={`tk-ws-nav-item ${isMine ? 'active' : ''}`}
        >
          <span className="inline-flex items-center gap-2.5">
            <FolderKanban size={15} />
            <span>{activeIsPersonal ? '我的报表' : '团队报表'}</span>
          </span>
          <span className="text-[11px] tabular-nums opacity-75">{myReports.length}</span>
        </button>

        <div className="px-3 pt-3 pb-1 text-[11px] font-medium text-fg-dim">模板</div>

        <button
          type="button"
          onClick={() => {
            setDrawerOpen(false);
            onNavigate('/workspace/samples');
          }}
          className={`tk-ws-nav-item ${!isMine ? 'active' : ''}`}
        >
          <span className="inline-flex items-center gap-2.5">
            <BookCopy size={15} />
            <span>官方样板</span>
          </span>
          <span className="text-[11px] tabular-nums opacity-75">{samples.length}</span>
        </button>

        <button
          type="button"
          onClick={() => {
            setDrawerOpen(false);
            onOpenMarketplace();
          }}
          className="tk-ws-nav-item"
        >
          <span className="inline-flex items-center gap-2.5">
            <Store size={15} />
            <span>行业模板市场</span>
          </span>
          <span className="text-[11px] tabular-nums opacity-75">39</span>
        </button>

        <div className="my-1.5 border-t border-line" />

        <button
          type="button"
          onClick={() => {
            setDrawerOpen(false);
            onOpenTeamManage();
          }}
          className="tk-ws-nav-item"
        >
          <span className="inline-flex items-center gap-2.5">
            <Users size={15} />
            <span>{activeIsPersonal ? '空间与团队协作' : '团队成员与邀请'}</span>
          </span>
          {!activeIsPersonal && activeWorkspace?.memberCount ? (
            <span className="text-[11px] tabular-nums opacity-75">{activeWorkspace.memberCount}</span>
          ) : null}
        </button>

        <button
          type="button"
          onClick={() => {
            setDrawerOpen(false);
            onOpenDatasources();
          }}
          className="tk-ws-nav-item"
        >
          <span className="inline-flex items-center gap-2.5">
            <Database size={15} />
            <span>数据源管理</span>
          </span>
        </button>

        <button
          type="button"
          onClick={() => {
            setDrawerOpen(false);
            onOpenApiKeys();
          }}
          className="tk-ws-nav-item"
        >
          <span className="inline-flex items-center gap-2.5">
            <KeyRound size={15} />
            <span>开放 API 密钥</span>
          </span>
        </button>
      </nav>

      {/* Unified Bottom-Left Space Switcher (matches DiagramForge) */}
      {spaceItems.length > 0 && (
        <div className="mt-auto border-t border-line bg-surface p-2.5">
          <SpaceSwitcher
            spaces={spaceItems}
            activeId={activeWorkspace?.id || spaceItems[0].id}
            onSelect={(id) => {
              setDrawerOpen(false);
              onSelectWorkspace(id);
            }}
            onCreateTeam={() => {
              setDrawerOpen(false);
              onCreateTeam();
            }}
          />
        </div>
      )}
    </>
  );

  return (
    <div className={isCompact ? 'tk-ws-shell !flex-col' : 'tk-ws-shell'}>
      {/* Desktop: 240px Full Sidebar */}
      {isDesktop && <aside className="tk-ws-rail">{renderSidebarBody(false)}</aside>}

      {/* Tablet (600-1023px): 72px NavigationRail with 56px aligned hamburger header (no logo) */}
      {isMedium && (
        <NavigationRail
          header={
            <IconButton
              size="sm"
              variant="ghost"
              label="展开导航栏"
              onClick={() => setDrawerOpen(true)}
            >
              <Menu size={18} />
            </IconButton>
          }
          fab={
            <button
              type="button"
              onClick={() => void handleQuickCreate('grid')}
              title="新建网格报表"
              className="flex h-11 w-11 items-center justify-center rounded-2xl bg-brand text-white shadow-sm hover:opacity-95 transition-opacity cursor-pointer"
            >
              <Plus size={18} />
            </button>
          }
          activeId={isMine ? 'mine' : 'samples'}
          onChange={(id) => {
            if (id === 'mine') onNavigate('/workspace');
            else if (id === 'samples') onNavigate('/workspace/samples');
            else if (id === 'market') onOpenMarketplace();
            else if (id === 'team') onOpenTeamManage();
          }}
          items={[
            { id: 'mine', label: '报表', icon: <FolderKanban size={18} /> },
            { id: 'samples', label: '样板', icon: <BookCopy size={18} />, badge: samples.length },
            { id: 'market', label: '市场', icon: <Store size={18} /> },
            { id: 'team', label: '团队', icon: <Users size={18} /> },
          ]}
        />
      )}

      {/* Mobile & Tablet Drawer */}
      {!isDesktop && (
        <Drawer
          open={drawerOpen}
          onClose={() => setDrawerOpen(false)}
          side="left"
          size="sm"
          title={
            <span className="inline-flex items-center gap-2">
              <TokenyLogoMark size={22} />
              <span>墨格 InkGrid</span>
            </span>
          }
        >
          <div className="-m-5 flex min-h-full flex-col">{renderSidebarBody(true)}</div>
        </Drawer>
      )}

      {/* Right Main Area */}
      <div className="tk-ws-main min-w-0">
        {/* Locked 56px Topbar */}
        <header className="tk-ws-topbar !px-3 sm:!px-5">
          <div className="tk-ws-topbar-left min-w-0">
            {isCompact && (
              <IconButton
                size="sm"
                variant="ghost"
                label="打开菜单"
                onClick={() => setDrawerOpen(true)}
              >
                <Menu size={18} />
              </IconButton>
            )}
            {isCompact && <TokenyLogoMark size={22} className="shrink-0" />}

            {/* Unified Space Badge matching DiagramForge */}
            <Badge
              size="sm"
              tone={activeIsPersonal ? 'success' : 'brand'}
              icon={<Users size={12} />}
              className="shrink-0 max-w-[144px] truncate"
            >
              {activeIsPersonal ? '个人空间' : activeWorkspace?.name || '团队空间'}
            </Badge>

            {!isMedium && (
              <h1 className="tk-ws-topbar-title truncate">
                {isMine ? (activeIsPersonal ? '我的报表' : '团队报表') : '官方样板'}
              </h1>
            )}
            {isDesktop && <span className="tk-ws-count-pill shrink-0">{visible.length}</span>}

            {isDesktop && (
              <Button
                size="sm"
                variant="secondary"
                leadingIcon={<Users size={13} />}
                onClick={onOpenTeamManage}
                className="ml-1 shrink-0"
              >
                {activeIsPersonal ? '创建团队' : `成员${activeWorkspace?.memberCount ? ` (${activeWorkspace.memberCount})` : ''}`}
              </Button>
            )}

            {isDesktop && (
              <div className="ml-2">
                <Segmented
                  size="sm"
                  value={modeFilter}
                  onValueChange={(v) => setModeFilter(v as ModeFilter)}
                  options={[
                    { value: 'all', label: `全部 ${modeCounts.all}` },
                    { value: 'grid', label: `网格报表 ${modeCounts.grid}` },
                    { value: 'form', label: `单据套打 ${modeCounts.form}` },
                  ]}
                />
              </div>
            )}
          </div>

          <div className="tk-ws-topbar-right shrink-0">
            {!isCompact && (
              <div className={isMedium ? 'w-[156px]' : 'w-[210px]'}>
                <Input
                  size="sm"
                  value={query}
                  onChange={(e) => setQuery(e.target.value)}
                  placeholder={isMine ? '搜索报表名称...' : '搜索官方样板...'}
                  leadingIcon={<Search size={14} />}
                  clearable
                  onClear={() => setQuery('')}
                />
              </div>
            )}

            <IconButton
              size="sm"
              variant="ghost"
              label={theme === 'dark' ? '切换浅色主题' : '切换深色主题'}
              onClick={onToggleTheme}
            >
              {theme === 'dark' ? <Sun size={16} /> : <Moon size={16} />}
            </IconButton>

            {!isCompact && (
              <TokenyCreditsPill
                points={aiQuota?.totalAvailablePoints}
                pointsPerCredit={aiQuota?.pointsPerCredit}
                refreshing={refreshingCredits}
                rechargeUrl={rechargeUrl}
                ssoEnabled={!!authConfig?.ssoEnabled}
                onRefresh={onRefreshCredits}
              />
            )}

            <TokenyUserMenu
              user={authUser}
              ssoEnabled={!!authConfig?.ssoEnabled}
              rechargeUrl={rechargeUrl}
              onLogout={authConfig?.ssoEnabled ? onLogout : undefined}
              onOpenConsole={onOpenApiKeys}
            />
          </div>
        </header>

        {/* Scrollable Workspace Content */}
        <main className={`flex-1 overflow-y-auto p-3 sm:p-6 ${isCompact ? 'pb-24' : ''}`}>
          <div className="max-w-7xl mx-auto space-y-4 sm:space-y-5">
            {isCompact && (
              <Input
                size="sm"
                value={query}
                onChange={(e) => setQuery(e.target.value)}
                placeholder={isMine ? '搜索报表名称...' : '搜索官方样板...'}
                leadingIcon={<Search size={14} />}
                clearable
                onClear={() => setQuery('')}
              />
            )}

            {!isDesktop && (
              <div className="flex items-center justify-between gap-2 overflow-x-auto">
                <Segmented
                  size="sm"
                  value={modeFilter}
                  onValueChange={(v) => setModeFilter(v as ModeFilter)}
                  options={[
                    { value: 'all', label: `全部 ${modeCounts.all}` },
                    { value: 'grid', label: `网格 ${modeCounts.grid}` },
                    { value: 'form', label: `套打 ${modeCounts.form}` },
                  ]}
                />
                {isCompact && (
                  <Button size="sm" variant="secondary" leadingIcon={<Users size={13} />} onClick={onOpenTeamManage}>
                    {activeIsPersonal ? '建团队' : '成员'}
                  </Button>
                )}
              </div>
            )}

            {/* Quick Action Bar */}
            <div className="flex flex-wrap items-center justify-between gap-3 rounded-2xl bg-surface border border-line px-4 py-3 sm:px-5 sm:py-3.5">
              <div className="text-xs text-fg-secondary">
                {isMine ? (
                  <>
                    当前空间：<b className="text-fg">{activeIsPersonal ? '个人空间' : activeWorkspace?.name}</b>。点击卡片进入
                    <b className="text-fg"> 在线操作台</b> 编辑、套打与导出。
                  </>
                ) : (
                  <>
                    官方样板供参考与套用，不会被修改。点 <b className="text-fg">使用此模板</b>{' '}
                    将复制一份到当前空间再编辑。
                  </>
                )}
              </div>
              <div className={isCompact ? 'grid w-full grid-cols-2 gap-2' : 'flex flex-wrap items-center gap-2'}>
                {isMine ? (
                  <>
                    <Button
                      size="sm"
                      variant="primary"
                      leadingIcon={<FileSpreadsheet size={14} />}
                      loading={creatingMode === 'grid'}
                      onClick={() => void handleQuickCreate('grid')}
                    >
                      新建网格报表
                    </Button>
                    <Button
                      size="sm"
                      variant="secondary"
                      leadingIcon={<LayoutGrid size={14} className="text-brand" />}
                      loading={creatingMode === 'form'}
                      onClick={() => void handleQuickCreate('form')}
                    >
                      新建单据套打
                    </Button>
                    <label className="inline-flex h-8 items-center justify-center gap-1.5 rounded-lg border border-line bg-surface px-3 text-xs font-medium text-fg-secondary hover:bg-muted hover:text-fg cursor-pointer transition-colors">
                      <Upload size={14} />
                      <span>导入模板</span>
                      <input
                        type="file"
                        accept=".json"
                        className="hidden"
                        onChange={(e) => {
                          const f = e.target.files?.[0];
                          if (f) onImportJSON(f);
                          e.target.value = '';
                        }}
                      />
                    </label>
                    <Button
                      size="sm"
                      variant="secondary"
                      leadingIcon={<Store size={14} className="text-emerald-600" />}
                      onClick={onOpenMarketplace}
                    >
                      模板市场
                    </Button>
                  </>
                ) : (
                  <Button
                    size="sm"
                    variant="secondary"
                    leadingIcon={<Store size={14} className="text-brand" />}
                    onClick={onOpenMarketplace}
                  >
                    更多行业模板 (39)
                  </Button>
                )}
              </div>
            </div>

            {loadingTemplates && templates.length === 0 ? (
              <div className="py-24 flex items-center justify-center gap-2 text-sm text-fg-muted">
                <Loader2 size={18} className="animate-spin text-brand" />
                <span>正在加载...</span>
              </div>
            ) : visible.length === 0 ? (
              filtering ? (
                <div className="rounded-2xl border border-line bg-surface p-8">
                  <EmptyState
                    title={`没有匹配的${isMine ? '报表' : '样板'}`}
                    description="换个关键词，或切换回「全部」视图。"
                  />
                </div>
              ) : isMine ? (
                <div className="rounded-2xl border border-dashed border-line-strong bg-surface p-8">
                  <EmptyState
                    icon={<FileSpreadsheet size={24} className="text-fg-dim" />}
                    title={activeIsPersonal ? '还没有自己的报表' : '当前团队空间暂无报表'}
                    description="从空白画布开始，或复制一份官方样板 / 行业模板快速起步；也可以用 AI 助手直接生成。"
                    action={
                      <div className="flex flex-wrap items-center justify-center gap-2">
                        <Button variant="primary" size="sm" leadingIcon={<FileSpreadsheet size={14} />} onClick={() => void handleQuickCreate('grid')}>
                          新建网格报表
                        </Button>
                        <Button variant="secondary" size="sm" leadingIcon={<LayoutGrid size={14} />} onClick={() => void handleQuickCreate('form')}>
                          新建单据套打
                        </Button>
                        <Button variant="secondary" size="sm" leadingIcon={<BookCopy size={14} />} onClick={() => onNavigate('/workspace/samples')}>
                          浏览官方样板
                        </Button>
                        <Button variant="secondary" size="sm" leadingIcon={<Store size={14} />} onClick={onOpenMarketplace}>
                          行业模板市场
                        </Button>
                      </div>
                    }
                  />
                </div>
              ) : (
                <div className="rounded-2xl border border-line bg-surface p-8">
                  <EmptyState title="暂无官方样板" />
                </div>
              )
            ) : (
              <div className="grid grid-cols-1 sm:grid-cols-2 lg:grid-cols-3 xl:grid-cols-4 gap-4">
                {visible.map((item) =>
                  isMine ? (
                    <div
                      key={item.id}
                      onClick={() => onNavigate(`/editor/${item.id}`)}
                      className="group rounded-2xl bg-surface border border-line hover:border-brand hover:shadow-md transition-all cursor-pointer flex flex-col overflow-hidden"
                    >
                      <div className="h-32 bg-canvas border-b border-line px-4 py-3 flex flex-col justify-between relative overflow-hidden">
                        <div className="flex items-center justify-between gap-2 relative z-10">
                          <ModeBadge mode={item.mode} />
                          <button
                            type="button"
                            title="删除报表"
                            onClick={(e) => onDeleteTemplate(item.id, e)}
                            className="opacity-0 group-hover:opacity-100 p-1 rounded-md bg-surface/95 border border-line text-fg-muted hover:text-rose-600 hover:border-rose-300 transition-all cursor-pointer"
                          >
                            <Trash2 size={12} />
                          </button>
                        </div>
                        <TemplateThumb id={item.id} version={item.version}>
                          <Wireframe mode={item.mode} />
                        </TemplateThumb>
                      </div>
                      <div className="p-4 flex-1 flex flex-col justify-between">
                        <div>
                          <h3 className="text-[13px] font-bold text-fg group-hover:text-brand line-clamp-1 transition-colors">
                            {item.name}
                          </h3>
                          <p className="mt-1 text-xs text-fg-muted line-clamp-2 leading-relaxed">
                            {item.description || '自定义报表'}
                          </p>
                        </div>
                        <div className="mt-3.5 pt-2.5 border-t border-line flex items-center justify-between gap-2 text-[11px]">
                          <span className="text-fg-dim truncate">
                            <span className="font-mono px-1.5 py-0.5 rounded bg-muted text-fg-secondary mr-1.5">{item.paper}</span>
                            {formatUpdated(item.updatedAt)}
                          </span>
                          <span className="font-semibold text-brand inline-flex items-center gap-1 shrink-0">
                            <span>打开</span>
                            <ArrowRight size={12} className="group-hover:translate-x-0.5 transition-transform" />
                          </span>
                        </div>
                      </div>
                    </div>
                  ) : (
                    <div
                      key={item.id}
                      onClick={() => setPreviewSample(item)}
                      className="group rounded-2xl bg-surface border border-line hover:border-emerald-400 hover:shadow-md transition-all cursor-pointer flex flex-col overflow-hidden"
                    >
                      <div className="h-32 bg-canvas border-b border-line px-4 py-3 flex flex-col justify-between relative overflow-hidden">
                        <div className="flex items-center justify-between gap-2 relative z-10">
                          <ModeBadge mode={item.mode} />
                          <Badge size="sm" tone="success">
                            官方样板
                          </Badge>
                        </div>
                        <TemplateThumb id={item.id} version={item.version}>
                          <Wireframe mode={item.mode} />
                        </TemplateThumb>
                      </div>
                      <div className="p-4 flex-1 flex flex-col justify-between">
                        <div>
                          <h3 className="text-[13px] font-bold text-fg line-clamp-1">{item.name}</h3>
                          <p className="mt-1 text-xs text-fg-muted line-clamp-2 leading-relaxed">{item.description}</p>
                        </div>
                        <div className="mt-3.5 pt-2.5 border-t border-line flex items-center justify-between gap-2 text-[11px]">
                          <span className="font-mono px-1.5 py-0.5 rounded bg-muted text-fg-secondary">{item.paper}</span>
                          <span className="flex items-center gap-1.5">
                            <span className="inline-flex items-center gap-1 text-fg-muted group-hover:text-fg">
                              <Eye size={12} />
                              <span>预览</span>
                            </span>
                            <Button
                              size="sm"
                              variant="primary"
                              loading={usingId === item.id}
                              disabled={usingId !== null}
                              leadingIcon={<Copy size={11} />}
                              onClick={(e) => {
                                e.stopPropagation();
                                void handleUseSample(item.id);
                              }}
                              className="!h-7 !px-2 !text-[11px]"
                            >
                              使用此模板
                            </Button>
                          </span>
                        </div>
                      </div>
                    </div>
                  ),
                )}
              </div>
            )}
          </div>
        </main>
      </div>

      {/* Mobile BottomNavigationBar (< 600px) */}
      {isCompact && (
        <BottomNavigationBar
          activeId={isMine ? 'mine' : 'samples'}
          onChange={(id) => {
            if (id === 'mine') onNavigate('/workspace');
            else if (id === 'samples') onNavigate('/workspace/samples');
            else if (id === 'market') onOpenMarketplace();
          }}
          items={[
            { id: 'mine', label: '报表', icon: <FolderKanban size={18} /> },
            { id: 'samples', label: '样板', icon: <BookCopy size={18} />, badge: samples.length },
            { id: 'market', label: '市场', icon: <Store size={18} /> },
          ]}
        />
      )}

      {previewSample && (
        <SamplePreview
          sample={previewSample}
          using={usingId === previewSample.id}
          onUse={() => void handleUseSample(previewSample.id)}
          onClose={() => setPreviewSample(null)}
        />
      )}
    </div>
  );
};

function ModeBadge({ mode }: { mode: TemplateSummary['mode'] }) {
  return (
    <Badge
      size="sm"
      tone={mode === 'grid' ? 'brand' : 'neutral'}
      icon={mode === 'grid' ? <FileSpreadsheet size={11} /> : <LayoutGrid size={11} />}
    >
      {mode === 'grid' ? '网格报表' : '单据套打'}
    </Badge>
  );
}

function Wireframe({ mode }: { mode: TemplateSummary['mode'] }) {
  return (
    <div className="mx-auto w-4/5 h-16 rounded-t-lg bg-surface border border-b-0 border-line shadow-2xs p-2 flex flex-col gap-1.5 group-hover:translate-y-[-2px] transition-transform">
      <div className="h-2 w-1/2 mx-auto rounded-xs bg-muted" />
      {mode === 'grid' ? (
        <div className="grid grid-cols-4 gap-1 pt-0.5">
          {Array.from({ length: 4 }, (_, i) => (
            <div key={`h${i}`} className="h-2 rounded-2xs bg-brand-soft" />
          ))}
          {Array.from({ length: 4 }, (_, i) => (
            <div key={`r${i}`} className="h-1.5 rounded-2xs bg-muted" />
          ))}
        </div>
      ) : (
        <div className="flex items-center justify-between gap-2 pt-0.5 px-1">
          <div className="space-y-1 flex-1">
            <div className="h-1.5 w-full rounded-2xs bg-muted" />
            <div className="h-1.5 w-3/4 rounded-2xs bg-muted" />
          </div>
          <div className="w-6 h-6 rounded-xs border border-line bg-canvas" />
        </div>
      )}
    </div>
  );
}

function SamplePreview({
  sample,
  using,
  onUse,
  onClose,
}: {
  sample: TemplateSummary;
  using: boolean;
  onUse: () => void;
  onClose: () => void;
}) {
  const key = `${sample.id}@${sample.version}`;
  const [svg, setSvg] = useState<string | null>(() => thumbCache.get(key) ?? null);
  const [failed, setFailed] = useState(false);

  useEffect(() => {
    if (thumbCache.get(key)) return;
    let cancelled = false;
    api
      .templatePreviewSVG(sample.id, sample.version)
      .then((markup) => {
        thumbCache.set(key, markup);
        if (!cancelled) setSvg(markup);
      })
      .catch(() => !cancelled && setFailed(true));
    return () => {
      cancelled = true;
    };
  }, [sample.id, sample.version, key]);

  return (
    <Dialog
      open
      onOpenChange={(v) => { if (!v) onClose(); }}
      size="xl"
      title={sample.name}
      description={sample.description || '官方样板预览：点击「使用此模板」将复制到当前空间并进入编辑器。'}
      footer={
        <>
          <Button variant="secondary" onClick={onClose}>
            关闭
          </Button>
          <Button variant="primary" loading={using} leadingIcon={<Copy size={14} />} onClick={onUse}>
            使用此模板
          </Button>
        </>
      }
    >
      <div className="mb-3 flex items-center gap-2">
        <ModeBadge mode={sample.mode} />
        <Badge size="sm" tone="success">
          官方样板
        </Badge>
        <span className="font-mono text-[11px] text-fg-muted">{sample.paper}</span>
      </div>
      <div className="max-h-[60vh] overflow-auto rounded-xl border border-line bg-canvas p-4">
        {svg ? (
          <div
            className="mx-auto max-w-3xl bg-white border border-line shadow-2xs [&_svg]:block [&_svg]:w-full [&_svg]:h-auto"
            dangerouslySetInnerHTML={{ __html: svg }}
          />
        ) : (
          <div className="py-20 flex items-center justify-center gap-2 text-sm text-fg-muted">
            {failed ? (
              <span>预览加载失败</span>
            ) : (
              <>
                <Loader2 size={16} className="animate-spin text-brand" />
                <span>正在生成预览...</span>
              </>
            )}
          </div>
        )}
      </div>
    </Dialog>
  );
}

const thumbCache = new Map<string, string>();

function TemplateThumb({ id, version, children }: { id: string; version: number; children: React.ReactNode }) {
  const key = `${id}@${version}`;
  const [svg, setSvg] = useState<string | null>(() => thumbCache.get(key) ?? null);
  const ref = useRef<HTMLDivElement>(null);

  useEffect(() => {
    const cached = thumbCache.get(key);
    if (cached) {
      setSvg(cached);
      return;
    }
    const el = ref.current;
    if (!el) return;
    let cancelled = false;
    const io = new IntersectionObserver(
      (entries) => {
        if (!entries.some((e) => e.isIntersecting)) return;
        io.disconnect();
        api
          .templatePreviewSVG(id, version)
          .then((markup) => {
            thumbCache.set(key, markup);
            if (!cancelled) setSvg(markup);
          })
          .catch(() => {});
      },
      { rootMargin: '200px' },
    );
    io.observe(el);
    return () => {
      cancelled = true;
      io.disconnect();
    };
  }, [id, version, key]);

  return (
    <div ref={ref}>
      {svg ? (
        <div
          className="mx-auto w-4/5 h-[76px] rounded-t-lg bg-white border border-b-0 border-line shadow-2xs overflow-hidden group-hover:translate-y-[-2px] transition-transform pointer-events-none [&_svg]:block [&_svg]:w-full [&_svg]:h-auto"
          dangerouslySetInnerHTML={{ __html: svg }}
        />
      ) : (
        children
      )}
    </div>
  );
}
