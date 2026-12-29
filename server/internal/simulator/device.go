// Package simulator emulates an ESP32 device running XiaoZhi-compatible
// firmware. Unlike a static protocol client, it performs the full boot
// sequence (OTA query -> activation code -> activation poll -> firmware
// check -> WebSocket handshake), keeps stateful hardware peripherals
// (LED / speaker / display / GPIO), and exposes stateful device-side MCP
// tools over the live WebSocket.
package simulator

import (
	"context"
	"crypto/rand"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"sync"
	"time"

	"github.com/google/uuid"
	"github.com/gorilla/websocket"
)

// Event is one line of emulated firmware telemetry.
type Event struct {
	TS      time.Time `json:"ts"`
	Kind    string    `json:"kind"`
	Message string    `json:"message"`
	Data    any       `json:"data,omitempty"`
}

// LEDState models an on-board RGB LED.
type LEDState struct {
	On         bool   `json:"on"`
	Color      string `json:"color"`
	Brightness int    `json:"brightness"`
}

// State is a thread-safe snapshot of the emulated hardware.
type State struct {
	ID             string       `json:"id"`
	Label          string       `json:"label"`
	MAC            string       `json:"mac"`
	ClientID       string       `json:"client_id"`
	Board          string       `json:"board"`
	Firmware       string       `json:"firmware"`
	Phase          string       `json:"phase"`
	ActivationCode string       `json:"activation_code,omitempty"`
	SessionID      string       `json:"session_id,omitempty"`
	LED            LEDState     `json:"led"`
	Volume         int          `json:"volume"`
	Display        string       `json:"display"`
	GPIO           map[int]bool `json:"gpio"`
	SpeakerText    string       `json:"speaker_text"`
	MicActive      bool         `json:"mic_active"`
	FramesIn       int          `json:"frames_in"`
	FramesOut      int          `json:"frames_out"`
	ToolsCalled    int          `json:"tools_called"`
	Pushes         int          `json:"pushes"`
	UptimeSec      int          `json:"uptime_sec"`
	Error          string       `json:"error,omitempty"`
	StartedAt      time.Time    `json:"-"`
}

// Config configures one emulated firmware instance.
type Config struct {
	ID        string
	ServerURL string // e.g. http://localhost:8080
	MAC       string
	ClientID  string
	Board     string
	Firmware  string
	Label     string
	OnEvent   func(Event)
	// BindCode, when set, is called instead of polling /ota/activate.
	// The console uses it to bind the virtual device into the caller's tenant.
	BindCode      func(code string) error
	AutoReconnect bool
}

// Device is a running firmware emulation.
type Device struct {
	cfg Config
	mu  sync.RWMutex
	st  State
	ev  []Event // ring buffer, newest last

	connMu sync.Mutex
	conn   *websocket.Conn

	cancel  context.CancelFunc
	done    chan struct{}
	running bool
}

// New creates a device in the "boot" phase without starting it.
func New(cfg Config) *Device {
	if cfg.ID == "" {
		cfg.ID = uuid.NewString()
	}
	if cfg.ServerURL == "" {
		cfg.ServerURL = "http://localhost:8080"
	}
	if cfg.MAC == "" {
		cfg.MAC = randomMAC()
	}
	if cfg.ClientID == "" {
		cfg.ClientID = uuid.NewString()
	}
	if cfg.Board == "" {
		cfg.Board = "voxmate-sim"
	}
	if cfg.Firmware == "" {
		cfg.Firmware = "1.0.0-sim"
	}
	if cfg.Label == "" {
		cfg.Label = "虚拟设备 " + cfg.MAC[len(cfg.MAC)-5:]
	}
	d := &Device{
		cfg: cfg,
		st: State{
			ID: cfg.ID, Label: cfg.Label, MAC: cfg.MAC, ClientID: cfg.ClientID,
			Board: cfg.Board, Firmware: cfg.Firmware, Phase: "boot",
			LED:    LEDState{On: true, Color: "#84cc16", Brightness: 60},
			Volume: 70, Display: "VoxMate Sim", GPIO: map[int]bool{},
		},
		done: make(chan struct{}),
	}
	return d
}

