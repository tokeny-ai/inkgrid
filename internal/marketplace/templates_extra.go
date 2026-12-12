package marketplace

import (
	"github.com/tokeny-ai/inkgrid/internal/seed"
	"github.com/tokeny-ai/inkgrid/pkg/schema"
)

func buildFinanceAndSupplyTemplates() []MarketItem {
	_, sealURI := seed.GenerateRedSealPNG(240)
	return []MarketItem{
		// 13. 利润表（损益表 + 对比柱状图）
		{
			ID: "mkt_income_stmt", Name: "月度利润表（会企02表）", Category: "财务票据",
			Description: "会企 02 表标准利润表，自动计算环比增幅与红绿条件标色，底部附核心损益对比柱状图",
			Tags: []string{"财务三大表", "统计图表", "条件高亮"}, Featured: true,
			Template: makeStandardGrid(
				"月度利润表（会企02表）", "标准企业利润表与损益对比图", schema.PaperA4, 210, 297, "portrait",
				"利 润 表（2026 年 11 月）", "编制单位：墨格科技集团", "会企02表   单位：人民币元", "pnl",
				[]map[string]any{
					{"line": "1", "item": "一、营业总收入", "cur": "18650000.00", "prev": "16200000.00", "growth": "0.151"},
					{"line": "2", "item": "减：营业成本", "cur": "7420000.00", "prev": "6850000.00", "growth": "0.083"},
					{"line": "3", "item": "减：研发费用", "cur": "3850000.00", "prev": "3400000.00", "growth": "0.132"},
					{"line": "4", "item": "减：销售与管理费用", "cur": "2940000.00", "prev": "3120000.00", "growth": "-0.058"},
					{"line": "5", "item": "二、营业利润", "cur": "4440000.00", "prev": "2830000.00", "growth": "0.569"},
					{"line": "6", "item": "三、净利润（归母）", "cur": "3892000.00", "prev": "2465000.00", "growth": "0.579"},
				},
				[]colSpec{
					{title: "行次", field: "line", widthMm: 14, align: "center"},
					{title: "报表项目", field: "item", widthMm: 66},
					{title: "本期金额", field: "cur", widthMm: 40, align: "right", format: "#,##0.00"},
					{title: "上期金额", field: "prev", widthMm: 40, align: "right", format: "#,##0.00"},
					{
						title: "环比增减", field: "growth", widthMm: 30, align: "right", format: "0.0%",
						cond: []schema.ConditionalStyle{
							{When: "value < 0", Style: schema.Style{Color: "#DC2626", Bold: bPtr(true)}},
							{When: "value >= 0.2", Style: schema.Style{Color: "#15803D", Bold: bPtr(true)}},
						},
					},
				},
				-1, false, 0, "", "", "单位负责人：林知远      主管会计：周敏      制表人：王思琪",
				&schema.ChartSpec{Type: "bar", Dataset: "pnl", LabelField: "item", ValueField: "cur", Title: "本期损益核心指标对比"},
			),
		},

		// 14. 费用报销单（补空行 + 人民币大写 + 多级签批）
		{
			ID: "mkt_expense_claim", Name: "企业差旅与费用报销单（补空行）", Category: "财务票据",
			Description: "210×140mm 标准财务报销单，固定 6 行明细自动补空行、附发票张数与金额大写",
			Tags: []string{"补空行", "人民币大写", "财务审批"}, Featured: true,
			Template: makeStandardGrid(
				"费用报销单", "固定 6 行补空行财务报销单", schema.PaperCustom, 210, 140, "portrait",
				"墨格科技 · 差旅及费用报销单", "日期：2026-12-03   附单据：5 张", "报销人：陈明（研发中心）   单号：BX-20261203-018", "expenses",
				[]map[string]any{
					{"date": "2026-11-28", "cat": "交通费", "desc": "上海虹桥-北京南 高铁二等座（客户交付）", "docs": 1, "amount": "662.00"},
					{"date": "2026-11-29", "cat": "住宿费", "desc": "北京中关村全季酒店 2 晚（含早）", "docs": 1, "amount": "1180.00"},
					{"date": "2026-11-30", "cat": "业务招待", "desc": "华北客户项目评审工作餐", "docs": 2, "amount": "548.50"},
					{"date": "2026-11-30", "cat": "市内交通", "desc": "机场及客户现场网约车", "docs": 1, "amount": "165.00"},
				},
				[]colSpec{
					{title: "序号", widthMm: 12, align: "center", formula: "=ROW_NUM()"},
					{title: "发生日期", field: "date", widthMm: 26, align: "center"},
					{title: "费用科目", field: "cat", widthMm: 26, align: "center"},
					{title: "费用事由及明细说明", field: "desc", widthMm: 78},
					{title: "票据数", field: "docs", widthMm: 16, align: "center"},
					{title: "报销金额", field: "amount", widthMm: 32, align: "right", format: "#,##0.00"},
				},
				5, true, 6, "", "", "部门主管：________    财务审核：________    总经理审批：________    领款人签字：________", nil,
			),
		},

		// 15. 现金收款收据（套打三联单 + 财务专用红章）
		{
			ID: "mkt_cash_receipt", Name: "三联收款收据（带财务红章套打）", Category: "财务票据",
			Description: "210×93mm 针式三等分收款收据套打，含大写金额、收款事由与透明红色财务章叠印",
			Tags: []string{"套打", "电子红章", "人民币大写", "针式打印"},
			Template: &schema.Template{
				SchemaVersion: schema.CurrentSchemaVersion, Mode: schema.ModeForm,
				Name: "收款收据（针式三等分套打）", Description: "三联收款收据套打与财务红章",
				PageSetup: schema.PageSetup{Paper: schema.PaperCustom, WidthMm: 210, HeightMm: 93.1, Margins: schema.Margins{}},
				Datasets: []schema.DatasetDef{{Name: "rcpt", Type: "push", SampleData: []map[string]any{{
					"no": "SJ-20261203-041", "date": "2026年12月03日", "payer": "苏州智联精密机械有限公司",
					"reason": "预收企业版软件年度维保服务费", "method": "对公银行转账", "amount": "36800.00", "payee": "财务部 · 陈芳",
				}}}},
				Form: &schema.FormDef{Elements: []schema.FormElement{
					{ID: "r_box", Kind: "rect", XMm: 10, YMm: 18, WidthMm: 190, HeightMm: 62, StrokeColor: "#0F172A", LineWidthMm: 0.35, ZIndex: 1},
					{ID: "r_title", Kind: "text", XMm: 50, YMm: 5, WidthMm: 110, HeightMm: 10, Value: "收   款   收   据", Style: &schema.Style{FontSize: 15, Bold: bPtr(true), Align: "center", Color: "#0F172A"}},
					{ID: "r_no", Kind: "text", XMm: 140, YMm: 11, WidthMm: 60, HeightMm: 6, Value: "No. ${rcpt.no}", Style: &schema.Style{FontSize: 8.5, Bold: bPtr(true), Align: "right", Color: "#DC2626"}},
					{ID: "r_date", Kind: "text", XMm: 12, YMm: 11, WidthMm: 70, HeightMm: 6, Value: "开具日期：${rcpt.date}", Style: &schema.Style{FontSize: 8.5}},
					{ID: "r_p", Kind: "text", XMm: 14, YMm: 22, WidthMm: 182, HeightMm: 8, Value: "今收到（交款单位）：${rcpt.payer}", Style: &schema.Style{FontSize: 10, Bold: bPtr(true)}},
					{ID: "r_l1", Kind: "line", XMm: 10, YMm: 32, WidthMm: 190, HeightMm: 0, StrokeColor: "#475569", LineWidthMm: 0.2},
					{ID: "r_m", Kind: "text", XMm: 14, YMm: 35, WidthMm: 120, HeightMm: 8, Value: "金额（大写）：人民币 ${RMB(rcpt.amount)}", Style: &schema.Style{FontSize: 10, Bold: bPtr(true)}},
					{ID: "r_n", Kind: "text", XMm: 136, YMm: 35, WidthMm: 60, HeightMm: 8, Value: "¥ ${FORMAT_NUM(rcpt.amount, '#,##0.00')}", Style: &schema.Style{FontSize: 10.5, Bold: bPtr(true), Align: "right"}},
					{ID: "r_l2", Kind: "line", XMm: 10, YMm: 46, WidthMm: 190, HeightMm: 0, StrokeColor: "#475569", LineWidthMm: 0.2},
					{ID: "r_rsn", Kind: "text", XMm: 14, YMm: 49, WidthMm: 182, HeightMm: 12, Value: "收款事由：${rcpt.reason}\n结算方式：${rcpt.method}", Style: &schema.Style{FontSize: 9.5, LineHeight: 1.5}},
					{ID: "r_l3", Kind: "line", XMm: 10, YMm: 65, WidthMm: 190, HeightMm: 0, StrokeColor: "#475569", LineWidthMm: 0.2},
					{ID: "r_ft", Kind: "text", XMm: 14, YMm: 68, WidthMm: 182, HeightMm: 8, Value: "收款单位盖章：                 会计：周敏         经手人：${rcpt.payee}", Style: &schema.Style{FontSize: 9}},
					{ID: "r_seal", Kind: "image", XMm: 46, YMm: 50, WidthMm: 34, HeightMm: 34, DataURI: sealURI, Opacity: 0.85, ZIndex: 25},
				}},
			},
		},

		// 16. 采购入库单（补空行 + 条码）
		{
			ID: "mkt_stock_in", Name: "采购验收入库单（补空行 + 条码）", Category: "进销存供应链",
			Description: "WMS 仓管标准采购入库单，每页固定 8 行自动补空行，含入库单条码、库位与质检合格数",
			Tags: []string{"补空行", "条码", "人民币大写"},
			Template: makeStandardGrid(
				"采购验收入库单", "WMS 采购入库验收单", schema.PaperA4, 210, 297, "portrait",
				"智造供应链 · 采购验收入库单", "供应商：精工传动科技有限公司   仓库：原料 A1 仓", "入库单号：RK-20261203-076   日期：2026-12-03", "stockin",
				[]map[string]any{
					{"sku": "MAT-201", "name": "精密直线导轨 HGH25CA", "loc": "A1-03-02", "qty": 40, "price": "320.00"},
					{"sku": "MAT-202", "name": "滚珠丝杠支撑座 BK15/BF15", "loc": "A1-03-05", "qty": 40, "price": "85.00"},
					{"sku": "MAT-203", "name": "高强度联轴器 D40L55", "loc": "A1-04-01", "qty": 60, "price": "62.50"},
				},
				[]colSpec{
					{title: "序", widthMm: 11, align: "center", formula: "=ROW_NUM()"},
					{title: "物料编码", field: "sku", widthMm: 26, align: "center"},
					{title: "物料名称与规格", field: "name", widthMm: 62},
					{title: "上架库位", field: "loc", widthMm: 24, align: "center"},
					{title: "合格数", field: "qty", widthMm: 18, align: "right"},
					{title: "含税单价", field: "price", widthMm: 23, align: "right", format: "#,##0.00"},
					{title: "入库金额", widthMm: 26, align: "right", format: "#,##0.00", formula: "=E4 * F4"},
				},
				6, true, 8, "RK-20261203-076", "", "质检员(IQC)：________     仓管员：________     财务记账：________", nil,
			),
		},

		// 17. 销售报价单（含税换算 + 红章商务范）
		{
			ID: "mkt_quotation", Name: "正式商务销售报价单（含税总价）", Category: "进销存供应链",
			Description: "面向 B2B 客户发出的正式 PDF 销售报价单，含折扣/小计自动计算、人民币大写与报价有效期条款",
			Tags: []string{"人民币大写", "自动公式", "商务单据"}, Featured: true,
			Template: makeStandardGrid(
				"商务销售报价单", "B2B 客户正式报价单", schema.PaperA4, 210, 297, "portrait",
				"墨格智能装备 · 正式销售报价单 (QUOTATION)", "客户单位：华东新能源汽车部件有限公司", "报价单号：QT-2026-1203   有效期：15 天", "quote",
				[]map[string]any{
					{"name": "视觉引导机器人抓取工作站", "spec": "IG-VIS-600", "qty": 2, "price": "68000.00"},
					{"name": "工业 3D 结构光相机模块", "spec": "CAM-3D-PRO", "qty": 2, "price": "18500.00"},
					{"name": "现场安装调试与产线联调服务", "spec": "含 5 人日", "qty": 1, "price": "12000.00"},
				},
				[]colSpec{
					{title: "项次", widthMm: 14, align: "center", formula: "=ROW_NUM()"},
					{title: "产品/服务名称", field: "name", widthMm: 68},
					{title: "型号规格", field: "spec", widthMm: 34, align: "center"},
					{title: "数量", field: "qty", widthMm: 18, align: "right"},
					{title: "含税单价(13%)", field: "price", widthMm: 28, align: "right", format: "#,##0.00"},
					{title: "含税小计", widthMm: 28, align: "right", format: "#,##0.00", formula: "=D4 * E4"},
				},
				5, true, 0, "", "", "商务条款：1. 交货期为合同生效后 15 个工作日；2. 质保期 12 个月；3. 报价含 13% 增值税专票。", nil,
			),
		},

		// 18. 生产领料单
		{
			ID: "mkt_material_issue", Name: "车间生产领料单（批号追溯）", Category: "进销存供应链",
			Description: "制造企业按工单号向仓库领料的凭证，支持批次追踪与固定 7 行补空行",
			Tags: []string{"补空行", "条码", "制造领料"},
			Template: makeStandardGrid(
				"生产领料单", "MES/ERP 生产领料凭证", schema.PaperDot241_2, 241, 140, "portrait",
				"生产车间领料出库单", "领料部门：装配二车间   工单：MO-20261203-019", "领料单号：LL-20261203-112   日期：2026-12-03", "issue",
				[]map[string]any{
					{"sku": "BOM-01", "name": "主轴精密轴承 7208C", "batch": "B202611A", "plan": 50, "actual": 50, "unit": "套"},
					{"sku": "BOM-02", "name": "氟橡胶骨架油封 45×62×8", "batch": "B202611C", "plan": 100, "actual": 100, "unit": "只"},
					{"sku": "BOM-03", "name": "高强内六角紧固螺栓 M8×30", "batch": "B202610Z", "plan": 400, "actual": 400, "unit": "颗"},
				},
				[]colSpec{
					{title: "序", widthMm: 12, align: "center", formula: "=ROW_NUM()"},
					{title: "物料编码", field: "sku", widthMm: 30, align: "center"},
					{title: "物料名称", field: "name", widthMm: 81},
					{title: "物料批次号", field: "batch", widthMm: 32, align: "center"},
					{title: "应发数", field: "plan", widthMm: 24, align: "right"},
					{title: "实发数", field: "actual", widthMm: 24, align: "right"},
					{title: "单位", field: "unit", widthMm: 18, align: "center"},
				},
				5, false, 7, "LL-20261203-112", "", "领料人：________     班组长：________     发料仓管：________", nil,
			),
		},

		// 19. 仓库库存盘点差异表（条件高亮）
		{
			ID: "mkt_stocktake_diff", Name: "仓库月度盘点盈亏差异表", Category: "进销存供应链",
			Description: "盘点账面数与实盘数自动计算盈亏差异，盘亏自动标红预警、盘盈自动标绿提示",
			Tags: []string{"条件高亮", "自动公式", "仓储盘点"},
			Template: makeStandardGrid(
				"库存盘点差异表", "自动核算盘盈盘亏", schema.PaperA4, 210, 297, "portrait",
				"华东一号智能仓 · 月度库存盘点盈亏差异表", "盘点范围：电子元器件区", "盘点日期：2026-11-30", "stock",
				[]map[string]any{
					{"sku": "IC-STM32", "name": "工业级 MCU 芯片 STM32H743", "book": 1200, "real": 1192, "cost": "48.00"},
					{"sku": "CAP-100U", "name": "固态贴片电容 100uF/35V", "book": 5000, "real": 5020, "cost": "0.85"},
					{"sku": "CON-RJ45", "name": "工业屏蔽以太网接口座", "book": 800, "real": 800, "cost": "6.50"},
					{"sku": "PSU-24V", "name": "导轨开关电源 24V/10A", "book": 150, "real": 147, "cost": "215.00"},
				},
				[]colSpec{
					{title: "物料编码", field: "sku", widthMm: 28, align: "center"},
					{title: "物料名称", field: "name", widthMm: 62},
					{title: "账面数", field: "book", widthMm: 22, align: "right"},
					{title: "实盘数", field: "real", widthMm: 22, align: "right"},
					{
						title: "盈亏差异", widthMm: 24, align: "right", formula: "=D4 - C4",
						cond: []schema.ConditionalStyle{
							{When: "value < 0", Style: schema.Style{Color: "#DC2626", Bold: bPtr(true)}},
							{When: "value > 0", Style: schema.Style{Color: "#15803D", Bold: bPtr(true)}},
						},
					},
					{title: "盈亏金额(元)", widthMm: 32, align: "right", format: "#,##0.00", formula: "=(D4 - C4) * 10"},
				},
				5, false, 0, "", "", "盘点初盘：________     复盘财务：________     仓库经理审批：________", nil,
			),
		},

		// 20. 客户应收往来对账单
		{
			ID: "mkt_statement", Name: "客户月度往来应收对账单", Category: "进销存供应链",
			Description: "B2B 企业月末与客户核对往来欠款与回款明细的正式函件，含人民币大写与回执盖章栏",
			Tags: []string{"人民币大写", "财务对账"},
			Template: makeStandardGrid(
				"月度往来对账单", "客户应收账款核对单", schema.PaperA4, 210, 297, "portrait",
				"2026 年 11 月客户应收往来对账单", "客户名称：上海申江高端数控设备股份有限公司", "对账期间：2026-11-01 至 2026-11-30", "stmt",
				[]map[string]any{
					{"date": "2026-11-05", "docNo": "SH-20261105-012", "summary": "销售出库（伺服系统批次1）", "ar": "84500.00", "paid": "0.00"},
					{"date": "2026-11-15", "docNo": "SK-20261115-008", "summary": "银行公户回款（招行）", "ar": "0.00", "paid": "50000.00"},
					{"date": "2026-11-24", "docNo": "SH-20261124-039", "summary": "销售出库（伺服系统批次2）", "ar": "62300.00", "paid": "0.00"},
				},
				[]colSpec{
					{title: "业务日期", field: "date", widthMm: 26, align: "center"},
					{title: "往来单号", field: "docNo", widthMm: 36, align: "center"},
					{title: "摘要说明", field: "summary", widthMm: 58},
					{title: "本期应收", field: "ar", widthMm: 24, align: "right", format: "#,##0.00"},
					{title: "本期已收", field: "paid", widthMm: 24, align: "right", format: "#,##0.00"},
					{title: "净增欠款", widthMm: 22, align: "right", format: "#,##0.00", formula: "=D4 - E4"},
				},
				5, true, 0, "", "", "如核对无误，请贵司加盖财务章后于 5 个工作日内回传扫描件。对账人：陈芳 021-50881234", nil,
			),
		},
	}
}

