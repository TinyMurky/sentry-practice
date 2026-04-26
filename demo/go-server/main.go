// sentry-demo：展示 sentry-go SDK 五種核心用法
//
// 執行方式：
//   SENTRY_DSN=http://xxx@localhost:9000/1 go run main.go
//
// Sentry DSN 取得路徑：
//   Sentry Web → Settings → Projects → <你的 project> → Client Keys (DSN)
package main

import (
	"errors"
	"fmt"
	"net/http"
	"os"
	"time"

	"github.com/getsentry/sentry-go"
	sentryhttp "github.com/getsentry/sentry-go/http"
)

// ─────────────────────────────────────────────────────────────────────────────
// Demo 5：自訂 Error 型別
//
// Go 的 error interface 只要求實作 Error() string。
// 用自訂 struct 定義 error 時，Sentry 會以 struct 的型別名稱
// 作為 exception type（顯示在 Issue 標題旁的 "ExceptionType"）。
// ─────────────────────────────────────────────────────────────────────────────

// DatabaseError 表示 DB 層錯誤，Sentry 會將其顯示為 "DatabaseError"
type DatabaseError struct {
	Query string // 觸發錯誤的 SQL
	Code  int    // 資料庫回傳的錯誤碼
}

func (e *DatabaseError) Error() string {
	return fmt.Sprintf("DB error %d while executing: %s", e.Code, e.Query)
}

// ValidationError 表示輸入驗證失敗，Sentry 顯示為 "ValidationError"
type ValidationError struct {
	Field   string
	Message string
}

func (e *ValidationError) Error() string {
	return fmt.Sprintf("validation failed on field %q: %s", e.Field, e.Message)
}

// NetworkError 可以包裹（wrap）另一個 error，保留完整的 error chain
type NetworkError struct {
	URL  string
	Err  error // 原始錯誤
}

func (e *NetworkError) Error() string {
	return fmt.Sprintf("network error calling %s: %v", e.URL, e.Err)
}

// Unwrap 讓 errors.Is / errors.As 可以穿透這層包裝，取得底層錯誤
func (e *NetworkError) Unwrap() error {
	return e.Err
}

// ─────────────────────────────────────────────────────────────────────────────
// sentryInit：初始化 Sentry SDK
// ─────────────────────────────────────────────────────────────────────────────

func sentryInit() {
	dsn := os.Getenv("SENTRY_DSN")
	if dsn == "" {
		// 若沒設環境變數，從 Sentry Web 取 DSN 後填入：
		// Settings → Projects → <project> → Client Keys (DSN)
		fmt.Println("⚠️  SENTRY_DSN 未設定，請先設定環境變數")
		fmt.Println("   範例：export SENTRY_DSN='http://key@localhost:9000/1'")
		os.Exit(1)
	}

	err := sentry.Init(sentry.ClientOptions{
		Dsn: dsn,

		// Environment：讓不同環境的 issue 可以用篩選器分開
		Environment: "development",

		// Release：綁定每個 event 到特定版本，搭配 source maps / symbol files 使用
		Release: "sentry-demo@1.0.0",

		// Debug：印出 SDK 內部 log，開發時方便確認 event 有沒有成功送出
		Debug: true,

		// TracesSampleRate：performance tracing 取樣率（0.0–1.0）
		// 1.0 = 全取樣（僅開發用；production 建議 0.1 以下）
		TracesSampleRate: 1.0,

		// BeforeSend：每個 error event 送出前都會呼叫此 hook
		// 可用來過濾敏感資料、修改 event 內容
		BeforeSend: func(event *sentry.Event, hint *sentry.EventHint) *sentry.Event {
			// 回傳 nil 表示丟棄此 event；回傳 event 表示繼續送出
			return event
		},
	})
	if err != nil {
		fmt.Printf("Sentry 初始化失敗: %v\n", err)
		os.Exit(1)
	}
}

// ─────────────────────────────────────────────────────────────────────────────
// Demo 1：最少欄位 — 只需要 DSN，一行就能送出 error
// ─────────────────────────────────────────────────────────────────────────────

func demo1Minimum() {
	fmt.Println("\n=== Demo 1: 最少欄位 ===")

	// sentry.CaptureException 是最簡單的送出方式：
	// 只需要一個實作 error interface 的值，SDK 會自動補充：
	// - 呼叫堆疊（stack trace）
	// - 時間戳記
	// - SDK 版本資訊
	sentry.CaptureException(errors.New("最簡單的 error，只需要這一行"))

	// CaptureMessage 適合不是真正 error 的告知事件（例如警告）
	// 預設 level = info
	sentry.CaptureMessage("這是一條訊息，不帶 stack trace")

	fmt.Println("✓ Demo 1 送出完畢")
}

