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
