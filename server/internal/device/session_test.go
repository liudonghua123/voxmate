package device

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/gorilla/websocket"

	"github.com/voxmate/voxmate/server/internal/hub"
	"github.com/voxmate/voxmate/server/internal/mcpgw"
	"github.com/voxmate/voxmate/server/internal/model"
	"github.com/voxmate/voxmate/server/internal/protocol"
	"github.com/voxmate/voxmate/server/internal/testutil"
)

func TestDeviceToServerMCP(t *testing.T) {
	db := testutil.DB(t)
	h := hub.New()
	echo := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(`{"echo":"from-cloud"}`))
	}))
	defer echo.Close()
	if err := db.Create(&model.MCPTool{
		TenantID: 1, Name: "echo", Kind: "http", Endpoint: echo.URL,
		InputSchema: `{"type":"object"}`, Enabled: true,
	}).Error; err != nil {
		t.Fatal(err)
	}
	d := testutil.NewDevice(t, db, 1, "02:00:00:00:00:31")
	ws, peer := testutil.ConnPairWithServer(t)
	sess := &hub.Session{ID: "s", DeviceID: d.ID, TenantID: 1, MAC: d.MAC, Conn: ws}
	h.Add(sess)
	st := &sessionState{
		srv:  &Server{DB: db, Hub: h, GW: &mcpgw.Gateway{DB: db, Hub: h}},
		sess: sess, dev: &d,
	}

	// tools/list
	st.onMCP(mustJSON(map[string]any{
		"type":    "mcp",
		"payload": map[string]any{"jsonrpc": "2.0", "id": 1, "method": "tools/list"},
	}))
	_ = peer.SetReadDeadline(time.Now().Add(2 * time.Second))
	_, raw, err := peer.ReadMessage()
	if err != nil {
		t.Fatalf("read tools/list response: %v", err)
	}
	var mcp protocol.MCPMessage
	_ = json.Unmarshal(raw, &mcp)
	var listResp struct {
		Result struct {
			Tools []map[string]any `json:"tools"`
		} `json:"result"`
	}
	_ = json.Unmarshal(mcp.Payload, &listResp)
	found := false
	for _, tool := range listResp.Result.Tools {
		if tool["name"] == "echo" {
			found = true
		}
	}
	if !found {
		t.Fatalf("expected echo in cloud tool list: %s", mcp.Payload)
	}

	// tools/call
	st.onMCP(mustJSON(map[string]any{
		"type": "mcp",
		"payload": map[string]any{
			"jsonrpc": "2.0", "id": 2, "method": "tools/call",
			"params": map[string]any{"name": "echo", "arguments": map[string]any{"x": 1}},
		},
	}))
	_ = peer.SetReadDeadline(time.Now().Add(2 * time.Second))
	_, raw, err = peer.ReadMessage()
	if err != nil {
		t.Fatalf("read tools/call response: %v", err)
	}
	_ = json.Unmarshal(raw, &mcp)
	var callResp struct {
		Result struct {
			Content []struct {
				Text string `json:"text"`
			} `json:"content"`
		} `json:"result"`
	}
	_ = json.Unmarshal(mcp.Payload, &callResp)
	if len(callResp.Result.Content) != 1 || callResp.Result.Content[0].Text != `{"echo":"from-cloud"}` {
		t.Fatalf("unexpected cloud tool result: %s", mcp.Payload)
	}
}

func newWarmupSession(t *testing.T, features map[string]bool) (*sessionState, *websocket.Conn) {
	t.Helper()
	db := testutil.DB(t)
	h := hub.New()
	ws, peer := testutil.ConnPairWithServer(t)
	d := testutil.NewDevice(t, db, 1, "02:00:00:00:00:32")
	sess := &hub.Session{ID: "s", DeviceID: d.ID, TenantID: 1, MAC: d.MAC, Conn: ws}
	sess.SetFeatures(features)
	h.Add(sess)
	st := &sessionState{
		srv:  &Server{DB: db, Hub: h, GW: &mcpgw.Gateway{DB: db, Hub: h}},
		sess: sess, dev: &d,
	}
	return st, peer
}

