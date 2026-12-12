/**
 * InkGrid Zero-Framework Embed SDK (<inkgrid-viewer>)
 * Embed Chinese reports & precision pre-printed forms into Vue, React, Angular, or plain HTML.
 */
class InkGridViewerElement extends HTMLElement {
  private shadow: ShadowRoot;
  private datasets: Record<string, unknown> | undefined;
  private params: Record<string, unknown> | undefined;
  private printOffset = { x: 0, y: 0 };
  // connectedCallback, attribute changes and setData() each start a render; only the latest may paint.
  private renderSeq = 0;

  static get observedAttributes() {
    return ['server', 'template-id', 'token', 'api-key'];
  }

  constructor() {
    super();
    this.shadow = this.attachShadow({ mode: 'open' });
  }

  connectedCallback() {
    this.renderShell();
    this.refresh();
  }

  attributeChangedCallback() {
    if (this.isConnected) this.refresh();
  }

  public setData(datasets: Record<string, unknown>, params?: Record<string, unknown>) {
    this.datasets = datasets;
    this.params = params;
    this.refresh();
  }

  public setPrintOffset(x: number, y: number) {
    this.printOffset = { x, y };
    this.refresh();
  }

  private get server(): string {
    return (this.getAttribute('server') || '').replace(/\/$/, '');
  }

  private get templateId(): string {
    return this.getAttribute('template-id') || '';
  }

  private authHeaders(): Record<string, string> {
    const out: Record<string, string> = { 'Content-Type': 'application/json' };
    const apiKey = this.getAttribute('api-key');
    const token = this.getAttribute('token');
    if (apiKey) out['X-API-Key'] = apiKey;
    if (token) out['X-InkGrid-Token'] = token;
    return out;
  }

  private renderShell() {
    this.shadow.innerHTML = `
      <style>
        :host { display: block; font-family: system-ui, -apple-system, sans-serif; border: 1px solid #e2e8f0; border-radius: 12px; overflow: hidden; background: #f8fafc; }
        .bar { display: flex; align-items: center; justify-content: space-between; padding: 8px 12px; background: #fff; border-bottom: 1px solid #e2e8f0; font-size: 13px; }
        .title { font-weight: 600; color: #0f172a; }
        .actions { display: flex; gap: 6px; }
        button { cursor: pointer; border: 1px solid #cbd5e1; background: #fff; color: #1e293b; border-radius: 8px; padding: 4px 10px; font-size: 12px; font-weight: 500; }
        button.primary { background: #4f46e5; border-color: #4f46e5; color: #fff; }
        button:hover { opacity: 0.9; }
        .stage { padding: 16px; overflow: auto; display: flex; justify-content: center; min-height: 420px; max-height: calc(100% - 44px); }
        .paper { background: #fff; box-shadow: 0 4px 20px rgba(15,23,42,0.1); }
        .err { color: #dc2626; padding: 24px; font-size: 13px; }
      </style>
      <div class="bar">
        <span class="title">墨格 InkGrid 预览</span>
        <div class="actions">
          <button id="btn-png">导出图片</button>
          <button id="btn-xlsx">导出 Excel</button>
          <button id="btn-pdf" class="primary">导出 / 打印 PDF</button>
        </div>
      </div>
      <div class="stage" id="stage">正在生成预览...</div>
    `;

    this.shadow.getElementById('btn-pdf')?.addEventListener('click', () => this.download('pdf'));
    this.shadow.getElementById('btn-xlsx')?.addEventListener('click', () => this.download('xlsx'));
    this.shadow.getElementById('btn-png')?.addEventListener('click', () => this.download('png'));
  }

  private renderBody(format: 'svg' | 'pdf' | 'xlsx' | 'png') {
    return JSON.stringify({
      format,
      page: format === 'svg' ? 1 : undefined,
      datasets: this.datasets,
      params: this.params,
      printOffset: this.printOffset,
    });
  }

  private renderUrl(): string {
    return `${this.server}/api/v1/templates/${encodeURIComponent(this.templateId)}/render`;
  }

  public async refresh() {
    const stage = this.shadow.getElementById('stage');
    if (!stage || !this.templateId) return;
    const seq = ++this.renderSeq;
    try {
      const resp = await fetch(this.renderUrl(), { method: 'POST', headers: this.authHeaders(), body: this.renderBody('svg') });
      if (!resp.ok) throw new Error(await errorMessage(resp, '渲染失败'));
      const svg = await resp.text();
      if (seq !== this.renderSeq) return;
      stage.innerHTML = `<div class="paper">${svg}</div>`;
      this.dispatchEvent(new CustomEvent('rendered'));
    } catch (e) {
      if (seq !== this.renderSeq) return;
      const div = document.createElement('div');
      div.className = 'err';
      div.textContent = (e as Error).message; // server text, never parsed as HTML
      stage.replaceChildren(div);
      this.dispatchEvent(new CustomEvent('error', { detail: { message: (e as Error).message } }));
    }
  }

  private async download(format: 'pdf' | 'xlsx' | 'png') {
    try {
      const resp = await fetch(this.renderUrl(), { method: 'POST', headers: this.authHeaders(), body: this.renderBody(format) });
      if (!resp.ok) throw new Error(await errorMessage(resp, `${format.toUpperCase()} 导出失败`));
      const url = URL.createObjectURL(await resp.blob());
      const a = document.createElement('a');
      a.href = url;
      a.download = `${this.templateId}.${format}`;
      a.click();
      setTimeout(() => URL.revokeObjectURL(url), 10000);
      this.dispatchEvent(new CustomEvent('exported', { detail: { format } }));
    } catch (e) {
      // A failed export used to do nothing at all; tell the host page.
      this.dispatchEvent(new CustomEvent('error', { detail: { format, message: (e as Error).message } }));
    }
  }
}

/** The server's `{error: {message}}` text, or a fallback with the HTTP status. */
async function errorMessage(resp: Response, fallback: string): Promise<string> {
  const data = await resp.json().catch(() => null);
  return data?.error?.message || `${fallback} (${resp.status})`;
}

if (typeof customElements !== 'undefined' && !customElements.get('inkgrid-viewer')) {
  customElements.define('inkgrid-viewer', InkGridViewerElement);
}

export { InkGridViewerElement };
