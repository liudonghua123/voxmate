#include "board.h"
#include "settings.h"
#include "voxmate_config.h"

#include "config.h"  // board-specific pin map

#include <esp_app_desc.h>
#include <esp_chip_info.h>
#include <esp_flash.h>
#include <esp_log.h>
#include <esp_mac.h>
#include <esp_system.h>
#include <esp_wifi.h>
#include <esp_event.h>
#include <esp_netif.h>
#include <esp_ota_ops.h>
#include <esp_partition.h>
#include <freertos/FreeRTOS.h>
#include <freertos/event_groups.h>
#include <freertos/task.h>
#include <driver/gpio.h>
#ifdef CONFIG_VOXMATE_SERIAL_FROM_EFUSE
#include <esp_efuse.h>
#include <esp_efuse_table.h>
#endif

#include <cstdio>
#include <cstring>

#define TAG "VoxmateBoard"

namespace voxmate {

namespace {
constexpr int kWifiConnectedBit = BIT0;
EventGroupHandle_t s_wifi_events = nullptr;

void WifiEventHandler(void* arg, esp_event_base_t event_base,
                      int32_t event_id, void* event_data) {
    (void)arg;
    (void)event_data;
    if (std::strcmp(event_base, WIFI_EVENT) == 0 && event_id == WIFI_EVENT_STA_START) {
        esp_wifi_connect();
    } else if (std::strcmp(event_base, WIFI_EVENT) == 0 && event_id == WIFI_EVENT_STA_DISCONNECTED) {
        esp_wifi_connect();
    } else if (std::strcmp(event_base, IP_EVENT) == 0 && event_id == IP_EVENT_STA_GOT_IP) {
        xEventGroupSetBits(s_wifi_events, kWifiConnectedBit);
    }
}
}  // namespace

Board& Board::Instance() {
    static Board instance;
    return instance;
}

bool Board::Init() {
    client_id_ = Settings::ClientId();
    gpio_config_t io = {};
    io.pin_bit_mask = (1ULL << BUILTIN_LED_GPIO);
    io.mode = GPIO_MODE_OUTPUT;
    io.pull_up_en = GPIO_PULLUP_DISABLE;
    io.pull_down_en = GPIO_PULLDOWN_DISABLE;
    io.intr_type = GPIO_INTR_DISABLE;
    gpio_config(&io);
    gpio_set_level(BUILTIN_LED_GPIO, 0);
    return true;
}

bool Board::WifiConnect(int timeout_ms) {
    if (s_wifi_events == nullptr) {
        s_wifi_events = xEventGroupCreate();
        ESP_ERROR_CHECK(esp_netif_init());
        ESP_ERROR_CHECK(esp_event_loop_create_default());
        esp_netif_create_default_wifi_sta();
        wifi_init_config_t cfg = WIFI_INIT_CONFIG_DEFAULT();
        ESP_ERROR_CHECK(esp_wifi_init(&cfg));
        ESP_ERROR_CHECK(esp_event_handler_register(WIFI_EVENT, ESP_EVENT_ANY_ID,
                                                   &WifiEventHandler, nullptr));
        ESP_ERROR_CHECK(esp_event_handler_register(IP_EVENT, IP_EVENT_STA_GOT_IP,
                                                   &WifiEventHandler, nullptr));
    }
    std::string ssid = CONFIG_WIFI_SSID;
    std::string pass = CONFIG_WIFI_PASSWORD;
    Settings::GetString("wifi_ssid", &ssid);
    Settings::GetString("wifi_password", &pass);
    if (ssid.empty()) {
        ESP_LOGW(TAG, "Wi-Fi SSID not configured; set CONFIG_WIFI_SSID or NVS wifi_ssid");
        return false;
    }
    wifi_config_t sta = {};
    std::snprintf(reinterpret_cast<char*>(sta.sta.ssid), sizeof(sta.sta.ssid), "%s", ssid.c_str());
    std::snprintf(reinterpret_cast<char*>(sta.sta.password), sizeof(sta.sta.password), "%s", pass.c_str());
    ESP_ERROR_CHECK(esp_wifi_set_mode(WIFI_MODE_STA));
    ESP_ERROR_CHECK(esp_wifi_set_config(WIFI_IF_STA, &sta));
    ESP_ERROR_CHECK(esp_wifi_start());
    EventBits_t bits = xEventGroupWaitBits(s_wifi_events, kWifiConnectedBit,
                                           pdFALSE, pdTRUE, pdMS_TO_TICKS(timeout_ms));
    bool ok = (bits & kWifiConnectedBit) != 0;
    ESP_LOGI(TAG, "Wi-Fi %s", ok ? "connected" : "connect failed");
    return ok;
}

std::string Board::MacAddress() const {
    uint8_t mac[6] = {0};
    esp_read_mac(mac, ESP_MAC_WIFI_STA);
    char buf[18];
    std::snprintf(buf, sizeof(buf), "%02x:%02x:%02x:%02x:%02x:%02x",
                  mac[0], mac[1], mac[2], mac[3], mac[4], mac[5]);
    return buf;
}

DeviceIdentity Board::Identity() const {
    DeviceIdentity d;
    d.mac = MacAddress();
    d.uuid = client_id_;
    d.language = CONFIG_LANGUAGE_CODE;
    d.chip_model = CONFIG_IDF_TARGET;
    d.board_type = CONFIG_BOARD_TYPE;
    d.board_name = CONFIG_BOARD_NAME;
    d.manufacturer = CONFIG_BOARD_MANUFACTURER;
    d.app_name = "voxmate";
    d.app_version = PROJECT_VER;

    uint32_t flash = 0;
    if (esp_flash_get_size(nullptr, &flash) == ESP_OK) d.flash_size = flash;
    d.min_free_heap = esp_get_minimum_free_heap_size();

    esp_chip_info_t chip = {};
    esp_chip_info(&chip);
    d.chip_model_id = chip.model;
    d.chip_cores = chip.cores;
    d.chip_revision = chip.revision;
    d.chip_features = chip.features;

    const esp_app_desc_t* app = esp_app_get_description();
    d.compile_time = std::string(app->date) + "T" + std::string(app->time) + "Z";
    d.idf_version = app->idf_ver;
    char sha[65] = {};
    for (int i = 0; i < 32; ++i) {
        std::snprintf(sha + i * 2, sizeof(sha) - i * 2, "%02x", app->app_elf_sha256[i]);
    }
    d.elf_sha256 = sha;

    esp_partition_iterator_t it = esp_partition_find(ESP_PARTITION_TYPE_ANY,
                                                     ESP_PARTITION_SUBTYPE_ANY, nullptr);
    while (it) {
        const esp_partition_t* p = esp_partition_get(it);
        d.partitions.push_back({p->label, p->type, p->subtype, p->address, p->size});
        it = esp_partition_next(it);
    }
    const esp_partition_t* running = esp_ota_get_running_partition();
    if (running) d.ota_label = running->label;

    d.has_display = true;
    d.monochrome = DISPLAY_MONOCHROME;
    d.display_width = DISPLAY_WIDTH;
    d.display_height = DISPLAY_HEIGHT;
    d.glyph_push = VOXMATE_FEATURE_GLYPH_PUSH;

#ifdef CONFIG_VOXMATE_SERIAL_FROM_EFUSE
    // Upstream reads a printable textual serial from eFuse USER_DATA (32 bytes).
    // VoxMate validates its format and the challenge proof; binding still
    // requires entering the 6-digit code in the console.
    uint8_t serial[32] = {0};
    if (esp_efuse_read_field_blob(ESP_EFUSE_USER_DATA, serial, 32 * 8) == ESP_OK) {
        bool printable = true;
        std::size_t len = 0;
        while (len < sizeof(serial) && serial[len] != 0) {
            if (serial[len] < 0x20 || serial[len] > 0x7e) { printable = false; break; }
            ++len;
        }
        if (printable && len > 0) {
            d.has_serial = true;
            d.serial_number.assign(reinterpret_cast<const char*>(serial), len);
        }
    }
#endif
    return d;
}

void Board::SetLed(bool on, const std::string& color, int brightness) {
    (void)color;
    led_on_ = on;
    led_brightness_ = brightness;
    gpio_set_level(BUILTIN_LED_GPIO, on ? 1 : 0);
    ESP_LOGI(TAG, "LED on=%d brightness=%d", on ? 1 : 0, brightness);
}

void Board::SetDisplayText(const std::string& text) {
    display_text_ = text;
    ESP_LOGI(TAG, "DISPLAY: %s", text.c_str());
}

bool Board::GpioWrite(int pin, bool level) {
    if (pin < 0 || pin >= 40) return false;
    gpio_config_t io = {};
    io.pin_bit_mask = 1ULL << pin;
    io.mode = GPIO_MODE_OUTPUT;
    gpio_config(&io);
    gpio_set_level(static_cast<gpio_num_t>(pin), level ? 1 : 0);
    return true;
}

bool Board::GpioRead(int pin, bool* level) {
    if (pin < 0 || pin >= 40) return false;
    gpio_config_t io = {};
    io.pin_bit_mask = 1ULL << pin;
    io.mode = GPIO_MODE_INPUT;
    gpio_config(&io);
    *level = gpio_get_level(static_cast<gpio_num_t>(pin)) != 0;
    return true;
}

void Board::Reboot() {
    esp_restart();
}

}  // namespace voxmate
