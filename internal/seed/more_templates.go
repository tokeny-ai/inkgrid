package seed

import (
	"database/sql"
	"path/filepath"

	_ "modernc.org/sqlite"

	"github.com/tokeny-ai/inkgrid/internal/store"
	"github.com/tokeny-ai/inkgrid/pkg/schema"
)

// SeedDemoERPDatabase creates a ready-to-query SQLite business DB on local disk so every container/pod
// can test Pull SQL + Introspect + AI Agent immediately, then registers ds_demo_erp in Store if absent.
func SeedDemoERPDatabase(st *store.Store, dataDir string) error {
	dbPath := filepath.Join(dataDir, "demo_erp.db")
	db, err := sql.Open("sqlite", dbPath)
	if err != nil {
		return err
	}
	defer db.Close()

	stmts := []string{
		`CREATE TABLE IF NOT EXISTS regional_sales (
			id INTEGER PRIMARY KEY,
			region TEXT NOT NULL,
			city TEXT NOT NULL,
			quarter TEXT NOT NULL,
			amount REAL NOT NULL
		);`,
		`CREATE TABLE IF NOT EXISTS purchase_orders (
			order_no TEXT PRIMARY KEY,
			supplier TEXT NOT NULL,
			order_date TEXT NOT NULL,
			total_amount REAL NOT NULL,
			status TEXT NOT NULL
		);`,
		`DELETE FROM regional_sales;`,
		`INSERT INTO regional_sales (region, city, quarter, amount) VALUES
			('华东大区','上海','2026 Q1',428500),('华东大区','上海','2026 Q2',512000.5),
			('华东大区','杭州','2026 Q1',265000),('华东大区','杭州','2026 Q2',318400),
			('华南大区','深圳','2026 Q1',390000),('华南大区','深圳','2026 Q2',445000),
			('华北大区','北京','2026 Q1',352000),('华北大区','北京','2026 Q2',410000);`,
		`DELETE FROM purchase_orders;`,
		`INSERT INTO purchase_orders (order_no, supplier, order_date, total_amount, status) VALUES
			('PO-2026-101','星辰智能装备有限公司','2026-12-01',128400.00,'已入库'),
			('PO-2026-102','华芯微电子（苏州）有限公司','2026-12-02',64250.50,'质检中'),
			('PO-2026-103','精工传动科技股份有限公司','2026-12-03',93500.00,'待发货');`,
	}
	for _, q := range stmts {
		if _, err := db.Exec(q); err != nil {
			return err
		}
	}

	existing, _ := st.ListDatasources(true)
	for _, ds := range existing {
		if ds.ID == store.DemoDatasourceID {
			return nil
		}
	}
	_, err = st.SaveDatasource(store.DemoDatasourceID, "内置演示业务数据（采购与销售）", "sqlite", map[string]any{
		"path": dbPath,
	})
	return err
}

