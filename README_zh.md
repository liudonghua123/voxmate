# VoxMate

面向智能硬件的现代化多租户 AI 语音助手系统 —— Go 服务端 + 前后端分离的
React 控制台 + MCP 网关，与 [XiaoZhi AI](https://github.com/78/xiaozhi-esp32)
设备**线协议兼容**。

[English](README.md)

## 特性

- **即插即用** —— 原版 `xiaozhi-esp32` 固件把 OTA 地址指向本服务即可接入
  （OTA 引导 + WebSocket 协议 v1 + Opus 音频）。
- **多租户** —— 所有资源按租户隔离；每个租户独立的 MCP API Key（可轮换）。
- **MCP 网关** —— 双向：设备端工具（固件上报）与云端工具（HTTP 代理 / 内置实现）
  统一汇聚，通过 streamable-HTTP MCP 端点（`POST /mcp`）开放给外部 Agent；
  固件也可主动发起 `tools/list` / `tools/call` 调用云端工具。
- **服务端推送** —— 向单台设备或全租户广播语音通知、告警、系统命令与自定义消息。
- **完整控制台** —— 设备、智能体（人格/模型/声音）、MCP 工具、消息推送、
  固件 OTA、实时统计；每台设备可查看对话记录。
- **国际化与主题** —— 界面文案支持中文 / English（顶栏一键切换，首访跟随浏览器），
  主题支持「跟随系统 / 浅色 / 深色」三态，选择写入 localStorage 并在首屏渲染前生效，
  刷新不闪烁。
- **可插拔 AI 管道** —— OpenAI 兼容 LLM（流式）、HTTP ASR/TTS 接口；
  不配任何 Key 时以离线回声模式运行，开箱即可联调。
- **固件仿真器** —— 控制台「虚拟设备」与 `cmd/fwsim` 共用一套 ESP32 固件仿真内核：
  完整 OTA 激活流程、有状态的 LED/音量/屏幕/GPIO 外设、8 个 `self.*` MCP 工具、
  实时事件流（SSE），无实体硬件即可端到端测试。

## 目录结构

```
voxmate/
├── server/          # Go 后端（Gin + GORM + Gorilla WebSocket）
│   ├── cmd/server/  # 入口
│   ├── cmd/fwsim/   # 独立固件仿真器 CLI
│   ├── cmd/devclient/ # 协议自测客户端
│   └── internal/    # config/model/store/auth/protocol/hub/
│                    # device（WS 会话）/llm/mcpgw/ota/push/simulator/api
├── web/             # React 控制台（Vite）
├── firmware/        # ESP-IDF 固件（OTA v2 + WS/MCP + self.* 设备工具）
├── clients/python/  # 开发用设备客户端（模拟 ESP32）
├── docs/            # 架构、协议、ESP32 接入、固件仿真器指南
├── Dockerfile
└── docker-compose.yml
```

## 快速开始

### Docker

```bash
docker compose up --build
# 控制台: http://localhost:8080  （ops@qingyou.dev / admin123）
```

### 本地开发

```bash
# 服务端（http://localhost:8080）
cd server
go run ./cmd/server

# 控制台开发服务器（http://localhost:5173，代理 /api）
cd web
npm install
npm run dev
```

### 接入设备

1. 将 xiaozhi-esp32 固件的 OTA 地址指向
   `http://<服务器>:8080/xiaozhi/ota/`，或运行模拟设备（推荐，复用 Go 模块依赖，零额外安装）：

   ```bash
   cd server
   go run ./cmd/devclient -mac 02:00:00:00:00:01 -client <设备 UUID> -test
   ```

   Python 版模拟客户端也保留在 `clients/python/dev_client.py`（需 `pip install websockets requests`）。

2. 设备显示 6 位激活码 —— 在控制台「设备 → 绑定设备」中输入。
3. 设备上线，其 `self.*` MCP 工具会出现在「MCP 工具」和 `/mcp` 端点中。

### 端到端自测

`devclient -test` 会打印带时间戳的协议时间线，并断言 8 项：hello 握手、MCP `tools/list` 上报、STT、TTS `start`/`sentence_start`/`stop`、服务端推送送达、MCP `tools/call` 路由到设备。配合 `-idle 45s` 可在设备在线窗口内通过 REST / MCP 触发推送与工具调用，全部通过时退出码为 0。

### Go 自动化测试

```bash
cd server
go test ./...     # 7 个包：api、device、hub、mcpgw、ota、push、simulator
go vet ./...
```

测试使用独立临时 SQLite 数据库与真实 WebSocket 连接对，覆盖跨租户隔离、
推送校验与送达、MCP 云端/设备工具路由、RPC 生命周期清理、设备→云端 MCP 调用、
OTA 激活码单次使用、仿真器状态与工具执行。`go test -race` 需要 `CGO_ENABLED=1`
及 C 编译器（`gcc`）。

### 固件仿真器（无硬件测试）

控制台「虚拟设备」可直接启动/操控虚拟固件；也可运行独立 CLI：

```bash
cd server
go build -o fwsim.exe ./cmd/fwsim
./fwsim.exe -demo -bind ops@qingyou.dev:admin123   # 自动完成 OTA→激活→对话→TTS
./fwsim.exe                                        # 交互模式：输入文本即说话
```

详见 [固件仿真器指南](docs/simulator.md)。

### 在 Agent 中调用（MCP）

```bash
curl -X POST http://localhost:8080/mcp \
  -H "Content-Type: application/json" \
  -H "X-API-Key: <租户 API Key>" \
  -d '{"jsonrpc":"2.0","id":1,"method":"tools/list"}'
```

设备工具以 `device[<mac>].<tool>` 形式暴露，调用会被网关路由到对应在线设备。

## 配置

全部通过环境变量配置，见 `server/internal/config/config.go` 与
`docker-compose.yml`。关键项：

| 变量 | 默认值 | 说明 |
|---|---|---|
| `VOXMATE_ADDR` | `:8080` | 监听地址 |
| `VOXMATE_JWT_SECRET` | 开发值 | **生产环境必须修改** |
| `VOXMATE_DEVICE_TOKEN` | `dev-device-token` | 设备 Bearer 令牌 |
| `VOXMATE_LLM_*` | — | OpenAI 兼容对话接口 |
| `VOXMATE_ASR_URL` / `VOXMATE_TTS_URL` | — | 语音管道接口 |
| `VOXMATE_WEB_DIR` | `web` | 单二进制模式下控制台静态目录 |
| `VOXMATE_ACTIVATION_HMAC_KEY` | — | 可选：严格校验上游 v2 序列号激活证明 |

## 文档

- [架构设计](docs/architecture.md)
- [API 与 MCP 接口参考](docs/api.md)
- [设备协议](docs/protocol.md)
- [ESP32 接入指南](docs/esp32-client.md)
- [固件仿真器指南](docs/simulator.md)
- [上游 ESP32 固件配置对照分析](docs/esp32-firmware-config.md)

## 控制台说明

Web 控制台为 Vite + React 单页应用，服务端在 `VOXMATE_WEB_DIR` 指向构建产物时
会以单二进制方式托管它；开发时用 `npm run dev`（5173 端口，`/api` 代理到 8080）。

### 国际化与主题

| 能力 | 说明 |
| --- | --- |
| 语言 | 中文 / English，顶栏「翻译」图标切换；首次访问按 `navigator.language` 判定（中文 → 中文，否则英文） |
| 主题 | 「跟随系统 / 浅色 / 深色」，顶栏显示器/太阳/月亮图标切换；`system` 会实时跟随 `prefers-color-scheme` 变化 |
| 持久化 | `localStorage` 键：`vxm.locale`（zh / en）、`vxm.theme`（system / light / dark） |
| 防闪烁 | `index.html` 内联脚本在首帧前解析主题与语言并写入 `<html data-theme lang>` |

文案集中在 `web/src/i18n/messages.js`（扁平 dot-key 词典，支持 `{name}` 插值），
组件通过 `useI18n()` 拿到 `t(key, vars)`；新增语言只需再加一份字典。
日期时间按当前语言本地化渲染（`zh-CN` / `en-US`）。

## 与上游 xiaozhi-esp32 的关系

本仓库是**服务端的独立实现**，不 fork 固件。设备侧能力（离线唤醒、AEC、
Opus 编解码、屏幕表情）由上游固件或任何兼容客户端提供；VoxMate 负责
引导/激活、会话、ASR/LLM/TTS 编排、MCP 工具编排、多租户与推送。
MQTT+UDP 生产传输在上游协议中定义，本实现 v1 先提供 WebSocket 传输，
协议层与传输层解耦，可增量扩展。

## License

MIT
