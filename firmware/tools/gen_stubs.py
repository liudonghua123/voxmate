#!/usr/bin/env python3
"""Generate minimal ESP-IDF API stubs for host-side syntax checks.

These headers are ONLY used by tools/check_syntax.sh with clang++ -fsyntax-only.
Real firmware builds use the ESP-IDF toolchain headers and ignore host_stubs/.
"""
import pathlib
import sys

ROOT = pathlib.Path(__file__).resolve().parent.parent / "host_stubs"

STUBS = {
    "sys/time.h": r"""
#pragma once
#include <stdint.h>
#include <time.h>
typedef long suseconds_t;
struct timeval { time_t tv_sec; suseconds_t tv_usec; };
int settimeofday(const struct timeval *tv, const void *tz);
int setenv(const char *name, const char *value, int overwrite);
""",
    "esp_err.h": r"""
#pragma once
#include <stdint.h>
typedef int esp_err_t;
#define ESP_OK 0
#define ESP_FAIL -1
#define ESP_ERR_NO_MEM 0x101
#define ESP_ERR_INVALID_ARG 0x102
#define ESP_ERR_INVALID_STATE 0x103
#define ESP_ERR_NOT_FOUND 0x105
#define ESP_ERR_NVS_NO_FREE_PAGES 0x1100
#define ESP_ERR_NVS_NEW_VERSION_FOUND 0x1101
const char *esp_err_to_name(esp_err_t);
""",
    "esp_log.h": r"""
#pragma once
#define ESP_LOGE(tag, fmt, ...) ((void)0)
#define ESP_LOGW(tag, fmt, ...) ((void)0)
#define ESP_LOGI(tag, fmt, ...) ((void)0)
#define ESP_LOGD(tag, fmt, ...) ((void)0)
#define ESP_ERROR_CHECK(x) ((void)(x))
""",
    "esp_system.h": r"""
#pragma once
#include <stdint.h>
#include "esp_err.h"
void esp_restart(void);
uint32_t esp_get_minimum_free_heap_size(void);
uint32_t esp_get_free_heap_size(void);
""",
    "esp_random.h": r"""#pragma once
#include <stdint.h>
uint32_t esp_random(void);
""",
    "esp_mac.h": r"""#pragma once
#include <stdint.h>
#include "esp_err.h"
#define ESP_MAC_WIFI_STA 0
esp_err_t esp_read_mac(uint8_t *mac, int type);
""",
    "esp_flash.h": r"""#pragma once
#include <stdint.h>
#include "esp_err.h"
esp_err_t esp_flash_get_size(void *chip, uint32_t *size);
""",
    "esp_chip_info.h": r"""#pragma once
#include <stdint.h>
typedef struct {
    int model;
    int cores;
    int revision;
    uint32_t features;
} esp_chip_info_t;
void esp_chip_info(esp_chip_info_t *out_info);
""",
    "esp_app_desc.h": r"""#pragma once
#include <stdint.h>
typedef struct {
    char project_name[32];
    char version[32];
    char date[16];
    char time[16];
    char idf_ver[32];
    uint8_t app_elf_sha256[32];
} esp_app_desc_t;
const esp_app_desc_t *esp_app_get_description(void);
""",
    "esp_partition.h": r"""#pragma once
#include <stddef.h>
#include <stdint.h>
#define ESP_PARTITION_TYPE_ANY 0xff
#define ESP_PARTITION_SUBTYPE_ANY 0xff
typedef struct {
    char label[17];
    int type;
    int subtype;
    uint32_t address;
    size_t size;
} esp_partition_t;
typedef struct esp_partition_iterator_opaque_t *esp_partition_iterator_t;
esp_partition_iterator_t esp_partition_find(int type, int subtype, const char *label);
const esp_partition_t *esp_partition_get(esp_partition_iterator_t it);
esp_partition_iterator_t esp_partition_next(esp_partition_iterator_t it);
""",
    "esp_ota_ops.h": r"""#pragma once
#include <stddef.h>
#include "esp_err.h"
#include "esp_partition.h"
typedef int esp_ota_handle_t;
const esp_partition_t *esp_ota_get_running_partition(void);
const esp_partition_t *esp_ota_get_next_update_partition(const esp_partition_t *start_from);
esp_err_t esp_ota_begin(const esp_partition_t *partition, size_t image_size, esp_ota_handle_t *out_handle);
esp_err_t esp_ota_write(esp_ota_handle_t handle, const void *data, size_t size);
esp_err_t esp_ota_abort(esp_ota_handle_t handle);
esp_err_t esp_ota_end(esp_ota_handle_t handle);
esp_err_t esp_ota_set_boot_partition(const esp_partition_t *partition);
esp_err_t esp_ota_mark_app_valid_cancel_rollback(void);
""",
    "esp_http_client.h": r"""#pragma once
#include "esp_err.h"
typedef enum { HTTP_METHOD_GET = 0, HTTP_METHOD_POST = 1 } esp_http_client_method_t;
typedef struct { const char *url; int timeout_ms; } esp_http_client_config_t;
typedef struct esp_http_client *esp_http_client_handle_t;
esp_http_client_handle_t esp_http_client_init(const esp_http_client_config_t *config);
esp_err_t esp_http_client_set_method(esp_http_client_handle_t client, esp_http_client_method_t method);
esp_err_t esp_http_client_set_header(esp_http_client_handle_t client, const char *key, const char *value);
esp_err_t esp_http_client_set_post_field(esp_http_client_handle_t client, const char *data, int len);
esp_err_t esp_http_client_perform(esp_http_client_handle_t client);
int esp_http_client_get_status_code(esp_http_client_handle_t client);
int esp_http_client_get_content_length(esp_http_client_handle_t client);
int esp_http_client_read(esp_http_client_handle_t client, char *buffer, int len);
esp_err_t esp_http_client_open(esp_http_client_handle_t client, int write_len);
esp_err_t esp_http_client_fetch_headers(esp_http_client_handle_t client);
esp_err_t esp_http_client_close(esp_http_client_handle_t client);
esp_err_t esp_http_client_cleanup(esp_http_client_handle_t client);
""",
    "esp_event.h": r"""#pragma once
#include <stdint.h>
#include "esp_err.h"
typedef const char *esp_event_base_t;
#define ESP_EVENT_ANY_ID (-1)
typedef void (*esp_event_handler_t)(void *event_handler_arg, esp_event_base_t base, int32_t id, void *data);
esp_err_t esp_event_loop_create_default(void);
esp_err_t esp_event_handler_register(esp_event_base_t base, int32_t id,
                                     esp_event_handler_t handler, void *arg);
""",
    "esp_websocket_client.h": r"""#pragma once
#include "esp_err.h"
#include "esp_event.h"
typedef struct {
    const char *url;
    int reconnect_timeout_ms;
    int network_timeout_ms;
    const char *headers;
} esp_websocket_client_config_t;
typedef struct esp_websocket_client *esp_websocket_client_handle_t;
typedef enum {
    WEBSOCKET_EVENT_ERROR = 0,
    WEBSOCKET_EVENT_CONNECTED,
    WEBSOCKET_EVENT_DISCONNECTED,
    WEBSOCKET_EVENT_DATA,
    WEBSOCKET_EVENT_ANY = 0x7fffffff
} esp_websocket_event_id_t;
typedef struct { int op_code; void *data_ptr; int data_len; } esp_websocket_event_data_t;
#define WS_TRANSPORT_OPCODES_TEXT 1
esp_websocket_client_handle_t esp_websocket_client_init(const esp_websocket_client_config_t *config);
esp_err_t esp_websocket_client_register_events(esp_websocket_client_handle_t client,
                                               esp_websocket_event_id_t event,
                                               esp_event_handler_t handler, void *arg);
esp_err_t esp_websocket_client_start(esp_websocket_client_handle_t client);
esp_err_t esp_websocket_client_stop(esp_websocket_client_handle_t client);
esp_err_t esp_websocket_client_destroy(esp_websocket_client_handle_t client);
int esp_websocket_client_send_text(esp_websocket_client_handle_t client, const char *data, int len, int timeout_ms);
""",
    "esp_wifi.h": r"""#pragma once
#include "esp_event.h"
#include "esp_err.h"
#define WIFI_EVENT "wifi_event"
#define IP_EVENT "ip_event"
#define WIFI_EVENT_STA_START 0
#define WIFI_EVENT_STA_DISCONNECTED 1
#define IP_EVENT_STA_GOT_IP 2
#define WIFI_MODE_STA 1
#define WIFI_IF_STA 0
typedef struct { struct { uint8_t ssid[32]; uint8_t password[64]; } sta; } wifi_config_t;
typedef struct { int dummy; } wifi_init_config_t;
#define WIFI_INIT_CONFIG_DEFAULT() {0}
esp_err_t esp_wifi_init(const wifi_init_config_t *config);
esp_err_t esp_wifi_set_mode(int mode);
esp_err_t esp_wifi_set_config(int iface, wifi_config_t *config);
esp_err_t esp_wifi_start(void);
esp_err_t esp_wifi_connect(void);
""",
    "esp_netif.h": r"""#pragma once
#include "esp_err.h"
esp_err_t esp_netif_init(void);
void *esp_netif_create_default_wifi_sta(void);
""",
    "esp_hmac.h": r"""#pragma once
#include <stddef.h>
#include <stdint.h>
#include "esp_err.h"
typedef int hmac_key_id_t;
#define HMAC_KEY0 0
esp_err_t esp_hmac_calculate(hmac_key_id_t key_id, const uint8_t *message,
                             size_t message_len, uint8_t *hmac);
""",
    "esp_efuse.h": r"""#pragma once
#include <stddef.h>
#include "esp_err.h"
esp_err_t esp_efuse_read_field_blob(const void *field, void *dst, size_t dst_size_bits);
""",
    "esp_efuse_table.h": r"""#pragma once
extern const void *ESP_EFUSE_USER_DATA;
""",
    "freertos/FreeRTOS.h": r"""#pragma once
#include <stdint.h>
#define BIT0 (1 << 0)
#define pdFALSE 0
#define pdTRUE 1
typedef uint32_t TickType_t;
#define pdMS_TO_TICKS(ms) ((TickType_t)(ms))
""",
    "freertos/task.h": r"""#pragma once
#include "FreeRTOS.h"
void vTaskDelay(TickType_t ticks);
""",
    "freertos/event_groups.h": r"""#pragma once
#include "FreeRTOS.h"
typedef void *EventGroupHandle_t;
typedef uint32_t EventBits_t;
EventGroupHandle_t xEventGroupCreate(void);
EventBits_t xEventGroupWaitBits(EventGroupHandle_t group, EventBits_t bits,
                                int clear_on_exit, int wait_for_all, TickType_t timeout);
EventBits_t xEventGroupSetBits(EventGroupHandle_t group, EventBits_t bits);
""",
    "driver/gpio.h": r"""#pragma once
#include <stdint.h>
typedef enum {
    GPIO_NUM_0 = 0, GPIO_NUM_1, GPIO_NUM_2, GPIO_NUM_3, GPIO_NUM_4,
    GPIO_NUM_5, GPIO_NUM_6, GPIO_NUM_7, GPIO_NUM_8, GPIO_NUM_9,
    GPIO_NUM_10, GPIO_NUM_11, GPIO_NUM_12, GPIO_NUM_13, GPIO_NUM_14,
    GPIO_NUM_15, GPIO_NUM_16, GPIO_NUM_17, GPIO_NUM_18, GPIO_NUM_19,
    GPIO_NUM_20, GPIO_NUM_21, GPIO_NUM_22, GPIO_NUM_23, GPIO_NUM_24,
    GPIO_NUM_25, GPIO_NUM_26, GPIO_NUM_27, GPIO_NUM_28, GPIO_NUM_29,
    GPIO_NUM_30, GPIO_NUM_31, GPIO_NUM_32, GPIO_NUM_33, GPIO_NUM_34,
    GPIO_NUM_35, GPIO_NUM_36, GPIO_NUM_37, GPIO_NUM_38, GPIO_NUM_39,
    GPIO_NUM_40, GPIO_NUM_41, GPIO_NUM_42, GPIO_NUM_43, GPIO_NUM_44,
    GPIO_NUM_45, GPIO_NUM_46, GPIO_NUM_47, GPIO_NUM_48, GPIO_NUM_NC = -1
} gpio_num_t;
typedef enum { GPIO_MODE_INPUT = 1, GPIO_MODE_OUTPUT = 2 } gpio_mode_t;
typedef enum { GPIO_PULLUP_DISABLE = 0, GPIO_PULLDOWN_DISABLE = 0 } gpio_pull_mode_t;
typedef enum { GPIO_INTR_DISABLE = 0 } gpio_int_type_t;
typedef struct {
    uint64_t pin_bit_mask;
    gpio_mode_t mode;
    gpio_pull_mode_t pull_up_en;
    gpio_pull_mode_t pull_down_en;
    gpio_int_type_t intr_type;
} gpio_config_t;
int gpio_config(const gpio_config_t *conf);
int gpio_set_level(gpio_num_t gpio_num, uint32_t level);
int gpio_get_level(gpio_num_t gpio_num);
""",
    "nvs.h": r"""#pragma once
#include <stddef.h>
#include "esp_err.h"
typedef uint32_t nvs_handle_t;
#define NVS_READONLY 0
#define NVS_READWRITE 1
esp_err_t nvs_open(const char *name, int open_mode, nvs_handle_t *out_handle);
void nvs_close(nvs_handle_t handle);
esp_err_t nvs_get_str(nvs_handle_t handle, const char *key, char *out_value, size_t *length);
esp_err_t nvs_set_str(nvs_handle_t handle, const char *key, const char *value);
esp_err_t nvs_commit(nvs_handle_t handle);
""",
    "nvs_flash.h": r"""#pragma once
#include "esp_err.h"
esp_err_t nvs_flash_init(void);
esp_err_t nvs_flash_erase(void);
""",
    "cJSON.h": r"""#pragma once
#include <stddef.h>
typedef struct cJSON {
    struct cJSON *next;
    struct cJSON *child;
    int type;
    char *valuestring;
    double valuedouble;
    int valueint;
    char *string;
} cJSON;
#define cJSON_IsObject(x) ((x) != NULL && (x)->type == 6)
#define cJSON_IsString(x) ((x) != NULL && (x)->type == 4 && (x)->valuestring != NULL)
#define cJSON_IsNumber(x) ((x) != NULL && (x)->type == 8)
cJSON *cJSON_Parse(const char *value);
void cJSON_Delete(cJSON *item);
char *cJSON_PrintUnformatted(const cJSON *item);
void cJSON_free(void *object);
cJSON *cJSON_GetObjectItemCaseSensitive(const cJSON *object, const char *string);
""",
}


def main():
    for rel, body in STUBS.items():
        path = ROOT / rel
        path.parent.mkdir(parents=True, exist_ok=True)
        path.write_text(body.lstrip() + "\n", encoding="utf-8")
    print(f"generated {len(STUBS)} host stubs in {ROOT}")
    return 0


if __name__ == "__main__":
    sys.exit(main())
