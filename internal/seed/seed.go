package seed

import (
	"github.com/tokeny-ai/inkgrid/internal/store"
	"github.com/tokeny-ai/inkgrid/pkg/schema"
)

func boolPtr(b bool) *bool { return &b }

// SeedBuiltins idempotently populates all 12 showcase Chinese enterprise templates.
func SeedBuiltins(st *store.Store) error {
	items := []struct {
		id  string
		tpl *schema.Template
	}{
		{"tpl_builtin_delivery", DeliveryNoteTemplate()},
		{"tpl_builtin_crosstab", CrossTabSalesTemplate()},
		{"tpl_builtin_vat_invoice", VATInvoiceTemplate()},
		{"tpl_builtin_waybill", Waybill100x150Template()},
		{"tpl_builtin_receipt", ThermalReceipt80Template()},
		{"tpl_builtin_balance", DualSideBalanceSheetTemplate()},
		{"tpl_builtin_voucher", AccountingVoucherTemplate()},
		{"tpl_builtin_payslip", PayslipConfidentialTemplate()},
		{"tpl_builtin_hospital_lab", HospitalLabReportTemplate()},
		{"tpl_builtin_mes_card", MESWorkOrderCardTemplate()},
		{"tpl_builtin_contract_seal", ContractSealTemplate()},
		{"tpl_builtin_attendance", AttendanceAndChartTemplate()},
	}
	for _, it := range items {
		if st.HasTemplate(it.id) {
			st.SyncBuiltinTemplate(it.id, it.tpl)
			continue
		}
		it.tpl.Normalize()
		if _, err := st.SaveTemplate(it.id, it.tpl, true); err != nil {
			return err
		}
	}
	st.SanitizeLegacyTemplateJargon()
	return nil
}