// Start launches the firmware boot/reconnect loop in a goroutine.
func (d *Device) Start() {
	d.mu.Lock()
	if d.running {
		d.mu.Unlock()
		return
	}
	ctx, cancel := context.WithCancel(context.Background())
	d.running = true
	d.cancel = cancel
	d.done = make(chan struct{})
	done := d.done
	d.mu.Unlock()
	go d.loop(ctx, done)
}

// Stop terminates the emulation and closes its WebSocket.
func (d *Device) Stop() {
	d.mu.Lock()
	if !d.running {
		d.mu.Unlock()
		return
	}
	d.running = false
	cancel, done := d.cancel, d.done
	d.mu.Unlock()
	if cancel != nil {
		cancel()
	}
	d.connMu.Lock()
	if d.conn != nil {
		_ = d.conn.Close()
	}
	d.connMu.Unlock()
	d.setPhase("stopped", "")
	select {
	case <-done:
	case <-time.After(3 * time.Second):
		// Never block shutdown indefinitely on a stuck network call.
	}
}

// Snapshot returns a copy of current hardware state.
func (d *Device) Snapshot() State {
	d.mu.RLock()
	defer d.mu.RUnlock()
	cp := d.st
	cp.GPIO = make(map[int]bool, len(d.st.GPIO))
	for k, v := range d.st.GPIO {
		cp.GPIO[k] = v
	}
	if !d.st.StartedAt.IsZero() {
		cp.UptimeSec = int(time.Since(d.st.StartedAt).Seconds())
	}
	return cp
}

// Events returns the last N telemetry events (oldest first).
func (d *Device) Events(n int) []Event {
	d.mu.RLock()
	defer d.mu.RUnlock()
	if n <= 0 || n > len(d.ev) {
		n = len(d.ev)
	}
	out := make([]Event, n)
	copy(out, d.ev[len(d.ev)-n:])
	return out
}

// Say drives the emulated microphone with a manual/text utterance. When no
// external ASR is configured, the text is carried in listen.start so the
// server's STT/LLM/TTS pipeline still produces a real response.
func (d *Device) Say(text string) error {
	if text == "" {
		return fmt.Errorf("text required")
	}
	if err := d.send(map[string]any{"type": "listen", "state": "detect", "mode": "manual", "text": text}); err != nil {
		return err
	}
	d.emit("mic", "wake/utterance: "+text, nil)
	time.Sleep(60 * time.Millisecond)
	frame := makeOpusFrame(16000)
	for i := 0; i < 3; i++ {
		if err := d.sendBinary(frame); err != nil {
			return err
		}
		d.addFramesOut(1)
		time.Sleep(40 * time.Millisecond)
	}
	return d.send(map[string]any{"type": "listen", "state": "stop", "mode": "manual"})
}

// WakeWord sends a wake-word detect message without starting an utterance.
func (d *Device) WakeWord(word string) error {
	if err := d.send(map[string]any{"type": "listen", "state": "detect", "mode": "auto", "text": word}); err != nil {
		return err
	}
	d.emit("mic", "wake word detected: "+word, nil)
	return nil
}

// Abort sends a barge-in / abort frame to the server.
func (d *Device) Abort(reason string) error {
	if reason == "" {
		reason = "wake_word_detected"
	}
	if err := d.send(map[string]any{"type": "abort", "reason": reason}); err != nil {
		return err
	}
	d.emit("mic", "abort: "+reason, nil)
	return nil
}

// Reboot drops the WebSocket so the boot loop re-runs OTA + activation.
func (d *Device) Reboot() {
	d.emit("system", "rebooting emulated firmware", nil)
	d.connMu.Lock()
	if d.conn != nil {
		_ = d.conn.Close()
	}
	d.connMu.Unlock()
}

// ---------- boot / activation / websocket loop ----------