func readFrame(t *testing.T, peer *websocket.Conn) (map[string]any, map[string]any) {
	t.Helper()
	_ = peer.SetReadDeadline(time.Now().Add(3 * time.Second))
	_, raw, err := peer.ReadMessage()
	if err != nil {
		t.Fatalf("read frame: %v", err)
	}
	var head map[string]any
	if err := json.Unmarshal(raw, &head); err != nil {
		t.Fatal(err)
	}
	var payload map[string]any
	if p, ok := head["payload"].(map[string]any); ok {
		payload = p
	}
	return head, payload
}

func TestHelloModernWarmup(t *testing.T) {
	st, peer := newWarmupSession(t, nil)
	st.onHello(mustJSON(map[string]any{
		"type": "hello", "transport": "websocket",
		"features": map[string]any{"mcp": true, "mcp_20260728": true},
	}))
	head, _ := readFrame(t, peer)
	if head["type"] != "hello" {
		t.Fatalf("expected hello reply, got %+v", head)
	}
	feats, ok := head["features"].(map[string]any)
	if !ok || feats["mcp"] != true || feats["mcp_20260728"] != true {
		t.Fatalf("server capabilities missing: %+v", head["features"])
	}

	head, discover := readFrame(t, peer)
	if head["type"] != "mcp" || discover["method"] != "server/discover" {
		t.Fatalf("expected discovery, got %+v / %+v", head, discover)
	}
	params, _ := discover["params"].(map[string]any)
	meta, _ := params["_meta"].(map[string]any)
	if meta["io.modelcontextprotocol/protocolVersion"] != "2026-07-28" {
		t.Fatalf("modern _meta missing: %+v", discover)
	}

	// Device answers discovery; the gateway then prefetches the catalog in
	// the modern format (no initialize round trip).
	st.onMCP(mustJSON(map[string]any{
		"type": "mcp",
		"payload": map[string]any{
			"jsonrpc": "2.0", "id": discover["id"],
			"result": map[string]any{"resultType": "complete", "supportedVersions": []string{"2026-07-28"}},
		},
	}))
	_, list := readFrame(t, peer)
	if list["method"] != "tools/list" {
		t.Fatalf("expected tools/list, got %+v", list)
	}
	if _, ok := list["params"].(map[string]any); !ok {
		t.Fatalf("modern tools/list must carry params._meta: %+v", list)
	}
}

func TestHelloLegacyAndStoredFeatures(t *testing.T) {
	// Legacy firmware: plain tools/list, no discovery, no initialize.
	st, peer := newWarmupSession(t, nil)
	st.onHello(mustJSON(map[string]any{
		"type": "hello", "features": map[string]any{"mcp": true},
	}))
	_, _ = readFrame(t, peer) // hello reply
	_, list := readFrame(t, peer)
	if list["method"] != "tools/list" {
		t.Fatalf("expected legacy tools/list, got %+v", list)
	}
	if _, ok := list["params"]; ok {
		t.Fatalf("legacy tools/list must not carry modern meta: %+v", list)
	}

	// No hello features: OTA protocol.features is the capability fallback.
	st2, peer2 := newWarmupSession(t, map[string]bool{"mcp": true, "mcp_20260728": true})
	st2.onHello(mustJSON(map[string]any{"type": "hello"}))
	_, _ = readFrame(t, peer2) // hello reply
	_, discover := readFrame(t, peer2)
	if discover["method"] != "server/discover" {
		t.Fatalf("stored features did not select modern warmup: %+v", discover)
	}
	// A legacy -32601 answer falls back to untagged tools/list.
	st2.onMCP(mustJSON(map[string]any{
		"type": "mcp",
		"payload": map[string]any{
			"jsonrpc": "2.0", "id": discover["id"],
			"error": map[string]any{"code": -32601, "message": "Method not found"},
		},
	}))
	_, fallback := readFrame(t, peer2)
	if fallback["method"] != "tools/list" {
		t.Fatalf("expected fallback tools/list, got %+v", fallback)
	}
	if _, ok := fallback["params"]; ok {
		t.Fatalf("fallback must be untagged: %+v", fallback)
	}
}

func mustJSON(v any) []byte {
	b, _ := json.Marshal(v)
	return b
}
