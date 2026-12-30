# VoxMate

A modern, multi-tenant AI voice assistant system for smart hardware —
Go server + separated React console + MCP gateway, wire-compatible with
[XiaoZhi AI](https://github.com/78/xiaozhi-esp32) devices.

[中文文档](README_zh.md)

## Features

- **Hardware-ready** — stock `xiaozhi-esp32` firmware connects out of the box
  (OTA bootstrap + WebSocket protocol v1 + Opus audio).
- **Multi-tenant** — every resource is tenant-scoped; per-tenant MCP API keys.
- **MCP gateway** — bidirectional: device-side tools (reported by firmware)
  and cloud-side tools (HTTP-proxied or builtin) are unified and exposed to
  external agents over a streamable-HTTP MCP endpoint (`POST /mcp`); firmware
  can also call cloud tools via device-initiated `tools/list` / `tools/call`.
- **Server push** — voice notifications, alerts, system commands and custom
  payloads to a single device or the whole tenant.
- **Full console** — devices, agents (persona/model/voice), MCP tools,
  push, firmware OTA, live stats; conversation history per device.
- **i18n & theming** — console UI in Chinese or English (switch from the top
  bar; first visit follows the browser) and a system / light / dark theme
  selector. Choices persist in `localStorage` and are applied before the
  first paint, so reloads never flash.
- **Pluggable AI pipeline** — OpenAI-compatible LLM (streaming), HTTP ASR/TTS
  hooks; runs in offline echo mode with zero keys for development.
- **Firmware simulator** — the console's "Simulator" page and `cmd/fwsim`
  share one ESP32 firmware emulation core: full OTA activation, stateful
  LED / volume / display / GPIO peripherals, 8 `self.*` MCP tools, and a
  live SSE telemetry stream for end-to-end testing without hardware.

## Repository layout

```
voxmate/
├── server/          # Go backend (Gin + GORM + Gorilla WebSocket)
│   ├── cmd/server/  # entrypoint
│   ├── cmd/fwsim/   # standalone firmware emulator CLI
│   ├── cmd/devclient/ # protocol self-test client
│   └── internal/    # config, model, store, auth, protocol, hub,
│                    # device (WS session), llm, mcpgw, ota, push, simulator, api
├── web/             # React console (Vite)
├── firmware/        # ESP-IDF firmware (VoxMate OTA v2 + WS/MCP + self.* tools)
├── clients/python/  # dev device client (simulates an ESP32)
├── docs/            # architecture, protocol, esp32 client, simulator guide
├── Dockerfile
└── docker-compose.yml
```

## Quick start

### Docker

```bash
docker compose up --build
# console: http://localhost:8080  (ops@qingyou.dev / admin123)
```

### Local development

```bash
# server (http://localhost:8080)
cd server
go run ./cmd/server

# console dev server (http://localhost:5173, proxies /api)
cd web
npm install
npm run dev
```

### Connect a device

1. Point your xiaozhi-esp32 firmware's OTA URL at
   `http://<server>:8080/xiaozhi/ota/`, or run the Go device simulator
   (recommended, uses the existing Go module — no extra installs):

   ```bash
   cd server
   go run ./cmd/devclient -mac 02:00:00:00:00:01 -client <device-uuid> -test
   ```

   A Python variant is also kept at `clients/python/dev_client.py`
   (requires `pip install websockets requests`).

2. The device shows a 6-digit activation code — bind it in the console
   (设备 → 绑定设备).
3. The device comes online; its `self.*` MCP tools appear in
   MCP 工具 and on the `/mcp` endpoint.

### End-to-end self-test

`devclient -test` prints a timestamped protocol timeline and asserts 8
checkpoints: hello handshake, MCP `tools/list` reporting, STT, TTS
`start`/`sentence_start`/`stop`, server push delivery, and MCP `tools/call`
routing to the device. Combine with `-idle 45s` to trigger pushes and tool
calls via REST/MCP while the simulated device stays online (exit code 0 = all pass).

### Go test suite

```bash
cd server
go test ./...     # 7 packages: api, device, hub, mcpgw, ota, push, simulator
go vet ./...
```

Unit/integration tests use isolated temporary SQLite databases and real
WebSocket pairs to cover cross-tenant isolation, push validation & delivery,
MCP tool routing (cloud + device), RPC lifecycle cleanup, device-to-cloud MCP
calls, OTA activation single-use codes, and simulator state/tools.
`go test -race` additionally needs `CGO_ENABLED=1` and a C compiler (`gcc`).

### Firmware simulator (no hardware required)

Launch and control virtual firmware from the **Simulator** page in the console,
or run the standalone CLI:

```bash
cd server
go build -o fwsim.exe ./cmd/fwsim
./fwsim.exe -demo -bind ops@qingyou.dev:admin123   # OTA -> activation -> speech -> TTS
./fwsim.exe                                        # interactive: type to speak
```

See the [firmware simulator guide](docs/simulator.md) for details.

### Call it from an agent (MCP)

```bash
curl -X POST http://localhost:8080/mcp \
  -H "Content-Type: application/json" \
  -H "X-API-Key: <tenant-api-key>" \
  -d '{"jsonrpc":"2.0","id":1,"method":"tools/list"}'
```

## Configuration

All settings are environment variables — see `server/internal/config/config.go`
and `docker-compose.yml`. Important ones:

| Variable | Default | Purpose |
|---|---|---|
| `VOXMATE_ADDR` | `:8080` | listen address |
| `VOXMATE_JWT_SECRET` | dev value | **change in production** |
| `VOXMATE_DEVICE_TOKEN` | `dev-device-token` | shared device bearer token |
| `VOXMATE_LLM_*` | — | OpenAI-compatible chat endpoint |
| `VOXMATE_ASR_URL` / `VOXMATE_TTS_URL` | — | speech pipeline hooks |
| `VOXMATE_WEB_DIR` | `web` | serve the built console (single-binary mode) |
| `VOXMATE_ACTIVATION_HMAC_KEY` | — | optional strict verification of upstream v2 serial-number activation proofs |

## Documentation

- [Architecture](docs/architecture.md)
- [API & MCP reference](docs/api.md)
- [Device protocol](docs/protocol.md)
- [ESP32 client guide](docs/esp32-client.md)
- [Firmware simulator guide](docs/simulator.md)
- [Upstream ESP32 firmware configuration analysis](docs/esp32-firmware-config.md)

## Console

The web console is a Vite + React single page app. When `VOXMATE_WEB_DIR` points
at the build output the Go server serves it from the same binary; during
development run `npm run dev` (port 5173, proxying `/api` to 8080).

### i18n & theming

| Capability | Notes |
| --- | --- |
| Language | Chinese / English, switched from the top-bar translate icon; the first visit follows `navigator.language` (zh → Chinese, otherwise English) |
| Theme | System / Light / Dark, switched from the top-bar monitor / sun / moon icon; `system` tracks `prefers-color-scheme` live |
| Persistence | `localStorage` keys `vxm.locale` (`zh` / `en`) and `vxm.theme` (`system` / `light` / `dark`) |
| No flash | An inline script in `index.html` resolves theme + locale before the first frame and writes `<html data-theme lang>` |

Copy lives in `web/src/i18n/messages.js` (flat dot-key dictionary with `{name}`
interpolation); components read it through `useI18n()` → `t(key, vars)`. Adding
a language means adding one more dictionary. Dates render in the active locale
(`zh-CN` / `en-US`).

## License

MIT
