// Package device implements the device-facing WebSocket endpoint.
// Wire-compatible with the XiaoZhi AI WebSocket protocol v1.
package device

import (
	"context"
	"encoding/json"
	"log"
	"net/http"
	"strings"
	"sync"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"github.com/gorilla/websocket"
	"gorm.io/gorm"

	"github.com/voxmate/voxmate/server/internal/config"
	"github.com/voxmate/voxmate/server/internal/hub"
	"github.com/voxmate/voxmate/server/internal/llm"
	"github.com/voxmate/voxmate/server/internal/mcpgw"
	"github.com/voxmate/voxmate/server/internal/model"
	"github.com/voxmate/voxmate/server/internal/protocol"
)

var upgrader = websocket.Upgrader{
	ReadBufferSize:  8192,
	WriteBufferSize: 8192,
	CheckOrigin:     func(r *http.Request) bool { return true },
}

type Server struct {
	Cfg *config.Config
	DB  *gorm.DB
	Hub *hub.Hub
	GW  *mcpgw.Gateway
	LLM llm.LLM
	ASR llm.ASR
	TTS llm.TTS
}

// HandleWS upgrades and runs one device session until disconnect.
// Expected headers: Authorization: Bearer <token>, Device-Id, Client-Id,
// Protocol-Version (optional).
func (s *Server) HandleWS(c *gin.Context) {
	mac := c.GetHeader("Device-Id")
	clientID := c.GetHeader("Client-Id")
	token := strings.TrimPrefix(c.GetHeader("Authorization"), "Bearer ")
	if mac == "" || clientID == "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "missing Device-Id/Client-Id"})
		return
	}
	var dev model.Device
	if err := s.DB.Where("client_id = ?", clientID).First(&dev).Error; err != nil {
		c.JSON(http.StatusUnauthorized, gin.H{"error": "unknown device"})
		return
	}
	if dev.MAC != mac {
		c.JSON(http.StatusUnauthorized, gin.H{"error": "device id mismatch"})
		return
	}
	// Simple shared-token check; per-device tokens are issued at OTA time.
	if s.Cfg.DeviceToken != "" && token != s.Cfg.DeviceToken {
		c.JSON(http.StatusUnauthorized, gin.H{"error": "bad token"})
		return
	}
	if !dev.Activated {
		c.JSON(http.StatusForbidden, gin.H{"error": "device not activated"})
		return
	}

	conn, err := upgrader.Upgrade(c.Writer, c.Request, nil)
	if err != nil {
		return
	}
	sess := &hub.Session{
		ID: uuid.NewString(), DeviceID: dev.ID, TenantID: dev.TenantID,
		MAC: mac, Conn: conn, Connected: time.Now(), LastActive: time.Now(),
	}
	sess.SetFeatures(storedFeatures(dev.Features))
	s.Hub.Add(sess)
	log.Printf("device online: %s (%s) tenant=%d", dev.Name, mac, dev.TenantID)
	now := time.Now()
	s.DB.Model(&dev).Updates(map[string]any{"last_seen_at": &now, "last_session": sess.ID})

	defer func() {
		s.Hub.Remove(sess)
		_ = conn.Close()
		log.Printf("device offline: %s", mac)
	}()

	// Per-session utterance buffer and lifecycle.
	st := &sessionState{srv: s, sess: sess, dev: &dev}

	for {
		msgType, data, err := conn.ReadMessage()
		if err != nil {
			return
		}
		sess.Touch()
		if msgType == websocket.BinaryMessage {
			st.onAudio(data)
			continue
		}
		st.onText(data)
	}
}

type sessionState struct {
	srv   *Server
	sess  *hub.Session
	dev   *model.Device
	mu    sync.Mutex
	audio      [][]byte // buffered opus frames of current utterance
	listening  bool
	manualText string // text carried by listen.detect/start (manual/wake mode)
	abortCtx   context.CancelFunc
}

func (st *sessionState) onAudio(frame []byte) {
	st.mu.Lock()
	if st.listening {
		st.audio = append(st.audio, frame)
	}
	st.mu.Unlock()
}

