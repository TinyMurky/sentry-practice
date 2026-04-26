# Go Sentry Demo Server

使用 [sentry-go v0.46.0](https://github.com/getsentry/sentry-go) 示範五種 Sentry SDK 核心用法的範例程式。

---

## 前置條件

| 需求 | 版本 |
|------|------|
| Go | 1.25+ |
| Sentry（本機）| `make up`（參考根目錄 README） |

---

## 取得 DSN

1. 開啟 [http://localhost:9000](http://localhost:9000)，登入（`admin@sentry.local` / `Admin1234!`）
2. 左上角 **Create Project** → 選 `Go` → 建立
3. **Settings → Projects → \<你的 project\> → Client Keys (DSN)**
4. 複製 DSN，並把 `@localhost:9000` 改為 `@localhost:3000`
5. ex: `http://a4b50c04ef00cd52c052ea13f781fe88@localhost:3000/2`

> **為什麼是 port 3000？**
> Sentry 25.x 已將 SDK ingest endpoint（`/api/<id>/envelope/`）從 web（port 9000）移除。
> 所有 SDK 事件必須送到 **Relay**（port 3000），再由 Relay 寫入 Kafka。
> UI 顯示的 DSN 預設仍是 9000，取得後需手動改為 3000，否則送出的 event 會收到 404。

---

## 快速啟動

```bash
# 方法 1：從根目錄使用 Makefile
make demo-run SENTRY_DSN='http://key@localhost:3000/1'

# 方法 2：直接在此目錄執行
export SENTRY_DSN='http://key@localhost:3000/1'
go run main.go

# 方法 3：先編譯再執行
make demo-build
SENTRY_DSN='http://key@localhost:3000/1' ./sentry-demo
```

程式啟動後會**立即依序執行 Demo 1–5**，然後在 `:8080` 啟動 HTTP server。

---

## 五個 Demo 說明

### Demo 1：最少欄位

> 只需要 DSN，一行就能送出 error

```go
sentry.CaptureException(errors.New("..."))
sentry.CaptureMessage("...")
```

SDK 自動補充：呼叫堆疊（stack trace）、時間戳記、SDK 版本。

---

### Demo 2：最詳細標準欄位

> 填滿所有 Sentry 內建欄位（不含自訂欄位）

| 欄位 | API | Sentry UI 位置 |
|------|-----|---------------|
| User | `scope.SetUser(sentry.User{...})` | "User" 卡片，可統計影響人數 |
| Level | `scope.SetLevel(sentry.LevelError)` | Issue 嚴重程度標籤 |
| Transaction | `scope.AddEventProcessor(...)` | "Transaction" 欄，方便搜尋路由 |
| Context | `scope.SetContext("name", map{...})` | 獨立卡片，每個 key 一張 |
| Breadcrumbs | `scope.AddBreadcrumb(...)` | 時間軸，還原 error 前的操作軌跡 |

> **注意：** `sentry-go v0.46.0` 已移除 `Extra` 欄位與 `SetTransaction()`。
> - `Extra` → 改用 `SetContext`（結構化，UI 更易讀）
> - `SetTransaction` → 改用 `AddEventProcessor` 設定 `event.Transaction`

使用 `sentry.WithScope` 讓這些設定只套用於單次 CaptureException，不影響其他 event。

---

### Demo 3：自訂 Tag

> Tag 可在 Sentry Issues 左側篩選器篩選、搜尋、看統計圖表

```go
scope.SetTag("region", "ap-northeast-1")          // 單一 tag
scope.SetTags(map[string]string{"tier": "premium"}) // 批次設定
```

**Tag vs Context：**
- **Tag**：有索引，cardinality 低（值的種類少），適合環境、地區、版本等分類維度
- **Context**：無索引，適合帶任意結構化除錯資料，不需要搜尋

---

### Demo 4：控制 Issue 分組（Fingerprint）

> Sentry 預設用 stack trace + error type 自動分組；Fingerprint 可覆蓋此行為

| 模式 | Fingerprint 設定 | 效果 |
|------|-----------------|------|
| 強制合併 | `[]string{"payment-timeout"}` | 不論 message/stack trace，全歸同一 Issue |
| 強制分開 | `[]string{"quota-exceeded", userID}` | 每個 userID 是獨立 Issue |
| 保留預設＋加維度 | `[]string{"{{ default }}", tableName}` | 先用 Sentry 預設邏輯，再按 table 分開 |

```go
scope.SetFingerprint([]string{"payment-timeout"})
```

---

### Demo 5：手動決定 Error Type

> Sentry 的 exception type 欄位對應 Go 的 struct 名稱

實作 `error` interface 的自訂 struct：

```go
type DatabaseError struct { Query string; Code int }
func (e *DatabaseError) Error() string { ... }
```

| 送出的 error 型別 | Sentry UI exception type |
|------------------|--------------------------|
| `*DatabaseError` | `*main.DatabaseError` |
| `*ValidationError` | `*main.ValidationError` |
| `*NetworkError` | `*main.NetworkError` |

包裹 error（`fmt.Errorf("...: %w", err)`）後，`errors.As` 仍可穿透取出原始型別；
`NetworkError` 實作了 `Unwrap()`，Sentry 會完整顯示 error chain。

---

## HTTP Server（port 8080）

Demo 1–5 執行完畢後，server 持續在背景監聽：

```bash
# 觸發帶 HTTP context 的 error（sentryhttp 自動記錄 request 資訊）
curl http://localhost:8080/demo/http

# 觸發 panic（被 sentryhttp middleware 捕捉，level = fatal）
curl http://localhost:8080/demo/panic

# 或從根目錄使用 Makefile
make demo-http
make demo-panic
```

`sentryhttp` middleware 的作用：
- 每個請求 Clone 獨立 Hub，scope 互不污染
- 自動記錄 method、URL、headers、IP 到 Sentry event
- `Repanic: false`：捕捉 panic 後不再往上拋，請求正常結束（回 500）

---

## Makefile 指令（從根目錄執行）

| 指令 | 說明 |
|------|------|
| `make demo-run SENTRY_DSN=...` | 執行 demo server |
| `make demo-build` | 編譯為 `./demo/go-server/sentry-demo` |
| `make demo-deps` | 執行 `go mod tidy` |
| `make demo-http` | 送出 HTTP demo error（需先啟動 server） |
| `make demo-panic` | 觸發 panic demo（需先啟動 server） |

---

## 目錄結構

```
demo/go-server/
├── main.go       # 全部五個 Demo + HTTP server
├── go.mod        # 模組定義（sentry-go v0.46.0）
├── go.sum        # 依賴 checksum
└── README.md     # 本文件
```
