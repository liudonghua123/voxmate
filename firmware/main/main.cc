#include "board.h"
#include "ota.h"
#include "protocol.h"
#include "settings.h"
#include "voxmate_config.h"

#include <esp_log.h>
#include <freertos/FreeRTOS.h>
#include <freertos/task.h>

#define TAG "VoxmateMain"

using namespace voxmate;

extern "C" void app_main(void) {
    ESP_LOGI(TAG, "VoxMate firmware %s (board=%s, ota=%s)",
             PROJECT_VER, CONFIG_BOARD_TYPE, CONFIG_OTA_URL);

    if (!Settings::Init()) {
        ESP_LOGE(TAG, "NVS init failed");
        return;
    }
    Board& board = Board::Instance();
    board.Init();

    while (!board.WifiConnect()) {
        vTaskDelay(pdMS_TO_TICKS(5000));
    }

    Ota ota;
    Protocol protocol;
    int retry_sec = CONFIG_VOXMATE_OTA_RETRY_BASE_SEC;

    while (true) {
        OtaResponse resp;
        if (!ota.CheckVersion(&resp)) {
            ESP_LOGW(TAG, "OTA check failed, retry in %ds", retry_sec);
            vTaskDelay(pdMS_TO_TICKS(retry_sec * 1000));
            retry_sec = retry_sec * 2 > 160 ? 160 : retry_sec * 2;
            continue;
        }
        retry_sec = CONFIG_VOXMATE_OTA_RETRY_BASE_SEC;
        ota.MarkCurrentVersionValid();

        if (resp.has_firmware && (resp.force || ota.IsNewVersion(resp.firmware_version))) {
            ESP_LOGI(TAG, "Upgrading to %s from %s",
                     resp.firmware_version.c_str(), resp.firmware_url.c_str());
            if (ota.StartUpgrade(resp.firmware_url)) {
                return;  // esp_restart() inside
            }
            ESP_LOGE(TAG, "Upgrade failed, continuing with running image");
        }

        if (resp.has_activation) {
            if (!ota.Activate(resp)) {
                vTaskDelay(pdMS_TO_TICKS(10000));
                continue;
            }
            // Binding completed: re-query OTA before opening the WS session.
            continue;
        }

        std::string ws_url = resp.has_websocket ? resp.ws_url : Settings::WsUrl();
        if (ws_url.empty()) {
            ESP_LOGW(TAG, "No websocket.url in OTA response; retrying");
            vTaskDelay(pdMS_TO_TICKS(CONFIG_VOXMATE_OTA_RETRY_BASE_SEC * 1000));
            continue;
        }
        if (protocol.Connect(ws_url, resp.has_websocket ? resp.ws_token : Settings::WsToken())) {
            while (protocol.Pump(100)) {
                // hello, MCP tools, push and server control frames are handled
                // inside Protocol::Pump.
            }
            protocol.Disconnect();
        }
        vTaskDelay(pdMS_TO_TICKS(1000));
    }
}
