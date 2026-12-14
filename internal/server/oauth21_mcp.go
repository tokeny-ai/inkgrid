package server

import (
	"encoding/csv"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"strings"
	"time"

	"github.com/tokeny-ai/inkgrid/internal/aitpl"
	"github.com/tokeny-ai/inkgrid/internal/datasource"
	"github.com/tokeny-ai/inkgrid/internal/marketplace"
	"github.com/tokeny-ai/inkgrid/internal/oauth21"
	"github.com/tokeny-ai/inkgrid/internal/store"
	"github.com/tokeny-ai/inkgrid/pkg/engine"
	"github.com/tokeny-ai/inkgrid/pkg/schema"

)

const inkgridLocalOAuthUserID = "usr_local"

func (s *Server) initOAuth21() *oauth21.Server {
	return oauth21.NewServer(oauth21.Config{
		Prefix:      "ig",
		AppName:     "墨格报表 InkGrid",
		AccentColor: "#f59e0b",
		SupportedScopes: []oauth21.ScopeInfo{
			{Name: "mcp:invoke", Description: "通过 MCP 协议调用墨格报表工具"},
			{Name: "template", Description: "读取、创建与管理报表与单据模板"},
			{Name: "render", Description: "渲染报表预览、分页计算与套打输出"},
			{Name: "ai", Description: "调用智能模板与报表辅助工具"},
		},
		DefaultScopes: []string{"mcp:invoke", "template", "render", "ai"},
		DB: oauth21.DBAdapter{
			Read: func(ctx context.Context) oauth21.Executor {
				return s.Store.DB()
			},
			Write: func(ctx context.Context) oauth21.Executor {
				return s.Store.DB()
			},
			Tx: func(ctx context.Context, fn func(ctx context.Context, exec oauth21.Executor) error) error {
				tx, err := s.Store.DB().BeginTx(ctx, nil)
				if err != nil {
					return err
				}
				if err := fn(ctx, tx); err != nil {
					_ = tx.Rollback()
					return err
				}
				return tx.Commit()
			},
		},
		OriginFunc: func(r *http.Request) string {
			if pub := strings.TrimRight(strings.TrimSpace(os.Getenv("INKGRID_PUBLIC_URL")), "/"); pub != "" {
				return pub
			}
			return ""
		},
		UseHostCookies: func(r *http.Request) bool {
			return r != nil && (r.TLS != nil || strings.EqualFold(r.Header.Get("X-Forwarded-Proto"), "https"))
		},
		SSOEnabled: func() bool {
			return false
		},
				LocalLoginPath: "/workspace",
		ResolveUser: func(r *http.Request) (*oauth21.UserSession, error) {
			if c, err := r.Cookie("ig_session"); err == nil && strings.TrimSpace(c.Value) != "" {
				tok := strings.TrimSpace(c.Value)
				if claims, err := s.Store.VerifySessionToken(tok); err == nil && claims != nil {
					user, uerr := s.Store.GetUser(claims.UserID)
					if uerr == nil && user != nil {
						wsList, werr := s.Store.ListWorkspaces(user.ID)
						if werr != nil {
							return nil, werr
						}
						opts := make([]oauth21.WorkspaceOption, 0, len(wsList))
						for _, ws := range wsList {
							kind := ws.Kind
							if kind == "" {
								kind = "personal"
							}
							role := ws.MyRole
							if role == "" {
								role = "owner"
							}
							opts = append(opts, oauth21.WorkspaceOption{
								ID:   ws.ID,
								Name: ws.Name,
								Kind: kind,
								Role: role,
							})
						}
						disp := user.DisplayName
						if disp == "" {
							disp = user.Name
						}
						return &oauth21.UserSession{
							TenantID:    claims.WorkspaceID,
							UserID:      user.ID,
							DisplayName: disp,
							Email:       user.Email,
							Workspaces:  opts,
						}, nil
					}
				}
			}
			if !s.SaaSMode {
				wsList, werr := s.Store.ListWorkspaces("")
				if werr != nil {
					return nil, werr
				}
				opts := make([]oauth21.WorkspaceOption, 0, len(wsList))
				for _, ws := range wsList {
					opts = append(opts, oauth21.WorkspaceOption{
						ID:   ws.ID,
						Name: ws.Name,
						Kind: "personal",
						Role: "owner",
					})
				}
				if len(opts) == 0 {
					opts = append(opts, oauth21.WorkspaceOption{
						ID:   store.DefaultWorkspaceID,
						Name: "默认工作空间",
						Kind: "personal",
						Role: "owner",
					})
				}
				return &oauth21.UserSession{
					TenantID:    store.DefaultWorkspaceID,
					UserID:      inkgridLocalOAuthUserID,
					DisplayName: "本地用户",
					Workspaces:  opts,
				}, nil
			}
			return nil, errors.New("unauthenticated")
		},
		VerifyWorkspace: func(ctx context.Context, user *oauth21.UserSession, workspaceID string) (bool, error) {
			if user.UserID == inkgridLocalOAuthUserID {
				_, err := s.Store.GetWorkspace(workspaceID)
				return err == nil, nil
			}
			return s.Store.IsWorkspaceMember(workspaceID, user.UserID), nil
		},
	})
}

