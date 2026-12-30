# xiaozhi-esp32 固件配置参考分析（对照 VoxMate）

> 调研基线：`78/xiaozhi-esp32` main 分支，commit `ae51d13`（2026-12-29），
> `PROJECT_VER 2.6.1`。本文只做配置层分析与对照，不修改上游固件。

## 1. 结论先行

上游固件配置分成 **四层**，其中只有第 4 层（OTA 下发）与服务端直接相关：

| 层 | 载体 | 决定什么 | VoxMate 是否需要关心 |
|---|---|---|---|
| ① 编译期功能开关 | `main/Kconfig.projbuild` + `menuconfig` | OTA URL、语言、板型、唤醒词、AEC、配网、显示 | 只需提供 `CONFIG_OTA_URL` 指向自己的服务 |
| ② SDK / 芯片默认值 | `sdkconfig.defaults*` | Flash/分区表/PSRAM/LVGL/mbedTLS 优化 | 否（烧录侧） |
| ③ 板级硬件定义 | `main/boards/*/config.h`、`config.json` | GPIO、采样率、屏幕、板身份与构建变体 | 固件 OTA 匹配时需要 `board.type/name` |
| ④ 运行时下发 | OTA 响应 + NVS（`wifi`/`mqtt`/`websocket`） | 传输方式、凭证、激活、固件升级 | **是，VoxMate 的核心对接面** |

**关键结论**：接 VoxMate 不需要 fork 固件，只要把 `CONFIG_OTA_URL`
改成 `http://<host>:8080/xiaozhi/ota/`。上游 `docs/custom-board.md` 明确警告
不要覆盖已有板型配置，因为 OTA 会用板身份匹配并可能把自定义固件刷回官方版。

## 2. 编译期配置（Kconfig）

`main/Kconfig.projbuild` 共 1282 行，主菜单 `Xiaozhi Assistant`，主要 choice：

- `CONFIG_OTA_URL`：默认 `https://api.tenclass.net/xiaozhi/ota/`，**唯一必须改的配置**。
- `FLASH_*_ASSETS` / `CUSTOM_ASSETS_FILE`：默认资源、自定义资源或表情资源。
- `LANGUAGE_*`：41 种界面语言，默认 `en-US`；由 `scripts/build.py --language` 统一设置。
- `BOARD_TYPE`：`choice` 从第 126 行到 697 行，覆盖 70+ 板型；按 `IDF_TARGET_*` 给默认值。
- 显示类 choice：`DISPLAY_OLED_TYPE`、`DISPLAY_LCD_TYPE`、`DISPLAY_STYLE` 等，按板型分支。
- `WAKE_WORD_TYPE`：`DISABLED` / `USE_ESP_WAKE_WORD`（C3/C5/C6、带 PSRAM 的 ESP32）/
  `USE_AFE_WAKE_WORD`（S3/P4/S31 + PSRAM）/ `USE_CUSTOM_WAKE_WORD`（Multinet）。
  配套 `CUSTOM_WAKE_WORD`（拼音，如 `xiao tu dou`）、`CUSTOM_WAKE_WORD_THRESHOLD`（默认 20，
  越小越灵敏）、`WAKE_WORD_DISPLAY_NAME`、`WAKE_WORD_MODEL_ID`、`SEND_WAKE_WORD_DATA`、
  `WAKE_WORD_DETECTION_IN_LISTENING`（允许对话中再唤醒打断）。
- 音频：`USE_AUDIO_PROCESSOR`（AFE 上行 + AEC/VAD）、`USE_DEVICE_AEC`（仅白名单板型）、
  `USE_SERVER_AEC`（实验）、`USE_AUDIO_DEBUGGER` + `AUDIO_DEBUG_UDP_SERVER`。
- 配网：`USE_HOTSPOT_WIFI_PROVISIONING`（默认 y）/ `USE_ESP_BLUFI_WIFI_PROVISIONING`
  （IDF 6 的 PSA Crypto BluFi，要求 ffdhe3072 + SHA-256 + AES-CTR）。
- `RECEIVE_CUSTOM_MESSAGE`：允许服务端下发 custom 消息（默认 n），**对应 VoxMate 的 custom 推送**。
- 网络：`XIAOZHI_NETWORK_TYPE`（仅 P4-NANO 板可在 WiFi / Ethernet 间选）。

## 3. SDK 默认值与芯片变体

