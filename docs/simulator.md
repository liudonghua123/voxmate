# Firmware Simulator / 固件仿真器

VoxMate ships two ways to test hardware firmware behaviour without physical ESP32 boards.
Both share the same Go emulation core (`server/internal/simulator`), so the console and
CLI observe identical protocol semantics.

VoxMate 提供两种无实体硬件的固件仿真方式，共用同一套 Go 仿真内核
（`server/internal/simulator`），控制台与命令行行为完全一致。

## What is emulated / 仿真范围

| Layer | Behaviour |
|---|---|
| OTA bootstrap | `POST /xiaozhi/ota/` with real `Device-Id` / `Client-Id` / `Protocol-Version` headers; parses `websocket`, `server_time`, `firmware`, `activation` |
| Activation | Displays the 6-digit code, polls `POST /xiaozhi/ota/activate` until bound (or auto-binds via the console API into the caller's tenant) |
| Firmware OTA | Verifies the `firmware.url` returned by OTA is downloadable; logs version delta (simulation only, no flashing) |
| WebSocket | `GET /xiaozhi/v1/` handshake with bearer token, `hello` with `features.mcp = true`, audio params 16 kHz Opus |
| Voice pipeline | `listen.detect` / `listen.start` / `listen.stop` + Opus frames + `abort`; text carried in `listen.text` drives STT/LLM/TTS when no external ASR is configured |
| Push | `notify` updates display, `alert` changes LED + display, `system reboot` triggers a real reconnect, `custom` logged |
| Hardware MCP | 8 **stateful** `self.*` tools: `led.set_state`, `audio.set_volume`, `audio.get_volume`, `display.set_text`, `gpio.write`, `gpio.read`, `get_status`, `reboot` |
| Telemetry | Timestamped event stream (ring buffer of 200 events, SSE replay of last 30) |

## 1. CLI emulator / 命令行仿真器

```bash
cd server
go build -o fwsim.exe ./cmd/fwsim

# Automated end-to-end check (auto-binds using console credentials)
./fwsim.exe -demo -bind ops@qingyou.dev:admin123

# Interactive mode — shows the 6-digit code, then type speech or commands
./fwsim.exe
```

Interactive commands:

```
say <text>       # drive an utterance (anything else typed is also spoken)
wake [word]      # send listen.detect with wake word
abort            # send abort (barge-in)
reboot           # reconnect through OTA again
status           # print hardware state JSON
quit             # exit
```

Useful flags: `-server`, `-mac`, `-client`, `-board`, `-version`, `-label`, `-json` (JSON-lines telemetry), `-demo`.

## 2. Console simulator / 控制台虚拟设备

Open **虚拟设备 / Simulator** in the console and click **启动虚拟设备 / Launch virtual device**:

- Boots through OTA, obtains a 6-digit code, binds automatically to the current tenant, goes online in ~1s.
- Left: hardware cards with LED swatch, MAC, phase badge, volume, audio/tool/push counters, display text.
- Right: live SSE telemetry stream plus **说话 / Speak**, **唤醒词 / Wake word**, **打断 / Abort**, **重启 / Reboot**, **移除 / Remove**.

REST API (all require JWT):

| Method | Path | Description |
|---|---|---|
| GET | `/api/v1/simulator` | List virtual devices of the tenant |
| POST | `/api/v1/simulator` | Spawn `{label, board, firmware}` |
| GET | `/api/v1/simulator/:id` | Snapshot + last 100 events |
| GET | `/api/v1/simulator/:id/events` | SSE live telemetry (replays last 30) |
| POST | `/api/v1/simulator/:id/command` | `{command: say\|wake\|abort\|reboot\|stop\|start, text}` |
| DELETE | `/api/v1/simulator/:id` | Stop and remove |

## 3. Calling emulated hardware from an external Agent (MCP)

Device tools are namespaced by MAC and appear in `tools/list` while the virtual device is online.
Calling them mutates the emulator's state, observable in the console card and `/api/v1/simulator/:id`:

```bash
curl -X POST http://localhost:8080/mcp \
  -H "Content-Type: application/json" \
  -H "X-API-Key: <tenant API Key>" \
  -d '{"jsonrpc":"2.0","id":1,"method":"tools/call","params":{
        "name":"device[42:c3:dc:a0:0e:83].self.led.set_state",
        "arguments":{"on":true,"color":"#ff5500","brightness":85}}}'
```

This makes the simulator a full loopback test rig: **Agent → MCP → server → WebSocket → emulated firmware → state change**.

## Notes / 说明

- Virtual devices exist in the server process memory; restarting the server clears them while the underlying device records stay in SQLite.
- Firmware OTA is verified (download + size) but not actually flashed onto the emulator.
- Real Opus encoding/decoding is not required by the server pipeline today; frames carry a valid Opus SILK TOC byte and zero payload.
