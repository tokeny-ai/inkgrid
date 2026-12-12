package store

import (
	"bytes"
	"context"
	"errors"
	"os"
	"strings"
	"testing"

	"github.com/tokeny-ai/inkgrid/pkg/schema"
)

const testClusterMasterKey = "0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef"

func TestMySQLOptionsFailClosedValidation(t *testing.T) {
	t.Setenv("INKGRID_MASTER_KEY", "")
	t.Setenv("INKGRID_SECRET_KEY", "")

	// 1. Unsupported driver rejected
	if _, err := OpenWithOptions(Options{
		Driver:  "oracle",
		DataDir: t.TempDir(),
	}); err == nil {
		t.Fatal("expected unsupported driver error")
	}

	// 2. MySQL SaaS/SSO mode without cluster key fails closed
	if _, err := OpenWithOptions(Options{
		Driver:      DriverMySQL,
		DSN:         "user:pass@tcp(127.0.0.1:3306)/inkgrid",
		DataDir:     t.TempDir(),
		RequireKeys: true,
	}); err == nil || !strings.Contains(err.Error(), "INKGRID_MASTER_KEY") {
		t.Fatalf("expected missing INKGRID_MASTER_KEY error, got: %v", err)
	}

	// 3. MySQL mode without DSN fails closed
	if _, err := OpenWithOptions(Options{
		Driver:    DriverMySQL,
		DSN:       "",
		DataDir:   t.TempDir(),
		MasterKey: testClusterMasterKey,
	}); err == nil || !strings.Contains(err.Error(), "INKGRID_DB_DSN") {
		t.Fatalf("expected missing DSN error, got: %v", err)
	}

	// 4. MySQL mode without database name in DSN fails closed
	if _, err := OpenWithOptions(Options{
		Driver:    DriverMySQL,
		DSN:       "user:pass@tcp(127.0.0.1:3306)/",
		DataDir:   t.TempDir(),
		MasterKey: testClusterMasterKey,
	}); err == nil || !strings.Contains(err.Error(), "database name") {
		t.Fatalf("expected missing database name error, got: %v", err)
	}
}

func TestMultiPodDeterministicKeyDerivation(t *testing.T) {
	t.Setenv("INKGRID_MASTER_KEY", "")
	t.Setenv("INKGRID_SECRET_KEY", "")

	podA, err := OpenWithOptions(Options{
		Driver:    DriverSQLite,
		DataDir:   t.TempDir(),
		MasterKey: testClusterMasterKey,
	})
	if err != nil {
		t.Fatalf("open podA: %v", err)
	}
	defer podA.Close()

	podB, err := OpenWithOptions(Options{
		Driver:    DriverSQLite,
		DataDir:   t.TempDir(),
		MasterKey: testClusterMasterKey,
	})
	if err != nil {
		t.Fatalf("open podB: %v", err)
	}
	defer podB.Close()

	// Session signed on Pod A must verify cleanly on Pod B (stateless K8s load balancing)
	tok := podA.SignSessionToken("usr_10086", "u@tokeny.local", "ws_u_10086")
	claims, err := podB.VerifySessionToken(tok)
	if err != nil {
		t.Fatalf("Pod B failed to verify session signed by Pod A: %v", err)
	}
	if claims.UserID != "usr_10086" || claims.WorkspaceID != "ws_u_10086" {
		t.Fatalf("unexpected session claims: %+v", claims)
	}

	// Gateway key encrypted on Pod A must decrypt cleanly on Pod B
	ct, err := podA.encryptMaster([]byte("tk_live_secret_tokeny_key"))
	if err != nil {
		t.Fatalf("encryptMaster: %v", err)
	}
	pt, err := podB.decryptMaster(ct)
	if err != nil || string(pt) != "tk_live_secret_tokeny_key" {
		t.Fatalf("Pod B failed to decrypt master ciphertext from Pod A: %v %q", err, string(pt))
	}

	// Datasource config encrypted on Pod A must decrypt cleanly on Pod B
	dsCt, err := podA.encrypt([]byte(`{"dsn":"secret"}`))
	if err != nil {
		t.Fatalf("encrypt: %v", err)
	}
	dsPt, err := podB.decrypt(dsCt)
	if err != nil || string(dsPt) != `{"dsn":"secret"}` {
		t.Fatalf("Pod B failed to decrypt datasource ciphertext from Pod A: %v %q", err, string(dsPt))
	}
}

