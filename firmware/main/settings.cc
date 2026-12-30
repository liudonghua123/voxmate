#include "settings.h"

#include <nvs.h>
#include <nvs_flash.h>
#include <esp_log.h>
#include <esp_random.h>

#include <cstdio>

#define TAG "VoxmateSettings"

namespace voxmate {

namespace {
constexpr const char* kNamespace = "voxmate";
}

bool Settings::Init() {
    esp_err_t err = nvs_flash_init();
    if (err == ESP_ERR_NVS_NO_FREE_PAGES || err == ESP_ERR_NVS_NEW_VERSION_FOUND) {
        if (nvs_flash_erase() != ESP_OK) return false;
        err = nvs_flash_init();
    }
    return err == ESP_OK;
}

bool Settings::GetString(const std::string& key, std::string* out) {
    nvs_handle_t handle;
    if (nvs_open(kNamespace, NVS_READONLY, &handle) != ESP_OK) return false;
    std::size_t len = 0;
    esp_err_t err = nvs_get_str(handle, key.c_str(), nullptr, &len);
    if (err != ESP_OK) {
        nvs_close(handle);
        return false;
    }
    std::string buf(len, '\0');
    err = nvs_get_str(handle, key.c_str(), &buf[0], &len);
    nvs_close(handle);
    if (err != ESP_OK) return false;
    buf.resize(len ? len - 1 : 0);
    *out = buf;
    return true;
}

bool Settings::SetString(const std::string& key, const std::string& value) {
    nvs_handle_t handle;
    if (nvs_open(kNamespace, NVS_READWRITE, &handle) != ESP_OK) return false;
    esp_err_t err = nvs_set_str(handle, key.c_str(), value.c_str());
    if (err == ESP_OK) err = nvs_commit(handle);
    nvs_close(handle);
    return err == ESP_OK;
}

std::string Settings::ClientId() {
    std::string uuid;
    if (GetString("client_uuid", &uuid) && uuid.size() == 36) return uuid;
    uint32_t w[4];
    for (auto& x : w) x = esp_random();
    // RFC 4122 UUID v4
    w[1] = (w[1] & 0x0fffffff) | 0x40000000;
    w[2] = (w[2] & 0x3fffffff) | 0x80000000;
    char buf[37];
    std::snprintf(buf, sizeof(buf),
                  "%08lx-%04lx-%04lx-%04lx-%04lx%08lx",
                  (unsigned long)w[0],
                  (unsigned long)((w[1] >> 16) & 0xffff),
                  (unsigned long)(w[1] & 0xffff),
                  (unsigned long)((w[2] >> 16) & 0xffff),
                  (unsigned long)(w[2] & 0xffff),
                  (unsigned long)w[3]);
    uuid = buf;
    SetString("client_uuid", uuid);
    ESP_LOGI(TAG, "Generated persistent Client-Id: %s", uuid.c_str());
    return uuid;
}

std::string Settings::OtaUrl(const std::string& fallback) {
    std::string url;
    if (GetString("ota_url", &url) && !url.empty()) return url;
    return fallback;
}

std::string Settings::WsUrl() {
    std::string url;
    GetString("ws_url", &url);
    return url;
}

std::string Settings::WsToken() {
    std::string token;
    GetString("ws_token", &token);
    return token;
}

void Settings::SaveWs(const std::string& url, const std::string& token) {
    if (!url.empty()) SetString("ws_url", url);
    SetString("ws_token", token);
}

}  // namespace voxmate