// 1. 三联采购送货单（Grid 模式 · 针式二等分 241x140mm · 固定 6 行补空行 + 人民币大写 + 条码 + 页小计）
func DeliveryNoteTemplate() *schema.Template {
	thin := &schema.BorderSide{Width: 0.2, Color: "#334155", Style: "solid"}
	med := &schema.BorderSide{Width: 0.35, Color: "#0F172A", Style: "solid"}
	return &schema.Template{
		SchemaVersion: schema.CurrentSchemaVersion,
		Mode:          schema.ModeGrid,
		Name:          "三联采购送货单（固定行补空行）",
		Description:   "经典针式二等分连续纸（241×140mm），每页严格 6 行明细，不足自动补齐带边框空行，含页小计、人民币大写与单据条码",
		PageSetup: schema.PageSetup{
			Paper:   schema.PaperDot241_2,
			Margins: schema.Margins{Top: 7, Right: 10, Bottom: 7, Left: 10},
		},
		Parameters: []schema.Parameter{
			{Name: "orderNo", Label: "送货单号", Type: "string", DefaultValue: "SH-20261203-0088"},
		},
		Datasets: []schema.DatasetDef{
			{
				Name: "order",
				Type: "push",
				SampleData: []map[string]any{
					{
						"orderNo":  "SH-20261203-0088",
						"customer": "华芯微电子装备（苏州）有限公司",
						"date":     "2026-12-03",
						"contact":  "陈工 13812348899",
						"warehouse": "华东一号智能仓",
					},
				},
			},
			{
				Name: "items",
				Type: "push",
				SampleData: []map[string]any{
					{"sku": "IG-SRV-750", "name": "高响应交流伺服电机 750W 带刹车", "spec": "SGM7J-08AFC6E", "unit": "台", "qty": 4, "price": "2480.00"},
					{"sku": "IG-RED-090", "name": "精密斜齿行星减速机 速比1:10", "spec": "PXW90-10-S2", "unit": "台", "qty": 4, "price": "760.50"},
					{"sku": "IG-CBL-05M", "name": "高柔拖链编码器屏蔽电缆", "spec": "5米/带航空插头", "unit": "根", "qty": 8, "price": "95.00"},
					{"sku": "IG-SEN-012", "name": "光纤光电限位传感器", "spec": "E3X-HD11", "unit": "套", "qty": 12, "price": "185.00"},
				},
			},
		},
		Styles: map[string]schema.Style{
			"title":   {FontSize: 15, Bold: boolPtr(true), Align: "center", Valign: "middle", Color: "#0F172A"},
			"meta":    {FontSize: 8.5, Align: "left", Valign: "middle", Color: "#334155"},
			"metaR":   {Extends: "meta", Align: "right"},
			"th":      {FontSize: 9, Bold: boolPtr(true), Align: "center", Valign: "middle", BgColor: "#F1F5F9", Color: "#0F172A", Border: &schema.BorderSet{All: med}},
			"td":      {FontSize: 8.5, Align: "left", Valign: "middle", Color: "#1E293B", Border: &schema.BorderSet{All: thin}},
			"tdC":     {Extends: "td", Align: "center"},
			"money":   {Extends: "td", Align: "right", Format: "#,##0.00"},
			"summary": {FontSize: 9, Bold: boolPtr(true), Align: "left", Valign: "middle", BgColor: "#F8FAFC", Color: "#0F172A", Border: &schema.BorderSet{All: med}},
			"sumNum":  {Extends: "summary", Align: "right", Format: "¥#,##0.00"},
			"sign":    {FontSize: 8.5, Align: "left", Valign: "middle", Color: "#475569"},
		},
		Grid: &schema.GridDef{
			Columns: []schema.ColumnDef{
				{WidthMm: 12}, {WidthMm: 28}, {WidthMm: 62}, {WidthMm: 34},
				{WidthMm: 13}, {WidthMm: 18}, {WidthMm: 24}, {WidthMm: 30},
			},
			Rows: []schema.RowDef{
				{HeightMm: 11, Band: schema.BandReportHeader},
				{HeightMm: 7.5, Band: schema.BandPageHeader},
				{HeightMm: 8.5, Band: schema.BandPageHeader},
				{HeightMm: 8, Band: schema.BandDetail},
				{HeightMm: 8, Band: schema.BandPageFooter},
				{HeightMm: 9, Band: schema.BandReportFooter},
				{HeightMm: 8, Band: schema.BandPageFooter},
			},
			Pagination: schema.PaginationDef{
				FixedDetailRowsPerPage: 6,
				PadBlankRows:           true,
				BlankRowTemplateRow:    3,
			},
			Cells: []schema.GridCellDef{
				{Row: 0, Col: 0, ColSpan: 6, Kind: schema.CellText, Value: "星辰智能装备有限公司 · 销售送货单", StyleRef: "title"},
				{Row: 0, Col: 6, ColSpan: 2, Kind: schema.CellBarcode, Barcode: &schema.BarcodeSpec{Format: "code128", Value: "${order.orderNo}", ShowText: true}},
				{Row: 1, Col: 0, ColSpan: 4, Kind: schema.CellText, Value: "购货单位：${order.customer}  ${order.contact}  发货仓：${order.warehouse}", StyleRef: "meta"},
				{Row: 1, Col: 4, ColSpan: 4, Kind: schema.CellText, Value: "单号：${order.orderNo}  日期：${order.date}", StyleRef: "metaR"},
				{Row: 2, Col: 0, Kind: schema.CellText, Value: "序号", StyleRef: "th"},
				{Row: 2, Col: 1, Kind: schema.CellText, Value: "物料编码", StyleRef: "th"},
				{Row: 2, Col: 2, Kind: schema.CellText, Value: "物料名称", StyleRef: "th"},
				{Row: 2, Col: 3, Kind: schema.CellText, Value: "规格型号", StyleRef: "th"},
				{Row: 2, Col: 4, Kind: schema.CellText, Value: "单位", StyleRef: "th"},
				{Row: 2, Col: 5, Kind: schema.CellText, Value: "数量", StyleRef: "th"},
				{Row: 2, Col: 6, Kind: schema.CellText, Value: "单价(元)", StyleRef: "th"},
				{Row: 2, Col: 7, Kind: schema.CellText, Value: "金额(元)", StyleRef: "th"},
				{Row: 3, Col: 0, Kind: schema.CellFormula, Formula: "=ROW_NUM()", LeftParent: "B4", StyleRef: "tdC"},
				{Row: 3, Col: 1, Kind: schema.CellField, Binding: &schema.FieldBinding{Dataset: "items", Field: "sku", Mode: "list"}, Expand: schema.ExpandDown, StyleRef: "tdC"},
				{Row: 3, Col: 2, Kind: schema.CellField, Binding: &schema.FieldBinding{Dataset: "items", Field: "name", Mode: "list"}, LeftParent: "B4", StyleRef: "td"},
				{Row: 3, Col: 3, Kind: schema.CellField, Binding: &schema.FieldBinding{Dataset: "items", Field: "spec", Mode: "list"}, LeftParent: "B4", StyleRef: "td"},
				{Row: 3, Col: 4, Kind: schema.CellField, Binding: &schema.FieldBinding{Dataset: "items", Field: "unit", Mode: "list"}, LeftParent: "B4", StyleRef: "tdC"},
				{Row: 3, Col: 5, Kind: schema.CellField, Binding: &schema.FieldBinding{Dataset: "items", Field: "qty", Mode: "list"}, LeftParent: "B4", StyleRef: "money"},
				{Row: 3, Col: 6, Kind: schema.CellField, Binding: &schema.FieldBinding{Dataset: "items", Field: "price", Mode: "list"}, LeftParent: "B4", StyleRef: "money"},
				{Row: 3, Col: 7, Kind: schema.CellFormula, Formula: "=F4 * G4", LeftParent: "B4", StyleRef: "money"},
				{Row: 4, Col: 0, ColSpan: 5, Kind: schema.CellText, Value: "本页小计（第 ${PAGE_NUM()} 页 / 共 ${TOTAL_PAGES()} 页）", StyleRef: "td"},
				{Row: 4, Col: 5, Kind: schema.CellFormula, Formula: "=PAGE_SUM(F4)", StyleRef: "money"},
				{Row: 4, Col: 6, Kind: schema.CellText, Value: "本页金额", StyleRef: "tdC"},
				{Row: 4, Col: 7, Kind: schema.CellFormula, Formula: "=PAGE_SUM(H4)", StyleRef: "money"},
				{Row: 5, Col: 0, ColSpan: 6, Kind: schema.CellFormula, Formula: "=\"合计人民币（大写）：\" + RMB(SUM(H4))", StyleRef: "summary"},
				{Row: 5, Col: 6, Kind: schema.CellText, Value: "总计金额", StyleRef: "summary"},
				{Row: 5, Col: 7, Kind: schema.CellFormula, Formula: "=SUM(H4)", StyleRef: "sumNum"},
				{Row: 6, Col: 0, ColSpan: 8, Kind: schema.CellText, Value: "白联：存根   红联：财务   黄联：客户签收      制单：林晓      复核：_________      客户签收（盖章）：_________", StyleRef: "sign"},
			},
		},
	}
}