// 7. 标准财务记账凭证（210×120mm · Grid 模式 · 固定 5 行补空行 + 借贷平衡 + 人民币大写）
func AccountingVoucherTemplate() *schema.Template {
	thin := &schema.BorderSide{Width: 0.2, Color: "#334155", Style: "solid"}
	med := &schema.BorderSide{Width: 0.35, Color: "#0F172A", Style: "solid"}
	return &schema.Template{
		SchemaVersion: schema.CurrentSchemaVersion,
		Mode:          schema.ModeGrid,
		Name:          "标准财务记账凭证（会计凭证纸）",
		Description:   "标准 210×120mm 财务记账凭证，固定 5 行分录自动补空行，自动校验借方合计=贷方合计与人民币大写",
		PageSetup: schema.PageSetup{
			Paper:    schema.PaperCustom,
			WidthMm:  210,
			HeightMm: 120,
			Margins:  schema.Margins{Top: 7, Right: 10, Bottom: 7, Left: 10},
		},
		Datasets: []schema.DatasetDef{
			{
				Name: "voucher",
				Type: "push",
				SampleData: []map[string]any{
					{"company": "墨格科技（上海）有限公司", "wordNo": "记-0042", "date": "2026-12-03", "attachments": "3"},
				},
			},
			{
				Name: "entries",
				Type: "push",
				SampleData: []map[string]any{
					{"summary": "收到华芯微电子项目首付款", "account": "1002 银行存款", "subAccount": "招商银行张江支行", "debit": "56500.00", "credit": "0"},
					{"summary": "确认技术服务收入（税率6%）", "account": "6001 主营业务收入", "subAccount": "企业版授权收入", "debit": "0", "credit": "53301.89"},
					{"summary": "计提增值税销项税额", "account": "2221 应交税费", "subAccount": "应交增值税-销项税额", "debit": "0", "credit": "3198.11"},
				},
			},
		},
		Styles: map[string]schema.Style{
			"title": {FontSize: 15, Bold: boolPtr(true), Align: "center", Valign: "middle", Color: "#0F172A"},
			"meta":  {FontSize: 8.5, Align: "left", Valign: "middle", Color: "#334155"},
			"metaR": {Extends: "meta", Align: "right"},
			"th":    {FontSize: 9, Bold: boolPtr(true), Align: "center", Valign: "middle", BgColor: "#F8FAFC", Border: &schema.BorderSet{All: med}},
			"td":    {FontSize: 8.5, Align: "left", Valign: "middle", Border: &schema.BorderSet{All: thin}},
			"money": {Extends: "td", Align: "right", Format: "#,##0.00"},
			"sum":   {FontSize: 9, Bold: boolPtr(true), Align: "left", Valign: "middle", BgColor: "#F1F5F9", Border: &schema.BorderSet{All: med}},
			"sumM":  {Extends: "sum", Align: "right", Format: "¥#,##0.00"},
			"sign":  {FontSize: 8.5, Align: "left", Valign: "middle", Color: "#475569"},
		},
		Grid: &schema.GridDef{
			Columns: []schema.ColumnDef{{WidthMm: 52}, {WidthMm: 36}, {WidthMm: 42}, {WidthMm: 30}, {WidthMm: 30}},
			Rows: []schema.RowDef{
				{HeightMm: 11, Band: schema.BandReportHeader},
				{HeightMm: 7, Band: schema.BandPageHeader},
				{HeightMm: 8.5, Band: schema.BandPageHeader},
				{HeightMm: 8.5, Band: schema.BandDetail},
				{HeightMm: 9.5, Band: schema.BandReportFooter},
				{HeightMm: 8, Band: schema.BandPageFooter},
			},
			Pagination: schema.PaginationDef{
				FixedDetailRowsPerPage: 5,
				PadBlankRows:           true,
				BlankRowTemplateRow:    3,
			},
			Cells: []schema.GridCellDef{
				{Row: 0, Col: 0, ColSpan: 5, Kind: schema.CellText, Value: "记   账   凭   证", StyleRef: "title"},
				{Row: 1, Col: 0, ColSpan: 2, Kind: schema.CellText, Value: "核算单位：${voucher.company}", StyleRef: "meta"},
				{Row: 1, Col: 2, Kind: schema.CellText, Value: "日期：${voucher.date}", StyleRef: "meta"},
				{Row: 1, Col: 3, ColSpan: 2, Kind: schema.CellText, Value: "凭证字号：${voucher.wordNo}   附单据 ${voucher.attachments} 张", StyleRef: "metaR"},
				{Row: 2, Col: 0, Kind: schema.CellText, Value: "摘  要", StyleRef: "th"},
				{Row: 2, Col: 1, Kind: schema.CellText, Value: "总账科目", StyleRef: "th"},
				{Row: 2, Col: 2, Kind: schema.CellText, Value: "明细科目", StyleRef: "th"},
				{Row: 2, Col: 3, Kind: schema.CellText, Value: "借方金额(元)", StyleRef: "th"},
				{Row: 2, Col: 4, Kind: schema.CellText, Value: "贷方金额(元)", StyleRef: "th"},
				{Row: 3, Col: 0, Kind: schema.CellField, Binding: &schema.FieldBinding{Dataset: "entries", Field: "summary", Mode: "list"}, Expand: schema.ExpandDown, StyleRef: "td"},
				{Row: 3, Col: 1, Kind: schema.CellField, Binding: &schema.FieldBinding{Dataset: "entries", Field: "account", Mode: "list"}, LeftParent: "A4", StyleRef: "td"},
				{Row: 3, Col: 2, Kind: schema.CellField, Binding: &schema.FieldBinding{Dataset: "entries", Field: "subAccount", Mode: "list"}, LeftParent: "A4", StyleRef: "td"},
				{Row: 3, Col: 3, Kind: schema.CellField, Binding: &schema.FieldBinding{Dataset: "entries", Field: "debit", Mode: "list"}, LeftParent: "A4", StyleRef: "money"},
				{Row: 3, Col: 4, Kind: schema.CellField, Binding: &schema.FieldBinding{Dataset: "entries", Field: "credit", Mode: "list"}, LeftParent: "A4", StyleRef: "money"},
				{Row: 4, Col: 0, ColSpan: 3, Kind: schema.CellFormula, Formula: "=\"合  计：\" + RMB(SUM(D4))", StyleRef: "sum"},
				{Row: 4, Col: 3, Kind: schema.CellFormula, Formula: "=SUM(D4)", StyleRef: "sumM"},
				{Row: 4, Col: 4, Kind: schema.CellFormula, Formula: "=SUM(E4)", StyleRef: "sumM"},
				{Row: 5, Col: 0, ColSpan: 5, Kind: schema.CellText, Value: "会计主管：周敏      记账：吴磊      出纳：陈芳      审核：李明      制单：王思琪", StyleRef: "sign"},
			},
		},
	}
}

