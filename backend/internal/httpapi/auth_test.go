package httpapi

import (
	"net/http"
	"net/http/httptest"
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
