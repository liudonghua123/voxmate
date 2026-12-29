# VoxMate Architecture

VoxMate is a modern re-implementation of the XiaoZhi AI assistant system
(hardware client + cloud server), with a Go backend, a separated React
console, multi-tenant isolation and a first-class MCP gateway.

## System overview

```
                 ┌────────────────────────────┐
   ESP32 client  │  stock xiaozhi-esp32 fw    │
   (or any       │  - wake word (ESP-SR)      │
   xiaozhi-      │  - Opus codec / AEC        │
   compatible    │  - device-side MCP tools   │
   device)       └───────────┬────────────────┘
                             │  1. POST /xiaozhi/ota/   (bootstrap + activation)
                             │  2. WS   /xiaozhi/v1/    (hello/listen/Opus/mcp)
                             ▼
┌──────────────────────────────────────────────────────────────────┐
│                       VoxMate Server (Go)                        │
│                                                                  │
│  ┌─────────┐   ┌──────────────┐   ┌──────────────┐  ┌─────────┐ │
│  │ ota     │   │ device       │   │ mcpgw        │  │ push    │ │
│  │ handler │   │ WS protocol  │   │ MCP gateway  │  │ service │ │
│  └────┬────┘   │ (xiaozhi v1) │   │  /mcp        │  └────┬────┘ │
│       │        └──────┬───────┘   └──────┬───────┘       │      │
│       │               │                  │               │      │
│       │        ┌──────▼──────────────────▼───────────────▼────┐ │
│       │        │ hub: live device sessions, push routing     │ │
│       │        └──────────────────────┬──────────────────────┘ │
│       │                               │                        │
│  ┌────▼───────────────────────────────▼─────┐   ┌────────────┐ │
│  │ store (SQLite/GORM, tenant-scoped)       │   │ llm layer  │ │
│  │ tenant/user/agent/device/tool/push/...   │   │ ASR/LLM/TTS│ │
│  └──────────────────────────────────────────┘   └────────────┘ │
└───────────────▲───────────────────────────────▲────────────────┘
                │ REST /api/v1 (JWT)            │ JSON-RPC (X-API-Key)
        ┌───────┴────────┐              ┌───────┴─────────┐
        │ React console  │              │ external agents │
        │ (Vite, SPA)    │              │ (MCP clients)   │
        └────────────────┘              └─────────────────┘
```

## Multi-tenancy

- Every business table carries `tenant_id`; all REST queries are scoped by
  the JWT claim `tid`.
- A device is auto-registered into the bootstrap tenant on first OTA call
  and re-assigned to the operator's tenant when bound by activation code.
- External MCP access is keyed by a per-tenant `api_key` (rotatable in the
  console), so each tenant sees only its own cloud tools and online devices.

## Conversation pipeline

1. Device says wake word → firmware streams Opus frames and sends
   `listen.detect` / `listen.start`.
2. Server buffers frames until `listen.stop`, runs ASR → emits `stt`.
3. Server builds the message list (agent system prompt + last 10 turns)
   and streams the LLM completion.
4. At each sentence boundary the server emits `tts.sentence_start`
   (subtitle) and, when TTS is configured, streams audio to the device.
5. `tts.stop` returns the device to listening/idle.

## MCP model

- **Device-side tools**: firmware reports `tools/list` over the same
  WebSocket (`type:"mcp"`, JSON-RPC 2.0 payload). The hub caches them per
  session; cloud `tools/call` frames are routed back with response matching.
  Only tools the firmware actually advertised may be invoked; pending RPC
  channels are always unregistered on timeout or disconnect.
- **Cloud-side tools**: defined per tenant in the DB. `kind=http` tools are
  proxied to http/https endpoints with a 10s client timeout; `kind=builtin`
  tools run server-side (e.g. `device.say` pushes a spoken notification).
- **Device-initiated calls**: firmware may send `tools/list` / `tools/call`
  to the server; the device session resolves them against the tenant's cloud
  tools and returns a JSON-RPC response.
- **External agents** reach both through `POST /mcp` (MCP streamable-HTTP,
  single endpoint): `initialize`, `tools/list`, `tools/call`. Device tools
  appear namespaced as `device[<mac>].<tool>`.

## Server push

`push.Service` turns console/API requests into wire messages:
`notify` (spoken notification), `alert`, `system` (reboot etc.) and
`custom`. Broadcast or single-device, persisted with delivery status.
