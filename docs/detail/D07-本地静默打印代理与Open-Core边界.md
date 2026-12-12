# D07 · 本地静默打印代理与 Open-Core 边界 详细设计

> 版本：v1.0
> 所属模块：`cmd/inkgrid-agent`、`pkg/plugin`
> 依据：《02-系统设计》§4.7、§7、§9、R8；《03-技术方案》§1、§2
> 跨文档契约：提供跨平台开源无水印静默打印协议（替代 Lodop/C-Lodop），并锁定社区版（CE）与企业版（EE）的物理代码隔离边界。

---

## 1. 本地静默打印代理（`inkgrid-agent`）设计

### 1.1 为什么必须做 `inkgrid-agent`？
浏览器出于沙箱限制，调用 `window.print()` **必定弹出打印确认对话框**，且无法指定打印机、无法记忆某台针式打印机的 X/Y 物理进纸偏移。国内业务系统长期被迫付费买 **Lodop / C-Lodop**（且 Windows 强绑定、国产信创 Linux 极其痛苦）。

`inkgrid-agent` 是用同一套 Go 代码仓编译的轻量本地守护进程（< 12 MB，零依赖，支持 Windows / macOS / Linux / 国产麒麟统信 ARM64）：
* 仅绑定本机回环地址 `127.0.0.1:19527`；
* 同时提供本地 HTTP JSON API 与 WebSocket 状态通道；
* 本机维护轻量化配置文件 `~/.inkgrid-agent/config.json`（存放已授权域名白名单、配对 Token、每台打印机的持久化偏移校准值）。

### 1.2 安全配对机制（防恶意网页乱打纸）
1. 首次从 Web 浏览器发起连接时，`inkgrid-agent` 检查 HTTP `Origin` 头是否在白名单内。
2. 未授权的 `Origin` 请求 `/pair` 时，代理端在本地系统托盘/终端弹窗显示 6 位一次性配对码（或弹出“允许 `https://erp.company.com` 使用本机打印机？”确认），用户确认后签发该 Origin 专属 `AgentToken`。
3. 后续所有打印与枚举请求必须携带 `X-Agent-Token` 且 `Origin` 匹配，否则返回 `403 Forbidden`。

### 1.3 Agent 本地 API 契约

| 接口 | 用途 |
|---|---|
| `GET /v1/health` | 返回 Agent 版本、OS 平台、状态（前端据此亮起绿灯） |
| `GET /v1/printers` | 枚举本机所有可用物理打印机（名称、是否默认、状态、支持的纸张尺寸、已保存的 `offsetX/offsetY`） |
| `PUT /v1/printers/{name}/calibration` | 保存某台物理打印机的永久偏移校准 `{ "offsetXMm": 1.2, "offsetYMm": -0.8 }` |
| `POST /v1/print/pdf` | 接收二进制 PDF（或带认证的 PDF 下载 URL）+ `{ printer, copies, duplex, paperName }`，**无弹窗直接送入操作系统打印队列**，返回 `jobId` |
| `GET /v1/jobs/{jobId}` | 查询打印任务队列状态（`queued` / `printing` / `completed` / `failed`） |

### 1.4 跨平台原生送印后端
* **Windows**：优先通过 Win32 Print Spooler API（`winspool.drv`）或内嵌/调用系统 PDF 打印通道直驱打印队列，支持显式指定 `printerName`、`copies` 与自定义纸张（`dmPaperWidth`/`dmPaperLength` 以 `0.1mm` 精度下发！）。
* **macOS / Linux（含统信 UOS / 银河麒麟）**：通过标准 **CUPS (`lp` / IPP `localhost:631`)** 协议直接投递 PDF，原生传递 `-d <printer> -n <copies> -o media=Custom.<W>x<H>mm -o fit-to-page=false`（禁用自动缩放以保证 1:1 套打精度！）。
* **优雅降级**：若用户电脑未安装 `inkgrid-agent`，前端预览器自动隐藏“静默直打”，无缝使用隐藏 `iframe` + 矢量 PDF Blob 调起浏览器打印。

---

## 2. Open-Core 清洁边界与扩展插件接口（`pkg/plugin`）

为彻底践行约束 **R8**（开源社区版 100% Apache-2.0、绝不掺杂商业锁与水印，同时让企业版能无侵入叠加高价值模块），主程序 `cmd/inkgrid` 在启动装配阶段仅依赖 `pkg/plugin` 中定义的 5 个公开接口：

```go
package plugin

// 1. 认证与权限扩展（CE 默认：单空间本地模式 / API Key；EE：OIDC/SAML/LDAP/企微钉钉SSO + RBAC）
type Authenticator interface {
    Name() string
    Middleware(next http.Handler) http.Handler
    Authorize(ctx context.Context, principal Principal, action Action, resourceID string) error
}

// 2. 数据源驱动扩展（CE 内置：Push/SQLite/MySQL/PG/HTTP/CSV；EE：达梦/金仓/Oracle/SQLServer/ClickHouse）
type DataSourceDriver interface {
    Type() string
    Test(ctx context.Context, cfg map[string]any) error
    Introspect(ctx context.Context, cfg map[string]any) (*SchemaInfo, error)
    Query(ctx context.Context, cfg map[string]any, query string, params map[string]any) ([]Row, error)
}

// 3. 导出格式扩展（CE 内置：PDF/Excel/SVG；EE：OFD 国标版式 / Word .docx / 国密电子签章 PDF）
type Exporter interface {
    Format() string
    ContentType() string
    Export(ctx context.Context, doc *layout.LayoutDocument, sheet *grid.ExpandedSheet, opts ExportOptions) ([]byte, error)
}

// 4. 资产存储扩展（CE 默认：本地文件系统；EE：S3 / MinIO / 阿里云 OSS / 华为 OBS）
type AssetStore interface {
    Put(ctx context.Context, id string, contentType string, r io.Reader) error
    Get(ctx context.Context, id string) (io.ReadCloser, string, error)
    Delete(ctx context.Context, id string) error
}

// 5. 渲染生命周期钩子（EE 用于：审计上报、租户配额、异步大报表队列、定时调度推送）
type RenderHook interface {
    BeforeRender(ctx context.Context, req *RenderRequest) error
    AfterRender(ctx context.Context, req *RenderRequest, stats layout.RenderStats, err error)
}
```

### 2.1 构建方式隔离
* **开源社区版仓库（`inkgrid/inkgrid`，Apache-2.0）**：零 EE 代码、零 License 检查、零遥测埋点；任何开发者均可自由编译、修改、商用及内嵌到自有商业软件中。
* **企业版发行仓库（私有 `inkgrid-ee`）**：通过 `go.mod` 直接 `require github.com/inkgrid/inkgrid`，注册上述 EE 插件实现并编译出 `inkgrid-ee` 发行二进制——**一套核心引擎 100% 共享，零分叉维护成本！**
