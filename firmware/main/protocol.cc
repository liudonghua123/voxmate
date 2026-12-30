#include "protocol.h"
#include "board.h"
#include "mcp_tools.h"
#include "ota_payload.h"
#include "voxmate_config.h"

#include <cJSON.h>
#include <esp_log.h>
#include <esp_websocket_client.h>
#include <freertos/FreeRTOS.h>
#include <freertos/task.h>

#define TAG "VoxmateProtocol"

namespace voxmate {

namespace {
Protocol* s_active = nullptr;
SelfTools s_self_tools;

const char* Str(const cJSON* obj, const char* key) {
    const cJSON* v = cJSON_GetObjectItemCaseSensitive(obj, key);
    return cJSON_IsString(v) ? v->valuestring : "";
}
}  // namespace

Protocol::Protocol() { s_active = this; }
Protocol::~Protocol() {
    Disconnect();
    if (s_active == this) s_active = nullptr;
}

void Protocol::WsEventHandler(void* arg, esp_event_base_t base,
                              int32_t event_id, void* data) {
    (void)arg;
    (void)base;
    Protocol* self = s_active;
    if (!self) return;
    switch (event_id) {
        case WEBSOCKET_EVENT_CONNECTED:
            self->connected_ = true;
            self->hello_done_ = false;
            ESP_LOGI(TAG, "WebSocket connected");
            break;
        case WEBSOCKET_EVENT_DISCONNECTED:
            self->connected_ = false;
            ESP_LOGW(TAG, "WebSocket disconnected");
            break;
        case WEBSOCKET_EVENT_DATA: {
            auto* ev = static_cast<esp_websocket_event_data_t*>(data);
            if (ev->op_code == WS_TRANSPORT_OPCODES_TEXT && ev->data_ptr && ev->data_len > 0) {
                self->HandleText(std::string(static_cast<const char*>(ev->data_ptr), ev->data_len));
            }
            break;
        }
        case WEBSOCKET_EVENT_ERROR:
            ESP_LOGW(TAG, "WebSocket error");
            self->fatal_ = true;
            break;
        default:
            break;
    }
}

bool Protocol::Connect(const std::string& url, const std::string& token) {
    if (url.empty()) return false;
    esp_websocket_client_config_t cfg = {};
    cfg.url = url.c_str();
    cfg.reconnect_timeout_ms = 10000;
    cfg.network_timeout_ms = 15000;
    std::string headers = "Authorization: Bearer " + token + "\r\n"
                          "Device-Id: " + Board::Instance().MacAddress() + "\r\n"
                          "Client-Id: " + Board::Instance().ClientId() + "\r\n"
                          "Protocol-Version: 1\r\n";
    cfg.headers = headers.c_str();
    client_ = esp_websocket_client_init(&cfg);
    if (!client_) return false;
    esp_websocket_client_register_events(client_, WEBSOCKET_EVENT_ANY,
                                         &Protocol::WsEventHandler, nullptr);
    esp_err_t err = esp_websocket_client_start(client_);
    if (err != ESP_OK) {
        ESP_LOGE(TAG, "WebSocket start failed: %s", esp_err_to_name(err));
        esp_websocket_client_destroy(client_);
        client_ = nullptr;
        return false;
    }
    return true;
}

void Protocol::Disconnect() {
    if (client_) {
        esp_websocket_client_stop(client_);
        esp_websocket_client_destroy(client_);
        client_ = nullptr;
    }
    connected_ = false;
    hello_done_ = false;
}

bool Protocol::IsConnected() const { return connected_ && !fatal_; }

bool Protocol::SendText(const std::string& text) {
    if (!client_ || !connected_) return false;
    return esp_websocket_client_send_text(client_, text.c_str(), text.size(),
                                          pdMS_TO_TICKS(2000)) > 0;
}

bool Protocol::SendHello(int sample_rate, bool glyph_push) {
    if (!connected_ || hello_done_) return false;
    std::string hello = BuildHelloJson(sample_rate, glyph_push);
    if (!SendText(hello)) return false;
    hello_done_ = true;
    ESP_LOGI(TAG, "hello sent: %s", hello.c_str());
    return true;
}

bool Protocol::Pump(int timeout_ms) {
    if (!client_ || fatal_) return false;
    SendHello(CONFIG_VOXMATE_HELLO_SAMPLE_RATE, VOXMATE_FEATURE_GLYPH_PUSH);
    vTaskDelay(pdMS_TO_TICKS(timeout_ms));
    return !fatal_;
}

void Protocol::HandleMcp(const std::string& payload) {
    cJSON* root = cJSON_Parse(payload.c_str());
    if (!root) return;
    const cJSON* id = cJSON_GetObjectItemCaseSensitive(root, "id");
    const char* method = Str(root, "method");
    const cJSON* params = cJSON_GetObjectItemCaseSensitive(root, "params");
    int64_t rpc_id = cJSON_IsNumber(id) ? static_cast<int64_t>(id->valuedouble) : 0;
    std::string reply;

    // modern discovery (mcp_20260728) and legacy tools/list share the catalog
    if (strcmp(method, "server/discover") == 0 ||
        strcmp(method, "initialize") == 0 ||
        strcmp(method, "tools/list") == 0) {
        reply = s_self_tools.ToolsListResult(rpc_id);
    } else if (strcmp(method, "tools/call") == 0 && cJSON_IsObject(params)) {
        const char* name = Str(params, "name");
        const cJSON* args = cJSON_GetObjectItemCaseSensitive(params, "arguments");
        char* args_str = cJSON_IsObject(args) ? cJSON_PrintUnformatted(args) : nullptr;
        reply = s_self_tools.HandleCall(rpc_id, name, args_str ? args_str : "{}");
        if (args_str) cJSON_free(args_str);
    } else if (cJSON_IsNumber(id)) {
        reply = BuildMcpError(rpc_id, -32601, std::string("unknown method: ") + method);
    }
    cJSON_Delete(root);

    if (!reply.empty()) {
        std::string frame = "{\"session_id\":\"" + session_id_ +
                            "\",\"type\":\"mcp\",\"payload\":" + reply + "}";
        SendText(frame);
    }
}

void Protocol::HandleText(const std::string& text) {
    cJSON* root = cJSON_Parse(text.c_str());
    if (!root) return;
    const char* type = Str(root, "type");
    const char* sid = Str(root, "session_id");
    if (sid[0]) session_id_ = sid;

    if (strcmp(type, "hello") == 0) {
        ESP_LOGI(TAG, "server hello, session=%s", session_id_.c_str());
    } else if (strcmp(type, "mcp") == 0) {
        const cJSON* payload = cJSON_GetObjectItemCaseSensitive(root, "payload");
        if (cJSON_IsString(payload) && payload->valuestring) {
            HandleMcp(payload->valuestring);
        } else if (payload) {
            char* encoded = cJSON_PrintUnformatted(payload);
            if (encoded) {
                HandleMcp(encoded);
                cJSON_free(encoded);
            }
        }
    } else if (strcmp(type, "notify") == 0 || strcmp(type, "alert") == 0) {
        const char* msg = Str(root, "message");
        if (!msg[0]) msg = Str(root, "text");
        if (msg[0]) Board::Instance().SetDisplayText(msg);
        ESP_LOGI(TAG, "%s: %s", type, msg);
    } else if (strcmp(type, "system") == 0) {
        const cJSON* payload = cJSON_GetObjectItemCaseSensitive(root, "payload");
        const char* cmd = cJSON_IsObject(payload) ? Str(payload, "command") : "";
        ESP_LOGI(TAG, "system command: %s", cmd);
        if (strcmp(cmd, "reboot") == 0) Board::Instance().Reboot();
    } else if (strcmp(type, "stt") == 0 || strcmp(type, "tts") == 0) {
        const char* msg = Str(root, "text");
        if (msg[0]) Board::Instance().SetDisplayText(msg);
    } else if (strcmp(type, "abort") == 0) {
        Board::Instance().SetDisplayText("VoxMate ready");
    }
    if (on_text_) on_text_(type);
    cJSON_Delete(root);
}

}  // namespace voxmate
