// fwsim is a standalone ESP32 firmware emulator for VoxMate / XiaoZhi.
//
// It performs the real OTA bootstrap, displays the 6-digit activation code,
// polls until bound, connects over WebSocket with MCP features enabled, and
// emulates stateful hardware peripherals (LED, speaker, display, GPIO).
//
// Interactive mode (default): type a line to speak it, or use commands
//
//	say <text> | wake [word] | abort | reboot | status | quit
//
// Automated mode: -demo runs one full utterance cycle and exits 0 on success.
// Auto-bind via console credentials: -bind ops@qingyou.dev:admin123
package main

import (
	"bufio"
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"net/http"
	"os"
	"strings"
	"time"

	"github.com/voxmate/voxmate/server/internal/simulator"
)

var (
	serverURL = flag.String("server", env("VOXMATE_BASE_URL", "http://localhost:8080"), "VoxMate server URL")
	mac       = flag.String("mac", "", "override MAC address")
	clientID  = flag.String("client", "", "override Client-Id UUID")
	board     = flag.String("board", "voxmate-sim", "board type")
	version   = flag.String("version", "1.0.0-sim", "firmware version")
	label     = flag.String("label", "", "friendly device label")
	bind      = flag.String("bind", "", "console email:password for auto activation")
	jsonLogs  = flag.Bool("json", false, "emit JSON-lines telemetry")
	demo      = flag.Bool("demo", false, "run one automated utterance then exit")
)

func env(k, def string) string {
	if v := os.Getenv(k); v != "" {
		return v
	}
	return def
}

func main() {
	flag.Parse()
	var bindFn func(string) error
	if *bind != "" {
		parts := strings.SplitN(*bind, ":", 2)
		if len(parts) != 2 {
			fmt.Println("FATAL: -bind expects email:password")
			os.Exit(2)
		}
		bindFn = makeBinder(*serverURL, parts[0], parts[1])
	}

	d := simulator.New(simulator.Config{
		ServerURL: *serverURL, MAC: *mac, ClientID: *clientID,
		Board: *board, Firmware: *version, Label: *label,
		BindCode: bindFn,
		OnEvent:  printEvent,
	})
	d.Start()
	defer d.Stop()

	if *demo {
		runDemo(d)
		return
	}
	runInteractive(d)
}

func printEvent(ev simulator.Event) {
	if *jsonLogs {
		b, _ := json.Marshal(ev)
		fmt.Println(string(b))
		return
	}
	fmt.Printf("%s %-11s %s\n", ev.TS.Format("15:04:05.000"), "["+ev.Kind+"]", ev.Message)
}

func runDemo(d *simulator.Device) {
	deadline := time.Now().Add(30 * time.Second)
	for time.Now().Before(deadline) {
		st := d.Snapshot()
		if st.Phase == "online" {
			fmt.Println("== online, driving utterance ==")
			if err := d.Say("你好，请介绍一下自己"); err != nil {
				fmt.Println("FATAL say:", err)
				os.Exit(1)
			}
			// Wait for TTS to start (proves STT -> LLM -> TTS pipeline).
			waitUntil := time.Now().Add(10 * time.Second)
			for time.Now().Before(waitUntil) {
				st = d.Snapshot()
				if st.SpeakerText != "" {
					fmt.Printf("== TTS received: %q ==\n", st.SpeakerText)
					fmt.Println("DEMO_OK")
					return
				}
				time.Sleep(100 * time.Millisecond)
			}
			fmt.Println("FATAL: no TTS response")
			os.Exit(1)
		}
		time.Sleep(100 * time.Millisecond)
	}
	fmt.Println("FATAL: device did not come online (check activation code above)")
	os.Exit(1)
}

func runInteractive(d *simulator.Device) {
	fmt.Println("commands: say <text> | wake [word] | abort | reboot | status | quit")
	sc := bufio.NewScanner(os.Stdin)
	for sc.Scan() {
		line := strings.TrimSpace(sc.Text())
		if line == "" {
			continue
		}
		parts := strings.SplitN(line, " ", 2)
		arg := ""
		if len(parts) > 1 {
			arg = strings.TrimSpace(parts[1])
		}
		switch strings.ToLower(parts[0]) {
		case "say":
			if arg == "" {
				fmt.Println("usage: say <text>")
				continue
			}
			if err := d.Say(arg); err != nil {
				fmt.Println("error:", err)
			}
		case "wake":
			_ = d.WakeWord(arg)
		case "abort":
			_ = d.Abort("console")
		case "reboot":
			d.Reboot()
		case "status":
			b, _ := json.MarshalIndent(d.Snapshot(), "", "  ")
			fmt.Println(string(b))
		case "quit", "exit":
			return
		default:
			// Anything else is treated as speech text.
			if err := d.Say(line); err != nil {
				fmt.Println("error:", err)
			}
		}
	}
}

func makeBinder(base, email, password string) func(string) error {
	return func(code string) error {
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		body := fmt.Sprintf(`{"email":%q,"password":%q}`, email, password)
		req, _ := http.NewRequestWithContext(ctx, "POST", strings.TrimSuffix(base, "/")+"/api/v1/auth/login", strings.NewReader(body))
		req.Header.Set("Content-Type", "application/json")
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			return err
		}
		var lr struct {
			Token string `json:"token"`
		}
		_ = json.NewDecoder(resp.Body).Decode(&lr)
		resp.Body.Close()
		if lr.Token == "" {
			return fmt.Errorf("login failed")
		}
		breq, _ := http.NewRequestWithContext(ctx, "POST", strings.TrimSuffix(base, "/")+"/api/v1/devices/bind", strings.NewReader(fmt.Sprintf(`{"code":%q}`, code)))
		breq.Header.Set("Content-Type", "application/json")
		breq.Header.Set("Authorization", "Bearer "+lr.Token)
		bresp, err := http.DefaultClient.Do(breq)
		if err != nil {
			return err
		}
		defer bresp.Body.Close()
		if bresp.StatusCode >= 400 {
			return fmt.Errorf("bind http %d", bresp.StatusCode)
		}
		return nil
	}
}
