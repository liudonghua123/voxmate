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

## WebSocket session lifecycle

1. Handshake headers: `Authorization: Bearer <token>`, `Device-Id`, `Client-Id`,
   optional `Protocol-Version`.
2. Device → `hello` (version, features, audio_params).
3. Server → `hello` with `session_id` and downstream audio params
   (24 kHz Opus by default).
4. Device → `listen.start` / `listen.detect` then streams binary Opus frames.
5. Device → `listen.stop` → server runs ASR/LLM/TTS:
   - Server → `stt` (transcript)
   - Server → `tts.start`, `tts.sentence_start` (+ audio frames), `tts.stop`
6. `abort` cancels an in-flight reply.

## MCP over the device channel

All MCP traffic rides `type:"mcp"` text frames with a JSON-RPC 2.0 payload.

- `tools/list` — server asks the device after `hello` when
  `"features": {"mcp": true}`.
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
