package httpapi

import (
	"database/sql"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/ztesfyfi/SingBox-Manager/backend/internal/store"
)

func testDB(t *testing.T) *sql.DB {
	t.Helper()
	db, err := store.Open(t.TempDir() + "/test.db")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })
	return db
}

func perform(handler http.Handler, method, path, body string, cookie *http.Cookie) *httptest.ResponseRecorder {
	req := httptest.NewRequest(method, path, strings.NewReader(body))
	if body != "" {
		req.Header.Set("Content-Type", "application/json")
	}
	if cookie != nil {
		req.AddCookie(cookie)
	}
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	return rec
}

func TestHealth(t *testing.T) {
	handler := New(testDB(t))
	rec := perform(handler, http.MethodGet, "/api/health", "", nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want %d", rec.Code, http.StatusOK)
	}
	if got := rec.Header().Get("X-Content-Type-Options"); got != "nosniff" {
		t.Fatalf("security header = %q, want nosniff", got)
	}
}

func TestSystemInfoRequiresLogin(t *testing.T) {
	handler := New(testDB(t))
	rec := perform(handler, http.MethodGet, "/api/v1/system/info", "", nil)
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("status = %d, want %d", rec.Code, http.StatusUnauthorized)
	}
}

func TestFirstRunSetup(t *testing.T) {
	handler := New(testDB(t))
	rec := perform(handler, http.MethodPost, "/api/auth/setup",
		`{"username":"admin","password":"a-very-long-test-password"}`, nil)
	if rec.Code != http.StatusCreated {
		t.Fatalf("setup status = %d, body=%s", rec.Code, rec.Body.String())
	}
	rec = perform(handler, http.MethodPost, "/api/auth/setup",
		`{"username":"other","password":"a-very-long-test-password"}`, nil)
	if rec.Code != http.StatusConflict {
		t.Fatalf("second setup status = %d, want conflict", rec.Code)
	}
}

func TestSetupLoginSessionAndLogout(t *testing.T) {
	handler := New(testDB(t))
	setup := perform(handler, http.MethodPost, "/api/auth/setup",
		`{"username":"owner","password":"another-long-test-password"}`, nil)
	if setup.Code != http.StatusCreated {
		t.Fatalf("setup status = %d, body=%s", setup.Code, setup.Body.String())
	}

	login := perform(handler, http.MethodPost, "/api/auth/login",
		`{"username":"owner","password":"another-long-test-password"}`, nil)
	if login.Code != http.StatusOK {
		t.Fatalf("login status = %d, body=%s", login.Code, login.Body.String())
	}
	cookies := login.Result().Cookies()
	if len(cookies) != 1 || cookies[0].Name != sessionCookie {
		t.Fatalf("expected one %s cookie, got %#v", sessionCookie, cookies)
	}
	if !cookies[0].HttpOnly || cookies[0].SameSite != http.SameSiteLaxMode {
		t.Fatalf("session cookie security attributes missing: %#v", cookies[0])
	}

	me := perform(handler, http.MethodGet, "/api/auth/me", "", cookies[0])
	if me.Code != http.StatusOK {
		t.Fatalf("session status = %d, body=%s", me.Code, me.Body.String())
	}

	logout := perform(handler, http.MethodPost, "/api/auth/logout", "", cookies[0])
	if logout.Code != http.StatusOK {
		t.Fatalf("logout status = %d, body=%s", logout.Code, logout.Body.String())
	}
	me = perform(handler, http.MethodGet, "/api/auth/me", "", cookies[0])
	if me.Code != http.StatusUnauthorized {
		t.Fatalf("session after logout = %d, want 401", me.Code)
	}
}

func TestLoginRateLimit(t *testing.T) {
	handler := New(testDB(t))
	for i := 0; i < 5; i++ {
		rec := perform(handler, http.MethodPost, "/api/auth/login",
			`{"username":"nobody","password":"wrong-password"}`, nil)
		if rec.Code != http.StatusUnauthorized {
			t.Fatalf("attempt %d status = %d, want 401", i+1, rec.Code)
		}
	}
	rec := perform(handler, http.MethodPost, "/api/auth/login",
		`{"username":"nobody","password":"wrong-password"}`, nil)
	if rec.Code != http.StatusTooManyRequests {
		t.Fatalf("sixth attempt status = %d, want 429", rec.Code)
	}
	if rec.Header().Get("Retry-After") != "900" {
		t.Fatalf("Retry-After = %q, want 900", rec.Header().Get("Retry-After"))
	}
}

func TestExpiredSessionRejected(t *testing.T) {
	db := testDB(t)
	handler := New(db)
	setup := perform(handler, http.MethodPost, "/api/auth/setup",
		`{"username":"owner","password":"another-long-test-password"}`, nil)
	if setup.Code != http.StatusCreated {
		t.Fatalf("setup status = %d", setup.Code)
	}
	var adminID int64
	if err := db.QueryRow("SELECT id FROM admins WHERE username='owner'").Scan(&adminID); err != nil {
		t.Fatal(err)
	}
	raw := strings.Repeat("a", 64)
	_, err := db.Exec("INSERT INTO sessions(token_hash,admin_id,expires_at) VALUES(?,?,?)",
		hashToken(raw), adminID, time.Now().UTC().Add(-time.Hour).Format(time.RFC3339Nano))
	if err != nil {
		t.Fatal(err)
	}
	cookie := &http.Cookie{Name: sessionCookie, Value: raw}
	rec := perform(handler, http.MethodGet, "/api/auth/me", "", cookie)
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("expired session status = %d, want 401", rec.Code)
	}
}
