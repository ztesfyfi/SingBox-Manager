package httpapi

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"log"
	"net"
	"net/http"
	"net/netip"
	"os"
	"regexp"
	"strings"
	"time"

	"golang.org/x/crypto/bcrypt"
)

const sessionCookie = "sbm_session"
const sessionLifetime = 12 * time.Hour

var usernamePattern = regexp.MustCompile(`^[a-zA-Z0-9_-]{3,32}$`)

type authAPI struct {
	db *sql.DB
	trustedProxies []netip.Prefix
}

func newAuthAPI(db *sql.DB) *authAPI {
	return &authAPI{db: db, trustedProxies: trustedProxyPrefixesFromEnv()}
}

func (a *authAPI) status(w http.ResponseWriter, r *http.Request) {
	var count int
	if err := a.db.QueryRowContext(r.Context(), "SELECT COUNT(*) FROM admins").Scan(&count); err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "database error"})
		return
	}
	writeJSON(w, http.StatusOK, map[string]bool{"initialized": count > 0})
}

func (a *authAPI) setup(w http.ResponseWriter, r *http.Request) {
	var count int
	if err := a.db.QueryRowContext(r.Context(), "SELECT COUNT(*) FROM admins").Scan(&count); err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "database error"})
		return
	}
	if count > 0 {
		writeJSON(w, http.StatusConflict, map[string]string{"error": "管理员已初始化"})
		return
	}

	var req struct {
		Username string `json:"username"`
		Password string `json:"password"`
	}
	if !decodeJSON(w, r, &req) {
		return
	}
	req.Username = strings.TrimSpace(req.Username)
	if !usernamePattern.MatchString(req.Username) {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "用户名需为 3-32 位字母、数字、下划线或连字符"})
		return
	}
	if len(req.Password) < 12 || len(req.Password) > 72 {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "密码长度必须为 12-72 字节"})
		return
	}
	hash, err := bcrypt.GenerateFromPassword([]byte(req.Password), bcrypt.DefaultCost)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "无法创建密码摘要"})
		return
	}

	// The conditional INSERT makes first-admin creation atomic across concurrent requests.
	result, err := a.db.ExecContext(r.Context(),
		"INSERT INTO admins(username,password_hash) SELECT ?,? WHERE NOT EXISTS (SELECT 1 FROM admins)",
		req.Username, string(hash))
	if err != nil {
		writeJSON(w, http.StatusConflict, map[string]string{"error": "管理员初始化失败，可能已完成初始化"})
		return
	}
	n, err := result.RowsAffected()
	if err != nil || n != 1 {
		writeJSON(w, http.StatusConflict, map[string]string{"error": "管理员已初始化"})
		return
	}
	_ = a.audit(r, req.Username, "admin.initialize", "success", "admin", req.Username)
	writeJSON(w, http.StatusCreated, map[string]bool{"initialized": true})
}

func (a *authAPI) login(w http.ResponseWriter, r *http.Request) {
	ip := a.clientIP(r)
	locked, lockErr := a.locked(r.Context(), ip)
	if lockErr != nil {
		writeJSON(w, http.StatusServiceUnavailable, map[string]string{"error": "登录限速存储暂不可用"})
		return
	}
	if locked {
		_ = a.audit(r, "anonymous", "auth.login", "rate_limited", "client_ip", ip)
		w.Header().Set("Retry-After", "900")
		writeJSON(w, http.StatusTooManyRequests, map[string]string{"error": "登录尝试过多，请 15 分钟后再试"})
		return
	}

	var req struct {
		Username string `json:"username"`
		Password string `json:"password"`
	}
	if !decodeJSON(w, r, &req) {
		return
	}
	var id int64
	var hash string
	err := a.db.QueryRowContext(r.Context(),
		"SELECT id,password_hash FROM admins WHERE username=?", strings.TrimSpace(req.Username)).
		Scan(&id, &hash)
	if err != nil || bcrypt.CompareHashAndPassword([]byte(hash), []byte(req.Password)) != nil {
		if err := a.recordFailure(r.Context(), ip); err != nil {
			writeJSON(w, http.StatusServiceUnavailable, map[string]string{"error": "登录限速存储暂不可用"})
			return
		}
		_ = a.audit(r, "anonymous", "auth.login", "failure", "admin", strings.TrimSpace(req.Username))
		writeJSON(w, http.StatusUnauthorized, map[string]string{"error": "用户名或密码错误"})
		return
	}
	if err := a.clearFailures(r.Context(), ip); err != nil {
		writeJSON(w, http.StatusServiceUnavailable, map[string]string{"error": "登录限速存储暂不可用"})
		return
	}

	raw, tokenHash, err := newToken()
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "无法创建会话"})
		return
	}
	expires := time.Now().UTC().Add(sessionLifetime)
	if _, err := a.db.ExecContext(r.Context(), "DELETE FROM sessions WHERE admin_id=?", id); err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "无法更新管理员会话"})
		return
	}
	_, _ = a.db.ExecContext(r.Context(), "DELETE FROM sessions WHERE julianday(expires_at)<=julianday('now')")
	// Store an explicit RFC3339 value. SQLite's julianday() parses this consistently,
	// unlike relying on driver-specific time.Time serialization.
	expiresValue := expires.Format(time.RFC3339Nano)
	if _, err := a.db.ExecContext(r.Context(),
		"INSERT INTO sessions(token_hash,admin_id,expires_at) VALUES(?,?,?)",
		tokenHash, id, expiresValue); err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "无法保存会话"})
		return
	}
	a.setSessionCookie(w, r, raw, expires)
	_ = a.audit(r, req.Username, "auth.login", "success", "admin", fmt.Sprint(id))
	writeJSON(w, http.StatusOK, map[string]any{
		"authenticated": true,
		"username":      req.Username,
		"expires_at":    expires,
	})
}

