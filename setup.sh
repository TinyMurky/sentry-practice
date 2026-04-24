#!/usr/bin/env bash
# ──────────────────────────────────────────────────────────────
# Sentry Self-Hosted 初始化腳本
# 執行一次即可，後續直接用 docker compose up -d
# ──────────────────────────────────────────────────────────────
set -euo pipefail

ADMIN_EMAIL="${ADMIN_EMAIL:-admin@sentry.local}"
ADMIN_PASSWORD="${ADMIN_PASSWORD:-Admin1234!}"

cd "$(dirname "$0")"

# 若 .env 已存在就直接沿用，否則重新產生
if [[ -f .env ]]; then
  SENTRY_VERSION=$(grep '^SENTRY_VERSION=' .env | cut -d= -f2)
  echo "==> [1/6] 使用現有 .env（SENTRY_VERSION=${SENTRY_VERSION}）"
else
  SENTRY_VERSION="${SENTRY_VERSION:-25.7.0}"
  echo "==> [1/6] 產生 Secret Key ..."
  SENTRY_SECRET_KEY=$(docker run --rm "getsentry/sentry:${SENTRY_VERSION}" config generate-secret-key 2>/dev/null)
  cat > .env <<EOF
SENTRY_SECRET_KEY=${SENTRY_SECRET_KEY}
SENTRY_VERSION=${SENTRY_VERSION}
SYMBOLICATOR_VERSION=latest
EOF
  echo "      .env 已寫入"
fi

echo ""
echo "==> [2/6] 啟動基礎設施服務（postgres / redis / zookeeper / kafka / clickhouse）..."
docker compose up -d postgres redis zookeeper kafka clickhouse

echo ""
echo "==> [3/6] 等待服務健康（最多 3 分鐘）..."
for service in postgres redis kafka clickhouse; do
  echo -n "      等待 ${service} ..."
  for i in $(seq 1 36); do
    STATUS=$(docker compose ps --format json "${service}" 2>/dev/null | python3 -c "import sys,json; data=sys.stdin.read().strip(); rows=data.split('\n'); print(json.loads(rows[0]).get('Health',''))" 2>/dev/null || echo "")
    if [[ "${STATUS}" == "healthy" ]]; then
      echo " OK"
      break
    fi
    if [[ $i -eq 36 ]]; then
      echo " TIMEOUT（繼續嘗試，若失敗請手動確認）"
    fi
    sleep 5
  done
done

echo ""
echo "==> [4/6] 執行 Snuba migrations ..."
docker compose run --rm snuba-api migrations migrate --force

echo ""
echo "==> [5/6] 執行 Sentry DB upgrade（可能需要數分鐘）..."
docker compose run --rm web upgrade --noinput

echo ""
echo "==> [6/6] 建立管理員帳號 ..."
docker compose run --rm web createuser \
  --email "${ADMIN_EMAIL}" \
  --password "${ADMIN_PASSWORD}" \
  --superuser || echo "      （帳號可能已存在，跳過）"

echo ""
echo "==> 啟動所有服務 ..."
docker compose up -d

echo ""
echo "═══════════════════════════════════════════"
echo "  Sentry 啟動完成！"
echo "  URL      : http://localhost:9000"
echo "  帳號     : ${ADMIN_EMAIL}"
echo "  密碼     : ${ADMIN_PASSWORD}"
echo "  查看 log : docker compose logs -f web"
echo "═══════════════════════════════════════════"