`idf_component.yml` 要求 `idf: >=6.0.1`（README 推荐 `release/v6.1`，**IDF 5.x 已不支持**），
锁定 `espressif/esp-sr ==2.4.7`、`lvgl/lvgl ~9.5.0`，另有大量按 target / Kconfig 条件引入的
显示与触摸驱动。

`sdkconfig.defaults` 基础项：size 优化、关闭 C++ 异常/RTTI、bootloader 性能优化与
APP rollback、16MB flash、`CONFIG_PARTITION_TABLE_CUSTOM_FILENAME="partitions/v2/16m.csv"`、
看门狗 10s、mbedTLS 动态缓冲、LVGL 9 精简（关闭 chart/list/menu 等控件）、FATFS UTF-8 长名。

芯片变体要点：

| 变体 | 覆盖内容 |
|---|---|
| `esp32` | 4MB flash、`partitions/v2/4m.csv`、WDT 20s |
| `esp32c3` | `16m_c3.csv`、静态/动态 RX buffer 降到 3/6、关 IPv6、关 WPA3 |
| `esp32c5` / `c6` | QIO、`c3` 分区表，C5 240MHz |
| `esp32s3` | QIO/240MHz、OCT PSRAM 80M、`LV_MEM_SIZE_KILOBYTES=1024`、camera DMA 限制 |
| `esp32p4` | SPIRAM XIP、`CONFIG_SLAVE_IDF_TARGET_ESP32C6`（Hosted 协处理器）、1000Hz FreeRTOS |
| `esp32s31` | 320MHz、OCT PSRAM 200M |

分区表 `partitions/v2/16m.csv`：`nvs(0x9000,16K)` → `otadata` → `phy_init` →
`ota_0(0x20000,0x3f0000)` → `ota_1(同尺寸)` → `assets(spiffs,0x800000,8M)`。
OTA 升级写非活动分区，校验后切 boot，回滚由 bootloader 保证。

## 4. 板级配置

`main/boards/` 下 187 个文件，含 25 个 `config.json`、25 个 `config.h`。

`config.h` 定义硬件宏（以 `bread-compact-wifi` 为例）：
`AUDIO_INPUT_SAMPLE_RATE 16000`、`AUDIO_OUTPUT_SAMPLE_RATE 24000`、
I2S simplex/duplex 引脚、`BUILTIN_LED_GPIO`、`BOOT_BUTTON_GPIO`、`DISPLAY_SDA/SCL_PIN`、
`DISPLAY_WIDTH/HEIGHT`、`DISPLAY_MIRROR_X/Y`、以及一个 MCP 测试用的 `LAMP_GPIO`。

`config.json` 定义**兼容性敏感的身份与构建变体**：

```json
{
  "type": "bread-compact-wifi",
  "target": "esp32s3",
  "builds": [{
    "name": "bread-compact-wifi",
    "sdkconfig_append": ["CONFIG_OLED_SSD1306_128X32=y"]
  }]
}
```

- `type` / `name` 只能用小写字母、数字、`.`、`-`；发布后必须保持稳定。
- `sdkconfig_append` 只放真正的板级覆盖（Flash 大小、分区表、面板型号、AEC 等），
  不要重复项目/芯片默认值；**禁止**在板级配置里选语言或唤醒词模型。
- `scripts/build.py` 参数：`board`、`--name`、`--language`、`--wake-word`、
  `--wake-word-display-name`、`--build-options-json`、`--list-boards`、
  `--list-languages`、`--list-wake-words`、`--zip`。
  它自动合并 `sdkconfig.defaults` + `sdkconfig.defaults.<target>` + `sdkconfig_append`，
  并按目标选 ESP-SR 模型（C3/C5/C6 用 `wn9s_hiesp`，其余 `wn9_hiesp`）。

## 5. 运行时配置（VoxMate 对接面）

### 5.1 OTA 请求（设备 → 服务）

`POST /xiaozhi/ota/`，必需头 `Device-Id`（MAC）、`Client-Id`（持久 UUID v4）；
另有 `User-Agent`（`BOARD_NAME/version`，可作身份兜底）、`Accept-Language`、
`Activation-Version`（1 或 2）、可选 `Serial-Number`。

请求体 `version: 2`，含 `application`（name/version/compile_time/idf_version/elf_sha256）、
`chip_model_name`/`chip_info`、`flash_size`、`partition_table`、`ota.label`、`display`、
`board`（type/name/manufacturer + 网络信息）、`protocol.features`
（`mcp`、`mcp_20260728`、`udp_probe`、`aec`、`glyph_push`）。