// 2. 大区×季度销售动态交叉汇总表（Grid 模式 · 双向父子格 + 斜线表头 + 条件高亮）
func CrossTabSalesTemplate() *schema.Template {
	thin := &schema.BorderSide{Width: 0.2, Color: "#475569", Style: "solid"}
	med := &schema.BorderSide{Width: 0.35, Color: "#1E293B", Style: "solid"}
	return &schema.Template{
		SchemaVersion: schema.CurrentSchemaVersion,
		Mode:          schema.ModeGrid,
		Name:          "大区×季度动态交叉销售报表（斜线表头）",
		Description:   "按大区与城市纵向自动分组、按季度横向展开的销售交叉汇总表，含斜线表头、全国占比与达标预警标色",
		PageSetup: schema.PageSetup{
			Paper:       schema.PaperA4,
			Orientation: "landscape",
			Margins:     schema.Margins{Top: 12, Right: 12, Bottom: 12, Left: 12},
		},
		Datasets: []schema.DatasetDef{
			{
				Name: "sales",
				Type: "push",
				SampleData: []map[string]any{
					{"region": "华东大区", "city": "上海", "quarter": "2026 Q1", "amount": "428500.00"},
					{"region": "华东大区", "city": "上海", "quarter": "2026 Q2", "amount": "512000.50"},
					{"region": "华东大区", "city": "上海", "quarter": "2026 Q3", "amount": "489200.00"},
					{"region": "华东大区", "city": "上海", "quarter": "2026 Q4", "amount": "635000.00"},
					{"region": "华东大区", "city": "杭州", "quarter": "2026 Q1", "amount": "265000.00"},
					{"region": "华东大区", "city": "杭州", "quarter": "2026 Q2", "amount": "318400.00"},
					{"region": "华东大区", "city": "杭州", "quarter": "2026 Q3", "amount": "294000.00"},
					{"region": "华东大区", "city": "杭州", "quarter": "2026 Q4", "amount": "388000.00"},
					{"region": "华东大区", "city": "苏州", "quarter": "2026 Q1", "amount": "195000.00"},
					{"region": "华东大区", "city": "苏州", "quarter": "2026 Q2", "amount": "224000.00"},
					{"region": "华东大区", "city": "苏州", "quarter": "2026 Q3", "amount": "246500.00"},
					{"region": "华东大区", "city": "苏州", "quarter": "2026 Q4", "amount": "289000.00"},
					{"region": "华南大区", "city": "深圳", "quarter": "2026 Q1", "amount": "390000.00"},
					{"region": "华南大区", "city": "深圳", "quarter": "2026 Q2", "amount": "445000.00"},
					{"region": "华南大区", "city": "深圳", "quarter": "2026 Q3", "amount": "472000.00"},
					{"region": "华南大区", "city": "深圳", "quarter": "2026 Q4", "amount": "568000.00"},
					{"region": "华南大区", "city": "广州", "quarter": "2026 Q1", "amount": "168000.00"},
					{"region": "华南大区", "city": "广州", "quarter": "2026 Q2", "amount": "215000.00"},
					{"region": "华南大区", "city": "广州", "quarter": "2026 Q3", "amount": "182000.00"},
					{"region": "华南大区", "city": "广州", "quarter": "2026 Q4", "amount": "248000.00"},
					{"region": "华北大区", "city": "北京", "quarter": "2026 Q1", "amount": "352000.00"},
					{"region": "华北大区", "city": "北京", "quarter": "2026 Q2", "amount": "389000.00"},
					{"region": "华北大区", "city": "北京", "quarter": "2026 Q3", "amount": "410000.00"},
					{"region": "华北大区", "city": "北京", "quarter": "2026 Q4", "amount": "495000.00"},
				},
			},
		},
		Styles: map[string]schema.Style{
			"title":   {FontSize: 16, Bold: boolPtr(true), Align: "center", Valign: "middle", Color: "#0F172A"},
			"sub":     {FontSize: 9, Align: "right", Valign: "middle", Color: "#64748B"},
			"th":      {FontSize: 9.5, Bold: boolPtr(true), Align: "center", Valign: "middle", BgColor: "#EFF6FF", Color: "#1E3A8A", Border: &schema.BorderSet{All: med}},
			"grp":     {FontSize: 9.5, Bold: boolPtr(true), Align: "center", Valign: "middle", BgColor: "#F8FAFC", Color: "#0F172A", Border: &schema.BorderSet{All: thin}},
			"city":    {FontSize: 9, Align: "center", Valign: "middle", Color: "#334155", Border: &schema.BorderSet{All: thin}},
			"money":   {FontSize: 9, Align: "right", Valign: "middle", Format: "#,##0.00", Color: "#0F172A", Border: &schema.BorderSet{All: thin}},
			"rowSum":  {Extends: "money", Bold: boolPtr(true), BgColor: "#F8FAFC"},
			"pct":     {FontSize: 9, Align: "right", Valign: "middle", Format: "0.0%", Color: "#0369A1", Border: &schema.BorderSet{All: thin}},
			"total":   {FontSize: 9.5, Bold: boolPtr(true), Align: "right", Valign: "middle", Format: "¥#,##0.00", BgColor: "#DBEAFE", Color: "#1E3A8A", Border: &schema.BorderSet{All: med}},
			"totalL":  {Extends: "total", Align: "center", Format: ""},
			"rmbRow":  {FontSize: 9.5, Bold: boolPtr(true), Align: "left", Valign: "middle", BgColor: "#F1F5F9", Color: "#0F172A", Border: &schema.BorderSet{All: med}},
		},
		Grid: &schema.GridDef{
			Columns: []schema.ColumnDef{
				{WidthMm: 33}, {WidthMm: 28}, {WidthMm: 37}, {WidthMm: 40}, {WidthMm: 24},
			},
			Rows: []schema.RowDef{
				{HeightMm: 12, Band: schema.BandReportHeader},
				{HeightMm: 7, Band: schema.BandReportHeader},
				{HeightMm: 13, Band: schema.BandPageHeader},
				{HeightMm: 9, Band: schema.BandDetail},
				{HeightMm: 10, Band: schema.BandReportFooter},
				{HeightMm: 9, Band: schema.BandReportFooter},
			},
			Cells: []schema.GridCellDef{
				{Row: 0, Col: 0, ColSpan: 5, Kind: schema.CellText, Value: "2026 年度全国大区 × 季度销售业绩交叉汇总表", StyleRef: "title"},
				{Row: 1, Col: 0, ColSpan: 5, Kind: schema.CellText, Value: "统计口径：含税确认收入（单位：人民币元）  |  红字：<20万预警   绿字：≥50万标杆", StyleRef: "sub"},
				{Row: 2, Col: 0, ColSpan: 2, Kind: schema.CellDiagonal, Diagonal: &schema.DiagonalDef{Titles: []string{"大区 / 城市", "统计季度"}}, StyleRef: "th"},
				{Row: 2, Col: 2, Kind: schema.CellField, Binding: &schema.FieldBinding{Dataset: "sales", Field: "quarter", Mode: "group"}, Expand: schema.ExpandRight, StyleRef: "th"},
				{Row: 2, Col: 3, Kind: schema.CellText, Value: "年度合计", StyleRef: "th"},
				{Row: 2, Col: 4, Kind: schema.CellText, Value: "全国占比", StyleRef: "th"},
				{Row: 3, Col: 0, Kind: schema.CellField, Binding: &schema.FieldBinding{Dataset: "sales", Field: "region", Mode: "group"}, Expand: schema.ExpandDown, StyleRef: "grp"},
				{Row: 3, Col: 1, Kind: schema.CellField, Binding: &schema.FieldBinding{Dataset: "sales", Field: "city", Mode: "group"}, Expand: schema.ExpandDown, LeftParent: "A4", StyleRef: "city"},
				{
					Row: 3, Col: 2, Kind: schema.CellField,
					Binding:    &schema.FieldBinding{Dataset: "sales", Field: "amount", Mode: "summary", SummaryOp: "sum"},
					LeftParent: "B4", TopParent: "C3", StyleRef: "money",
					ConditionalStyles: []schema.ConditionalStyle{
						{When: "value < 200000", Style: schema.Style{Color: "#DC2626", Bold: boolPtr(true)}},
						{When: "value >= 500000", Style: schema.Style{Color: "#15803D", Bold: boolPtr(true)}},
					},
				},
				{Row: 3, Col: 3, Kind: schema.CellFormula, Formula: "=SUM(C4)", LeftParent: "B4", TopParent: "none", StyleRef: "rowSum"},
				{Row: 3, Col: 4, Kind: schema.CellFormula, Formula: "=RATIO(D4, D4)", LeftParent: "B4", TopParent: "none", StyleRef: "pct"},
				{Row: 4, Col: 0, ColSpan: 2, Kind: schema.CellText, Value: "全国季度总计", StyleRef: "totalL"},
				{Row: 4, Col: 2, Kind: schema.CellFormula, Formula: "=SUM(C4)", LeftParent: "none", TopParent: "C3", StyleRef: "total"},
				{Row: 4, Col: 3, Kind: schema.CellFormula, Formula: "=SUM(D4)", LeftParent: "none", TopParent: "none", StyleRef: "total"},
				{Row: 4, Col: 4, Kind: schema.CellText, Value: "100.0%", StyleRef: "totalL"},
				{Row: 5, Col: 0, ColSpan: 5, Kind: schema.CellFormula, Formula: "=\"全国年度销售总额（大写）：\" + RMB(SUM(D4))", LeftParent: "none", TopParent: "none", StyleRef: "rmbRow"},
			},
		},
	}
}

