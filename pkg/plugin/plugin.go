package plugin

import (
	"context"
	"io"
	"net/http"

	"github.com/tokeny-ai/inkgrid/pkg/layout"
	"github.com/tokeny-ai/inkgrid/pkg/schema"
)

// Principal identifies an authenticated caller (CE default or EE SSO/RBAC).
type Principal struct {
	ID          string
	WorkspaceID string
	Roles       []string
	Scopes      []string
}

type Action string

const (
	ActionRender Action = "render"
	ActionDesign Action = "design"
	ActionAdmin  Action = "admin"
)

// Authenticator is the Open-Core auth extension point (R8).
type Authenticator interface {
	Name() string
	Middleware(next http.Handler) http.Handler
	Authorize(ctx context.Context, principal Principal, action Action, resourceID string) error
}

// SchemaInfo describes tables/columns returned by DataSourceDriver.Introspect.
type SchemaInfo struct {
	Tables []TableInfo `json:"tables"`
}

type TableInfo struct {
	Name    string       `json:"name"`
	Columns []ColumnInfo `json:"columns"`
}

type ColumnInfo struct {
	Name string `json:"name"`
	Type string `json:"type"`
}

// DataSourceDriver allows EE or third-party drivers (e.g. Dameng, Kingbase, Oracle) to register cleanly.
type DataSourceDriver interface {
	Type() string
	Test(ctx context.Context, cfg map[string]any) error
	Introspect(ctx context.Context, cfg map[string]any) (*SchemaInfo, error)
	Query(ctx context.Context, cfg map[string]any, query string, params map[string]any) ([]map[string]any, error)
}

type ExportOptions struct {
	PrintBackground bool
}

// Exporter allows EE or community exporters (e.g. OFD, DOCX, CA-signed PDF) to plug in.
type Exporter interface {
	Format() string
	ContentType() string
	Export(ctx context.Context, doc *layout.LayoutDocument, opts ExportOptions) ([]byte, error)
}

// AssetStore abstracts local filesystem (CE) vs S3/MinIO/OSS (EE).
type AssetStore interface {
	Put(ctx context.Context, id string, contentType string, r io.Reader) error
	Get(ctx context.Context, id string) (io.ReadCloser, string, error)
	Delete(ctx context.Context, id string) error
}

// RenderRequest metadata passed to RenderHooks.
type RenderRequest struct {
	TemplateID string
	Template   *schema.Template
	Format     string
	Principal  Principal
}

// RenderHook allows EE auditing, quota tracking, or async queue routing.
type RenderHook interface {
	BeforeRender(ctx context.Context, req *RenderRequest) error
	AfterRender(ctx context.Context, req *RenderRequest, stats layout.RenderStats, err error)
}
