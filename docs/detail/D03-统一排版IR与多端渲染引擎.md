# D03 · 统一排版 IR 与多端渲染引擎 详细设计

> 版本：v1.0
> 所属模块：`pkg/layout`、`internal/font`、`internal/paginator`、`internal/form`、`internal/render/{pdf,excel,svg}`
> 依据：《02-系统设计》§4.3、R1、R2；《03-技术方案》§3、§4.2、§5、POC-2、POC-3
> 跨文档契约：本文定义的 `LayoutDocument` 是 Web 预览、Pure-Go 矢量 PDF、SVG 与本地静默打印的唯一排版真源。

---

## 1. 统一排版中间表示（`pkg/layout.LayoutDocument`）

所有几何属性均为**物理毫米（`mm`）**，页面原点在左上角 `(0, 0)`：

```go
type LayoutDocument struct {
    SchemaVersion string       `json:"schemaVersion"`
    Title         string       `json:"title"`
    Pages         []LayoutPage `json:"pages"`
    FontsUsed     []string     `json:"fontsUsed"`
    Stats         RenderStats  `json:"stats"` // 耗时 ms、总页数、展开行数
}

type LayoutPage struct {
    PageNumber   int          `json:"pageNumber"` // 1-indexed
    TotalPages   int          `json:"totalPages"`
    WidthMm      float64      `json:"widthMm"`
    HeightMm     float64      `json:"heightMm"`
    Background   *PageBg      `json:"background,omitempty"` // 套打底图（含 printBackground 标记）
    Watermark    *WatermarkOp `json:"watermark,omitempty"`
    Ops          []DrawOp     `json:"ops"` // 按 zIndex 稳定排序的扁平绘图指令流
}
```

### 1.1 绘制指令全集（`DrawOp`）
| `kind` | 字段要点 | 渲染语义 |
|---|---|---|
| `rect` | `x, y, w, h, fillColor, strokeColor, strokeWidth, lineStyle, radius` | 单元格背景色、矩形边框 |
| `line` | `x1, y1, x2, y2, color, width, lineStyle` | 表格线（合并相邻重复边防粗细不均）、斜线表头斜线、分隔线 |
| `text` | `x, y, w, h, fontFamily, fontSizePt, bold, italic, underline, color, align, valign, rotation, lines []TextLine` | **`lines` 已由后端字宽引擎精确断行**，每行含 `text, offsetX, offsetY, widthMm`；前端与 PDF 仅需原样绘制！ |
| `image` | `x, y, w, h, assetId, dataUri, opacity, fit` | Logo、签名、透明红章 |
| `barcode` | `x, y, w, h, format, content, showText, rotation` | PDF/SVG 直接按条码模块矩阵绘制纯矢量黑条，绝不走位图缩放 |
| `qrcode` | `x, y, w, h, content, ecLevel` | 纯矢量方块绘制 |
| `svg` | `x, y, w, h, svgData` | 内嵌轻量矢量统计图 |

---

## 2. 精确字体度量与 CJK 断行引擎（`internal/font`）

1. **内置字体管理**：
   * `cmd/inkgrid` 编译时通过 `go:embed` 内置开源可商用字体（如 `NotoSansSC-Regular.ttf` / `NotoSansSC-Bold.ttf` 或精简子集兼容包），并支持在启动时加载 `data/fonts/*.ttf` 与资产库中的企业自定义 TTF 字体。
   * 对外暴露 `GET /api/v1/fonts/{fontName}.ttf`（带强缓存头 `Cache-Control: immutable`），让前端浏览器加载**与后端字节级完全一致**的字体文件！
2. **精确字宽测量**：
   * 使用 `golang.org/x/image/font/sfnt` 解析 TTF 的 `hmtx` 表与 `unitsPerEm`，缓存每个 `(fontFamily, rune) -> advanceWidthUnit`。
   * 字符物理宽度（`mm`）：
     $$\text{widthMm}(r) = \frac{\text{advance}(r)}{\text{unitsPerEm}} \times \text{fontSizePt} \times \frac{25.4}{72}$$