### 5.2 OTA 响应（服务 → 设备）与传输选择规则

| 字段 | 设备行为 |
|---|---|
| `mqtt` | `endpoint`/`client_id`/`username`/`password`/`publish_topic`，可选 `keepalive`(默认 240s) |
| `websocket` | `url`/`token`，可选 numeric `version`（音频分帧，非 MCP 版本）；无空格 token 自动加 `Bearer ` |
| `server_time` | UTC 毫秒 + `timezone_offset`（分钟，东八区 480） |
| `firmware` | `version` + `url`；空 URL 表示不升级 |
| `activation` | 可选 `code`/`message`/`challenge`；已绑定设备应省略 |

**选择规则很关键**：响应中只要出现 `mqtt` 对象（哪怕为空）就走 MQTT；
要走 WebSocket 必须**省略 `mqtt`**。字符串/数值配置按 NVS 命名空间持久化
（`wifi.ota_url`、`mqtt.*`、`websocket.*`），省略的属性保留旧值，清空需显式传空串。

激活：`POST <ota_url>activate`，v1 空 body、v2 带 HMAC-SHA256 证明；
`202` 待绑定（3s 后重试）、`200` 完成（返回 `device_id`），之后重新查 OTA。
固件升级按点分整数比较版本，支持 `firmware.force: 1` 强制覆盖。

### 5.3 MCP 能力演进

`docs/mcp-protocol.md`：现代协议（`mcp_20260728`）去掉 `initialize`，直接
`tools/list` → `tools/call`；旧版（`2024-11-05`）先 `initialize`。
`features.mcp` 恒为 true，`mcp_20260728` 表示支持现代版；OTA 的
`protocol.features` 与 hello 使用同一份能力来源。

## 6. VoxMate 覆盖度对照

| 上游配置/协议点 | VoxMate 现状 | 评价 |
|---|---|---|
| `CONFIG_OTA_URL` → `/xiaozhi/ota/` | `ota.Query` + `ota.Activate` 已实现 | ✅ 线协议兼容 |
| 省略 `mqtt` 只回 `websocket` | `ota.Query` 只返回 `websocket` | ✅ 自动选中 WS |
| `websocket.token` → Bearer | `VOXMATE_DEVICE_TOKEN`，WS 校验 Authorization | ✅ |
| `server_time` | `timestamp` + `timezone_offset` | ✅ |
| 激活 v1（6 位码 / challenge / 202→200） | `ensureActivationCode` + `BindByCode` 事务 | ✅ |
| `firmware` 版本比较 + `force` | `ota.firmwareFor` 取最新兼容记录，`versionNewer` 点分整数比较，`force` 回写 `firmware.force: 1` | ✅ |
| OTA 请求 v2 全字段 | `otaRequest` 解析 `chip_model_name`/`flash_size`/`partition_table`/`ota.label`/`board.*`/`application.*`/`protocol.features`，并落库到 `Device` | ✅ |
| 身份头 `User-Agent`/`Accept-Language`/`Activation-Version`/`Serial-Number` | 全部记录；`User-Agent` 作 `board.type`/`version` 兜底；v2 激活证明已实现（见 §8） | ✅ |
| `protocol.features`（尤其 `mcp_20260728`） | hello 回复声明 `{"mcp":true,"mcp_20260728":true}`；现代设备走 `server/discover` → 带 `_meta` 的 `tools/list`，`-32601` 回落 | ✅ |
| `mqtt` + UDP 加密音频 | 未实现 | ⚠️ 架构文档已列为后续扩展 |
| `RECEIVE_CUSTOM_MESSAGE` | 服务端 custom 推送已实现 | ✅ 需固件侧开启 |
| 板级 `config.json` 矩阵 | 控制台 Firmware 页按 `board` 管理，并支持 `chip`/`flash_size`/`board_name`/`app_size` 约束；`app_size` 与非活动 OTA 分区比较 | ✅ |
| 上报身份的可观测性 | 控制台设备诊断抽屉展示芯片/Flash/分区表/能力位/身份头/激活证明；`GET /api/v1/devices/:id/ota-preview` 预演下次 OTA 决策 | ✅ |
| 41 语言 / 唤醒词 / AEC / 显示屏 | 控制台 i18n 中英 2 种；仿真器 8 个 `self.*` 工具模拟 LED/音量/屏幕/GPIO | ℹ️ 设备侧由固件决定，仿真器覆盖部分 |
| `self.*` 设备 MCP | `mcpgw` 汇聚并命名空间化为 `device[<mac>].<tool>`，`docs/mcp-protocol` 双向路由 | ✅ |