func (d *Device) loop(ctx context.Context, done chan struct{}) {
	defer close(done)

	backoff := time.Second
	for {
		if ctx.Err() != nil {
			return
		}
		err := d.bootOnce(ctx)
		if ctx.Err() != nil {
			return
		}
		if err != nil {
			d.setError(err.Error())
			d.emit("error", err.Error(), nil)
		} else {
			backoff = time.Second
		}
		select {
		case <-ctx.Done():
			return
		case <-time.After(backoff):
			if backoff < 10*time.Second {
				backoff *= 2
			}
		}
	}
}

type otaResponse struct {
	WebSocket struct {
		URL   string `json:"url"`
		Token string `json:"token"`
	} `json:"websocket"`
	Activation struct {
		Code      string `json:"code"`
		Message   string `json:"message"`
		Challenge string `json:"challenge"`
	} `json:"activation"`
	Firmware struct {
		Version string `json:"version"`
		URL     string `json:"url"`
	} `json:"firmware"`
	ServerTime struct {
		Timestamp int64 `json:"timestamp"`
		Offset    int   `json:"timezone_offset"`
	} `json:"server_time"`
}

func (d *Device) bootOnce(ctx context.Context) error {
	d.setPhase("boot", "")
	base := strings.TrimSuffix(d.cfg.ServerURL, "/")
	// Full upstream version-2 layout (docs/ota.md §2.2), so the simulator
	// exercises identity headers, capability reporting and firmware matching.
	body, _ := json.Marshal(map[string]any{
		"version":         2,
		"language":        "zh-CN",
		"mac_address":     d.cfg.MAC,
		"uuid":            d.cfg.ClientID,
		"flash_size":      16777216,
		"chip_model_name": "esp32s3",
		"application": map[string]any{
			"name": "xiaozhi", "version": d.cfg.Firmware,
			"compile_time": "Dec 29 2026T00:00:00Z", "idf_version": "v6.1",
			"elf_sha256": strings.Repeat("a", 64),
		},
		"partition_table": []map[string]any{
			{"label": "nvs", "type": 1, "subtype": 2, "address": 36864, "size": 16384},
			{"label": "otadata", "type": 1, "subtype": 0, "address": 53248, "size": 8192},
			{"label": "phy_init", "type": 1, "subtype": 1, "address": 61440, "size": 4096},
			{"label": "ota_0", "type": 0, "subtype": 16, "address": 131072, "size": 4128768},
			{"label": "ota_1", "type": 0, "subtype": 17, "address": 4259840, "size": 4128768},
			{"label": "assets", "type": 1, "subtype": 130, "address": 8388608, "size": 8388608},
		},
		"ota":    map[string]any{"label": "ota_0"},
		"board":  map[string]any{"type": d.cfg.Board, "name": d.cfg.Label, "manufacturer": "voxmate"},
		"protocol": map[string]any{"features": map[string]bool{
			"mcp": true, "mcp_20260728": true, "udp_probe": false, "aec": false, "glyph_push": false,
		}},
	})
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, base+"/xiaozhi/ota/", strings.NewReader(string(body)))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Device-Id", d.cfg.MAC)
	req.Header.Set("Client-Id", d.cfg.ClientID)
	req.Header.Set("Protocol-Version", "2")
	req.Header.Set("User-Agent", d.cfg.Board+"/"+d.cfg.Firmware+" voxmate-sim/1.0")
	req.Header.Set("Accept-Language", "zh-CN")
	req.Header.Set("Activation-Version", "1")

	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return fmt.Errorf("ota query: %w", err)
	}
	raw, _ := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("ota query http %d: %s", resp.StatusCode, string(raw))
	}
	var ota otaResponse
	if err := json.Unmarshal(raw, &ota); err != nil {
		return fmt.Errorf("ota decode: %w", err)
	}
	d.emit("ota", "OTA bootstrap ok", map[string]any{
		"ws_url": ota.WebSocket.URL, "firmware": ota.Firmware.Version,
		"server_time": ota.ServerTime.Timestamp,
	})

	// --- activation ---
	if ota.Activation.Code != "" {
		d.setActivation(ota.Activation.Code)
		d.emit("activation", "activation code: "+ota.Activation.Code, map[string]any{
			"code": ota.Activation.Code, "message": ota.Activation.Message,
			"challenge": ota.Activation.Challenge,
		})
		d.setPhase("activation", "")
		if d.cfg.BindCode != nil {
			if err := d.cfg.BindCode(ota.Activation.Code); err != nil {
				return fmt.Errorf("auto bind: %w", err)
			}
			d.emit("activation", "bound to tenant via console", nil)
		} else {
			for {
				if ctx.Err() != nil {
					return ctx.Err()
				}
				areq, _ := http.NewRequestWithContext(ctx, http.MethodPost, base+"/xiaozhi/ota/activate", nil)
				areq.Header.Set("Device-Id", d.cfg.MAC)
				areq.Header.Set("Client-Id", d.cfg.ClientID)
				ares, err := http.DefaultClient.Do(areq)
				if err == nil {
					_, _ = io.Copy(io.Discard, ares.Body)
					ares.Body.Close()
					if ares.StatusCode == http.StatusOK {
						d.emit("activation", "device activated", nil)
						break
					}
				}
				select {
				case <-ctx.Done():
					return ctx.Err()
				case <-time.After(1200 * time.Millisecond):
				}
			}
		}
		d.setActivation("")
	}

	// --- firmware OTA check (emulated download verification) ---
	if ota.Firmware.URL != "" && ota.Firmware.URL != d.cfg.Firmware {
		freq, err := http.NewRequestWithContext(ctx, http.MethodGet, ota.Firmware.URL, nil)
		if err == nil {
			fres, err := http.DefaultClient.Do(freq)
			if err == nil {
				n, _ := io.Copy(io.Discard, io.LimitReader(fres.Body, 1<<20))
				fres.Body.Close()
				d.emit("ota", fmt.Sprintf("firmware %s available (%d bytes, simulation only)", ota.Firmware.Version, n), nil)
			}
		}
	}

	// --- websocket ---
	wsURL := ota.WebSocket.URL
	if wsURL == "" {
		wsURL = "ws://" + strings.TrimPrefix(base, "http://") + "/xiaozhi/v1/"
	}
	wsURL = strings.Replace(wsURL, "https://", "wss://", 1)
	wsURL = strings.Replace(wsURL, "http://", "ws://", 1)
	d.setPhase("connecting", "")
	header := http.Header{
		"Device-Id":        []string{d.cfg.MAC},
		"Client-Id":        []string{d.cfg.ClientID},
		"Authorization":    []string{"Bearer " + ota.WebSocket.Token},
		"Protocol-Version": []string{"2"},
		"User-Agent":       []string{d.cfg.Board + "/" + d.cfg.Firmware + " voxmate-sim/1.0"},
	}
	conn, _, err := websocket.DefaultDialer.DialContext(ctx, wsURL, header)
	if err != nil {
		return fmt.Errorf("ws dial: %w", err)
	}
	d.connMu.Lock()
	d.conn = conn
	d.connMu.Unlock()
	defer func() {
		d.connMu.Lock()
		if d.conn == conn {
			d.conn = nil
		}
		d.connMu.Unlock()
		_ = conn.Close()
	}()

	d.emit("ws", "connected "+wsURL, nil)
	if err := d.send(map[string]any{
		"type": "hello", "version": 2, "transport": "websocket",
		"features": map[string]any{"mcp": true, "mcp_20260728": true},
		"audio_params": map[string]any{
			"format": "opus", "sample_rate": 16000, "channels": 1, "frame_duration": 60,
		},
	}); err != nil {
		return err
	}

	for {
		mt, data, err := conn.ReadMessage()
		if err != nil {
			d.setPhase("offline", "")
			return fmt.Errorf("ws read: %w", err)
		}
		if mt == websocket.BinaryMessage {
			d.addFramesIn(1)
			d.emit("audio", fmt.Sprintf("received Opus frame (%d bytes)", len(data)), nil)
			continue
		}
		if err := d.onServerMessage(data); err != nil {
			return err
		}
	}
}

