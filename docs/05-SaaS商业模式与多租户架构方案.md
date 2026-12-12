# 墨格 InkGrid Cloud — 互联网 SaaS 商业模式与多租户架构方案

> **文档状态**：定稿（v1.0）
> **关联文档**：[01-报表与套打市场调研报告.md](./01-报表与套打市场调研报告.md) · [02-系统设计.md](./02-系统设计.md) · [03-技术方案.md](./03-技术方案.md)
> **架构原则**：一套代码库双模运行——开源自托管（Single Binary CE，零配置开箱即用）与 **InkGrid Cloud 互联网多租户 SaaS** 平滑切换，保持 `pkg/engine` 纯 Go 无状态高性能底座与 Apache-2.0 Open-Core 边界清晰。

---

## 1. 产品定位与商业模式

### 1.1 为什么不卖“公有云 BI”，而是卖“云端单据与报表渲染 SaaS + PaaS”？

在企业级市场中，让客户把核心 ERP/财务数据库开公网白名单连到第三方云 BI 几乎不可能成交；但**单据生成、套打排版、Excel 批量出证、PDF/Excel 渲染 API** 是全行业高频、刚需、且完全可以通过 **Push JSON（数据不落盘，内存渲染完即返回）** 解决安全顾虑的标准化能力。

因此，**InkGrid Cloud** 定位为：
> **面向开发者、中小 SaaS 厂商与小微商贸企业的「云端中式单据渲染 API + 在线批量套打工作台」**（对标海外 Carbone.io / CraftMyPDF / PDFMonkey，但原生专精**中式复杂报表、毫米级套打、透明电子红章、本地静默打印与 AI 建模板**）。

### 1.2 三条高毛利变现飞轮

| 产品形态 | 目标客群 | 核心痛点与价值 | 变现方式 |
| :--- | :--- | :--- | :--- |
| **1. 文档/单据渲染 API（B2D PaaS）** | ERP/WMS/OMS/HIS/外贸 SaaS 厂商、软件外包与独立开发者 | 省掉自研排版/维护 Headless Chrome 集群的成本；一行 `inkgrid-sdk` 嵌入可视化设计器 + HTTP API 25ms 秒出 PDF/Excel，**业务数据不落盘** | 按月套餐 + 渲染量阶梯计费 |
| **2. 在线模板批量套打工具（PLG SaaS）** | 外贸 SOHO、电商卖家、汽修/诊所/教培/小微商贸 | 无需写代码：选 39+ 行业模板 → **上传 Excel/CSV 表格 → 一键批量生成带红章 PDF / 标签 / 快递单 / 报价单 / 证书** | 个人/团队订阅会员（去水印、高批量上限、AI 额度、云端共享模板） |
| **3. Open-Core 私有化企业版（大客高客单）** | 中大型企业、国央企、信创项目 | 开源社区与云端免费版引流，私有化交付买断/年费商业授权（SSO/RBAC/审计/去版权/信创数据库驱动） | ¥1.5万 ~ ¥8万/年 License + OEM 白标 |

### 1.3 单位经济模型（Unit Economics）与成本优势

| 对比维度 | 传统 Headless Chrome / LibreOffice 云服务 | 墨格 InkGrid Cloud（纯 Go 矢量引擎） |
| :--- | :--- | :--- |
| 单页中文 PDF 渲染延迟 | 800ms ~ 2,500ms | **~23ms**（实测 46.7KB 含中文字体子集化） |
| 单实例常驻内存 | 1.2GB ~ 2.5GB（易 OOM 崩溃） | **~35MB**（高并发下极其平稳） |
| 4C8G 单节点日渲染吞吐 | ~2 万 ~ 5 万页/天 | **> 50 万页/天** |
| 每万次 PDF 渲染直接算力成本 | ¥8 ~ ¥25 | **< ¥0.30** |
| 理论 SaaS 毛利率 | 55% ~ 70% | **88% ~ 95%** |

