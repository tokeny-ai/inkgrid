# D01 · 模板 Schema 与元数据契约 详细设计

> 版本：v1.0
> 所属模块：`pkg/schema`（Go 包 `github.com/inkgrid/inkgrid/pkg/schema`；前端镜像 `web/packages/shared/src/schema.ts`）
> 依据：《02-系统设计》§4.1、R6；《03-技术方案》§4.1、§4.2、§4.4
> 跨文档契约：本文定义 `.ig.json` 模板格式的唯一权威契约，被引擎（D02/D03）、数据源（D04）、设计器（D05）、AI 生成器（D06）共同遵守。

---

## 1. 职责与设计原则

1. **单一文档双模式**：网格报表（`mode: "grid"`）与单据套打（`mode: "form"`）共享顶层结构、纸张与偏移配置、数据源绑定、查询参数、样式表与静态资产引用。
2. **Git 友好与确定性序列化**：数组顺序稳定、单元格按稀疏映射或规范行列排序保存、省略默认值字段，确保人工 Review 与 AI 生成 Token 开销最小。
3. **严格版本化**：顶层强制包含 `schemaVersion: "1.0"`；未来演进通过纯函数 `Migrate(raw []byte) (*Template, error)` 向前兼容。

---

## 2. 顶层结构（`.ig.json`）

```json
{
  "schemaVersion": "1.0",
  "mode": "grid",
  "name": "三联采购送货单",
  "description": "每页固定 8 行明细，不足自动补空行，含人民币大写与重复表头",
  "pageSetup": {
    "paper": "DOT_241_2",
    "widthMm": 241,
    "heightMm": 140,
    "orientation": "portrait",
    "continuous": false,
    "margins": { "top": 8, "right": 10, "bottom": 8, "left": 10 },
    "printOffset": { "x": 0, "y": 0 },
    "watermark": {
      "enabled": false,
      "text": "内部资料 严禁外传",
      "fontSize": 28,
      "color": "#CBD5E1",
      "opacity": 0.25,
      "angle": -30
    }
  },
  "parameters": [
    {
      "name": "orderNo",
      "label": "订单编号",
      "type": "string",
      "required": true,
      "defaultValue": "PO-20261201-001"
    }
  ],
  "datasets": [
    {
      "name": "order",
      "type": "push",
      "sampleData": [
        { "orderNo": "PO-20261201-001", "customer": "星辰精密制造有限公司", "date": "2026-12-01" }
      ]
    },
    {
      "name": "items",
      "type": "sql",
      "datasourceId": "ds_erp_main",
      "query": "SELECT sku, name, spec, qty, unit_price, amount FROM order_items WHERE order_no = :orderNo ORDER BY line_no",
      "sampleData": []
    }
  ],
  "styles": {
    "title": { "fontFamily": "NotoSansSC", "fontSize": 16, "bold": true, "align": "center", "valign": "middle" },
    "th": { "fontFamily": "NotoSansSC", "fontSize": 9.5, "bold": true, "align": "center", "valign": "middle", "bgColor": "#F1F5F9", "border": { "all": { "width": 0.25, "color": "#334155", "style": "solid" } } },
    "td": { "fontFamily": "NotoSansSC", "fontSize": 9, "align": "left", "valign": "middle", "wrap": true, "border": { "all": { "width": 0.2, "color": "#475569", "style": "solid" } } },
    "money": { "extends": "td", "align": "right", "format": "#,##0.00" }
  },
  "grid": { },
  "form": null
}
```

### 2.1 `pageSetup` 规则
* `paper`：内置枚举（`A4`/`A5`/`A3`/`DOT_241_2`/`DOT_241_3`/`THERMAL_80`/`THERMAL_58`/`LABEL_100_150`/`INVOICE_VAT`/`CUSTOM`）。若非 `CUSTOM`，校验器自动回填对应标准 `widthMm`/`heightMm`（若 `orientation == "landscape"` 则宽高互换）。
* `continuous: true`：连续热敏纸模式（如 80mm 小票），引擎不强制按 `heightMm` 分页，而是根据最终内容总高度动态决定单页高度。
* `printOffset: { x, y }`：模板级默认硬件偏移微调（`mm`），渲染请求中的运行时 `printOffset` 会叠加在其上。

### 2.2 样式继承体系（`Style`）
为减少冗余 JSON，样式支持命名复用与单层继承（`extends`）+ 单元格/元素内联覆盖：
* 字体：`fontFamily`（默认 `"NotoSansSC"`）、`fontSize`（`pt`，范围 `4–144`）、`bold`、`italic`、`underline`、`strikethrough`、`color`（`#RRGGBB`）。
* 对齐与折行：`align`（`left`/`center`/`right`）、`valign`（`top`/`middle`/`bottom`）、`wrap`（默认 `true`）、`shrinkToFit`（内容超出时自动缩小字号，最低 `5pt`，套打极其常用！）、`lineHeight`（默认 `1.35`）、`padding`（`{ top, right, bottom, left }`，单位 `mm`，默认 `1.2mm`）。
* 背景与边框：`bgColor`、`border: { top, right, bottom, left, all }`，单边 `{ width (mm), color, style: "solid"|"dashed"|"double" }`。
* 格式化：`format`（会计千分位 `#,##0.00`、百分比 `0.0%`、日期 `YYYY-MM-DD` 等）。