// 3. 增值税专用发票毫米级套打模板（Form 模式 · 240x140mm · 物理坐标精准对齐 + ShrinkToFit + 内联子表）
func VATInvoiceTemplate() *schema.Template {
	return &schema.Template{
		SchemaVersion: schema.CurrentSchemaVersion,
		Mode:          schema.ModeForm,
		Name:          "增值税专用发票（精准套打）",
		Description:   "标准 240×140mm 纸质发票套打定位模板，支持长公司名自动缩字、多行明细分页续打、查验二维码与进纸偏移微调",
		PageSetup: schema.PageSetup{
			Paper:   schema.PaperInvoiceVAT,
			Margins: schema.Margins{Top: 0, Right: 0, Bottom: 0, Left: 0},
		},
		Datasets: []schema.DatasetDef{
			{
				Name: "invoice",
				Type: "push",
				SampleData: []map[string]any{
					{
						"code":       "3100264130",
						"number":     "08914265",
						"date":       "2026年12月03日",
						"buyerName":  "上海申江高端精密数控设备制造股份有限公司",
						"buyerTaxId": "91310115MA1K48X92P",
						"buyerAddr":  "上海市浦东新区张江高科技园区科苑路888号 021-50881234",
						"buyerBank":  "招商银行上海张江支行 121908845610802",
						"sellerName": "墨格软件科技（深圳）有限公司",
						"sellerTax":  "91440300MA5H29Q81C",
						"sellerAddr": "深圳市南山区高新南九道10号 0755-86552211",
						"sellerBank": "中国工商银行深圳高新园支行 4000028819200881234",
						"amountSum":  "24500.00",
						"taxSum":     "3185.00",
						"total":      "27685.00",
						"drawer":     "王思琪",
						"reviewer":   "李明",
						"payee":      "陈芳",
						"verifyUrl":  "01,01,3100264130,08914265,24500.00,20261203,,A8F2",
					},
				},
			},
			{
				Name: "items",
				Type: "push",
				SampleData: []map[string]any{
					{"name": "*软件*企业数字化管理平台年度许可", "spec": "EE-CLUSTER", "unit": "套", "qty": "1", "price": "19500.00", "amount": "19500.00", "rate": "13%", "tax": "2535.00"},
					{"name": "*信息技术服务*私有化信创适配服务", "spec": "年度标准", "unit": "项", "qty": "1", "price": "5000.00", "amount": "5000.00", "rate": "13%", "tax": "650.00"},
				},
			},
		},
		Form: &schema.FormDef{
			Elements: []schema.FormElement{
				// Invoice outer frame (visible for demo; in pure pre-printed mode user can toggle stroke off)
				{ID: "inv_border", Kind: "rect", XMm: 10, YMm: 22, WidthMm: 220, HeightMm: 102, StrokeColor: "#B91C1C", LineWidthMm: 0.35},
				{ID: "inv_title", Kind: "text", XMm: 70, YMm: 7, WidthMm: 100, HeightMm: 10, Value: "增值税专用发票（套打校准样张）", Style: &schema.Style{FontSize: 13, Bold: boolPtr(true), Align: "center", Color: "#B91C1C"}},
				{ID: "inv_qr", Kind: "qrcode", XMm: 13, YMm: 4, WidthMm: 16, HeightMm: 16, Value: "${invoice.verifyUrl}"},
				{ID: "inv_code", Kind: "text", XMm: 168, YMm: 6, WidthMm: 62, HeightMm: 5, Value: "发票代码：${invoice.code}", Style: &schema.Style{FontSize: 8.5, Align: "right", Color: "#0F172A"}},
				{ID: "inv_no", Kind: "text", XMm: 168, YMm: 11, WidthMm: 62, HeightMm: 5, Value: "发票号码：${invoice.number}", Style: &schema.Style{FontSize: 8.5, Bold: boolPtr(true), Align: "right", Color: "#0F172A"}},
				{ID: "inv_date", Kind: "text", XMm: 168, YMm: 16, WidthMm: 62, HeightMm: 5, Value: "开票日期：${invoice.date}", Style: &schema.Style{FontSize: 8.5, Align: "right", Color: "#0F172A"}},
				// Buyer section
				{ID: "inv_sep1", Kind: "line", XMm: 10, YMm: 46, WidthMm: 220, HeightMm: 0, StrokeColor: "#B91C1C", LineWidthMm: 0.25},
				{ID: "buyer_lbl", Kind: "text", XMm: 12, YMm: 24, WidthMm: 22, HeightMm: 20, Value: "购买方信息", Style: &schema.Style{FontSize: 8, Bold: boolPtr(true), Align: "center", Valign: "middle", Color: "#B91C1C"}},
				{ID: "buyer_name", Kind: "text", XMm: 36, YMm: 24, WidthMm: 102, HeightMm: 5, Value: "名称：${invoice.buyerName}", Style: &schema.Style{FontSize: 8.5, ShrinkToFit: boolPtr(true)}},
				{ID: "buyer_tax", Kind: "text", XMm: 36, YMm: 29.5, WidthMm: 102, HeightMm: 5, Value: "税号：${invoice.buyerTaxId}", Style: &schema.Style{FontSize: 8.5}},
				{ID: "buyer_addr", Kind: "text", XMm: 36, YMm: 35, WidthMm: 102, HeightMm: 5, Value: "地址电话：${invoice.buyerAddr}", Style: &schema.Style{FontSize: 8, ShrinkToFit: boolPtr(true)}},
				{ID: "buyer_bank", Kind: "text", XMm: 36, YMm: 40.5, WidthMm: 102, HeightMm: 5, Value: "开户行及账号：${invoice.buyerBank}", Style: &schema.Style{FontSize: 8, ShrinkToFit: boolPtr(true)}},
				// Inline detail table
				{
					ID: "inv_items", Kind: "table", XMm: 11, YMm: 47, WidthMm: 218, HeightMm: 44,
					Dataset: "items", ShowHeader: true, HeaderHeightMm: 6.5, RowHeightMm: 6.5,
					MaxRowsPerPage: 6, OverflowBehavior: "paginate",
					HeaderStyle: &schema.Style{FontSize: 8.5, Bold: boolPtr(true), Align: "center", Color: "#B91C1C", BgColor: "#FEF2F2", Border: &schema.BorderSet{Bottom: &schema.BorderSide{Width: 0.25, Color: "#B91C1C"}}},
					Columns: []schema.FormTableColumn{
						{Title: "货物或应税劳务、服务名称", WidthMm: 66, Value: "${name}", Style: &schema.Style{FontSize: 8.5, ShrinkToFit: boolPtr(true)}},
						{Title: "规格型号", WidthMm: 26, Value: "${spec}", Style: &schema.Style{FontSize: 8.5, Align: "center"}},
						{Title: "单位", WidthMm: 14, Value: "${unit}", Style: &schema.Style{FontSize: 8.5, Align: "center"}},
						{Title: "数量", WidthMm: 18, Value: "${qty}", Style: &schema.Style{FontSize: 8.5, Align: "right"}},
						{Title: "单价", WidthMm: 26, Value: "${price}", Style: &schema.Style{FontSize: 8.5, Align: "right", Format: "#,##0.00"}},
						{Title: "金额", WidthMm: 28, Value: "${amount}", Style: &schema.Style{FontSize: 8.5, Align: "right", Format: "#,##0.00"}},
						{Title: "税率", WidthMm: 14, Value: "${rate}", Style: &schema.Style{FontSize: 8.5, Align: "center"}},
						{Title: "税额", WidthMm: 26, Value: "${tax}", Style: &schema.Style{FontSize: 8.5, Align: "right", Format: "#,##0.00"}},
					},
				},
				// Totals bar
				{ID: "inv_sep2", Kind: "line", XMm: 10, YMm: 93, WidthMm: 220, HeightMm: 0, StrokeColor: "#B91C1C", LineWidthMm: 0.25},
				{ID: "inv_rmb", Kind: "text", XMm: 14, YMm: 94.5, WidthMm: 138, HeightMm: 6.5, Value: "价税合计（大写）：${RMB(invoice.total)}", Style: &schema.Style{FontSize: 9.5, Bold: boolPtr(true)}},
				{ID: "inv_num", Kind: "text", XMm: 158, YMm: 94.5, WidthMm: 68, HeightMm: 6.5, Value: "（小写）¥${FORMAT_NUM(invoice.total, '#,##0.00')}", Style: &schema.Style{FontSize: 9.5, Bold: boolPtr(true), Align: "right"}},
				{ID: "inv_sep3", Kind: "line", XMm: 10, YMm: 102, WidthMm: 220, HeightMm: 0, StrokeColor: "#B91C1C", LineWidthMm: 0.25},
				// Seller section
				{ID: "seller_lbl", Kind: "text", XMm: 12, YMm: 103, WidthMm: 22, HeightMm: 19, Value: "销售方信息", Style: &schema.Style{FontSize: 8, Bold: boolPtr(true), Align: "center", Valign: "middle", Color: "#B91C1C"}},
				{ID: "seller_name", Kind: "text", XMm: 36, YMm: 103.5, WidthMm: 112, HeightMm: 4.8, Value: "名称：${invoice.sellerName}", Style: &schema.Style{FontSize: 8.5}},
				{ID: "seller_tax", Kind: "text", XMm: 36, YMm: 108.5, WidthMm: 112, HeightMm: 4.8, Value: "税号：${invoice.sellerTax}", Style: &schema.Style{FontSize: 8.5}},
				{ID: "seller_addr", Kind: "text", XMm: 36, YMm: 113.5, WidthMm: 112, HeightMm: 4.8, Value: "地址电话：${invoice.sellerAddr}", Style: &schema.Style{FontSize: 8}},
				{ID: "seller_bank", Kind: "text", XMm: 36, YMm: 118.5, WidthMm: 112, HeightMm: 4.8, Value: "开户行：${invoice.sellerBank}", Style: &schema.Style{FontSize: 8}},
				// Footer signatures
				{ID: "inv_sign", Kind: "text", XMm: 12, YMm: 126.5, WidthMm: 216, HeightMm: 6, Value: "收款人：${invoice.payee}          复核：${invoice.reviewer}          开票人：${invoice.drawer}          销售方（章）：", Style: &schema.Style{FontSize: 8.5, Color: "#334155"}},
			},
		},
	}
}