func (d *Device) onServerMessage(data []byte) error {
	var head struct {
		Type      string          `json:"type"`
		State     string          `json:"state"`
		Text      string          `json:"text"`
		SessionID string          `json:"session_id"`
		Message   string          `json:"message"`
		Status    string          `json:"status"`
		Command   string          `json:"command"`
		Payload   json.RawMessage `json:"payload"`
	}
	if err := json.Unmarshal(data, &head); err != nil {
		return nil
	}
	if head.SessionID != "" {
		d.mu.Lock()
		d.st.SessionID = head.SessionID
		d.mu.Unlock()
	}
	switch head.Type {
	case "hello":
		d.setPhase("online", "")
		d.emit("hello", "session "+head.SessionID, map[string]any{"session_id": head.SessionID})
	case "stt":
		d.emit("stt", head.Text, nil)
	case "tts":
		switch head.State {
		case "start":
			d.emit("tts", "speaker start", nil)
		case "sentence_start":
			d.mu.Lock()
			d.st.SpeakerText = head.Text
			d.mu.Unlock()
			d.emit("tts", "speaking: "+head.Text, nil)
		case "stop":
			d.emit("tts", "speaker stop", nil)
		}
	case "notify":
		if head.State == "sentence_start" || head.Text != "" {
			d.mu.Lock()
			d.st.Display = head.Text
			d.mu.Unlock()
			d.emit("push", "notify: "+head.Text, nil)
			d.incPushes()
		}
	case "alert":
		d.mu.Lock()
		d.st.Display = head.Message
		d.st.LED = LEDState{On: head.Status != "ok", Color: "#f87171", Brightness: 100}
		d.mu.Unlock()
		d.emit("push", "alert ["+head.Status+"]: "+head.Message, nil)
		d.incPushes()
	case "custom":
		d.emit("push", "custom: "+string(head.Payload), nil)
		d.incPushes()
	case "system":
		d.emit("push", "system command: "+head.Command, nil)
		d.incPushes()
		if head.Command == "reboot" {
			d.Reboot()
		}
	case "mcp":
		return d.onMCP(head.Payload)
	default:
		d.emit("rx", "unhandled "+head.Type+": "+string(data), nil)
	}
	return nil
}

