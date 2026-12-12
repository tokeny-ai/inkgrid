# 墨格 InkGrid

<p align="center">
  <strong>简体中文</strong> | <a href="README_EN.md">English</a>
</p>

<p align="center">
  <strong>新一代纯 Go 单二进制「中国式复杂报表 + 毫米级单据套打 + AI 智能体」开源引擎</strong><br/>
  <em>Single-Binary Chinese Complex Reporting, Millimeter-Precision Form Printing & AI Agent Engine (Zero Headless Chrome)</em>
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
  <a href="https://inkgrid.tokeny-ai.com/">🌐 官网（GitHub Pages）</a> ·
  <a href="https://inkgrid.tokeny-ai.com/">🇨🇳 国内镜像（Gitee Pages）</a> ·
  <a href="#界面实拍截图">🖼️ 界面截图</a> ·
  <a href="#30-秒快速启动">🚀 30 秒启动</a> ·
  <a href="docs/">📚 架构文档</a> ·
  <a href="./LICENSE">⚖️ 协议（禁止第三方 SaaS）</a>
</p>

---

## 界面实拍截图

> 以下全部为墨格 InkGrid v0.1.0 本地运行实拍（1440×900 高清），点击可查看大图，也可在 [Gitee Pages 官网页面](docs/index.html) 交互式切换预览。

### 1. 中国式复杂交叉报表实时矢量预览（斜线表头 + 父子格 + 条件高亮）
![中国式复杂交叉报表实时矢量预览](docs/images/01-studio-preview.png)

### 2. 毫米级单据套打设计器（组件树 + 镂空外框穿透点击 + 完整右键菜单）
![毫米级单据套打设计器](docs/images/02-form-designer.png)

### 3. 39+ 行业开源模板市场 & 多步工具调用 AI 报表智能体
| 39+ 行业模板市场（10 大行业实时矢量缩略图） | AI 报表智能体（探库查数 + 建表 + PDF 沙箱校验） |
| :---: | :---: |
| ![39+ 行业模板市场](docs/images/03-marketplace.png) | ![AI 报表智能体](docs/images/04-ai-agent.png) |

### 4. Excel / CSV 一键批量套打 PDF & 多租户云工作台
| Excel 一键批量套打（3 页电子面单仅 29ms） | 多租户工作空间、API 密钥与毫秒级渲染审计 |
| :---: | :---: |
| ![Excel 一键批量套打](docs/images/05-excel-batch.png) | ![多租户云工作台](docs/images/06-saas-console.png) |

---

## 为什么做 墨格 InkGrid？

中国企业在建设 **ERP / WMS / MES / CRM / HIS / OA / 政务** 等业务系统时，长期被三大痛点困扰：
1. **商业报表太贵**：商业报表集群动辄 10 万–30 万+；本地针打/热敏静默套打还需额外购买 Lodop 注册码去水印。
2. **老开源报表重且旧**：UReport2 停更多年；部分方案强绑定 Java/Spring 生态或采用 GPL-3.0 协议；jsreport 依赖 400MB Headless Chrome 吃内存且难以实现毫米级精准套打。
3. **预览与打印永远对不齐**：浏览器看着正常，导出 PDF 中文字体乱码、折行错位、针式三联单打歪。

**墨格 InkGrid 用一个零依赖纯 Go 单二进制，一站式解决「中国式复杂报表 + 毫米级套打 + Excel 一键批量出单 + 本地静默直打 + AI 智能体建表」五大刚需：**

| 对比维度 | 传统商业报表 | 传统 Java 开源报表 | Headless Chrome 方案 | **墨格 InkGrid** |
| :--- | :--- | :--- | :--- | :--- |
| **开源协议** | 商业闭源（10万+） | GPL-3.0 / 已停更 | LGPL / 商业 | **Apache-2.0（附加禁止第三方 SaaS 条款）** |
| **部署形态** | 重型 JVM | 强绑定 Java 栈 | Node + 400MB Chrome | **纯 Go 单二进制（~22MB，零 Chrome）** |
| **中国式父子格 & 交叉表** | 强 | 中 | 无 | **完整 DAG 父子格 + 可视化箭头 + 动态交叉表** |
| **中式特色（补空行/斜线/RMB）** | 完整 | 部分 | 无 | **斜线表头 / 固定行补空行 / `RMB()` / 承前过次 / 透明红章** |
| **毫米级套打 & 偏移校准** | 有 | 弱 | 极差 | **毫米标尺 + 镂空框穿透选中 + 组件树 + 右键菜单 + 0.1mm 微调** |
| **替代 Lodop 静默打印** | 自带插件 | 弱 | 无 | **开源跨平台 `inkgrid-agent`（零水印静默直打）** |
| **AI 报表智能体** | 商业增值 | 基础 | 无 | **通用 Agent：内置技能 + 模板/数据工具 + 脚本（Tokeny 托管模型或 BYOK）** |

---

## 核心特性一览

- **双引擎一体化设计器**：
  - **网格报表模式（Grid）**：DAG 父子格动态扩展、交叉汇总、斜线表头、固定行补空行、分页合计（`PAGE_SUM`）、纯 Go 矢量柱状/折线图、单元格大纲树、Excel 风格 `fx` 公式栏、拖选合并与完整右键菜单。
  - **毫米级套打模式（Form）**：精确到 0.1mm 物理坐标、镂空外框穿透点击、可检索组件树（锁定/隐藏/层级）、双击就地编辑、空白画布右键坐标插入、扫描底图辅助对位、矢量条码（Code128）/ 二维码 / 纯 Go 透明电子红章。
  - **全局 `Ctrl+Z` / `Ctrl+Shift+Z` / `Ctrl+S`** 与单步拖拽历史合并，操作顺滑高效。
