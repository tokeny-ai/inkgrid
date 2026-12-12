---
name: chinese-report-features
description: Chinese report conventions and how to build each in InkGrid — 固定行/补空行, 承前页/过次页, 本页小计/分页合计, 人民币大写, 金额分栏, 斜线表头, 红章/电子印章, 条件高亮, 千分位/日期格式, 每组分页, 水印, 页码, 脱敏, 联次. Load whenever a request mentions any of these.
---

# Chinese report features

Each recipe below is tested against the real engine. Grid recipes need skill `grid-report` concepts
(A1 refs, bands, parents); form equivalents are noted.

## 固定行 + 补空行 (fixed rows per page, padded)

```json
"pagination": { "fixedDetailRowsPerPage": 5, "padBlankRows": true, "blankRowTemplateRow": 4 }
```
- Every page holds at most 5 detail rows; pages with fewer get bordered blank rows copying the styles of
  `blankRowTemplateRow` (raw JSON: **0-based** row index of the detail row; `setPagination` takes the 1-based
  row `"5"`). Omitted → the first detail row with an expanding cell.
- Blank rows are added only together with `fixedDetailRowsPerPage` and only as many as fit the page.
- Size the page so fixed rows + headers + footers fit: rows × height ≤ printable height − header/footer bands.
- Form mode: inline table `maxRowsPerPage` + `padBlankRows: true`.

## 承前页 / 过次页 / 本页小计 (page carry totals)

Grid only. Page functions take a **bare A1 ref of a detail cell** and are evaluated after pagination:

| function | value |
|---|---|
| `PAGE_SUM(G4)` | sum of G4 instances on this page (本页小计) |
| `PAGE_COUNT(G4)` | non-empty G4 instances on this page |
| `BROUGHT_FORWARD(G4)` | sum on all previous pages (承前页) |
| `CARRY_FORWARD(G4)` | sum up to and including this page (过次页 / 累计) |
| `PAGE_NUM()`, `TOTAL_PAGES()` | page numbers |

Put 承前 in a `pageHeader` row and 过次 in a `pageFooter` row, hidden where they do not apply:
```json
{"row":3,"col":0,"colSpan":3,"kind":"text","value":"${PAGE_NUM() > 1 ? '承前页' : ''}"},
{"row":3,"col":3,"kind":"formula","formula":"=IF(PAGE_NUM() > 1, BROUGHT_FORWARD(D5))","styleRef":"money"},
{"row":5,"col":0,"colSpan":3,"kind":"text","value":"${PAGE_NUM() < TOTAL_PAGES() ? '过次页' : ''}"},
{"row":5,"col":3,"kind":"formula","formula":"=IF(PAGE_NUM() < TOTAL_PAGES(), CARRY_FORWARD(D5))","styleRef":"money"}
```
Amounts print with the cell's `style.format` in formula cells and in text cells that are exactly one `${…}`
(`"${PAGE_SUM(D5)}"`); text that mixes words and `${…}` is not formatted — use `FORMAT_NUM` inside it.
The grand total goes in a `reportFooter` row (`=SUM(D5)`), which prints once after the last detail row.
Form mode has no page sums: its inline table cannot be totalled per page (whole-dataset totals work, see below).

## 每组/每单另起一页

`pagination.pageBreakAfterGroupCell: "B4"` (an `expand:"down"` cell): a new page starts whenever its instance
changes — one department, one voucher, one customer statement per page. Combine with fixed rows for 单据.

## 人民币大写

`RMB(x)` → 《支付结算办法》 uppercase: `RMB(76950.5)` = 柒万陆仟玖佰伍拾元伍角整, `RMB(100000.07)` =
壹拾万元零柒分, `RMB(-0.5)` = 负伍角整, `RMB(0)` = 零元整; rounds to 分. Strings with digits work (`RMB(doc.total)`).
- Grid: `="合计人民币（大写）：" + RMB(SUM(G4))` in a formula cell (report footer).
- Form: `"value": "价税合计（大写）：${RMB(SUM(items.amount))}"` — inside an aggregate `items.amount` is the whole
  column, so the detail dataset totals itself (or use a header field such as `doc.total`).
- Pair with 小写: `¥${FORMAT_NUM(SUM(items.amount), '#,##0.00')}` or a cell with format `¥#,##0.00`.

## 金额分栏 (亿千百十万千百十元角分 digit boxes)

One narrow column per digit; digit k (0-based from the left of 11 positions) of amount cell D5:
`=SUBSTR(LPAD(ROUND(D5 * 100, 0), 11, ' '), k, 1)` → spaces for leading positions. Put `¥` in the column left
of the first digit with `=IF(D5 > 0, '¥')` if required. Columns ≈ 4mm, centred, thin borders.

