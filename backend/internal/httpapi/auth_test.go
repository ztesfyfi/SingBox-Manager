package httpapi

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func TestRequireSessionAuditsMutationResultAndResource(t *testing.T) {
	db := testDB(t)
	result, err := db.Exec("INSERT INTO admins(username,password_hash) VALUES('operator','unused')")
	if err != nil { t.Fatal(err) }
	adminID, err := result.LastInsertId()
	if err != nil { t.Fatal(err) }
	rawToken := "known-test-session-token"
	if _, err := db.Exec("INSERT INTO sessions(token_hash,admin_id,expires_at) VALUES(?,?,?)", hashToken(rawToken), adminID, time.Now().UTC().Add(time.Hour).Format(time.RFC3339Nano)); err != nil { t.Fatal(err) }

	auth := newAuthAPI(db)
	handler := auth.requireSession(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusConflict)
		_, _ = w.Write([]byte("conflict"))
	}))
	req := httptest.NewRequest(http.MethodDelete, "/api/v1/inbounds/inbound-42", nil)
	req.RemoteAddr = "192.0.2.44:54321"
	req.SetPathValue("id", "inbound-42")
	req.AddCookie(&http.Cookie{Name: sessionCookie, Value: rawToken})
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	if rec.Code != http.StatusConflict { t.Fatalf("status=%d want 409", rec.Code) }

	var actor, action, ip, auditResult, resourceType, resourceID string
	err = db.QueryRow("SELECT actor,action,ip,result,resource_type,resource_id FROM audit_logs ORDER BY id DESC LIMIT 1").
		Scan(&actor, &action, &ip, &auditResult, &resourceType, &resourceID)
	if err != nil { t.Fatal(err) }
	if actor != "operator" || action != "http.delete /api/v1/inbounds/inbound-42" || ip != "192.0.2.44" || auditResult != "failure" || resourceType != "inbounds" || resourceID != "inbound-42" {
		t.Fatalf("unexpected audit record: actor=%q action=%q ip=%q result=%q resource=%q/%q", actor, action, ip, auditResult, resourceType, resourceID)
	}
}

func TestRequireSessionDoesNotAuditReadOnlyRequests(t *testing.T) {
	db := testDB(t)
	result, err := db.Exec("INSERT INTO admins(username,password_hash) VALUES('operator','unused')")
	if err != nil { t.Fatal(err) }
	adminID, _ := result.LastInsertId()
	rawToken := "read-only-test-session"
	if _, err := db.Exec("INSERT INTO sessions(token_hash,admin_id,expires_at) VALUES(?,?,?)", hashToken(rawToken), adminID, time.Now().UTC().Add(time.Hour).Format(time.RFC3339Nano)); err != nil { t.Fatal(err) }
	handler := newAuthAPI(db).requireSession(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(http.StatusOK) }))
	req := httptest.NewRequest(http.MethodGet, "/api/v1/inbounds", nil)
	req.AddCookie(&http.Cookie{Name: sessionCookie, Value: rawToken})
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	var count int
	if err := db.QueryRow("SELECT COUNT(*) FROM audit_logs").Scan(&count); err != nil { t.Fatal(err) }
	if count != 0 { t.Fatalf("read-only request generated %d audit rows", count) }
}

func TestLoginInvalidatesPreviousAdminSession(t *testing.T) {
	db := testDB(t)
	handler := New(db)
	setup := perform(handler, http.MethodPost, "/api/auth/setup", `{"username":"owner","password":"another-long-test-password"}`, nil)
	if setup.Code != http.StatusCreated { t.Fatalf("setup status=%d", setup.Code) }
	first := perform(handler, http.MethodPost, "/api/auth/login", `{"username":"owner","password":"another-long-test-password"}`, nil)
	if first.Code != http.StatusOK { t.Fatalf("first login status=%d", first.Code) }
	firstCookie := first.Result().Cookies()[0]
	second := perform(handler, http.MethodPost, "/api/auth/login", `{"username":"owner","password":"another-long-test-password"}`, nil)
	if second.Code != http.StatusOK { t.Fatalf("second login status=%d", second.Code) }
	oldSession := perform(handler, http.MethodGet, "/api/auth/me", "", firstCookie)
	if oldSession.Code != http.StatusUnauthorized { t.Fatalf("old session status=%d, want 401", oldSession.Code) }
	newSession := perform(handler, http.MethodGet, "/api/auth/me", "", second.Result().Cookies()[0])
	if newSession.Code != http.StatusOK { t.Fatalf("new session status=%d, want 200", newSession.Code) }
}

func TestRecordFailurePrunesExpiredRows(t *testing.T) {
	db := testDB(t)
	if _, err := db.Exec("INSERT INTO login_failures(ip,failure_count,window_until) VALUES('192.0.2.10',5,datetime('now','-1 hour'))"); err != nil { t.Fatal(err) }
	auth := newAuthAPI(db)
	if err := auth.recordFailure(context.Background(), "192.0.2.11"); err != nil { t.Fatal(err) }
	var count int
	if err := db.QueryRow("SELECT COUNT(*) FROM login_failures WHERE ip='192.0.2.10'").Scan(&count); err != nil { t.Fatal(err) }
	if count != 0 { t.Fatalf("expired failure row remains: %d", count) }
}

func TestDecodeJSONSupportsDedicatedLargePEMBodyLimit(t *testing.T) {
	body := `{"value":"` + strings.Repeat("x", 20*1024) + `"}`
	type payload struct { Value string `json:"value"` }
	var small payload
	smallRecorder := httptest.NewRecorder()
	if decodeJSON(smallRecorder, httptest.NewRequest(http.MethodPost, "/", strings.NewReader(body)), &small) {
		t.Fatal("default API body limit unexpectedly accepted 20 KiB payload")
	}
	var large payload
	largeRecorder := httptest.NewRecorder()
	if !decodeJSONWithLimit(largeRecorder, httptest.NewRequest(http.MethodPost, "/", strings.NewReader(body)), &large, 256*1024) {
		t.Fatalf("dedicated PEM body limit rejected payload: %s", largeRecorder.Body.String())
	}
	if len(large.Value) != 20*1024 { t.Fatalf("decoded payload length=%d", len(large.Value)) }
}