func (a *authAPI) logout(w http.ResponseWriter, r *http.Request) {
	if c, err := r.Cookie(sessionCookie); err == nil {
		_, _ = a.db.ExecContext(r.Context(), "DELETE FROM sessions WHERE token_hash=?", hashToken(c.Value))
	}
	a.clearSessionCookie(w, r)
	writeJSON(w, http.StatusOK, map[string]bool{"authenticated": false})
}

func (a *authAPI) me(w http.ResponseWriter, r *http.Request) {
	username, ok := a.sessionUsername(r)
	if !ok {
		writeJSON(w, http.StatusUnauthorized, map[string]string{"error": "未登录或会话已过期"})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"authenticated": true, "username": username})
}

func (a *authAPI) requireSession(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		actor, ok := a.sessionUsername(r)
		if !ok {
			writeJSON(w, http.StatusUnauthorized, map[string]string{"error": "未登录或会话已过期"})
			return
		}
		if r.Method == http.MethodGet || r.Method == http.MethodHead || r.Method == http.MethodOptions {
			next.ServeHTTP(w, r)
			return
		}
		recorder := &auditResponseWriter{ResponseWriter: w, status: http.StatusOK}
		next.ServeHTTP(recorder, r)
		result := "success"
		if recorder.status >= http.StatusBadRequest {
			result = "failure"
		}
		resourceType, resourceID := auditResource(r)
		// Audit failures must not turn a completed management operation into an
		// apparent failure; the event is best-effort and never includes request secrets.
		_ = a.audit(r, actor, "http."+strings.ToLower(r.Method)+" "+r.URL.Path, result, resourceType, resourceID)
	})
}

type auditResponseWriter struct {
	http.ResponseWriter
	status int
	wroteHeader bool
}

func (w *auditResponseWriter) WriteHeader(status int) {
	if w.wroteHeader { return }
	w.status = status
	w.wroteHeader = true
	w.ResponseWriter.WriteHeader(status)
}

func (w *auditResponseWriter) Write(body []byte) (int, error) {
	if !w.wroteHeader { w.WriteHeader(http.StatusOK) }
	return w.ResponseWriter.Write(body)
}

func auditResource(r *http.Request) (string, string) {
	parts := strings.Split(strings.Trim(r.URL.Path, "/"), "/")
	resourceType := "admin"
	if len(parts) >= 3 && parts[0] == "api" && parts[1] == "v1" {
		resourceType = parts[2]
	}
	resourceID := strings.TrimSpace(r.PathValue("id"))
	if resourceID == "" { resourceID = resourceType }
	return resourceType, resourceID
}

func (a *authAPI) sessionUsername(r *http.Request) (string, bool) {
	c, err := r.Cookie(sessionCookie)
	if err != nil || c.Value == "" {
		return "", false
	}
	var username string
	err = a.db.QueryRowContext(r.Context(), `
		SELECT admins.username
		FROM sessions
		JOIN admins ON admins.id=sessions.admin_id
		WHERE sessions.token_hash=? AND julianday(sessions.expires_at)>julianday('now')`,
		hashToken(c.Value)).Scan(&username)
	return username, err == nil
}

func (a *authAPI) locked(ctx context.Context, ip string) (bool, error) {
	var count int
	var until string
	err := a.db.QueryRowContext(ctx, "SELECT failure_count, window_until FROM login_failures WHERE ip=?", ip).Scan(&count, &until)
	if err == sql.ErrNoRows { return false, nil }
	if err != nil { return false, err }
	var active int
	err = a.db.QueryRowContext(ctx, "SELECT CASE WHEN ? >= 5 AND julianday(?) > julianday('now') THEN 1 ELSE 0 END", count, until).Scan(&active)
	return active == 1, err
}

func (a *authAPI) recordFailure(ctx context.Context, ip string) error {
	if _, err := a.db.ExecContext(ctx, "DELETE FROM login_failures WHERE julianday(window_until) <= julianday('now')"); err != nil { return err }
	_, err := a.db.ExecContext(ctx, `
		INSERT INTO login_failures(ip, failure_count, window_until)
		VALUES(?, 1, datetime('now', '+15 minutes'))
		ON CONFLICT(ip) DO UPDATE SET
		failure_count = CASE WHEN julianday(login_failures.window_until) <= julianday('now') THEN 1 ELSE login_failures.failure_count + 1 END,
		window_until = CASE WHEN julianday(login_failures.window_until) <= julianday('now') THEN datetime('now', '+15 minutes') ELSE login_failures.window_until END
	`, ip)
	return err
}