// 4. WMS 100×150mm 电子物流面单（Form 模式 · 矢量 Code128 + QRCode）
func Waybill100x150Template() *schema.Template {
	return &schema.Template{
		SchemaVersion: schema.CurrentSchemaVersion,
		Mode:          schema.ModeForm,
		Name:          "WMS 物流电子面单（100×150mm）",
		Description:   "标准 100×150mm 快递热敏电子面单，含醒目三段码、运单条形码、签收溯源二维码与收寄件人手机号脱敏",
		PageSetup: schema.PageSetup{
			Paper:   schema.PaperLabel100150,
			Margins: schema.Margins{Top: 0, Right: 0, Bottom: 0, Left: 0},
		},
		Datasets: []schema.DatasetDef{
			{
				Name: "waybill",
				Type: "push",
				SampleData: []map[string]any{
					{
						"carrier":     "墨格极速达",
						"serviceType": "次晨达 · 陆空联运",
						"routeCode":   "021-E08-312",
						"waybillNo":   "IG8826120309412",
						"receiver":    "林知远",
						"recvPhone":   "13918886621",
						"recvAddr":    "上海市徐汇区漕河泾开发区桂平路418号 A座1206室",
						"sender":      "华南智能中心仓",
						"sendPhone":   "13500112233",
						"sendAddr":    "广东省深圳市宝安区机场南物流园 B3栋",
						"weight":      "2.45 KG",
						"goods":       "工业自动化控制模块 × 2（易碎轻放）",
						"orderNo":     "WMS-OUT-20261203-042",
					},
				},
			},
		},
		Form: &schema.FormDef{
			Elements: []schema.FormElement{
				{ID: "wb_frame", Kind: "rect", XMm: 3, YMm: 3, WidthMm: 94, HeightMm: 144, StrokeColor: "#0F172A", LineWidthMm: 0.45},
				{ID: "wb_brand", Kind: "text", XMm: 6, YMm: 5.5, WidthMm: 48, HeightMm: 8, Value: "${waybill.carrier}", Style: &schema.Style{FontSize: 14, Bold: boolPtr(true)}},
				{ID: "wb_srv", Kind: "text", XMm: 54, YMm: 6.5, WidthMm: 40, HeightMm: 6, Value: "${waybill.serviceType}", Style: &schema.Style{FontSize: 8.5, Bold: boolPtr(true), Align: "right", Color: "#0F172A"}},
				{ID: "wb_l1", Kind: "line", XMm: 3, YMm: 15, WidthMm: 94, HeightMm: 0, StrokeColor: "#0F172A", LineWidthMm: 0.4},
				{ID: "wb_route", Kind: "text", XMm: 5, YMm: 16.5, WidthMm: 90, HeightMm: 13, Value: "${waybill.routeCode}", Style: &schema.Style{FontSize: 22, Bold: boolPtr(true), Align: "center", Valign: "middle"}},
				{ID: "wb_l2", Kind: "line", XMm: 3, YMm: 31, WidthMm: 94, HeightMm: 0, StrokeColor: "#0F172A", LineWidthMm: 0.4},
				{ID: "wb_bc", Kind: "barcode", XMm: 8, YMm: 33.5, WidthMm: 84, HeightMm: 20, BarcodeFormat: "code128", Value: "${waybill.waybillNo}", ShowText: true},
				{ID: "wb_l3", Kind: "line", XMm: 3, YMm: 56, WidthMm: 94, HeightMm: 0, StrokeColor: "#0F172A", LineWidthMm: 0.35},
				{ID: "wb_recv_tag", Kind: "rect", XMm: 6, YMm: 59, WidthMm: 8, HeightMm: 8, FillColor: "#0F172A"},
				{ID: "wb_recv_t", Kind: "text", XMm: 6, YMm: 59, WidthMm: 8, HeightMm: 8, Value: "收", Style: &schema.Style{FontSize: 10, Bold: boolPtr(true), Align: "center", Valign: "middle", Color: "#FFFFFF"}},
				{ID: "wb_recv_n", Kind: "text", XMm: 16, YMm: 58.5, WidthMm: 78, HeightMm: 6, Value: "${waybill.receiver}   ${MASK_PHONE(waybill.recvPhone)}", Style: &schema.Style{FontSize: 10.5, Bold: boolPtr(true)}},
				{ID: "wb_recv_a", Kind: "text", XMm: 16, YMm: 65, WidthMm: 78, HeightMm: 14, Value: "${waybill.recvAddr}", Style: &schema.Style{FontSize: 9, Wrap: boolPtr(true)}},
				{ID: "wb_l4", Kind: "line", XMm: 3, YMm: 81, WidthMm: 94, HeightMm: 0, StrokeColor: "#475569", LineWidthMm: 0.25, LineStyle: "dashed"},
				{ID: "wb_send", Kind: "text", XMm: 6, YMm: 83, WidthMm: 88, HeightMm: 12, Value: "寄：${waybill.sender}  ${MASK_PHONE(waybill.sendPhone)}\n${waybill.sendAddr}", Style: &schema.Style{FontSize: 8, Color: "#334155", Wrap: boolPtr(true)}},
				{ID: "wb_l5", Kind: "line", XMm: 3, YMm: 97, WidthMm: 94, HeightMm: 0, StrokeColor: "#0F172A", LineWidthMm: 0.35},
				{ID: "wb_goods", Kind: "text", XMm: 6, YMm: 100, WidthMm: 60, HeightMm: 22, Value: "托寄物：${waybill.goods}\n计费重量：${waybill.weight}\n出库单号：${waybill.orderNo}", Style: &schema.Style{FontSize: 8.5, Wrap: boolPtr(true)}},
				{ID: "wb_qr", Kind: "qrcode", XMm: 69, YMm: 100, WidthMm: 25, HeightMm: 25, Value: "https://inkgrid.dev/track/${waybill.waybillNo}"},
				{ID: "wb_l6", Kind: "line", XMm: 3, YMm: 129, WidthMm: 94, HeightMm: 0, StrokeColor: "#0F172A", LineWidthMm: 0.25},
				{ID: "wb_sign", Kind: "text", XMm: 6, YMm: 132, WidthMm: 88, HeightMm: 12, Value: "签收人：____________   日期：2026年___月___日\n提示：请当面验视外包装完好后签收", Style: &schema.Style{FontSize: 8, Color: "#475569"}},
			},
		},
	}
}