### 1.4 套餐定价与配额矩阵

| 能力 / 配额 | Free 免费体验版 | Pro 专业版（¥99/月） | Team 团队版（¥399/月） | Enterprise 企业/私有化 |
| :--- | :---: | :---: | :---: | :---: |
| **月度渲染额度（PDF/Excel/SVG）** | 500 次/月 | 20,000 次/月 | 150,000 次/月 | 不限 / 按节点 |
| **单次 Excel 批量套打上限** | 20 份/批 | 500 份/批 | 5,000 份/批 | 不限 + 异步队列 |
| **自定义模板数量** | 10 套 | 100 套 | 1,000 套 | 不限 |
| **API Key 数量** | 2 个 | 10 个 | 50 个 | 不限 |
| **API 速率限制（RPM）** | 30 次/分 | 300 次/分 | 1,200 次/分 | 自定义 |
| **AI 智能体建模板额度** | 20 次/月 | 300 次/月 | 2,000 次/月 | BYOK / 不限 |
| **输出品牌角标水印** | 轻度角标（可试看效果） | **完全去水印** | **完全去水印** | **完全白标** |
| **云端数据源沙箱** | 仅 Push JSON / Excel | Push JSON / Excel / 公网 HTTPS | 同 Pro + Webhook | 开放私有 SQL/内网直连 |

---

## 2. PLG 增长漏斗设计

```mermaid
flowchart LR
    SEO["SEO / Gitee / GitHub\n39+ 行业模板落地页"] --> Try["免注册在线体验\n上传 Excel 一键批量出红章 PDF"]
    Try --> Watermark["免费版 PDF 轻度角标\nPowered by InkGrid Cloud"]
    Watermark --> Signup["3 秒注册/创建工作空间\n获赠 500 次/月免费额度"]
    Signup --> API["一键签发 ig_live_xxx API Key\n复制 cURL / Node / Go 接入业务系统"]
    API --> Upgrade["触达配额 / 需要去水印 / 大批量出单\n自助升级 Pro 或 Team 订阅"]
    Upgrade --> Enterprise["中大型客户数据合规诉求\n转化为私有化 Enterprise 年费订单"]
```

核心增长抓手：
1. **「Excel 一键批量套打」爆款工具页**：零技术门槛，用户选任意内置/市场模板 → 下载示例 CSV/Excel → 填入 100 行数据上传 → 自动列映射 → 2 秒生成 100 页合并矢量 PDF（含条码、二维码、电子红章），直接可打印。
2. **「开发者 API 即拷即用」控制台**：在工作台直接一键创建 `ig_live_xxx` API Key，实时看到剩余配额、今日调用趋势、一键复制带真实 Key 的 `curl` / `Node.js` / `Python` / `Go` 调用代码，3 分钟完成业务对接。

---

## 3. 多租户与安全隔离架构

### 3.1 双模运行架构（Single-Binary CE ↔ Cloud SaaS）

通过启动参数 `--saas`（或环境变量 `INKGRID_SAAS_MODE=true`）切换运行策略，避免维护两套代码：

- **默认自托管模式（CE / 开发模式）**：
  - 保持零配置免登录体验，自动挂入默认工作空间 `ws_default`（默认 `enterprise` 本地无限制配额，不加免费水印）。
  - 同时**开放 SaaS 工作空间控制台与 Excel 批量套打面板**，允许开发者在本地直接创建/切换租户工作空间、签发 API Key、模拟切换 `Free / Pro / Team / Enterprise` 套餐并实时验证配额、限流与免费版水印效果。
- **公有云生产模式（`--saas`）**：
  - 除公开接口（健康检查、登录/注册、公开模板市场只读、免登录单页试算）外，所有 `/api/v1/*` 强制鉴权（`Authorization: Bearer <JWT/Session>` 或 `X-API-Key: ig_live_xxx`）。
  - 强制开启**云端安全沙箱**：禁止创建或执行本地 `sqlite` 文件数据源，强制校验公网 HTTP SSRF 防护，限制单次请求体与最大渲染行数/页数。