// 8. 企业保密工资条（Grid 模式 · 隐私脱敏 MASK_ID + 自动算实发 + 防泄密水印）
func PayslipConfidentialTemplate() *schema.Template {
	thin := &schema.BorderSide{Width: 0.2, Color: "#475569", Style: "solid"}
	med := &schema.BorderSide{Width: 0.3, Color: "#1E293B", Style: "solid"}
	return &schema.Template{
		SchemaVersion: schema.CurrentSchemaVersion,
		Mode:          schema.ModeGrid,
		Name:          "企业保密薪酬汇总表（脱敏 + 水印）",
		Description:   "HR 薪资发放审批与保密工资明细表，自动脱敏身份证号、自动核算实发工资与个税，叠加防泄密倾斜水印",
		PageSetup: schema.PageSetup{
			Paper:       schema.PaperA4,
			Orientation: "landscape",
			Margins:     schema.Margins{Top: 12, Right: 12, Bottom: 12, Left: 12},
			Watermark:   &schema.Watermark{Enabled: true, Text: "机密薪酬 · 严禁拍照外传", FontSize: 32, Color: "#94A3B8", Opacity: 0.18, Angle: -28},
		},
		Datasets: []schema.DatasetDef{
			{
				Name: "payroll",
				Type: "push",
				SampleData: []map[string]any{
					{"empNo": "E1001", "name": "张明远", "dept": "产品研发部", "idCard": "310115199208142819", "base": "26000.00", "bonus": "6500.00", "social": "4820.00", "tax": "2150.40"},
					{"empNo": "E1002", "name": "林诗雨", "dept": "产品设计中心", "idCard": "440305199503214528", "base": "22000.00", "bonus": "4200.00", "social": "4180.00", "tax": "1480.20"},
					{"empNo": "E1003", "name": "王志强", "dept": "企业交付部", "idCard": "320502199011056713", "base": "18500.00", "bonus": "3800.00", "social": "3620.00", "tax": "960.00"},
					{"empNo": "E1004", "name": "陈思涵", "dept": "财务法务部", "idCard": "11010819940618332X", "base": "19000.00", "bonus": "2500.00", "social": "3510.00", "tax": "890.50"},
				},
			},
		},
		Styles: map[string]schema.Style{
			"title": {FontSize: 16, Bold: boolPtr(true), Align: "center", Valign: "middle", Color: "#0F172A"},
			"th":    {FontSize: 9, Bold: boolPtr(true), Align: "center", Valign: "middle", BgColor: "#F1F5F9", Border: &schema.BorderSet{All: med}},
			"td":    {FontSize: 8.5, Align: "center", Valign: "middle", Border: &schema.BorderSet{All: thin}},
			"money": {Extends: "td", Align: "right", Format: "#,##0.00"},
			"net":   {Extends: "money", Bold: boolPtr(true), Color: "#0F766E", BgColor: "#F0FDFA"},
			"sum":   {FontSize: 9.5, Bold: boolPtr(true), Align: "right", Valign: "middle", Format: "¥#,##0.00", BgColor: "#E2E8F0", Border: &schema.BorderSet{All: med}},
			"sumL":  {Extends: "sum", Align: "left", Format: ""},
		},
		Grid: &schema.GridDef{
			Columns: []schema.ColumnDef{{WidthMm: 21}, {WidthMm: 25}, {WidthMm: 37}, {WidthMm: 44}, {WidthMm: 28}, {WidthMm: 28}, {WidthMm: 28}, {WidthMm: 28}, {WidthMm: 34}},
			Rows: []schema.RowDef{
				{HeightMm: 13, Band: schema.BandReportHeader},
				{HeightMm: 9, Band: schema.BandPageHeader},
				{HeightMm: 9, Band: schema.BandDetail},
				{HeightMm: 10, Band: schema.BandReportFooter},
			},
			Cells: []schema.GridCellDef{
				{Row: 0, Col: 0, ColSpan: 9, Kind: schema.CellText, Value: "2026 年 11 月员工薪酬发放审批汇总表（内部机密）", StyleRef: "title"},
				{Row: 1, Col: 0, Kind: schema.CellText, Value: "工号", StyleRef: "th"},
				{Row: 1, Col: 1, Kind: schema.CellText, Value: "姓名", StyleRef: "th"},
				{Row: 1, Col: 2, Kind: schema.CellText, Value: "所属部门", StyleRef: "th"},
				{Row: 1, Col: 3, Kind: schema.CellText, Value: "身份证号（脱敏）", StyleRef: "th"},
				{Row: 1, Col: 4, Kind: schema.CellText, Value: "基本工资", StyleRef: "th"},
				{Row: 1, Col: 5, Kind: schema.CellText, Value: "绩效奖金", StyleRef: "th"},
				{Row: 1, Col: 6, Kind: schema.CellText, Value: "五险一金", StyleRef: "th"},
				{Row: 1, Col: 7, Kind: schema.CellText, Value: "个人所得税", StyleRef: "th"},
				{Row: 1, Col: 8, Kind: schema.CellText, Value: "实发工资", StyleRef: "th"},
				{Row: 2, Col: 0, Kind: schema.CellField, Binding: &schema.FieldBinding{Dataset: "payroll", Field: "empNo", Mode: "list"}, Expand: schema.ExpandDown, StyleRef: "td"},
				{Row: 2, Col: 1, Kind: schema.CellField, Binding: &schema.FieldBinding{Dataset: "payroll", Field: "name", Mode: "list"}, LeftParent: "A3", StyleRef: "td"},
				{Row: 2, Col: 2, Kind: schema.CellField, Binding: &schema.FieldBinding{Dataset: "payroll", Field: "dept", Mode: "list"}, LeftParent: "A3", StyleRef: "td"},
				{Row: 2, Col: 3, Kind: schema.CellField, Binding: &schema.FieldBinding{Dataset: "payroll", Field: "idCard", Mode: "list"}, LeftParent: "A3", StyleRef: "td"},
				{Row: 2, Col: 4, Kind: schema.CellField, Binding: &schema.FieldBinding{Dataset: "payroll", Field: "base", Mode: "list"}, LeftParent: "A3", StyleRef: "money"},
				{Row: 2, Col: 5, Kind: schema.CellField, Binding: &schema.FieldBinding{Dataset: "payroll", Field: "bonus", Mode: "list"}, LeftParent: "A3", StyleRef: "money"},
				{Row: 2, Col: 6, Kind: schema.CellField, Binding: &schema.FieldBinding{Dataset: "payroll", Field: "social", Mode: "list"}, LeftParent: "A3", StyleRef: "money"},
				{Row: 2, Col: 7, Kind: schema.CellField, Binding: &schema.FieldBinding{Dataset: "payroll", Field: "tax", Mode: "list"}, LeftParent: "A3", StyleRef: "money"},
				{Row: 2, Col: 8, Kind: schema.CellFormula, Formula: "=E3 + F3 - G3 - H3", LeftParent: "A3", StyleRef: "net"},
				{Row: 3, Col: 0, ColSpan: 4, Kind: schema.CellFormula, Formula: "=\"实发总额（大写）：\" + RMB(SUM(I3))", StyleRef: "sumL"},
				{Row: 3, Col: 4, Kind: schema.CellFormula, Formula: "=SUM(E3)", StyleRef: "sum"},
				{Row: 3, Col: 5, Kind: schema.CellFormula, Formula: "=SUM(F3)", StyleRef: "sum"},
				{Row: 3, Col: 6, Kind: schema.CellFormula, Formula: "=SUM(G3)", StyleRef: "sum"},
				{Row: 3, Col: 7, Kind: schema.CellFormula, Formula: "=SUM(H3)", StyleRef: "sum"},
				{Row: 3, Col: 8, Kind: schema.CellFormula, Formula: "=SUM(I3)", StyleRef: "sum"},
			},
		},
	}
}

