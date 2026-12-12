package main

import (
	"embed"
	"flag"
	"fmt"
	"io/fs"
	"log"
	"net/http"
	"os"
	"time"

	"github.com/tokeny-ai/inkgrid/internal/seed"
	"github.com/tokeny-ai/inkgrid/internal/server"
	"github.com/tokeny-ai/inkgrid/internal/store"
)

//go:embed all:webui
var webuiAssets embed.FS

func main() {
	defaultAddr := os.Getenv("INKGRID_ADDR")
	if defaultAddr == "" {
		defaultAddr = ":8080"
	}
	defaultData := os.Getenv("INKGRID_DATA_DIR")
	if defaultData == "" {
		defaultData = "./data"
	}
	defaultDriver := os.Getenv("INKGRID_DB_DRIVER")
	if defaultDriver == "" {
		defaultDriver = store.DriverSQLite
	}
	defaultDSN := os.Getenv("INKGRID_DB_DSN")

	defaultSaaS := os.Getenv("INKGRID_SAAS_MODE") == "true" || os.Getenv("INKGRID_SAAS_MODE") == "1"

	addr := flag.String("addr", defaultAddr, "HTTP listen address (e.g. :8080)")
	dataDir := flag.String("data", defaultData, "SQLite & local cache data directory")
	dbDriver := flag.String("db-driver", defaultDriver, "Metadata database driver: sqlite (default) or mysql (RDS multi-replica)")
	dbDSN := flag.String("db-dsn", defaultDSN, "MySQL DSN when --db-driver=mysql (never logged)")
	saasMode := flag.Bool("saas", defaultSaaS, "Enable Cloud SaaS multi-tenant auth & datasource sandbox")
	flag.Parse()

	start := time.Now()
	st, err := store.OpenWithOptions(store.Options{
		Driver:      *dbDriver,
		DSN:         *dbDSN,
		DataDir:     *dataDir,
		RequireKeys: *saasMode,
	})
	if err != nil {
		log.Fatalf("[InkGrid] failed to open store: %v", err)
	}
	defer st.Close()

	if err := seed.SeedBuiltins(st); err != nil {
		log.Printf("[InkGrid] warning seeding builtins: %v", err)
	}
	if !*saasMode {
		if err := seed.SeedDemoERPDatabase(st, *dataDir); err != nil {
			log.Printf("[InkGrid] warning seeding demo ERP sqlite: %v", err)
		}
	}

	subFS, err := fs.Sub(webuiAssets, "webui")
	if err != nil {
		log.Fatalf("[InkGrid] embedded webui error: %v", err)
	}

	srv := server.New(st, subFS)
	srv.SaaSMode = *saasMode
	urlAddr := *addr
	if len(urlAddr) > 0 && urlAddr[0] == ':' {
		urlAddr = "http://localhost" + urlAddr
	}
	modeLabel := "开源自托管 CE"
	if *saasMode {
		modeLabel = "多租户强鉴权 + 数据源沙箱"
	}
	storageLabel := fmt.Sprintf("SQLite WAL (%s)", *dataDir)
	if st.Driver() == store.DriverMySQL {
		storageLabel = "MySQL 8.0 (InnoDB utf8mb4 · 多副本无状态模式)"
	}
	fmt.Printf("\n  墨格 InkGrid v%s 已就绪（启动耗时 %v）\n", server.Version, time.Since(start).Round(time.Millisecond))
	fmt.Printf("  ➜  运行模式:       %s\n", modeLabel)
	fmt.Printf("  ➜  设计器与工作台: %s\n", urlAddr)
	fmt.Printf("  ➜  存储引擎:       %s\n", storageLabel)
	fmt.Printf("  ➜  内置字体:       %v\n\n", srv.Fonts.List())

	httpServer := &http.Server{
		Addr:              *addr,
		Handler:           srv.Handler(),
		ReadHeaderTimeout: 10 * time.Second,
	}
	if err := httpServer.ListenAndServe(); err != nil && err != http.ErrServerClosed {
		log.Fatalf("[InkGrid] server error: %v", err)
	}
}
