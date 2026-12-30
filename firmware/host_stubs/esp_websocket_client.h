#pragma once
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

