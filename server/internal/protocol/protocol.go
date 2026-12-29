// Package protocol defines the wire messages of the VoxMate device protocol.
// It is wire-compatible with the XiaoZhi AI WebSocket protocol v1
// (docs.xiaozhi.me), so stock xiaozhi-esp32 firmware can connect directly.
package protocol

import "encoding/json"

// ---------- hello ----------

type AudioParams struct {
	Format        string `json:"format"`         // opus
	SampleRate    int    `json:"sample_rate"`    // 16000 up / 24000 down
	Channels      int    `json:"channels"`       // 1
	FrameDuration int    `json:"frame_duration"` // ms
}

type Hello struct {
	Type        string         `json:"type"` // hello
	Version     int            `json:"version,omitempty"`
	Transport   string         `json:"transport"` // websocket
	SessionID   string         `json:"session_id,omitempty"`
	Features    map[string]any `json:"features,omitempty"`
	AudioParams *AudioParams   `json:"audio_params,omitempty"`
}

// ServerFeatures advertises the MCP revisions VoxMate's gateway supports.
// Upstream firmware keeps features.mcp true and uses mcp_20260728 to signal
// the modern (initialize-free) revision; OTA protocol.features and hello
// share that same capability source (upstream docs/mcp-protocol.md §1).
func ServerFeatures() map[string]any {
	return map[string]any{"mcp": true, "mcp_20260728": true}
}

// ModernMeta is the params._meta block required by modern MCP requests.
func ModernMeta() map[string]any {
	return map[string]any{
		"io.modelcontextprotocol/protocolVersion":   "2026-07-28",
		"io.modelcontextprotocol/clientCapabilities": map[string]any{},
		"io.modelcontextprotocol/clientInfo":         map[string]any{"name": "voxmate", "version": "2.6.1"},
	}
}

// ---------- listen ----------

type Listen struct {
	Type      string `json:"type"`  // listen
	SessionID string `json:"session_id,omitempty"`
	State     string `json:"state"`           // start / stop / detect
	Mode      string `json:"mode,omitempty"`  // auto / manual / realtime
	Text      string `json:"text,omitempty"`  // wake word text for detect
}

// ---------- abort ----------

type Abort struct {
	Type      string `json:"type"` // abort
	SessionID string `json:"session_id,omitempty"`
	Reason    string `json:"reason"` // wake_word_detected / ...
}

// ---------- stt / llm / tts ----------

type STT struct {
	Type      string `json:"type"` // stt
	SessionID string `json:"session_id,omitempty"`
	Text      string `json:"text"`
}

type LLMEmotion struct {
	Type      string `json:"type"` // llm
	SessionID string `json:"session_id,omitempty"`
	Emotion   string `json:"emotion"`
	Text      string `json:"text,omitempty"`
}

type TTS struct {
	Type      string `json:"type"` // tts
	SessionID string `json:"session_id,omitempty"`
	State     string `json:"state"` // start / stop / sentence_start
	Text      string `json:"text,omitempty"`
}

// ---------- mcp (JSON-RPC payload) ----------

type MCPMessage struct {
	Type      string          `json:"type"` // mcp
	SessionID string          `json:"session_id,omitempty"`
	Payload   json.RawMessage `json:"payload"`
}

type RPCRequest struct {
	JSONRPC string          `json:"jsonrpc"`
	ID      any             `json:"id,omitempty"`
	Method  string          `json:"method"`
	Params  json.RawMessage `json:"params,omitempty"`
}

type RPCResponse struct {
	JSONRPC string `json:"jsonrpc"`
	ID      any    `json:"id"`
	Result  any    `json:"result,omitempty"`
	Error   any    `json:"error,omitempty"`
}

// ---------- server push messages ----------

type Alert struct {
	Type      string `json:"type"` // alert
	SessionID string `json:"session_id,omitempty"`
	Status    string `json:"status"`
	Message   string `json:"message"`
	Emotion   string `json:"emotion,omitempty"`
}

type System struct {
	Type      string `json:"type"` // system
	SessionID string `json:"session_id,omitempty"`
	Command   string `json:"command"` // reboot / ...
}

type Custom struct {
	Type      string         `json:"type"` // custom
	SessionID string         `json:"session_id,omitempty"`
	Payload   map[string]any `json:"payload"`
}

// Notify: async voice notification (extension, like xiaozhi notify docs).
type Notify struct {
	Type      string `json:"type"` // notify
	SessionID string `json:"session_id,omitempty"`
	State     string `json:"state"` // start / stop / sentence_start
	Text      string `json:"text,omitempty"`
}

// TypeOf extracts the "type" field of an inbound JSON message.
func TypeOf(data []byte) string {
	var head struct {
		Type string `json:"type"`
	}
	_ = json.Unmarshal(data, &head)
	return head.Type
}
