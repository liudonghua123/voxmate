# API Reference

VoxMate exposes three interfaces on the same HTTP port (default `:8080`):

| Interface | Endpoint prefix | Auth | Used by |
|---|---|---|---|
| Console REST | `/api/v1/*` | `Authorization: Bearer <JWT>` | Web console / admin integrations |
| External MCP | `POST /mcp` | `X-API-Key: <tenant API key>` | AI agents / MCP clients |
| Device protocol | `/xiaozhi/ota/`, `/xiaozhi/v1/` | `Authorization: Bearer <VOXMATE_DEVICE_TOKEN>` + `Device-Id` / `Client-Id` | ESP32 firmware & simulators |

Every resource is tenant-scoped. The tenant ID comes from the JWT claim `tid`
(REST) or the tenant's API key (MCP), never from request parameters. See
[architecture.md](architecture.md) for isolation details and
[protocol.md](protocol.md) for the device wire format.

## 1. Console REST API

### Authentication

```http
POST /api/v1/auth/login
Content-Type: application/json

{"email": "ops@qingyou.dev", "password": "admin123"}
```

Response: `200 OK` with `{"token": "<JWT>"}`. Send the token as
`Authorization: Bearer <token>` on all other `/api/v1` routes. Tokens expire
after `VOXMATE_JWT_EXPIRE_HOUR` hours (default 72).

### Endpoint index

| Method | Path | Purpose |
|---|---|---|
| GET | `/api/v1/me` | Current user & tenant |
| GET | `/api/v1/stats` | Tenant counters (devices, online, agents, tools, pushes) |
| GET | `/api/v1/tenants` | Tenants visible to the caller |
| POST | `/api/v1/tenants` | Create tenant + owner user (transactional) |
| POST | `/api/v1/tenants/:id/rotate-key` | Rotate a tenant's MCP API key |
| GET | `/api/v1/devices` | List tenant devices (with online state & reported tools) |
| PUT | `/api/v1/devices/:id` | Rename device / assign one of your agents |
| DELETE | `/api/v1/devices/:id` | Delete device (disconnects live session) |
| POST | `/api/v1/devices/bind` | Bind a device using its 6-digit activation code |
| GET | `/api/v1/devices/:id/conversations` | Last 100 conversation turns |
| GET | `/api/v1/devices/:id/ota-preview` | Next OTA decision from the stored v2 identity |
| GET | `/api/v1/agents` | List agents |
| POST | `/api/v1/agents` | Create agent |
| PUT | `/api/v1/agents/:id` | Update agent |
| DELETE | `/api/v1/agents/:id` | Delete agent |
| GET | `/api/v1/mcp/tools` | Cloud tools + online devices' advertised tools |
| POST | `/api/v1/mcp/tools` | Create cloud tool (`kind`: `http` or `builtin`) |
| PUT | `/api/v1/mcp/tools/:id` | Update cloud tool |
| DELETE | `/api/v1/mcp/tools/:id` | Delete cloud tool |
| POST | `/api/v1/mcp/tools/:id/test` | Execute a cloud tool with `{"arguments": {...}}` |
| POST | `/api/v1/push` | Send a push to one device or broadcast |
| GET | `/api/v1/push` | Last 100 push messages |
| GET | `/api/v1/firmware` | Firmware releases |
| POST | `/api/v1/firmware` | Register firmware (`board`, `version`, `url`, ...) |
| DELETE | `/api/v1/firmware/:id` | Delete firmware release |
| GET | `/api/v1/simulator` | List virtual devices |
| POST | `/api/v1/simulator` | Boot a virtual firmware device |
| GET | `/api/v1/simulator/:id` | State snapshot + last 100 events |
| GET | `/api/v1/simulator/:id/events` | SSE telemetry stream (replays last 30 events) |
| POST | `/api/v1/simulator/:id/command` | Drive virtual firmware |
| DELETE | `/api/v1/simulator/:id` | Stop & remove virtual device |

### Create a tenant

```http
POST /api/v1/tenants
Authorization: Bearer <token>
Content-Type: application/json

{
  "name": "Acme Labs",
  "slug": "acme",
  "owner_email": "owner@acme.dev",
  "owner_password": "at-least-8-chars"
}
```

`owner_password` is optional; when omitted a random one is generated and
returned **once** as `owner_password` in the response (only its bcrypt hash is
stored). The response also includes the tenant's `api_key`.

### Server push

```http
POST /api/v1/push
Authorization: Bearer <token>
Content-Type: application/json

{"device_id": 1, "type": "notify", "payload": "{\"text\":\"Meeting starts now\"}"}
```

- `device_id`: target device ID. Omit or set `0` to **broadcast** to all online
  devices of the tenant.
- `type`: one of `notify`, `alert`, `system`, `custom` (any other value is
  rejected before persistence).
- `payload`: JSON-encoded string, max 16 KB. Shape depends on `type`:

| Type | Payload fields | Wire effect |
|---|---|---|
| `notify` | `{"text": "..."}` | `state: "sentence_start"` spoken subtitle |
| `alert` | `{"status": "...", "message": "...", "emotion": "..."}` | Alert frame + LED/display on simulator |
| `system` | `{"command": "reboot"}` | System command (reconnect on simulator) |
| `custom` | any JSON object | Custom frame passed through to firmware |