// 9. 医院临床检验报告单（A5 横向 · Grid 模式 · 异常指标自动红↑/蓝↓高亮 + 条码）
func HospitalLabReportTemplate() *schema.Template {
	hair := &schema.BorderSide{Width: 0.15, Color: "#CBD5E1", Style: "solid"}
	topLine := &schema.BorderSide{Width: 0.4, Color: "#0F172A", Style: "solid"}
	return &schema.Template{
		SchemaVersion: schema.CurrentSchemaVersion,
		Mode:          schema.ModeGrid,
		Name:          "医院临床检验报告单（HIS 异常高亮）",
		Description:   "A5 横向标准三甲医院检验科报告单，带样本条码与条件样式自动判定（偏高红字 ↑ / 偏低蓝字 ↓）",
		PageSetup: schema.PageSetup{
			Paper:       schema.PaperA5,
			Orientation: "landscape",
			Margins:     schema.Margins{Top: 8, Right: 10, Bottom: 8, Left: 10},
		},
		Datasets: []schema.DatasetDef{
			{
				Name: "patient",
				Type: "push",
				SampleData: []map[string]any{
					{"hospital": "仁和互联网医院 · 临床检验中心", "name": "周明", "gender": "男", "age": "36岁", "dept": "心内科门诊", "sampleNo": "LIS202612030982", "date": "2026-12-03 09:45"},
				},
			},
			{
				Name: "lab",
				Type: "push",
				SampleData: []map[string]any{
					{"code": "GLU", "item": "空腹血糖 (GLU)", "result": "6.85", "flag": "↑ 偏高", "unit": "mmol/L", "ref": "3.90 - 6.10"},
					{"code": "TC", "item": "总胆固醇 (TC)", "result": "5.42", "flag": "↑ 偏高", "unit": "mmol/L", "ref": "2.80 - 5.20"},
					{"code": "HDL", "item": "高密度脂蛋白 (HDL-C)", "result": "0.92", "flag": "↓ 偏低", "unit": "mmol/L", "ref": "1.04 - 1.55"},
					{"code": "ALT", "item": "丙氨酸氨基转移酶 (ALT)", "result": "24.0", "flag": "正常", "unit": "U/L", "ref": "9.0 - 50.0"},
					{"code": "WBC", "item": "白细胞计数 (WBC)", "result": "6.32", "flag": "正常", "unit": "10^9/L", "ref": "3.50 - 9.50"},
				},
			},
		},
		Styles: map[string]schema.Style{
			"title": {FontSize: 13.5, Bold: boolPtr(true), Align: "center", Valign: "middle", Color: "#0F172A"},
			"meta":  {FontSize: 8.5, Align: "left", Valign: "middle", Color: "#334155"},
			"th":    {FontSize: 8.5, Bold: boolPtr(true), Align: "center", Valign: "middle", BgColor: "#F8FAFC", Border: &schema.BorderSet{Top: topLine, Bottom: topLine}},
			"td":    {FontSize: 8.5, Align: "left", Valign: "middle", Border: &schema.BorderSet{Bottom: hair}},
			"tdC":   {Extends: "td", Align: "center"},
			"tdR":   {Extends: "td", Align: "right"},
			"foot":  {FontSize: 8, Align: "left", Valign: "middle", Color: "#475569", Border: &schema.BorderSet{Top: topLine}},
		},
		Grid: &schema.GridDef{
			Columns: []schema.ColumnDef{{WidthMm: 18}, {WidthMm: 58}, {WidthMm: 26}, {WidthMm: 24}, {WidthMm: 26}, {WidthMm: 38}},
			Rows: []schema.RowDef{
				{HeightMm: 10, Band: schema.BandReportHeader},
				{HeightMm: 8, Band: schema.BandPageHeader},
				{HeightMm: 8, Band: schema.BandPageHeader},
				{HeightMm: 7.5, Band: schema.BandDetail},
				{HeightMm: 9, Band: schema.BandPageFooter},
			},
			Cells: []schema.GridCellDef{
				{Row: 0, Col: 0, ColSpan: 4, Kind: schema.CellText, Value: "${patient.hospital} 检验报告单", StyleRef: "title"},
				{Row: 0, Col: 4, ColSpan: 2, Kind: schema.CellBarcode, Barcode: &schema.BarcodeSpec{Format: "code128", Value: "${patient.sampleNo}", ShowText: true}},
				{Row: 1, Col: 0, ColSpan: 6, Kind: schema.CellText, Value: "姓名：${patient.name}    性别：${patient.gender}    年龄：${patient.age}    科室：${patient.dept}    采样时间：${patient.date}", StyleRef: "meta"},
				{Row: 2, Col: 0, Kind: schema.CellText, Value: "代号", StyleRef: "th"},
				{Row: 2, Col: 1, Kind: schema.CellText, Value: "检验项目", StyleRef: "th"},
				{Row: 2, Col: 2, Kind: schema.CellText, Value: "测定结果", StyleRef: "th"},
				{Row: 2, Col: 3, Kind: schema.CellText, Value: "提示", StyleRef: "th"},
				{Row: 2, Col: 4, Kind: schema.CellText, Value: "单位", StyleRef: "th"},
				{Row: 2, Col: 5, Kind: schema.CellText, Value: "参考区间", StyleRef: "th"},
				{Row: 3, Col: 0, Kind: schema.CellField, Binding: &schema.FieldBinding{Dataset: "lab", Field: "code", Mode: "list"}, Expand: schema.ExpandDown, StyleRef: "tdC"},
				{Row: 3, Col: 1, Kind: schema.CellField, Binding: &schema.FieldBinding{Dataset: "lab", Field: "item", Mode: "list"}, LeftParent: "A4", StyleRef: "td"},
				{Row: 3, Col: 2, Kind: schema.CellField, Binding: &schema.FieldBinding{Dataset: "lab", Field: "result", Mode: "list"}, LeftParent: "A4", StyleRef: "tdR"},
				{
					Row: 3, Col: 3, Kind: schema.CellField, Binding: &schema.FieldBinding{Dataset: "lab", Field: "flag", Mode: "list"}, LeftParent: "A4", StyleRef: "tdC",
					ConditionalStyles: []schema.ConditionalStyle{
						{When: `value == "↑ 偏高"`, Style: schema.Style{Color: "#DC2626", Bold: boolPtr(true)}},
						{When: `value == "↓ 偏低"`, Style: schema.Style{Color: "#2563EB", Bold: boolPtr(true)}},
						{When: `value == "正常"`, Style: schema.Style{Color: "#16A34A"}},
					},
				},
				{Row: 3, Col: 4, Kind: schema.CellField, Binding: &schema.FieldBinding{Dataset: "lab", Field: "unit", Mode: "list"}, LeftParent: "A4", StyleRef: "tdC"},
				{Row: 3, Col: 5, Kind: schema.CellField, Binding: &schema.FieldBinding{Dataset: "lab", Field: "ref", Mode: "list"}, LeftParent: "A4", StyleRef: "tdC"},
				{Row: 4, Col: 0, ColSpan: 6, Kind: schema.CellText, Value: "检验医师：刘静     审核医师：陈志远     *本报告仅对本次采集样本负责，结果异常请及时复诊。", StyleRef: "foot"},
			},
		},
	}
}