func (st *sessionState) onText(data []byte) {
	switch protocol.TypeOf(data) {
	case "hello":
		st.onHello(data)
	case "listen":
		st.onListen(data)
	case "abort":
		st.onAbort(data)
	case "mcp":
		st.onMCP(data)
	default:
		log.Printf("unhandled device message: %s", string(data))
	}
}

func (st *sessionState) onHello(data []byte) {
	var h protocol.Hello
	_ = json.Unmarshal(data, &h)
	features := helloFeatures(h.Features)
	if len(features) == 0 {
		// Older clients / thin simulators may omit hello features; the OTA
		// request carries the same capability map for upstream firmware.
		features = st.sess.FeaturesSnapshot()
	}
	// Advertise our own MCP revisions in the hello reply.
	reply := protocol.Hello{
		Type: "hello", Transport: "websocket", SessionID: st.sess.ID,
		Features:    protocol.ServerFeatures(),
		AudioParams: &protocol.AudioParams{Format: "opus", SampleRate: 24000, Channels: 1, FrameDuration: 60},
	}
	st.send(reply)
	if !features["mcp"] && !features["mcp_20260728"] {
		return
	}
	if features["mcp_20260728"] {
		// Modern revision: no initialize; discovery selects the format and
		// every request carries params._meta (upstream mcp-protocol.md §2-3).
		go st.warmupModern()
		return
	}
	// Legacy path: VoxMate's catalog prefetch is a plain tools/list, which
	// existing clients (devclient, simulator) already answer.
	st.askToolsList(false)
}

func helloFeatures(raw map[string]any) map[string]bool {
	out := map[string]bool{}
	for k, v := range raw {
		if b, ok := v.(bool); ok {
			out[k] = b
		}
	}
	return out
}

// storedFeatures decodes the capability map persisted from the OTA request.
func storedFeatures(raw string) map[string]bool {
	var out map[string]bool
	if raw != "" {
		_ = json.Unmarshal([]byte(raw), &out)
	}
	return out
}

// warmupModern performs the bounded connection-time discovery round trip,
// then prefetches the tool catalog in the selected format. A legacy device
// answers -32601 and we fall back to the untagged tools/list request.
func (st *sessionState) warmupModern() {
	id := st.sess.NextRPCID()
	ch := st.sess.RegisterRPC(id)
	defer st.sess.UnregisterRPC(id)
	payload, _ := json.Marshal(map[string]any{
		"jsonrpc": "2.0", "id": id, "method": "server/discover",
		"params": map[string]any{"_meta": protocol.ModernMeta()},
	})
	st.send(protocol.MCPMessage{Type: "mcp", SessionID: st.sess.ID, Payload: payload})
	select {
	case raw := <-ch:
		if raw == nil || rpcErrorCode(raw) == -32601 {
			st.askToolsList(false)
			return
		}
		st.askToolsList(true)
	case <-time.After(1500 * time.Millisecond):
		// Discovery timed out: do not block voice, prefetch conservatively.
		st.askToolsList(false)
	}
}

func rpcErrorCode(raw []byte) int {
	var head struct {
		Error struct {
			Code int `json:"code"`
		} `json:"error"`
	}
	_ = json.Unmarshal(raw, &head)
	return head.Error.Code
}

func (st *sessionState) onListen(data []byte) {
	var l protocol.Listen
	_ = json.Unmarshal(data, &l)
	switch l.State {
	case "start", "detect":
		st.mu.Lock()
		st.listening = true
		st.audio = nil
		if l.Text != "" {
			st.manualText = l.Text
		}
		st.mu.Unlock()
		st.sess.SetListening(true)
		if l.State == "detect" {
			log.Printf("wake word detected on %s: %s", st.sess.MAC, l.Text)
		}
	case "stop":
		st.mu.Lock()
		st.listening = false
		frames := st.audio
		st.audio = nil
		st.mu.Unlock()
		st.sess.SetListening(false)
		go st.handleUtterance(frames)
	}
}

