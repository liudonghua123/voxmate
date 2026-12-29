// Package mcpgw is the MCP gateway. It aggregates device-side tools (reported
// by firmware during the session) with tenant cloud tools from the database,
// and exposes them two ways:
//
//  1. Inbound:  devices answer tools/call JSON-RPC frames routed over the
//     device WebSocket (type "mcp").
//  2. Outbound: external agents call the streamable-HTTP MCP endpoint
//     /mcp (JSON-RPC: initialize / tools/list / tools/call).
package mcpgw

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"

	"github.com/voxmate/voxmate/server/internal/hub"
	"github.com/voxmate/voxmate/server/internal/model"
	"github.com/voxmate/voxmate/server/internal/protocol"
)

type Gateway struct {
	DB  *gorm.DB
	Hub *hub.Hub
}

type toolCallParams struct {
	Name      string          `json:"name"`
	Arguments json.RawMessage `json:"arguments"`
}

const deviceCallTimeout = 15 * time.Second

// CallDeviceTool routes a tools/call to a live device and waits for the
// JSON-RPC response (mirrors xiaozhi cloud-side MCP behaviour).
func (g *Gateway) CallDeviceTool(ctx context.Context, deviceID uint, name string, args json.RawMessage) (any, error) {
	s := g.Hub.ByDevice(deviceID)
	if s == nil {
		return nil, hub.ErrOffline
	}
	// Only tools the firmware actually advertised may be invoked.
	if g.FindDeviceTool(s, name) == nil {
		return nil, fmt.Errorf("unknown device tool %q", name)
	}
	id := s.NextRPCID()
	ch := s.RegisterRPC(id)
	defer s.UnregisterRPC(id)

	params, _ := json.Marshal(toolCallParams{Name: name, Arguments: args})
	req := protocol.RPCRequest{JSONRPC: "2.0", ID: id, Method: "tools/call", Params: params}
	if err := g.Hub.SendJSON(deviceID, protocol.MCPMessage{Type: "mcp", SessionID: s.ID, Payload: mustJSON(req)}); err != nil {
		return nil, err
	}
	ctx, cancel := context.WithTimeout(ctx, deviceCallTimeout)
	defer cancel()
	select {
	case raw, ok := <-ch:
		if !ok {
			return nil, hub.ErrOffline
		}
		var resp protocol.RPCResponse
		if err := json.Unmarshal(raw, &resp); err != nil {
			return nil, err
		}
		if resp.Error != nil {
			return nil, fmt.Errorf("device tool error: %v", resp.Error)
		}
		return resp.Result, nil
	case <-ctx.Done():
		return nil, ctx.Err()
	}
}

// DeviceTool returns one session's reported tool by name.
func (g *Gateway) FindDeviceTool(s *hub.Session, name string) *hub.Tool {
	for _, t := range s.DeviceToolsSnapshot() {
		if t.Name == name {
			return &t
		}
	}
	return nil
}

// ListCloudTools loads enabled cloud tools of a tenant.
func (g *Gateway) ListCloudTools(tenantID uint) ([]model.MCPTool, error) {
	var tools []model.MCPTool
	err := g.DB.Where("tenant_id = ? AND enabled", tenantID).Find(&tools).Error
	return tools, err
}

// CallCloudTool executes a cloud-side tool (builtin or HTTP proxy).
func (g *Gateway) CallCloudTool(ctx context.Context, tenantID uint, name string, args json.RawMessage) (any, error) {
	var tool model.MCPTool
	if err := g.DB.Where("tenant_id = ? AND name = ? AND enabled", tenantID, name).First(&tool).Error; err != nil {
		return nil, fmt.Errorf("unknown cloud tool %q", name)
	}
	switch tool.Kind {
	case "builtin":
		return g.callBuiltin(tenantID, name, args)
	case "http":
		return g.callHTTP(ctx, &tool, args)
	}
	return nil, fmt.Errorf("unsupported tool kind %q", tool.Kind)
}

type builtinArgs struct {
	DeviceID uint   `json:"device_id"`
	Text     string `json:"text"`
	Message  string `json:"message"`
}

func (g *Gateway) callBuiltin(tenantID uint, name string, raw json.RawMessage) (any, error) {
	var a builtinArgs
	_ = json.Unmarshal(raw, &a)
	switch name {
	case "device.say":
		text := a.Text
		if text == "" {
			text = a.Message
		}
		if a.DeviceID == 0 || text == "" {
			return nil, fmt.Errorf("device_id and text required")
		}
		var dev model.Device
		if err := g.DB.Where("id = ? AND tenant_id = ?", a.DeviceID, tenantID).First(&dev).Error; err != nil {
			return nil, err
		}
		// notify/start + sentence text; a full deployment would run TTS here
		// and stream Opus frames via hub.SendAudio.
		sid := ""
		if s := g.Hub.ByDevice(dev.ID); s != nil {
			sid = s.ID
		}
		_ = g.Hub.SendJSON(dev.ID, protocol.Notify{Type: "notify", SessionID: sid, State: "start"})
		_ = g.Hub.SendJSON(dev.ID, protocol.Notify{Type: "notify", SessionID: sid, State: "sentence_start", Text: text})
		_ = g.Hub.SendJSON(dev.ID, protocol.Notify{Type: "notify", SessionID: sid, State: "stop"})
		return map[string]any{"content": []map[string]any{{"type": "text", "text": "ok"}}, "isError": false}, nil
	}
	return nil, fmt.Errorf("unknown builtin tool %q", name)
}

var httpToolClient = &http.Client{Timeout: 10 * time.Second}

