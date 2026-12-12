import React, { useState } from 'react';
import { KeyRound, X } from 'lucide-react';
import { Button, IconButton, Input } from '@tokeny/ui';
import { BYOK_PRESETS, type ByokConfig } from '../../lib/copilotPrefs';

export interface CopilotSettingsProps {
  initial: ByokConfig;
  /** A prompt waiting for a key; it is sent once the settings are saved. */
  pendingPrompt?: string;
  onSave: (cfg: ByokConfig) => void;
  onClose?: () => void;
}

/** Own model key (OpenAI-compatible endpoint) for installs without managed Tokeny AI. */
export const CopilotSettings: React.FC<CopilotSettingsProps> = ({ initial, pendingPrompt, onSave, onClose }) => {
  const [cfg, setCfg] = useState<ByokConfig>(initial);
  const complete = Boolean(cfg.baseUrl.trim() && cfg.model.trim() && cfg.apiKey.trim());

  return (
    <div className="space-y-3 rounded-2xl border border-line bg-canvas p-3">
      <div className="flex items-start justify-between gap-2">
        <div className="space-y-0.5">
          <div className="flex items-center gap-1.5 text-[12px] font-semibold text-fg">
            <KeyRound size={13} className="text-brand" />
            <span>连接你的大模型接口</span>
          </div>
          <p className="text-[11px] leading-relaxed text-fg-muted">
            {pendingPrompt
              ? '保存后会自动发送刚才的问题，并开始设计报表。'
              : '支持 Tokeny 云端网关、DeepSeek、通义千问、OpenAI 及兼容接口。'}
          </p>
        </div>
        {onClose && (
          <IconButton size="sm" variant="ghost" label="关闭配置" onClick={onClose}>
            <X size={14} />
          </IconButton>
        )}
      </div>

      <div className="flex flex-wrap gap-1.5">
        {BYOK_PRESETS.map((p) => {
          const active = cfg.baseUrl === p.baseUrl && cfg.model === p.model;
          return (
            <button
              key={p.label}
              type="button"
              onClick={() => setCfg((c) => ({ ...c, baseUrl: p.baseUrl, model: p.model }))}
              className={`rounded-full border px-2.5 py-0.5 text-[11px] font-medium transition-colors cursor-pointer ${
                active
                  ? 'border-brand bg-brand text-white'
                  : 'border-line bg-surface text-fg-secondary hover:border-line-strong hover:text-fg'
              }`}
            >
              {p.label}
            </button>
          );
        })}
      </div>

      <Input
        size="sm"
        label="接口地址"
        value={cfg.baseUrl}
        onChange={(e) => setCfg((c) => ({ ...c, baseUrl: e.target.value }))}
        placeholder="https://api.tokeny-ai.com/v1"
        spellCheck={false}
      />

      <Input
        size="sm"
        label="模型名称"
        value={cfg.model}
        onChange={(e) => setCfg((c) => ({ ...c, model: e.target.value }))}
        placeholder="deepseek-chat"
        spellCheck={false}
      />

      <Input
        size="sm"
        type="password"
        label="API Key"
        value={cfg.apiKey}
        onChange={(e) => setCfg((c) => ({ ...c, apiKey: e.target.value }))}
        placeholder="sk-..."
        autoComplete="off"
      />

      <p className="text-[10.5px] text-fg-muted">密钥只保存在本浏览器，随每次请求发送给 InkGrid 服务端转发。</p>

      <Button
        variant="primary"
        size="sm"
        disabled={!complete}
        onClick={() => onSave({ baseUrl: cfg.baseUrl.trim(), model: cfg.model.trim(), apiKey: cfg.apiKey.trim() })}
        className="w-full"
      >
        {pendingPrompt ? '保存并发送' : '保存模型配置'}
      </Button>
    </div>
  );
};
