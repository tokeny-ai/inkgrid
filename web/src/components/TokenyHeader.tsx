import React from 'react';
import {
  AppSwitcher,
  ConnectTokenyButton,
  CreditsPill,
  TokenyLogoMark as UiTokenyLogoMark,
  TokenyUserMenu as UiTokenyUserMenu,
  type TokenyAppItem,
} from '@tokeny/ui';
import type { AuthUser } from '../api';
import {
  DEFAULT_RECHARGE_URL,
  TOKENY_APPS,
  formatCredits,
  formatDisplayEmail,
  ssoLoginUrl,
} from '../tokeny';

export const TokenyLogoMark: React.FC<{ size?: number; className?: string }> = ({
  size = 28,
  className = '',
}) => <UiTokenyLogoMark size={size} className={className} />;

const SWITCHER_APPS: TokenyAppItem[] = TOKENY_APPS.map((a) => ({
  id: a.id,
  name: a.name,
  href: a.href,
  description: a.description,
}));

export const TokenyAppSwitcher: React.FC<{
  currentAppId?: string;
  rechargeUrl?: string;
}> = ({ currentAppId = 'inkgrid' }) => (
  <AppSwitcher current={currentAppId} apps={SWITCHER_APPS} />
);

export interface TokenyCreditsPillProps {
  points?: number | null;
  pointsPerCredit?: number;
  loading?: boolean;
  refreshing?: boolean;
  rechargeUrl?: string;
  ssoEnabled?: boolean;
  onRefresh?: () => void;
}

export const TokenyCreditsPill: React.FC<TokenyCreditsPillProps> = ({
  points,
  pointsPerCredit,
  loading = false,
  refreshing = false,
  rechargeUrl,
  ssoEnabled = false,
  onRefresh,
}) => {
  void loading;
  void refreshing;
  void formatCredits;
  return (
    <span className="inline-flex items-center gap-2">
      {ssoEnabled && <ConnectTokenyButton appId="inkgrid" className="hidden lg:inline-flex" />}
      <CreditsPill
        points={points}
        pointsPerCredit={pointsPerCredit}
        href={rechargeUrl || DEFAULT_RECHARGE_URL}
        onClick={onRefresh}
      />
    </span>
  );
};

export interface TokenyUserMenuProps {
  user: AuthUser | null;
  ssoEnabled?: boolean;
  rechargeUrl?: string;
  onLogout?: () => void;
  onOpenConsole?: () => void;
}

export const TokenyUserMenu: React.FC<TokenyUserMenuProps> = ({
  user,
  ssoEnabled = false,
  rechargeUrl,
  onLogout,
  onOpenConsole,
}) => {
  const mappedUser = user
    ? {
        displayName: user.displayName || 'Tokeny 用户',
        email: formatDisplayEmail(user.email),
      }
    : null;
  return (
    <UiTokenyUserMenu
      user={mappedUser}
      loginHref={ssoEnabled ? ssoLoginUrl() : undefined}
      membershipUrl={ssoEnabled ? rechargeUrl || DEFAULT_RECHARGE_URL : undefined}
      onOpenAdmin={onOpenConsole}
      onLogout={onLogout}
    />
  );
};

export const TokenyLandingFooter: React.FC<{
  onNavigate: (path: string) => void;
  rechargeUrl?: string;
}> = ({ onNavigate, rechargeUrl }) => {
  const membershipHref = rechargeUrl || DEFAULT_RECHARGE_URL;
  return (
    <footer className="tk-lp-footer">
      <div className="tk-lp-footer-grid">
        <div className="tk-lp-footer-col">
          <div className="flex items-center gap-2.5 mb-3">
            <TokenyLogoMark size={28} />
            <span className="text-[15px] font-bold text-white tracking-tight">Tokeny · 墨格 InkGrid</span>
          </div>
          <p className="text-[13px] leading-relaxed text-slate-400 m-0 max-w-xs">
            面向中国式复杂报表、单据套打与批量打印的企业级纯 Go 报表引擎。
          </p>
        </div>
        <div className="tk-lp-footer-col">
          <h4>产品导航</h4>
          <ul>
            <li><button type="button" onClick={() => onNavigate('/workspace')}>进入工作台</button></li>
            <li><button type="button" onClick={() => onNavigate('/editor')}>在线操作台</button></li>
            <li><a href="#features">核心能力</a></li>
            <li><a href="#templates">行业模板</a></li>
          </ul>
        </div>
        <div className="tk-lp-footer-col">
          <h4>Tokeny 生态服务</h4>
          <ul>
            {TOKENY_APPS.map((app) => (
              <li key={app.id}>
                <a href={app.href} target="_blank" rel="noopener noreferrer">{app.name}</a>
              </li>
            ))}
          </ul>
        </div>
        <div className="tk-lp-footer-col">
          <h4>账号与服务</h4>
          <ul>
            <li><a href={membershipHref} target="_blank" rel="noopener noreferrer">会员与积分充值</a></li>
            <li><a href="https://tokeny-ai.com" target="_blank" rel="noopener noreferrer">Tokeny 官网</a></li>
          </ul>
        </div>
      </div>
    </footer>
  );
};
