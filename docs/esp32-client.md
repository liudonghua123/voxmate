# ESP32 Hardware Client Guide

VoxMate is **wire-compatible with the XiaoZhi AI WebSocket protocol v1**, so
the stock open-source firmware [`78/xiaozhi-esp32`](https://github.com/78/xiaozhi-esp32)
works out of the box — no firmware fork required.

## Option A — stock xiaozhi-esp32 firmware (recommended)

1. Build/flash any supported board per the upstream docs.
2. Point the firmware at your VoxMate server, either in menuconfig
   (`CONFIG_OTA_URL`) or via the web flasher:

   ```
   OTA URL:  http://<your-server>:8080/xiaozhi/ota/
   ```

3. Power on. The device will:
   - `POST /xiaozhi/ota/` with `Device-Id` (MAC) + `Client-Id` (uuid)
   - receive an `activation.code` (6 digits) and display/speak it
4. In the VoxMate console → **设备 → 绑定设备**, enter the 6-digit code.
5. The device polls `/xiaozhi/ota/activate`, gets `200`, re-runs OTA and
   connects the WebSocket at `ws://<server>:8080/xiaozhi/v1/`.

That is the full onboarding flow. From then on the device supports:

- wake word + push-to-talk conversation (`hello` / `listen` / Opus frames)
- subtitles and emotions (`stt` / `llm` / `tts.sentence_start`)
- device-side MCP tools (`self.*` — lamp, speaker, GPIO, ...)
- server push (`notify` / `alert` / `system` / `custom`)

## Option B — build your own client

Any client that implements the following is a valid VoxMate device.

### 1. OTA bootstrap

```http
POST /xiaozhi/ota/
Device-Id: <mac>            # e.g. 02:00:00:00:00:01
Client-Id: <uuid v4>        # persist once, never change
Content-Type: application/json

{ "version": 2, "application": {"version": "1.0.0"}, "board": {"type": "my-board"} }
```

Response (subset): `websocket.url`, `websocket.token`, `server_time`,
`firmware`, optional `activation` (code/challenge) while unbound.

### 2. WebSocket session

```http
GET /xiaozhi/v1/  (Upgrade: websocket)
Authorization: Bearer <token>
Device-Id: <mac>
Client-Id: <uuid>
Protocol-Version: 1
```

Send `hello` (see `docs/protocol.md`), wait for the server `hello` with a
`session_id`, then:

- binary frames = Opus audio (16 kHz mono up / 24 kHz down by default)
- text frames = JSON control messages

If you declare `"features": {"mcp": true}` in `hello`, the server will send
a `tools/list` JSON-RPC request; answer with your local tool list and then
serve incoming `tools/call` requests.

### 3. Minimal reference (Python)

A desktop client for development is included at
`clients/python/dev_client.py`: it performs OTA, opens the WebSocket,
reports two fake MCP tools and prints every server message. Use it to
verify your deployment before touching real hardware.

## Notes on production transports

The upstream project also defines an MQTT + UDP transport for production
(AES-encrypted Opus over UDP, control over MQTT). VoxMate v1 ships the
WebSocket transport only; the protocol layer (`internal/protocol`) is
transport-agnostic, so adding MQTT+UDP is an incremental server change
without touching the console or MCP gateway.