// 5. 80mm 热敏收银小票（Form 连续纸自动撑高模式）
func ThermalReceipt80Template() *schema.Template {
	return &schema.Template{
		SchemaVersion: schema.CurrentSchemaVersion,
		Mode:          schema.ModeForm,
		Name:          "80mm 智慧零售热敏小票（连续纸）",
		Description:   "80mm 连续热敏小票纸，商品明细按行自动延展，底部合计金额、找零与自助开票二维码自动顺延",
		PageSetup: schema.PageSetup{
			Paper:      schema.PaperThermal80,
			Continuous: true,
			Margins:    schema.Margins{Top: 3, Right: 3, Bottom: 5, Left: 3},
		},
		Datasets: []schema.DatasetDef{
			{
				Name: "receipt",
				Type: "push",
				SampleData: []map[string]any{
					{
						"store":   "墨格鲜选 · 科技园旗舰店",
						"orderNo": "POS202612030198",
						"time":    "2026-12-03 12:34:20",
						"cashier": "108号收银员",
						"total":   "136.50",
						"paid":    "136.50",
						"payType": "微信支付",
					},
				},
			},
			{
				Name: "items",
				Type: "push",
				SampleData: []map[string]any{
					{"name": "手冲埃塞俄比亚冷萃咖啡", "qty": "2", "amount": "56.00"},
					{"name": "法式黄油羊角可颂", "qty": "2", "amount": "32.00"},
					{"name": "有机蓝莓酸奶杯", "qty": "1", "amount": "28.50"},
					{"name": "鲜切芒果盒", "qty": "1", "amount": "20.00"},
				},
			},
		},
		Form: &schema.FormDef{
			Elements: []schema.FormElement{
				{ID: "rc_title", Kind: "text", XMm: 4, YMm: 4, WidthMm: 72, HeightMm: 7, Value: "${receipt.store}", Style: &schema.Style{FontSize: 11.5, Bold: boolPtr(true), Align: "center"}},
				{ID: "rc_meta", Kind: "text", XMm: 4, YMm: 12, WidthMm: 72, HeightMm: 11, Value: "单号：${receipt.orderNo}\n时间：${receipt.time}\n收银：${receipt.cashier}", Style: &schema.Style{FontSize: 8, Color: "#334155"}},
				{ID: "rc_l1", Kind: "line", XMm: 4, YMm: 24, WidthMm: 72, HeightMm: 0, StrokeColor: "#0F172A", LineWidthMm: 0.25, LineStyle: "dashed"},
				{
					ID: "rc_table", Kind: "table", XMm: 4, YMm: 26, WidthMm: 72, HeightMm: 18,
					Dataset: "items", ShowHeader: true, HeaderHeightMm: 5.5, RowHeightMm: 5.5,
					OverflowBehavior: "grow",
					HeaderStyle:      &schema.Style{FontSize: 8, Bold: boolPtr(true), Align: "left"},
					Columns: []schema.FormTableColumn{
						{Title: "品名", WidthMm: 44, Value: "${name}", Style: &schema.Style{FontSize: 8}},
						{Title: "数量", WidthMm: 10, Value: "${qty}", Style: &schema.Style{FontSize: 8, Align: "center"}},
						{Title: "小计", WidthMm: 18, Value: "${amount}", Style: &schema.Style{FontSize: 8, Align: "right", Format: "#,##0.00"}},
					},
				},
				{ID: "rc_l2", Kind: "line", XMm: 4, YMm: 46, WidthMm: 72, HeightMm: 0, StrokeColor: "#0F172A", LineWidthMm: 0.25, LineStyle: "dashed"},
				{ID: "rc_sum", Kind: "text", XMm: 4, YMm: 48, WidthMm: 72, HeightMm: 10, Value: "应收合计：¥${receipt.total}\n${receipt.payType}实付：¥${receipt.paid}", Style: &schema.Style{FontSize: 9.5, Bold: boolPtr(true), Align: "right"}},
				{ID: "rc_qr", Kind: "qrcode", XMm: 27, YMm: 61, WidthMm: 26, HeightMm: 26, Value: "https://inkgrid.dev/invoice/${receipt.orderNo}"},
				{ID: "rc_tip", Kind: "text", XMm: 4, YMm: 89, WidthMm: 72, HeightMm: 8, Value: "扫码 30 秒自助开具电子发票\n谢谢惠顾，欢迎再次光临！", Style: &schema.Style{FontSize: 8, Align: "center", Color: "#475569"}},
			},
		},
	}
}