func (a *authAPI) clearFailures(ctx context.Context, ip string) error {
	_, err := a.db.ExecContext(ctx, "DELETE FROM login_failures WHERE ip=?", ip)
	return err
}

func (a *authAPI) audit(r *http.Request, actor, action, result, resourceType, resourceID string) error {
	_, err := a.db.ExecContext(r.Context(), `INSERT INTO audit_logs(actor, action, ip, result, resource_type, resource_id) VALUES(?,?,?,?,?,?)`, actor, action, a.clientIP(r), result, resourceType, resourceID)
	return err
}

func decodeJSON(w http.ResponseWriter, r *http.Request, dst any) bool {
	return decodeJSONWithLimit(w, r, dst, 16*1024)
}

func decodeJSONWithLimit(w http.ResponseWriter, r *http.Request, dst any, limit int64) bool {
	r.Body = http.MaxBytesReader(w, r.Body, limit)
	defer r.Body.Close()
	dec := json.NewDecoder(r.Body)
	dec.DisallowUnknownFields()
	if err := dec.Decode(dst); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "请求数据格式无效"})
		return false
	}
	var extra any
	if err := dec.Decode(&extra); err != io.EOF {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "请求数据包含多余内容"})
		return false
	}
	return true
}

func newToken() (string, string, error) {
	b := make([]byte, 32)
	if _, err := rand.Read(b); err != nil {
		return "", "", err
	}
	raw := hex.EncodeToString(b)
	return raw, hashToken(raw), nil
}

func hashToken(raw string) string {
	sum := sha256.Sum256([]byte(raw))
	return hex.EncodeToString(sum[:])
}

func (a *authAPI) setSessionCookie(w http.ResponseWriter, r *http.Request, token string, expires time.Time) {
	http.SetCookie(w, &http.Cookie{
		Name: sessionCookie, Value: token, Path: "/", HttpOnly: true,
		Secure: a.isSecure(r), SameSite: http.SameSiteLaxMode,
		Expires: expires, MaxAge: int(time.Until(expires).Seconds()),
	})
}

func (a *authAPI) clearSessionCookie(w http.ResponseWriter, r *http.Request) {
	http.SetCookie(w, &http.Cookie{
		Name: sessionCookie, Value: "", Path: "/", HttpOnly: true,
		Secure: a.isSecure(r), SameSite: http.SameSiteLaxMode, MaxAge: -1,
	})
}

func trustedProxyPrefixesFromEnv() []netip.Prefix {
	raw := strings.TrimSpace(os.Getenv("SINGBOX_MANAGER_TRUSTED_PROXIES"))
	if raw == "" { return nil }
	var prefixes []netip.Prefix
	for _, item := range strings.Split(raw, ",") {
		item = strings.TrimSpace(item)
		if item == "" { continue }
		prefix, err := netip.ParsePrefix(item)
		if err != nil {
			if address, addressErr := netip.ParseAddr(item); addressErr == nil {
				prefix = netip.PrefixFrom(address, address.BitLen())
			} else {
				log.Printf("WARNING: ignoring invalid trusted proxy entry %q", item)
				continue
			}
		}
		prefixes = append(prefixes, prefix.Masked())
	}
	return prefixes
}

func (a *authAPI) isTrustedProxy(address netip.Addr) bool {
	address = address.Unmap()
	for _, prefix := range a.trustedProxies {
		if prefix.Contains(address) { return true }
	}
	return false
}

func (a *authAPI) clientIP(r *http.Request) string {
	remote, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil { return r.RemoteAddr }
	peer, err := netip.ParseAddr(remote)
	if err != nil { return remote }
	peer = peer.Unmap()
	if !a.isTrustedProxy(peer) { return peer.String() }
	forwarded := strings.Split(r.Header.Get("X-Forwarded-For"), ",")
	if len(forwarded) == 0 || len(forwarded) > 16 { return peer.String() }
	chain := make([]netip.Addr, 0, len(forwarded))
	for _, item := range forwarded {
		address, parseErr := netip.ParseAddr(strings.TrimSpace(item))
		if parseErr != nil { return peer.String() }
		chain = append(chain, address.Unmap())
	}
	for i := len(chain)-1; i >= 0; i-- {
		if !a.isTrustedProxy(chain[i]) { return chain[i].String() }
	}
	return chain[0].String()
}

func (a *authAPI) isSecure(r *http.Request) bool {
	if r.TLS != nil { return true }
	remote, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil { return false }
	peer, err := netip.ParseAddr(remote)
	return err == nil && a.isTrustedProxy(peer) && strings.EqualFold(r.Header.Get("X-Forwarded-Proto"), "https")
}
