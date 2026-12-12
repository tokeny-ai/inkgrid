package marketplace

import (
	"fmt"
	"strings"
	"sync"

	"github.com/tokeny-ai/inkgrid/internal/seed"
	"github.com/tokeny-ai/inkgrid/pkg/engine"
	"github.com/tokeny-ai/inkgrid/pkg/schema"
)

type MarketItem struct {
	ID          string           `json:"id"`
	Name        string           `json:"name"`
	Description string           `json:"description"`
	Category    string           `json:"category"`
	Mode        schema.Mode      `json:"mode"`
	Paper       string           `json:"paper"`
	SizeLabel   string           `json:"sizeLabel"`
	Tags        []string         `json:"tags"`
	Featured    bool             `json:"featured"`
	Template    *schema.Template `json:"-"`
}

type CategoryCount struct {
	Name  string `json:"name"`
	Count int    `json:"count"`
}

var (
	catalogOnce sync.Once
	catalogList []MarketItem
	catalogMap  map[string]*MarketItem
	svgCache    sync.Map // id -> string
)

func bPtr(b bool) *bool { return &b }

func initCatalog() {
	catalogOnce.Do(func() {
		all := buildAllItems()
		catalogMap = make(map[string]*MarketItem, len(all))
		for i := range all {
			all[i].Template.Normalize()
			all[i].Mode = all[i].Template.Mode
			all[i].Paper = string(all[i].Template.PageSetup.Paper)
			if all[i].SizeLabel == "" {
				all[i].SizeLabel = formatSize(all[i].Template.PageSetup.WidthMm, all[i].Template.PageSetup.HeightMm)
			}
			catalogList = append(catalogList, all[i])
		}
		for i := range catalogList {
			catalogMap[catalogList[i].ID] = &catalogList[i]
		}
	})
}

func formatSize(w, h float64) string {
	return fmt.Sprintf("%g×%gmm", w, h)
}

func List(category, mode, tag, query string) ([]MarketItem, []CategoryCount) {
	initCatalog()
	catOrder := []string{
		"财务票据", "进销存供应链", "物流标签", "制造MES", "经营分析",
		"人力行政", "医疗HIS", "零售电商", "合同公文", "教育教务",
	}
	catMap := map[string]int{}
	for _, it := range catalogList {
		catMap[it.Category]++
	}
	cats := make([]CategoryCount, 0, len(catOrder))
	for _, c := range catOrder {
		if catMap[c] > 0 {
			cats = append(cats, CategoryCount{Name: c, Count: catMap[c]})
		}
	}

	q := strings.ToLower(strings.TrimSpace(query))
	out := make([]MarketItem, 0, len(catalogList))
	for _, it := range catalogList {
		if category != "" && category != "全部" && it.Category != category {
			continue
		}
		if mode != "" && mode != "all" && string(it.Mode) != mode {
			continue
		}
		if tag != "" {
			found := false
			for _, tg := range it.Tags {
				if tg == tag {
					found = true
					break
				}
			}
			if !found {
				continue
			}
		}
		if q != "" {
			hay := strings.ToLower(it.Name + " " + it.Description + " " + it.Category + " " + strings.Join(it.Tags, " "))
			if !strings.Contains(hay, q) {
				continue
			}
		}
		out = append(out, it)
	}
	return out, cats
}

func Get(id string) (*MarketItem, bool) {
	initCatalog()
	it, ok := catalogMap[id]
	return it, ok
}

func PreviewSVG(id string) (string, error) {
	initCatalog()
	if cached, ok := svgCache.Load(id); ok {
		return cached.(string), nil
	}
	it, ok := catalogMap[id]
	if !ok {
		return "", nil
	}
	svgStr, err := engine.RenderSVG(engine.RenderInput{Template: it.Template}, 1)
	if err != nil {
		return "", err
	}
	svgCache.Store(id, svgStr)
	return svgStr, nil
}

func All() []MarketItem {
	initCatalog()
	return catalogList
}

