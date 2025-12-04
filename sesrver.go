package main

import (
	"encoding/json"
	"log"
	"net/http"
	"os"
	"time"

	"github.com/99designs/gqlgen/graphql/handler"
	"github.com/99designs/gqlgen/graphql/playground"
	"github.com/alexedwards/scs/v2"
	"github.com/alexedwards/scs/v2/memstore"
	"github.com/gorilla/csrf"
	"github.com/gorilla/mux"
	"gorm.io/gorm"

	"example.com/go-todo/graph"
	"example.com/go-todo/graph/auth"
	"example.com/go-todo/graph/loader"
)

// ---------- 公開API：呼び出し側で http.ListenAndServe(":8080", newServer(db)) ----------
func newServer(gormDB *gorm.DB) http.Handler {
	// --- セッション（scs） ---
	session := scs.New()
	session.Store = memstore.New()
	session.Lifetime = 24 * time.Hour
	session.Cookie.HttpOnly = true
	session.Cookie.SameSite = http.SameSiteLaxMode
	session.Cookie.Secure = false // 本番は true + HTTPS

	// --- gqlgen server ---
	resolver := &graph.Resolver{
		Gorm:    gormDB,
		Session: session,
	}
	srv := handler.NewDefaultServer(
		graph.NewExecutableSchema(
			graph.Config{Resolvers: resolver},
		),
	)

	// --- ルータ（mux） ---
	r := mux.NewRouter()

	// GraphQL
	r.Handle("/playground", playground.Handler("GraphQL Playground", "/query"))
	r.Handle("/query", srv).Methods(http.MethodPost, http.MethodOptions)

	// CSRFトークン配布
	r.HandleFunc("/csrf", func(w http.ResponseWriter, req *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]string{
			"csrfToken": csrf.Token(req),
		})
	}).Methods(http.MethodGet)

	// 動作確認用の最小UI（同一オリジン＋Cookie＋ヘッダ注入）
	r.HandleFunc("/play", func(w http.ResponseWriter, req *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		_, _ = w.Write([]byte(`
<!doctype html>
<title>CSRF Test</title>
<body>
  <h1>CSRF Test</h1>
  <button id="btn">Run GraphQL</button>
  <pre id="out"></pre>
  <script>
    const out = document.getElementById('out');
    document.getElementById('btn').onclick = async () => {
      const t = await fetch('/csrf', { credentials: 'include' }).then(r=>r.json());
      const res = await fetch('/query', {
        method: 'POST',
        credentials: 'include',
        headers: {
          'Content-Type': 'application/json',
          'X-CSRF-Token': t.csrfToken
        },
        body: JSON.stringify({ query: 'query{__typename}' })
      });
      out.textContent = 'Status: ' + res.status + '\\n' + await res.text();
    };
  </script>
</body>
`))
	}).Methods(http.MethodGet)

	// Liveness
	r.HandleFunc("/healthz", func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte("ok"))
	}).Methods(http.MethodGet)

	// --- CSRF（gorilla/csrf v1.7.1 以降を想定） ---
	key := []byte(getEnv("CSRF_AUTH_KEY", "0123456789_0123456789_0123456789__")) // dev用固定キー
	csrfMW := csrf.Protect(
		key,
		csrf.Secure(false),                  // ローカルHTTP。HTTPSなら true
		csrf.SameSite(csrf.SameSiteLaxMode), // 同一OriginでLax
		csrf.CookieName("_gorilla_csrf"),
		csrf.TrustedOrigins([]string{ // 保険として手厚め
			"http://localhost:8080",
			"http://127.0.0.1:8080",
		}),
		csrf.ErrorHandler(http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(http.StatusForbidden)
			_ = json.NewEncoder(w).Encode(map[string]string{
				"error":  "csrf_failed",
				"reason": csrf.FailureReason(req).Error(),
			})
		})),
	)

	// --- ミドルウェア群 ---
	// セッションのuidをctxに注入
	withSessionUser := func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
			if uid := session.GetString(req.Context(), "userID"); uid != "" {
				req = req.WithContext(auth.WithUserID(req.Context(), uid))
			}
			next.ServeHTTP(w, req)
		})
	}

	// ログ（/query だけ厚め）
	withLog := func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
			if req.URL.Path == "/query" {
				_, has := getCookie(req, "_gorilla_csrf")
				log.Printf(`Host=%q Origin=%q Referer=%q CSRF-Cookie=%v Reason=%v`,
					req.Host, req.Header.Get("Origin"), req.Header.Get("Referer"), has, csrf.FailureReason(req))
			}
			next.ServeHTTP(w, req)
		})
	}

	// 開発専用：/query の Origin/Referer を Host に強制（CSRFの“前”で適用）
	devForce := getEnv("DEV_FORCE_SAMEORIGIN", "1") == "1"
	devForceSameOrigin := func(next http.Handler) http.Handler {
		if !devForce {
			return next
		}
		log.Println("[dev] devForceSameOrigin ACTIVE")
		return http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
			if req.URL.Path == "/query" && req.Method != http.MethodGet {
				origin := "http://" + req.Host
				req.Header.Set("Origin", origin)
				req.Header.Set("Referer", origin+"/playground")
			}
			next.ServeHTTP(w, req)
		})
	}

	// --- ミドルウェアの順番（重要） ---
	var h http.Handler = r
	h = loader.MiddlewareTodo(gormDB, loader.Middleware(gormDB, h)) // DataLoader
	h = withSessionUser(h)                                          // userID注入
	h = devForceSameOrigin(h)                                       // ← 開発限定：CSRFの前に
	h = csrfMW(h)                                                   // CSRF本体
	h = session.LoadAndSave(h)                                      // セッション
	h = withLog(h)                                                  // ログ

	return h
}

// ---------- ユーティリティ ----------
func getEnv(key, def string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return def
}

// _gorilla_csrf の有無を見るだけの安全な取得
func getCookie(r *http.Request, name string) (*http.Cookie, bool) {
	c, err := r.Cookie(name)
	if err != nil {
		return nil, false
	}
	return c, true
}