### 3.2 多租户数据模型（ER 图）

```mermaid
erDiagram
    ig_workspace ||--o{ ig_workspace_member : has
    ig_user ||--o{ ig_workspace_member : joins
    ig_workspace ||--o{ ig_api_key : issues
    ig_workspace ||--o{ ig_template : owns
    ig_workspace ||--o{ ig_datasource : owns
    ig_workspace ||--o{ ig_asset : owns
    ig_workspace ||--o{ ig_render_audit : logs
    ig_workspace ||--o{ ig_usage_monthly : meters

    ig_workspace {
        text id PK
        text name
        text slug UK
        text plan "free|pro|team|enterprise"
        int monthly_render_limit
        int max_templates
        int max_batch_size
        int rpm_limit
        int ai_monthly_limit
        int watermark_enabled
        text created_at
    }

    ig_user {
        text id PK
        text email UK
        text display_name
        text password_hash "PBKDF2/scrypt/HMAC-SHA256"
        text created_at
    }

    ig_workspace_member {
        text workspace_id FK
        text user_id FK
        text role "owner|admin|designer|viewer"
        text created_at
    }

    ig_api_key {
        text id PK
        text workspace_id FK
        text name
        text key_prefix "ig_live_xxxx"
        text key_hash "SHA-256 hex"
        text scopes "render,template,ai"
        text status "active|revoked"
        text last_used_at
        text created_at
    }

    ig_usage_monthly {
        text workspace_id FK
        text month "YYYY-MM"
        int render_count
        int pages_count
        int ai_calls
        int batch_jobs
        text updated_at
    }
```

### 3.3 租户数据隔离与鉴权链路

```mermaid
flowchart TD
    Req["HTTP 请求"] --> CORS["CORS & RequestID"]
    CORS --> Auth["SaaS Auth Middleware\n1. X-API-Key (ig_live_xxx)\n2. Authorization: Bearer Token\n3. X-Workspace-ID (CE 本地切换)"]
    Auth --> Resolve["解析 TenantContext\n{Workspace, User, APIKey, PlanLimits}"]
    Resolve --> Rate["令牌桶 RPM 限流器\n(按 workspace_id 独立计流)"]
    Rate --> Sandbox["云端安全沙箱\n(SaaS 模式阻断本地 SQLite/越权)"]
    Sandbox --> Handler["业务 Handler\n所有 SQL 必须带 WHERE workspace_id = ?"]
    Handler --> Quota["渲染前配额检查\nRenderCount < MonthlyLimit"]
    Quota --> Engine["无状态纯 Go 渲染引擎\n(Free 套餐自动叠加品牌水印)"]
    Engine --> Meter["异步/原子记录\nig_usage_monthly + ig_render_audit"]
```

### 3.4 关键安全防护措施（公有云必选项）

1. **API Key 不可逆存储**：签发时仅展示一次明文 `ig_live_<32hex>`，数据库只保存 `key_prefix`（用于列表展示）和 `SHA-256(rawKey)`。
2. **密码与会话安全**：用户密码采用随机 Salt + 多轮 SHA-256/PBKDF2 衍生存储；会话 Token 采用服务端密钥签名的 HMAC-SHA256 JWT（自带过期时间 `exp` 与 `workspace_id`）。
3. **跨租户越权防护（IDOR 防御）**：所有 `GET/PUT/DELETE /api/v1/templates/{id}`、`/datasources/{id}`、`/assets/{id}`、`/api-keys/{id}` 查询均强绑定 `AND (workspace_id = ? OR is_builtin = 1)`（写操作严格限定 `workspace_id = ?`），杜绝通过猜测 ID 访问他人模板。
4. **数据源沙箱与防 DoS**：
   - SaaS 模式下创建 `sqlite` 数据源直接返回 `403 inkgrid.saas.sandbox_blocked`。
   - 渲染接口施加 `context.WithTimeout(30s)`、单次批量上限校验（`len(items) <= plan.MaxBatchSize`）、以及每租户独立的令牌桶速率限制（超限返回 `429 Too Many Requests` + `Retry-After`）。
