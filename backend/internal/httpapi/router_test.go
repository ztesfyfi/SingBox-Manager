package httpapi

import (
	"database/sql"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/ztesfyfi/SingBox-Manager/backend/internal/store"
)

func testDB(t *testing.T) *sql.DB {
	t.Helper()
	db, err := store.Open(t.TempDir()+"/test.db")
	if err != nil { t.Fatal(err) }
	t.Cleanup(func(){ db.Close() })
	return db
}

func TestHealth(t *testing.T) {
	handler := New(testDB(t))
	req := httptest.NewRequest(http.MethodGet, "/api/health", nil)
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK { t.Fatalf("status = %d, want %d", rec.Code, http.StatusOK) }
	if got := rec.Header().Get("X-Content-Type-Options"); got != "nosniff" {
		t.Fatalf("security header = %q, want nosniff", got)
	}
}

func TestSystemInfoRequiresLogin(t *testing.T) {
	handler := New(testDB(t))
	req := httptest.NewRequest(http.MethodGet, "/api/v1/system/info", nil)
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	if rec.Code != http.StatusUnauthorized { t.Fatalf("status = %d, want %d", rec.Code, http.StatusUnauthorized) }
}

func TestFirstRunSetup(t *testing.T) {
	handler := New(testDB(t))
	req := httptest.NewRequest(http.MethodPost, "/api/auth/setup", strings.NewReader(`{"username":"admin","password":"a-very-long-test-password"}`))
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	if rec.Code != http.StatusCreated { t.Fatalf("setup status = %d, body=%s", rec.Code, rec.Body.String()) }

	req = httptest.NewRequest(http.MethodPost, "/api/auth/setup", strings.NewReader(`{"username":"other","password":"a-very-long-test-password"}`))
	req.Header.Set("Content-Type", "application/json")
	rec = httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	if rec.Code != http.StatusConflict { t.Fatalf("second setup status = %d, want conflict", rec.Code) }
}

func TestSetupLoginAndSession(t *testing.T) {
	handler := New(testDB(t))
	setup := httptest.NewRequest(http.MethodPost, "/api/auth/setup", strings.NewReader(`{"username":"owner","password":"another-long-test-password"}`))
	setup.Header.Set("Content-Type", "application/json")
	setupRec := httptest.NewRecorder()
	handler.ServeHTTP(setupRec, setup)
	if setupRec.Code != http.StatusCreated { t.Fatalf("setup status = %d, body=%s", setupRec.Code, setupRec.Body.String()) }

	login := httptest.NewRequest(http.MethodPost, "/api/auth/login", strings.NewReader(`{"username":"owner","password":"another-long-test-password"}`))
	login.Header.Set("Content-Type", "application/json")
	loginRec := httptest.NewRecorder()
	handler.ServeHTTP(loginRec, login)
	if loginRec.Code != http.StatusOK { t.Fatalf("login status = %d, body=%s", loginRec.Code, loginRec.Body.String()) }
	cookies := loginRec.Result().Cookies()
	if len(cookies) == 0 { t.Fatal("login did not set a session cookie") }

	me := httptest.NewRequest(http.MethodGet, "/api/auth/me", nil)
	me.AddCookie(cookies[0])
	meRec := httptest.NewRecorder()
	handler.ServeHTTP(meRec, me)
	if meRec.Code != http.StatusOK { t.Fatalf("session status = %d, body=%s", meRec.Code, meRec.Body.String()) }
}