---

## 3. Grid 网格报表模式（`grid` 字段契约）

仅当 `mode == "grid"` 时必填：

```json
{
  "columns": [
    { "widthMm": 12 },
    { "widthMm": 45 },
    { "widthMm": 28 },
    { "widthMm": 22 },
    { "widthMm": 26 },
    { "widthMm": 30 }
  ],
  "rows": [
    { "heightMm": 12, "band": "reportHeader" },
    { "heightMm": 8,  "band": "pageHeader" },
    { "heightMm": 8,  "band": "detail", "autoHeight": true },
    { "heightMm": 8,  "band": "pageFooter" },
    { "heightMm": 10, "band": "reportFooter" }
  ],
  "pagination": {
    "fixedDetailRowsPerPage": 8,
    "padBlankRows": true,
    "blankRowTemplateRow": 2,
    "repeatHorizontalHeaderCols": 1,
    "pageBreakAfterGroupCell": null
  },
  "cells": [
    {
      "row": 0, "col": 0, "rowSpan": 1, "colSpan": 6,
      "kind": "text",
      "value": "星辰精密 · 采购送货单",
      "styleRef": "title"
    },
    {
      "row": 1, "col": 0,
      "kind": "diagonal",
      "diagonal": { "titles": ["大区", "季度"], "direction": "topLeftToBottomRight" },
      "styleRef": "th"
    },
    {
      "row": 2, "col": 1,
      "kind": "field",
      "binding": {
        "dataset": "items",
        "field": "name",
        "mode": "list",
        "sort": [{ "field": "lineNo", "dir": "asc" }],
        "filter": "qty > 0"
      },
      "expand": "down",
      "leftParent": "auto",
      "topParent": "none",
      "mergeSameValue": false,
      "styleRef": "td",
      "conditionalStyles": [
        { "when": "value < 0", "style": { "color": "#DC2626", "bold": true } }
      ]
    },
    {
      "row": 3, "col": 5,
      "kind": "formula",
      "formula": "=PAGE_SUM(F3)",
      "styleRef": "money"
    },
    {
      "row": 4, "col": 1, "colSpan": 5,
      "kind": "formula",
      "formula": "=\"合计人民币（大写）：\" + RMB(SUM(F3))",
      "styleRef": "td"
    }
  ]
}
```

### 3.1 `row.band` 区域语义
| `band` 值 | 含义 | 分页行为 |
|---|---|---|
| `reportHeader` | 报表总表头 | 仅在首页顶部出现一次 |
| `pageHeader` | 重复表头（含列头） | **每页顶部自动重复**（Excel 对应 `PrintTitles`） |
| `detail` | 主体数据与动态扩展区 | 随父子格扩展自动跨页，受 `fixedDetailRowsPerPage` 与 `padBlankRows` 控制 |
| `pageFooter` | 页尾/页小计/签字栏 | **每页底部自动重复**，可计算 `PAGE_SUM(cell)`、`PAGE_NUM()`、`TOTAL_PAGES()` |
| `reportFooter` | 报表总计/终审栏 | 仅在末页末尾出现一次，可计算全局 `SUM(cell)`、`RMB(...)` |

### 3.2 `cell.kind` 单元格类型全集
* `text`：静态文本（支持内联 `${expr}` 轻量插值，如 `第 ${PAGE_NUM()} 页 / 共 ${TOTAL_PAGES()} 页`）。
* `field`：绑定数据集字段，支持 `mode: "list" | "group" | "summary"`（列表展开、按值分组、聚合取值）。
* `formula`：以 `=` 开头的表达式，支持单元格引用（如 `C3`、`F3`）与聚合/财务函数。
* `diagonal`：中式斜线表头，`titles` 支持 2 个（一分为二）或 3 个（一分为三）标题，自动计算矢量斜线与分区文本定位。
* `image`：静态资产 ID、URL 或字段绑定的 Base64 图片（支持 `fit: "contain" | "cover" | "stretch"`）。
* `barcode`：`format`（`code128`/`ean13`/`code39`）+ `valueExpr` + `showText`。
* `qrcode`：`valueExpr` + `errorCorrection`（`L`/`M`/`Q`/`H`）。
* `chart`（轻量矢量统计图）：`bar`/`line`/`pie`，绑定数据集字段输出纯矢量 SVG 嵌入单元格。