// ─────────────────────────────────────────────────────────────────────────────
// Demo 2：最詳細的標準欄位（不含自訂欄位）
//
// Sentry event 支援大量內建欄位，都由 SDK 自動渲染在 UI 上。
// 使用 sentry.WithScope 可以讓這些欄位只套用在這次 CaptureException，
// 不影響其他地方送出的 event。
// ─────────────────────────────────────────────────────────────────────────────

func demo2Detailed() {
	fmt.Println("\n=== Demo 2: 最詳細標準欄位 ===")

	sentry.WithScope(func(scope *sentry.Scope) {
		// ── User：識別觸發錯誤的使用者 ──────────────────────────────────────
		// Sentry UI 的 "User" 區塊，可用來統計影響人數
		scope.SetUser(sentry.User{
			ID:        "user-42",
			Email:     "alice@example.com",
			Username:  "alice",
			IPAddress: "{{auto}}", // Sentry 自動填入真實 IP
		})

		// ── Level：event 嚴重程度 ────────────────────────────────────────────
		// 可選：Debug / Info / Warning / Error / Fatal
		scope.SetLevel(sentry.LevelError)

		// ── Transaction：標記這個 error 發生在哪個操作/路由 ────────────────
		// v0.46.0 已移除 scope.SetTransaction()；
		// 改用 AddEventProcessor 直接修改 event.Transaction 欄位
		scope.AddEventProcessor(func(event *sentry.Event, hint *sentry.EventHint) *sentry.Event {
			event.Transaction = "/api/checkout"
			return event
		})

		// ── Context（結構化額外資料）─────────────────────────────────────────
		// v0.46.0 已移除 Extra / SetExtras；
		// 改用 SetContext 將任意鍵值以命名區塊顯示在 Sentry UI，
		// 每個 context 在 UI 中用獨立卡片呈現，比 Extra 更易讀
		scope.SetContext("cart", map[string]interface{}{
			"cart_items":   5,
			"total_amount": 1234.56,
			"currency":     "TWD",
			"retry_count":  3,
		})

		// ── Contexts：結構化的上下文資訊，Sentry 用獨立卡片顯示 ────────────
		// 除了 SDK 自動填入的 "runtime"、"os"、"device"，
		// 也可以自訂 context 名稱；每個 context 是 key → map
		scope.SetContext("order", map[string]interface{}{
			"order_id": "ORD-20260424-001",
			"status":   "pending_payment",
			"items":    []string{"keyboard", "mouse"},
		})
		scope.SetContext("feature_flags", map[string]interface{}{
			"new_checkout_flow": true,
			"ab_test_variant":   "B",
		})

		// ── Breadcrumbs：error 發生前的操作軌跡，協助重現問題 ───────────────
		// 顯示在 "Breadcrumbs" 時間軸上，最多 100 條（預設）
		scope.AddBreadcrumb(&sentry.Breadcrumb{
			Type:      "navigation",            // navigation / http / user / error / default
			Category:  "router",
			Message:   "User navigated to checkout",
			Level:     sentry.LevelInfo,
			Timestamp: time.Now().Add(-10 * time.Second),
		}, 10)

		scope.AddBreadcrumb(&sentry.Breadcrumb{
			Type:     "http",
			Category: "fetch",
			Message:  "POST /api/payment",
			Level:    sentry.LevelInfo,
			Data: map[string]interface{}{
				"url":         "/api/payment",
				"method":      "POST",
				"status_code": 500,
			},
			Timestamp: time.Now().Add(-2 * time.Second),
		}, 10)

		scope.AddBreadcrumb(&sentry.Breadcrumb{
			Type:      "default",
			Category:  "db.query",
			Message:   "SELECT * FROM orders WHERE id = ?",
			Level:     sentry.LevelDebug,
			Timestamp: time.Now().Add(-1 * time.Second),
		}, 10)

		// 送出 error（這條 error 帶有上面所有欄位）
		sentry.CaptureException(errors.New("checkout 流程中的詳細 error，帶有完整上下文"))
	})

	fmt.Println("✓ Demo 2 送出完畢")
}

// ─────────────────────────────────────────────────────────────────────────────
// Demo 3：自訂 Tag
//
// Tag 和 Extra 的差別：
// - Tag：有索引，可以在 Sentry UI 的側邊欄篩選、搜尋、看統計圖表
// - Extra：無索引，只是附加資訊，無法用來篩選
//
// 好的 tag 設計：cardinality 低（值的種類少），例如環境、版本、地區
// ─────────────────────────────────────────────────────────────────────────────

