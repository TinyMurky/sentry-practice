.DEFAULT_GOAL := help

# ─────────────────────────────────────────────────────────────────────────────
# Help：自動從 ## 註解產生說明，target 以藍色顯示
# ─────────────────────────────────────────────────────────────────────────────
.PHONY: help
help: ## 顯示所有可用指令說明
	@echo ""
	@echo "  Sentry Self-Hosted — 可用指令"
	@echo ""
	@grep -E '^[a-zA-Z_-]+:.*?## .*$$' $(MAKEFILE_LIST) | sort | \
		awk 'BEGIN {FS = ":.*?## "}; {printf "  \033[34m%-28s\033[0m %s\n", $$1, $$2}'
	@echo ""
	@echo "  \033[33m取得 SENTRY_DSN（demo-run 必填）：\033[0m"
	@echo "    1. 開啟 http://localhost:9000  （帳號 admin@sentry.local / Admin1234!）"
	@echo "    2. 左上角 Create Project → 選 Go → 建立"
	@echo "    3. Settings → Projects → <project> → Client Keys (DSN)"
	@echo "    4. 複製 DSN，格式：http://<key>@localhost:3000/<project-id>"
	@echo ""
	@echo "  \033[33m範例：\033[0m"
	@echo "    make demo-run SENTRY_DSN='http://abc123@localhost:3000/2'"
	@echo ""

# ─────────────────────────────────────────────────────────────────────────────
# 初始化
# ─────────────────────────────────────────────────────────────────────────────
.PHONY: setup
setup: ## 首次安裝：產生 secret key、執行 migration、建立管理員帳號
	@bash setup.sh

# ─────────────────────────────────────────────────────────────────────────────
# 服務控制
# ─────────────────────────────────────────────────────────────────────────────
.PHONY: up
up: ## 啟動所有服務（背景執行）
	@docker compose up -d

.PHONY: down
down: ## 停止所有服務（保留資料）
	@docker compose down

.PHONY: restart
restart: ## 重啟所有服務
	@docker compose restart

.PHONY: restart-web
restart-web: ## 只重啟 web / worker / cron（修改設定後使用）
	@docker compose restart web worker cron

.PHONY: stop
stop: ## 暫停所有容器（不刪除，可用 up 恢復）
	@docker compose stop

# ─────────────────────────────────────────────────────────────────────────────
# 監控與除錯
# ─────────────────────────────────────────────────────────────────────────────
.PHONY: status
status: ## 查看所有容器執行狀態
	@docker compose ps

.PHONY: logs
logs: ## 查看所有服務 log（即時串流）
	@docker compose logs -f

.PHONY: logs-web
logs-web: ## 查看 Sentry Web 服務 log
	@docker compose logs -f web

.PHONY: logs-worker
logs-worker: ## 查看 Sentry Worker log
	@docker compose logs -f worker

.PHONY: logs-snuba
logs-snuba: ## 查看 Snuba API log
	@docker compose logs -f snuba-api

# ─────────────────────────────────────────────────────────────────────────────
# Shell 進入
# ─────────────────────────────────────────────────────────────────────────────
.PHONY: shell
shell: ## 進入 Sentry Web 容器的 bash
	@docker compose exec web bash

.PHONY: shell-db
shell-db: ## 進入 PostgreSQL 互動介面（psql）
	@docker compose exec postgres psql -U sentry sentry

.PHONY: shell-redis
shell-redis: ## 進入 Redis 互動介面（redis-cli）
	@docker compose exec redis redis-cli

# ─────────────────────────────────────────────────────────────────────────────
# Sentry 管理
# ─────────────────────────────────────────────────────────────────────────────
.PHONY: upgrade
upgrade: ## 執行 Sentry DB migration（升版本後必跑）
	@docker compose run --rm web upgrade --noinput

.PHONY: createuser
createuser: ## 建立管理員帳號，用法：make createuser EMAIL=x@x.com PASSWORD=xxx
	@[ -n "$(EMAIL)" ] || (echo "請提供 EMAIL，例如：make createuser EMAIL=x@x.com PASSWORD=xxx" && exit 1)
	@[ -n "$(PASSWORD)" ] || (echo "請提供 PASSWORD，例如：make createuser EMAIL=x@x.com PASSWORD=xxx" && exit 1)
	@docker compose run --rm web createuser \
		--email "$(EMAIL)" \
		--password "$(PASSWORD)" \
		--superuser

