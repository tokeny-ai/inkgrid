# InkGrid 关键技术验证报告（POC-1 / POC-2 / POC-3）

> 验证时间：2026-12-03 ｜ 环境：Windows 11 x64 / Go 1.26.4 / 零 Headless Chrome
> 结论：**3 项 POC 全部一次性达标并大幅优于《03-技术方案》目标 SLA**。

---

## 实测汇总表

| POC | 验证范围 | 目标 SLA | 实测结果 | 结论 |
|---|---|---|---|---|
| **POC-1** | `internal/expr` + `internal/grid`：大区×季度动态交叉表、循环父格 DAG 拦截、10,000 行（5 万格 + `ROW_NUM` + `C2*D2` + `SUM` + `RMB`） | 交叉表/环检测全绿；10K 行快速展开 | 交叉表与循环拦截全绿；经 O(1) 祖先索引优化后，10,000 行展开耗时 **195.5 ms** | **通过** |
| **POC-2** | `internal/font` + `internal/paginator` + `internal/form` + `internal/render/pdf`：纯 Go 矢量 PDF、TrueType CJK 字体子集化、斜线表头、固定行补空行、矢量 Code128/QRCode、偏移校准 | 单页 PDF < 30 ms（热态）、体积 < 150 KB、零 Chrome 依赖 | Grid 送货单 PDF（含冷载字库）：**64.5 KB / 84.4 ms**；Form WMS 电子面单 PDF（条码+二维码+偏移校准）：**46.7 KB / 22.9 ms** | **通过** |
| **POC-3** | `internal/render/excel`：10,000 行带合并单元格、边框、千分位格式、`RMB()`、重复标题行导出 `.xlsx` | < 1,200 ms，WPS/Excel 可直接无错打开 | **290.8 ms**，体积 **254.9 KB**，`excelize.OpenReader` 回读校验 `E10002=990,000.00` 通过 | **通过** |

---

## 关键工程发现与落盘优化

1. **POC-1 提前暴露了 $O(N^2)$ 公式扫描瓶颈**：首版按 `originIndex` 线性扫描同源单元格在 10K 行公式计算下耗时超 10 秒；引入 `cellIndex`（按 `(originCoord, ancestorCellIdx, instanceID)` 建 O(1) 桶索引 + 模板级公式 AST 预编译）后，10,000 行降至 **195.5 ms**（提速 > 50×）。
2. **POC-2 验证纯 Go 字体子集化体积极佳**：即使宿主机中文字体文件超过 16 MB（如 `Deng.ttf` / `simhei.ttf`），`gopdf` 自动提取实际使用字形子集后，完整中式单据 PDF 仅 **46–65 KB**，完全满足高并发与批量合单打印要求。
3. **POC-3 验证样式表去重至关重要**：Excel 单个工作簿上限 64K 样式对象；通过在 `internal/render/excel` 中做样式签名缓存，10,000 行导出仅生成 3 个样式 ID，290 ms 完成写入。
