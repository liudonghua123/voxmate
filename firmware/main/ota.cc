#include "ota.h"
#include "board.h"
#include "ota_payload.h"
#include "settings.h"
#include "voxmate_config.h"

#include <cJSON.h>
#include <esp_app_desc.h>
#include <esp_http_client.h>
#include <esp_log.h>
#include <esp_ota_ops.h>
#include <esp_system.h>
#include <esp_partition.h>
#include <freertos/FreeRTOS.h>
#include <freertos/task.h>
#include <sys/time.h>
#include <cstdlib>
#include <cstring>

#ifdef SOC_HMAC_SUPPORTED
#include <esp_hmac.h>
#endif

#define TAG "VoxmateOta"

namespace voxmate {

namespace {
constexpr int kMaxUrlLength = 512;
constexpr int kHttpTimeoutMs = 15000;

bool IsValidOtaUrl(const std::string& url) {
    return !url.empty() && url.size() <= kMaxUrlLength &&
           (url.rfind("http://", 0) == 0 || url.rfind("https://", 0) == 0);
}

std::string ActivateUrl(const std::string& base) {
    if (base.empty() || !IsValidOtaUrl(base)) return "";
    if (base.back() == '/') return base + "activate";
    return base + "/activate";
}
}  // namespace

std::string Ota::CurrentVersion() const {
    const esp_app_desc_t* app = esp_app_get_description();
    return app ? std::string(app->version) : std::string(PROJECT_VER);
}

std::string Ota::CheckVersionUrl() const {
    std::string url = Settings::OtaUrl(CONFIG_OTA_URL);
    return IsValidOtaUrl(url) ? url : CONFIG_OTA_URL;
}

bool Ota::IsNewVersion(const std::string& candidate) const {
    return VersionNewer(candidate, CurrentVersion());
}

bool Ota::HttpPostJson(const std::string& url, const std::string& body,
                       const std::string& activation_version,
                       const std::string& serial,
                       int* status_code, std::string* response) {
    auto& board = Board::Instance();
    esp_http_client_config_t cfg = {};
    cfg.url = url.c_str();
    cfg.timeout_ms = kHttpTimeoutMs;
    esp_http_client_handle_t client = esp_http_client_init(&cfg);
    if (!client) return false;

    esp_http_client_set_method(client, HTTP_METHOD_POST);
    esp_http_client_set_header(client, "Content-Type", "application/json");
    esp_http_client_set_header(client, "Device-Id", board.MacAddress().c_str());
    esp_http_client_set_header(client, "Client-Id", board.ClientId().c_str());
    std::string ua = std::string(CONFIG_BOARD_NAME) + "/" + CurrentVersion();
    esp_http_client_set_header(client, "User-Agent", ua.c_str());
    esp_http_client_set_header(client, "Accept-Language", CONFIG_LANGUAGE_CODE);
    esp_http_client_set_header(client, "Activation-Version", activation_version.c_str());
    if (!serial.empty()) {
        esp_http_client_set_header(client, "Serial-Number", serial.c_str());
    }
    esp_http_client_set_post_field(client, body.c_str(), body.size());

    esp_err_t err = esp_http_client_perform(client);
    bool ok = false;
    if (err == ESP_OK) {
        *status_code = esp_http_client_get_status_code(client);
        int len = esp_http_client_get_content_length(client);
        if (len > 0 && len < 65536) {
            response->resize(len);
            int read = esp_http_client_read(client, &(*response)[0], len);
            if (read > 0) {
                response->resize(read);
                ok = true;
            }
        }
    }
    esp_http_client_cleanup(client);
    if (!ok) ESP_LOGW(TAG, "HTTP POST %s failed: %s", url.c_str(), esp_err_to_name(err));
    return ok;
}

bool Ota::CheckVersion(OtaResponse* out) {
    DeviceIdentity id = Board::Instance().Identity();
    std::string body = BuildOtaRequestJson(id);
    int status = 0;
    std::string resp;
    const std::string act_ver = id.has_serial ? "2" : "1";
    if (!HttpPostJson(CheckVersionUrl(), body, act_ver, id.serial_number, &status, &resp)) {
        return false;
    }
    if (status != 200) {
        ESP_LOGW(TAG, "OTA status=%d", status);
        return false;
    }
    cJSON* root = cJSON_Parse(resp.c_str());
    if (!root) return false;

    cJSON* activation = cJSON_GetObjectItemCaseSensitive(root, "activation");
    if (cJSON_IsObject(activation)) {
        cJSON* code = cJSON_GetObjectItemCaseSensitive(activation, "code");
        if (cJSON_IsString(code)) {
            out->activation_code = code->valuestring;
            out->has_activation = true;
        }
        cJSON* msg = cJSON_GetObjectItemCaseSensitive(activation, "message");
        if (cJSON_IsString(msg)) out->activation_message = msg->valuestring;
        cJSON* ch = cJSON_GetObjectItemCaseSensitive(activation, "challenge");
        if (cJSON_IsString(ch)) out->activation_challenge = ch->valuestring;
        ESP_LOGI(TAG, "Activation code: %s", out->activation_code.c_str());
    }

    // VoxMate intentionally omits "mqtt" so the firmware selects WebSocket.
    cJSON* ws = cJSON_GetObjectItemCaseSensitive(root, "websocket");
    if (cJSON_IsObject(ws)) {
        cJSON* url = cJSON_GetObjectItemCaseSensitive(ws, "url");
        cJSON* token = cJSON_GetObjectItemCaseSensitive(ws, "token");
        if (cJSON_IsString(url) && url->valuestring[0]) {
            out->ws_url = url->valuestring;
            out->has_websocket = true;
            out->ws_token = cJSON_IsString(token) ? token->valuestring : "";
            Settings::SaveWs(out->ws_url, out->ws_token);
        }
    }

    cJSON* st = cJSON_GetObjectItemCaseSensitive(root, "server_time");
    if (cJSON_IsObject(st)) {
        cJSON* ts = cJSON_GetObjectItemCaseSensitive(st, "timestamp");
        cJSON* tz = cJSON_GetObjectItemCaseSensitive(st, "timezone_offset");
        if (cJSON_IsNumber(ts)) {
            out->server_time_ms = static_cast<int64_t>(ts->valuedouble);
            out->has_server_time = true;
            struct timeval tv = {};
            tv.tv_sec = static_cast<time_t>(out->server_time_ms / 1000);
            tv.tv_usec = static_cast<suseconds_t>((out->server_time_ms % 1000) * 1000);
            settimeofday(&tv, nullptr);
            if (cJSON_IsNumber(tz)) {
                out->timezone_offset = tz->valueint;
                // POSIX TZ sign is inverted relative to UTC offset minutes.
                int abs_min = std::abs(out->timezone_offset);
                char tzbuf[24];
                std::snprintf(tzbuf, sizeof(tzbuf), "UTC%c%02d:%02d",
                              out->timezone_offset >= 0 ? '-' : '+',
                              abs_min / 60, abs_min % 60);
                setenv("TZ", tzbuf, 1);
                tzset();
            }
        }
    }

    cJSON* fw = cJSON_GetObjectItemCaseSensitive(root, "firmware");
    if (cJSON_IsObject(fw)) {
        cJSON* ver = cJSON_GetObjectItemCaseSensitive(fw, "version");
        cJSON* url = cJSON_GetObjectItemCaseSensitive(fw, "url");
        cJSON* force = cJSON_GetObjectItemCaseSensitive(fw, "force");
        if (cJSON_IsString(ver)) out->firmware_version = ver->valuestring;
        if (cJSON_IsString(url) && url->valuestring[0]) {
            out->firmware_url = url->valuestring;
            out->has_firmware = true;
            out->force = cJSON_IsNumber(force) && force->valueint == 1;
        }
    }
    cJSON_Delete(root);
    return true;
}

std::string Ota::ActivationProof(const std::string& challenge,
                                  const std::string& serial) const {
    if (serial.empty() || challenge.empty()) return "";
#ifdef SOC_HMAC_SUPPORTED
    // Key-0 HMAC over the challenge string; 32 bytes -> 64 lowercase hex.
    uint8_t digest[32] = {0};
    if (esp_hmac_calculate(HMAC_KEY0,
                           reinterpret_cast<const uint8_t*>(challenge.data()),
                           challenge.size(), digest) != ESP_OK) {
        return "";
    }
    char hex[65] = {};
    for (int i = 0; i < 32; ++i) std::snprintf(hex + i * 2, sizeof(hex) - i * 2, "%02x", digest[i]);
    return hex;
#else
    (void)challenge;
    (void)serial;
    return "";  // falls back to activation v1
#endif
}

bool Ota::Activate(const OtaResponse& resp, int max_attempts) {
    if (!resp.has_activation) return true;
    std::string url = ActivateUrl(CheckVersionUrl());
    DeviceIdentity id = Board::Instance().Identity();
    bool has_serial = id.has_serial && !resp.activation_challenge.empty();
    std::string proof = has_serial ? ActivationProof(resp.activation_challenge, id.serial_number) : "";
    bool v2 = has_serial && !proof.empty();
    std::string body = v2 ? BuildActivationPayload(id.serial_number, resp.activation_challenge, proof)
                          : "{}";
    Board::Instance().SetDisplayText(resp.activation_message.empty()
                                        ? ("Code: " + resp.activation_code)
                                        : resp.activation_message);

    for (int i = 0; i < max_attempts; ++i) {
        int status = 0;
        std::string out;
        if (HttpPostJson(url, body, v2 ? "2" : "1",
                         v2 ? id.serial_number : "", &status, &out)) {
            if (status == 200) {
                Board::Instance().SetDisplayText("Activated");
                return true;
            }
            if (status != 202) {
                ESP_LOGW(TAG, "Activate failed: HTTP %d %s", status, out.c_str());
            }
        }
        vTaskDelay(pdMS_TO_TICKS(CONFIG_VOXMATE_ACTIVATE_INTERVAL_SEC * 1000));
    }
    return false;
}

void Ota::MarkCurrentVersionValid() {
    esp_ota_mark_app_valid_cancel_rollback();
}

bool Ota::StartUpgrade(const std::string& url) {
    if (!IsValidOtaUrl(url)) return false;
    const esp_partition_t* update = esp_ota_get_next_update_partition(nullptr);
    if (!update) {
        ESP_LOGE(TAG, "No inactive OTA partition");
        return false;
    }
    esp_http_client_config_t cfg = {};
    cfg.url = url.c_str();
    cfg.timeout_ms = kHttpTimeoutMs;
    esp_http_client_handle_t client = esp_http_client_init(&cfg);
    if (!client) return false;
    esp_err_t err = esp_http_client_open(client, 0);
    int total = esp_http_client_fetch_headers(client);
    if (err != ESP_OK || total <= 0 || esp_http_client_get_status_code(client) != 200) {
        ESP_LOGE(TAG, "Firmware download failed: err=%s len=%d", esp_err_to_name(err), total);
        esp_http_client_cleanup(client);
        return false;
    }
    esp_ota_handle_t handle = 0;
    err = esp_ota_begin(update, total, &handle);
    if (err != ESP_OK) {
        esp_http_client_cleanup(client);
        return false;
    }
    std::string buf(4096, '\0');
    int written = 0;
    while (written < total) {
        int n = esp_http_client_read(client, &buf[0], buf.size());
        if (n <= 0) break;
        err = esp_ota_write(handle, buf.data(), n);
        if (err != ESP_OK) break;
        written += n;
    }
    esp_http_client_close(client);
    esp_http_client_cleanup(client);
    if (err != ESP_OK || written != total) {
        esp_ota_abort(handle);
        ESP_LOGE(TAG, "OTA write failed: %d/%d", written, total);
        return false;
    }
    err = esp_ota_end(handle);
    if (err != ESP_OK) return false;
    err = esp_ota_set_boot_partition(update);
    if (err != ESP_OK) return false;
    ESP_LOGI(TAG, "OTA image written to %s, rebooting", update->label);
    esp_restart();
    return true;
}

}  // namespace voxmate