## 斜线表头

`kind:"diagonal"` with 2 titles `[行维度, 列维度]` or 3 titles `[行维度, 指标, 列维度]`; see skill `cross-tab`.
Header row ≥ 12mm. Works in any grid row, not only cross-tabs (e.g. 考勤表 “部门/统计/指标”).

## 红章 / 电子印章

A real seal is an image (transparent PNG):
- the user attached the seal image: `"dataUri": "attachment:1"` (N = order of the user's images);
- a seal already in the template or a marketplace template (`marketplace_search {"query":"红章"}`): tool output
  shows its image as `"embedded:N"` — keep that string unchanged (or copy it into your template) to keep the seal;
- a seal already in the workspace: `"assetId": "<id>"` (ask the user for it); in form mode the user can also add
  a generated 电子红章 from the form designer's element palette after you finish.
Marketplace seals are generic demo seals; for a legally used document ask for the company's own seal image.
Form mode (preferred: the seal may overlap text): `{"id":"seal","kind":"image","xMm":150,"yMm":110,"widthMm":40,"heightMm":40,"dataUri":"attachment:1","opacity":0.85,"zIndex":30}` over the 盖章 position.
Grid mode: an image cell over a merged area of the signature rows, `"image":{"dataUri":"attachment:1","fit":"contain","opacity":0.85}`.
Never fabricate a seal image; without one, draw a placeholder only if asked (form: `rect` with
`borderRadiusMm` = half its size, `strokeColor:"#D7262E"`, `lineWidthMm:0.8`, plus red text "（盖章处）").

## 条件高亮

Grid cells: `"conditionalStyles":[{"when":"value < 0","style":{"color":"#DC2626"}}, …]`. `value` = this cell's
value; other cells in scope (`G4 < F4`), parameters and `ROW_NUM()` are available. Every matching rule is
applied in order (later wins on conflicts); `style` may switch `format`, `bgColor`, `bold`.
- 负数标红: `value < 0` · 超预算: `value > budget` (parameter) · 隔行底色: `ROW_NUM() % 2 == 0` with `bgColor`
- 偏高↑/偏低↓ (检验单): a formula cell `=IF(E4 > G4, '↑', IF(E4 < F4, '↓', ''))` plus conditional colours.
Form mode has no conditional styles: use two elements with opposite `visibleWhen`.

## 千分位 / 数字 / 日期格式 (`style.format`)

| format | 1234567.891 → | notes |
|---|---|---|
| `#,##0.00` | 1,234,567.89 | 千分位两位小数 (money) |
| `¥#,##0.00` | ¥1,234,567.89 | negative prints `-¥1,234.57` |
| `#,##0` | 1,234,568 | quantities |
| `0.0%` | value 0.1234 → 12.3% | multiplies by 100 |
| `YYYY年MM月DD日` | 2026年12月03日 | `MM` month, `mm` minute, `HH:mm:ss` |

Formats apply to field and formula values (grid) and to whole text elements/table columns (form). Inside `${}`
text use `FORMAT_NUM(x, '#,##0.00')` and `FORMAT_DATE(d, 'YYYY-MM-DD')`. Raw dates print as `2026-02-28 00:00:00`.

## 页码 · 水印 · 脱敏 · 联次 · 合并同值

- 页码: `第 ${PAGE_NUM()} / ${TOTAL_PAGES()} 页` in a pageFooter/pageHeader text cell or a form text element.
- 水印: `"pageSetup":{"watermark":{"enabled":true,"text":"内部资料 严禁外传","fontSize":28,"color":"#94A3B8","opacity":0.18,"angle":-30}}`.
- 脱敏: `MASK_PHONE(phone)` → 139****6621, `MASK_ID(idNo)` → 310115********1234.
- 联次 (三联单): physical multi-part paper prints every copy at once; add a small note "① 白联：存根 ② 红联：客户 ③ 黄联：财务".
- 相同值合并: `mergeSameValue: true` on a list column (within its parent group).
- 字体: `fontFamily` `NotoSansSC` (default), `SimHei` (黑体), `FangSong` (仿宋, 公文), `KaiTi` (楷体) when installed on the server.

## Example

`references/examples/voucher-fixed-rows.ig.json`: 记账凭证 on 针式二等分 paper, 5 fixed rows padded, 承前页 /
过次页 rows, page numbers in the header, 合计 with 人民币大写 and signatures. 9 sample entries → 2 pages.
