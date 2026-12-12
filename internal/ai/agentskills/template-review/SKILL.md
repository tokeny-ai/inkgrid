---
name: template-review
description: Reading template_check reports (score, findings by code, refs) and template_preview page images, deciding what to fix first and how, finishing honestly. Load when a check reports problems you cannot resolve at a glance, when reviewing a template the user asks to improve, or before reporting a finished template.
---

# Template review

## The check report

Every `template_write` / `template_edit` returns `check`; `template_check {params?, page?}` checks without
changing anything (SQL datasets are queried, ≤ 200 rows; otherwise sample data, see `datasetNote`).

- `valid` — the template validates and renders. **An edit that would make a valid template unrenderable is
  refused** and the working template stays unchanged; read the attached report and retry.
- `passed` — valid and no error/warning findings. `score` = 100 − 30 per error − 8 per warning.
- `pages`, `pageWidthMm`, `printableWidthMm`, `contentWidthMm` (grid sum of column widths), `expandedRows/Cols`.
- `findings[]`: `severity`, `code`, Chinese `message` with the numbers you need, `refs` (A1 cells or element ids).
- `template_check {"page":2}` adds `pageText`: every text printed on page 2 with its box in mm — the way to
  verify values, page sums and wrapping without vision.

Fix order: errors → warnings that change what prints (missing data, overflow, page width) → cosmetic warnings → info.
Codes and their usual fixes: `references/finding-codes.md`.

## Fix efficiently

- Group fixes into one `template_edit` (ops apply together, all or none).
- Text that does not fit is first shrunk by the engine (`text.shrunk`: warning below 75% of the designed size,
  info above) and only cut with “…” when even 6pt fails (`text.overflow`: content lost — always fix). Widen the
  column (`setCols`, taking width from a column with slack) or rerun `scripts/fit-columns.js` of skill
  `grid-report` for a whole-sheet fit; long text in detail rows: `autoHeight`.
- Do not hide problems: never shrink fonts below 7pt, never delete requested content, and set `shrinkToFit`
  only on single-line names/addresses where slight shrinking is acceptable, not everywhere to silence `text.shrunk`.
- One or two repair rounds. When the same finding survives a fix, re-read the message numbers, change approach
  (landscape, bigger paper, fewer columns) or tell the user what remains and why.
- Info findings (unused dataset) are optional.

`scripts/triage.js` (`run_script {"skill":"template-review","script":"scripts/triage.js"}`) runs the check and returns
findings grouped by code with counts, refs, the fix order and a suggested lever per group.

## Review a page image (vision models)

`template_preview {page}` renders the page as the user will print it. Look at it once after the template is
complete, and after layout fixes. Review like a reader holding the paper:

1. Page: content within margins, sensible use of the width, nothing cut at the right or bottom edge, page count
   plausible for the data.
2. Header: title centred and prominent, query conditions/dates filled in (no empty `：`), page numbers.
3. Table: header row aligned with data columns; numbers right-aligned with consistent decimals and thousands
   separators; text left; no `#ERR`, `${`, `#REF!`, `NaN` or raw `2026-02-28 00:00:00`.
4. Grouping: groups merged and in a sensible order; subtotal rows after each group; totals correct against a
   mental sum of 2-3 rows.
5. Text: no clipped/overlapping text, no wrapped headers that look broken, no tiny shrunk fonts.
6. Form/套打: each value inside its printed box, aligned with the background scan; codes not clipped.
7. Chinese conventions requested (人民币大写, 承前过次, 补空行, 斜线表头, 红章) are actually visible.

Without vision: `template_check {"page":1}` and read `pageText` the same way.

## Finish

Run `template_check` after the last change. Report in 1-3 sentences in the user's language: what the template
does, data source, paper, and anything left open (e.g. "已生成 A4 横向区域销售交叉表：区域→城市分组、季度动态列、
小计与人民币大写；数据来自 ERP 订单库。"). Never call a template finished while errors remain; name warnings you
chose to keep and why.