func buildLogisticsMesBiTemplates() []MarketItem {
	_, sealURI := seed.GenerateRedSealPNG(180)
	return []MarketItem{
		// 21. WMS 仓库库位/物料条码标签 (100x70mm)
		{
			ID: "mkt_wms_label", Name: "WMS 物料批次条码标签（100×70mm）", Category: "物流标签",
			Description: "工业热转印不干胶标签，含物料料号条形码、批次/保质期与入库追溯二维码",
			Tags: []string{"套打", "条码", "二维码", "标签打印"}, Featured: true,
			Template: &schema.Template{
				SchemaVersion: schema.CurrentSchemaVersion, Mode: schema.ModeForm,
				Name: "WMS 物料批次条码标签", Description: "100×70mm 工业物料标签",
				PageSetup: schema.PageSetup{Paper: schema.PaperCustom, WidthMm: 100, HeightMm: 70},
				Datasets: []schema.DatasetDef{{Name: "lbl", Type: "push", SampleData: []map[string]any{{
					"sku": "IG-SRV-750W", "name": "高响应交流伺服电机 750W", "batch": "LOT261203A", "qty": "10 台", "loc": "A02-04-B", "supplier": "精工传动",
				}}}},
				Form: &schema.FormDef{Elements: []schema.FormElement{
					{ID: "l_f", Kind: "rect", XMm: 2.5, YMm: 2.5, WidthMm: 95, HeightMm: 65, StrokeColor: "#0F172A", LineWidthMm: 0.4, ZIndex: 1},
					{ID: "l_sku", Kind: "text", XMm: 5, YMm: 4.5, WidthMm: 62, HeightMm: 8, Value: "${lbl.sku}", Style: &schema.Style{FontSize: 14, Bold: bPtr(true)}},
					{ID: "l_loc", Kind: "text", XMm: 67, YMm: 5, WidthMm: 28, HeightMm: 7, Value: "${lbl.loc}", Style: &schema.Style{FontSize: 10, Bold: bPtr(true), Align: "right", Color: "#1E40AF"}},
					{ID: "l_nm", Kind: "text", XMm: 5, YMm: 13.5, WidthMm: 90, HeightMm: 7, Value: "品名：${lbl.name}", Style: &schema.Style{FontSize: 9}},
					{ID: "l_ln", Kind: "line", XMm: 2.5, YMm: 22, WidthMm: 95, HeightMm: 0, StrokeColor: "#0F172A", LineWidthMm: 0.3},
					{ID: "l_bc", Kind: "barcode", XMm: 5, YMm: 24.5, WidthMm: 64, HeightMm: 18, BarcodeFormat: "code128", Value: "${lbl.sku}-${lbl.batch}", ShowText: true},
					{ID: "l_qr", Kind: "qrcode", XMm: 72, YMm: 24.5, WidthMm: 22, HeightMm: 22, Value: "SKU:${lbl.sku}|LOT:${lbl.batch}|QTY:${lbl.qty}"},
					{ID: "l_ft", Kind: "text", XMm: 5, YMm: 48, WidthMm: 90, HeightMm: 16, Value: "批次号：${lbl.batch}    包装数：${lbl.qty}\n供应商：${lbl.supplier}    质检状态：PASS 合格", Style: &schema.Style{FontSize: 8.5, LineHeight: 1.5}},
				}},
			},
		},

		// 22. 外贸中英双语装箱单 Packing List
		{
			ID: "mkt_packing_list", Name: "外贸出口装箱单 (Packing List)", Category: "物流标签",
			Description: "跨境贸易与报关标准双语装箱单，自动汇总箱数、净重 (N.W.)、毛重 (G.W.) 与立方数 (CBM)",
			Tags: []string{"双语外贸", "自动公式", "物流报关"},
			Template: makeStandardGrid(
				"外贸出口装箱单 PACKING LIST", "跨境报关标准装箱单", schema.PaperA4, 210, 297, "portrait",
				"装 箱 单  PACKING LIST", "SHIPPER: INKGRID TECH CO., LTD   INV NO: EX-2026-088", "PORT: SHANGHAI → ROTTERDAM   DATE: 2026-12-03", "pack",
				[]map[string]any{
					{"ctn": "CTN 1-10", "desc": "Servo Motor 750W / 伺服电机", "qty": 100, "nw": "420.0", "gw": "455.0", "cbm": "1.85"},
					{"ctn": "CTN 11-18", "desc": "Planetary Gearbox / 行星减速机", "qty": 80, "nw": "310.0", "gw": "342.0", "cbm": "1.40"},
					{"ctn": "CTN 19-22", "desc": "Shielded Cables / 编码器电缆", "qty": 400, "nw": "115.0", "gw": "128.0", "cbm": "0.65"},
				},
				[]colSpec{
					{title: "箱号 Marks", field: "ctn", widthMm: 26, align: "center"},
					{title: "货物描述 Description", field: "desc", widthMm: 72},
					{title: "数量 Qty", field: "qty", widthMm: 22, align: "right"},
					{title: "净重 N.W.(KG)", field: "nw", widthMm: 24, align: "right", format: "#,##0.0"},
					{title: "毛重 G.W.(KG)", field: "gw", widthMm: 24, align: "right", format: "#,##0.0"},
					{title: "体积 CBM", field: "cbm", widthMm: 22, align: "right", format: "0.00"},
				},
				4, false, 0, "", "", "TOTAL PACKAGES: 22 WOODEN CASES (IPPC FUMIGATED)   SIGNED BY: EXPORT DEPT", nil,
			),
		},

		// 23. 冷链温控物流交接单
		{
			ID: "mkt_cold_chain", Name: "冷链医药温控运输交接单", Category: "物流标签",
			Description: "生物医药/生鲜冷链运输温湿度核验单，超温自动标红预警",
			Tags: []string{"条件高亮", "条码", "冷链物流"},
			Template: makeStandardGrid(
				"冷链温控交接单", "医药/生鲜冷链温度核验单", schema.PaperA4, 210, 297, "portrait",
				"冷链医药温控运输交接签收单", "车牌：沪A·8829L   承运温区：2℃ ~ 8℃", "运单号：CC-20261203-014", "cold",
				[]map[string]any{
					{"node": "上海浦东冷库出库", "time": "06:30", "temp": "4.2", "status": "正常"},
					{"node": "苏州中转冷站复核", "time": "09:15", "temp": "5.1", "status": "正常"},
					{"node": "南京终端医院收货", "time": "12:40", "temp": "8.6", "status": "超温预警"},
				},
				[]colSpec{
					{title: "交接节点", field: "node", widthMm: 62},
					{title: "记录时间", field: "time", widthMm: 28, align: "center"},
					{
						title: "实测温度(℃)", field: "temp", widthMm: 36, align: "right", format: "0.0",
						cond: []schema.ConditionalStyle{{When: "value > 8", Style: schema.Style{Color: "#DC2626", Bold: bPtr(true)}}},
					},
					{
						title: "温控判定", field: "status", widthMm: 34, align: "center",
						cond: []schema.ConditionalStyle{
							{When: `value == "超温预警"`, Style: schema.Style{Color: "#DC2626", Bold: bPtr(true)}},
							{When: `value == "正常"`, Style: schema.Style{Color: "#15803D"}},
						},
					},
					{title: "交接人签字", widthMm: 30, align: "center", formula: `="________"`},
				},
				-1, false, 0, "CC-20261203-014", "", "GSP 合规提示：若收货实测温度超出 2~8℃，请立即拒收并启动偏差调查流程。", nil,
			),
		},

		// 24. 固定资产二维码铭牌标签 (70x40mm)
		{
			ID: "mkt_asset_tag", Name: "固定资产扫码盘点铭牌（70×40mm）", Category: "物流标签",
			Description: "企业 IT 设备与固定资产不干胶资产标签，含资产编号、保管部门与扫码盘点二维码",
			Tags: []string{"套打", "二维码", "标签打印", "资产管理"},
			Template: &schema.Template{
				SchemaVersion: schema.CurrentSchemaVersion, Mode: schema.ModeForm,
				Name: "固定资产二维码铭牌", Description: "70×40mm IT 资产标签",
				PageSetup: schema.PageSetup{Paper: schema.PaperCustom, WidthMm: 70, HeightMm: 40},
				Datasets: []schema.DatasetDef{{Name: "asset", Type: "push", SampleData: []map[string]any{{
					"company": "墨格科技 · 固定资产", "code": "FA-IT-2026-0318", "name": "MacBook Pro 16 M4", "dept": "核心研发部", "date": "2026-06-15",
				}}}},
				Form: &schema.FormDef{Elements: []schema.FormElement{
					{ID: "a_box", Kind: "rect", XMm: 1.5, YMm: 1.5, WidthMm: 67, HeightMm: 37, StrokeColor: "#1E293B", LineWidthMm: 0.35, BorderRadiusMm: 1.5, ZIndex: 1},
					{ID: "a_hdr", Kind: "rect", XMm: 1.5, YMm: 1.5, WidthMm: 67, HeightMm: 8, FillColor: "#0F172A", ZIndex: 2},
					{ID: "a_co", Kind: "text", XMm: 3, YMm: 2, WidthMm: 64, HeightMm: 7, Value: "${asset.company}", Style: &schema.Style{FontSize: 8.5, Bold: bPtr(true), Color: "#FFFFFF", Align: "center", Valign: "middle"}, ZIndex: 10},
					{ID: "a_info", Kind: "text", XMm: 3.5, YMm: 11.5, WidthMm: 41, HeightMm: 25, Value: "编号：${asset.code}\n名称：${asset.name}\n部门：${asset.dept}\n购入：${asset.date}", Style: &schema.Style{FontSize: 7.5, LineHeight: 1.45, ShrinkToFit: bPtr(true)}, ZIndex: 10},
					{ID: "a_qr", Kind: "qrcode", XMm: 46, YMm: 12, WidthMm: 20, HeightMm: 20, Value: "https://asset.inkgrid.dev/${asset.code}", ZIndex: 10},
				}},
			},
		},

		// 25. IQC/OQC 出厂质量检验合格证 (100x70mm)
		{
			ID: "mkt_qc_cert", Name: "工业产品出厂检验合格证（100×70mm）", Category: "制造MES",
			Description: "制造业随箱出厂合格证，带 QC PASS 红色电子印章、产品追溯二维码与检验员编号",
			Tags: []string{"套打", "电子红章", "二维码", "质量检验"},
			Template: &schema.Template{
				SchemaVersion: schema.CurrentSchemaVersion, Mode: schema.ModeForm,
				Name: "产品出厂检验合格证", Description: "100×70mm 工业合格证",
				PageSetup: schema.PageSetup{Paper: schema.PaperCustom, WidthMm: 100, HeightMm: 70},
				Datasets: []schema.DatasetDef{{Name: "qc", Type: "push", SampleData: []map[string]any{{
					"company": "星辰精密制造有限公司", "name": "行星减速机 PXW90-10", "sn": "SN202612038841", "std": "GB/T 35089-2025", "inspector": "QC-08", "date": "2026-12-03",
				}}}},
				Form: &schema.FormDef{Elements: []schema.FormElement{
					{ID: "q_f", Kind: "rect", XMm: 3, YMm: 3, WidthMm: 94, HeightMm: 64, StrokeColor: "#15803D", LineWidthMm: 0.5, ZIndex: 1},
					{ID: "q_t", Kind: "text", XMm: 6, YMm: 6, WidthMm: 88, HeightMm: 9, Value: "产 品 检 验 合 格 证", Style: &schema.Style{FontSize: 13, Bold: bPtr(true), Align: "center", Color: "#15803D"}},
					{ID: "q_l", Kind: "line", XMm: 6, YMm: 16, WidthMm: 88, HeightMm: 0, StrokeColor: "#15803D", LineWidthMm: 0.25},
					{ID: "q_b", Kind: "text", XMm: 7, YMm: 19, WidthMm: 62, HeightMm: 36, Value: "产品名称：${qc.name}\n出厂序列号：${qc.sn}\n执行标准：${qc.std}\n检验结论：经全面检验，符合出厂标准\n检验员：${qc.inspector}    日期：${qc.date}", Style: &schema.Style{FontSize: 8.5, LineHeight: 1.55}},
					{ID: "q_qr", Kind: "qrcode", XMm: 72, YMm: 20, WidthMm: 21, HeightMm: 21, Value: "https://qc.inkgrid.dev/${qc.sn}"},
					{ID: "q_seal", Kind: "image", XMm: 66, YMm: 40, WidthMm: 26, HeightMm: 26, DataURI: sealURI, Opacity: 0.85, ZIndex: 25},
					{ID: "q_co", Kind: "text", XMm: 6, YMm: 59, WidthMm: 88, HeightMm: 6, Value: "${qc.company}", Style: &schema.Style{FontSize: 8, Color: "#475569"}},
				}},
			},
		},

		// 26. 多级 BOM 物料清单成本核算表
		{
			ID: "mkt_bom_cost", Name: "制造业 BOM 物料清单与成本占比表", Category: "制造MES",
			Description: "离散制造产品 BOM 成本分析表，自动按子件单耗核算单台成本、成本占比与总成本",
			Tags: []string{"自动公式", "百分比", "制造BOM"},
			Template: makeStandardGrid(
				"产品 BOM 成本核算表", "单台制造成本与物料占比分析", schema.PaperA4, 210, 297, "portrait",
				"产品 BOM 物料清单与标准成本核算表", "成品料号：FG-ROBOT-6A（六轴协作臂）", "BOM 版本：V3.2   生效日期：2026-12-01", "bom",
				[]map[string]any{
					{"lvl": "L1", "part": "谐波减速机 CSF-17", "type": "外购件", "usage": 6, "unitCost": "1450.00"},
					{"lvl": "L1", "part": "无框力矩伺服电机", "type": "外购件", "usage": 6, "unitCost": "920.00"},
					{"lvl": "L1", "part": "航空铝压铸关节壳体", "type": "自制件", "usage": 6, "unitCost": "380.00"},
					{"lvl": "L2", "part": "多轴运动控制主板", "type": "委外件", "usage": 1, "unitCost": "2650.00"},
					{"lvl": "L2", "part": "高柔线束及航空接插件", "type": "外购件", "usage": 1, "unitCost": "680.00"},
				},
				[]colSpec{
					{title: "层级", field: "lvl", widthMm: 14, align: "center"},
					{title: "子件名称与规格", field: "part", widthMm: 62},
					{title: "属性", field: "type", widthMm: 22, align: "center"},
					{title: "单台用量", field: "usage", widthMm: 20, align: "right"},
					{title: "标准单价", field: "unitCost", widthMm: 24, align: "right", format: "#,##0.00"},
					{title: "单台成本", widthMm: 26, align: "right", format: "#,##0.00", formula: "=D4 * E4"},
					{title: "成本占比", widthMm: 22, align: "right", format: "0.0%", formula: "=RATIO(F4, F4)"},
				},
				5, true, 0, "", "", "工艺工程师：________     成本会计：________     研发总监审批：________", nil,
			),
		},

		// 27. 设备点检与预防维护记录表
		{
			ID: "mkt_eam_check", Name: "工厂设备日常点检与保养记录表", Category: "制造MES",
			Description: "TPM 设备巡检点检单，异常状态自动红字告警并要求填写维修工单号",
			Tags: []string{"条件高亮", "设备巡检"},
			Template: makeStandardGrid(
				"设备日常点检记录表", "TPM 车间关键设备点检表", schema.PaperA4, 210, 297, "portrait",
				"关键生产设备 TPM 日常点检记录表", "设备名称：五轴联动加工中心 DMU-80", "设备编号：EQ-CNC-008   班次：早班", "check",
				[]map[string]any{
					{"part": "主轴冷却系统", "std": "油温 20~26℃，无渗漏", "val": "23.5℃", "res": "正常"},
					{"part": "压缩空气气压", "std": "0.60 ~ 0.75 MPa", "val": "0.68 MPa", "res": "正常"},
					{"part": "导轨自动润滑油位", "std": "液位高于下限红线", "val": "液位偏低", "res": "异常待修"},
					{"part": "急停与安全门联锁", "std": "触发灵敏可靠", "val": "测试通过", "res": "正常"},
				},
				[]colSpec{
					{title: "序", widthMm: 12, align: "center", formula: "=ROW_NUM()"},
					{title: "点检部位", field: "part", widthMm: 42},
					{title: "点检基准", field: "std", widthMm: 62},
					{title: "实测记录", field: "val", widthMm: 30, align: "center"},
					{
						title: "判定", field: "res", widthMm: 24, align: "center",
						cond: []schema.ConditionalStyle{
							{When: `value == "异常待修"`, Style: schema.Style{Color: "#DC2626", Bold: bPtr(true)}},
							{When: `value == "正常"`, Style: schema.Style{Color: "#15803D"}},
						},
					},
					{title: "点检人", widthMm: 20, align: "center", formula: `="张师傅"`},
				},
				-1, false, 0, "", "", "备注：发现「异常待修」项须在 30 分钟内提报设备维修工单。", nil,
			),
		},

		// 28. 产品线营收月度增长趋势月报
		{
			ID: "mkt_revenue_trend", Name: "产品线月度营收与增长趋势月报", Category: "经营分析",
			Description: "经营分析周/月报，自动核算目标达成率并附月度营收增长趋势折线图",
			Tags: []string{"统计图表", "折线图", "条件高亮"}, Featured: true,
			Template: makeStandardGrid(
				"月度营收与增长趋势报", "含折线增长趋势图", schema.PaperA4, 210, 297, "portrait",
				"2026 下半年核心产品线营收与趋势分析", "分析口径：ARR 新签+续费", "单位：人民币元", "rev",
				[]map[string]any{
					{"month": "2026-07", "target": "800000", "actual": "765000"},
					{"month": "2026-08", "target": "850000", "actual": "892000"},
					{"month": "2026-09", "target": "900000", "actual": "948000"},
					{"month": "2026-10", "target": "950000", "actual": "1085000"},
					{"month": "2026-11", "target": "1000000", "actual": "1240000"},
					{"month": "2026-12", "target": "1100000", "actual": "1380000"},
				},
				[]colSpec{
					{title: "月份", field: "month", widthMm: 36, align: "center"},
					{title: "目标营收", field: "target", widthMm: 48, align: "right", format: "¥#,##0.00"},
					{title: "实际完成", field: "actual", widthMm: 48, align: "right", format: "¥#,##0.00"},
					{
						title: "目标达成率", widthMm: 58, align: "right", format: "0.0%", formula: "=SAFE_DIV(C4, B4, 0)",
						cond: []schema.ConditionalStyle{
							{When: "value >= 1", Style: schema.Style{Color: "#15803D", Bold: bPtr(true)}},
							{When: "value < 1", Style: schema.Style{Color: "#DC2626", Bold: bPtr(true)}},
						},
					},
				},
				2, true, 0, "", "", "数据来源：墨格 BI 经营分析中心",
				&schema.ChartSpec{Type: "line", Dataset: "rev", LabelField: "month", ValueField: "actual", Title: "下半年月度实际营收增长趋势", Color: "#4F46E5"},
			),
		},

		// 29. 应收账款账龄风险预警表
		{
			ID: "mkt_ar_aging", Name: "应收账款账龄分析与逾期预警表", Category: "经营分析",
			Description: "财务风控必备账龄分析表，按 30/60/90/180天+ 自动汇总并高亮超期高风险客户",
			Tags: []string{"条件高亮", "财务风控", "自动公式"},
			Template: makeStandardGrid(
				"应收账款账龄分析表", "逾期账龄风险分级表", schema.PaperA4, 297, 210, "landscape",
				"企业应收账款账龄结构与坏账风险预警表", "截止基准日：2026-11-30", "预警线：90天以上标红", "aging",
				[]map[string]any{
					{"cust": "华芯微电子装备有限公司", "d30": "120000", "d60": "45000", "d90": "0", "d180": "0"},
					{"cust": "北方重工液压系统厂", "d30": "85000", "d60": "60000", "d90": "92000", "d180": "35000"},
					{"cust": "南方智能机器人科技", "d30": "210000", "d60": "0", "d90": "0", "d180": "0"},
					{"cust": "恒通贸易实业集团", "d30": "0", "d60": "28000", "d90": "64000", "d180": "118000"},
				},
				[]colSpec{
					{title: "客户名称", field: "cust", widthMm: 81},
					{title: "0-30天(正常)", field: "d30", widthMm: 36, align: "right", format: "#,##0.00"},
					{title: "31-60天", field: "d60", widthMm: 36, align: "right", format: "#,##0.00"},
					{title: "61-90天", field: "d90", widthMm: 36, align: "right", format: "#,##0.00", cond: []schema.ConditionalStyle{{When: "value > 0", Style: schema.Style{Color: "#D97706", Bold: bPtr(true)}}}},
					{title: "90天以上(高危)", field: "d180", widthMm: 41, align: "right", format: "#,##0.00", cond: []schema.ConditionalStyle{{When: "value > 0", Style: schema.Style{Color: "#DC2626", Bold: bPtr(true)}}}},
					{title: "应收合计", widthMm: 47, align: "right", format: "¥#,##0.00", formula: "=B4 + C4 + D4 + E4"},
				},
				5, true, 0, "", "", "风控要求：90 天以上逾期余额须由法务与销售总监联合跟进催收。", nil,
			),
		},
	}
}