func TestStoreContractSQLite(t *testing.T) {
	dir := t.TempDir()
	st, err := OpenWithOptions(Options{
		Driver:    DriverSQLite,
		DataDir:   dir,
		MasterKey: testClusterMasterKey,
	})
	if err != nil {
		t.Fatalf("open sqlite: %v", err)
	}
	defer st.Close()

	runStoreContractSuite(t, st, st)
}

func TestStoreContractMySQLLive(t *testing.T) {
	dsn := strings.TrimSpace(os.Getenv("INKGRID_TEST_MYSQL_DSN"))
	if dsn == "" {
		t.Skip("set INKGRID_TEST_MYSQL_DSN (pointing to a dedicated _test database) to run live MySQL 8.0 integration suite")
	}
	if !strings.Contains(strings.ToLower(dsn), "test") {
		t.Fatalf("refusing to run destructive test against non-test MySQL database DSN")
	}

	// Open two independent Pod instances with separate local DataDirs against the same MySQL DB!
	podA, err := OpenWithOptions(Options{
		Driver:      DriverMySQL,
		DSN:         dsn,
		DataDir:     t.TempDir(),
		MasterKey:   testClusterMasterKey,
		RequireKeys: true,
	})
	if err != nil {
		t.Fatalf("open mysql podA: %v", err)
	}
	defer podA.Close()

	podB, err := OpenWithOptions(Options{
		Driver:      DriverMySQL,
		DSN:         dsn,
		DataDir:     t.TempDir(),
		MasterKey:   testClusterMasterKey,
		RequireKeys: true,
	})
	if err != nil {
		t.Fatalf("open mysql podB: %v", err)
	}
	defer podB.Close()

	runStoreContractSuite(t, podA, podB)
}

