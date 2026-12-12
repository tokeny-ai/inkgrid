var o = Object.defineProperty;
var c = (n, r, e) => r in n ? o(n, r, { enumerable: !0, configurable: !0, writable: !0, value: e }) : n[r] = e;
var a = (n, r, e) => c(n, typeof r != "symbol" ? r + "" : r, e);
class h extends HTMLElement {
  constructor() {
    super();
    a(this, "shadow");
    a(this, "datasets");
    a(this, "params");
    a(this, "printOffset", { x: 0, y: 0 });
    // connectedCallback, attribute changes and setData() each start a render; only the latest may paint.
    a(this, "renderSeq", 0);
    this.shadow = this.attachShadow({ mode: "open" });
  }
  static get observedAttributes() {
    return ["server", "template-id", "token", "api-key"];
  }
  connectedCallback() {
    this.renderShell(), this.refresh();
  }
  attributeChangedCallback() {
    this.isConnected && this.refresh();
  }
  setData(e, t) {
    this.datasets = e, this.params = t, this.refresh();
  }
  setPrintOffset(e, t) {
    this.printOffset = { x: e, y: t }, this.refresh();
  }
  get server() {
    return (this.getAttribute("server") || "").replace(/\/$/, "");
  }
  get templateId() {
    return this.getAttribute("template-id") || "";
  }
  authHeaders() {
    const e = { "Content-Type": "application/json" }, t = this.getAttribute("api-key"), s = this.getAttribute("token");
    return t && (e["X-API-Key"] = t), s && (e["X-InkGrid-Token"] = s), e;
  }
  renderShell() {
    var e, t, s;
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
    `, (e = this.shadow.getElementById("btn-pdf")) == null || e.addEventListener("click", () => this.download("pdf")), (t = this.shadow.getElementById("btn-xlsx")) == null || t.addEventListener("click", () => this.download("xlsx")), (s = this.shadow.getElementById("btn-png")) == null || s.addEventListener("click", () => this.download("png"));
  }
  renderBody(e) {
    return JSON.stringify({
      format: e,
      page: e === "svg" ? 1 : void 0,
      datasets: this.datasets,
      params: this.params,
      printOffset: this.printOffset
    });
  }
  renderUrl() {
    return `${this.server}/api/v1/templates/${encodeURIComponent(this.templateId)}/render`;
  }
  async refresh() {
    const e = this.shadow.getElementById("stage");
    if (!e || !this.templateId) return;
    const t = ++this.renderSeq;
    try {
      const s = await fetch(this.renderUrl(), { method: "POST", headers: this.authHeaders(), body: this.renderBody("svg") });
      if (!s.ok) throw new Error(await d(s, "渲染失败"));
      const i = await s.text();
      if (t !== this.renderSeq) return;
      e.innerHTML = `<div class="paper">${i}</div>`, this.dispatchEvent(new CustomEvent("rendered"));
    } catch (s) {
      if (t !== this.renderSeq) return;
      const i = document.createElement("div");
      i.className = "err", i.textContent = s.message, e.replaceChildren(i), this.dispatchEvent(new CustomEvent("error", { detail: { message: s.message } }));
    }
  }
  async download(e) {
    try {
      const t = await fetch(this.renderUrl(), { method: "POST", headers: this.authHeaders(), body: this.renderBody(e) });
      if (!t.ok) throw new Error(await d(t, `${e.toUpperCase()} 导出失败`));
      const s = URL.createObjectURL(await t.blob()), i = document.createElement("a");
      i.href = s, i.download = `${this.templateId}.${e}`, i.click(), setTimeout(() => URL.revokeObjectURL(s), 1e4), this.dispatchEvent(new CustomEvent("exported", { detail: { format: e } }));
    } catch (t) {
      this.dispatchEvent(new CustomEvent("error", { detail: { format: e, message: t.message } }));
    }
  }
}
async function d(n, r) {
  var t;
  const e = await n.json().catch(() => null);
  return ((t = e == null ? void 0 : e.error) == null ? void 0 : t.message) || `${r} (${n.status})`;
}
typeof customElements < "u" && !customElements.get("inkgrid-viewer") && customElements.define("inkgrid-viewer", h);
export {
  h as InkGridViewerElement
};
