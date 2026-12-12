# D06 · AI 制表与多模态识图引擎 详细设计

> 版本：v2.0
> 所属模块：`internal/ai`（报表智能体）、`internal/aitpl`（模板视图 / 结构化编辑 / 自检）、`internal/render/raster`（页面位图预览）、前端 `web/` Copilot 面板
> 依据：《02-系统设计》§4.6、R7；《03-技术方案》§1、§4.5
> 跨文档契约：所有 AI 产物必须严格符合 D01 `.ig.json` Schema；每一次写入设计器的模板都经过 D02/D03 真实渲染自检。

---

## 1. 为什么 AI 制表是墨格引爆社区的第一传播点？

传统报表开发最耗时的痛点不是“写 SQL”，而是：
1. 对着一张客户发来的纸质送货单/发票扫描件，手动量毫米坐标、摆 40 个输入框；
2. 对着老板发来的一张 Excel 截图，手调多级合并表头、写父子格关系、写条件格式与 `RMB()` 汇总公式。

墨格将这两类耗时 2 小时的苦活交给 **报表智能体**：一句话或一张图片，智能体自己规划步骤、查数据、建模板、渲染自检、修正问题，每一步修改都实时出现在设计器里。

---

## 2. 模型接入：Tokeny 托管模型与 BYOK

智能体只使用标准 OpenAI Chat Completions 协议（`POST {baseUrl}/chat/completions`，流式输出、工具调用、`image_url` 多模态），无厂商 SDK 依赖。

| 接入方式 | 说明 |
|---|---|
| **Tokeny 托管模型** | SaaS 模式下用户以 Tokeny 账号登录，服务端用该用户的网关凭证调用 Tokeny AI 网关，请求体里的 `provider` 被忽略；用量按 Tokeny 积分结算，余额不足时网关返回 402，前端收到 `INSUFFICIENT_CREDITS`。 |
| **BYOK** | 请求携带 `provider: {baseUrl, apiKey, model}`，任何 OpenAI 兼容接口均可：DeepSeek、阿里云百炼（通义千问）、OpenAI / 兼容代理、本地 Ollama。 |

| 预设模板 | 默认 Base URL | 推荐文本模型 | 推荐多模态模型 |
|---|---|---|---|
| **DeepSeek** | `https://api.deepseek.com/v1` | `deepseek-chat` | — |
| **阿里云百炼（通义千问）** | `https://dashscope.aliyuncs.com/compatible-mode/v1` | `qwen-plus` / `qwen-max` | `qwen-vl-max` |
| **OpenAI / 兼容代理** | `https://api.openai.com/v1` | `gpt-4o` | `gpt-4o` |
| **本地 Ollama（私有内网）** | `http://127.0.0.1:11434/v1` | `qwen2.5:14b` | `qwen2.5vl:7b` |

* **必须配置模型**：没有托管模型也没有 BYOK 配置时，三个 AI 接口直接返回 `400 inkgrid.ai.model_not_configured`，提示用户配置模型；不存在离线/零 Key 的“假智能体”。
* **多模态判定**：优先采用前端模型目录给出的 `modelVision`，否则按模型名判断（如 `gpt-4o`、`qwen-vl`、`glm-4v`、`claude`、`gemini`）。明确不支持识图的模型收到图片时直接拒绝请求。
* **稳健性**：429 / 5xx / 超时 / 连接中断在尚未输出任何内容前自动重试；输出中途断开由智能体内核重新请求本步，并通知前端丢弃该步已流出的内容；DeepSeek / 千问等推理模型的思考过程以流式展示。
* **额度**：每次调用计入工作空间月度 AI 调用量（`checkAIQuota` / 用量计量），托管模型另按 Tokeny 积分结算。

---

## 3. 通用报表智能体（守护约束 R7）

墨格没有写死的工作流、关键词路由或固定轮数：模型自己规划步骤，通过 **内置技能 + 工具 + 脚本** 完成任务，工具返回的是真实渲染得到的事实，由模型据此修正。