### 3.3 父子格字段语义（与 D02 对齐）
* `expand`: `"none"`（默认） | `"down"`（纵向） | `"right"`（横向）
* `leftParent` / `topParent`:
  * `"auto"`（默认）：按 D02 隐式父格规则自动推导；
  * `"none"`：显式声明无父格（顶级独立区域，用于**多数据源并排分片**！）；
  * `"A3"` 等 A1 坐标字符串：显式绑定到模板中的指定单元格。

---

## 4. Form 单据套打模式（`form` 字段契约）

仅当 `mode == "form"` 时必填，专为发票、面单、标签、支票、小票设计：

```json
{
  "background": {
    "assetId": "ast_vat_invoice_scan",
    "opacity": 0.45,
    "printBackground": false,
    "offsetXMm": 0,
    "offsetYMm": 0,
    "widthMm": 240,
    "heightMm": 140
  },
  "elements": [
    {
      "id": "el_buyer_name",
      "kind": "text",
      "xMm": 38.5, "yMm": 26.2, "widthMm": 85.0, "heightMm": 5.5,
      "rotation": 0,
      "value": "${invoice.buyerName}",
      "style": { "fontSize": 9, "shrinkToFit": true, "valign": "middle" },
      "visibleWhen": ""
    },
    {
      "id": "el_items_table",
      "kind": "table",
      "xMm": 12.0, "yMm": 46.0, "widthMm": 216.0, "heightMm": 52.0,
      "dataset": "items",
      "showHeader": false,
      "rowHeightMm": 6.5,
      "maxRowsPerPage": 8,
      "padBlankRows": false,
      "overflowBehavior": "paginate",
      "columns": [
        { "widthMm": 68, "value": "${name}", "style": { "fontSize": 8.5 } },
        { "widthMm": 32, "value": "${spec}", "style": { "fontSize": 8.5 } },
        { "widthMm": 16, "value": "${unit}", "style": { "align": "center" } },
        { "widthMm": 24, "value": "${qty}", "style": { "align": "right" } },
        { "widthMm": 32, "value": "${price}", "style": { "align": "right", "format": "#,##0.00" } },
        { "widthMm": 44, "value": "${amount}", "style": { "align": "right", "format": "#,##0.00" } }
      ]
    },
    {
      "id": "el_qr",
      "kind": "qrcode",
      "xMm": 14.0, "yMm": 10.0, "widthMm": 22.0, "heightMm": 22.0,
      "value": "${invoice.verifyUrl}",
      "repeatOnEveryPage": true
    },
    {
      "id": "el_seal",
      "kind": "image",
      "xMm": 168.0, "yMm": 104.0, "widthMm": 38.0, "heightMm": 38.0,
      "assetId": "ast_company_seal_png",
      "opacity": 0.85,
      "zIndex": 20
    }
  ]
}
```

### 4.1 Form 元素类型全集
* `text`：单行/多行插值文本（支持 `shrinkToFit`、`rotation`、`visibleWhen`）。
* `line`：水平/垂直/任意角度线段（`lineWidthMm`、`lineStyle: solid|dashed`）。
* `rect`：矩形/圆角边框框体（`borderRadiusMm`、`fillColor`、`strokeColor`）。
* `barcode`：一维条码（`code128`/`ean13`/`code39`，支持旋转 `0/90/180/270`）。
* `qrcode`：二维条码（矢量方块绘制）。
* `image`：Logo、扫描签名、透明背景红章（支持 `opacity` 与 `zIndex` 叠印在文字上方）。
* `table`：**内联明细表区域**（套打发票/送货单最核心能力！）：
  * `overflowBehavior: "paginate"`：当明细条数超过 `maxRowsPerPage` 时自动翻页，页面中标记 `repeatOnEveryPage: true`（默认 true）的抬头/页脚元素自动复用到下一页，实现多页续打！
  * `overflowBehavior: "grow"`：用于 80mm 热敏小票（`continuous: true`），表格向下无限撑开，并将位于其下方的元素（总计、二维码、谢谢惠顾）自动按实际增量 `deltaY` 下移！

---

## 5. 校验规则与归一化（`pkg/schema.Validate`）

校验失败统一返回 `inkgrid.schema.validation_failed` 及精确 JSON Path 列表（供前端高亮和 AI 自修复使用）：
1. `schemaVersion` 必须为 `"1.0"`；`mode` 必为 `"grid"` 或 `"form"`，且对应字段非空。
2. `pageSetup` 宽高必须 `> 10 mm` 且 `<= 2000 mm`；边距之和不得超过纸张宽高。
3. Grid 模式下：单元格不可越界（`row + rowSpan <= len(rows)`），合并区域不可重叠；单元格引用（`leftParent`/`topParent`）必须指向合法模板坐标且不得存在循环引用（由 D02 复核）。
4. Form 模式下：所有元素 `id` 唯一；`table` 列宽之和告警提示但不阻断；`zIndex` 合法排序。
5. 所有内联表达式做静态词法与语法预检（不执行求值），提前暴露拼写错误。