func (s *Server) registerOAuth21AndMCPRoutes() {
	s.mux.HandleFunc("/.well-known/oauth-protected-resource", s.oauth.HandleProtectedResourceMetadata)
	s.mux.HandleFunc("/.well-known/oauth-protected-resource/mcp", s.oauth.HandleProtectedResourceMetadata)
	s.mux.HandleFunc("/.well-known/oauth-authorization-server", s.oauth.HandleAuthorizationServerMetadata)
	s.mux.HandleFunc("/.well-known/openid-configuration", s.oauth.HandleAuthorizationServerMetadata)
	s.mux.HandleFunc("/oauth/register", s.oauth.HandleRegister)
	s.mux.HandleFunc("/oauth/authorize", s.oauth.HandleAuthorize)
	s.mux.HandleFunc("/oauth/token", s.oauth.HandleToken)
	s.mux.HandleFunc("/oauth/revoke", s.oauth.HandleRevoke)
	s.mux.HandleFunc("/mcp", s.handleMCP)
}

func (s *Server) authenticateOAuthAccessToken(ctx context.Context, rawToken string) (*store.UserRecord, *store.WorkspaceRecord, string, error) {
	tok, err := s.oauth.ResolveAccessToken(ctx, rawToken)
	if err != nil {
		return nil, nil, "", errors.New("OAuth 访问令牌无效或已撤销")
	}
	var user *store.UserRecord
	if tok.UserID != inkgridLocalOAuthUserID {
		if !s.Store.IsWorkspaceMember(tok.WorkspaceID, tok.UserID) {
			return nil, nil, "", errors.New("工作空间成员权限已失效")
		}
		u, uerr := s.Store.GetUser(tok.UserID)
		if uerr != nil || u == nil {
			return nil, nil, "", errors.New("用户账号不存在或已失效")
		}
		user = u
	}
	ws, err := s.Store.GetWorkspace(tok.WorkspaceID)
	if err != nil || ws == nil {
		return nil, nil, "", errors.New("授权工作空间不存在")
	}
	// Comma-separated scopes matches InkGrid's apiKeyAllows helper.
	return user, ws, strings.Join(tok.Scopes, ","), nil
}

func scopeListHas(scopesCSV, want string) bool {
	for _, part := range strings.FieldsFunc(scopesCSV, func(r rune) bool { return r == ',' || r == ' ' }) {
		if strings.EqualFold(strings.TrimSpace(part), want) || part == "*" {
			return true
		}
	}
	return false
}