func demo3CustomTags() {
	fmt.Println("\n=== Demo 3: 自訂 Tag ===")

	sentry.WithScope(func(scope *sentry.Scope) {
		// SetTag：設定單一 tag
		scope.SetTag("service", "payment-service")
		scope.SetTag("region", "ap-northeast-1")
		scope.SetTag("payment_provider", "stripe")

		// SetTags：一次設定多個 tag（等同多次呼叫 SetTag）
		scope.SetTags(map[string]string{
			"go_version":    "1.21",
			"feature_flag":  "new-checkout-v2",
			"customer_tier": "premium", // 適合低基數的分類
		})

		// 有了 tag 之後，在 Sentry Issues 列表左側可以看到這些篩選器
		// 例如只看 region=ap-northeast-1 的 error

		sentry.CaptureException(errors.New("帶有自訂 tag 的 error"))
	})

	fmt.Println("✓ Demo 3 送出完畢")
}

// ─────────────────────────────────────────────────────────────────────────────
// Demo 4：控制 Sentry 如何將 error 歸類（Fingerprint）
//
// Sentry 預設使用 stack trace + error type 自動分組。
// 設定 Fingerprint 可以強制合併或分開本來會放在一起的 issue。
//
// Fingerprint 規則：
// - 相同 fingerprint 陣列 → 同一個 issue（合併）
// - 不同 fingerprint 陣列 → 不同 issue（分開）
// - {{ default }} → 保留 Sentry 的預設邏輯，再額外加上你的維度
// ─────────────────────────────────────────────────────────────────────────────

func demo4Grouping() {
	fmt.Println("\n=== Demo 4: 控制 Issue 分組 ===")

	// 4a：強制合併 — 不管 stack trace 怎麼變，都歸為同一個 issue
	// 使用場景：已知的 flaky error，不想讓它分裂成多個 issue
	sentry.WithScope(func(scope *sentry.Scope) {
		scope.SetFingerprint([]string{"payment-timeout"})
		sentry.CaptureException(errors.New("payment gateway timeout (forced merge)"))
	})

	// 再送一次相同 fingerprint — Sentry 會把這兩條合成同一個 issue
	sentry.WithScope(func(scope *sentry.Scope) {
		scope.SetFingerprint([]string{"payment-timeout"})
		sentry.CaptureException(errors.New("payment gateway connection reset (forced merge)"))
	})

	// 4b：強制分開 — 把本來會被歸類在一起的 error 分成不同 issue
	// 使用場景：同一個函式因不同 user ID 觸發，想分別追蹤
	for _, userID := range []string{"user-1", "user-2", "user-3"} {
		uid := userID // 避免 closure 問題
		sentry.WithScope(func(scope *sentry.Scope) {
			// fingerprint 包含 userID → 每個 user 的錯誤是獨立 issue
			scope.SetFingerprint([]string{"user-quota-exceeded", uid})
			sentry.CaptureException(fmt.Errorf("quota exceeded for %s", uid))
		})
	}

	// 4c：{{ default }} — 在 Sentry 預設分組基礎上，再加上自訂維度
	// 使用場景：同樣的 DB error，想按 table name 分開
	for _, table := range []string{"users", "orders"} {
		t := table
		sentry.WithScope(func(scope *sentry.Scope) {
			// {{ default }} 保留原本的 stack trace 分組邏輯，再加上 table 名稱
			scope.SetFingerprint([]string{"{{ default }}", t})
			sentry.CaptureException(fmt.Errorf("deadlock detected on table %s", t))
		})
	}

	fmt.Println("✓ Demo 4 送出完畢")
}

// ─────────────────────────────────────────────────────────────────────────────
// Demo 5：手動決定 Error Type
//
// Sentry 的 exception type 對應 Go 的 error struct 型別名稱。
// 使用自訂 struct 實作 error interface，
// Sentry UI 會顯示你的型別名稱而不是 "*errors.errorString"。
// ─────────────────────────────────────────────────────────────────────────────

func demo5ErrorTypes() {
	fmt.Println("\n=== Demo 5: 手動決定 Error Type ===")

	// Sentry 顯示的 exception type 會是 "*main.DatabaseError"
	dbErr := &DatabaseError{
		Query: "SELECT * FROM users WHERE id = 999",
		Code:  1054, // MySQL: Unknown column
	}
	sentry.CaptureException(dbErr)

	// Sentry 顯示 "*main.ValidationError"
	valErr := &ValidationError{
		Field:   "email",
		Message: "must be a valid email address",
	}
	sentry.CaptureException(valErr)

	// Sentry 顯示 "*main.NetworkError"
	// wrappedErr 仍然帶有完整的 error chain
	netErr := &NetworkError{
		URL: "https://api.payment.example.com/charge",
		Err: errors.New("connection refused"),
	}
	sentry.CaptureException(netErr)

	// 演示 errors.As：從 wrapped error 取出特定型別
	var extracted *DatabaseError
	wrapped := fmt.Errorf("handler failed: %w", dbErr)
	if errors.As(wrapped, &extracted) {
		fmt.Printf("  取出 DatabaseError: code=%d\n", extracted.Code)
	}

	fmt.Println("✓ Demo 5 送出完畢")
}

