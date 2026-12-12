/** Copilot preferences kept in localStorage: panel layout, model choice and own model key (BYOK). */

export type CopilotMode = 'closed' | 'docked' | 'floating';

export const DEFAULT_DOCK_WIDTH = 380;
export const MIN_DOCK_WIDTH = 320;
export const MAX_DOCK_WIDTH = 720;

const LAYOUT_KEY = 'ig_copilot_layout';
// Keys shared with the previous assistant, so saved settings carry over.
const BYOK_BASE_KEY = 'ig_ai_base';
const BYOK_MODEL_KEY = 'ig_ai_model';
const BYOK_KEY_KEY = 'ig_ai_key';
const MANAGED_MODEL_KEY = 'ig_managed_ai_model';

export function clampDockWidth(width: number): number {
  return Math.round(Math.min(MAX_DOCK_WIDTH, Math.max(MIN_DOCK_WIDTH, width)));
}

export interface CopilotLayout {
  mode: CopilotMode;
  /** Mode the panel reopens in. */
  openMode: Exclude<CopilotMode, 'closed'>;
  width: number;
}

export function loadLayout(): CopilotLayout {
  try {
    const raw = JSON.parse(localStorage.getItem(LAYOUT_KEY) || '{}') as Partial<CopilotLayout>;
    const openMode = raw.openMode === 'floating' ? 'floating' : 'docked';
    const mode = raw.mode === 'docked' || raw.mode === 'floating' ? raw.mode : 'closed';
    return { mode, openMode, width: clampDockWidth(typeof raw.width === 'number' ? raw.width : DEFAULT_DOCK_WIDTH) };
  } catch {
    return { mode: 'closed', openMode: 'docked', width: DEFAULT_DOCK_WIDTH };
  }
}

export function saveLayout(layout: CopilotLayout): void {
  try {
    localStorage.setItem(LAYOUT_KEY, JSON.stringify(layout));
  } catch {
    // Storage unavailable: the layout just is not remembered.
  }
}

export interface ByokConfig {
  baseUrl: string;
  apiKey: string;
  model: string;
}

export const BYOK_PRESETS: ReadonlyArray<{ label: string; baseUrl: string; model: string }> = [
  { label: 'DeepSeek', baseUrl: 'https://api.deepseek.com/v1', model: 'deepseek-chat' },
  { label: '通义千问', baseUrl: 'https://dashscope.aliyuncs.com/compatible-mode/v1', model: 'qwen-vl-max' },
  { label: 'OpenAI', baseUrl: 'https://api.openai.com/v1', model: 'gpt-4o' },
  { label: '本地 Ollama', baseUrl: 'http://127.0.0.1:11434/v1', model: 'qwen2.5vl:7b' },
];

export function loadByok(): ByokConfig {
  try {
    return {
      baseUrl: localStorage.getItem(BYOK_BASE_KEY) || BYOK_PRESETS[0].baseUrl,
      model: localStorage.getItem(BYOK_MODEL_KEY) || BYOK_PRESETS[0].model,
      apiKey: localStorage.getItem(BYOK_KEY_KEY) || '',
    };
  } catch {
    return { baseUrl: BYOK_PRESETS[0].baseUrl, model: BYOK_PRESETS[0].model, apiKey: '' };
  }
}

export function saveByok(cfg: ByokConfig): void {
  try {
    localStorage.setItem(BYOK_BASE_KEY, cfg.baseUrl.trim());
    localStorage.setItem(BYOK_MODEL_KEY, cfg.model.trim());
    localStorage.setItem(BYOK_KEY_KEY, cfg.apiKey.trim());
  } catch {
    // Storage unavailable.
  }
}

export function loadManagedModel(): string {
  try {
    return localStorage.getItem(MANAGED_MODEL_KEY) || '';
  } catch {
    return '';
  }
}

export function saveManagedModel(model: string): void {
  try {
    localStorage.setItem(MANAGED_MODEL_KEY, model);
  } catch {
    // Storage unavailable.
  }
}