// 10. MES 车间生产流转卡（A4 · Form 模式 · 工单条码 + 报工二维码 + 内联工艺路线表）
func MESWorkOrderCardTemplate() *schema.Template {
	return &schema.Template{
		SchemaVersion: schema.CurrentSchemaVersion,
		Mode:          schema.ModeForm,
		Name:          "MES 车间生产工序流转卡（扫码报工）",
		Description:   "制造车间生产随行工单卡，含工单条形码、扫码报工二维码与多道工艺路线签检表",
		PageSetup: schema.PageSetup{
			Paper:   schema.PaperA4,
			Margins: schema.Margins{Top: 0, Right: 0, Bottom: 0, Left: 0},
		},
		Datasets: []schema.DatasetDef{
			{
				Name: "wo",
				Type: "push",
				SampleData: []map[string]any{
					{
						"woNo":     "MO-20261203-019",
						"product":  "精密行星减速机主轴 (PXW90-SHAFT)",
						"material": "40CrNiMoA 合金结构钢 Φ45",
						"planQty":  "200 件",
						"batch":    "LOT-202612A",
						"dueDate":  "2026-12-10",
						"workshop": "机加三车间 CNC-B 线",
					},
				},
			},
			{
				Name: "routes",
				Type: "push",
				SampleData: []map[string]any{
					{"seq": "OP10", "name": "数控粗车外圆及端面", "center": "CNC-01", "stdTime": "4.5 min", "operator": "", "qc": ""},
					{"seq": "OP20", "name": "渗碳淬火热处理 (HRC58-62)", "center": "HT-03", "stdTime": "180 min", "operator": "", "qc": ""},
					{"seq": "OP30", "name": "外圆精密磨削 (公差±0.005)", "center": "GRD-02", "stdTime": "8.0 min", "operator": "", "qc": ""},
					{"seq": "OP40", "name": "滚齿精加工与倒角去毛刺", "center": "HOB-05", "stdTime": "12.0 min", "operator": "", "qc": ""},
					{"seq": "OP50", "name": "三坐标全检与激光打标入库", "center": "CMM-01", "stdTime": "5.0 min", "operator": "", "qc": ""},
				},
			},
		},
		Form: &schema.FormDef{
			Elements: []schema.FormElement{
				{ID: "mes_frame", Kind: "rect", XMm: 10, YMm: 10, WidthMm: 190, HeightMm: 277, StrokeColor: "#0F172A", LineWidthMm: 0.45, ZIndex: 1},
				{ID: "mes_hdr_bg", Kind: "rect", XMm: 10, YMm: 10, WidthMm: 190, HeightMm: 24, FillColor: "#F8FAFC", StrokeColor: "#0F172A", LineWidthMm: 0.35, ZIndex: 2},
				{ID: "mes_title", Kind: "text", XMm: 14, YMm: 13, WidthMm: 112, HeightMm: 10, Value: "星辰智造 · MES 生产工序流转卡", Style: &schema.Style{FontSize: 15, Bold: boolPtr(true), Color: "#0F172A"}, ZIndex: 10},
				{ID: "mes_sub", Kind: "text", XMm: 14, YMm: 23, WidthMm: 112, HeightMm: 6, Value: "责任车间：${wo.workshop}    批次号：${wo.batch}", Style: &schema.Style{FontSize: 9, Color: "#475569"}, ZIndex: 10},
				{ID: "mes_bc", Kind: "barcode", XMm: 130, YMm: 13, WidthMm: 66, HeightMm: 18, BarcodeFormat: "code128", Value: "${wo.woNo}", ShowText: true, ZIndex: 10},
				{ID: "mes_info", Kind: "text", XMm: 14, YMm: 38, WidthMm: 145, HeightMm: 24, Value: "工单编号：${wo.woNo}\n产品名称：${wo.product}\n材质规格：${wo.material}\n计划数量：${wo.planQty}        要求完工日期：${wo.dueDate}", Style: &schema.Style{FontSize: 9.5, LineHeight: 1.55}, ZIndex: 10},
				{ID: "mes_qr", Kind: "qrcode", XMm: 168, YMm: 38, WidthMm: 26, HeightMm: 26, Value: "inkgrid://mes/report/${wo.woNo}", ZIndex: 10},
				{ID: "mes_qrtip", Kind: "text", XMm: 164, YMm: 65, WidthMm: 34, HeightMm: 5, Value: "PDA 扫码报工", Style: &schema.Style{FontSize: 7.5, Align: "center", Color: "#475569"}, ZIndex: 10},
				{ID: "mes_line1", Kind: "line", XMm: 10, YMm: 72, WidthMm: 190, HeightMm: 0, StrokeColor: "#0F172A", LineWidthMm: 0.35, ZIndex: 5},
				{
					ID: "mes_routes", Kind: "table", XMm: 12, YMm: 76, WidthMm: 186, HeightMm: 150,
					Dataset: "routes", ShowHeader: true, HeaderHeightMm: 9, RowHeightMm: 13, MaxRowsPerPage: 10, OverflowBehavior: "paginate", ZIndex: 10,
					HeaderStyle: &schema.Style{FontSize: 9, Bold: boolPtr(true), Align: "center", BgColor: "#EFF6FF", Color: "#1E3A8A", Border: &schema.BorderSet{Bottom: &schema.BorderSide{Width: 0.3, Color: "#1E3A8A"}}},
					Columns: []schema.FormTableColumn{
						{Title: "工序号", WidthMm: 18, Value: "${seq}", Style: &schema.Style{FontSize: 9, Bold: boolPtr(true), Align: "center", Border: &schema.BorderSet{Bottom: &schema.BorderSide{Width: 0.2, Color: "#CBD5E1"}}}},
						{Title: "工序内容与工艺要求", WidthMm: 66, Value: "${name}", Style: &schema.Style{FontSize: 9, Border: &schema.BorderSet{Bottom: &schema.BorderSide{Width: 0.2, Color: "#CBD5E1"}}}},
						{Title: "设备中心", WidthMm: 22, Value: "${center}", Style: &schema.Style{FontSize: 9, Align: "center", Border: &schema.BorderSet{Bottom: &schema.BorderSide{Width: 0.2, Color: "#CBD5E1"}}}},
						{Title: "标准工时", WidthMm: 22, Value: "${stdTime}", Style: &schema.Style{FontSize: 9, Align: "center", Border: &schema.BorderSet{Bottom: &schema.BorderSide{Width: 0.2, Color: "#CBD5E1"}}}},
						{Title: "操作员/合格数", WidthMm: 30, Value: "________ / ___", Style: &schema.Style{FontSize: 8.5, Align: "center", Color: "#64748B", Border: &schema.BorderSet{Bottom: &schema.BorderSide{Width: 0.2, Color: "#CBD5E1"}}}},
						{Title: "首检/终检签字", WidthMm: 28, Value: "___________", Style: &schema.Style{FontSize: 8.5, Align: "center", Color: "#64748B", Border: &schema.BorderSet{Bottom: &schema.BorderSide{Width: 0.2, Color: "#CBD5E1"}}}},
					},
				},
				{ID: "mes_note", Kind: "text", XMm: 14, YMm: 256, WidthMm: 182, HeightMm: 24, Value: "工艺注意事项：\n1. 每道工序开工前须执行首件三检，合格后方可批量加工；\n2. 发现超差或异常请立即扫码上报安灯系统，严禁不合格品流入下道工序。", Style: &schema.Style{FontSize: 8.5, Color: "#334155", LineHeight: 1.5}, ZIndex: 10},
			},
		},
	}
}

