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
SDK（Go / Python / ...）
     │  POST /api/<id>/envelope/
     ▼
[relay :3000]          ← SDK 的唯一入口（Sentry 25.x 已將 ingest 從 web 移除）
     │                    Relay 驗證 DSN、正規化 envelope
     │  register/challenge → register/response
     ▼
[nginx :80]            ← Relay 向 Sentry web 做 challenge-response 認證時的代理
     │                    （原因見下方「為什麼需要 nginx」）
     ▼
[web :9000]            ← Sentry 主應用（UI + 管理 API，不再處理 SDK ingest）
     │
     ├──► [worker]     ← Celery 背景工作，處理 save_event / 通知等非同步任務
     └──► [cron]       ← Celery Beat 定時排程

Relay 在完成認證後直接把 envelope 寫入 Kafka，不再經過 web：

[relay] ──► [kafka :9092] ──► [ingest-consumer]     ← 解析 envelope → 觸發 Celery save_event
                         └──► [post-process-forwarder] ← 把處理完的 error 轉發到 events topic

[worker] save_event 完成後 ──► [kafka] events topic
                                    │
                                    ▼
                              [snuba-consumer]  ← 批次寫入 ClickHouse
                                    │
                                    ▼
                              [clickhouse]      ← 原始 event 儲存
                                    ▲
                              [snuba-api :1218] ← Sentry web 查詢 event 的抽象層

[zookeeper] ← Kafka 協調
[symbolicator :3021] ← native crash symbolication（web 呼叫）
[postgres :5432]     ← 專案、Issue、使用者等應用程式資料
[redis :6379]        ← 快取、Celery broker、rate limiting
```

---

## Sentry 25.x 重要架構說明

### SDK DSN port 必須用 3000，不能用 9000

Sentry 25.x 已將 `/api/<id>/store/` 與 `/api/<id>/envelope/` 從 **web（port 9000）移除**。所有 SDK 事件必須送到 **Relay（port 3000）**，再由 Relay 直接寫入 Kafka。

| 版本 | SDK 送事件到 |
|------|------------|
| Sentry < 24.x | web :9000 |
| Sentry 25.x+ | **Relay :3000** |

**DSN 正確格式：**

```
http://<key>@localhost:3000/<project-id>
                      ^^^^
                      Relay port，不是 9000
```

Sentry UI 的 Client Keys 頁面顯示的 DSN 預設仍是 port 9000，取得後**需手動把 port 改為 3000**。

---

### 為什麼需要 nginx

Relay 在 managed 模式下，啟動時需要向 Sentry web 做 **challenge-response 認證**（`POST /api/0/relays/register/challenge/` → `POST /api/0/relays/register/response/`）。

**沒有 nginx 時的問題：**

Sentry web 使用 **uWSGI** 作為 WSGI server。uWSGI 預設在每個 request 結束後**關閉 TCP connection**（不保持 keep-alive）。Relay 的 HTTP client（reqwest / hyper）會把已關閉的 connection 留在 pool 裡當作可用連線，下次發 request 時重用這條 stale connection，導致：

```
relay: "could not send request to upstream"
nginx: connect() failed (111: Connection refused)
```

**nginx 如何解決：**

在 Relay 和 web 之間插入一層 nginx，設定 `proxy_set_header Connection "close"`。這強制 nginx 在每次 proxy 到 uWSGI 時都建立新的 TCP connection，避免 Relay 的 pool 拿到 stale connection：

```
Relay  ──HTTP──►  nginx :80  ──每次新 TCP──►  web :9000（uWSGI）
```

**nginx 還解決的另一個問題：**

Docker container 重啟後 IP 會改變，但 nginx 的 upstream block 在啟動時靜態解析 hostname，重啟後不更新。設定 `resolver 127.0.0.11`（Docker 內建 DNS）搭配 `set $upstream web:9000`，讓 nginx 動態解析 hostname，避免 IP 快取失效：

```nginx
resolver 127.0.0.11 valid=5s;
set $upstream web:9000;
proxy_pass http://$upstream;
```

---

## 服務一覽

### 資料層

| # | 服務 | Image | 對外 Port | 說明 |
|---|------|-------|-----------|------|
| 1 | **postgres** | `postgres:14-alpine` | `5433` | 主要關聯資料庫，儲存專案、使用者、Issue、規則等應用程式資料 |
| 2 | **redis** | `redis:6.2-alpine` | `6379` | 快取與 Celery Broker |
| 3 | **clickhouse** | `clickhouse/clickhouse-server:23.8` | `8123` `9001` | 高效能列式資料庫，儲存所有原始 event 資料 |

### 訊息層

| # | 服務 | Image | 對外 Port | 說明 |
|---|------|-------|-----------|------|
| 4 | **zookeeper** | `confluentinc/cp-zookeeper:7.5.3` | — | Kafka 分散式協調服務 |
| 5 | **kafka** | `confluentinc/cp-kafka:7.5.3` | — | 分散式訊息佇列，event pipeline 的核心 |

### 查詢層

| # | 服務 | Image | 對外 Port | 說明 |
|---|------|-------|-----------|------|
| 6 | **snuba-api** | `getsentry/snuba` | `1218` | ClickHouse 查詢抽象層 |
| 7 | **snuba-consumer** | `getsentry/snuba` | — | 消費 Kafka `events` topic，批次寫入 ClickHouse |
| 8 | **snuba-outcomes-consumer** | `getsentry/snuba` | — | 消費 Kafka `outcomes_raw` topic |

### 應用層

| # | 服務 | Image | 對外 Port | 說明 |
|---|------|-------|-----------|------|
| 9 | **web** | `getsentry/sentry` | `9000` | Web UI 與管理 API（不再接收 SDK ingest） |
| 10 | **worker** | `getsentry/sentry` | — | Celery 背景工作者 |
| 11 | **cron** | `getsentry/sentry` | — | Celery Beat 排程器 |
| 12 | **ingest-consumer** | `getsentry/sentry` | — | 消費 Kafka `ingest-events`，觸發 save_event 任務 |
| 13 | **post-process-forwarder** | `getsentry/sentry` | — | 把處理完的 error 轉發到 `events` topic |

### 代理 / 閘道層

| # | 服務 | Image | 對外 Port | 說明 |
|---|------|-------|-----------|------|
| 14 | **nginx** | `nginx:alpine` | — | Relay 與 web 之間的代理，解決 uWSGI stale connection 問題 |
| 15 | **relay** | `getsentry/relay` | `3000` | SDK 事件接收閘道，驗證 DSN 並把 envelope 寫入 Kafka |

### 工具層

| # | 服務 | Image | 對外 Port | 說明 |
|---|------|-------|-----------|------|
| 16 | **symbolicator** | `getsentry/symbolicator` | — | Native crash symbolication |

---

## 服務連線指南

### Sentry Web UI

| 項目 | 值 |
|------|----|
| URL | http://localhost:9000 |
| 帳號 | `admin@sentry.local` |
| 密碼 | `Admin1234!` |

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

**CLI（免安裝）**
```bash
make shell-db
```

---

### Redis

| 項目 | 值 |
|------|----|
| Host | `localhost` |
| Port | `6379` |
| DB Index | `0`（Sentry）、`1`（Snuba） |

```bash
make shell-redis
```

---

### ClickHouse

| 項目 | 值 |
|------|----|
| HTTP URL | http://localhost:8123/play |
| Native Port | `9001` |
| User | `default` |
| Password | （無） |

```sql
-- 查看 error 事件數
SELECT count() FROM errors_local;

