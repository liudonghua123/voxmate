// Package hub tracks live device connections and routes push messages.
package hub

import (
	"encoding/json"
	"errors"
	"sync"
	"sync/atomic"
	"time"

	"github.com/gorilla/websocket"
)

// Session is one live device WebSocket connection.
type Session struct {
	ID         string
	DeviceID   uint
	TenantID   uint
	MAC        string
	Conn       *websocket.Conn
	Connected  time.Time
	LastActive time.Time

	// Listening marks the device as streaming mic audio (server discards
	// downstream audio during it, mirroring xiaozhi behaviour).
	Listening bool

	// DeviceTools are the MCP tools the firmware reported for this session.
	DeviceTools []Tool

	mu       sync.Mutex
	features map[string]bool            // OTA protocol.features, hello fallback
	pending  map[any]chan json.RawMessage // rpc id -> response channel
}

// Tool is an MCP tool descriptor (device- or cloud-side).
type Tool struct {
	Name        string          `json:"name"`
	Description string          `json:"description,omitempty"`
	InputSchema json.RawMessage `json:"inputSchema,omitempty"`
}

type Hub struct {
	mu       sync.RWMutex
	sessions map[string]*Session // session id
	byDevice map[uint]*Session   // device id -> active session
}

func New() *Hub {
	return &Hub{sessions: map[string]*Session{}, byDevice: map[uint]*Session{}}
}

func (h *Hub) Add(s *Session) {
	h.mu.Lock()
	defer h.mu.Unlock()
	if old, ok := h.byDevice[s.DeviceID]; ok {
		old.FailPending()
		_ = old.Conn.Close()
		delete(h.sessions, old.ID)
	}
	h.sessions[s.ID] = s
	h.byDevice[s.DeviceID] = s
}

func (h *Hub) Remove(s *Session) {
	h.mu.Lock()
	defer h.mu.Unlock()
	delete(h.sessions, s.ID)
	if h.byDevice[s.DeviceID] == s {
		delete(h.byDevice, s.DeviceID)
	}
	s.FailPending()
}

// DisconnectDevice closes the active session of a deleted device so it
// cannot keep serving requests after removal from the database.
func (h *Hub) DisconnectDevice(deviceID uint) {
	h.mu.Lock()
	s, ok := h.byDevice[deviceID]
	if ok {
		delete(h.byDevice, deviceID)
		delete(h.sessions, s.ID)
	}
	h.mu.Unlock()
	if ok {
		s.FailPending()
		_ = s.Conn.Close()
	}
}

func (h *Hub) ByDevice(deviceID uint) *Session {
	h.mu.RLock()
	defer h.mu.RUnlock()
	return h.byDevice[deviceID]
}

func (h *Hub) ByTenant(tenantID uint) []*Session {
	h.mu.RLock()
	defer h.mu.RUnlock()
	var out []*Session
	for _, s := range h.sessions {
		if s.TenantID == tenantID {
			out = append(out, s)
		}
	}
	return out
}

func (h *Hub) OnlineCount(tenantID uint) int {
	return len(h.ByTenant(tenantID))
}

var ErrOffline = errors.New("device offline")

// SendJSON pushes a JSON control message to one device.
func (h *Hub) SendJSON(deviceID uint, msg any) error {
	s := h.ByDevice(deviceID)
	if s == nil {
		return ErrOffline
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	s.LastActive = time.Now()
	return s.Conn.WriteJSON(msg)
}

// SendAudio pushes a binary Opus frame to one device.
func (h *Hub) SendAudio(deviceID uint, frame []byte) error {
	s := h.ByDevice(deviceID)
	if s == nil {
		return ErrOffline
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	s.LastActive = time.Now()
	return s.Conn.WriteMessage(websocket.BinaryMessage, frame)
}

// BroadcastJSON sends a JSON message to every online device of a tenant.
func (h *Hub) BroadcastJSON(tenantID uint, msg any) int {
	n := 0
	for _, s := range h.ByTenant(tenantID) {
		s.mu.Lock()
		if err := s.Conn.WriteJSON(msg); err == nil {
			n++
		}
		s.mu.Unlock()
	}
	return n
}

// Touch records inbound activity under the session lock.
func (s *Session) Touch() {
	s.mu.Lock()
	s.LastActive = time.Now()
	s.mu.Unlock()
}

// SetListening updates the mic-streaming flag safely across goroutines.
func (s *Session) SetListening(v bool) {
	s.mu.Lock()
	s.Listening = v
	s.mu.Unlock()
}

// SetFeatures stores the capability map reported in the OTA request. It is
// used when a firmware omits features from its conversation hello.
func (s *Session) SetFeatures(f map[string]bool) {
	s.mu.Lock()
	s.features = f
	s.mu.Unlock()
}

// FeaturesSnapshot returns a copy of the stored capability map.
func (s *Session) FeaturesSnapshot() map[string]bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := make(map[string]bool, len(s.features))
	for k, v := range s.features {
		out[k] = v
	}
	return out
}

// SetDeviceTools stores the tool descriptors reported by the firmware.
func (s *Session) SetDeviceTools(tools []Tool) {
	s.mu.Lock()
	s.DeviceTools = tools
	s.mu.Unlock()
}

// DeviceToolsSnapshot returns a copy of the reported tool descriptors.
func (s *Session) DeviceToolsSnapshot() []Tool {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := make([]Tool, len(s.DeviceTools))
	copy(out, s.DeviceTools)
	return out
}

// RegisterRPC prepares a waiting channel for an outbound tools/call.
func (s *Session) RegisterRPC(id any) chan json.RawMessage {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.pending == nil {
		s.pending = map[any]chan json.RawMessage{}
	}
	ch := make(chan json.RawMessage, 1)
	s.pending[normalizeID(id)] = ch
	return ch
}

// UnregisterRPC removes a pending call, closing its channel so any waiter
// unblocks immediately instead of leaking until timeout.
func (s *Session) UnregisterRPC(id any) {
	s.mu.Lock()
	defer s.mu.Unlock()
	key := normalizeID(id)
	if ch, ok := s.pending[key]; ok {
		delete(s.pending, key)
		close(ch)
	}
}

// FailPending unblocks all in-flight RPC calls when a session disconnects.
func (s *Session) FailPending() {
	s.mu.Lock()
	defer s.mu.Unlock()
	for key, ch := range s.pending {
		delete(s.pending, key)
		close(ch)
	}
}

// ResolveRPC delivers a device JSON-RPC response to the waiting caller.
func (s *Session) ResolveRPC(raw json.RawMessage) {
	var head struct {
		ID any `json:"id"`
	}
	_ = json.Unmarshal(raw, &head)
	s.mu.Lock()
	defer s.mu.Unlock()
	key := normalizeID(head.ID)
	if ch, ok := s.pending[key]; ok {
		delete(s.pending, key)
		select {
		case ch <- raw:
		default:
		}
	}
}

// normalizeID maps JSON-RPC ids (numbers decode to float64) to a stable key.
func normalizeID(id any) any {
	switch v := id.(type) {
	case float64:
		return v
	case json.Number:
		if f, err := v.Float64(); err == nil {
			return f
		}
	}
	return id
}

// rpcSeq is a process-wide monotonic counter for JSON-RPC ids. Combined
// with the session's start timestamp it guarantees uniqueness even for
// back-to-back calls within the same millisecond.
var rpcSeq uint64

// NextRPCID returns a unique rpc id for this session.
func (s *Session) NextRPCID() any {
	return float64(time.Now().UnixMilli())*1000 + float64(atomic.AddUint64(&rpcSeq, 1)%1000)
}
