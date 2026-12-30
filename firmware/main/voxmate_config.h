#ifndef VOXMATE_CONFIG_H_
#define VOXMATE_CONFIG_H_

#include <sdkconfig.h>

/* Compile-time defaults; ESP-IDF menuconfig overrides these via sdkconfig. */
#ifndef CONFIG_OTA_URL
#define CONFIG_OTA_URL "http://localhost:8080/xiaozhi/ota/"
#endif
#ifndef CONFIG_LANGUAGE_CODE
#define CONFIG_LANGUAGE_CODE "zh-CN"
#endif
#ifndef CONFIG_BOARD_TYPE
#define CONFIG_BOARD_TYPE "voxmate-devkit"
#endif
#ifndef CONFIG_BOARD_NAME
#define CONFIG_BOARD_NAME "voxmate-devkit"
#endif
#ifndef CONFIG_BOARD_MANUFACTURER
#define CONFIG_BOARD_MANUFACTURER "voxmate"
#endif
#ifndef CONFIG_VOXMATE_OTA_RETRY_BASE_SEC
#define CONFIG_VOXMATE_OTA_RETRY_BASE_SEC 10
#endif
#ifndef CONFIG_VOXMATE_ACTIVATE_INTERVAL_SEC
#define CONFIG_VOXMATE_ACTIVATE_INTERVAL_SEC 3
#endif
#ifndef CONFIG_VOXMATE_HELLO_SAMPLE_RATE
#define CONFIG_VOXMATE_HELLO_SAMPLE_RATE 16000
#endif
#ifndef CONFIG_VOXMATE_LED_GPIO
#define CONFIG_VOXMATE_LED_GPIO 48
#endif
#ifndef PROJECT_VER
#define PROJECT_VER "1.0.0"
#endif

/* Capability bits reported both in OTA protocol.features and hello.features.
 * VoxMate serves WebSocket only: udp_probe is always false. */
#ifdef CONFIG_VOXMATE_ENABLE_MCP
#define VOXMATE_FEATURE_MCP true
#define VOXMATE_FEATURE_MCP_20260728 true
#else
#define VOXMATE_FEATURE_MCP false
#define VOXMATE_FEATURE_MCP_20260728 false
#endif

#ifdef CONFIG_VOXMATE_USE_SERVER_AEC
#define VOXMATE_FEATURE_AEC true
#else
#define VOXMATE_FEATURE_AEC false
#endif

#ifdef CONFIG_VOXMATE_GLYPH_PUSH
#define VOXMATE_FEATURE_GLYPH_PUSH true
#else
#define VOXMATE_FEATURE_GLYPH_PUSH false
#endif

#define VOXMATE_FEATURE_UDP_PROBE false

#endif /* VOXMATE_CONFIG_H_ */
