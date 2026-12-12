package server

import (
	"bytes"
	"encoding/csv"
	"encoding/json"
	"fmt"
	"net/http"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/xuri/excelize/v2"

	"github.com/tokeny-ai/inkgrid/pkg/engine"
	"github.com/tokeny-ai/inkgrid/pkg/schema"
)

var rePlaceholder = regexp.MustCompile(`\$\{([a-zA-Z0-9_\.]+)\}`)

type templateFieldHint struct {
	Dataset string   `json:"dataset"`
	Fields  []string `json:"fields"`
}

// inspectTemplateBatchFields discovers the primary dataset and all bindable field names for a template.
func inspectTemplateBatchFields(tpl *schema.Template) (primaryDS string, fields []string, sampleRows []map[string]any) {
	fieldSet := make(map[string]bool)
	addField := func(f string) {
		f = strings.TrimSpace(f)
		if f == "" || fieldSet[f] {
			return
		}
		fieldSet[f] = true
		fields = append(fields, f)
	}

	// 1. Prefer first dataset with sampleData
	for _, ds := range tpl.Datasets {
		if primaryDS == "" {
			primaryDS = ds.Name
		}
		if len(ds.SampleData) > 0 {
			primaryDS = ds.Name
			sampleRows = ds.SampleData
			keys := make([]string, 0, len(ds.SampleData[0]))
			for k := range ds.SampleData[0] {
				keys = append(keys, k)
			}
			sort.Strings(keys)
			for _, k := range keys {
				addField(k)
			}
			break
		}
	}

	// 2. Also scan ${...} placeholders across Form elements or Grid cells
	scanStr := func(s string) {
		for _, m := range rePlaceholder.FindAllStringSubmatch(s, -1) {
			token := m[1]
			if idx := strings.IndexByte(token, '.'); idx > 0 {
				ds := token[:idx]
				fld := token[idx+1:]
				if primaryDS == "" {
					primaryDS = ds
				}
				if ds == primaryDS {
					addField(fld)
				}
			} else {
				addField(token)
			}
		}
	}

	if tpl.Form != nil {
		for _, el := range tpl.Form.Elements {
			scanStr(el.Value)
		}
	}
	if tpl.Grid != nil {
		for _, c := range tpl.Grid.Cells {
			scanStr(c.Value)
			if c.Binding != nil {
				if primaryDS == "" {
					primaryDS = c.Binding.Dataset
				}
				if c.Binding.Dataset == primaryDS {
					addField(c.Binding.Field)
				}
			}
		}
	}
	if primaryDS == "" {
		primaryDS = "data"
	}
	return primaryDS, fields, sampleRows
}

// GET /api/v1/templates/{id}/sample.csv — generates a ready-to-edit Chinese Excel UTF-8 BOM CSV for batch printing.
func (s *Server) handleTemplateSampleCSV(w http.ResponseWriter, r *http.Request) {
	wsID := s.currentWorkspaceID(r.Context())
	rec, err := s.Store.GetTemplateForWorkspace(wsID, r.PathValue("id"))
	if err != nil {
		writeError(w, http.StatusNotFound, "inkgrid.store.not_found", "模板不存在", nil)
		return
	}
	tpl, err := schema.Parse(rec.Definition)
	if err != nil {
		writeSchemaErr(w, err)
		return
	}

	_, fields, sampleRows := inspectTemplateBatchFields(tpl)
	if len(fields) == 0 {
		fields = []string{"title", "name", "code", "amount", "date"}
	}

	var buf bytes.Buffer
	// Write UTF-8 BOM so Excel on Windows opens Chinese headers cleanly without mojibake
	buf.Write([]byte{0xEF, 0xBB, 0xBF})
	cw := csv.NewWriter(&buf)
	_ = cw.Write(fields)

	if len(sampleRows) > 0 {
		// Output 3 sample rows (duplicate & vary if template only has 1 sample row)
		for i := 0; i < 3; i++ {
			src := sampleRows[i%len(sampleRows)]
			row := make([]string, len(fields))
			for j, f := range fields {
				val := fmt.Sprintf("%v", src[f])
				if src[f] == nil {
					val = ""
				}
				if i > 0 && len(sampleRows) == 1 && (strings.Contains(strings.ToLower(f), "no") || strings.Contains(strings.ToLower(f), "code") || strings.Contains(strings.ToLower(f), "id")) {
					val = fmt.Sprintf("%s-%02d", val, i+1)
				}
				row[j] = val
			}
			_ = cw.Write(row)
		}
	} else {
		for i := 1; i <= 3; i++ {
			row := make([]string, len(fields))
			for j, f := range fields {
				row[j] = fmt.Sprintf("示例_%s_%d", f, i)
			}
			_ = cw.Write(row)
		}
	}
	cw.Flush()

	w.Header().Set("Content-Type", "text/csv; charset=utf-8")
	w.Header().Set("Content-Disposition", fmt.Sprintf(`attachment; filename="%s_batch_sample.csv"`, sanitizeFilename(tpl.Name)))
	_, _ = w.Write(buf.Bytes())
}

