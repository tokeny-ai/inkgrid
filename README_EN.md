# InkGrid (墨格)

<p align="center">
  <a href="README.md">简体中文</a> | <strong>English</strong>
</p>

<p align="center">
  <strong>Single-Binary Pure-Go Complex Enterprise Reporting, Millimeter-Precision Form Printing & AI Agent Engine</strong><br/>
  <em>Zero Headless Chrome · Pure-Go Vector PDF & Native Excel · 39+ Industry Templates · Zero-Watermark Silent Printing</em>
</p>

<p align="center">
  <a href="https://github.com/tokeny-ai/inkgrid/stargazers"><img alt="GitHub Stars" src="https://img.shields.io/github/stars/tokeny-ai/inkgrid?style=flat&logo=github&color=4f46e5" /></a>
  <a href="https://github.com/tokeny-ai/inkgrid/stargazers"><img alt="Gitee Stars" src="https://github.com/tokeny-ai/inkgrid/badge/star.svg?theme=dark" /></a>
  <img alt="License" src="https://img.shields.io/badge/License-Apache--2.0%20(No--SaaS)-blue.svg" />
  <img alt="Go" src="https://img.shields.io/badge/Go-1.26+-00ADD8.svg" />
  <img alt="React" src="https://img.shields.io/badge/React-19%20+%20Tailwind%20v4-61DAFB.svg" />
  <img alt="Zero Chrome" src="https://img.shields.io/badge/PDF%20Engine-Pure%20Go%20(Zero%20Chrome)-10B981.svg" />
  <img alt="Templates" src="https://img.shields.io/badge/Templates-39%2B%20Industry%20Ready-F59E0B.svg" />
</p>

<p align="center">
  <a href="https://inkgrid.tokeny-ai.com/">🌐 Website (GitHub Pages)</a> ·
  <a href="https://inkgrid.tokeny-ai.com/">🇨🇳 Mirror (Gitee Pages)</a> ·
  <a href="#screenshots">🖼️ Screenshots</a> ·
  <a href="#30-second-quickstart">🚀 30s Quickstart</a> ·
  <a href="#architecture-docs">📚 Architecture Docs</a> ·
  <a href="./LICENSE">⚖️ License (No-SaaS)</a>
</p>

---

## Screenshots

