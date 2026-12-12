import React from 'react';
import { KeyRound } from 'lucide-react';
import { Select } from '@tokeny/ui';
import type { AIModelOption } from '../../api';

export interface CopilotModelSelectProps {
  managed: boolean;
  models: AIModelOption[];
  model: string;
  onModelChange: (id: string) => void;
  /** BYOK: the configured model, or empty when no key is set. */
  byokModel: string;
  onOpenSettings: () => void;
}

/** Model selector shown in the composer's action row, powered by @tokeny/ui Select (Portal). */
export const CopilotModelSelect: React.FC<CopilotModelSelectProps> = ({
  managed,
  models,
  model,
  onModelChange,
  byokModel,
  onOpenSettings,
}) => {
  if (!managed) {
    return (
      <button
        type="button"
        onClick={onOpenSettings}
        className={`inline-flex h-7 max-w-[200px] items-center gap-1.5 rounded-full border px-2.5 text-[11px] font-medium transition-colors cursor-pointer ${
          byokModel
            ? 'border-line bg-surface text-fg-secondary hover:border-line-strong hover:text-fg'
            : 'border-amber-300/70 bg-amber-50 text-amber-800 dark:border-amber-500/40 dark:bg-amber-500/15 dark:text-amber-300 hover:opacity-90'
        }`}
        title="配置模型 API Key"
      >
        <KeyRound size={11} className="shrink-0" />
        <span className="truncate">{byokModel || '未接入模型 · 点击配置'}</span>
      </button>
    );
  }

  if (models.length === 0) {
    return (
      <span className="inline-flex h-7 items-center rounded-full border border-line bg-muted px-2.5 text-[11px] font-medium text-fg-secondary">
        {model || 'Tokeny AI'}
      </span>
    );
  }

  return (
    <div className="w-[180px] min-w-0">
      <Select
        size="sm"
        searchable
        value={model}
        onValueChange={(v) => { if (v) onModelChange(v); }}
        options={models.map((m) => ({
          value: m.id,
          label: m.id,
          description: m.owned_by || undefined,
        }))}
        placeholder="选择模型"
      />
    </div>
  );
};