## 7. 如果要编译真实固件：最小配置清单

```bash
# 环境：ESP-IDF release/v6.1（>= 6.0.1），Linux 更佳
idf.py set-target esp32s3                 # 或其他受支持芯片
idf.py menuconfig                         # Xiaozhi Assistant 菜单
#   1) OTA URL       -> http://<voxmate-host>:8080/xiaozhi/ota/
#   2) Target Board  -> 与实物一致的 BOARD_TYPE
#   3) Default Language / Wake Word / Flash Assets 按需
python scripts/build.py <board-dir> --language zh-CN --zip
idf.py flash monitor
```

烧录后设备查 OTA → 显示 6 位码 → 在 VoxMate 控制台「设备 → 绑定设备」输入 →
轮询 activate 得 200 → 重新查 OTA → 连 `ws://<host>:8080/xiaozhi/v1/`。
详见 `docs/esp32-client.md` 与 `docs/ota*`（上游）。

### 仓库内原生固件实现（`firmware/`）

`firmware/` 已按上述四层结构实现一套可直接对接 VoxMate 的 ESP-IDF 工程：

| 配置层 | 文件 | 说明 |
|---|---|---|
| ① 编译期开关 | `firmware/main/Kconfig.projbuild`、`main/voxmate_config.h` | `CONFIG_OTA_URL` 默认 `http://localhost:8080/xiaozhi/ota/`，语言/板型/能力位/LED 与按键 GPIO |
| ② SDK 默认值 | `sdkconfig.defaults`、`sdkconfig.defaults.{esp32s3,esp32c3}` | 参考上游，启用回滚、双 OTA 槽、mbedTLS 优化 |
| ③ 板级硬件 | `boards/{voxmate-devkit,voxmate-mini}/config.{h,json}` | 16MB S3 / 4MB C3 两套板型，引脚与 `sdkconfig_append` 构建矩阵 |
| ④ 运行时 | `main/ota_payload.{h,cc}`、`ota.cc`、`settings.cc`、`protocol.cc`、`mcp_tools.cc` | v2 全字段请求与身份头、NVS UUID、激活轮询、OTA 写槽、WS hello/features、8 个 `self.*` 工具 |

分区表 `partitions/v2/{16m,8m,4m}.csv` 均带等大 `ota_0`/`ota_1`，16MB 槽为
`4128768` 字节，和服务端 `inactiveAppPartitionSize()` 计算值一致；
`tools/check_config.py` 校验分区重叠/对齐/越界与板级配置一致性。
`tools/check_syntax.sh` 用 `clang++ -fsyntax-only` 加 `host_stubs/` 检查全部 C++ 源码；
`tools/ota_contract_test.py` 编译可移植的 OTA 载荷代码并真实 POST 到 VoxMate 服务端，
验证 v2 字段、能力位、激活与 MQTT 省略。

**实机编译已通过**：本地安装 ESP-IDF `release/v6.1`（6.1.1）+ `xtensa-esp-elf`
15.2.0 工具链，`main/idf_component.yml` 从组件注册表拉取 `espressif/cjson`
1.7.19~2 与 `espressif/esp_websocket_client` 1.9.0（`dependencies.lock` 锁定），
`idf.py set-target esp32s3 && idf.py build` 完成 **868/868** 目标：
`bootloader.bin`（15,408 B）、`partition-table.bin`（3,072 B）、
`ota_data_initial.bin`（8,192 B）、`voxmate.bin`（932,432 B，占 4,128,768 B
OTA 槽的 22%，77% 空闲），并由 `check_sizes.py` 校验分区尺寸。
过程中据真实 SDK 修正了：`Kconfig.projbuild` 与 `idf_component.yml` 须置于
`main/`；`CONFIG_LIBC_NEWLIB_NANO_FORMAT` / `spi_flash` 依赖；WebSocket 1.9 的
`cfg.uri` 与 `esp_websocket_register_events`；同步更新 `host_stubs` 保证
`check_syntax.sh` 与真实 API 一致。

