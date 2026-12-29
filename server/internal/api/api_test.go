package api

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/gin-gonic/gin"

	"github.com/voxmate/voxmate/server/internal/auth"
	"github.com/voxmate/voxmate/server/internal/config"
	"github.com/voxmate/voxmate/server/internal/hub"
	"github.com/voxmate/voxmate/server/internal/mcpgw"
	"github.com/voxmate/voxmate/server/internal/model"
	"github.com/voxmate/voxmate/server/internal/ota"
	"github.com/voxmate/voxmate/server/internal/push"
	"github.com/voxmate/voxmate/server/internal/simulator"
	"github.com/voxmate/voxmate/server/internal/testutil"
)

func init() { gin.SetMode(gin.TestMode) }

func testAPI(t *testing.T) (*gin.Engine, uint, uint) {
	t.Helper()
	db := testutil.DB(t)
	cfg := &config.Config{JWTSecret: "test-secret", JWTExpireHour: 1, BaseURL: "http://localhost:8080"}
	h := hub.New()
	other := testutil.NewTenant(t, db, "other", "vxm_other_api_key")
	agent := model.Agent{TenantID: other.ID, Name: "other-agent", SystemPrompt: "secret"}
	if err := db.Create(&agent).Error; err != nil {
		t.Fatal(err)
	}
	testutil.NewDevice(t, db, 1, "02:00:00:00:00:01")
	testutil.NewDevice(t, db, other.ID, "02:00:00:00:00:02")
	a := &API{
		Cfg: cfg, DB: db, Hub: h,
		GW:   &mcpgw.Gateway{DB: db, Hub: h},
		Push: &push.Service{DB: db, Hub: h},
		OTA:  &ota.Handler{Cfg: cfg, DB: db},
		Sim:  simulator.NewManager(db, &ota.Handler{Cfg: cfg, DB: db}, cfg.BaseURL),
	}
	r := gin.New()
	a.Routes(r)
	return r, other.ID, agent.ID
}

func doJSON(t *testing.T, r *gin.Engine, method, path, token string, body any) (int, map[string]any) {
	t.Helper()
	var buf bytes.Buffer
	if body != nil {
		_ = json.NewEncoder(&buf).Encode(body)
	}
	w := httptest.NewRecorder()
	req := httptest.NewRequest(method, path, &buf)
	req.Header.Set("Content-Type", "application/json")
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	r.ServeHTTP(w, req)
	var out map[string]any
	_ = json.Unmarshal(w.Body.Bytes(), &out)
	return w.Code, out
}

func tokenFor(t *testing.T, secret string, tenantID uint) string {
	t.Helper()
	tok, err := auth.Issue(secret, tenantID, tenantID, "owner", 1)
	if err != nil {
		t.Fatal(err)
	}
	return tok
}

func TestLoginAndTenantIsolation(t *testing.T) {
	r, otherID, otherAgentID := testAPI(t)
	tok1 := tokenFor(t, "test-secret", 1)
	tok2 := tokenFor(t, "test-secret", otherID)

	if code, _ := doJSON(t, r, http.MethodPost, "/api/v1/auth/login", "",
		map[string]any{"email": "ops@qingyou.dev", "password": "wrong"}); code != 401 {
		t.Fatalf("bad password must be 401, got %d", code)
	}
	if code, resp := doJSON(t, r, http.MethodPost, "/api/v1/auth/login", "",
		map[string]any{"email": "ops@qingyou.dev", "password": "admin123"}); code != 200 || resp["token"] == nil {
		t.Fatalf("login failed: %d %+v", code, resp)
	}

	code, resp := doJSON(t, r, http.MethodGet, "/api/v1/tenants", tok1, nil)
	if code != 200 {
		t.Fatalf("listTenants: %d", code)
	}
	_ = resp
	w := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/api/v1/tenants", nil)
	req.Header.Set("Authorization", "Bearer "+tok1)
	r.ServeHTTP(w, req)
	var tenants []model.Tenant
	_ = json.Unmarshal(w.Body.Bytes(), &tenants)
	if len(tenants) != 1 || tenants[0].ID != 1 {
		t.Fatalf("tenant list leaked other tenants: %+v", tenants)
	}

	if code, _ := doJSON(t, r, http.MethodPost, "/api/v1/tenants/"+itoa(otherID)+"/rotate-key", tok1, nil); code != 403 {
		t.Fatalf("cross-tenant rotate-key must be 403, got %d", code)
	}
	if code, _ := doJSON(t, r, http.MethodPut, "/api/v1/devices/1", tok2,
		map[string]any{"name": "hijack", "agent_id": otherAgentID}); code != 404 {
		t.Fatalf("cross-tenant device update must be 404, got %d", code)
	}
}

