# Sentry Self-Hosted

使用 Docker Compose 自架的 [Sentry](https://sentry.io) 錯誤監控平台，包含所有必要組件。

## 快速開始

```bash
# 首次安裝（產生金鑰、執行 migration、建立管理員）
make setup

# 啟動
make up

# 開啟瀏覽器
open http://localhost:9000
```

預設管理員帳號：`admin@sentry.local` / `Admin1234!`

---

## 架構概覽

```
瀏覽器 / SDK
     │
     ▼
 [web :9000]  ──► [worker]  ──► [cron]
     │                │
     ▼                ▼
 [postgres]       [redis]
     │
     ▼
 [kafka] ◄── [zookeeper]
     │
     ├──► [snuba-consumer]
     │         │
     └──► [snuba-outcomes-consumer]
               │
               ▼
          [snuba-api] ──► [clickhouse]

 [symbolicator] ◄── web（native crash 解析）
```

---

## 十二個組成服務

### 資料層

| # | 服務 | Image | 對外 Port | 內部 Port | 說明 |
|---|------|-------|-----------|-----------|------|
| 1 | **postgres** | `postgres:14-alpine` | `5432` | `5432` | 主要關聯資料庫，儲存專案、使用者、Issue、規則等所有應用程式資料 |
| 2 | **redis** | `redis:6.2-alpine` | `6379` | `6379` | 快取與 Celery Broker，提供速率限制、佇列、Session cache 功能 |
| 3 | **clickhouse** | `clickhouse/clickhouse-server:23.8` | `8123` `9001` | `8123`（HTTP）`9000`（Native） | 高效能列式資料庫，儲存所有原始 event 資料，供 Snuba 查詢 |

### 訊息層

| # | 服務 | Image | 對外 Port | 內部 Port | 說明 |
|---|------|-------|-----------|-----------|------|
| 4 | **zookeeper** | `confluentinc/cp-zookeeper:7.5.3` | — | `2181` | Kafka 的分散式協調服務，管理 broker 狀態與 leader 選舉 |
| 5 | **kafka** | `confluentinc/cp-kafka:7.5.3` | — | `9092` | 分散式訊息佇列，接收 Sentry 產生的 events 並分發給各 consumer |

### 查詢層

| # | 服務 | Image | 對外 Port | 內部 Port | 說明 |
|---|------|-------|-----------|-----------|------|
| 6 | **snuba-api** | `getsentry/snuba` | `1218` | `1218` | ClickHouse 查詢抽象層，提供 REST API 讓 Sentry web 查詢 event 資料 |
| 7 | **snuba-consumer** | `getsentry/snuba` | — | — | 消費 Kafka `errors` topic，將 error events 批次寫入 ClickHouse |
| 8 | **snuba-outcomes-consumer** | `getsentry/snuba` | — | — | 消費 Kafka `outcomes_raw` topic，記錄 event 接收結果（用於用量統計） |

### 應用層

| # | 服務 | Image | 對外 Port | 內部 Port | 說明 |
|---|------|-------|-----------|-----------|------|
| 9 | **web** | `getsentry/sentry` | **`9000`** | `9000` | 主要 Web UI 與 Ingest API，接收 SDK 發送的 events 並提供管理介面 |
| 10 | **worker** | `getsentry/sentry` | — | — | Celery 背景工作者，處理通知發送、資料後處理、Issue 分組等非同步任務 |
| 11 | **cron** | `getsentry/sentry` | — | — | Celery Beat 定時排程器，觸發定期任務（如資料清理、digest 彙整） |

### 工具層

| # | 服務 | Image | 對外 Port | 內部 Port | 說明 |
|---|------|-------|-----------|-----------|------|
| 12 | **symbolicator** | `getsentry/symbolicator` | — | `3021` | Native crash symbolication 服務，將 crash dump 的記憶體位址解析為原始程式碼位置 |

---

## 服務連線指南

### Sentry Web UI

| 項目 | 值 |
|------|----|
| URL | http://localhost:9000 |
| 帳號 | `admin@sentry.local` |
| 密碼 | `Admin1234!` |

瀏覽器直接開啟即可。

---

### PostgreSQL

**連線資訊**

| 項目 | 值 |
|------|----|
| Host | `localhost` |
| Port | `5433`（本機 5432 已被佔用，改用 5433） |
| Database | `sentry` |
| User | `sentry` |
| Password | `sentry` |

**推薦工具**

**[PGAdmin 4](https://www.pgadmin.org/download/)（圖形化，推薦）**
1. 安裝並開啟 PGAdmin
2. 左側右鍵 `Servers` → `Register` → `Server`
3. **General** 分頁：Name 填 `Sentry`
4. **Connection** 分頁填入上表資訊
5. 點 `Save`

**[DBeaver](https://dbeaver.io/)（通用，支援多種 DB）**
1. 新增連線 → 選 `PostgreSQL`
2. 填入上表資訊 → 點 `Test Connection` → `Finish`

**CLI（免安裝）**
```bash
make shell-db
# 或
docker compose exec postgres psql -U sentry sentry
```

---

### Redis

**連線資訊**

| 項目 | 值 |
|------|----|
| Host | `localhost` |
| Port | `6379` |
| Password | （無） |
| DB Index | `0`（Sentry 主要用）、`1`（Snuba 用） |

**推薦工具**

**[RedisInsight](https://redis.io/insight/)（官方免費 GUI）**
1. 下載並開啟 RedisInsight
2. 點 `Add Redis Database`
3. Host: `localhost`，Port: `6379`
4. 點 `Add Redis Database`

**[Another Redis Desktop Manager](https://github.com/qishibo/AnotherRedisDesktopManager)（輕量替代）**
1. 新增連線 → Host: `localhost`，Port: `6379`
2. 點 `OK`

**CLI（免安裝）**
```bash
make shell-redis
# 或
docker compose exec redis redis-cli

# 常用指令
KEYS *           # 列出所有 key
DBSIZE           # key 總數
INFO server      # 伺服器資訊
```

---

### ClickHouse

**連線資訊**

| 項目 | 值 |
|------|----|
| HTTP URL | `http://localhost:8123` |
| Host | `localhost` |
| HTTP Port | `8123` |
| Native Port | `9001`（對外）/ `9000`（容器內） |
| User | `default` |
| Password | （無） |
| Database | `default` |

**推薦工具**

**內建 Play UI（免安裝，最快）**

直接開啟瀏覽器：[http://localhost:8123/play](http://localhost:8123/play)

右上角填入：
- User: `default`
- Password: （留空）

範例查詢：
```sql
-- 查看所有 table
SHOW TABLES FROM default;

-- 查看 error 事件
SELECT count() FROM errors_local;

-- 查看最新 10 筆 error
SELECT event_id, project_id, timestamp, message
FROM errors_local
ORDER BY timestamp DESC
LIMIT 10;
```

**DBeaver**
1. 新增連線 → 搜尋 `ClickHouse` → 選擇
2. Host: `localhost`，Port: `8123`，User: `default`
3. 點 `Test Connection`（需要下載 ClickHouse JDBC driver，DBeaver 會自動提示）

**[Tabix](https://tabix.io/)（線上 ClickHouse UI）**
1. 開啟 https://ui.tabix.io
2. HTTP: `http://localhost:8123`，Login: `default`，Password: 留空

---

### Kafka

Kafka 的 advertised listener 設為 Docker 內部 hostname（`kafka:9092`），**外部工具無法直接連線**。

**建議用 CLI 操作（免安裝）**

```bash
# 進入 kafka 容器
docker compose exec kafka bash

# 列出所有 topics
kafka-topics --list --bootstrap-server localhost:9092

# 查看特定 topic 的訊息數
kafka-topics --describe --topic ingest-events --bootstrap-server localhost:9092

# 即時消費訊息（監看 event 流）
kafka-console-consumer \
  --bootstrap-server localhost:9092 \
  --topic ingest-events \
  --from-beginning \
  --max-messages 10
```

**常用 Sentry Kafka Topics**

| Topic | 說明 |
|-------|------|
| `ingest-events` | SDK 送來的原始 events |
| `events` | 處理過的 error events |
| `transactions` | Performance 事務資料 |
| `outcomes` | Event 處理結果（接受/拒絕） |
| `snuba-errors` | Snuba consumer 處理的 errors |

---

### Snuba API

Snuba 提供 ClickHouse 的 REST 查詢介面，供 Sentry web 使用。

| 項目 | 值 |
|------|----|
| URL | http://localhost:1218 |

```bash
# 健康確認
curl http://localhost:1218/health

# 查詢 errors storage schema
curl http://localhost:1218/errors/schema

# 用 Snuba 查詢語法查 error 數
curl -X POST http://localhost:1218/query \
  -H 'Content-Type: application/json' \
  -d '{"dataset":"events","query":{"selected_columns":["event_id"],"limit":5}}'
```

---

### Zookeeper / Snuba Consumer / Worker / Cron / Symbolicator

這些服務為背景基礎設施，**沒有對外 UI**，透過 log 監控即可：

```bash
make logs                         # 所有服務
docker compose logs -f zookeeper
docker compose logs -f worker
docker compose logs -f snuba-consumer
docker compose logs -f symbolicator
```

---

## 指令說明

```bash
make help            # 查看所有可用指令
```

| 指令 | 說明 |
|------|------|
| `make setup` | 首次安裝（產生金鑰、migration、建帳號） |
| `make up` | 啟動所有服務 |
| `make down` | 停止所有服務（保留資料） |
| `make restart` | 重啟所有服務 |
| `make restart-web` | 只重啟 web / worker / cron |
| `make stop` | 暫停容器（不刪除） |
| `make status` | 查看容器狀態 |
| `make logs` | 即時查看所有 log |
| `make logs-web` | 查看 web 服務 log |
| `make logs-worker` | 查看 worker log |
| `make logs-snuba` | 查看 snuba-api log |
| `make shell` | 進入 web 容器 bash |
| `make shell-db` | 進入 psql 介面 |
| `make shell-redis` | 進入 redis-cli 介面 |
| `make upgrade` | 執行 DB migration（升版後使用） |
| `make createuser EMAIL=x@x.com PASSWORD=xxx` | 新增管理員帳號 |
| `make django-shell` | 進入 Django REPL |
| `make pull` | 拉取最新 image |
| `make clean` | 刪除所有容器與資料（不可逆） |

---

## 目錄結構

```
sentry/
├── docker-compose.yml          # 主要服務定義
├── .env                        # Secret key 與版本設定（由 setup.sh 產生）
├── setup.sh                    # 首次初始化腳本
├── Makefile                    # 常用操作指令
├── readme.md                   # 本文件
├── config/
│   ├── sentry/
│   │   ├── config.yml          # Sentry 系統設定（URL、mail 等）
│   │   └── sentry.conf.py      # Sentry Django 設定（DB、Redis、Cache）
│   ├── clickhouse/
│   │   └── listen.xml          # ClickHouse 監聽設定（IPv4 only）
│   └── symbolicator/
│       └── config.yml          # Symbolicator 設定
```

---

## 系統需求

| 資源 | 最低需求 |
|------|---------|
| CPU | 4 核心 |
| RAM | 16 GB |
| 磁碟 | 20 GB SSD |
| OS | Linux（Ubuntu 22.04+ 建議） |
| Docker | 24.0+ |
| Docker Compose | v2.0+ |

---

## 升級版本

```bash
# 1. 修改 .env 中的 SENTRY_VERSION
# 2. 拉取新 image
make pull

# 3. 執行 migration
make upgrade

# 4. 重啟服務
make restart
```