3. **中英文混排断行规则**：
   * 按显式 `\n` 分段；英文单词优先在空格/连字符处折行，超长单词强制按字符折行。
   * **中文标点避头尾**：禁止 `，。！？；：、）》】”’` 出现在行首；禁止 `（《【“` 出现在行尾。
   * **ShrinkToFit（套打自动缩字）**：当元素开启 `shrinkToFit: true` 且单行/多行溢出盒子时，二分查找最大可容纳字号（步长 `0.5pt`，下限 `5pt`），保证增值税发票长公司名永不被截断！

---

## 3. 中式分页引擎（`internal/paginator`）

输入：`ExpandedSheet` + `PageSetup`；输出：`[]LayoutPage`。

### 3.1 行高重算（AutoHeight）
对标记 `autoHeight: true` 的行，遍历该行所有跨度为 1 的单元格，根据其列宽减去左右 `padding` 运行断行引擎得到行数 $L$，计算所需高度：
$$h_{\text{req}} = L \times (\text{fontSizePt} \times \frac{25.4}{72} \times \text{lineHeight}) + \text{padTop} + \text{padBottom}$$
取行内最大值与模板默认行高的较大者作为最终行高。跨行合并单元格（`rowSpan > 1`）若总高不足，将差额补充到其覆盖的最后一行。

### 3.2 纵向分页算法（核心中式特性）
可用内容高度 $H_{\text{body}} = \text{pageHeight} - \text{marginTop} - \text{marginBottom}$。
每页预留空间：
* 首页预留：`reportHeader` + `pageHeader` + `pageFooter`
* 中间页预留：`pageHeader` + `pageFooter`
* 末页预留：`pageHeader` + `pageFooter` + `reportFooter`

**两种明细分页策略**：
1. **自动高度流式分页**（`fixedDetailRowsPerPage == 0`）：累加明细行高直至超出当页剩余高度即切页；若跨行合并单元格被分页线切断，自动拆分为上下两段并在下一页重绘顶部边框与重复文本（可配 `repeatSplitMergeText`）。
2. **固定行数分页 + 自动补空行**（`fixedDetailRowsPerPage = N > 0`，三联单/入库单刚需！）：
   * 每页严格放入最多 $N$ 条 `detail` 行（同时校验物理高度不溢出）。
   * 若最后一页实际明细行数 $m < N$ 且 `padBlankRows == true`：自动克隆 `blankRowTemplateRow` 的边框、列宽与行高，生成 $N - m$ 条空白行填满，使 `pageFooter` 与 `reportFooter` 永远锁定在同一物理 Y 坐标！

### 3.3 横向超宽分页（Horizontal Tiling）
当展开后表格总宽度超过纸张可用宽度 $W_{\text{body}}$ 时：
* 保留最左侧 `repeatHorizontalHeaderCols` 列（如商品名称列）作为每页左标题；
* 将剩余列切分为多个水平切片 $S_1, S_2, \dots, S_k$，按“先纵后横”顺序生成完整页面序列。

### 3.4 延迟页级表达式回填（第二遍扫描）
全部物理页切分完毕后，总页数 `TotalPages` 与每页包含的明细行范围均已确定：
* 回填每页中的 `PAGE_NUM()`、`TOTAL_PAGES()`；
* 计算每页的 `PAGE_SUM(F3)`（仅累加落在本页内的 `F3` 实例值）；
* 计算连续累计的 **`BROUGHT_FORWARD(F3)`（承前页：第 1 页至当前页-1 累计）** 与 **`CARRY_FORWARD(F3)`（过次页：第 1 页至当前页累计）**；
* 对更新后的单元格重新运行一次字宽断行并写入 `LayoutPage.Ops`。

