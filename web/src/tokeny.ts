export const DEFAULT_RECHARGE_URL = 'https://tokeny-ai.com/membership';

export interface TokenyAppEntry {
  id: 'lumagrid' | 'inkgrid' | 'phasegrid' | 'diagramforge';
  name: string;
  shortName: string;
  href: string;
  description: string;
}

export const TOKENY_APPS: readonly TokenyAppEntry[] = [
  {
    id: 'lumagrid',
    name: '光格 LumaGrid',
    shortName: '光格',
    href: 'https://lumagrid.tokeny-ai.com',
    description: 'AI 在线影像与无损修图',
  },
  {
    id: 'inkgrid',
    name: '墨格 InkGrid',
    shortName: '墨格',
    href: 'https://inkgrid.tokeny-ai.com',
    description: '复杂报表与精准套打引擎',
  },
  {
    id: 'phasegrid',
    name: '序格 PhaseGrid',
    shortName: '序格',
    href: 'https://phasegrid.tokeny-ai.com',
    description: '智能项目排期与多维协同',
  },
  {
    id: 'diagramforge',
    name: '绘界 DiagramForge',
    shortName: '绘界',
    href: 'https://diagram.tokeny-ai.com',
    description: 'AI 架构设计与协作白板',
  },
] as const;

/** Ledger points per displayed credit when the gateway does not say (1 CNY = 10,000 points = 100 credits). */
export const DEFAULT_POINTS_PER_CREDIT = 100;

/** Formats a Tokeny ledger point balance as the credits members see on tokeny-ai.com. */
export function formatCredits(points?: number | null, pointsPerCredit?: number): string {
  if (typeof points !== 'number' || !Number.isFinite(points)) return '--';
  const per =
    typeof pointsPerCredit === 'number' && Number.isFinite(pointsPerCredit) && pointsPerCredit > 0
      ? pointsPerCredit
      : DEFAULT_POINTS_PER_CREDIT;
  return (Math.round((points / per) * 100) / 100).toLocaleString('en-US', { maximumFractionDigits: 2 });
}

/** Community Edition uses local workspace authentication. */
export function ssoLoginUrl(next: string = '/workspace'): string {
  void next;
  return '/workspace';
}

export function isInsufficientCreditsError(text?: string, code?: string, status?: number): boolean {
  if (status === 402) return true;
  if (code === 'INSUFFICIENT_CREDITS' || code === 'INSUFFICIENT_BALANCE') return true;
  if (!text) return false;
  return /INSUFFICIENT_CREDITS|INSUFFICIENT_BALANCE|积分不足|余额不足|\b402\b/i.test(text);
}

/**
 * Masks synthetic SSO placeholder addresses (e.g. *@sso.tokeny.local / *@sso.tokeny-ai.local)
 * so raw internal identity placeholders are never shown to end users.
 */
export function formatDisplayEmail(email?: string | null): string {
  const trimmed = (email || '').trim();
  if (
    !trimmed ||
    trimmed.toLowerCase().endsWith('@sso.tokeny.local') ||
    trimmed.toLowerCase().endsWith('@sso.tokeny-ai.local') ||
    /@sso\.[^@]+\.local$/i.test(trimmed)
  ) {
    return 'Tokeny 统一账号';
  }
  return trimmed;
}