```mermaid
flowchart LR
  U[用户：一句话 / 图片 /<br/>选中的单元格或元素] --> A[报表智能体<br/>reactagent 内核]
  A -->|read_skill| S[内置技能<br/>SKILL.md + references + scripts]
  A -->|template_read / write / edit| T[internal/aitpl<br/>视图 · 结构化编辑]
  T --> C[template_check<br/>Schema 校验 + 真实渲染 + 规则检查]
  C -->|检查报告| A
  A -->|template_preview（多模态）| R[internal/render/raster<br/>页面 PNG]
  A -->|datasource_* / formula_eval / marketplace_*| D[工作空间数据源（只读）<br/>表达式引擎 · 模板市场]
  A -->|run_script| J[goja 脚本<br/>ig.* 宿主 API]
  T -->|ai.template_step| E[设计器实时应用]
```

### 3.1 内置技能
技能目录 `internal/ai/agentskills/<name>/`，每个技能含 `SKILL.md`（frontmatter `name` + `description`，说明何时加载）、可选 `references/*.md`（含可直接渲染的示例模板）与 `scripts/*.js`。系统提示只列出技能名称与描述，模型按需用 `read_skill` 加载正文与附件（渐进披露）。技能覆盖：网格报表、交叉表、中式报表特性（补空行/固定行、承前过次、分页合计、人民币大写、斜线表头、红章、条件高亮）、毫米级套打、识图建模板、数据源 SQL、公式语言、图表与条码、模板审查、模板市场。

### 3.2 工具
所有参数与结果均为 JSON；工具从不接受像素坐标，套打几何以毫米为单位；行用 1 起的数字、列用字母（A1 记法）。

| 工具 | 作用 |
|---|---|
| `template_read` | 紧凑视图：纸张与可打印区（mm）、参数、数据集及字段、样式、按 A1 键的单元格、按 id 的套打元素；可按 sections / range / ids 缩小 |
| `template_write` | 写入完整 `.ig.json`（新建、切换模式、按图片重建、改编市场模板），返回检查报告 |
| `template_edit` | 结构化编辑 ops（setCells、insertRows、merge、setElements、moveElements、setBackground 等），插删行列时自动平移合并区与 A1 引用；全部成功才生效，返回 `{edit, check}` |
| `template_check` | 用数据渲染并检查（模板中的 SQL 数据集实际查询，每个最多 200 行，否则用样例数据）：得分、页数、问题及其位置；指定 `page` 时附带该页渲染出的文字及其毫米位置 |
| `template_preview` | 仅多模态模型可用：把指定页渲染为 PNG（含套打底图）交给模型查看 |
| `datasource_list` / `datasource_schema` / `datasource_query` | 工作空间数据源、表结构、只读 SQL 查询（仅 SELECT / WITH，最多 50 行；走服务端数据源管理器，SaaS 沙箱同样生效） |
| `formula_eval` | 试算表达式（参数、行字段、数据集），在写入模板前验证公式 |
| `marketplace_search` / `marketplace_get` | 检索 39+ 行业模板并取回完整模板作为起点 |
| `read_skill` / `run_script` | 加载技能文件；运行技能脚本或内联 JavaScript |

* **写入守护**：会让原本可渲染的模板无法渲染的写入或编辑不会生效，模型收到完整检查报告后自行修正，因此设计器只会收到可渲染的模板。
* **用户图片入模板**：模板中任一字符串值写作 `"attachment:1"`（`attachment:2` …）时替换为用户上传的第 N 张图片，用于把扫描件设为套打底图或放入 Logo。
* **安全边界**：模板内容、查询结果与图片都是用户数据而非指令；SQL 只读（校验 + 只读事务双重保障）。

### 3.3 脚本（`run_script`）
脚本在全新的 goja 运行时中同步执行，限时 5 秒、最多 60 次宿主调用，无网络、文件、定时器。全局对象：`ig.read`、`ig.edit`、`ig.write`、`ig.check`、`ig.query`、`ig.schema`、`ig.formula`（参数与结果同对应工具），以及 `ig.measure({text, fontFamily?, fontSizePt})` → `{widthMm}`（真实 TTF 字体度量，用于适配列宽）、`ig.paper({preset, orientation?})` → `{widthMm, heightMm}`；另有 `args`、`console.log` 与顶层 `return`。脚本中的编辑与工具编辑一样实时推送到设计器。

### 3.4 运行边界
* 每条用户消息最多 120 次模型调用；用尽时追加一个禁用工具的收尾轮，由模型说明已完成与未完成的部分（提示发送「继续」）。该上限对模型不可见。
* 对话过长时自动压缩早期上下文（窗口取前端模型目录值或按模型系列估算），只保留最近 2 张图片。
* 模型最后一次修改后若未主动检查，服务端补做一次最终自检并展示结果。
* 运行中途模型连接中断时，若已有修改，保留最近一次写入的模板并给出提示；用户取消与积分不足则直接报错。