**烧录条件**：当前主机无 COM 端口、未接 ESP32-S3 开发板，
`idf.py flash` 返回 `No esp32s3 device found`，因此未实际烧录；
接入开发板后执行 `idf.py -p COMx flash monitor` 即可，烧录参数见
`build/flash_args`（`0x0 bootloader.bin`、`0x8000 partition-table.bin`、
`0xd000 ota_data_initial.bin`、`0x20000 voxmate.bin`，16MB DIO/80MHz）。

## 8. 已落实的三项补强

1. **精确固件匹配**（`server/internal/ota/ota.go`）：`otaRequest` 解析 v2 全字段并
   写入 `Device`；`firmwareFor` 取 `tenant_id + board` 下最新记录，按
   `chip`、`flash_size`、`board_name`、`app_size` 逐条过滤。`app_size` 与
   `inactiveAppPartitionSize()` 计算出的非活动 OTA 槽（`type=0`、
   `subtype=16/17`、排除 `ota.label`）比较，避免给 4MB 板推 16MB 镜像；
   设备未上报分区表时不启用该约束，保证老客户端仍可升级。最新兼容记录一旦决定
   不升级就不再回退到更旧记录，跨租户记录始终不可见。
2. **能力位上报**（`protocol.ServerFeatures` / `hub.Session` / `device/session.go`）：
   OTA `protocol.features` 落库为 `Device.Features`，在 hello 缺失 features 时作兜底；
   服务端 hello 回复声明 `mcp` + `mcp_20260728`；现代设备发 `server/discover`
   （带 `params._meta`）后直接 `tools/list`，`-32601` 或超时回落到无标记的
   `tools/list`；legacy 设备维持原有直接 `tools/list`，无需 `initialize` 往返。
   内置仿真器已升级为现代固件，可回应 `server/discover` 与 `initialize`。
3. **身份头与 v2 激活**：记录 `User-Agent`（同时作 board/version 兜底）、
   `Accept-Language`、`Activation-Version`、`Serial-Number`，以及
   `application.elf_sha256`/`idf_version`。`POST /xiaozhi/ota/activate` 在
   `Activation-Version: 2` 时校验 `algorithm`/64 位小写 hex `hmac`、
   serial 与 challenge，并把 proof 落到 `Device.ActivationProof` 供审计。
   证明合法**不会自动激活**：仍须在控制台输入 6 位码绑定，符合上游「服务按自己的
   provisioning policy 校验」的约定。设置 `VOXMATE_ACTIVATION_HMAC_KEY` 后启用严格
   校验，期望值为
   `HMAC-SHA256(key=SHA256("<key>:<serial>"), msg=challenge)` 的小写 hex；
   未配置时只做格式校验并记录。OTA 响应始终只有 `websocket` 不含 `mqtt`。

回归测试：`internal/ota/ota_test.go`（身份落库、分区计算、兼容过滤、v1/v2 激活、
基于落库身份的 OTA 预览）与 `internal/device/session_test.go`（现代/legacy/兜底
warmup）、`internal/api/api_test.go`（预览接口的租户隔离）。

控制台侧（`ui/astryx` 分支）：`web/src/components/DeviceInspector.jsx` 把上述字段
渲染为只读诊断抽屉（身份/硬件、下次 OTA 检查、协议能力位、OTA 分区），并调用
`GET /api/v1/devices/:id/ota-preview` 预演匹配结果。

## 9. 参考文件索引

- 上游：`main/Kconfig.projbuild`、`sdkconfig.defaults*`、`main/idf_component.yml`、
  `main/CMakeLists.txt`、`main/boards/*/config.{h,json}`、`partitions/v2/*.csv`、
  `main/ota.cc`、`main/settings.cc`、`main/protocols/websocket_protocol.cc`、
  `scripts/build.py`、`docs/{custom-board,ota,mcp-protocol,websocket,mqtt-udp}.md`
- VoxMate：`server/internal/ota/ota.go`、`server/internal/protocol/protocol.go`、
  `server/internal/device/session.go`、`server/internal/mcpgw/mcpgw.go`、
  `server/internal/simulator/device.go`、`server/internal/config/config.go`、
  `web/src/pages/Firmware.jsx`、`firmware/{main/Kconfig.projbuild,main/*,boards/*,partitions/v2/*,tools/*}`、
  `docs/{esp32-client,protocol,architecture,simulator}.md`