// 6. 集团月度资产负债双源并排报表（Grid 模式 · 左右两个独立数据集同表并排展开！）
func DualSideBalanceSheetTemplate() *schema.Template {
	thin := &schema.BorderSide{Width: 0.2, Color: "#475569", Style: "solid"}
	med := &schema.BorderSide{Width: 0.35, Color: "#0F172A", Style: "solid"}
	return &schema.Template{
		SchemaVersion: schema.CurrentSchemaVersion,
		Mode:          schema.ModeGrid,
		Name:          "月度资产负债表（会企01表）",
		Description:   "标准左右分栏资产负债表：左侧展示资产项目、右侧展示负债与所有者权益，独立汇总并自动核对资产平衡",
		PageSetup: schema.PageSetup{
			Paper:       schema.PaperA4,
			Orientation: "landscape",
			Margins:     schema.Margins{Top: 12, Right: 12, Bottom: 12, Left: 12},
		},
		Datasets: []schema.DatasetDef{
			{
				Name: "assets",
				Type: "push",
				SampleData: []map[string]any{
					{"item": "货币资金", "begin": "12500000.00", "end": "14820000.00"},
					{"item": "应收账款", "begin": "6420000.00", "end": "7150000.00"},
					{"item": "存货", "begin": "4380000.00", "end": "4920000.00"},
					{"item": "固定资产净值", "begin": "18200000.00", "end": "19600000.00"},
					{"item": "无形资产与研发资本化", "begin": "3500000.00", "end": "4110000.00"},
				},
			},
			{
				Name: "liabilities",
				Type: "push",
				SampleData: []map[string]any{
					{"item": "短期借款", "begin": "4000000.00", "end": "3500000.00"},
					{"item": "应付账款", "begin": "5120000.00", "end": "5840000.00"},
					{"item": "应付职工薪酬与应交税费", "begin": "1880000.00", "end": "2260000.00"},
					{"item": "实收资本（股本）", "begin": "20000000.00", "end": "20000000.00"},
					{"item": "未分配利润与盈余公积", "begin": "14000000.00", "end": "19000000.00"},
				},
			},
		},
		Styles: map[string]schema.Style{
			"title": {FontSize: 16, Bold: boolPtr(true), Align: "center", Valign: "middle", Color: "#0F172A"},
			"sub":   {FontSize: 9, Align: "right", Valign: "middle", Color: "#475569"},
			"th":    {FontSize: 9.5, Bold: boolPtr(true), Align: "center", Valign: "middle", BgColor: "#F1F5F9", Color: "#0F172A", Border: &schema.BorderSet{All: med}},
			"td":    {FontSize: 9, Align: "left", Valign: "middle", Border: &schema.BorderSet{All: thin}},
			"money": {Extends: "td", Align: "right", Format: "#,##0.00"},
			"sum":   {FontSize: 9.5, Bold: boolPtr(true), Align: "right", Valign: "middle", Format: "#,##0.00", BgColor: "#F8FAFC", Border: &schema.BorderSet{All: med}},
			"sumL":  {Extends: "sum", Align: "left", Format: ""},
		},
		Grid: &schema.GridDef{
			Columns: []schema.ColumnDef{
				{WidthMm: 52.5}, {WidthMm: 42}, {WidthMm: 42},
				{WidthMm: 52.5}, {WidthMm: 42}, {WidthMm: 42},
			},
			Rows: []schema.RowDef{
				{HeightMm: 12, Band: schema.BandReportHeader},
				{HeightMm: 7, Band: schema.BandReportHeader},
				{HeightMm: 9, Band: schema.BandPageHeader},
				{HeightMm: 8.5, Band: schema.BandDetail},
				{HeightMm: 9.5, Band: schema.BandReportFooter},
			},
			Cells: []schema.GridCellDef{
				{Row: 0, Col: 0, ColSpan: 6, Kind: schema.CellText, Value: "资 产 负 债 表（2026年11月30日）", StyleRef: "title"},
				{Row: 1, Col: 0, ColSpan: 3, Kind: schema.CellText, Value: "编制单位：墨格科技集团合并口径", StyleRef: "sub"},
				{Row: 1, Col: 3, ColSpan: 3, Kind: schema.CellText, Value: "会企01表   单位：人民币元", StyleRef: "sub"},
				{Row: 2, Col: 0, Kind: schema.CellText, Value: "资 产 项 目", StyleRef: "th"},
				{Row: 2, Col: 1, Kind: schema.CellText, Value: "年初余额", StyleRef: "th"},
				{Row: 2, Col: 2, Kind: schema.CellText, Value: "期末余额", StyleRef: "th"},
				{Row: 2, Col: 3, Kind: schema.CellText, Value: "负债和所有者权益", StyleRef: "th"},
				{Row: 2, Col: 4, Kind: schema.CellText, Value: "年初余额", StyleRef: "th"},
				{Row: 2, Col: 5, Kind: schema.CellText, Value: "期末余额", StyleRef: "th"},
				// Left independent dataset: assets (LeftParent: "none")
				{Row: 3, Col: 0, Kind: schema.CellField, Binding: &schema.FieldBinding{Dataset: "assets", Field: "item", Mode: "list"}, Expand: schema.ExpandDown, LeftParent: "none", StyleRef: "td"},
				{Row: 3, Col: 1, Kind: schema.CellField, Binding: &schema.FieldBinding{Dataset: "assets", Field: "begin", Mode: "list"}, LeftParent: "A4", StyleRef: "money"},
				{Row: 3, Col: 2, Kind: schema.CellField, Binding: &schema.FieldBinding{Dataset: "assets", Field: "end", Mode: "list"}, LeftParent: "A4", StyleRef: "money"},
				// Right independent dataset: liabilities (LeftParent: "none" breaks dependence on left side!)
				{Row: 3, Col: 3, Kind: schema.CellField, Binding: &schema.FieldBinding{Dataset: "liabilities", Field: "item", Mode: "list"}, Expand: schema.ExpandDown, LeftParent: "none", StyleRef: "td"},
				{Row: 3, Col: 4, Kind: schema.CellField, Binding: &schema.FieldBinding{Dataset: "liabilities", Field: "begin", Mode: "list"}, LeftParent: "D4", StyleRef: "money"},
				{Row: 3, Col: 5, Kind: schema.CellField, Binding: &schema.FieldBinding{Dataset: "liabilities", Field: "end", Mode: "list"}, LeftParent: "D4", StyleRef: "money"},
				// Totals
				{Row: 4, Col: 0, Kind: schema.CellText, Value: "资产总计", StyleRef: "sumL"},
				{Row: 4, Col: 1, Kind: schema.CellFormula, Formula: "=SUM(B4)", StyleRef: "sum"},
				{Row: 4, Col: 2, Kind: schema.CellFormula, Formula: "=SUM(C4)", StyleRef: "sum"},
				{Row: 4, Col: 3, Kind: schema.CellText, Value: "负债和所有者权益总计", StyleRef: "sumL"},
				{Row: 4, Col: 4, Kind: schema.CellFormula, Formula: "=SUM(E4)", StyleRef: "sum"},
				{Row: 4, Col: 5, Kind: schema.CellFormula, Formula: "=SUM(F4)", StyleRef: "sum"},
			},
		},
	}
}
