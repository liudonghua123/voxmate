package device

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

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
		"type": "mcp",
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

func mustJSON(v any) []byte {
	b, _ := json.Marshal(v)
	return b
}