func buildAllItems() []MarketItem {
	items := []MarketItem{
		// Existing 12 flagship templates
		{ID: "mkt_delivery", Name: "三联采购送货单（固定行补空行）", Description: "针式二等分连续纸 241×140mm，每页固定 6 行明细不足自动补空行，含页小计、人民币大写与单据条码", Category: "进销存供应链", Tags: []string{"补空行", "人民币大写", "条码", "针式打印"}, Featured: true, Template: seed.DeliveryNoteTemplate()},
		{ID: "mkt_crosstab", Name: "大区×季度动态交叉销售报表", Description: "按大区与城市纵向分组、按季度横向展开的销售交叉汇总表，含斜线表头、自动合并、达标标色与全国占比", Category: "经营分析", Tags: []string{"交叉汇总表", "斜线表头", "条件高亮", "人民币大写"}, Featured: true, Template: seed.CrossTabSalesTemplate()},
		{ID: "mkt_vat_invoice", Name: "增值税专用发票（精准套打）", Description: "标准 240×140mm 发票套打定位，支持长公司名自动缩字、多行明细分页续打与查验二维码", Category: "财务票据", Tags: []string{"套打", "人民币大写", "二维码", "自动缩字"}, Featured: true, Template: seed.VATInvoiceTemplate()},
		{ID: "mkt_waybill", Name: "WMS 物流电子面单（100×150mm）", Description: "标准热敏快递面单，含醒目三段码、清晰运单条形码、签收溯源二维码与手机号脱敏", Category: "物流标签", Tags: []string{"套打", "条码", "二维码", "脱敏"}, Featured: true, Template: seed.Waybill100x150Template()},
		{ID: "mkt_receipt_80", Name: "80mm 智慧零售热敏小票", Description: "连续热敏小票纸按商品行数自动延展，底部合计金额与自助开票二维码自动顺延", Category: "零售电商", Tags: []string{"热敏连续纸", "二维码", "套打"}, Featured: true, Template: seed.ThermalReceipt80Template()},
		{ID: "mkt_balance", Name: "月度资产负债表（会企01表）", Description: "左侧资产项目、右侧负债与所有者权益左右分栏独立汇总，符合标准会企 01 表格式", Category: "财务票据", Tags: []string{"左右分栏", "财务三大表"}, Featured: true, Template: seed.DualSideBalanceSheetTemplate()},
		{ID: "mkt_voucher", Name: "标准财务记账凭证（会计凭证纸）", Description: "210×120mm 财务凭证纸，固定 5 行分录自动补空行，自动汇总借贷合计与人民币大写", Category: "财务票据", Tags: []string{"补空行", "人民币大写", "财务凭证"}, Featured: true, Template: seed.AccountingVoucherTemplate()},
		{ID: "mkt_payslip", Name: "企业保密薪酬汇总表（脱敏+水印）", Description: "HR 薪资发放审批表，自动核算实发工资与个税，叠加防泄密倾斜水印", Category: "人力行政", Tags: []string{"水印", "人民币大写", "自动公式"}, Featured: false, Template: seed.PayslipConfidentialTemplate()},
		{ID: "mkt_hospital_lab", Name: "医院临床检验报告单（HIS 异常高亮）", Description: "A5 横向三甲医院临床检验报告，样本条码 + 偏高红字 ↑ / 偏低蓝字 ↓ 条件标色", Category: "医疗HIS", Tags: []string{"条件高亮", "条码", "医疗"}, Featured: true, Template: seed.HospitalLabReportTemplate()},
		{ID: "mkt_mes_card", Name: "MES 车间生产工序流转卡", Description: "制造车间随行生产工单，含工单条形码、扫码报工二维码与多道工艺路线签检表", Category: "制造MES", Tags: []string{"条码", "二维码", "套打"}, Featured: true, Template: seed.MESWorkOrderCardTemplate()},
		{ID: "mkt_contract_seal", Name: "商业合同签署页（含透明电子红章）", Description: "正式商务合同签章页，内置透明红色电子公章叠印、防伪水印与查验二维码", Category: "合同公文", Tags: []string{"电子红章", "水印", "二维码", "人民币大写"}, Featured: true, Template: seed.ContractSealTemplate()},
		{ID: "mkt_attendance_chart", Name: "部门月度考勤统计与满勤率月报", Description: "含三斜线表头、部门出勤明细汇总、达标红绿标色与各部门满勤率对比柱状图", Category: "人力行政", Tags: []string{"斜线表头", "统计图表", "条件高亮"}, Featured: true, Template: seed.AttendanceAndChartTemplate()},
	}

	// Append 27 brand-new industry templates (Total = 39 templates!)
	items = append(items, buildFinanceAndSupplyTemplates()...)
	items = append(items, buildLogisticsMesBiTemplates()...)
	items = append(items, buildHrHisRetailGovEduTemplates()...)
	return items
}