.PHONY: django-shell
django-shell: ## 進入 Sentry Django shell（Python REPL）
	@docker compose run --rm web django-admin shell

# ─────────────────────────────────────────────────────────────────────────────
# Demo — Go Server
# ─────────────────────────────────────────────────────────────────────────────
DEMO_DIR := demo/go-server

.PHONY: demo-run
# SENTRY_DSN 取得步驟：
#   1. 開啟 http://localhost:9000 → 登入（admin@sentry.local / Admin1234!）
#   2. 左上角 Create Project → 選 Go → 完成建立
#   3. Settings → Projects → <project> → Client Keys (DSN)
#   4. 複製 DSN，並把 @localhost:9000 改為 @localhost:3000
#
# 注意：DSN 的 host port 必須是 3000（Relay），而非 9000（Sentry web）。
# Sentry 25.x 已將 SDK ingest endpoint 從 web 移除，所有 SDK 事件須先
# 送到 Relay（port 3000），再由 Relay 寫入 Kafka；直接打 9000 會 404。
#
# 範例：
#   make demo-run SENTRY_DSN='http://abc123@localhost:3000/2'
demo-run: ## 執行 Go demo server，範例：make demo-run SENTRY_DSN='http://<key>@localhost:3000/<id>'
	@[ -n "$(SENTRY_DSN)" ] || ( \
		echo ""; \
		echo "  \033[31m錯誤：SENTRY_DSN 未提供\033[0m"; \
		echo ""; \
		echo "  取得步驟："; \
		echo "    1. 開啟 http://localhost:9000（admin@sentry.local / Admin1234!）"; \
		echo "    2. 左上角 Create Project → 選 Go → 建立"; \
		echo "    3. Settings → Projects → <project> → Client Keys (DSN)"; \
		echo "    4. 複製 DSN，並把 @localhost:9000 改為 @localhost:3000"; \
		echo ""; \
		echo "  \033[33m注意：port 必須是 3000（Relay），不是 9000（web）\033[0m"; \
		echo "  Sentry 25.x 的 SDK ingest endpoint 已移至 Relay，直接打 9000 會 404。"; \
		echo ""; \
		echo "  執行範例："; \
		echo "    make demo-run SENTRY_DSN='http://abc123@localhost:3000/2'"; \
		echo ""; \
		exit 1 )
	@cd $(DEMO_DIR) && SENTRY_DSN="$(SENTRY_DSN)" go run main.go

.PHONY: demo-build
demo-build: ## 編譯 Go demo server 為二進位檔（./demo/go-server/sentry-demo）
	@cd $(DEMO_DIR) && go build -o sentry-demo .
	@echo "✓ 編譯完成：$(DEMO_DIR)/sentry-demo"

.PHONY: demo-deps
demo-deps: ## 下載 Go demo server 依賴套件
	@cd $(DEMO_DIR) && go mod tidy
	@echo "✓ 依賴更新完成"

.PHONY: demo-http
demo-http: ## 送出 HTTP demo error（需先執行 demo-run，server 在 :8080）
	@curl -sf http://localhost:8080/demo/http && echo "" || echo "server 未啟動，請先執行 make demo-run"

.PHONY: demo-panic
demo-panic: ## 觸發 HTTP panic demo（需先執行 demo-run，server 在 :8080）
	@curl -sf http://localhost:8080/demo/panic || echo "✓ panic 已觸發並被 Sentry 捕捉（HTTP 500 是預期行為）"

# ─────────────────────────────────────────────────────────────────────────────
# 維護
# ─────────────────────────────────────────────────────────────────────────────
.PHONY: pull
pull: ## 拉取所有最新 Docker image
	@docker compose pull

.PHONY: clean
clean: ## 停止服務並刪除所有容器與資料 volume（不可逆，請謹慎！）
	@echo "\033[31m警告：此操作將永久刪除所有資料！5 秒後執行，Ctrl+C 取消\033[0m"
	@sleep 5
	@docker compose down -v --remove-orphans
	@echo "已清除所有容器與資料。"