// parseSpreadsheetRows parses either .xlsx or .csv into headers + []map[string]any rows.
func parseSpreadsheetRows(filename string, raw []byte) ([]string, []map[string]any, error) {
	low := strings.ToLower(filename)
	var matrix [][]string

	if strings.HasSuffix(low, ".xlsx") {
		// Cap decompressed size: a few-KB zip bomb would otherwise expand to gigabytes in memory.
		f, err := excelize.OpenReader(bytes.NewReader(raw), excelize.Options{UnzipSizeLimit: maxSpreadsheetUnzipBytes})
		if err != nil {
			return nil, nil, fmt.Errorf("解析 Excel (.xlsx) 失败: %w", err)
		}
		defer f.Close()
		sheets := f.GetSheetList()
		if len(sheets) == 0 {
			return nil, nil, fmt.Errorf("Excel 文件中不包含任何工作表")
		}
		rows, err := f.GetRows(sheets[0])
		if err != nil {
			return nil, nil, fmt.Errorf("读取工作表失败: %w", err)
		}
		matrix = rows
	} else {
		// Strip UTF-8 BOM if present
		cleaned := bytes.TrimPrefix(raw, []byte{0xEF, 0xBB, 0xBF})
		cr := csv.NewReader(bytes.NewReader(cleaned))
		cr.FieldsPerRecord = -1
		cr.LazyQuotes = true
		rows, err := cr.ReadAll()
		if err != nil {
			return nil, nil, fmt.Errorf("解析 CSV 失败: %w", err)
		}
		matrix = rows
	}

	if len(matrix) < 2 {
		return nil, nil, fmt.Errorf("表格至少需要 1 行表头和 1 行数据")
	}

	headers := make([]string, len(matrix[0]))
	for i, h := range matrix[0] {
		headers[i] = strings.TrimSpace(h)
	}

	out := make([]map[string]any, 0, len(matrix)-1)
	for _, r := range matrix[1:] {
		nonEmpty := false
		m := make(map[string]any, len(headers))
		for i, h := range headers {
			if h == "" {
				continue
			}
			val := ""
			if i < len(r) {
				val = strings.TrimSpace(r[i])
			}
			if val != "" {
				nonEmpty = true
			}
			// Preserve numeric strings cleanly for formulas (e.g. RMB/SUM)
			if num, err := strconv.ParseFloat(val, 64); err == nil && val != "" && !strings.HasPrefix(val, "0") && len(val) < 12 {
				m[h] = num
			} else {
				m[h] = val
			}
		}
		if nonEmpty {
			out = append(out, m)
		}
	}
	if len(out) == 0 {
		return nil, nil, fmt.Errorf("未检测到有效数据行")
	}
	return headers, out, nil
}

// POST /api/v1/templates/{id}/excel-batch/preview
func (s *Server) handleExcelBatchPreview(w http.ResponseWriter, r *http.Request) {
	wsID := s.currentWorkspaceID(r.Context())
	rec, err := s.Store.GetTemplateForWorkspace(wsID, r.PathValue("id"))
	if err != nil {
		writeError(w, http.StatusNotFound, "inkgrid.store.not_found", "模板不存在", nil)
		return
	}
	tpl, err := schema.Parse(rec.Definition)
	if err != nil {
		writeSchemaErr(w, err)
		return
	}

	raw, hdr, ok := readUploadedFile(w, r, maxSpreadsheetBytes)
	if !ok {
		return
	}

	headers, rows, err := parseSpreadsheetRows(hdr.Filename, raw)
	if err != nil {
		writeError(w, http.StatusBadRequest, "inkgrid.batch.parse_failed", err.Error(), nil)
		return
	}

	primaryDS, tplFields, _ := inspectTemplateBatchFields(tpl)
	autoMapping := make(map[string]string)
	for _, tf := range tplFields {
		for _, col := range headers {
			if strings.EqualFold(tf, col) {
				autoMapping[tf] = col
				break
			}
		}
	}

	previewRows := rows
	if len(previewRows) > 5 {
		previewRows = rows[:5]
	}
	ws := tenantFromCtx(r.Context()).Workspace
	writeJSON(w, http.StatusOK, map[string]any{
		"filename":       hdr.Filename,
		"headers":        headers,
		"totalRows":      len(rows),
		"maxBatchSize":   ws.MaxBatchSize,
		"primaryDS":      primaryDS,
		"templateFields": tplFields,
		"autoMapping":    autoMapping,
		"previewRows":    previewRows,
	})
}