func (st *sessionState) onAbort(data []byte) {
	var a protocol.Abort
	_ = json.Unmarshal(data, &a)
	st.mu.Lock()
	if st.abortCtx != nil {
		st.abortCtx()
		st.abortCtx = nil
	}
	st.mu.Unlock()
}

func (st *sessionState) onMCP(data []byte) {
	var m protocol.MCPMessage
	_ = json.Unmarshal(data, &m)
	var head struct {
		Method string          `json:"method"`
		Result json.RawMessage `json:"result"`
		ID     any             `json:"id"`
	}
	_ = json.Unmarshal(m.Payload, &head)
	if head.Method == "" && head.ID != nil {
		// JSON-RPC response (tools/list result or tools/call result).
		var listResult struct {
			Tools []hub.Tool `json:"tools"`
		}
		if json.Unmarshal(head.Result, &listResult) == nil && listResult.Tools != nil {
			st.sess.SetDeviceTools(listResult.Tools)
			log.Printf("device %s reported %d tools", st.sess.MAC, len(listResult.Tools))
			return
		}
		st.sess.ResolveRPC(m.Payload)
		return
	}
	// Device-initiated request: firmware calling cloud MCP tools.
	st.onDeviceMCPRequest(m.Payload, head.Method, head.ID)
}

func (st *sessionState) onDeviceMCPRequest(payload []byte, method string, id any) {
	reply := func(result any, rpcErr any) {
		out := map[string]any{"jsonrpc": "2.0", "id": id}
		if rpcErr != nil {
			out["error"] = rpcErr
		} else {
			out["result"] = result
		}
		b, _ := json.Marshal(out)
		st.send(protocol.MCPMessage{Type: "mcp", SessionID: st.sess.ID, Payload: b})
	}
	switch method {
	case "tools/list":
		tools, err := st.srv.GW.ListCloudTools(st.sess.TenantID)
		if err != nil {
			reply(nil, map[string]any{"code": -32603, "message": err.Error()})
			return
		}
		list := make([]map[string]any, 0, len(tools))
		for _, t := range tools {
			var schema any
			_ = json.Unmarshal([]byte(t.InputSchema), &schema)
			list = append(list, map[string]any{
				"name": t.Name, "description": t.Description, "inputSchema": schema,
			})
		}
		reply(map[string]any{"tools": list}, nil)
	case "tools/call":
		var envelope struct {
			Params json.RawMessage `json:"params"`
		}
		var p struct {
			Name      string          `json:"name"`
			Arguments json.RawMessage `json:"arguments"`
		}
		if err := json.Unmarshal(payload, &envelope); err != nil ||
			json.Unmarshal(envelope.Params, &p) != nil || p.Name == "" {
			reply(nil, map[string]any{"code": -32602, "message": "invalid params"})
			return
		}
		res, err := st.srv.GW.CallCloudTool(context.Background(), st.sess.TenantID, p.Name, p.Arguments)
		if err != nil {
			reply(nil, map[string]any{"code": -32601, "message": err.Error()})
			return
		}
		reply(res, nil)
	default:
		log.Printf("device->server mcp: %s", string(payload))
	}
}

func (st *sessionState) askToolsList(modern bool) {
	id := st.sess.NextRPCID()
	req := map[string]any{"jsonrpc": "2.0", "id": id, "method": "tools/list"}
	if modern {
		req["params"] = map[string]any{"_meta": protocol.ModernMeta()}
	}
	payload, _ := json.Marshal(req)
	st.send(protocol.MCPMessage{Type: "mcp", SessionID: st.sess.ID, Payload: payload})
}

