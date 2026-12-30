/** Host-side contract generator for the firmware's portable payload code.
 *  Emits TSV lines consumed by tools/ota_contract_test.py, which sends the
 *  generated OTA request to a live VoxMate server and asserts the response. */
#include "mcp_tools.h"
#include "ota_payload.h"
#include "voxmate_config.h"

#include <iostream>
#include <string>

using namespace voxmate;

namespace {
DeviceIdentity SampleIdentity() {
    DeviceIdentity d;
    d.mac = "02:10:20:30:40:50";
    d.uuid = "11111111-2222-4333-8444-555555555555";
    d.language = "zh-CN";
    d.chip_model = "esp32s3";
    d.board_type = CONFIG_BOARD_TYPE;
    d.board_name = CONFIG_BOARD_NAME;
    d.manufacturer = CONFIG_BOARD_MANUFACTURER;
    d.app_name = "voxmate";
    d.app_version = PROJECT_VER;
    d.compile_time = "Dec 31 2026T00:00:00Z";
    d.idf_version = "v6.1";
    d.elf_sha256 = std::string(64, 'a');
    d.flash_size = 16777216;
    d.min_free_heap = 180000;
    d.chip_model_id = 9;
    d.chip_cores = 2;
    d.chip_revision = 2;
    d.chip_features = 18;
    d.ota_label = "ota_0";
    d.partitions = {
        {"nvs", 1, 2, 0x9000, 0x4000},
        {"otadata", 1, 0, 0xd000, 0x2000},
        {"phy_init", 1, 1, 0xf000, 0x1000},
        {"ota_0", 0, 16, 0x20000, 4128768},
        {"ota_1", 0, 17, 0x410000, 4128768},
        {"assets", 1, 130, 0x800000, 8388608},
    };
    d.has_display = true;
    d.monochrome = true;
    d.display_width = 128;
    d.display_height = 64;
    d.glyph_push = VOXMATE_FEATURE_GLYPH_PUSH;
    return d;
}

void Emit(const char* key, const std::string& value) {
    std::cout << key << '\t' << value << '\n';
}
}  // namespace

int main() {
    DeviceIdentity d = SampleIdentity();
    Emit("ota_request", BuildOtaRequestJson(d));
    Emit("hello", BuildHelloJson(CONFIG_VOXMATE_HELLO_SAMPLE_RATE, d.glyph_push));
    Emit("capabilities", BuildCapabilitiesJson(d.glyph_push));
    Emit("activation_v1", BuildActivationPayload("", "", ""));
    Emit("activation_v2", BuildActivationPayload("SN-0001", "challenge-123", std::string(64, 'b')));

    SelfTools tools;
    Emit("tools_list", tools.ToolsListResult(1));
    Emit("call_volume", tools.HandleCall(2, "self.audio.set_volume", "{\"volume\":42}"));
    Emit("call_gpio_write", tools.HandleCall(3, "self.gpio.write", "{\"pin\":5,\"level\":true}"));
    Emit("call_gpio_read", tools.HandleCall(4, "self.gpio.read", "{\"pin\":5}"));
    Emit("call_unknown", tools.HandleCall(5, "self.no_such_tool", "{}"));

    Emit("version_2.0.0_1.0.0", VersionNewer("2.0.0", "1.0.0") ? "true" : "false");
    Emit("version_1.0.0_2.0.0", VersionNewer("1.0.0", "2.0.0") ? "true" : "false");
    Emit("version_2.5.4.0_2.5.4", VersionNewer("2.5.4.0", "2.5.4") ? "true" : "false");
    Emit("version_2.5.4-beta_2.5.4", VersionNewer("2.5.4-beta", "2.5.4") ? "true" : "false");
    return 0;
}
