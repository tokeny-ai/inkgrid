package server

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"strings"
	"time"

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
				{"name": "render_template_preview", "description": "渲染指定模板的分页布局摘要或 SVG 预览", "inputSchema": map[string]any{"type": "object", "properties": map[string]any{"id": map[string]any{"type": "string"}, "page": map[string]any{"type": "integer", "description": "页码（从 1 开始，默认 1）"}, "includeSvg": map[string]any{"type": "boolean", "description": "是否返回 SVG 预览（默认 false）"}, "datasets": map[string]any{"type": "object", "description": "可选：内联数据集映射"}}, "required": []string{"id"}}},
				{"name": "list_marketplace_templates", "description": "检索墨格内置行业报表与单据套打模板库", "inputSchema": map[string]any{"type": "object", "properties": map[string]any{"category": map[string]any{"type": "string"}, "mode": map[string]any{"type": "string"}, "query": map[string]any{"type": "string"}}}},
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