5. **免费版可控水印**：当租户套餐开启 `watermark_enabled = true`（如 `free` 套餐）且模板未自带自定义水印时，在渲染管线动态注入轻量不遮挡正文的 `"InkGrid Cloud Free"` 水印（不会篡改用户保存的原始模板 JSON）。

---

## 4. 生产云部署拓扑与月度成本预算

### 4.1 推荐演进路线

- **阶段 1（冷启动 0 → 1,000 租户）**：
  - 1 台 4C8G 云主机（¥150/月）+ Cloudflare 免费 CDN/SSL + 每日定时备份数据目录到 OSS/R2（¥20/月）。
  - 总成本 **< ¥200/月**，实测可轻松承载 20 万+ 次/日 PDF 渲染。
- **阶段 2（成长期 1,000 → 20,000 租户）**：
  - 2~4 个无状态 InkGrid API 容器（K8s HPA 按 CPU 自动伸缩）+ 托管 PostgreSQL（开启 Row-Level Security）+ Redis（分布式限流与缓存）+ OSS/S3（存红章/图片与异步大批量 PDF）。
  - 总成本约 ¥1,500 ~ ¥3,000/月，对应 ARR 潜力 > ¥100 万/年。

---

## 5. 本期 SaaS MVP 落地清单（立即执行）

紧接本方案，在当前代码库直接落地以下端到端可用能力，并保持 100% 向后兼容：

1. **后端多租户与计量底座（`internal/store/saas.go`）**：
   - 新增 `ig_workspace`、`ig_user`、`ig_workspace_member`、`ig_api_key`、`ig_usage_monthly` 数据表，平滑为 `ig_template` / `ig_datasource` / `ig_asset` / `ig_render_audit` 补齐 `workspace_id` 列。
   - 实现用户注册/登录（HMAC-SHA256 Token）、多工作空间创建与切换、API Key 签发/吊销/校验、套餐计划切换（`free / pro / team / enterprise`）与月度/实时用量计量。
2. **SaaS 鉴权、限流与沙箱中间件（`internal/server/saas.go`）**：
   - 新增 `--saas` 启动开关（支持 `INKGRID_SAAS_MODE=true`）。
   - 支持 `X-API-Key: ig_live_xxx`、`Authorization: Bearer <token>`、`X-Workspace-ID` 三种租户上下文解析。
   - 实现按工作空间隔离的令牌桶 RPM 限流器、月度渲染/AI/模板数/批量数配额拦截、云端数据源沙箱拦截、以及 Free 套餐自动轻量角标水印。
3. **Excel / CSV 一键批量套打后端引擎（`POST /api/v1/templates/{id}/render/excel-batch`）**：
   - 直接接收上传的 `.xlsx` 或 `.csv` 表格（复用 `excelize/v2`），自动解析表头与数据行，按用户列映射（或自动同名匹配）把每一行数据套入任意模板，一次性生成合并多页矢量 PDF（同时提供「下载当前模板示例 CSV」接口）。
4. **前端「云工作台 & Excel 批量套打」体验升级**：
   - **SaaS 云控制台弹窗**：工作空间切换/新建、注册登录态、套餐对比与一键体验升级（模拟订阅）、实时用量进度条（渲染次数/模板数/AI 额度/RPM）、API Key 签发与一键复制 `curl / Node / Go` 接入代码、近期渲染审计日志。
   - **Excel 一键批量套打工作台**：选择当前模板 → 一键下载示例 CSV/Excel → 拖拽上传 `.xlsx / .csv` → 可视化预览前 5 行与自动字段映射 → 一键批量生成并预览/下载合并 PDF！