// 11. 采购框架合同签署页（A4 · Form 模式 · 真实透明红色公章叠印 + 防伪二维码）
func ContractSealTemplate() *schema.Template {
	_, sealURI := GenerateRedSealPNG(240)
	return &schema.Template{
		SchemaVersion: schema.CurrentSchemaVersion,
		Mode:          schema.ModeForm,
		Name:          "商业合同签署页（含透明电子红章）",
		Description:   "A4 正式商务合同签章页，内置透明红色电子公章叠印、合同防伪溯源二维码与双方签约信息",
		PageSetup: schema.PageSetup{
			Paper:     schema.PaperA4,
			Margins:   schema.Margins{Top: 0, Right: 0, Bottom: 0, Left: 0},
			Watermark: &schema.Watermark{Enabled: true, Text: "墨格电子签约存证副本", FontSize: 28, Color: "#CBD5E1", Opacity: 0.22, Angle: -30},
		},
		Datasets: []schema.DatasetDef{
			{
				Name: "contract",
				Type: "push",
				SampleData: []map[string]any{
					{
						"no":        "HT-2026-IG-0891",
						"title":     "企业级软件许可与技术服务框架协议",
						"partyA":    "上海申江高端精密数控设备制造股份有限公司",
						"partyB":    "墨格软件科技（深圳）有限公司",
						"amount":    "288000.00",
						"signDate":  "2026年12月03日",
						"signPlace": "上海市浦东新区",
					},
				},
			},
		},
		Form: &schema.FormDef{
			Elements: []schema.FormElement{
				{ID: "ct_no", Kind: "text", XMm: 18, YMm: 16, WidthMm: 174, HeightMm: 6, Value: "合同编号：${contract.no}", Style: &schema.Style{FontSize: 9, Align: "right", Color: "#475569"}},
				{ID: "ct_title", Kind: "text", XMm: 18, YMm: 30, WidthMm: 174, HeightMm: 14, Value: "${contract.title}", Style: &schema.Style{FontSize: 18, Bold: boolPtr(true), Align: "center", Color: "#0F172A"}},
				{ID: "ct_sub", Kind: "text", XMm: 18, YMm: 45, WidthMm: 174, HeightMm: 8, Value: "（签 署 与 盖 章 页）", Style: &schema.Style{FontSize: 11, Align: "center", Color: "#64748B"}},
				{ID: "ct_line", Kind: "line", XMm: 18, YMm: 56, WidthMm: 174, HeightMm: 0, StrokeColor: "#0F172A", LineWidthMm: 0.4},
				{ID: "ct_body", Kind: "text", XMm: 18, YMm: 66, WidthMm: 174, HeightMm: 62, Value: "一、合同总价款\n本协议项下含税合同总价款为人民币（小写）¥${FORMAT_NUM(contract.amount, '#,##0.00')} 元，大写：人民币${RMB(contract.amount)}。\n\n二、生效条件\n本协议一式肆份，甲、乙双方各执贰份，自双方法定代表人或授权代表签字并加盖公章（或合同专用章）之日起生效，具有同等法律效力。\n\n（以下无正文，为本协议签署盖章栏）", Style: &schema.Style{FontSize: 10.5, LineHeight: 1.7, Color: "#1E293B"}},
				{ID: "ct_pa", Kind: "text", XMm: 18, YMm: 150, WidthMm: 82, HeightMm: 52, Value: "甲方（盖章）：\n${contract.partyA}\n\n法定代表人 / 授权代表：_______________\n\n签署日期：${contract.signDate}", Style: &schema.Style{FontSize: 9.5, LineHeight: 1.65}},
				{ID: "ct_pb", Kind: "text", XMm: 110, YMm: 150, WidthMm: 82, HeightMm: 52, Value: "乙方（盖章）：\n${contract.partyB}\n\n法定代表人 / 授权代表：林知远\n\n签署日期：${contract.signDate}", Style: &schema.Style{FontSize: 9.5, LineHeight: 1.65}},
				// Authentic transparent red company seal overlaid on Party B!
				{ID: "ct_seal", Kind: "image", XMm: 136, YMm: 146, WidthMm: 42, HeightMm: 42, DataURI: sealURI, Opacity: 0.88, ZIndex: 25},
				{ID: "ct_qr", Kind: "qrcode", XMm: 18, YMm: 244, WidthMm: 24, HeightMm: 24, Value: "https://inkgrid.dev/verify/${contract.no}"},
				{ID: "ct_verify", Kind: "text", XMm: 46, YMm: 248, WidthMm: 146, HeightMm: 16, Value: "防伪核验声明：扫描左侧二维码可查验本合同电子存证编号与签署方主体信息。\n签约地点：${contract.signPlace}  |  电子签约存证副本", Style: &schema.Style{FontSize: 8, Color: "#64748B", LineHeight: 1.5}},
			},
		},
	}
}