// Reusable high-craft Grid builder helper to keep templates ultra-clean and authentic
type colSpec struct {
	title   string
	field   string
	widthMm float64
	align   string
	format  string
	formula string
	cond    []schema.ConditionalStyle
}

func makeStandardGrid(
	name, desc string,
	paper schema.PaperPreset,
	wMm, hMm float64,
	orient string,
	headerTitle, metaLeft, metaRight string,
	dsName string,
	sample []map[string]any,
	cols []colSpec,
	sumColIdx int,
	rmbSummary bool,
	fixedRows int,
	barcodeVal string,
	watermark string,
	footerNote string,
	chart *schema.ChartSpec,
) *schema.Template {
	thin := &schema.BorderSide{Width: 0.2, Color: "#475569", Style: "solid"}
	med := &schema.BorderSide{Width: 0.35, Color: "#0F172A", Style: "solid"}
	ps := schema.PageSetup{
		Paper:       paper,
		WidthMm:     wMm,
		HeightMm:    hMm,
		Orientation: orient,
		Margins:     schema.Margins{Top: 10, Right: 10, Bottom: 10, Left: 10},
	}
	if watermark != "" {
		ps.Watermark = &schema.Watermark{Enabled: true, Text: watermark, FontSize: 28, Color: "#94A3B8", Opacity: 0.18, Angle: -28}
	}

	gridCols := make([]schema.ColumnDef, len(cols))
	for i, c := range cols {
		gridCols[i] = schema.ColumnDef{WidthMm: c.widthMm}
	}
	rows := []schema.RowDef{
		{HeightMm: 11.5, Band: schema.BandReportHeader},
		{HeightMm: 7.5, Band: schema.BandPageHeader},
		{HeightMm: 8.5, Band: schema.BandPageHeader},
		{HeightMm: 8, Band: schema.BandDetail},
		{HeightMm: 9, Band: schema.BandReportFooter},
	}
	if footerNote != "" {
		rows = append(rows, schema.RowDef{HeightMm: 8, Band: schema.BandPageFooter})
	}
	if chart != nil {
		rows = append(rows, schema.RowDef{HeightMm: 56, Band: schema.BandReportFooter})
	}

	var cells []schema.GridCellDef
	if barcodeVal != "" && len(cols) >= 4 {
		cells = append(cells,
			schema.GridCellDef{Row: 0, Col: 0, ColSpan: len(cols) - 2, Kind: schema.CellText, Value: headerTitle, StyleRef: "title"},
			schema.GridCellDef{Row: 0, Col: len(cols) - 2, ColSpan: 2, Kind: schema.CellBarcode, Barcode: &schema.BarcodeSpec{Format: "code128", Value: barcodeVal, ShowText: true}},
		)
	} else {
		cells = append(cells, schema.GridCellDef{Row: 0, Col: 0, ColSpan: len(cols), Kind: schema.CellText, Value: headerTitle, StyleRef: "title"})
	}

	mid := len(cols) / 2
	if mid < 1 {
		mid = 1
	}
	cells = append(cells,
		schema.GridCellDef{Row: 1, Col: 0, ColSpan: mid, Kind: schema.CellText, Value: metaLeft, StyleRef: "meta"},
		schema.GridCellDef{Row: 1, Col: mid, ColSpan: len(cols) - mid, Kind: schema.CellText, Value: metaRight, StyleRef: "metaR"},
	)

	// Find first field column to act as primary vertical expanding column
	expandCol := 0
	for i, c := range cols {
		if c.field != "" {
			expandCol = i
			break
		}
	}
	expandA1 := schema.CoordToA1(3, expandCol)

	for i, c := range cols {
		cells = append(cells, schema.GridCellDef{Row: 2, Col: i, Kind: schema.CellText, Value: c.title, StyleRef: "th"})
		styleRef := "td"
		if c.align == "center" {
			styleRef = "tdC"
		} else if c.align == "right" {
			styleRef = "tdR"
		}
		var inline *schema.Style
		if c.format != "" {
			inline = &schema.Style{Format: c.format}
		}
		if c.formula != "" {
			cells = append(cells, schema.GridCellDef{
				Row: 3, Col: i, Kind: schema.CellFormula, Formula: c.formula,
				LeftParent: expandA1, StyleRef: styleRef, Style: inline, ConditionalStyles: c.cond,
			})
		} else {
			exp := schema.ExpandNone
			lp := expandA1
			if i == expandCol {
				exp = schema.ExpandDown
				lp = "none"
			}
			cells = append(cells, schema.GridCellDef{
				Row: 3, Col: i, Kind: schema.CellField,
				Binding:           &schema.FieldBinding{Dataset: dsName, Field: c.field, Mode: "list"},
				Expand:            exp,
				LeftParent:        lp,
				StyleRef:          styleRef,
				Style:             inline,
				ConditionalStyles: c.cond,
			})
		}
	}

	// Summary footer row (Row 4)
	if sumColIdx >= 0 && sumColIdx < len(cols) {
		sumRef := schema.CoordToA1(3, sumColIdx)
		labelFormula := `="合  计（共 " + COUNT(` + expandA1 + `) + " 项）"`
		if rmbSummary {
			labelFormula = `="合计人民币（大写）：" + RMB(SUM(` + sumRef + `))`
		}
		if sumColIdx > 0 {
			cells = append(cells, schema.GridCellDef{Row: 4, Col: 0, ColSpan: sumColIdx, Kind: schema.CellFormula, Formula: labelFormula, StyleRef: "sumL"})
		}
		cells = append(cells, schema.GridCellDef{Row: 4, Col: sumColIdx, Kind: schema.CellFormula, Formula: "=SUM(" + sumRef + ")", StyleRef: "sumM"})
		if sumColIdx+1 < len(cols) {
			cells = append(cells, schema.GridCellDef{Row: 4, Col: sumColIdx + 1, ColSpan: len(cols) - sumColIdx - 1, Kind: schema.CellText, Value: "第 ${PAGE_NUM()} / ${TOTAL_PAGES()} 页", StyleRef: "sumL"})
		}
	} else {
		cells = append(cells, schema.GridCellDef{Row: 4, Col: 0, ColSpan: len(cols), Kind: schema.CellFormula, Formula: `="记录总计：" + COUNT(` + expandA1 + `) + " 条"`, StyleRef: "sumL"})
	}

	nextR := 5
	if footerNote != "" {
		cells = append(cells, schema.GridCellDef{Row: nextR, Col: 0, ColSpan: len(cols), Kind: schema.CellText, Value: footerNote, StyleRef: "sign"})
		nextR++
	}
	if chart != nil {
		cells = append(cells, schema.GridCellDef{
			Row: nextR, Col: 0, ColSpan: len(cols), Kind: schema.CellChart, Chart: chart,
			Style: &schema.Style{BgColor: "#FFFFFF", Border: &schema.BorderSet{All: thin}},
		})
	}

	pag := schema.PaginationDef{}
	if fixedRows > 0 {
		pag = schema.PaginationDef{FixedDetailRowsPerPage: fixedRows, PadBlankRows: true, BlankRowTemplateRow: 3}
	}

	return &schema.Template{
		SchemaVersion: schema.CurrentSchemaVersion,
		Mode:          schema.ModeGrid,
		Name:          name,
		Description:   desc,
		PageSetup:     ps,
		Datasets:      []schema.DatasetDef{{Name: dsName, Type: "push", SampleData: sample}},
		Styles: map[string]schema.Style{
			"title": {FontSize: 14.5, Bold: bPtr(true), Align: "center", Valign: "middle", Color: "#0F172A"},
			"meta":  {FontSize: 8.5, Align: "left", Valign: "middle", Color: "#334155"},
			"metaR": {Extends: "meta", Align: "right"},
			"th":    {FontSize: 9, Bold: bPtr(true), Align: "center", Valign: "middle", BgColor: "#F1F5F9", Color: "#0F172A", Border: &schema.BorderSet{All: med}},
			"td":    {FontSize: 8.5, Align: "left", Valign: "middle", Color: "#1E293B", Border: &schema.BorderSet{All: thin}},
			"tdC":   {Extends: "td", Align: "center"},
			"tdR":   {Extends: "td", Align: "right"},
			"sumL":  {FontSize: 9, Bold: bPtr(true), Align: "left", Valign: "middle", BgColor: "#F8FAFC", Color: "#0F172A", Border: &schema.BorderSet{All: med}},
			"sumM":  {Extends: "sumL", Align: "right", Format: "¥#,##0.00"},
			"sign":  {FontSize: 8.5, Align: "left", Valign: "middle", Color: "#475569"},
		},
		Grid: &schema.GridDef{Columns: gridCols, Rows: rows, Pagination: pag, Cells: cells},
	}
}