func buildHrHisRetailGovEduTemplates() []MarketItem {
	_, sealURI := seed.GenerateRedSealPNG(240)
	return []MarketItem{
		// 30. 录用通知书 Offer（红章 + 水印）
		{
			ID: "mkt_hr_offer", Name: "员工入职录用通知书 Offer（带红章）", Category: "人力行政",
			Description: "HR 自动化发放 PDF 录用通知书，自动填充薪资试用期、叠加透明公司红章与保密水印",
			Tags: []string{"电子红章", "水印", "HR公函"},
			Template: &schema.Template{
				SchemaVersion: schema.CurrentSchemaVersion, Mode: schema.ModeForm,
				Name: "录用通知书 Offer", Description: "A4 正式 HR 录用通知书",
				PageSetup: schema.PageSetup{Paper: schema.PaperA4, Watermark: &schema.Watermark{Enabled: true, Text: "个人机密 Offer", FontSize: 30, Color: "#CBD5E1", Opacity: 0.2, Angle: -30}},
				Datasets: []schema.DatasetDef{{Name: "offer", Type: "push", SampleData: []map[string]any{{
					"name": "陆星辰", "role": "高级系统架构师", "dept": "基础架构部", "salary": "35,000 元/月（15 薪）", "onboard": "2026年12月15日", "addr": "上海市浦东新区张江科学城 8 号楼",
				}}}},
				Form: &schema.FormDef{Elements: []schema.FormElement{
					{ID: "o_bar", Kind: "rect", XMm: 0, YMm: 0, WidthMm: 210, HeightMm: 22, FillColor: "#1E1B4B", ZIndex: 1},
					{ID: "o_brand", Kind: "text", XMm: 18, YMm: 6, WidthMm: 174, HeightMm: 10, Value: "INKGRID 墨格科技 · 录用通知书 (OFFER LETTER)", Style: &schema.Style{FontSize: 13, Bold: bPtr(true), Color: "#FFFFFF"}, ZIndex: 10},
					{ID: "o_body", Kind: "text", XMm: 18, YMm: 36, WidthMm: 174, HeightMm: 150, Value: "尊敬的 ${offer.name} 先生/女士：\n\n感谢您参加本公司的面试！我们非常高兴地通知您，您已被正式录用，具体信息如下：\n\n  • 录用部门：${offer.dept}\n  • 担任岗位：${offer.role}\n  • 税前月薪：${offer.salary}\n  • 报到日期：${offer.onboard} 上午 09:30\n  • 报到地点：${offer.addr}\n\n请您于报到当日携带身份证原件、学历学位证书原件及上一家单位离职证明。热忱期待您的加入，携手共创卓越产品！", Style: &schema.Style{FontSize: 10.5, LineHeight: 1.75, Color: "#1E293B"}},
					{ID: "o_sign", Kind: "text", XMm: 118, YMm: 205, WidthMm: 74, HeightMm: 26, Value: "墨格软件科技有限公司\n人力资源中心\n2026年12月03日", Style: &schema.Style{FontSize: 10, Align: "center", LineHeight: 1.7}},
					{ID: "o_seal", Kind: "image", XMm: 136, YMm: 196, WidthMm: 38, HeightMm: 38, DataURI: sealURI, Opacity: 0.88, ZIndex: 25},
				}},
			},
		},

		// 31. 在职与收入证明公函（带红章 + 防伪核验二维码）
		{
			ID: "mkt_hr_cert", Name: "员工在职及收入证明（红章+二维码）", Category: "人力行政",
			Description: "签证/房贷/落户专用正式在职收入证明，自带脱敏身份证号、企业红章与核验二维码",
			Tags: []string{"电子红章", "二维码", "脱敏"},
			Template: &schema.Template{
				SchemaVersion: schema.CurrentSchemaVersion, Mode: schema.ModeForm,
				Name: "在职与收入证明", Description: "A4 正式在职证明公函",
				PageSetup: schema.PageSetup{Paper: schema.PaperA4},
				Datasets: []schema.DatasetDef{{Name: "emp", Type: "push", SampleData: []map[string]any{{
					"name": "林诗雨", "idCard": "440305199503214528", "joinDate": "2023年04月01日", "title": "高级产品经理", "annual": "380000", "certNo": "HR-ZM-20261203-09",
				}}}},
				Form: &schema.FormDef{Elements: []schema.FormElement{
					{ID: "c_t", Kind: "text", XMm: 20, YMm: 30, WidthMm: 170, HeightMm: 14, Value: "在 职 及 收 入 证 明", Style: &schema.Style{FontSize: 19, Bold: bPtr(true), Align: "center"}},
					{ID: "c_no", Kind: "text", XMm: 20, YMm: 45, WidthMm: 170, HeightMm: 6, Value: "证明编号：${emp.certNo}", Style: &schema.Style{FontSize: 9, Align: "center", Color: "#64748B"}},
					{ID: "c_b", Kind: "text", XMm: 22, YMm: 64, WidthMm: 166, HeightMm: 90, Value: "兹证明 ${emp.name}（身份证号：${MASK_ID(emp.idCard)}）自 ${emp.joinDate} 起一直在我公司工作，现任 ${emp.title} 职务，目前为我公司正式在册员工。\n\n该员工近十二个月税前年总收入约为人民币 ¥${FORMAT_NUM(emp.annual, '#,##0.00')} 元（大写：${RMB(emp.annual)}）。\n\n特此证明。本证明仅用于办理个人信贷/签证业务，不作任何经济担保之用。", Style: &schema.Style{FontSize: 11.5, LineHeight: 1.9}},
					{ID: "c_s", Kind: "text", XMm: 118, YMm: 176, WidthMm: 70, HeightMm: 24, Value: "墨格软件科技有限公司\n2026年12月03日", Style: &schema.Style{FontSize: 10.5, Align: "center", LineHeight: 1.8}},
					{ID: "c_seal", Kind: "image", XMm: 134, YMm: 164, WidthMm: 40, HeightMm: 40, DataURI: sealURI, Opacity: 0.88, ZIndex: 25},
					{ID: "c_qr", Kind: "qrcode", XMm: 22, YMm: 238, WidthMm: 22, HeightMm: 22, Value: "https://hr.inkgrid.dev/verify/${emp.certNo}"},
					{ID: "c_tip", Kind: "text", XMm: 48, YMm: 244, WidthMm: 140, HeightMm: 12, Value: "扫码核验本证明真伪  |  人事部核实电话：021-50881234", Style: &schema.Style{FontSize: 8.5, Color: "#64748B"}},
				}},
			},
		},

		// 32. 医院门诊电子处方笺 (A5)
		{
			ID: "mkt_his_rx", Name: "医院门诊电子处方笺（A5 标准）", Category: "医疗HIS",
			Description: "标准 A5 门诊西药处方笺，含 Rp 标识、处方条码、临床诊断、用法用量与双签名栏",
			Tags: []string{"医疗", "条码", "套打"},
			Template: &schema.Template{
				SchemaVersion: schema.CurrentSchemaVersion, Mode: schema.ModeForm,
				Name: "门诊电子处方笺", Description: "A5 医院处方笺",
				PageSetup: schema.PageSetup{Paper: schema.PaperA5},
				Datasets: []schema.DatasetDef{
					{Name: "rx", Type: "push", SampleData: []map[string]any{{"no": "RX202612030421", "name": "王晓东", "sex": "男", "age": "42岁", "dept": "呼吸内科", "diag": "急性上呼吸道感染", "fee": "86.50"}}},
					{Name: "drugs", Type: "push", SampleData: []map[string]any{
						{"name": "1. 阿莫西林克拉维酸钾片 0.375g×12片", "usage": "口服 每次1片 每日3次", "qty": "2盒"},
						{"name": "2. 复方甘草口服溶液 100ml", "usage": "口服 每次10ml 每日3次", "qty": "1瓶"},
						{"name": "3. 布洛芬缓释胶囊 0.3g×20粒", "usage": "发热>38.5℃时口服 1粒", "qty": "1盒"},
					}},
				},
				Form: &schema.FormDef{Elements: []schema.FormElement{
					{ID: "rx_t", Kind: "text", XMm: 10, YMm: 8, WidthMm: 95, HeightMm: 12, Value: "仁和互联网医院\n处   方   笺", Style: &schema.Style{FontSize: 13, Bold: bPtr(true), Align: "center", LineHeight: 1.3}},
					{ID: "rx_bc", Kind: "barcode", XMm: 105, YMm: 8, WidthMm: 35, HeightMm: 14, BarcodeFormat: "code128", Value: "${rx.no}", ShowText: true},
					{ID: "rx_m", Kind: "text", XMm: 10, YMm: 26, WidthMm: 128, HeightMm: 16, Value: "姓名：${rx.name}    性别：${rx.sex}    年龄：${rx.age}    科别：${rx.dept}\n临床诊断：${rx.diag}    开具日期：2026-12-03", Style: &schema.Style{FontSize: 8.5, LineHeight: 1.6}},
					{ID: "rx_l1", Kind: "line", XMm: 10, YMm: 43, WidthMm: 128, HeightMm: 0, StrokeColor: "#0F172A", LineWidthMm: 0.4},
					{ID: "rx_rp", Kind: "text", XMm: 10, YMm: 46, WidthMm: 18, HeightMm: 10, Value: "Rp", Style: &schema.Style{FontSize: 16, Bold: bPtr(true), Italic: bPtr(true)}},
					{
						ID: "rx_tbl", Kind: "table", XMm: 12, YMm: 58, WidthMm: 124, HeightMm: 90,
						Dataset: "drugs", ShowHeader: false, RowHeightMm: 14, MaxRowsPerPage: 6, OverflowBehavior: "paginate",
						Columns: []schema.FormTableColumn{
							{WidthMm: 104, Value: "${name}\n    Sig: ${usage}", Style: &schema.Style{FontSize: 8.5, LineHeight: 1.4}},
							{WidthMm: 20, Value: "${qty}", Style: &schema.Style{FontSize: 9, Bold: bPtr(true), Align: "right"}},
						},
					},
					{ID: "rx_l2", Kind: "line", XMm: 10, YMm: 178, WidthMm: 128, HeightMm: 0, StrokeColor: "#0F172A", LineWidthMm: 0.3},
					{ID: "rx_ft", Kind: "text", XMm: 10, YMm: 181, WidthMm: 128, HeightMm: 20, Value: "药品金额：¥${rx.fee}      医师：陈志远\n审核/调配：________      核对/发药：________\n提示：处方当日有效，请遵医嘱按时服药。", Style: &schema.Style{FontSize: 8, LineHeight: 1.6, Color: "#334155"}},
				}},
			},
		},

		// 33. 医院住院费用一日清单
		{
			ID: "mkt_his_daily_bill", Name: "住院患者费用一日清单（医保汇总）", Category: "医疗HIS",
			Description: "医院每日推送/打印的住院费用明细清单，含医保类别、自付比例与合计大写",
			Tags: []string{"医疗", "人民币大写", "自动公式"},
			Template: makeStandardGrid(
				"住院费用一日清单", "HIS 住院日结费用清单", schema.PaperA4, 210, 297, "portrait",
				"仁和医院 · 住院患者费用一日清单", "患者：李建国   住院号：ZY2026120089   床号：12床", "费用日期：2026-12-03   费别：城镇职工医保", "bill",
				[]map[string]any{
					{"cat": "床位费", "item": "双人间标准住院床位费", "ins": "甲类", "qty": 1, "price": "65.00"},
					{"cat": "护理费", "item": "二级住院护理费", "ins": "甲类", "qty": 1, "price": "38.00"},
					{"cat": "西药费", "item": "注射用头孢哌酮钠舒巴坦钠 1.5g", "ins": "乙类", "qty": 4, "price": "42.50"},
					{"cat": "检查费", "item": "胸部高分辨率 CT 平扫", "ins": "乙类", "qty": 1, "price": "320.00"},
				},
				[]colSpec{
					{title: "费用类别", field: "cat", widthMm: 24, align: "center"},
					{title: "收费项目名称", field: "item", widthMm: 78},
					{title: "医保目录", field: "ins", widthMm: 22, align: "center"},
					{title: "数量", field: "qty", widthMm: 16, align: "right"},
					{title: "单价", field: "price", widthMm: 24, align: "right", format: "#,##0.00"},
					{title: "当日金额", widthMm: 26, align: "right", format: "#,##0.00", formula: "=D4 * E4"},
				},
				5, true, 0, "", "", "预交金余额：¥3,850.00   如有疑问请至护士站或住院收费处核查。", nil,
			),
		},

		// 34. 58mm 奶茶/餐饮后厨制作小票
		{
			ID: "mkt_pos_58", Name: "58mm 餐饮/茶饮后厨制作小票", Category: "零售电商",
			Description: "58mm 窄幅热敏连续纸，超大取餐号、外卖渠道标识与定制甜度冰度自动撑高",
			Tags: []string{"热敏连续纸", "套打", "餐饮POS"},
			Template: &schema.Template{
				SchemaVersion: schema.CurrentSchemaVersion, Mode: schema.ModeForm,
				Name: "58mm 餐饮后厨小票", Description: "58mm 连续热敏纸",
				PageSetup: schema.PageSetup{Paper: schema.PaperThermal58, Continuous: true, Margins: schema.Margins{Top: 2, Right: 2, Bottom: 4, Left: 2}},
				Datasets: []schema.DatasetDef{
					{Name: "pos", Type: "push", SampleData: []map[string]any{{"pickup": "#A108", "channel": "小程序自提", "time": "12:35:08", "note": "吸管×2，纸袋分装"}}},
					{Name: "drinks", Type: "push", SampleData: []map[string]any{
						{"name": "杨枝甘露(大杯)\n[少冰/三分糖/加脆波波]", "qty": "×1"},
						{"name": "生椰拿铁(热)\n[不另外加糖]", "qty": "×1"},
					}},
				},
				Form: &schema.FormDef{Elements: []schema.FormElement{
					{ID: "p_ch", Kind: "text", XMm: 2, YMm: 3, WidthMm: 54, HeightMm: 6, Value: "=== ${pos.channel} ===", Style: &schema.Style{FontSize: 9, Bold: bPtr(true), Align: "center"}},
					{ID: "p_no", Kind: "text", XMm: 2, YMm: 10, WidthMm: 54, HeightMm: 12, Value: "${pos.pickup}", Style: &schema.Style{FontSize: 22, Bold: bPtr(true), Align: "center"}},
					{ID: "p_tm", Kind: "text", XMm: 2, YMm: 23, WidthMm: 54, HeightMm: 5, Value: "下单：${pos.time}", Style: &schema.Style{FontSize: 7.5, Align: "center"}},
					{ID: "p_l1", Kind: "line", XMm: 2, YMm: 29, WidthMm: 54, HeightMm: 0, StrokeColor: "#0F172A", LineWidthMm: 0.3, LineStyle: "dashed"},
					{
						ID: "p_tb", Kind: "table", XMm: 2, YMm: 31, WidthMm: 54, HeightMm: 24,
						Dataset: "drinks", ShowHeader: false, RowHeightMm: 11, OverflowBehavior: "grow",
						Columns: []schema.FormTableColumn{
							{WidthMm: 44, Value: "${name}", Style: &schema.Style{FontSize: 8.5, Bold: bPtr(true)}},
							{WidthMm: 10, Value: "${qty}", Style: &schema.Style{FontSize: 9.5, Bold: bPtr(true), Align: "right"}},
						},
					},
					{ID: "p_l2", Kind: "line", XMm: 2, YMm: 57, WidthMm: 54, HeightMm: 0, StrokeColor: "#0F172A", LineWidthMm: 0.3, LineStyle: "dashed"},
					{ID: "p_nt", Kind: "text", XMm: 2, YMm: 59, WidthMm: 54, HeightMm: 10, Value: "备注：${pos.note}", Style: &schema.Style{FontSize: 8.5, Bold: bPtr(true)}},
				}},
			},
		},

		// 35. 电商售后退换货质检单
		{
			ID: "mkt_rma_return", Name: "电商售后退换货质检核验单", Category: "零售电商",
			Description: "电商仓库 RMA 退货拆包质检单，含售后条码、手机号脱敏与应退金额核算",
			Tags: []string{"条码", "脱敏", "人民币大写"},
			Template: makeStandardGrid(
				"电商售后退换货核验单", "RMA 退货拆包质检凭证", schema.PaperA5, 210, 148, "landscape",
				"电商仓储中心 · 售后退换货核验单 (RMA)", "买家：刘女士 ${MASK_PHONE('13766558899')}   退回单号：SF14982012", "售后号：RMA-20261203-55", "rma",
				[]map[string]any{
					{"sku": "APP-9921", "name": "无线降噪头戴耳机（深空灰）", "reason": "7天无理由退货", "cond": "完好可二次销售", "refund": "899.00"},
					{"sku": "ACC-102", "name": "原装硬质便携收纳包", "reason": "随单退回", "cond": "完好", "refund": "0.00"},
				},
				[]colSpec{
					{title: "SKU", field: "sku", widthMm: 26, align: "center"},
					{title: "退回商品名称", field: "name", widthMm: 62},
					{title: "售后原因", field: "reason", widthMm: 34, align: "center"},
					{title: "拆包质检结果", field: "cond", widthMm: 38, align: "center"},
					{title: "审核应退", field: "refund", widthMm: 30, align: "right", format: "#,##0.00"},
				},
				4, true, 0, "RMA-20261203-55", "", "拆包录像工位：PACK-09     质检签字：________     财务退款复核：________", nil,
			),
		},

		// 36. 企业/政务标准红头文件（红头横线 + 发文字号 + 红章）
		{
			ID: "mkt_redhead_doc", Name: "标准红头正式通知公文（GB/T 9704 风格）", Category: "合同公文",
			Description: "政企红头正式发文版式，含醒目红头标题、发文字号、红黑双分隔线、正文、透明红色公章与抄送栏",
			Tags: []string{"电子红章", "红头公文", "套打"}, Featured: true,
			Template: &schema.Template{
				SchemaVersion: schema.CurrentSchemaVersion, Mode: schema.ModeForm,
				Name: "标准红头通知公文", Description: "A4 政企红头公文",
				PageSetup: schema.PageSetup{Paper: schema.PaperA4},
				Datasets: []schema.DatasetDef{{Name: "doc", Type: "push", SampleData: []map[string]any{{
					"org": "墨格数字科技集团有限公司文件", "docNo": "墨格发〔2026〕第 18 号",
					"title": "关于全面推广新一代企业级报表与单据套打平台的通知",
					"to": "集团各事业部、各分子公司：",
					"body": "为落实企业数字化降本增效与标准化单据治理要求，经集团信息化委员会审议通过，决定自 2027 年 1 月 1 日起，在全集团新建及改造业务系统中全面推广使用「墨格 InkGrid」统一报表与单据套打平台。\n\n一、总体目标\n全面规范采购、仓储、财务与行政单据模板，实现全集团单据模板统一版本化管理、高清无水印 PDF 输出及批量合并打印。\n\n二、实施安排\n请各单位信息中心于 2026 年 12 月 25 日前完成存量核心单据清单梳理，并配合架构组完成开放 API 与嵌入式组件联调上线。\n\n特此通知。",
					"signer": "墨格数字科技集团有限公司\n2026年12月03日",
					"cc": "抄送：集团董事会、审计风控中心、各分子公司财务部。",
				}}}},
				Form: &schema.FormDef{Elements: []schema.FormElement{
					{ID: "rh_org", Kind: "text", XMm: 22, YMm: 26, WidthMm: 166, HeightMm: 16, Value: "${doc.org}", Style: &schema.Style{FontSize: 22, Bold: bPtr(true), Align: "center", Color: "#DC2626"}},
					{ID: "rh_no", Kind: "text", XMm: 22, YMm: 46, WidthMm: 166, HeightMm: 7, Value: "${doc.docNo}", Style: &schema.Style{FontSize: 10.5, Align: "center", Color: "#0F172A"}},
					{ID: "rh_l1", Kind: "line", XMm: 22, YMm: 55, WidthMm: 166, HeightMm: 0, StrokeColor: "#DC2626", LineWidthMm: 0.9},
					{ID: "rh_l2", Kind: "line", XMm: 22, YMm: 56.8, WidthMm: 166, HeightMm: 0, StrokeColor: "#DC2626", LineWidthMm: 0.25},
					{ID: "rh_t", Kind: "text", XMm: 26, YMm: 66, WidthMm: 158, HeightMm: 16, Value: "${doc.title}", Style: &schema.Style{FontSize: 15.5, Bold: bPtr(true), Align: "center", LineHeight: 1.4}},
					{ID: "rh_to", Kind: "text", XMm: 24, YMm: 88, WidthMm: 162, HeightMm: 8, Value: "${doc.to}", Style: &schema.Style{FontSize: 11.5, Bold: bPtr(true)}},
					{ID: "rh_bd", Kind: "text", XMm: 24, YMm: 98, WidthMm: 162, HeightMm: 110, Value: "${doc.body}", Style: &schema.Style{FontSize: 11, LineHeight: 1.85, Color: "#0F172A"}},
					{ID: "rh_sg", Kind: "text", XMm: 116, YMm: 214, WidthMm: 70, HeightMm: 22, Value: "${doc.signer}", Style: &schema.Style{FontSize: 11, Align: "center", LineHeight: 1.7}},
					{ID: "rh_seal", Kind: "image", XMm: 131, YMm: 202, WidthMm: 40, HeightMm: 40, DataURI: sealURI, Opacity: 0.88, ZIndex: 25},
					{ID: "rh_l3", Kind: "line", XMm: 22, YMm: 258, WidthMm: 166, HeightMm: 0, StrokeColor: "#0F172A", LineWidthMm: 0.4},
					{ID: "rh_cc", Kind: "text", XMm: 22, YMm: 261, WidthMm: 166, HeightMm: 12, Value: "${doc.cc}", Style: &schema.Style{FontSize: 9, Color: "#334155"}},
				}},
			},
		},

		// 37. 荣誉证书 / 培训结业证书（A4 横向 · 红金双框 + 红章 + 二维码）
		{
			ID: "mkt_award_cert", Name: "荣誉表彰 / 培训结业证书（A4 横向）", Category: "合同公文",
			Description: "企业年会表彰或培训结业批量套打证书，红金双层装饰边框、透明公章与防伪验证二维码",
			Tags: []string{"电子红章", "二维码", "套打", "批量合单"},
			Template: &schema.Template{
				SchemaVersion: schema.CurrentSchemaVersion, Mode: schema.ModeForm,
				Name: "荣誉表彰证书", Description: "A4 横向套打证书",
				PageSetup: schema.PageSetup{Paper: schema.PaperA4, Orientation: "landscape"},
				Datasets: []schema.DatasetDef{{Name: "cert", Type: "push", SampleData: []map[string]any{{
					"recipient": "张明远 同志", "award": "2026 年度数字化技术创新金奖", "desc": "在企业核心数字化平台建设与技术攻坚中表现卓越，特发此证，以资鼓励！", "no": "CERT-2026-0001", "date": "二〇二六年十二月三日",
				}}}},
				Form: &schema.FormDef{Elements: []schema.FormElement{
					{ID: "aw_o", Kind: "rect", XMm: 12, YMm: 12, WidthMm: 273, HeightMm: 186, StrokeColor: "#B91C1C", LineWidthMm: 1.4, ZIndex: 1},
					{ID: "aw_i", Kind: "rect", XMm: 16, YMm: 16, WidthMm: 265, HeightMm: 178, StrokeColor: "#D97706", LineWidthMm: 0.45, ZIndex: 2},
					{ID: "aw_t", Kind: "text", XMm: 40, YMm: 30, WidthMm: 217, HeightMm: 22, Value: "荣   誉   证   书", Style: &schema.Style{FontSize: 30, Bold: bPtr(true), Align: "center", Color: "#B91C1C"}},
					{ID: "aw_s", Kind: "text", XMm: 40, YMm: 52, WidthMm: 217, HeightMm: 8, Value: "CERTIFICATE OF HONOR", Style: &schema.Style{FontSize: 11, Align: "center", Color: "#B45309"}},
					{ID: "aw_r", Kind: "text", XMm: 34, YMm: 74, WidthMm: 229, HeightMm: 12, Value: "${cert.recipient}：", Style: &schema.Style{FontSize: 16, Bold: bPtr(true), Color: "#0F172A"}},
					{ID: "aw_b", Kind: "text", XMm: 42, YMm: 92, WidthMm: 213, HeightMm: 38, Value: "荣获「${cert.award}」。${cert.desc}", Style: &schema.Style{FontSize: 13.5, LineHeight: 1.85, Color: "#1E293B"}},
					{ID: "aw_qr", Kind: "qrcode", XMm: 34, YMm: 148, WidthMm: 26, HeightMm: 26, Value: "https://inkgrid.dev/cert/${cert.no}"},
					{ID: "aw_no", Kind: "text", XMm: 64, YMm: 158, WidthMm: 90, HeightMm: 14, Value: "证书编号：${cert.no}\n扫码查验官方电子存证", Style: &schema.Style{FontSize: 8.5, Color: "#64748B", LineHeight: 1.5}},
					{ID: "aw_sg", Kind: "text", XMm: 178, YMm: 148, WidthMm: 84, HeightMm: 28, Value: "集团技术创新评审委员会\n${cert.date}", Style: &schema.Style{FontSize: 12, Align: "center", LineHeight: 1.8}},
					{ID: "aw_seal", Kind: "image", XMm: 200, YMm: 136, WidthMm: 42, HeightMm: 42, DataURI: sealURI, Opacity: 0.88, ZIndex: 25},
				}},
			},
		},

		// 38. 学生期末学业成绩报告单
		{
			ID: "mkt_edu_transcript", Name: "学校期末学业成绩报告单", Category: "教育教务",
			Description: "教务处标准学生学业成绩通知单，不及格红字/优秀绿字自动标色，附各学科得分对比图",
			Tags: []string{"统计图表", "条件高亮", "教育教务"},
			Template: makeStandardGrid(
				"期末学业成绩报告单", "学校教务成绩单与学科分布图", schema.PaperA4, 210, 297, "portrait",
				"明德实验中学 · 2026 秋季学期期末成绩报告单", "姓名：陈思远   班级：高二(3)班   学号：20250318", "学期综合评价：优秀（年级前 8%）", "scores",
				[]map[string]any{
					{"subj": "语文", "full": 150, "score": 124, "avg": 108.5, "rank": "12"},
					{"subj": "数学", "full": 150, "score": 141, "avg": 112.0, "rank": "3"},
					{"subj": "英语", "full": 150, "score": 132, "avg": 115.2, "rank": "8"},
					{"subj": "物理", "full": 100, "score": 94, "avg": 76.4, "rank": "4"},
					{"subj": "化学", "full": 100, "score": 88, "avg": 74.0, "rank": "9"},
					{"subj": "生物", "full": 100, "score": 56, "avg": 71.5, "rank": "38"},
				},
				[]colSpec{
					{title: "学科", field: "subj", widthMm: 36, align: "center"},
					{title: "满分", field: "full", widthMm: 28, align: "center"},
					{
						title: "实得成绩", field: "score", widthMm: 36, align: "right",
						cond: []schema.ConditionalStyle{
							{When: "value < 60", Style: schema.Style{Color: "#DC2626", Bold: bPtr(true)}},
							{When: "value >= 130", Style: schema.Style{Color: "#15803D", Bold: bPtr(true)}},
						},
					},
					{title: "班级均分", field: "avg", widthMm: 36, align: "right", format: "0.0"},
					{title: "高于均分", widthMm: 30, align: "right", format: "0.0", formula: "=C4 - D4"},
					{title: "班排", field: "rank", widthMm: 24, align: "center"},
				},
				2, false, 0, "", "", "班主任评语：数理思维突出，建议下学期重点巩固生物基础模块。   家长签字：________",
				&schema.ChartSpec{Type: "bar", Dataset: "scores", LabelField: "subj", ValueField: "score", Title: "各学科期末得分对比", Color: "#0EA5E9"},
			),
		},

		// 39. 标准化考试准考证 (A5 横向)
		{
			ID: "mkt_exam_card", Name: "全国统一考试准考证（A5 批量合单）", Category: "教育教务",
			Description: "适合批量合单打印的标准化准考证，含考生准考证条码、考场座位号、核验二维码与考场纪律",
			Tags: []string{"条码", "二维码", "套打", "批量合单"},
			Template: &schema.Template{
				SchemaVersion: schema.CurrentSchemaVersion, Mode: schema.ModeForm,
				Name: "考试准考证", Description: "A5 横向标准准考证",
				PageSetup: schema.PageSetup{Paper: schema.PaperA5, Orientation: "landscape"},
				Datasets: []schema.DatasetDef{{Name: "exam", Type: "push", SampleData: []map[string]any{{
					"title": "2026 年全国软件架构师职业技能认证考试", "no": "ZK2026120308192", "name": "周子墨", "idCard": "310110200105124318",
					"site": "上海财经大学国定路校区 阶梯教室 302", "room": "第 08 考场 · 19 号座", "time": "2026-12-20 09:00 - 11:30",
				}}}},
				Form: &schema.FormDef{Elements: []schema.FormElement{
					{ID: "e_f", Kind: "rect", XMm: 8, YMm: 8, WidthMm: 194, HeightMm: 132, StrokeColor: "#1E3A8A", LineWidthMm: 0.5, ZIndex: 1},
					{ID: "e_h", Kind: "rect", XMm: 8, YMm: 8, WidthMm: 194, HeightMm: 18, FillColor: "#EFF6FF", StrokeColor: "#1E3A8A", LineWidthMm: 0.35, ZIndex: 2},
					{ID: "e_t", Kind: "text", XMm: 12, YMm: 11, WidthMm: 186, HeightMm: 12, Value: "${exam.title} · 准考证", Style: &schema.Style{FontSize: 13, Bold: bPtr(true), Align: "center", Color: "#1E3A8A"}, ZIndex: 10},
					{ID: "e_b", Kind: "text", XMm: 14, YMm: 32, WidthMm: 134, HeightMm: 52, Value: "准考证号：${exam.no}\n考生姓名：${exam.name}\n身份证号：${MASK_ID(exam.idCard)}\n考试时间：${exam.time}\n考点地址：${exam.site}\n考场座号：${exam.room}", Style: &schema.Style{FontSize: 10, LineHeight: 1.75}},
					{ID: "e_ph", Kind: "rect", XMm: 158, YMm: 32, WidthMm: 34, HeightMm: 44, StrokeColor: "#94A3B8", LineWidthMm: 0.3, LineStyle: "dashed"},
					{ID: "e_pt", Kind: "text", XMm: 158, YMm: 49, WidthMm: 34, HeightMm: 10, Value: "免冠照片\n贴合区", Style: &schema.Style{FontSize: 8.5, Align: "center", Color: "#94A3B8"}},
					{ID: "e_bc", Kind: "barcode", XMm: 14, YMm: 90, WidthMm: 96, HeightMm: 18, BarcodeFormat: "code128", Value: "${exam.no}", ShowText: true},
					{ID: "e_qr", Kind: "qrcode", XMm: 164, YMm: 86, WidthMm: 24, HeightMm: 24, Value: "EXAM:${exam.no}"},
					{ID: "e_l", Kind: "line", XMm: 12, YMm: 114, WidthMm: 186, HeightMm: 0, StrokeColor: "#CBD5E1", LineWidthMm: 0.25},
					{ID: "e_r", Kind: "text", XMm: 14, YMm: 117, WidthMm: 182, HeightMm: 20, Value: "考场须知：1. 考生须提前 30 分钟凭本准考证和有效身份证原件入场；2. 严禁携带手机及具有无线通信功能的电子设备进入座位。", Style: &schema.Style{FontSize: 8, Color: "#475569", LineHeight: 1.5}},
				}},
			},
		},
	}
}