func (d *Device) onMCP(raw json.RawMessage) error {
	var rpc struct {
		ID     any             `json:"id"`
		Method string          `json:"method"`
		Params json.RawMessage `json:"params"`
		Result json.RawMessage `json:"result"`
		Error  json.RawMessage `json:"error"`
	}
	if err := json.Unmarshal(raw, &rpc); err != nil {
		return nil
	}
	if rpc.Method == "" {
		return nil // response to a device-initiated MCP request
	}
	switch rpc.Method {
	case "server/discover":
		d.emit("mcp", "server requested MCP discovery", nil)
		return d.sendMCP(rpc.ID, map[string]any{
			"resultType":       "complete",
			"supportedVersions": []string{"2026-07-28", "2024-11-05"},
			"capabilities":     map[string]any{"tools": map[string]any{}},
			"ttlMs":            60000,
			"cacheScope":       "private",
			"_meta": map[string]any{
				"io.modelcontextprotocol/serverInfo": map[string]any{
					"name": d.cfg.Board, "version": d.cfg.Firmware,
				},
			},
		})
	case "initialize":
		d.emit("mcp", "legacy MCP initialize", nil)
		return d.sendMCP(rpc.ID, map[string]any{
			"protocolVersion": "2024-11-05",
			"capabilities":   map[string]any{"tools": map[string]any{}},
			"serverInfo":     map[string]any{"name": d.cfg.Board, "version": d.cfg.Firmware},
		})
	case "notifications/initialized":
		return nil
	case "tools/list":
		d.emit("mcp", "server requested tools/list", nil)
		return d.sendMCP(rpc.ID, map[string]any{"tools": d.toolDescriptors()})
	case "tools/call":
		var p struct {
			Name      string         `json:"name"`
			Arguments map[string]any `json:"arguments"`
		}
		_ = json.Unmarshal(rpc.Params, &p)
		result, err := d.execTool(p.Name, p.Arguments)
		d.mu.Lock()
		d.st.ToolsCalled++
		d.mu.Unlock()
		if err != nil {
			d.emit("mcp", "tool "+p.Name+" failed: "+err.Error(), nil)
			return d.sendMCP(rpc.ID, map[string]any{
				"isError": true,
				"content": []map[string]any{{"type": "text", "text": err.Error()}},
			})
		}
		d.emit("mcp", "tool "+p.Name+" -> "+string(mustJSON(result)), nil)
		return d.sendMCP(rpc.ID, map[string]any{
			"content": []map[string]any{{"type": "text", "text": string(mustJSON(result))}},
		})
	default:
		d.emit("mcp", "unknown method "+rpc.Method, nil)
	}
	return nil
}

