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

### 3. Native ESP-IDF firmware (`firmware/`)

VoxMate ships an ESP-IDF firmware project under `firmware/` that implements the
upstream four-layer configuration model (`Kconfig.projbuild`,
`sdkconfig.defaults*`, `partitions/v2/*.csv`, `boards/*/config.{h,json}`) and
talks directly to this server:

- **OTA v2 request**: full `flash_size`, `chip_info`, `application.*`,
  `partition_table`, `ota.label`, `board.*`, `display` and `protocol.features`
  (`mcp`, `mcp_20260728`, `aec`, `glyph_push`, `udp_probe: false`).
- **Identity headers**: `Device-Id`, persistent UUID v4 `Client-Id`,
  `User-Agent`, `Accept-Language`, `Activation-Version`, optional `Serial-Number`.
- **Activation & upgrade**: 6-digit code display, `POST /xiaozhi/ota/activate`
  polling (v1 / v2 HMAC proof), inactive-slot OTA flashing with rollback.
- **WebSocket v1**: `hello` with capability bits, `server/discover` /
  `tools/list` / `tools/call` for the 8 `self.*` device tools, server push
  (`notify` / `alert` / `system` / `custom`), subtitles and `abort`.

Build with ESP-IDF `release/v6.1` (6.1.1). `main/idf_component.yml` pulls
`espressif/cjson` and `espressif/esp_websocket_client` from the ESP Component
Registry (v6.1 no longer bundles them); `dependencies.lock` pins resolved
versions. Verified with `idf.py set-target esp32s3` + `idf.py build`:
868/868 targets, `voxmate.bin` 932,432 bytes (77% of the 4,128,768-byte OTA slot free).

```bash
cd firmware
idf.py set-target esp32s3     # or esp32c3 for voxmate-mini / 4m.csv
idf.py menuconfig             # VoxMate Assistant -> OTA URL, board, language
idf.py build
idf.py -p COMx flash monitor  # requires a connected ESP32-S3 board on COMx
```

Flashing requires an ESP32-S3 (or ESP32-C3) board attached to a serial port;
`idf.py flash` without hardware reports `No esp32s3 device found`. Before
flashing, set `CONFIG_WIFI_SSID` / `CONFIG_WIFI_PASSWORD` in `menuconfig` or
store `wifi_ssid` / `wifi_password` in NVS, and point `CONFIG_OTA_URL` at your
VoxMate server (default `http://localhost:8080/xiaozhi/ota/`).

Without an ESP-IDF toolchain, host-side checks still validate the C++ sources,
configuration layers and the live OTA contract:

```bash
cd firmware
bash tools/check_syntax.sh    # clang++ -fsyntax-only against ESP-IDF API stubs
python3 tools/check_config.py # Kconfig / sdkconfig / partitions / board config
python3 tools/ota_contract_test.py  # compiles portable OTA code and POSTs to :8080
```

### 4. Minimal reference (Python)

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