func TestCreateTenantAndValidation(t *testing.T) {
	r, _, _ := testAPI(t)
	tok1 := tokenFor(t, "test-secret", 1)

	code, resp := doJSON(t, r, http.MethodPost, "/api/v1/tenants", tok1, map[string]any{
		"name": "新租户", "slug": "newco", "owner_email": "owner@newco.dev",
	})
	if code != 201 || resp["owner_password"] == nil {
		t.Fatalf("createTenant must return generated password once: %d %+v", code, resp)
	}
	password := resp["owner_password"].(string)
	if code, _ := doJSON(t, r, http.MethodPost, "/api/v1/auth/login", "",
		map[string]any{"email": "owner@newco.dev", "password": password}); code != 200 {
		t.Fatalf("generated owner password cannot login: %d", code)
	}
	if code, _ := doJSON(t, r, http.MethodPost, "/api/v1/tenants", tok1, map[string]any{
		"name": "弱密码", "slug": "weak", "owner_email": "w@weak.dev", "owner_password": "short",
	}); code != 400 {
		t.Fatalf("short owner_password must be rejected, got %d", code)
	}
	if code, _ := doJSON(t, r, http.MethodPut, "/api/v1/devices/1", tok1,
		map[string]any{"name": "", "agent_id": nil}); code != 400 {
		t.Fatalf("empty device name must be rejected, got %d", code)
	}
	if code, _ := doJSON(t, r, http.MethodPost, "/api/v1/push", tok1, map[string]any{
		"type": "invalid", "payload": "{}",
	}); code != 400 {
		t.Fatalf("invalid push type must be rejected, got %d", code)
	}
	if code, _ := doJSON(t, r, http.MethodPost, "/api/v1/mcp/tools", tok1, map[string]any{
		"name": "", "kind": "http",
	}); code != 400 {
		t.Fatalf("empty tool name must be rejected, got %d", code)
	}
}

func TestSimulatorMissingIDReturns404(t *testing.T) {
	r, _, _ := testAPI(t)
	tok := tokenFor(t, "test-secret", 1)
	if code, _ := doJSON(t, r, http.MethodGet, "/api/v1/simulator/not-there", tok, nil); code != 404 {
		t.Fatalf("unknown simulator id must be 404 (not panic/500), got %d", code)
	}
	if code, _ := doJSON(t, r, http.MethodPost, "/api/v1/simulator/not-there/command", tok,
		map[string]any{"command": "say", "text": "hi"}); code != 400 {
		t.Fatalf("unknown simulator command must be 400, got %d", code)
	}
	if code, _ := doJSON(t, r, http.MethodDelete, "/api/v1/simulator/not-there", tok, nil); code != 404 {
		t.Fatalf("unknown simulator delete must be 404, got %d", code)
	}
}

func itoa(n uint) string {
	if n == 0 {
		return "0"
	}
	var buf [20]byte
	i := len(buf)
	for n > 0 {
		i--
		buf[i] = byte('0' + n%10)
		n /= 10
	}
	return string(buf[i:])
}

func TestDeviceOTAPreviewIsTenantScoped(t *testing.T) {
	r, otherID, _ := testAPI(t)
	tok1 := tokenFor(t, "test-secret", 1)
	tok2 := tokenFor(t, "test-secret", otherID)

	code, resp := doJSON(t, r, http.MethodGet, "/api/v1/devices/1/ota-preview", tok1, nil)
	if code != 200 {
		t.Fatalf("preview: %d %+v", code, resp)
	}
	for _, k := range []string{"board", "current_version", "firmware", "will_upgrade", "inactive_partition_size", "compatible_count", "total_count"} {
		if _, ok := resp[k]; !ok {
			t.Fatalf("preview missing %q: %+v", k, resp)
		}
	}
	if code, _ := doJSON(t, r, http.MethodGet, "/api/v1/devices/1/ota-preview", tok2, nil); code != 404 {
		t.Fatalf("cross-tenant preview must be 404, got %d", code)
	}
	if code, _ := doJSON(t, r, http.MethodGet, "/api/v1/devices/9999/ota-preview", tok1, nil); code != 404 {
		t.Fatalf("unknown device preview must be 404, got %d", code)
	}
}
