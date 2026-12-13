package api

import (
	"context"
	"crypto/rand"
	"crypto/subtle"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"net/url"
	"runtime/debug"
	"strings"
	"time"

	"contact-sheet-viewer/internal/config"
	"contact-sheet-viewer/internal/session"
)

type contextKey int

const (
	requestIDKey contextKey = iota
	sessionKey
	bearerKey
	httpRequestKey
)

type problem struct {
	Type   string `json:"type"`
	Title  string `json:"title"`
	Status int    `json:"status"`
	Detail string `json:"detail,omitempty"`
	Code   string `json:"code,omitempty"`
}

func writeProblem(w http.ResponseWriter, status int, code, detail string) {
	w.Header().Set("Content-Type", "application/problem+json; charset=utf-8")
	w.WriteHeader(status)

	_ = json.NewEncoder(w).Encode(problem{
		Type:   "about:blank",
		Title:  http.StatusText(status),
		Status: status,
		Detail: detail,
		Code:   code,
	})
}

// CaptureRequest makes the request available to strict handlers that need
// HTTP range semantics or request headers after the generated wrapper unwraps
// them.
func CaptureRequest(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		next.ServeHTTP(w, r.WithContext(context.WithValue(r.Context(), httpRequestKey, r)))
	})
}

// RequestID propagates or creates a request identifier for logs and responses.
func RequestID(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		id := r.Header.Get("X-Request-Id")
		if id == "" || len(id) > 64 || strings.ContainsAny(id, "\r\n") {
			id = randomHex(8)
		}

		w.Header().Set("X-Request-Id", id)
		next.ServeHTTP(w, r.WithContext(context.WithValue(r.Context(), requestIDKey, id)))
	})
}

// Logger records one structured line per request.
func Logger(logger *slog.Logger) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			start := time.Now()
			sw := &statusWriter{ResponseWriter: w}

			next.ServeHTTP(sw, r)

			status := sw.status
			if status == 0 {
				status = http.StatusOK
			}

			logger.Info("request",
				"method", r.Method,
				"path", r.URL.Path,
				"status", status,
				"duration_ms", time.Since(start).Milliseconds(),
				"request_id", requestID(r.Context()),
			)
		})
	}
}

// Recoverer converts panics into a problem response instead of dropping the
// connection.
func Recoverer(logger *slog.Logger) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			defer func() {
				if recovered := recover(); recovered != nil {
					logger.Error("panic",
						"error", fmt.Sprint(recovered),
						"request_id", requestID(r.Context()),
						"stack", string(debug.Stack()),
					)
					writeProblem(w, http.StatusInternalServerError, "internal_error", "An unexpected error occurred.")
				}
			}()

			next.ServeHTTP(w, r)
		})
	}
}

// SecurityHeaders applies baseline browser protections. Desktop mode adds the
// Tauri IPC scheme to connect-src so the shell can use native dialogs.
func SecurityHeaders(cfg config.Config) func(http.Handler) http.Handler {
	connectSrc := "connect-src 'self'"
	if cfg.Desktop {
		connectSrc += " ipc: http://ipc.localhost"
	}
	csp := "default-src 'self'; img-src 'self' data: blob:; media-src 'self' blob:; " +
		"style-src 'self' 'unsafe-inline'; script-src 'self'; " + connectSrc + "; " +
		"worker-src 'self' blob:; base-uri 'none'; object-src 'none'; frame-ancestors 'none'"

	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Content-Security-Policy", csp)
			w.Header().Set("X-Content-Type-Options", "nosniff")
			w.Header().Set("X-Frame-Options", "DENY")
			w.Header().Set("Referrer-Policy", "no-referrer")
			next.ServeHTTP(w, r)
		})
	}
}

// HostCheck rejects requests whose Host header could indicate DNS rebinding.
func HostCheck(cfg config.Config) func(http.Handler) http.Handler {
	allowed := allowedHosts(cfg)

	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			host := r.Host
			if splitHost, _, err := net.SplitHostPort(host); err == nil {
				host = splitHost
			}
			host = strings.ToLower(strings.Trim(host, "[]"))

			if _, ok := allowed[host]; !ok {
				writeProblem(w, http.StatusForbidden, "invalid_host", "The Host header is not allowed.")
				return
			}

			next.ServeHTTP(w, r)
		})
	}
}

// OriginCheck limits browser cross-origin requests to the local UI and the
// configured development origin.
func OriginCheck(cfg config.Config) func(http.Handler) http.Handler {
	allowed := allowedHosts(cfg)

	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			origin := r.Header.Get("Origin")
			if origin != "" {
				parsed, err := url.Parse(origin)
				if err != nil || (parsed.Scheme != "http" && parsed.Scheme != "https") {
					writeProblem(w, http.StatusForbidden, "invalid_origin", "The Origin header is not allowed.")
					return
				}

				host := strings.ToLower(strings.Trim(parsed.Hostname(), "[]"))
				if _, ok := allowed[host]; !ok {
					writeProblem(w, http.StatusForbidden, "invalid_origin", "The Origin header is not allowed.")
					return
				}
			}

			next.ServeHTTP(w, r)
		})
	}
}