func runStoreContractSuite(t *testing.T, podA, podB *Store) {
	t.Helper()
	if err := podA.Ping(context.Background()); err != nil {
		t.Fatalf("ping podA: %v", err)
	}

	// 1. SSO User Upsert & Workspace Isolation + Credential Rotation
	u1, ws1, tok1, err := podA.UpsertSSOUser(SSOUserProfile{
		Provider:       "tokeny",
		Subject:        "member_9001",
		Nickname:       "报表架构师A",
		MobileMasked:   "138****9001",
		GatewayAPIKey:  "tk_key_v1_abcd",
		KeyLast4:       "abcd",
		GatewayBaseURL: "https://api.tokeny-ai.com/v1",
		RechargeURL:    "https://tokeny-ai.com/membership",
	})
	if err != nil {
		t.Fatalf("UpsertSSOUser u1: %v", err)
	}
	if _, err := podB.VerifySessionToken(tok1); err != nil {
		t.Fatalf("podB verify tok1: %v", err)
	}

	// Re-login rotates gateway key without duplicating user or workspace
	u1Again, ws1Again, _, err := podB.UpsertSSOUser(SSOUserProfile{
		Provider:       "tokeny",
		Subject:        "member_9001",
		Nickname:       "报表架构师A_更新",
		GatewayAPIKey:  "tk_key_v2_efgh",
		KeyLast4:       "efgh",
		GatewayBaseURL: "https://api.tokeny-ai.com/v1",
		RechargeURL:    "https://tokeny-ai.com/membership",
	})
	if err != nil {
		t.Fatalf("UpsertSSOUser rotate: %v", err)
	}
	if u1Again.ID != u1.ID || ws1Again.ID != ws1.ID {
		t.Fatalf("expected idempotent user/workspace IDs, got user %s!=%s ws %s!=%s", u1Again.ID, u1.ID, ws1Again.ID, ws1.ID)
	}
	cred, err := podA.GetUserGatewayCredentials(u1.ID)
	if err != nil || cred.APIKey != "tk_key_v2_efgh" || cred.KeyLast4 != "efgh" {
		t.Fatalf("unexpected rotated credentials: %+v %v", cred, err)
	}

	// Second distinct SSO user gets isolated workspace
	_, ws2, _, err := podA.UpsertSSOUser(SSOUserProfile{
		Provider:      "tokeny",
		Subject:       "member_9002",
		Nickname:      "财务总监B",
		GatewayAPIKey: "tk_key_user2_9999",
	})
	if err != nil {
		t.Fatalf("UpsertSSOUser u2: %v", err)
	}
	if ws2.ID == ws1.ID {
		t.Fatalf("expected distinct workspaces for distinct SSO users, both got %s", ws1.ID)
	}

	// Password registration works on both engines (MySQL strict mode has no default for TEXT columns)
	email := strings.ToLower(NewID("reg")) + "@acme.cn"
	regUser, regWS, _, err := podA.RegisterUser(email, "注册用户", "secret123", "")
	if err != nil {
		t.Fatalf("RegisterUser: %v", err)
	}
	if _, wss, _, err := podB.AuthenticateUser(email, "secret123"); err != nil || len(wss) != 1 || wss[0].ID != regWS.ID {
		t.Fatalf("AuthenticateUser after register: wss=%v err=%v", wss, err)
	}
	// Membership is exact: nobody is implicitly a member of the shared default workspace
	if podB.IsWorkspaceMember(DefaultWorkspaceID, regUser.ID) || !podB.IsWorkspaceMember(regWS.ID, regUser.ID) {
		t.Fatal("IsWorkspaceMember must reflect real membership only")
	}
	// Logout revocation is shared across pods: revoked on A, rejected on B; other sessions unaffected
	other := podA.SignSessionToken(regUser.ID, email, regWS.ID)
	revoked := podA.SignSessionToken(regUser.ID, email, regWS.ID+"_x")
	if err := podA.RevokeSessionToken(revoked); err != nil {
		t.Fatalf("RevokeSessionToken: %v", err)
	}
	if err := podA.RevokeSessionToken(revoked); err != nil {
		t.Fatalf("RevokeSessionToken must be idempotent: %v", err)
	}
	if _, err := podB.VerifySessionToken(revoked); err == nil {
		t.Fatal("revoked session token must be rejected")
	}
	if _, err := podB.VerifySessionToken(other); err != nil {
		t.Fatalf("unrelated session must stay valid: %v", err)
	}

	// 2. Datasource workspace ownership guard
	ds, err := podA.SaveDatasourceForWorkspace(ws1.ID, "", "ERP库", "mysql", map[string]any{"dsn": "u:p@tcp(10.0.0.1:3306)/erp"})
	if err != nil {
		t.Fatalf("SaveDatasourceForWorkspace create: %v", err)
	}
	// Updating by owner succeeds (even with identical fields)
	if _, err := podB.SaveDatasourceForWorkspace(ws1.ID, ds.ID, "ERP库", "mysql", map[string]any{"dsn": "u:p@tcp(10.0.0.1:3306)/erp"}); err != nil {
		t.Fatalf("SaveDatasourceForWorkspace idempotent update by owner failed: %v", err)
	}
	// Updating by other workspace MUST fail
	if _, err := podB.SaveDatasourceForWorkspace(ws2.ID, ds.ID, "篡改库", "mysql", map[string]any{"dsn": "evil"}); err == nil {
		t.Fatal("expected cross-workspace datasource overwrite to be rejected")
	}

	// 3. Stateless Asset Put on Pod A -> Get on Pod B + Workspace Isolation
	imgBytes := []byte{0x89, 'P', 'N', 'G', 0x0d, 0x0a, 0x1a, 0x0a, 1, 2, 3, 4}
	ast, err := podA.PutAsset("", "seal.png", "image/png", imgBytes)
	if err != nil {
		t.Fatalf("PutAsset: %v", err)
	}
	gotBytes, gotCT, err := podB.GetAsset(ast.ID)
	if err != nil || gotCT != "image/png" || !bytes.Equal(gotBytes, imgBytes) {
		t.Fatalf("GetAsset across pods mismatch: err=%v ct=%q bytes=%v", err, gotCT, gotBytes)
	}

	ws1Asset, err := podA.PutAssetForWorkspace(ws1.ID, "", "ws1-logo.png", "image/png", imgBytes)
	if err != nil {
		t.Fatalf("PutAssetForWorkspace ws1: %v", err)
	}
	if b, ct, err := podB.GetAssetForWorkspace(ws1.ID, ws1Asset.ID); err != nil || ct != "image/png" || !bytes.Equal(b, imgBytes) {
		t.Fatalf("GetAssetForWorkspace ws1 mismatch: err=%v ct=%q", err, ct)
	}
	if _, _, err := podB.GetAssetForWorkspace(ws2.ID, ws1Asset.ID); err == nil {
		t.Fatal("ws2 must not be able to read ws1 private asset")
	}
	ws2Assets, err := podB.ListAssetsForWorkspace(ws2.ID)
	if err != nil {
		t.Fatalf("ListAssetsForWorkspace ws2: %v", err)
	}
	for _, a := range ws2Assets {
		if a.ID == ws1Asset.ID {
			t.Fatalf("ws2 asset list leaked ws1 asset %s", ws1Asset.ID)
		}
	}
	if _, err := podB.PutAssetForWorkspace(ws2.ID, ws1Asset.ID, "tamper.png", "image/png", []byte("evil")); !errors.Is(err, ErrWorkspaceForbidden) {
		t.Fatalf("expected ErrWorkspaceForbidden when ws2 overwrites ws1 asset, got: %v", err)
	}

	// 4. Builtin template concurrent idempotent insert + tenant template isolation & anti-IDOR update/restore
	tpl := &schema.Template{
		SchemaVersion: "1.0",
		Mode:          schema.ModeGrid,
		Name:          "测试报表",
		PageSetup:     schema.PageSetup{Paper: schema.PaperA4},
	}
	if _, err := podA.SaveTemplate("tpl_builtin_test_idempotent", tpl, true); err != nil {
		t.Fatalf("SaveTemplate builtin 1: %v", err)
	}
	if _, err := podB.SaveTemplate("tpl_builtin_test_idempotent", tpl, true); err != nil {
		t.Fatalf("SaveTemplate builtin 2: %v", err)
	}
	tenantTpl, err := podA.SaveTemplateForWorkspace(ws1.ID, "", tpl, false)
	if err != nil {
		t.Fatalf("SaveTemplateForWorkspace ws1: %v", err)
	}
	if _, err := podB.GetTemplateForWorkspace(ws2.ID, tenantTpl.ID); err == nil {
		t.Fatal("ws2 must not be able to read ws1 private template")
	}
	// Cross-workspace template update MUST fail closed without polluting versions
	tamperTpl := *tpl
	tamperTpl.Name = "被篡改的模板"
	if _, err := podB.SaveTemplateForWorkspace(ws2.ID, tenantTpl.ID, &tamperTpl, false); !errors.Is(err, ErrWorkspaceForbidden) {
		t.Fatalf("expected ErrWorkspaceForbidden when ws2 updates ws1 template, got: %v", err)
	}
	versAfter, err := podA.ListTemplateVersions(tenantTpl.ID)
	if err != nil || len(versAfter) != 1 {
		t.Fatalf("expected ws1 template to remain at 1 version after rejected cross-tenant update, got len=%d err=%v", len(versAfter), err)
	}
	if _, err := podB.RestoreTemplateVersionForWorkspace(ws2.ID, tenantTpl.ID, 1); !errors.Is(err, ErrWorkspaceForbidden) {
		t.Fatalf("expected ErrWorkspaceForbidden when ws2 restores ws1 template, got: %v", err)
	}
	// Editing or restoring a built-in template from ws1 forks a private copy without mutating global builtin
	builtinBefore, err := podB.GetTemplate("tpl_builtin_test_idempotent")
	if err != nil {
		t.Fatalf("GetTemplate builtin before: %v", err)
	}
	forkedTpl, err := podA.SaveTemplateForWorkspace(ws1.ID, "tpl_builtin_test_idempotent", &tamperTpl, false)
	if err != nil {
		t.Fatalf("SaveTemplateForWorkspace fork builtin: %v", err)
	}
	if forkedTpl.ID == "tpl_builtin_test_idempotent" || forkedTpl.IsBuiltin {
		t.Fatalf("expected forked non-builtin template copy, got id=%s isBuiltin=%v", forkedTpl.ID, forkedTpl.IsBuiltin)
	}
	restoredFork, err := podA.RestoreTemplateVersionForWorkspace(ws1.ID, "tpl_builtin_test_idempotent", 1)
	if err != nil {
		t.Fatalf("RestoreTemplateVersionForWorkspace builtin fork: %v", err)
	}
	if restoredFork.ID == "tpl_builtin_test_idempotent" || restoredFork.IsBuiltin {
		t.Fatalf("expected restored builtin to fork into tenant workspace, got id=%s isBuiltin=%v", restoredFork.ID, restoredFork.IsBuiltin)
	}
	builtinCheck, err := podB.GetTemplate("tpl_builtin_test_idempotent")
	if err != nil || builtinCheck.Name != "测试报表" || builtinCheck.Version != builtinBefore.Version {
		t.Fatalf("global builtin template must stay untouched at v%d, got: %+v err=%v", builtinBefore.Version, builtinCheck, err)
	}

	// 5. Usage metering atomic upsert accumulation
	podA.IncrementUsage(ws1.ID, 2, 6, 1, 0)
	podB.IncrementUsage(ws1.ID, 3, 9, 2, 1)
	sum, err := podA.GetUsageSummary(ws1.ID)
	if err != nil {
		t.Fatalf("GetUsageSummary: %v", err)
	}
	if sum.RenderCount < 5 || sum.PagesCount < 15 || sum.AICalls < 3 || sum.BatchJobs < 1 {
		t.Fatalf("unexpected accumulated usage summary: %+v", sum)
	}
}