// handleUtterance runs the ASR -> LLM -> TTS pipeline for one utterance.
func (st *sessionState) handleUtterance(frames [][]byte) {
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	st.mu.Lock()
	st.abortCtx = cancel
	st.mu.Unlock()
	defer cancel()

	// --- ASR ---
	text := ""
	if st.srv.ASR != nil {
		t, err := st.srv.ASR.Transcribe(ctx, frames, st.lang())
		if err == nil {
			text = strings.TrimSpace(t)
		}
	}
	// Manual / wake-word text carried in listen.start/detect lets simulators
	// and text-mode devices drive the pipeline without an external ASR.
	st.mu.Lock()
	manual := st.manualText
	st.manualText = ""
	st.mu.Unlock()
	if text == "" && manual != "" {
		text = strings.TrimSpace(manual)
	}
	if text == "" {
		text = "(未识别到语音，离线演示)"
	}
	st.send(protocol.STT{Type: "stt", SessionID: st.sess.ID, Text: text})
	st.saveMsg("user", text)

	// --- LLM ---
	messages := st.buildMessages(text)
	st.send(protocol.TTS{Type: "tts", SessionID: st.sess.ID, State: "start"})

	var sentence strings.Builder
	flush := func(final bool) {
		line := strings.TrimSpace(sentence.String())
		if line == "" {
			return
		}
		st.send(protocol.TTS{Type: "tts", SessionID: st.sess.ID, State: "sentence_start", Text: line})
		if st.srv.TTS != nil {
			if audio, err := st.srv.TTS.Synthesize(ctx, st.voice(), line, st.lang()); err == nil && len(audio) > 0 {
				_ = st.srv.Hub.SendAudio(st.dev.ID, audio)
			}
		}
		sentence.Reset()
	}

	reply, err := st.srv.LLM.ChatStream(ctx, st.llmModel(), messages, func(tok string) {
		sentence.WriteString(tok)
		if strings.ContainsAny(tok, "。！？.!?\n") {
			flush(false)
		}
	})
	if err != nil {
		log.Printf("llm error: %v", err)
	}
	flush(true)
	st.send(protocol.TTS{Type: "tts", SessionID: st.sess.ID, State: "stop"})
	if reply != "" {
		st.saveMsg("assistant", reply)
	}
}

func (st *sessionState) buildMessages(userText string) []llm.Message {
	prompt := "You are VoxMate, a concise voice assistant."
	if st.dev.AgentID != nil {
		var agent model.Agent
		if err := st.srv.DB.First(&agent, *st.dev.AgentID).Error; err == nil && agent.SystemPrompt != "" {
			prompt = agent.SystemPrompt
		}
	}
	msgs := []llm.Message{{Role: "system", Content: prompt}}
	// short-term memory: last 10 turns
	var hist []model.Conversation
	st.srv.DB.Where("device_id = ?", st.dev.ID).Order("id desc").Limit(10).Find(&hist)
	for i := len(hist) - 1; i >= 0; i-- {
		msgs = append(msgs, llm.Message{Role: hist[i].Role, Content: hist[i].Content})
	}
	msgs = append(msgs, llm.Message{Role: "user", Content: userText})
	return msgs
}

func (st *sessionState) saveMsg(role, content string) {
	st.srv.DB.Create(&model.Conversation{
		TenantID: st.sess.TenantID, DeviceID: st.dev.ID,
		SessionID: st.sess.ID, Role: role, Content: content,
	})
}

func (st *sessionState) lang() string {
	if st.dev.AgentID != nil {
		var agent model.Agent
		if err := st.srv.DB.First(&agent, *st.dev.AgentID).Error; err == nil && agent.Language != "" {
			return agent.Language
		}
	}
	return "zh-CN"
}

func (st *sessionState) voice() string {
	if st.dev.AgentID != nil {
		var agent model.Agent
		if err := st.srv.DB.First(&agent, *st.dev.AgentID).Error; err == nil && agent.Voice != "" {
			return agent.Voice
		}
	}
	return "alloy"
}

func (st *sessionState) llmModel() string {
	if st.dev.AgentID != nil {
		var agent model.Agent
		if err := st.srv.DB.First(&agent, *st.dev.AgentID).Error; err == nil && agent.LLMModel != "" {
			return agent.LLMModel
		}
	}
	return ""
}

func (st *sessionState) send(v any) {
	_ = st.srv.Hub.SendJSON(st.dev.ID, v)
}
