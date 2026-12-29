package mcpgw

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/gorilla/websocket"

	"github.com/voxmate/voxmate/server/internal/hub"
	"github.com/voxmate/voxmate/server/internal/model"
	"github.com/voxmate/voxmate/server/internal/protocol"
	"github.com/voxmate/voxmate/server/internal/testutil"
)

func init() { gin.SetMode(gin.TestMode) }

func rpcCall(t *testing.T, handler gin.HandlerFunc, key string, body map[string]any) (int, map[string]any) {
	t.Helper()
	b, _ := json.Marshal(body)
	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = httptest.NewRequest(http.MethodPost, "/mcp", bytes.NewReader(b))
	c.Request.Header.Set("Content-Type", "application/json")
	if key != "" {
		c.Request.Header.Set("X-API-Key", key)
	}
	handler(c)
	var out map[string]any
	_ = json.Unmarshal(w.Body.Bytes(), &out)
	return w.Code, out
}

func setupGateway(t *testing.T) (*Gateway, gin.HandlerFunc, *hub.Session, *websocket.Conn, model.Device, model.Device) {
	t.Helper()
	db := testutil.DB(t)
	h := hub.New()
	gw := &Gateway{DB: db, Hub: h}
	other := testutil.NewTenant(t, db, "other", "vxm_other2_key")
	d1 := testutil.NewDevice(t, db, 1, "02:00:00:00:00:01")
	d2 := testutil.NewDevice(t, db, other.ID, "02:00:00:00:00:02")

	echoSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"echo":"ok"}`))
	}))
	t.Cleanup(echoSrv.Close)
	if err := db.Create(&model.MCPTool{
		TenantID: 1, Name: "echo", Kind: "http", Endpoint: echoSrv.URL,
		InputSchema: `{"type":"object"}`, Enabled: true,
	}).Error; err != nil {
		t.Fatal(err)
	}
	if err := db.Create(&model.MCPTool{
		TenantID: other.ID, Name: "secret_tool", Kind: "builtin", Enabled: true,
	}).Error; err != nil {
		t.Fatal(err)
	}

	ws1, peer1 := testutil.ConnPairWithServer(t)
	ws2 := testutil.ConnPair(t)
	s1 := &hub.Session{ID: "s1", DeviceID: d1.ID, TenantID: 1, MAC: d1.MAC, Conn: ws1}
	s1.SetDeviceTools([]hub.Tool{{Name: "self.get_status", InputSchema: json.RawMessage(`{"type":"object"}`)}})
	h.Add(s1)
	h.Add(&hub.Session{ID: "s2", DeviceID: d2.ID, TenantID: other.ID, MAC: d2.MAC, Conn: ws2})
	handler := gw.HTTPHandler(func(key string) (uint, error) {
		var tn model.Tenant
		if err := db.Where("api_key = ?", key).First(&tn).Error; err != nil {
			return 0, err
		}
		return tn.ID, nil
	})
	return gw, handler, s1, peer1, d1, d2
}

func TestHTTPHandlerInitializeAndList(t *testing.T) {
	_, handler, _, _, _, _ := setupGateway(t)
	if code, _ := rpcCall(t, handler, "", map[string]any{"jsonrpc": "2.0", "id": 1, "method": "tools/list"}); code != 401 {
		t.Fatalf("missing API key must be 401, got %d", code)
	}
	code, resp := rpcCall(t, handler, "vxm_qingyou_demo_key", map[string]any{
		"jsonrpc": "2.0", "id": 1, "method": "initialize",
	})
	if code != 200 || resp["error"] != nil {
		t.Fatalf("initialize failed: %d %+v", code, resp)
	}
	code, resp = rpcCall(t, handler, "vxm_qingyou_demo_key", map[string]any{
		"jsonrpc": "2.0", "id": 2, "method": "tools/list",
	})
	if code != 200 || resp["error"] != nil {
		t.Fatalf("tools/list failed: %d %+v", code, resp)
	}
	result := resp["result"].(map[string]any)
	tools := result["tools"].([]any)
	names := map[string]bool{}
	for _, raw := range tools {
		names[raw.(map[string]any)["name"].(string)] = true
	}
	if !names["echo"] || !names["device[02:00:00:00:00:01].self.get_status"] {
		t.Fatalf("missing expected tools: %+v", names)
	}
	if names["secret_tool"] || names["device[02:00:00:00:00:02].self.get_status"] {
		t.Fatalf("leaked other tenant tools: %+v", names)
	}
}

func TestHTTPHandlerCloudAndDeviceToolCall(t *testing.T) {
	_, handler, s1, peer1, _, d2 := setupGateway(t)
	key := "vxm_qingyou_demo_key"

	code, resp := rpcCall(t, handler, key, map[string]any{
		"jsonrpc": "2.0", "id": 10, "method": "tools/call",
		"params": map[string]any{"name": "echo", "arguments": map[string]any{"a": 1}},
	})
	if code != 200 || resp["error"] != nil {
		t.Fatalf("cloud tool call failed: %d %+v", code, resp)
	}

	// Cross-tenant device tool must not be routable.
	code, resp = rpcCall(t, handler, key, map[string]any{
		"jsonrpc": "2.0", "id": 11, "method": "tools/call",
		"params": map[string]any{"name": "device[" + d2.MAC + "].self.get_status", "arguments": map[string]any{}},
	})
	if code != 200 || resp["error"] == nil {
		t.Fatalf("cross-tenant device tool call must fail: %d %+v", code, resp)
	}

	// Undeclared device tool must be rejected before hitting the wire.
	code, resp = rpcCall(t, handler, key, map[string]any{
		"jsonrpc": "2.0", "id": 12, "method": "tools/call",
		"params": map[string]any{"name": "device[02:00:00:00:00:01].self.reboot", "arguments": map[string]any{}},
	})
	if code != 200 || resp["error"] == nil {
		t.Fatalf("unknown device tool must fail: %d %+v", code, resp)
	}

	// Valid device tool: emulate the firmware's JSON-RPC reply.
	done := make(chan map[string]any, 1)
	go func() {
		c, r := rpcCall(t, handler, key, map[string]any{
			"jsonrpc": "2.0", "id": 13, "method": "tools/call",
			"params": map[string]any{"name": "device[02:00:00:00:00:01].self.get_status", "arguments": map[string]any{}},
		})
		done <- map[string]any{"code": float64(c), "resp": r}
	}()
	_ = peer1.SetReadDeadline(time.Now().Add(2 * time.Second))
	_, data, err := peer1.ReadMessage()
	if err != nil {
		t.Fatalf("device did not receive tools/call: %v", err)
	}
	var mcp protocol.MCPMessage
	_ = json.Unmarshal(data, &mcp)
	var req struct {
		ID any `json:"id"`
	}
	_ = json.Unmarshal(mcp.Payload, &req)
	reply, _ := json.Marshal(map[string]any{
		"jsonrpc": "2.0", "id": req.ID,
		"result": map[string]any{"content": []map[string]any{{"type": "text", "text": "ok"}}},
	})
	s1.ResolveRPC(reply)
	out := <-done
	if out["code"].(float64) != 200 || out["resp"].(map[string]any)["error"] != nil {
		t.Fatalf("valid device tool call failed: %+v", out)
	}
}

func TestCloudToolBuiltinTenantIsolation(t *testing.T) {
	gw, _, _, _, _, d2 := setupGateway(t)
	if _, err := gw.CallCloudTool(t.Context(), 1, "device.say",
		json.RawMessage(`{"device_id":`+itoa(d2.ID)+`,"text":"leak"}`)); err == nil {
		t.Fatal("builtin device.say must reject another tenant's device")
	}
	if _, err := gw.CallCloudTool(t.Context(), 1, "device.say",
		json.RawMessage(`{"device_id":1}`)); err == nil {
		t.Fatal("device.say requires text")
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