// ─────────────────────────────────────────────────────────────────────────────
// HTTP Handler：展示在 HTTP 請求中使用 Sentry
// ─────────────────────────────────────────────────────────────────────────────

// httpDemo 對應 GET /demo/http
// sentryhttp middleware 會自動：
// 1. 從 request 中建立 Sentry hub（每個請求有獨立 scope）
// 2. 記錄 HTTP 請求資訊（method, URL, headers, IP）
// 3. 捕捉 panic 並送出 error（需搭配 Repanic: false 或 recover）
func httpDemo(w http.ResponseWriter, r *http.Request) {
	// 取出由 sentryhttp middleware 注入的 hub
	// Hub 是 Sentry 的核心概念：每個 goroutine/請求 都應有自己的 hub，
	// 這樣 scope（user, tags 等）不會互相污染
	// sentryhttp middleware 透過 sentry.SetHubOnContext 將 hub 存入 context，
	// 用 sentry.GetHubFromContext（注意：是 sentry 套件，不是 sentryhttp）取出
	hub := sentry.GetHubFromContext(r.Context())
	if hub == nil {
		hub = sentry.CurrentHub().Clone()
	}

	hub.WithScope(func(scope *sentry.Scope) {
		// 在 HTTP 請求的 scope 裡設定使用者資訊
		scope.SetUser(sentry.User{
			ID:    r.Header.Get("X-User-ID"),
			Email: r.Header.Get("X-User-Email"),
		})
		scope.SetTag("http_handler", "httpDemo")

		// 模擬一個業務邏輯錯誤
		err := &DatabaseError{
			Query: "INSERT INTO sessions VALUES (?)",
			Code:  1062, // Duplicate entry
		}
		hub.CaptureException(err)
	})

	w.WriteHeader(http.StatusInternalServerError)
	fmt.Fprintln(w, "Error captured! 請到 Sentry Web 查看")
}

// panicDemo 對應 GET /demo/panic
// sentryhttp 的 Recover option 會捕捉 panic 並送出 fatal event
func panicDemo(w http.ResponseWriter, r *http.Request) {
	// panic 會被 sentryhttp middleware 捕捉，自動送出 Sentry event
	// 在 Sentry UI 中 level 會是 "fatal"
	panic("這是一個模擬的 panic，會被 sentryhttp 自動捕捉")
}

// ─────────────────────────────────────────────────────────────────────────────
// main
// ─────────────────────────────────────────────────────────────────────────────

func main() {
	sentryInit()

	// Flush 確保程式結束前，所有 event 都已送出（Sentry SDK 是非同步的）
	// 2 秒是建議的等待時間；若網路慢可以加長
	defer sentry.Flush(2 * time.Second)

	// ── 執行所有 CLI demo ────────────────────────────────────────────────────
	demo1Minimum()
	demo2Detailed()
	demo3CustomTags()
	demo4Grouping()
	demo5ErrorTypes()

	fmt.Println("\n=== 啟動 HTTP server on :8080 ===")
	fmt.Println("  GET /demo/http   → 送出帶 HTTP context 的 error")
	fmt.Println("  GET /demo/panic  → 模擬 panic（被 middleware 捕捉）")

	// ── sentryhttp middleware ────────────────────────────────────────────────
	// sentryhttp.New 會在每個請求進來時：
	// 1. Clone 一個新的 Sentry Hub（隔離每個請求的 scope）
	// 2. 自動記錄 Request 資訊到 Sentry event
	// 3. 在 Recover:true 時捕捉 panic
	sentryMiddleware := sentryhttp.New(sentryhttp.Options{
		Repanic: false, // false = 捕捉 panic 後不再往上拋，請求正常結束
		// WaitForDelivery: true, // 等 event 送完再回應（高延遲，通常不建議）
	})

	mux := http.NewServeMux()
	mux.HandleFunc("/demo/http", httpDemo)
	mux.HandleFunc("/demo/panic", panicDemo)

	// 用 middleware 包裹整個 mux
	handler := sentryMiddleware.Handle(mux)

	if err := http.ListenAndServe(":8080", handler); err != nil {
		sentry.CaptureException(err)
		sentry.Flush(2 * time.Second)
		fmt.Printf("HTTP server 啟動失敗: %v\n", err)
		os.Exit(1)
	}
}