func (d *Device) sendMCP(id any, result any) error {
	return d.send(map[string]any{
		"type": "mcp",
		"payload": map[string]any{
			"jsonrpc": "2.0", "id": id, "result": result,
		},
	})
}

// ---------- stateful device-side MCP tools ----------

var objSchema = map[string]any{"type": "object", "properties": map[string]any{}}

func (d *Device) toolDescriptors() []map[string]any {
	return []map[string]any{
		{
			"name": "self.led.set_state", "description": "Control the RGB LED",
			"inputSchema": map[string]any{
				"type": "object",
				"properties": map[string]any{
					"on":         map[string]any{"type": "boolean"},
					"color":      map[string]any{"type": "string"},
					"brightness": map[string]any{"type": "integer"},
				},
			},
		},
		{"name": "self.audio.set_volume", "description": "Set speaker volume (0-100)",
			"inputSchema": map[string]any{"type": "object", "properties": map[string]any{"volume": map[string]any{"type": "integer"}}}},
		{"name": "self.audio.get_volume", "description": "Get speaker volume", "inputSchema": objSchema},
		{"name": "self.display.set_text", "description": "Show text on device display",
			"inputSchema": map[string]any{"type": "object", "properties": map[string]any{"text": map[string]any{"type": "string"}}}},
		{"name": "self.gpio.write", "description": "Write a digital GPIO pin",
			"inputSchema": map[string]any{"type": "object", "properties": map[string]any{
				"pin": map[string]any{"type": "integer"}, "level": map[string]any{"type": "boolean"}}}},
		{"name": "self.gpio.read", "description": "Read a digital GPIO pin",
			"inputSchema": map[string]any{"type": "object", "properties": map[string]any{"pin": map[string]any{"type": "integer"}}}},
		{"name": "self.get_status", "description": "Read emulated hardware status", "inputSchema": objSchema},
		{"name": "self.reboot", "description": "Reboot the device", "inputSchema": objSchema},
	}
}

