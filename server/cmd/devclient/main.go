// devclient simulates an ESP32 voice device against the VoxMate server.
//
// It speaks the XiaoZhi-compatible WebSocket protocol: hello handshake,
// MCP tool reporting/execution, listen start/stop with fake Opus frames,
// and receives stt/tts/push messages. With -test it asserts the full
// round-trip and exits non-zero on failure.
//
// Usage:
//
//	go run ./cmd/devclient -mac 02:00:00:00:00:01 -client <uuid> \
//	    -token dev-device-token [-url ws://localhost:8080/xiaozhi/v1/] [-test]
package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"net/http"
	"os"
	"strings"
	"sync"
	"time"

	"github.com/gorilla/websocket"
)

var (
	url      = flag.String("url", env("VOXMATE_WS", "ws://localhost:8080/xiaozhi/v1/"), "device websocket endpoint")
	mac      = flag.String("mac", env("VOXMATE_DEV_MAC", "02:00:00:00:00:01"), "Device-Id (MAC)")
	clientID = flag.String("client", env("VOXMATE_DEV_CLIENT", "11111111-2222-4333-8444-555555555555"), "Client-Id (uuid)")
	token    = flag.String("token", env("VOXMATE_DEVICE_TOKEN", "dev-device-token"), "Bearer device token")
	test     = flag.Bool("test", false, "run assertions and exit with status code")
	idleExit = flag.Duration("idle", 12*time.Second, "exit after this much post-flow idle time")
)

func env(k, def string) string {
	if v := os.Getenv(k); v != "" {
		return v
	}
	return def
}

var start = time.Now()

func ts() string { return fmt.Sprintf("[+%6.3fs]", time.Since(start).Seconds()) }

func logf(format string, args ...any) { fmt.Printf(ts()+" "+format+"\n", args...) }

// deviceTools are the MCP tools this fake firmware reports.
var deviceTools = []map[string]any{
	{
		"name":        "self.led.set_state",
		"description": "Turn the on-board RGB LED on or off",
		"inputSchema": map[string]any{
			"type": "object",
			"properties": map[string]any{
				"on": map[string]any{"type": "boolean"},
			},
			"required": []string{"on"},
		},
	},
	{
		"name":        "self.audio.get_volume",
		"description": "Get current speaker volume (0-100)",
		"inputSchema": map[string]any{"type": "object", "properties": map[string]any{}},
	},
}

type checklist struct {
	mu   sync.Mutex
	seen map[string]bool
}

func (c *checklist) mark(key string) {
	c.mu.Lock()
	c.seen[key] = true
	c.mu.Unlock()
}

func (c *checklist) report() int {
	c.mu.Lock()
	defer c.mu.Unlock()
	want := []string{
		"hello", "mcp-tools-list-request", "stt", "tts-start",
		"tts-sentence", "tts-stop", "push-notify", "mcp-tools-call",
	}
	fmt.Println("\n===== checklist =====")
	fail := 0
	for _, k := range want {
		status := "PASS"
		if !c.seen[k] {
			status = "FAIL"
			fail++
		}
		fmt.Printf("  %-26s %s\n", k, status)
	}
	fmt.Printf("===== %d/%d passed =====\n", len(want)-fail, len(want))
	return fail
}