// handleMCP implements Streamable HTTP JSON-RPC 2.0 MCP Server for InkGrid.
func (s *Server) handleMCP(w http.ResponseWriter, r *http.Request) {
	oauth21.SetMCPCORSHeaders(w, r)
	if r.Method == http.MethodOptions {
		w.WriteHeader(http.StatusNoContent)
		return
	}
	if r.URL.Query().Get("api_key") != "" || r.URL.Query().Get("token") != "" || r.URL.Query().Get("key") != "" {
		s.oauth.WriteMCPChallengeHeader(w, r)
		writeError(w, http.StatusUnauthorized, "inkgrid.auth.query_token_forbidden", "禁止在 URL 参数中传递凭证", nil)
		return
	}
	rawKey, ok := oauth21.ExtractBearerToken(r.Header.Get("Authorization"))
	if !ok {
		s.oauth.WriteMCPChallengeHeader(w, r)
		if r.Header.Get("Cookie") != "" {
			writeError(w, http.StatusUnauthorized, "inkgrid.auth.cookie_forbidden", "MCP 端点禁止 Cookie 认证，请使用 OAuth 2.1 Bearer 令牌或 API Key", nil)
			return
		}
		writeError(w, http.StatusUnauthorized, "inkgrid.auth.bearer_required", "请使用 OAuth 2.1 授权或 Bearer API Key 访问 /mcp", nil)
		return
	}

	var ws *store.WorkspaceRecord
	var scopesCSV string
	if strings.HasPrefix(rawKey, "ig_oa_") {
		var err error
		_, ws, scopesCSV, err = s.authenticateOAuthAccessToken(r.Context(), rawKey)
		if err != nil {
			s.oauth.WriteMCPChallengeHeader(w, r)
			writeError(w, http.StatusUnauthorized, "inkgrid.auth.invalid_oauth_token", err.Error(), nil)
			return
		}
		if !scopeListHas(scopesCSV, "mcp:invoke") {
			writeError(w, http.StatusForbidden, "inkgrid.auth.scope_denied", "当前 OAuth 令牌缺少 mcp:invoke 权限", nil)
			return
		}
	} else if strings.HasPrefix(rawKey, "ig_live_") {
		keyRec, wrec, err := s.Store.VerifyAPIKey(rawKey)
		if err != nil {
			s.oauth.WriteMCPChallengeHeader(w, r)
			writeError(w, http.StatusUnauthorized, "inkgrid.auth.invalid_api_key", err.Error(), nil)
			return
		}
		ws = wrec
		scopesCSV = keyRec.Scopes
	} else {
		s.oauth.WriteMCPChallengeHeader(w, r)
		writeError(w, http.StatusUnauthorized, "inkgrid.auth.invalid_bearer", "无效的 Bearer 令牌格式", nil)
		return
	}

	if r.Method == http.MethodGet {
		w.Header().Set("Allow", "POST, DELETE, OPTIONS")
		http.Error(w, "Method Not Allowed", http.StatusMethodNotAllowed)
		return
	}
	if r.Method == http.MethodDelete {
		w.WriteHeader(http.StatusNoContent)
		return
	}
	if r.Method != http.MethodPost {
		w.Header().Set("Allow", "POST, DELETE, OPTIONS")
		http.Error(w, "Method Not Allowed", http.StatusMethodNotAllowed)
		return
	}

	var rpc struct {
		JSONRPC string         `json:"jsonrpc"`
		ID      any            `json:"id"`
		Method  string         `json:"method"`
		Params  map[string]any `json:"params"`
	}
	if err := json.NewDecoder(io.LimitReader(r.Body, 512<<10)).Decode(&rpc); err != nil {
		w.Header().Set("Content-Type", "application/json; charset=utf-8")
		_ = json.NewEncoder(w).Encode(map[string]any{"jsonrpc": "2.0", "id": nil, "error": map[string]any{"code": -32700, "message": "Parse error"}})
		return
	}
	writeRPC := func(result any) {
		w.Header().Set("Content-Type", "application/json; charset=utf-8")
		_ = json.NewEncoder(w).Encode(map[string]any{"jsonrpc": "2.0", "id": rpc.ID, "result": result})
	}
	writeToolJSON := func(v any) {
		b, _ := json.Marshal(v)
		writeRPC(map[string]any{"content": []map[string]string{{"type": "text", "text": string(b)}}})
	}
	writeToolErr := func(msg string) {
		writeRPC(map[string]any{"isError": true, "content": []map[string]string{{"type": "text", "text": msg}}})
	}

	switch rpc.Method {
	case "initialize":
		writeRPC(map[string]any{
			"protocolVersion": "2025-03-26",
			"serverInfo":      map[string]string{"name": "inkgrid-mcp", "version": "1.0.0"},
			"capabilities":    map[string]any{"tools": map[string]any{}},
		})
	case "notifications/initialized":
		w.WriteHeader(http.StatusAccepted)
	case "ping":
		writeRPC(map[string]any{})
	case "tools/list":
		writeRPC(map[string]any{
			"tools": []map[string]any{
				{"name": "list_workspaces", "description": "查看当前授权的墨格报表工作空间信息", "inputSchema": map[string]any{"type": "object"}},
				{"name": "list_templates", "description": "列出当前工作空间的报表与套打模板", "inputSchema": map[string]any{"type": "object", "properties": map[string]any{"mode": map[string]any{"type": "string", "description": "可选：grid（报表）或 form（单据套打）"}}}},
				{"name": "get_template", "description": "读取指定模板的完整结构定义 JSON", "inputSchema": map[string]any{"type": "object", "properties": map[string]any{"id": map[string]any{"type": "string", "description": "模板 ID"}}, "required": []string{"id"}}},
				{"name": "create_template", "description": "在当前工作空间创建新的报表或单据模板", "inputSchema": map[string]any{"type": "object", "properties": map[string]any{"name": map[string]any{"type": "string"}, "mode": map[string]any{"type": "string", "description": "grid 或 form，默认 grid"}, "definitionJson": map[string]any{"type": "string", "description": "可选：完整 InkGrid 模板 JSON；省略时创建标准空白起步模板"}}, "required": []string{"name"}}},
				{"name": "update_template", "description": "更新指定模板的名称、说明或完整模板定义 JSON（自动记录新版本快照）", "inputSchema": map[string]any{"type": "object", "properties": map[string]any{"id": map[string]any{"type": "string", "description": "模板 ID"}, "name": map[string]any{"type": "string", "description": "可选新名称"}, "description": map[string]any{"type": "string", "description": "可选新简介"}, "definitionJson": map[string]any{"type": "string", "description": "可选完整模板 JSON"}}, "required": []string{"id"}}},
				{"name": "patch_template", "description": "使用结构化增量操作数组（aitpl ops，如 setMeta/setPage/setCols/setRows/setCells/merge/insertRows/setStyles/setDatasets/setElements）精细修改报表模板，无需重写完整 JSON，同时返回自动排版体检评分", "inputSchema": map[string]any{"type": "object", "properties": map[string]any{"id": map[string]any{"type": "string", "description": "模板 ID"}, "ops": map[string]any{"type": "array", "description": "aitpl 操作对象数组，每项含 op 字段（如 {\"op\":\"setMeta\",\"name\":\"新标题\"} 或 {\"op\":\"setCells\",\"cells\":{\"A1\":{\"value\":\"季度汇总\"}}}）", "items": map[string]any{"type": "object"}}}, "required": []string{"id", "ops"}}},
				{"name": "delete_template", "description": "删除当前工作空间内的自定义报表模板（不可删除内置示例模板）", "inputSchema": map[string]any{"type": "object", "properties": map[string]any{"id": map[string]any{"type": "string", "description": "待删除模板 ID"}}, "required": []string{"id"}}},
				{"name": "list_template_versions", "description": "查看指定模板的历史版本列表（含版本号与保存时间）", "inputSchema": map[string]any{"type": "object", "properties": map[string]any{"id": map[string]any{"type": "string", "description": "模板 ID"}}, "required": []string{"id"}}},
				{"name": "restore_template_version", "description": "将指定模板一键回滚到历史版本号", "inputSchema": map[string]any{"type": "object", "properties": map[string]any{"id": map[string]any{"type": "string", "description": "模板 ID"}, "version": map[string]any{"type": "integer", "description": "目标历史版本号"}}, "required": []string{"id", "version"}}},
				{"name": "render_template_preview", "description": "渲染指定模板的分页布局摘要或 SVG 预览", "inputSchema": map[string]any{"type": "object", "properties": map[string]any{"id": map[string]any{"type": "string"}, "page": map[string]any{"type": "integer", "description": "页码（从 1 开始，默认 1）"}, "includeSvg": map[string]any{"type": "boolean", "description": "是否返回 SVG 预览（默认 false）"}, "datasets": map[string]any{"type": "object", "description": "可选：内联数据集映射"}}, "required": []string{"id"}}},
				{"name": "list_marketplace_templates", "description": "检索墨格内置行业报表与单据套打模板库", "inputSchema": map[string]any{"type": "object", "properties": map[string]any{"category": map[string]any{"type": "string"}, "mode": map[string]any{"type": "string"}, "query": map[string]any{"type": "string"}}}},
				{"name": "install_marketplace_template", "description": "从墨格内置行业模板库一键安装模板到当前授权工作空间", "inputSchema": map[string]any{"type": "object", "properties": map[string]any{"marketplaceId": map[string]any{"type": "string", "description": "市场模板 ID（来自 list_marketplace_templates）"}, "name": map[string]any{"type": "string", "description": "可选自定义安装后的模板名称"}}, "required": []string{"marketplaceId"}}},
				{"name": "list_datasources", "description": "列出当前工作空间已配置的数据源元数据（凭据自动脱敏，不返回密码或密钥）", "inputSchema": map[string]any{"type": "object"}},
				{"name": "preview_datasource", "description": "安全只读探查指定数据源的表结构 Schema 或预览前 N 行样例数据（最多 50 行），便于准确配置模板字段绑定", "inputSchema": map[string]any{"type": "object", "properties": map[string]any{"id": map[string]any{"type": "string", "description": "数据源 ID（来自 list_datasources）"}, "query": map[string]any{"type": "string", "description": "可选：只读查询语句（省略时优先返回表结构 Schema）"}, "jsonPath": map[string]any{"type": "string", "description": "可选：HTTP JSON 数据源的提取路径"}, "limit": map[string]any{"type": "integer", "description": "预览行数上限（默认 20，最大 50）"}, "includeSchema": map[string]any{"type": "boolean", "description": "是否同时探查表结构 Schema（默认 true）"}}, "required": []string{"id"}}},
				{"name": "get_template_sample_csv", "description": "根据模板绑定的数据集字段导出标准样例 CSV 文本与字段清单，便于批量套打填报数据", "inputSchema": map[string]any{"type": "object", "properties": map[string]any{"id": map[string]any{"type": "string", "description": "模板 ID"}, "rows": map[string]any{"type": "integer", "description": "生成样例行数（默认 3，上限 20）"}}, "required": []string{"id"}}},
			},
		})
	case "tools/call":
		name, _ := rpc.Params["name"].(string)
		args, _ := rpc.Params["arguments"].(map[string]any)
		switch name {
		case "list_workspaces":
			writeToolJSON(map[string]any{
				"workspaces": []map[string]any{{
					"id":   ws.ID,
					"name": ws.Name,
					"kind": ws.Kind,
					"plan": ws.Plan,
				}},
			})
		case "list_templates":
			if !scopeListHas(scopesCSV, "template") {
				writeToolErr("缺少 template 权限")
				return
			}
			mode, _ := args["mode"].(string)
			list, err := s.Store.ListTemplatesForWorkspace(ws.ID, strings.TrimSpace(mode))
			if err != nil {
				writeToolErr("读取模板列表失败: " + err.Error())
				return
			}
			if list == nil {
				list = []store.TemplateRecord{}
			}
			writeToolJSON(map[string]any{"workspaceId": ws.ID, "templates": list})
		case "get_template":
			if !scopeListHas(scopesCSV, "template") {
				writeToolErr("缺少 template 权限")
				return
			}
			id, _ := args["id"].(string)
			rec, err := s.Store.GetTemplateForWorkspace(ws.ID, strings.TrimSpace(id))
			if err != nil {
				writeToolErr("模板不存在: " + err.Error())
				return
			}
			writeToolJSON(rec)
		case "create_template":
			if !scopeListHas(scopesCSV, "template") {
				writeToolErr("缺少 template 权限")
				return
			}
			tName, _ := args["name"].(string)
			tName = strings.TrimSpace(tName)
			if tName == "" {
				writeToolErr("name 不能为空")
				return
			}
			modeStr, _ := args["mode"].(string)
			if modeStr != "form" {
				modeStr = "grid"
			}
			defJSON, _ := args["definitionJson"].(string)
			var raw []byte
			if strings.TrimSpace(defJSON) != "" {
				raw = []byte(defJSON)
			} else {
				raw = []byte(fmt.Sprintf(`{"version":"1.0","name":%q,"mode":%q,"page":{"size":"A4","orientation":"portrait","marginMm":{"top":12,"right":12,"bottom":12,"left":12}},"grid":{"columns":[{"widthMm":40},{"widthMm":50},{"widthMm":50},{"widthMm":46}],"rows":[{"heightMm":10},{"heightMm":9}],"cells":[{"r":0,"c":0,"cs":4,"value":%q,"style":{"bold":true,"fontSizePt":13,"align":"center"}}]}}`, tName, modeStr, tName))
			}
			tpl, err := schema.Parse(raw)
			if err != nil {
				writeToolErr("模板定义解析失败: " + err.Error())
				return
			}
			if tpl.Name == "" {
				tpl.Name = tName
			}
			if err := schema.Validate(tpl); err != nil {
				writeToolErr("模板校验失败: " + err.Error())
				return
			}
			rec, err := s.Store.SaveTemplateForWorkspace(ws.ID, "", tpl, false)
			if err != nil {
				writeToolErr("保存模板失败: " + err.Error())
				return
			}
			writeToolJSON(rec)
		case "render_template_preview":
			if !scopeListHas(scopesCSV, "render") {
				writeToolErr("缺少 render 权限")
				return
			}
			id, _ := args["id"].(string)
			rec, err := s.Store.GetTemplateForWorkspace(ws.ID, strings.TrimSpace(id))
			if err != nil {
				writeToolErr("模板不存在: " + err.Error())
				return
			}
			tpl, err := schema.Parse(rec.Definition)
			if err != nil {
				writeToolErr("模板解析失败: " + err.Error())
				return
			}
			datasets := map[string][]map[string]any{}
			if dsRaw, ok := args["datasets"].(map[string]any); ok {
				for k, v := range dsRaw {
					if arr, ok := v.([]any); ok {
						rows := make([]map[string]any, 0, len(arr))
						for _, item := range arr {
							if m, ok := item.(map[string]any); ok {
								rows = append(rows, m)
							}
						}
						datasets[k] = rows
					}
				}
			}
			page := 1
			if pNum, ok := args["page"].(float64); ok && int(pNum) > 0 {
				page = int(pNum)
			}
			includeSVG, _ := args["includeSvg"].(bool)
			in := engine.RenderInput{
				Template:     tpl,
				Datasets:     datasets,
				ResolveAsset: s.assetResolverForWorkspace(ws.ID),
				Fonts:        s.Fonts,
			}
			start := time.Now()
			out, err := engine.RenderLayout(in)
			s.Store.RecordAuditForWorkspace(ws.ID, rec.ID, "mcp_preview", pageCount(out), time.Since(start).Milliseconds(), err)
			if err != nil {
				writeToolErr("渲染失败: " + err.Error())
				return
			}
			res := map[string]any{
				"templateId": rec.ID,
				"name":       rec.Name,
				"pages":      len(out.Document.Pages),
			}

			if includeSVG {
				svg, serr := engine.RenderSVG(in, page)
				if serr == nil {
					if len(svg) > 32768 {
						svg = svg[:32768] + "<!-- truncated -->"
					}
					res["svg"] = svg
				}
			}
			writeToolJSON(res)
		case "list_marketplace_templates":
			cat, _ := args["category"].(string)
			mode, _ := args["mode"].(string)
			q, _ := args["query"].(string)
			items, cats := marketplace.List(cat, mode, "", q)
			writeToolJSON(map[string]any{"items": items, "categories": cats})
		case "install_marketplace_template":
			if !scopeListHas(scopesCSV, "template") {
				writeToolErr("缺少 template 权限")
				return
			}
			mid, _ := args["marketplaceId"].(string)
			mid = strings.TrimSpace(mid)
			if mid == "" {
				writeToolErr("marketplaceId 不能为空")
				return
			}
			it, ok := marketplace.Get(mid)
			if !ok || it.Template == nil {
				writeToolErr("市场模板不存在: " + mid)
				return
			}
			rawTpl, err := json.Marshal(it.Template)
			if err != nil {
				writeToolErr("克隆模板失败: " + err.Error())
				return
			}
			tplCopy, err := schema.Parse(rawTpl)
			if err != nil {
				writeToolErr("解析市场模板失败: " + err.Error())
				return
			}
			if customName, ok := args["name"].(string); ok && strings.TrimSpace(customName) != "" {
				tplCopy.Name = strings.TrimSpace(customName)
			}
			rec, err := s.Store.SaveTemplateForWorkspace(ws.ID, "", tplCopy, false)
			if err != nil {
				writeToolErr("安装模板失败: " + err.Error())
				return
			}
			writeToolJSON(map[string]any{
				"installed":     true,
				"marketplaceId": mid,
				"template":      rec,
			})
		case "update_template":
			if !scopeListHas(scopesCSV, "template") {
				writeToolErr("缺少 template 权限")
				return
			}
			id, _ := args["id"].(string)
			id = strings.TrimSpace(id)
			if id == "" {
				writeToolErr("id 不能为空")
				return
			}
			rec, err := s.Store.GetTemplateForWorkspace(ws.ID, id)
			if err != nil {
				writeToolErr("模板不存在或无权访问: " + err.Error())
				return
			}
			var tpl *schema.Template
			if defJSON, ok := args["definitionJson"].(string); ok && strings.TrimSpace(defJSON) != "" {
				tpl, err = schema.Parse([]byte(defJSON))
				if err != nil {
					writeToolErr("模板定义解析失败: " + err.Error())
					return
				}
			} else {
				tpl, err = schema.Parse(rec.Definition)
				if err != nil {
					writeToolErr("现有模板解析失败: " + err.Error())
					return
				}
			}
			if newName, ok := args["name"].(string); ok && strings.TrimSpace(newName) != "" {
				tpl.Name = strings.TrimSpace(newName)
			}
			if newDesc, ok := args["description"].(string); ok {
				tpl.Description = strings.TrimSpace(newDesc)
			}
			if err := schema.Validate(tpl); err != nil {
				writeToolErr("模板校验失败: " + err.Error())
				return
			}
			saved, err := s.Store.SaveTemplateForWorkspace(ws.ID, rec.ID, tpl, false)
			if err != nil {
				writeToolErr("更新模板失败: " + err.Error())
				return
			}
			writeToolJSON(saved)
		case "patch_template":
			if !scopeListHas(scopesCSV, "template") {
				writeToolErr("缺少 template 权限")
				return
			}
			id, _ := args["id"].(string)
			id = strings.TrimSpace(id)
			if id == "" {
				writeToolErr("id 不能为空")
				return
			}
			rawOpsAny, ok := args["ops"].([]any)
			if !ok || len(rawOpsAny) == 0 {
				writeToolErr("ops 必须为非空操作数组")
				return
			}
			ops := make([]json.RawMessage, 0, len(rawOpsAny))
			for i, item := range rawOpsAny {
				b, err := json.Marshal(item)
				if err != nil {
					writeToolErr(fmt.Sprintf("ops[%d] 序列化失败: %v", i, err))
					return
				}
				ops = append(ops, b)
			}
			rec, err := s.Store.GetTemplateForWorkspace(ws.ID, id)
			if err != nil {
				writeToolErr("模板不存在或无权访问: " + err.Error())
				return
			}
			tpl, err := schema.Parse(rec.Definition)
			if err != nil {
				writeToolErr("模板解析失败: " + err.Error())
				return
			}
			nextTpl, editRes, err := aitpl.Apply(tpl, ops)
			if err != nil {
				writeToolErr("增量编辑失败: " + err.Error())
				return
			}
			if err := schema.Validate(nextTpl); err != nil {
				writeToolErr("编辑后模板校验失败: " + err.Error())
				return
			}
			saved, err := s.Store.SaveTemplateForWorkspace(ws.ID, rec.ID, nextTpl, false)
			if err != nil {
				writeToolErr("保存修改失败: " + err.Error())
				return
			}
			report := aitpl.Check(nextTpl, aitpl.CheckInput{Fonts: s.Fonts})
			writeToolJSON(map[string]any{
				"templateId": saved.ID,
				"name":       saved.Name,
				"version":    saved.Version,
				"edit":       editRes,
				"check": map[string]any{
					"valid":    report.Valid,
					"passed":   report.Passed,
					"score":    report.Score,
					"pages":    report.Pages,
					"findings": report.Findings,
				},
			})
		case "delete_template":
			if !scopeListHas(scopesCSV, "template") {
				writeToolErr("缺少 template 权限")
				return
			}
			id, _ := args["id"].(string)
			id = strings.TrimSpace(id)
			if id == "" {
				writeToolErr("id 不能为空")
				return
			}
			if err := s.Store.DeleteTemplateForWorkspace(ws.ID, id); err != nil {
				writeToolErr("删除模板失败（仅可删除本空间自定义模板）: " + err.Error())
				return
			}
			writeToolJSON(map[string]any{"deleted": true, "id": id})
		case "list_template_versions":
			if !scopeListHas(scopesCSV, "template") {
				writeToolErr("缺少 template 权限")
				return
			}
			id, _ := args["id"].(string)
			id = strings.TrimSpace(id)
			if id == "" {
				writeToolErr("id 不能为空")
				return
			}
			if _, err := s.Store.GetTemplateForWorkspace(ws.ID, id); err != nil {
				writeToolErr("模板不存在或无权访问: " + err.Error())
				return
			}
			vers, err := s.Store.ListTemplateVersions(id)
			if err != nil {
				writeToolErr("读取版本历史失败: " + err.Error())
				return
			}
			writeToolJSON(map[string]any{"templateId": id, "total": len(vers), "versions": vers})
		case "restore_template_version":
			if !scopeListHas(scopesCSV, "template") {
				writeToolErr("缺少 template 权限")
				return
			}
			id, _ := args["id"].(string)
			id = strings.TrimSpace(id)
			verFloat, _ := args["version"].(float64)
			ver := int(verFloat)
			if id == "" || ver <= 0 {
				writeToolErr("id 与合法的正整数 version 不能为空")
				return
			}
			restored, err := s.Store.RestoreTemplateVersionForWorkspace(ws.ID, id, ver)
			if err != nil {
				writeToolErr("回滚版本失败: " + err.Error())
				return
			}
			writeToolJSON(map[string]any{
				"restored":        true,
				"restoredFromVer": ver,
				"template":        restored,
			})
		case "list_datasources":
			if !scopeListHas(scopesCSV, "template") && !scopeListHas(scopesCSV, "render") {
				writeToolErr("缺少 template 或 render 权限")
				return
			}
			list, err := s.Store.ListDatasourcesForWorkspace(ws.ID, true)
			if err != nil {
				writeToolErr("读取数据源列表失败: " + err.Error())
				return
			}
			writeToolJSON(map[string]any{"workspaceId": ws.ID, "total": len(list), "datasources": list})
		case "preview_datasource":
			if !scopeListHas(scopesCSV, "template") && !scopeListHas(scopesCSV, "render") {
				writeToolErr("缺少 template 或 render 权限")
				return
			}
			id, _ := args["id"].(string)
			id = strings.TrimSpace(id)
			if id == "" {
				writeToolErr("数据源 id 不能为空")
				return
			}
			rec, err := s.Store.GetDatasourceForWorkspace(ws.ID, id, false)
			if err != nil {
				writeToolErr("数据源不存在或无权访问: " + err.Error())
				return
			}
			dsCfg := datasource.Config{
				ID:                  rec.ID,
				Name:                rec.Name,
				Type:                rec.Type,
				Settings:            rec.Settings,
				AllowPrivateNetwork: store.PlanSpecFor(ws.Plan).AllowPrivateSQL,
			}
			queryStr, _ := args["query"].(string)
			jsonPath, _ := args["jsonPath"].(string)
			limit := 20
			if lv, ok := args["limit"].(float64); ok && int(lv) > 0 {
				limit = int(lv)
			}
			if limit > 50 {
				limit = 50
			}
			includeSchema := true
			if inc, ok := args["includeSchema"].(bool); ok {
				includeSchema = inc
			}
			out := map[string]any{
				"datasourceId": rec.ID,
				"name":         rec.Name,
				"type":         rec.Type,
			}
			if includeSchema || strings.TrimSpace(queryStr) == "" {
				if info, serr := s.Datasources.Introspect(r.Context(), dsCfg); serr == nil {
					out["schema"] = info
				} else if strings.TrimSpace(queryStr) == "" {
					writeToolErr("数据源探查失败: " + serr.Error())
					return
				}
			}
			if strings.TrimSpace(queryStr) != "" {
				rows, qerr := s.Datasources.Query(r.Context(), dsCfg, queryStr, jsonPath, nil, limit)
				if qerr != nil {
					writeToolErr("数据源查询失败: " + qerr.Error())
					return
				}
				out["rows"] = rows
				out["count"] = len(rows)
			}
			writeToolJSON(out)
		case "get_template_sample_csv":
			if !scopeListHas(scopesCSV, "template") && !scopeListHas(scopesCSV, "render") {
				writeToolErr("缺少 template 或 render 权限")
				return
			}
			id, _ := args["id"].(string)
			id = strings.TrimSpace(id)
			if id == "" {
				writeToolErr("id 不能为空")
				return
			}
			rec, err := s.Store.GetTemplateForWorkspace(ws.ID, id)
			if err != nil {
				writeToolErr("模板不存在或无权访问: " + err.Error())
				return
			}
			tpl, err := schema.Parse(rec.Definition)
			if err != nil {
				writeToolErr("模板解析失败: " + err.Error())
				return
			}
			rowCnt := 3
			if rv, ok := args["rows"].(float64); ok && int(rv) > 0 {
				rowCnt = int(rv)
			}
			if rowCnt > 20 {
				rowCnt = 20
			}
			primaryDS, fields, sampleRows := inspectTemplateBatchFields(tpl)
			if len(fields) == 0 {
				fields = []string{"title", "name", "code", "amount", "date"}
			}
			var buf bytes.Buffer
			cw := csv.NewWriter(&buf)
			_ = cw.Write(fields)
			previewRows := make([]map[string]string, 0, rowCnt)
			for i := 0; i < rowCnt; i++ {
				row := make([]string, len(fields))
				rowMap := make(map[string]string, len(fields))
				if len(sampleRows) > 0 {
					src := sampleRows[i%len(sampleRows)]
					for j, f := range fields {
						val := ""
						if src[f] != nil {
							val = fmt.Sprintf("%v", src[f])
						}
						row[j] = val
						rowMap[f] = val
					}
				} else {
					for j, f := range fields {
						val := fmt.Sprintf("示例_%s_%d", f, i+1)
						row[j] = val
						rowMap[f] = val
					}
				}
				_ = cw.Write(row)
				previewRows = append(previewRows, rowMap)
			}
			cw.Flush()
			writeToolJSON(map[string]any{
				"templateId":     rec.ID,
				"name":           rec.Name,
				"primaryDataset": primaryDS,
				"fields":         fields,
				"sampleRows":     previewRows,
				"sampleCsv":      buf.String(),
			})
		default:
			writeToolErr("unknown tool: " + name)
		}
	default:
		if strings.HasPrefix(rpc.Method, "notifications/") {
			w.WriteHeader(http.StatusAccepted)
			return
		}
		w.Header().Set("Content-Type", "application/json; charset=utf-8")
		_ = json.NewEncoder(w).Encode(map[string]any{"jsonrpc": "2.0", "id": rpc.ID, "error": map[string]any{"code": -32601, "message": "Method not found"}})
	}
}