func (d *Device) execTool(name string, args map[string]any) (any, error) {
	d.mu.Lock()
	defer d.mu.Unlock()
	switch name {
	case "self.led.set_state":
		if v, ok := args["on"].(bool); ok {
			d.st.LED.On = v
		}
		if v, ok := args["color"].(string); ok && v != "" {
			d.st.LED.Color = v
		}
		if v, ok := args["brightness"].(float64); ok {
			d.st.LED.Brightness = int(v)
		}
		return d.st.LED, nil
	case "self.audio.set_volume":
		if v, ok := args["volume"].(float64); ok {
			d.st.Volume = clampInt(int(v), 0, 100)
		}
		return map[string]any{"volume": d.st.Volume}, nil
	case "self.audio.get_volume":
		return map[string]any{"volume": d.st.Volume}, nil
	case "self.display.set_text":
		if v, ok := args["text"].(string); ok {
			d.st.Display = v
		}
		return map[string]any{"text": d.st.Display}, nil
	case "self.gpio.write":
		pin := int(toFloat(args["pin"]))
		level, _ := args["level"].(bool)
		d.st.GPIO[pin] = level
		return map[string]any{"pin": pin, "level": level}, nil
	case "self.gpio.read":
		pin := int(toFloat(args["pin"]))
		return map[string]any{"pin": pin, "level": d.st.GPIO[pin]}, nil
	case "self.get_status":
		return map[string]any{
			"mac": d.st.MAC, "board": d.st.Board, "firmware": d.st.Firmware,
			"led": d.st.LED, "volume": d.st.Volume, "display": d.st.Display,
			"gpio": d.st.GPIO,
		}, nil
	case "self.reboot":
		go d.Reboot()
		return map[string]any{"ok": true}, nil
	default:
		return nil, fmt.Errorf("unknown device tool %q", name)
	}
}

// ---------- transport / state helpers ----------

func (d *Device) send(v any) error {
	d.connMu.Lock()
	defer d.connMu.Unlock()
	if d.conn == nil {
		return fmt.Errorf("device offline")
	}
	return d.conn.WriteJSON(v)
}

func (d *Device) sendBinary(b []byte) error {
	d.connMu.Lock()
	defer d.connMu.Unlock()
	if d.conn == nil {
		return fmt.Errorf("device offline")
	}
	return d.conn.WriteMessage(websocket.BinaryMessage, b)
}

func (d *Device) emit(kind, msg string, data any) {
	ev := Event{TS: time.Now(), Kind: kind, Message: msg, Data: data}
	d.mu.Lock()
	d.ev = append(d.ev, ev)
	if len(d.ev) > 200 {
		d.ev = d.ev[len(d.ev)-200:]
	}
	cb := d.cfg.OnEvent
	d.mu.Unlock()
	if cb != nil {
		cb(ev)
	}
}

func (d *Device) setPhase(p, err string) {
	d.mu.Lock()
	d.st.Phase = p
	d.st.Error = err
	if p == "online" && d.st.StartedAt.IsZero() {
		d.st.StartedAt = time.Now()
	}
	d.mu.Unlock()
}

func (d *Device) setError(err string) {
	d.mu.Lock()
	d.st.Error = err
	d.mu.Unlock()
}

func (d *Device) setActivation(code string) {
	d.mu.Lock()
	d.st.ActivationCode = code
	d.mu.Unlock()
}

func (d *Device) addFramesIn(n int) {
	d.mu.Lock()
	d.st.FramesIn += n
	d.mu.Unlock()
}

func (d *Device) addFramesOut(n int) {
	d.mu.Lock()
	d.st.FramesOut += n
	d.mu.Unlock()
}

func (d *Device) incPushes() {
	d.mu.Lock()
	d.st.Pushes++
	d.mu.Unlock()
}

func clampInt(v, lo, hi int) int {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}

func toFloat(v any) float64 {
	switch x := v.(type) {
	case float64:
		return x
	case int:
		return float64(x)
	case json.Number:
		f, _ := x.Float64()
		return f
	}
	return 0
}

func mustJSON(v any) []byte {
	b, _ := json.Marshal(v)
	return b
}

// makeOpusFrame returns a syntactically valid Opus SILK 20ms silence frame
// (TOC 0x78 = 16 kHz, 1 channel, 20 ms; payload of zero bytes).
func makeOpusFrame(rate int) []byte {
	f := make([]byte, 40)
	f[0] = 0x78
	if rate == 24000 {
		f[0] = 0xf8
	}
	return f
}

func randomMAC() string {
	b := make([]byte, 6)
	_, _ = rand.Read(b)
	b[0] = (b[0] | 0x02) & 0xfe // locally administered, unicast
	return fmt.Sprintf("%02x:%02x:%02x:%02x:%02x:%02x", b[0], b[1], b[2], b[3], b[4], b[5])
}