Response `201 Created` returns the persisted `PushMessage` with `status`:
`delivered` (at least one online device received it) or `pending`.

### Firmware releases

```http
POST /api/v1/firmware
Authorization: Bearer <token>
Content-Type: application/json

{
  "board": "kevin-c3",
  "version": "2.6.3",
  "url": "https://cdn.example.com/kevin-c3/2.6.3.bin",
  "force": false,
  "chip": "esp32c3",
  "flash_size": 4194304,
  "board_name": "kevin-c3",
  "app_size": 1900000
}
```

`board`, `version` and `url` are required. The optional constraint fields are
matched against the device's v2 OTA request: `chip` (`chip_model_name`),
`flash_size` (bytes), `board_name` (`board.name`) and `app_size` (binary bytes,
must not exceed the inactive OTA partition size). Empty/zero means "any".
The console takes Flash/image sizes in MB and converts them to bytes.
`force: true` ignores the version comparison and returns
`firmware.force: 1` to the device. Only the newest compatible release for the
device's tenant and board is considered.

### Device diagnostics & OTA preview

`GET /api/v1/devices` returns the full upstream v2 identity persisted at the
device's last OTA check-in: `chip_model`, `flash_size`, `partition_table` (JSON
array), `ota_label`, `board_name`, `manufacturer`, `elf_sha256`, `idf_version`,
`features` (JSON map), `user_agent`, `language`, `activation_version`,
`serial_number` and `activation_proof`.

`GET /api/v1/devices/:id/ota-preview` evaluates firmware matching without a
live OTA request, using that stored identity:

```json
{
  "board": "kevin-c3",
  "current_version": "2.6.1",
  "firmware": {"version": "2.6.3", "url": "https://cdn.example.com/2.6.3.bin"},
  "will_upgrade": true,
  "inactive_partition_size": 4128768,
  "compatible_count": 1,
  "total_count": 2
}
```

`firmware` is exactly what the next `POST /xiaozhi/ota/` would return.
`inactive_partition_size` is derived from the reported partition table and the
active `ota.label` (`0` means the device never reported one). `compatible_count`
/ `total_count` count the tenant's releases for this board that pass the
chip/flash/board/image-size constraints. This drives the console's device
diagnostics drawer and lets an operator check which devices a release will
reach before publishing. Tenant-scoped: a device outside the caller's tenant
returns `404`.

### Virtual device commands

`POST /api/v1/simulator/:id/command` accepts `{"command": "...", "text": "..."}`:

| Command | Effect |
|---|---|
| `say` | Speak `text` through `listen.detect` → `listen.start` → STT/LLM/TTS |
| `wake` | Send `listen.detect` with wake word (`text`, default `小智小智`) |
| `abort` | Cancel in-flight reply |
| `reboot` | Trigger a real OTA/WS reconnect |
| `start` / `stop` | Resume / pause the firmware loop |

`GET /api/v1/simulator/:id/events` streams `data: <event-json>\n\n` frames
(SSE) with a 15 s keepalive. See [simulator.md](simulator.md).

### Errors

REST errors use `{"error": "<message>"}` with HTTP `400` (invalid input,
unknown push type, foreign device), `401` (missing/invalid token), `404`
(resource not found in tenant), `409` (duplicate tenant/slug), or `503`
(simulator disabled).

## 2. MCP endpoint (for external agents)

`POST /mcp` implements JSON-RPC 2.0 over streamable HTTP with MCP
`initialize`, `tools/list` and `tools/call`.

```bash
curl -X POST http://localhost:8080/mcp \
  -H "Content-Type: application/json" \
  -H "X-API-Key: vxm_qingyou_demo_key" \
  -d '{"jsonrpc":"2.0","id":1,"method":"tools/list"}'
```

Tool names:

- **Cloud tools** use their configured name (`kind=http` proxies to an
  http/https endpoint with a 10 s timeout; `kind=builtin` runs server-side,
  e.g. `device.say`).
- **Device tools** are advertised by online firmware over the WebSocket and
  exposed as `device[<mac>].<tool>`. Only tools the device actually reported
  may be called; the gateway routes `tools/call` to that live session and
  returns the device's JSON-RPC result.

```bash
curl -X POST http://localhost:8080/mcp \
  -H "Content-Type: application/json" \
  -H "X-API-Key: vxm_qingyou_demo_key" \
  -d '{"jsonrpc":"2.0","id":2,"method":"tools/call","params":{
        "name":"device[02:00:00:00:00:01].self.led.set_state",
        "arguments":{"on":true,"color":"#ff5500","brightness":85}}}'
```

A missing or unknown `X-API-Key` returns `401`; JSON-RPC errors return
`{"jsonrpc":"2.0","id":...,"error":{"code":...,"message":...}}`. Device
sessions also call cloud tools in the reverse direction — see
[architecture.md](architecture.md#mcp-model).

## 3. Device endpoints (summary)

| Method | Path | Purpose |
|---|---|---|
| POST | `/xiaozhi/ota/` | OTA bootstrap, 6-digit activation code, firmware info |
| POST | `/xiaozhi/ota/activate` | Activation polling (`202` pending / `200` bound) |
| GET | `/xiaozhi/v1/` | WebSocket upgrade for audio + JSON control + MCP |

Full headers, frames and lifecycle: [protocol.md](protocol.md) and
[esp32-client.md](esp32-client.md).