func main() {
	flag.Parse()
	cl := &checklist{seen: map[string]bool{}}

	header := http.Header{
		"Device-Id":     []string{*mac},
		"Client-Id":     []string{*clientID},
		"Authorization": []string{"Bearer " + *token},
		"User-Agent":    []string{"voxmate-devclient/1.0.0 breadboard"},
	}
	logf("dial %s (mac=%s)", *url, *mac)
	conn, resp, err := websocket.DefaultDialer.Dial(*url, header)
	if err != nil {
		if resp != nil {
			logf("FATAL dial: %v (http %d)", err, resp.StatusCode)
		} else {
			logf("FATAL dial: %v", err)
		}
		os.Exit(2)
	}
	defer conn.Close()
	logf("connected")

	// ---- say hello ----
	hello := map[string]any{
		"type": "hello", "version": 1, "transport": "websocket",
		"features":     map[string]any{"mcp": true},
		"audio_params": map[string]any{"format": "opus", "sample_rate": 16000, "channels": 1, "frame_duration": 60},
	}
	if err := conn.WriteJSON(hello); err != nil {
		logf("FATAL hello: %v", err)
		os.Exit(2)
	}
	logf("SENT hello (mcp feature on)")

	var mu sync.Mutex // guards conn writes
	send := func(v any) {
		mu.Lock()
		defer mu.Unlock()
		if err := conn.WriteJSON(v); err != nil {
			logf("send error: %v", err)
		}
	}

	// ---- scripted utterance once hello arrives ----
	uttered := make(chan struct{})
	go func() {
		<-uttered
		time.Sleep(150 * time.Millisecond)
		send(map[string]any{"type": "listen", "state": "start", "mode": "auto"})
		logf("SENT listen start")
		// fake opus frames (server buffers bytes only when no ASR is wired)
		frame := make([]byte, 80)
		for i := range frame {
			frame[i] = byte(i)
		}
		for i := 0; i < 4; i++ {
			mu.Lock()
			_ = conn.WriteMessage(websocket.BinaryMessage, frame)
			mu.Unlock()
			time.Sleep(60 * time.Millisecond)
		}
		logf("SENT 4 fake opus frames (80B each)")
		send(map[string]any{"type": "listen", "state": "stop"})
		logf("SENT listen stop -> expect stt/tts pipeline")
	}()

	ttsStopped := make(chan struct{})
	go func() {
		<-ttsStopped
		// give push/mcp routing a window, then finish
		time.Sleep(*idleExit)
		logf("idle window over, disconnecting")
		_ = conn.Close()
	}()

	// ---- receive loop ----
	audioFrames := 0
	for {
		mt, data, err := conn.ReadMessage()
		if err != nil {
			logf("connection closed: %v", err)
			break
		}
		if mt == websocket.BinaryMessage {
			audioFrames++
			logf("RECV audio frame #%d (%d bytes)", audioFrames, len(data))
			continue
		}
		var head struct {
			Type    string          `json:"type"`
			State   string          `json:"state"`
			Text    string          `json:"text"`
			Payload json.RawMessage `json:"payload"`
		}
		_ = json.Unmarshal(data, &head)
		switch head.Type {
		case "hello":
			var h struct {
				SessionID   string `json:"session_id"`
				AudioParams struct {
					Format     string `json:"format"`
					SampleRate int    `json:"sample_rate"`
				} `json:"audio_params"`
			}
			_ = json.Unmarshal(data, &h)
			logf("RECV hello session=%s audio=%s/%dHz", h.SessionID, h.AudioParams.Format, h.AudioParams.SampleRate)
			cl.mark("hello")
			close(uttered)
		case "stt":
			logf("RECV stt: %q", head.Text)
			cl.mark("stt")
		case "tts":
			switch head.State {
			case "start":
				logf("RECV tts start")
				cl.mark("tts-start")
			case "sentence_start":
				logf("RECV tts sentence: %q", head.Text)
				cl.mark("tts-sentence")
			case "stop":
				logf("RECV tts stop")
				cl.mark("tts-stop")
				select {
				case <-ttsStopped:
				default:
					close(ttsStopped)
				}
			}
		case "notify", "alert", "system", "custom":
			logf("RECV push %s: %s", head.Type, string(data))
			cl.mark("push-" + head.Type)
		case "mcp":
			var rpc struct {
				ID     any             `json:"id"`
				Method string          `json:"method"`
				Params json.RawMessage `json:"params"`
			}
			_ = json.Unmarshal(head.Payload, &rpc)
			if rpc.Method == "tools/list" {
				logf("RECV mcp tools/list (id=%v) -> responding with %d tools", rpc.ID, len(deviceTools))
				cl.mark("mcp-tools-list-request")
				send(map[string]any{
					"type": "mcp",
					"payload": map[string]any{
						"jsonrpc": "2.0", "id": rpc.ID,
						"result": map[string]any{"tools": deviceTools},
					},
				})
			} else if rpc.Method == "tools/call" {
				var p struct {
					Name      string         `json:"name"`
					Arguments map[string]any `json:"arguments"`
				}
				_ = json.Unmarshal(rpc.Params, &p)
				logf("RECV mcp tools/call %s args=%v -> executing", p.Name, p.Arguments)
				cl.mark("mcp-tools-call")
				send(map[string]any{
					"type": "mcp",
					"payload": map[string]any{
						"jsonrpc": "2.0", "id": rpc.ID,
						"result": map[string]any{
							"content": []map[string]any{
								{"type": "text", "text": fmt.Sprintf("executed %s on device", p.Name)},
							},
						},
					},
				})
			} else {
				logf("RECV mcp: %s", string(head.Payload))
			}
		default:
			if !strings.Contains(string(data), `"type"`) || head.Type == "" {
				logf("RECV raw: %s", string(data))
			} else {
				logf("RECV %s: %s", head.Type, string(data))
			}
		}
	}

	if *test {
		os.Exit(cl.report())
	}
}