- **39+ 套行业模板市场（10 大行业）**：
  - 覆盖财务票据、进销存、物流面单标签、制造 MES、经营分析、人力行政、医疗 HIS、零售电商小票、红头公文/合同红章、教育教务，全部支持实时矢量缩略图、一键预览 PDF 与一键安装二开。
- **Excel / CSV 一键批量套打引擎**：
  - 一键导出防中文乱码的 UTF-8 BOM 示例 CSV；上传 `.xlsx` 或 `.csv` 自动识别字段映射，一键合并输出共享中文字体子集的多页矢量 PDF（实测 3 页电子面单仅 **29 ms**）。
- **多步工具调用 AI 报表智能体**：
  - 模型自主规划步骤，按需加载内置技能（网格报表、交叉表、中式报表特性、套打、识图建模板、数据源 SQL、公式、模板审查、模板市场），通过模板读写/结构化编辑、真实渲染自检、页面预览（多模态模型）、只读 SQL 查数、公式试算与模板市场等工具完成任务，修改实时同步到设计器。需要配置模型：登录 Tokeny 使用托管模型，或填写 DeepSeek / 通义千问 / OpenAI / Ollama 等 OpenAI 兼容接口。
- **多租户工作台 & 开发者 API**：
  - 支持多工作空间隔离、`ig_live_xxx` API Key 签发与吊销、分钟级 RPM 限流、月度计量与审计流水、以及 `--saas` 云端数据源沙箱开关。

---

## 实测性能（零 Headless Chrome）

- **父子格扩展（POC-1）**：10,000 行明细（50,000 单元格 + `ROW_NUM` + `C2*D2` + `SUM` + `RMB`）展开耗时 **195 ms**。
- **纯 Go 矢量 PDF（POC-2）**：WMS 100×150mm 电子面单（矢量 Code128 + QRCode + 中文字体子集化）仅 **46.7 KB / 22.9 ms**；Excel 批量合单 3 页面单仅 **29 ms**。
- **原生 Excel `.xlsx`（POC-3）**：10,000 行含合并单元格、边框、会计千分位与重复标题行导出耗时 **290.8 ms**。

---

## 30 秒快速启动

### 方式 1：直接运行（仓库内置预构建前端，无需 Node.js）
```bash
# GitHub
git clone https://github.com/tokeny-ai/inkgrid.git
# 或国内高速镜像 Gitee
# git clone https://github.com/tokeny-ai/inkgrid.git

cd inkgrid
go run ./cmd/inkgrid -addr :8080
```
打开浏览器访问 `http://localhost:8080`，开箱即含 **12 套预装样板 + 39 套行业模板市场 + 演示 ERP SQLite 数据库**。

### 方式 2：前后端完整编译单二进制
```bash
# 1. 构建前端 Studio & 嵌入 SDK
cd web && pnpm install && pnpm run build && cd ..

# 2. 编译主程序单二进制（约 22MB）
go build -ldflags="-s -w" -o bin/inkgrid ./cmd/inkgrid
./bin/inkgrid -addr :8080 -data ./data
```

### 方式 3：启动本地静默打印代理（替代 Lodop）
```bash
go build -ldflags="-s -w" -o bin/inkgrid-agent ./cmd/inkgrid-agent
./bin/inkgrid-agent
```

---

## 5 行代码嵌入任意技术栈（Java / Vue / React / Python / Go）

```html
<script src="http://localhost:8080/sdk/inkgrid-sdk.umd.js"></script>
<inkgrid-viewer id="v" server="http://localhost:8080" template-id="tpl_builtin_delivery"></inkgrid-viewer>
<script>
  // 无状态 Push JSON 直接渲染，业务数据无需直连报表数据库
  document.getElementById('v').setData({
    order: { orderNo: 'SH-2026-999', customer: '星辰精密制造有限公司', date: '2026-12-03' }
  });
</script>
```

---

## 架构与设计文档

完整文档位于 `docs/` 目录：
- [01-报表与套打市场调研报告](docs/01-报表与套打市场调研报告.md)
- [02-系统设计](docs/02-系统设计.md)
- [03-技术方案](docs/03-技术方案.md)
- [04-开发计划](docs/04-开发计划.md)
- [05-SaaS商业模式与多租户架构方案](docs/05-SaaS商业模式与多租户架构方案.md)
- 详细设计：`docs/detail/D01` – `D07` ｜ 性能实测：`docs/poc/POC-summary.md`

---

## 开源协议与商业使用说明（License）

本项目基于 **Apache License 2.0** 开源，并附带 **禁止第三方部署 SaaS 对外提供服务** 附加条款（详见 [LICENSE](./LICENSE)）：

- **允许免费使用与商用**：
  - 企业/组织内部自建自用报表与单据打印系统；
  - 集成嵌入到您面向单一终端客户私有化交付的 ERP / WMS / MES / OA / HIS 等商业软件中；
  - 个人学习、科研及开源社区二次开发贡献。
- **禁止未经书面商业授权的行为**：
  - **禁止部署为 SaaS 对外提供服务**：不得将本项目及其衍生版本部署为面向第三方公众或外部企业客户的互联网多租户 SaaS 平台、在线套打/报表托管网站或收费/免费的远程渲染 API 云服务；
  - **禁止擅自移除或替换墨格（InkGrid）版权与品牌标识**（如需白标 OEM 或 SaaS 商业授权，请通过仓库 Issue/联系方式获取正式商业授权）。