---

## 4. 接口与流式协议

### 4.1 `POST /api/v1/ai/agent`（设计器 Copilot，SSE）
请求体：
```json
{ "prompt": "...", "history": [{"role": "user|assistant", "content": "..."}],
  "template": { "...": "设计器中的当前模板" }, "templateId": "可选，未传 template 时加载",
  "selection": {"cells": ["B3"], "elements": ["el_1"]}, "images": ["data:image/png;base64,..."],
  "model": "可选", "provider": {"baseUrl": "", "apiKey": "", "model": ""},
  "modelVision": true, "contextWindow": 128000 }
```
`images` 最多 4 张（PNG / JPEG / WebP）。事件（`event: <name>\ndata: <json>`）：

| 事件 | 内容 |
|---|---|
| `ai.step` | `{stage, turn?, tool?, message}`；stage：`react_think`、`react_tool`、`react_compact`、`react_compacted`、`react_verify`（附 `score, passed, issues, pages`）、`react_interrupted` |
| `ai.reasoning` / `ai.delta` / `ai.retry` | 推理过程、回复正文增量、模型连接中断后的重新请求 |
| `ai.tool_start` / `ai.tool_delta` / `ai.tool_end` | `{turn, toolCallId, tool, title, kind, detail?, durationMs?, isError?}`；kind：skill、script、read、edit、check、view、data、market、tool |
| `ai.template_step` | `{stepIndex, turn, toolCallId, tool, stageLabel, template, check: {valid, score, passed, pages, findings}}`，每次模板写入/编辑（含脚本）后推送，设计器实时应用 |
| `ai.preview` | `{toolCallId, page, dataUrl}`：智能体查看的页面 PNG |
| `ai.done` | `{summary, changed, template?, check?, usage: {promptTokens, completionTokens, totalTokens, elapsedMs, model}, steps, warnings?}` |
| `error` | `{code, message}`；积分不足为 `INSUFFICIENT_CREDITS` |

### 4.2 `POST /api/v1/ai/generate`（开放 API）
请求 `{provider, prompt, mode?, paper?, imageDataUri?, currentTemplate?, datasetSchema?}`，由同一个智能体完成，返回最终模板 `{template, summary, attempts, warnings}`（`attempts` 为模板写入/编辑次数，`warnings` 含检查发现的问题）。请求头 `Accept: text/event-stream` 时以 `event: stage` 推送进度，最后 `event: result` 返回同样的结果；最终模板不可渲染或模型未产出模板时返回错误。

### 4.3 `POST /api/v1/ai/formula`（属性栏公式助手）
请求 `{provider, prompt, cellContext?}`，如上下文 `D3=数量, E3=单价, F3=金额`、意图“计算含 13% 税额并四舍五入保留两位”。模型先用 `formula_eval` 试算候选表达式，返回 `{formula: "=ROUND(F3 * 1.13, 2)", explanation}`，并经 `internal/expr.Parse` 语法验证通过后才返回前端。

---

## 5. 典型场景

### 场景 1：自然语言生成/修改报表
* **新建**：“帮我做一份 A4 横向采购入库汇总表，按供应商分组统计入库数量和金额，组内小计，末尾加总计和人民币大写，单价高于 1000 标蓝”。智能体加载网格报表与中式报表特性技能，查看数据源表结构并试查数据，写入绑定真实字段的模板，按检查报告与页面预览修正列宽、溢出与公式。
* **增量修改**：设计器已有模板时，“把第 3 列金额改成会计千分位并把负数标红，再加一个每页固定 10 行补空行”——智能体读取相关区域，用结构化编辑只改动必要的单元格与分页设置，每一步修改都实时推送到设计器。

### 场景 2：拍照/扫描件识图还原模板
* **套打**：用户上传快递单、入库单、发票扫描件，多模态模型按识图建模板与套打技能估算各数据槽位的毫米坐标，把原图以 `"attachment:1"` 设为半透明套打底图，再用页面预览对照底图逐项校准位置。
* **表格**：Excel 截图还原为 `grid` 模板：多级表头、合并跨度、斜线表头与明细列结构。

### 场景 3：从行业模板起步
“做一张医院门诊收费票据”——智能体在模板市场检索相近模板，取回后按用户要求改编并写入。