-- 最新 10 筆
SELECT event_id, project_id, timestamp, message
FROM errors_local
ORDER BY timestamp DESC
LIMIT 10;
```

---

### Kafka

Kafka advertised listener 設為 Docker 內部 hostname（`kafka:9092`），外部工具無法直接連線，建議用 CLI：

```bash
# 進入 kafka 容器
docker compose exec kafka bash

# 列出所有 topics
kafka-topics --list --bootstrap-server localhost:9092

# 查看各 topic 的訊息數（offset）
kafka-run-class kafka.tools.GetOffsetShell --broker-list localhost:9092 --topic ingest-events
kafka-run-class kafka.tools.GetOffsetShell --broker-list localhost:9092 --topic events

# 查看 consumer 落後量
kafka-consumer-groups --bootstrap-server localhost:9092 --describe --group ingest-consumer
kafka-consumer-groups --bootstrap-server localhost:9092 --describe --group snuba-consumers
```

**主要 Kafka Topics**

| Topic | 生產者 | 消費者 | 說明 |
|-------|--------|--------|------|
| `ingest-events` | Relay | ingest-consumer | SDK 送來的原始 envelope |
| `events` | worker（save_event） | snuba-consumer | 處理完的 error events |
| `outcomes` | Relay / worker | snuba-outcomes-consumer | Event 處理結果統計 |

---

### Snuba API

| 項目 | 值 |
|------|----|
| URL | http://localhost:1218 |

```bash
curl http://localhost:1218/health
```

---

## Demo — Go Server

```bash
# 取得 DSN：
# 1. 開啟 http://localhost:9000 → 登入
# 2. Create Project → 選 Go
# 3. Settings → Projects → <project> → Client Keys (DSN)
# 4. 複製 DSN，並把 port 9000 改為 3000

make demo-run SENTRY_DSN='http://<key>@localhost:3000/<project-id>'
```

server 啟動後：

```bash
make demo-http    # 送出帶 HTTP context 的 error
make demo-panic   # 觸發 panic（HTTP 500）
```

---

## 指令說明

```bash
make help
```

| 指令 | 說明 |
|------|------|
| `make setup` | 首次安裝 |
| `make up` | 啟動所有服務 |
| `make down` | 停止所有服務（保留資料） |
| `make restart` | 重啟所有服務 |
| `make restart-web` | 只重啟 web / worker / cron |
| `make stop` | 暫停容器 |
| `make status` | 查看容器狀態 |
| `make logs` | 即時查看所有 log |
| `make logs-web` | 查看 web 服務 log |
| `make logs-worker` | 查看 worker log |
| `make logs-snuba` | 查看 snuba-api log |
| `make shell` | 進入 web 容器 bash |
| `make shell-db` | 進入 psql 介面 |
| `make shell-redis` | 進入 redis-cli 介面 |
| `make upgrade` | 執行 DB migration（升版後使用） |
| `make createuser EMAIL=x PASSWORD=xxx` | 新增管理員帳號 |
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
│   │   ├── config.yml          # Sentry 系統設定
│   │   └── sentry.conf.py      # Sentry Django 設定（DB、Redis、Kafka、Snuba）
│   ├── relay/
│   │   └── config.yml          # Relay 設定（upstream、Kafka、processing mode）
│   ├── nginx/
│   │   └── nginx.conf          # nginx 代理設定（動態 DNS resolver、Connection:close）
│   ├── clickhouse/
│   │   └── listen.xml          # ClickHouse 監聽設定（IPv4 only）
│   └── symbolicator/
│       └── config.yml          # Symbolicator 設定
└── demo/
    └── go-server/              # Go demo server，展示 Sentry SDK 整合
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
