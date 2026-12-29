# Device Protocol Reference

VoxMate speaks the XiaoZhi AI WebSocket protocol v1. The canonical Go types
live in `server/internal/protocol/protocol.go`. For the upstream spec see
[78/xiaozhi-esp32/docs/websocket.md](https://github.com/78/xiaozhi-esp32/blob/main/docs/websocket.md).

## Endpoints

| Endpoint | Direction | Purpose |
|---|---|---|
| `POST /xiaozhi/ota/` | device → server | bootstrap, activation code, firmware |
| `POST /xiaozhi/ota/activate` | device → server | poll binding state (202 pending / 200 bound) |
| `GET /xiaozhi/v1/` | device ⇄ server | WebSocket session (audio + JSON control) |
| `POST /mcp` | agent → server | MCP streamable-HTTP (X-API-Key auth) |
| `/api/v1/*` | console → server | admin REST API (JWT) |

## OTA bootstrap (upstream version-2 layout)

`POST /xiaozhi/ota/` requires `Device-Id` (MAC) and `Client-Id` (persistent
UUID v4). VoxMate also records `User-Agent` (`BOARD_NAME/version`, used as a
fallback for board/version), `Accept-Language`, `Activation-Version` and
`Serial-Number`. The v2 body may carry `chip_model_name`, `flash_size`,
`partition_table`, `ota.label`, `board.type/name/manufacturer`,
`application.elf_sha256/idf_version` and `protocol.features`; all of them are
persisted on the device record and used for firmware matching and capability
negotiation. See [esp32-firmware-config.md](esp32-firmware-config.md) for the
full upstream configuration analysis.

The response **omits `mqtt`** so upstream firmware selects WebSocket. It
contains `websocket` (url/token), `server_time` (timestamp + timezone_offset),
`firmware` (version/url, optional `force: 1`) and, while unbound, `activation`
(code/message/challenge).

`POST /xiaozhi/ota/activate` returns `202` while pending and `200` once bound.
With `Activation-Version: 2` the body is
`{algorithm, serial_number, challenge, hmac}`; VoxMate validates the format
and challenge, records the proof, and — when `VOXMATE_ACTIVATION_HMAC_KEY` is
set — verifies
`HMAC-SHA256(key=SHA256("<key>:<serial>"), msg=challenge)` as 64 lowercase hex.
The proof never self-activates a device; console binding is still required.

## WebSocket session lifecycle

1. Handshake headers: `Authorization: Bearer <token>`, `Device-Id`, `Client-Id`,
   optional `Protocol-Version`.
2. Device → `hello` (version, features, audio_params).
3. Server → `hello` with `session_id`, `features: {"mcp":true,"mcp_20260728":true}`
   and downstream audio params (24 kHz Opus by default).
   If hello omits features, the capability map stored from the OTA request
   (`protocol.features`) is used.
4. Device → `listen.start` / `listen.detect` then streams binary Opus frames.
5. Device → `listen.stop` → server runs ASR/LLM/TTS:
   - Server → `stt` (transcript)
   - Server → `tts.start`, `tts.sentence_start` (+ audio frames), `tts.stop`
6. `abort` cancels an in-flight reply.

## MCP over the device channel

All MCP traffic rides `type:"mcp"` text frames with a JSON-RPC 2.0 payload.

- `server/discover` — modern firmware (`features.mcp_20260728`) gets a bounded
  discovery request carrying `params._meta` (protocolVersion `2026-07-28`).
  A `-32601` answer or a timeout falls back to the legacy request format.
- `tools/list` — catalog prefetch after hello (modern requests carry
  `params._meta`); the device's answer caches its advertised tools.
- `tools/call` — server → device, answered with a JSON-RPC `result`.

Cloud tools (DB-defined, HTTP-proxied or builtin) and device tools are merged
on the external `/mcp` endpoint; device tools are namespaced
`device[<mac>].<tool>`. Only tools advertised by the firmware may be invoked.

The channel is bidirectional: firmware may also send `tools/list` /
`tools/call` to the server to invoke its tenant's cloud tools, and receives a
JSON-RPC response on the same `type:"mcp"` frame. See [api.md](api.md) for
REST/MCP examples and [architecture.md](architecture.md#mcp-model) for routing.

## Server push messages

| Type | Payload | Device behaviour |
|---|---|---|
| `notify` | `{state, text}` | play/subtitle an async voice notice |
| `alert` | `{status, message, emotion}` | show alert + emotion |
| `system` | `{command}` | e.g. `reboot` |
| `custom` | any JSON | app-specific |