### 3.5 Form 套打模式排版与续打（`internal/form`）
* 普通绝对定位元素直接按 `(xMm + offsetX, yMm + offsetY)` 转为 `DrawOp`。
* 存在 `kind == "table"` 内联子表时：
  * `overflowBehavior == "paginate"`：按 `maxRowsPerPage` 将数据集切片为 $P$ 页，每页绘制所有 `repeatOnEveryPage != false` 的单据外壳元素 + 当前页子表行，并支持页码与本页小计。
  * `overflowBehavior == "grow"`（热敏小票）：动态计算子表展开后的增量 $\Delta y$，将所有原始 `yMm >= table.yMm + table.heightMm` 的元素整体下移 $\Delta y$，页面总高度自动设为 `maxBottomY + marginBottom`。

---

## 4. 斜线表头矢量绘制规范

对于 `kind == "diagonal"` 单元格 `(x, y, w, h)`：
* **2 标题** `["行维度", "列维度"]`：
  * 从左上 `(x, y)` 到右下 `(x+w, y+h)` 绘制 1 条斜线；
  * 标题 1 定位在左下三角重心附近（左对齐靠下）；标题 2 定位在右上三角重心附近（右对齐靠上）。
* **3 标题** `["行维度", "中间项", "列维度"]`：
  * 从左上 `(x, y)` 分别向底边中点 `(x+w*0.5, y+h)` 和右边中点 `(x+w, y+h*0.5)` 绘制 2 条斜线；
  * 3 个标题分别精确定位在左下、右下、右上三个扇区。
* 生成的指令为标准 `line` + `text` `DrawOp`，因此 Web 预览、PDF、SVG 自动 100% 矢量一致！

---

## 5. 多端渲染器实现要点

### 5.1 Pure-Go 矢量 PDF 渲染器（`internal/render/pdf`）
* **底层库**：`github.com/signintech/gopdf`（支持 UTF-8 TrueType 子集嵌入与精确 `pt` 坐标）。
* **逐指令映射**：
  * `rect` / `line`：通过 `SetLineWidth`、`SetStrokeColor`、`SetFillColor`、`Line`、`Rectangle` 绘制（支持虚线 `SetLineType("dashed")`）；
  * `text`：直接遍历 `op.Lines`，按每行精确 `(x + line.OffsetX, y + line.OffsetY)` 输出（不依赖 PDF 库自带自动折行，杜绝排版差异！）；
  * `barcode` / `qrcode`：调用 `boombuler/barcode` 获取布尔位图矩阵，逐条合并相邻黑色像素块为矢量 `Rectangle` 填充——**无论放大 1000% 都是锐利矢量边缘，扫码枪 100% 秒扫！**
  * `image`：解码 PNG/JPEG（保留 Alpha 透明通道用于红章叠印），写入 PDF Image XObject；
  * `background`：仅当 `bg.PrintBackground == true` 时才写入 PDF（套打默认 `false`，彻底实现“屏幕看底图对齐、打印隐藏底图只打字”！）。
* **批量合单打印**：`RenderBatchPDF(tpl, []DataContext)` 复用同一个 `gopdf.GoPdf` 实例与字体对象，将 100 份单据合并到 1 个 PDF 中且只嵌入 1 份字体子集，极速且超小体积！

### 5.2 Native Excel 渲染器（`internal/render/excel`）
* 直接消费 `ExpandedSheet`（而非分页后的碎裂坐标），使用 `github.com/xuri/excelize/v2`：
  * 1:1 映射列宽（`mm → Excel 字符宽`）与行高（`mm → pt`）；
  * 调用 `MergeCell` 还原全部动态合并单元格；
  * 映射边框、字体、背景色、对齐、自动换行及数字格式（`#,##0.00`、`0.0%`）；
  * 自动写入数值类型为纯数字（而非字符串），方便财务人员导出后继续在 Excel 里拉公式；
  * 自动将 `pageHeader` 区域设为 Excel 打印重复标题行（`PrintTitles`），将 `pageSetup` 写入 Excel 打印纸张与页边距！