> All screenshots are captured directly from a live local `InkGrid v0.1.0` instance (`1440×900` HD). You can also interactively browse them on the [Product Landing Page](https://inkgrid.tokeny-ai.com/).

### 1. Complex Crosstab & Parent-Child Cell Report Live Vector Preview (Diagonal Headers + Conditional Highlighting)
![Complex Crosstab Report Live Vector Preview](docs/images/01-studio-preview.png)

### 2. Millimeter-Precision Form & Waybill Designer (Component Tree + Click-Through Frames + Context Menu)
![Millimeter-Precision Form Designer](docs/images/02-form-designer.png)

### 3. 39+ Industry Template Marketplace & Multi-Step Tool-Calling AI Report Agent
| 39+ Industry Templates (10 Verticals · Live Vector Thumbnails) | AI Report Agent (SQL Inspect + Build + PDF Sandbox Verify) |
| :---: | :---: |
| ![39+ Industry Templates](docs/images/03-marketplace.png) | ![AI Report Agent](docs/images/04-ai-agent.png) |

### 4. Excel / CSV 1-Click Batch PDF Printing & Multi-Tenant Developer Console
| Excel 1-Click Batch PDF (3-Page Waybills in 29ms) | Multi-Tenant Workspaces, API Keys & Render Audit |
| :---: | :---: |
| ![Excel Batch Printing](docs/images/05-excel-batch.png) | ![Multi-Tenant Console](docs/images/06-saas-console.png) |

---

## Why InkGrid?

Enterprise systems (**ERP / WMS / MES / CRM / HIS / OA**) consistently struggle with three reporting & printing pain points:
1. **Expensive Commercial Suites**: Traditional commercial reporting clusters cost tens of thousands of dollars, and browser silent printing plugins (e.g., Lodop) require extra per-seat registration keys to remove watermarks.
2. **Heavy or Stale Open-Source Stacks**: Legacy Java reporting tools are tightly coupled to Spring/JVM or GPL-3.0; Headless Chrome solutions (`jsreport`, Puppeteer) consume 400MB+ RAM and struggle with millimeter-accurate physical form alignment.
3. **Preview ≠ Print**: Reports look fine in the browser, but exported PDFs break CJK font rendering, wrap inconsistently, or misalign on pre-printed multi-part carbon forms and thermal label printers.

**InkGrid solves Complex Reporting + Millimeter-Precision Form Printing + Batch Excel PDF Generation + Zero-Watermark Local Silent Printing + AI Report Authoring in one pure-Go binary (~22 MB, zero Headless Chrome):**

| Dimension | Commercial Suites | Legacy Java OSS | Headless Chrome Stack | **InkGrid** |
| :--- | :--- | :--- | :--- | :--- |
| **License** | Proprietary (Expensive) | GPL-3.0 / Stale | LGPL / Commercial | **Apache-2.0 (No-SaaS Additional Conditions)** |
| **Footprint** | Heavy JVM | Tight Java/Spring coupling | Node + 400MB Chrome | **Pure-Go Single Binary (~22MB, Zero Chrome)** |
| **Parent-Child & Crosstabs** | Strong | Medium | None | **Full DAG Parent-Child Cells + Visual Arrows + Crosstabs** |
| **Asian / Enterprise Formats** | Full | Partial | None | **Diagonal Headers / Fixed-Row Padding / `RMB()` / Page Subtotals / Official Red Stamps** |
| **Millimeter Form Printing** | Yes | Weak | Very Poor | **mm Ruler + Click-Through Frames + Component Tree + 0.1mm Offset Calibration** |
| **Silent Local Printing** | Paid Plugin | Weak | None | **Open-Source Cross-Platform `inkgrid-agent` (Zero Watermark)** |
| **AI Report Agent** | Paid Add-On | Basic | None | **General Agent: Built-In Skills + Template/Data Tools + Scripts (Tokeny Managed Model or BYOK)** |

---

## Key Features

- **Dual-Engine Unified Visual Studio**:
  - **Grid Report Mode**: DAG parent-child dynamic expansion, crosstab aggregation, diagonal split headers, fixed-row blank padding, per-page subtotals (`PAGE_SUM`), pure-Go vector bar/line charts, cell outline tree, Excel-style `fx` formula bar, drag-merge, and full right-click context menu.
  - **Millimeter Form Mode**: 0.1mm physical coordinate precision, hollow frame click-through selection, searchable component tree (lock/hide/z-order), double-click inline editing, coordinate-aware canvas insertion, scanned background image alignment guide, vector barcodes (Code128), QR codes, and pure-Go transparent vector official stamps.
  - **Global `Ctrl+Z` / `Ctrl+Shift+Z` / `Ctrl+S`** with drag-history coalescing.
- **39+ Industry Templates (10 Verticals)**:
  - Finance & Invoices, Inventory/ERP, Logistics Waybills & Labels, Manufacturing MES, BI Analytics, HR & Admin, Healthcare HIS, Retail POS Receipts, Official Documents & Red Stamps, and Education — all with live vector thumbnails, 1-click PDF preview, and 1-click clone.
- **Excel / CSV 1-Click Batch Printing Engine**:
  - Export UTF-8 BOM sample CSV; upload `.xlsx` or `.csv` with automatic column mapping to generate merged multi-page vector PDFs sharing a single CJK font subset (**29 ms** for 3 waybill pages).
- **Multi-Step Tool-Calling AI Report Agent**:
  - The model plans its own steps, loads built-in skills on demand (grid reports, cross tabs, Chinese report features, form printing, image-to-template, datasource SQL, formulas, template review, marketplace) and works through tools: template read/write/structured edits, real-render self-checks, page previews (vision models), read-only SQL, formula evaluation and the template marketplace; every change shows up live in the designer. A model is required: sign in with Tokeny for the managed model, or configure any OpenAI-compatible endpoint (DeepSeek / Qwen / OpenAI / Ollama).
- **Multi-Tenant Console & Developer API**:
  - Isolated workspaces, `ig_live_xxx` API key management, per-minute RPM rate limiting, monthly metering & render audit logs, plus `--saas` datasource sandbox mode.

---

## Verified Benchmarks (Zero Headless Chrome)

- **Parent-Child Cell Expansion (POC-1)**: 10,000 detail rows (50,000 cells + `ROW_NUM` + `C2*D2` + `SUM` + `RMB`) expanded in **195 ms**.
- **Pure-Go Vector PDF (POC-2)**: 100×150mm WMS shipping label (vector Code128 + QRCode + CJK font subsetting) in **22.9 ms / 46.7 KB**; 3-page Excel batch PDF merge in **29 ms**.
- **Native Excel `.xlsx` Export (POC-3)**: 10,000 rows with merged cells, borders, accounting number formatting, and repeating header rows in **290.8 ms**.

---

## 30-Second Quickstart

### Option 1: Run Directly (Pre-Built Frontend Included — No Node.js Required)

```bash
# GitHub
git clone https://github.com/tokeny-ai/inkgrid.git
# Or Gitee mirror:
# git clone https://github.com/tokeny-ai/inkgrid.git

cd inkgrid
go run ./cmd/inkgrid -addr :8080
```

Open `http://localhost:8080` — ships out of the box with **12 pre-installed sample reports + 39 industry templates + a demo ERP SQLite database**.

### Option 2: Full Frontend + Single-Binary Build

```bash
# 1. Build Web Studio & Embed SDK
cd web && pnpm install && pnpm run build && cd ..

# 2. Build Single Binary (~22MB)
go build -ldflags="-s -w" -o bin/inkgrid ./cmd/inkgrid
./bin/inkgrid -addr :8080 -data ./data
```

### Option 3: Local Silent Printing Agent (Lodop Replacement)

```bash
go build -ldflags="-s -w" -o bin/inkgrid-agent ./cmd/inkgrid-agent
./bin/inkgrid-agent
```

---

## Embed in 5 Lines (Java / Vue / React / Python / Go)

```html
<script src="http://localhost:8080/sdk/inkgrid-sdk.umd.js"></script>
<inkgrid-viewer id="v" server="http://localhost:8080" template-id="tpl_builtin_delivery"></inkgrid-viewer>
<script>
  // Stateless Push JSON rendering — no need to expose your app database directly
  document.getElementById('v').setData({
    order: { orderNo: 'SH-2026-999', customer: 'Starlight Precision Manufacturing Ltd.', date: '2026-12-03' }
  });
</script>
```

---

## Architecture Docs

Full design documents are open-sourced under `docs/` (in Chinese):
- [01-Market Research](docs/01-报表与套打市场调研报告.md)
- [02-System Design](docs/02-系统设计.md)
- [03-Technical Architecture](docs/03-技术方案.md)
- [04-Development Plan](docs/04-开发计划.md)
- [05-SaaS & Multi-Tenant Architecture](docs/05-SaaS商业模式与多租户架构方案.md)
- Detailed Designs: `docs/detail/D01` – `D07` | Benchmarks: `docs/poc/POC-summary.md`

---

## License & Commercial Use

Licensed under **Apache License 2.0** with **Additional Conditions prohibiting unauthorized third-party multi-tenant SaaS deployment** (see [LICENSE](./LICENSE)):

- ✅ **Free for Commercial & Non-Commercial Use**:
  - Internal enterprise/organization reporting and form-printing deployment;
  - Embedding inside private/on-premise commercial software (ERP / WMS / MES / OA / HIS) delivered to a single end-customer;
  - Personal learning, research, and open-source contributions.
- ❌ **Prohibited Without a Written Commercial License**:
  - Deploying InkGrid or derivative works as a public or third-party multi-tenant SaaS platform, hosted online reporting/printing service, or external paid/free cloud rendering API;
  - Removing or replacing InkGrid copyright and brand attribution notices (contact us via Issues for white-label OEM or SaaS commercial licensing).