// 12. 部门业绩矢量柱状图 + 三分区斜线表头月度考勤汇总表（A4 横向 · Grid 模式 · 矢量 Chart + 3 标题斜线表头！）
func AttendanceAndChartTemplate() *schema.Template {
	thin := &schema.BorderSide{Width: 0.2, Color: "#475569", Style: "solid"}
	med := &schema.BorderSide{Width: 0.35, Color: "#1E293B", Style: "solid"}
	return &schema.Template{
		SchemaVersion: schema.CurrentSchemaVersion,
		Mode:          schema.ModeGrid,
		Name:          "部门月度考勤统计与满勤率月报",
		Description:   "含三斜线表头、部门出勤明细汇总、达标红绿标色与部门满勤率对比柱状图",
		PageSetup: schema.PageSetup{
			Paper:       schema.PaperA4,
			Orientation: "landscape",
			Margins:     schema.Margins{Top: 12, Right: 12, Bottom: 12, Left: 12},
		},
		Datasets: []schema.DatasetDef{
			{
				Name: "dept",
				Type: "push",
				SampleData: []map[string]any{
					{"name": "核心研发部", "headcount": 28, "onTime": 27, "late": 1, "leave": 0, "score": 96.4},
					{"name": "产品设计部", "headcount": 14, "onTime": 14, "late": 0, "leave": 0, "score": 100.0},
					{"name": "企业交付部", "headcount": 22, "onTime": 19, "late": 2, "leave": 1, "score": 86.4},
					{"name": "华东销售部", "headcount": 18, "onTime": 16, "late": 1, "leave": 1, "score": 88.9},
					{"name": "运营支持部", "headcount": 12, "onTime": 12, "late": 0, "leave": 0, "score": 100.0},
				},
			},
		},
		Styles: map[string]schema.Style{
			"title": {FontSize: 16, Bold: boolPtr(true), Align: "center", Valign: "middle", Color: "#0F172A"},
			"th":    {FontSize: 9, Bold: boolPtr(true), Align: "center", Valign: "middle", BgColor: "#F1F5F9", Border: &schema.BorderSet{All: med}},
			"td":    {FontSize: 9, Align: "center", Valign: "middle", Border: &schema.BorderSet{All: thin}},
			"tdL":   {Extends: "td", Align: "left", Bold: boolPtr(true)},
			"pct":   {Extends: "td", Align: "right", Format: "0.0"},
			"sum":   {FontSize: 9.5, Bold: boolPtr(true), Align: "center", Valign: "middle", BgColor: "#EFF6FF", Color: "#1E3A8A", Border: &schema.BorderSet{All: med}},
			"chart": {Border: &schema.BorderSet{All: thin}, BgColor: "#FFFFFF"},
		},
		Grid: &schema.GridDef{
			Columns: []schema.ColumnDef{{WidthMm: 62}, {WidthMm: 40}, {WidthMm: 40}, {WidthMm: 40}, {WidthMm: 40}, {WidthMm: 51}},
			Rows: []schema.RowDef{
				{HeightMm: 14, Band: schema.BandReportHeader},
				{HeightMm: 16, Band: schema.BandPageHeader},
				{HeightMm: 10, Band: schema.BandDetail},
				{HeightMm: 11, Band: schema.BandReportFooter},
				{HeightMm: 75, Band: schema.BandReportFooter},
			},
			Cells: []schema.GridCellDef{
				{Row: 0, Col: 0, ColSpan: 6, Kind: schema.CellText, Value: "2026 年 11 月各部门考勤统计与满勤率可视化月报", StyleRef: "title"},
				{Row: 1, Col: 0, Kind: schema.CellDiagonal, Diagonal: &schema.DiagonalDef{Titles: []string{"部门", "统计", "指标"}}, StyleRef: "th"},
				{Row: 1, Col: 1, Kind: schema.CellText, Value: "应出勤人数", StyleRef: "th"},
				{Row: 1, Col: 2, Kind: schema.CellText, Value: "全勤人数", StyleRef: "th"},
				{Row: 1, Col: 3, Kind: schema.CellText, Value: "迟到/早退", StyleRef: "th"},
				{Row: 1, Col: 4, Kind: schema.CellText, Value: "请假人次", StyleRef: "th"},
				{Row: 1, Col: 5, Kind: schema.CellText, Value: "部门满勤率(%)", StyleRef: "th"},
				{Row: 2, Col: 0, Kind: schema.CellField, Binding: &schema.FieldBinding{Dataset: "dept", Field: "name", Mode: "list"}, Expand: schema.ExpandDown, StyleRef: "tdL"},
				{Row: 2, Col: 1, Kind: schema.CellField, Binding: &schema.FieldBinding{Dataset: "dept", Field: "headcount", Mode: "list"}, LeftParent: "A3", StyleRef: "td"},
				{Row: 2, Col: 2, Kind: schema.CellField, Binding: &schema.FieldBinding{Dataset: "dept", Field: "onTime", Mode: "list"}, LeftParent: "A3", StyleRef: "td"},
				{Row: 2, Col: 3, Kind: schema.CellField, Binding: &schema.FieldBinding{Dataset: "dept", Field: "late", Mode: "list"}, LeftParent: "A3", StyleRef: "td"},
				{Row: 2, Col: 4, Kind: schema.CellField, Binding: &schema.FieldBinding{Dataset: "dept", Field: "leave", Mode: "list"}, LeftParent: "A3", StyleRef: "td"},
				{
					Row: 2, Col: 5, Kind: schema.CellField, Binding: &schema.FieldBinding{Dataset: "dept", Field: "score", Mode: "list"}, LeftParent: "A3", StyleRef: "pct",
					ConditionalStyles: []schema.ConditionalStyle{
						{When: "value >= 100", Style: schema.Style{Color: "#15803D", Bold: boolPtr(true)}},
						{When: "value < 90", Style: schema.Style{Color: "#DC2626", Bold: boolPtr(true)}},
					},
				},
				{Row: 3, Col: 0, Kind: schema.CellText, Value: "全公司合计 / 均值", StyleRef: "sum"},
				{Row: 3, Col: 1, Kind: schema.CellFormula, Formula: "=SUM(B3)", StyleRef: "sum"},
				{Row: 3, Col: 2, Kind: schema.CellFormula, Formula: "=SUM(C3)", StyleRef: "sum"},
				{Row: 3, Col: 3, Kind: schema.CellFormula, Formula: "=SUM(D3)", StyleRef: "sum"},
				{Row: 3, Col: 4, Kind: schema.CellFormula, Formula: "=SUM(E3)", StyleRef: "sum"},
				{Row: 3, Col: 5, Kind: schema.CellFormula, Formula: "=ROUND(AVG(F3), 1)", StyleRef: "sum"},
				// Pure-Go Vector Bar Chart embedded right inside the Grid report!
				{
					Row: 4, Col: 0, ColSpan: 6, Kind: schema.CellChart, StyleRef: "chart",
					Chart: &schema.ChartSpec{
						Type:       "bar",
						Dataset:    "dept",
						LabelField: "name",
						ValueField: "score",
						Title:      "各部门月度满勤率对比 (%)",
					},
				},
			},
		},
	}
}