// POST /api/v1/templates/{id}/render/excel-batch — uploads .xlsx or .csv and returns a merged multi-page vector PDF.
func (s *Server) handleRenderExcelBatch(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	ws := tenantFromCtx(ctx).Workspace
	rec, err := s.Store.GetTemplateForWorkspace(ws.ID, r.PathValue("id"))
	if err != nil {
		writeError(w, http.StatusNotFound, "inkgrid.store.not_found", "模板不存在", nil)
		return
	}
	tpl, err := schema.Parse(rec.Definition)
	if err != nil {
		writeSchemaErr(w, err)
		return
	}

	raw, hdr, ok := readUploadedFile(w, r, maxSpreadsheetBytes)
	if !ok {
		return
	}

	_, rows, err := parseSpreadsheetRows(hdr.Filename, raw)
	if err != nil {
		writeError(w, http.StatusBadRequest, "inkgrid.batch.parse_failed", err.Error(), nil)
		return
	}

	if ws.MaxBatchSize > 0 && len(rows) > ws.MaxBatchSize {
		writeError(w, http.StatusPaymentRequired, "inkgrid.saas.batch_limit_exceeded",
			fmt.Sprintf("当前套餐（%s）单次 Excel 批量套打上限为 %d 份，本次上传 %d 行，请在「云工作台」升级套餐", ws.Plan, ws.MaxBatchSize, len(rows)), nil)
		return
	}
	if err := s.checkRenderQuota(ctx, len(rows)); err != nil {
		writeError(w, http.StatusPaymentRequired, "inkgrid.saas.quota_exceeded", err.Error(), nil)
		return
	}

	primaryDS, _, sampleRows := inspectTemplateBatchFields(tpl)
	if customDS := strings.TrimSpace(r.FormValue("datasetName")); customDS != "" {
		primaryDS = customDS
	}
	var mapping map[string]string
	if mapStr := strings.TrimSpace(r.FormValue("mapping")); mapStr != "" {
		_ = json.Unmarshal([]byte(mapStr), &mapping)
	}
	var offset schema.OffsetMm
	offset.X, _ = strconv.ParseFloat(r.FormValue("offsetX"), 64)
	offset.Y, _ = strconv.ParseFloat(r.FormValue("offsetY"), 64)

	// Base sample row so unmapped fields keep clean fallback defaults rather than blank gaps
	baseSample := map[string]any{}
	if len(sampleRows) > 0 {
		for k, v := range sampleRows[0] {
			baseSample[k] = v
		}
	}

	inputs := make([]engine.RenderInput, 0, len(rows))
	for _, row := range rows {
		merged := make(map[string]any, len(baseSample)+len(row))
		for k, v := range baseSample {
			merged[k] = v
		}
		// Direct same-name columns
		for k, v := range row {
			merged[k] = v
		}
		// Explicit column mapping overrides (templateField -> csvColumn)
		for tplField, colName := range mapping {
			if colName == "" {
				continue
			}
			if v, ok := row[colName]; ok {
				merged[tplField] = v
			}
		}

		// Populate both primary dataset AND params so both ${ds.field} and ${field} templates render cleanly
		dsMap := map[string][]map[string]any{
			primaryDS: {merged},
		}
		// Keep secondary datasets' sample data intact for composite forms (e.g. header + detail)
		for _, ds := range tpl.Datasets {
			if ds.Name != primaryDS && len(ds.SampleData) > 0 {
				dsMap[ds.Name] = ds.SampleData
			}
		}
		inputs = append(inputs, engine.RenderInput{
			Params:      merged,
			Datasets:    dsMap,
			PrintOffset: offset,
		})
	}

	effectiveTpl := applySaaSPlanWatermark(ctx, tpl)
	start := time.Now()
	pdfBytes, pages, err := engine.RenderBatchPDF(effectiveTpl, inputs, s.assetResolverForWorkspace(ws.ID), s.Fonts)
	s.Store.RecordAuditForWorkspace(ws.ID, rec.ID, "excel_batch_pdf", pages, time.Since(start).Milliseconds(), err)
	if err != nil {
		writeEngineErr(w, err)
		return
	}
	s.Store.IncrementUsage(ws.ID, len(rows), pages, 0, 1)

	w.Header().Set("Content-Type", "application/pdf")
	w.Header().Set("Content-Disposition", fmt.Sprintf(`inline; filename="%s_batch_%d.pdf"`, sanitizeFilename(tpl.Name), len(rows)))
	w.Header().Set("X-InkGrid-Pages", fmt.Sprintf("%d", pages))
	w.Header().Set("X-InkGrid-Rows", fmt.Sprintf("%d", len(rows)))
	_, _ = w.Write(pdfBytes)
}