func (g *Gateway) callHTTP(ctx context.Context, tool *model.MCPTool, args json.RawMessage) (any, error) {
	method := strings.ToUpper(tool.Method)
	if method == "" {
		method = http.MethodPost
	}
	if !strings.HasPrefix(tool.Endpoint, "http://") && !strings.HasPrefix(tool.Endpoint, "https://") {
		return nil, fmt.Errorf("invalid tool endpoint scheme")
	}
	req, err := http.NewRequestWithContext(ctx, method, tool.Endpoint, bytes.NewReader(args))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", "application/json")
	if tool.Headers != "" {
		var hdrs map[string]string
		if json.Unmarshal([]byte(tool.Headers), &hdrs) == nil {
			for k, v := range hdrs {
				req.Header.Set(k, v)
			}
		}
	}
	resp, err := httpToolClient.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	return map[string]any{
		"content": []map[string]any{{"type": "text", "text": string(body)}},
		"isError": resp.StatusCode >= 400,
	}, nil
}

// ---------- Outbound MCP streamable-HTTP endpoint ----------

type rpcIn struct {
	JSONRPC string          `json:"jsonrpc"`
	ID      any             `json:"id,omitempty"`
	Method  string          `json:"method"`
	Params  json.RawMessage `json:"params,omitempty"`
}

// HTTPHandler serves POST /mcp with JSON-RPC (MCP streamable HTTP, single
// endpoint flavour). Auth: X-API-Key or ?key= mapped to a tenant.
func (g *Gateway) HTTPHandler(tenantFromAPIKey func(string) (uint, error)) gin.HandlerFunc {
	return func(c *gin.Context) {
		key := c.GetHeader("X-API-Key")
		if key == "" {
			key = c.Query("key")
		}
		tenantID, err := tenantFromAPIKey(key)
		if err != nil {
			c.JSON(http.StatusUnauthorized, gin.H{"error": "invalid api key"})
			return
		}
		var in rpcIn
		if err := c.ShouldBindJSON(&in); err != nil {
			c.JSON(http.StatusBadRequest, rpcError(in.ID, -32700, "parse error"))
			return
		}
		switch in.Method {
		case "initialize":
			c.JSON(http.StatusOK, rpcResult(in.ID, map[string]any{
				"protocolVersion": "2025-03-26",
				"serverInfo":      map[string]any{"name": "voxmate-mcp", "version": "1.0.0"},
				"capabilities":    map[string]any{"tools": map[string]any{}},
			}))
		case "notifications/initialized":
			c.Status(http.StatusAccepted)
		case "tools/list":
			tools, _ := g.ListCloudTools(tenantID)
			list := make([]map[string]any, 0, len(tools))
			for _, t := range tools {
				var schema any
				_ = json.Unmarshal([]byte(t.InputSchema), &schema)
				list = append(list, map[string]any{
					"name": t.Name, "description": t.Description, "inputSchema": schema,
				})
			}
			// Also expose online devices' tools, namespaced by device mac.
			for _, s := range g.Hub.ByTenant(tenantID) {
				for _, dt := range s.DeviceToolsSnapshot() {
					var schema any
					_ = json.Unmarshal(dt.InputSchema, &schema)
					list = append(list, map[string]any{
						"name":        fmt.Sprintf("device[%s].%s", s.MAC, dt.Name),
						"description": dt.Description,
						"inputSchema": schema,
					})
				}
			}
			c.JSON(http.StatusOK, rpcResult(in.ID, map[string]any{"tools": list}))
		case "tools/call":
			var p toolCallParams
			if err := json.Unmarshal(in.Params, &p); err != nil {
				c.JSON(http.StatusBadRequest, rpcError(in.ID, -32602, "invalid params"))
				return
			}
			// device[mac].tool routes to the device; otherwise cloud tool.
			if strings.HasPrefix(p.Name, "device[") {
				mac, toolName := parseDeviceToolName(p.Name)
				var dev model.Device
				if err := g.DB.Where("tenant_id = ? AND mac = ?", tenantID, mac).First(&dev).Error; err != nil {
					c.JSON(http.StatusOK, rpcError(in.ID, -32602, "device not found"))
					return
				}
				res, err := g.CallDeviceTool(c.Request.Context(), dev.ID, toolName, p.Arguments)
				if err != nil {
					c.JSON(http.StatusOK, rpcError(in.ID, -32000, err.Error()))
					return
				}
				c.JSON(http.StatusOK, rpcResult(in.ID, res))
				return
			}
			res, err := g.CallCloudTool(c.Request.Context(), tenantID, p.Name, p.Arguments)
			if err != nil {
				c.JSON(http.StatusOK, rpcError(in.ID, -32601, err.Error()))
				return
			}
			c.JSON(http.StatusOK, rpcResult(in.ID, res))
		default:
			c.JSON(http.StatusOK, rpcError(in.ID, -32601, "method not found"))
		}
	}
}

func parseDeviceToolName(name string) (mac, tool string) {
	rest := strings.TrimPrefix(name, "device[")
	if i := strings.Index(rest, "]."); i >= 0 {
		return rest[:i], rest[i+2:]
	}
	return "", name
}

func rpcResult(id any, result any) gin.H {
	return gin.H{"jsonrpc": "2.0", "id": id, "result": result}
}

func rpcError(id any, code int, msg string) gin.H {
	return gin.H{"jsonrpc": "2.0", "id": id, "error": gin.H{"code": code, "message": msg}}
}

func mustJSON(v any) json.RawMessage {
	b, _ := json.Marshal(v)
	return b
}
