#!/usr/bin/env bash
set -euo pipefail

# ==============================================================================
# InkGrid Open-Source Release Guard (pre-commit / pre-push / CI audit)
# Blocks private SaaS modules, internal topology, local relative deps, or secrets.
# ==============================================================================
ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
cd "$ROOT"

FAILED=0

fail() {
  echo "❌ [OSS-GUARD] $1" >&2
  FAILED=1
}

FORBIDDEN_FILES=(
  "internal/server/sso.go"
  "internal/server/sso_test.go"
  "internal/server/sso_hardening_test.go"
  "internal/server/eco_ops.go"
  "internal/server/eco_ops_test.go"
  "deploy/DEPLOY_ECS_SAAS.md"
  "deploy/docker-compose.saas.yml"
  "deploy/.env.saas.example"
  "deploy/nginx-inkgrid.conf"
  "deploy/init-mysql.sql"
  ".env"
  "deploy/.env"
)
for f in "${FORBIDDEN_FILES[@]}"; do
  if [[ -e "$f" ]]; then
    fail "Private SaaS / secret file present: $f"
  fi
done

if grep -Eq '^replace .*=>[[:space:]]*\.\./' go.mod; then
  fail "go.mod contains local relative replace directive"
fi
if grep -Eq '"(link|file):\.\./' web/package.json; then
  fail "web/package.json contains local relative dependency"
fi

SCAN_EXCLUDES=(
  "--glob=!.git/**"
  "--glob=!web/node_modules/**"
  "--glob=!cmd/inkgrid/webui/**"
  "--glob=!scripts/oss-guard.sh"
  "--glob=!web/pnpm-lock.yaml"
)

PATTERNS=(
  "INKGRID_SSO_CLIENT_SECRET"
  "INKGRID_SSO_AUTHORIZE_URL"
  "INKGRID_SSO_SERVER_URL"
  "INKGRID_OPS_TOKEN"
  "INKGRID_ECO_TELEMETRY"
  "/api/v1/auth/sso/"
  "/api/v1/eco/"
  "tokeny_inkgrid"
  "inkgrid_app"
  "47\.110\.228\.58"
  "18081"
  "ghp_[A-Za-z0-9]{20,}"
  "gho_[A-Za-z0-9]{20,}"
  "sk-[A-Za-z0-9]{24,}"
  "BEGIN (RSA|EC|OPENSSH) PRIVATE KEY"
)

for pat in "${PATTERNS[@]}"; do
  if rg -n --hidden "${SCAN_EXCLUDES[@]}" "$pat" . >/tmp/ig_oss_guard_hits.txt 2>/dev/null; then
    fail "Forbidden pattern matched: $pat"
    head -10 /tmp/ig_oss_guard_hits.txt >&2
  fi
done
rm -f /tmp/ig_oss_guard_hits.txt

if [[ "$FAILED" -ne 0 ]]; then
  echo "🚫 [OSS-GUARD] Security audit failed. Commit/push aborted." >&2
  exit 1
fi

echo "✅ [OSS-GUARD] Security audit passed (0 private SaaS files, 0 secrets, 0 local deps)."
