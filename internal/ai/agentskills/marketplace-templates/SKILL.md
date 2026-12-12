---
name: marketplace-templates
description: Starting from one of the 39 built-in industry templates (发票/送货单/凭证/面单/小票/报表/证书/处方/成绩单…) — searching the marketplace, choosing, adapting fields/data/paper with template_write, and what to strip. Load when the user asks for a common business document, wants "a template like…", or a fast professional start.
---

# Marketplace templates

The marketplace holds tested, rendered industry templates. Starting from one is faster and looks more
professional than a blank page when the request matches a common document. Do not use one when the user
describes a specific layout, attaches a photo to reproduce, or asks to change the current template.

## Find

`marketplace_search {query?, mode?: "grid"|"form", industry?}` → `{count, templates:[{id, name, industry, mode,
paper, description, tags}], industries}`. Query matches name, description, industry and tags (Chinese keywords
work best: 送货单, 凭证, 面单, 小票, 对账单, 交叉, 红章, 补空行). Industries: 财务票据, 进销存供应链, 物流标签,
制造MES, 经营分析, 人力行政, 医疗HIS, 零售电商, 合同公文, 教育教务.

Catalogue at a glance (`id` — what it demonstrates):

| area | templates |
|---|---|
| 财务 | `mkt_voucher` 记账凭证 (固定行) · `mkt_vat_invoice` 增值税发票套打 (form) · `mkt_cash_receipt` 三联收据+红章 (form) · `mkt_balance` 资产负债表 (双数据集并排) · `mkt_income_stmt` 利润表+趋势图 · `mkt_expense_claim` 报销单 (补空行) |
| 进销存 | `mkt_delivery` 送货单 (固定行/页小计/大写/条码) · `mkt_stock_in` 入库单 · `mkt_quotation` 报价单 · `mkt_material_issue` 领料单 · `mkt_stocktake_diff` 盘点差异 · `mkt_statement` 对账单 |
| 物流/标签 | `mkt_waybill` 面单 100×150 · `mkt_wms_label` 批次标签 · `mkt_asset_tag` 资产铭牌 70×40 · `mkt_packing_list` 装箱单 · `mkt_cold_chain` 冷链交接单 |
| 制造 | `mkt_mes_card` 工序流转卡 · `mkt_qc_cert` 合格证 · `mkt_bom_cost` BOM 成本占比 · `mkt_eam_check` 点检表 |
| 分析 | `mkt_crosstab` 交叉表+斜线表头 · `mkt_revenue_trend` 营收折线图 · `mkt_ar_aging` 账龄分析 · `mkt_attendance_chart` 考勤+柱状图 |
| 人事/公文 | `mkt_payslip` 薪酬表 (水印/脱敏) · `mkt_hr_offer` Offer · `mkt_hr_cert` 在职收入证明 · `mkt_contract_seal` 合同签署页 · `mkt_redhead_doc` 红头公文 · `mkt_award_cert` 证书 |
| 医疗/零售/教育 | `mkt_hospital_lab` 检验单 (异常高亮) · `mkt_his_rx` 处方笺 · `mkt_his_daily_bill` 一日清单 · `mkt_receipt_80` 80 小票 · `mkt_pos_58` 58 小票 · `mkt_rma_return` 退换货单 · `mkt_edu_transcript` 成绩单 · `mkt_exam_card` 准考证 |

## Adapt

1. `marketplace_get {id}` → `{template}` (full `.ig.json`, raw coordinates: grid `row`/`col` 0-based). Embedded
   images (seals, logos, scans) appear as `"embedded:N"`.
2. Change it to the user's needs **before** writing: name, company/wording, paper, datasets (bind the user's
   datasource with `type:"sql"` + `query`, keep realistic `sampleData` matching the new field names), fields in
   cells/elements, columns added/removed, parameters.
3. Images: keep `"embedded:N"` exactly as written to keep a demo seal/logo, replace it with `"attachment:N"` when
   the user supplied their own, or remove the element. Also strip demo watermarks and demo QR URLs
   (`example.com`, `inkgrid.dev`).
4. `template_write {template, stepLabel:"基于「…」模板改造"}`, then `template_check` and fix (skill `template-review`).
5. Further edits go through `template_edit` ops.

Renaming dataset fields means touching every binding, `${ds.field}` and table column that uses them — run
`scripts/audit-bindings.js` of skill `datasource-sql` afterwards.

## Learn from them

Marketplace templates are working examples of engine features (fixed rows, page sums, side-by-side datasets,
charts, watermarks, form tables). When unsure how to express something, `marketplace_get` a template that has
the tag and copy the pattern, not the content.