func allowedHosts(cfg config.Config) map[string]struct{} {
	allowed := map[string]struct{}{
		"localhost": {},
		"127.0.0.1": {},
		"::1":       {},
	}
	if cfg.Host != "" && cfg.Host != "0.0.0.0" && cfg.Host != "::" {
		allowed[strings.ToLower(strings.Trim(cfg.Host, "[]"))] = struct{}{}
	}
	return allowed
}

// SessionAuth creates browser sessions and guards /v1 routes. Bearer clients
// skip the browser cookie and CSRF flow.
func SessionAuth(store *session.Store, bearerToken string) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if r.Method == http.MethodGet && r.URL.Path == "/v1/session" {
				sess := store.Create()
				http.SetCookie(w, &http.Cookie{
					Name:     session.CookieName,
					Value:    sess.ID,
					Path:     "/v1",
					HttpOnly: true,
					SameSite: http.SameSiteStrictMode,
					Expires:  sess.ExpiresAt,
					MaxAge:   int(time.Until(sess.ExpiresAt).Seconds()),
				})

				next.ServeHTTP(w, r.WithContext(context.WithValue(r.Context(), sessionKey, sess)))
				return
			}

			if strings.HasPrefix(r.URL.Path, "/v1/") {
				if auth := r.Header.Get("Authorization"); auth != "" {
					if bearerToken != "" && secureEqual(auth, "Bearer "+bearerToken) {
						ctx := context.WithValue(r.Context(), bearerKey, true)
						next.ServeHTTP(w, r.WithContext(ctx))
						return
					}

					writeProblem(w, http.StatusUnauthorized, "unauthorized", "The bearer token is invalid.")
					return
				}

				if cookie, err := r.Cookie(session.CookieName); err == nil {
					if sess, ok := store.Get(cookie.Value); ok {
						next.ServeHTTP(w, r.WithContext(context.WithValue(r.Context(), sessionKey, sess)))
						return
					}
				}

				writeProblem(w, http.StatusUnauthorized, "unauthorized", "A valid session or bearer token is required.")
				return
			}

			next.ServeHTTP(w, r)
		})
	}
}

// CSRF requires the per-session token on browser write requests.
func CSRF(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if isMutating(r.Method) && strings.HasPrefix(r.URL.Path, "/v1/") && !bearerFromContext(r.Context()) {
			sess, ok := sessionFromContext(r.Context())
			if !ok || !secureEqual(r.Header.Get("X-CSRF-Token"), sess.CSRF) {
				writeProblem(w, http.StatusForbidden, "csrf_failed", "A valid X-CSRF-Token header is required.")
				return
			}
		}

		next.ServeHTTP(w, r)
	})
}

// UploadLimit caps the body of multipart uploads before the generated
// multipart reader consumes it.
func UploadLimit(limit int64) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if r.Method == http.MethodPost && r.URL.Path == "/v1/uploads" && limit > 0 {
				r.Body = http.MaxBytesReader(w, r.Body, limit+(1<<20))
			}
			next.ServeHTTP(w, r)
		})
	}
}

type statusWriter struct {
	http.ResponseWriter
	status int
}

func (w *statusWriter) WriteHeader(status int) {
	w.status = status
	w.ResponseWriter.WriteHeader(status)
}

func (w *statusWriter) Write(body []byte) (int, error) {
	if w.status == 0 {
		w.status = http.StatusOK
	}
	return w.ResponseWriter.Write(body)
}

func (w *statusWriter) Flush() {
	if flusher, ok := w.ResponseWriter.(http.Flusher); ok {
		flusher.Flush()
	}
}

func (w *statusWriter) Unwrap() http.ResponseWriter {
	return w.ResponseWriter
}

func sessionFromContext(ctx context.Context) (session.Session, bool) {
	sess, ok := ctx.Value(sessionKey).(session.Session)
	return sess, ok
}

func bearerFromContext(ctx context.Context) bool {
	ok, _ := ctx.Value(bearerKey).(bool)
	return ok
}

func requestID(ctx context.Context) string {
	id, _ := ctx.Value(requestIDKey).(string)
	return id
}

func httpRequestFromContext(ctx context.Context) (*http.Request, bool) {
	request, ok := ctx.Value(httpRequestKey).(*http.Request)
	return request, ok
}

func secureEqual(a, b string) bool {
	return subtle.ConstantTimeCompare([]byte(a), []byte(b)) == 1
}

func isMutating(method string) bool {
	switch method {
	case http.MethodPost, http.MethodPut, http.MethodPatch, http.MethodDelete:
		return true
	default:
		return false
	}
}

func randomHex(size int) string {
	buf := make([]byte, size)
	if _, err := rand.Read(buf); err != nil {
		return fmt.Sprintf("%d", time.Now().UnixNano())
	}
	return hex.EncodeToString(buf)
}
