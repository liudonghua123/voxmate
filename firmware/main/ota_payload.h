#ifndef VOXMATE_OTA_PAYLOAD_H_
#define VOXMATE_OTA_PAYLOAD_H_

#include <cstdint>
#include <string>
#include <vector>

namespace voxmate {

struct PartitionEntry {
    std::string label;
    int type = 0;
    int subtype = 0;
    uint64_t address = 0;
    uint64_t size = 0;
};

/** Hardware/runtime facts collected from ESP-IDF on the device.
 *  This struct is transport-independent so the JSON builder below can be
 *  compiled and contract-tested on a host without ESP-IDF. */
struct DeviceIdentity {
    std::string mac;             // Device-Id header, aa:bb:cc:dd:ee:ff
    std::string uuid;            // persisted Client-Id (UUID v4)
    std::string language;        // Accept-Language, e.g. zh-CN
    std::string chip_model;      // CONFIG_IDF_TARGET
    std::string board_type;      // board.type
    std::string board_name;      // board.name / User-Agent prefix
    std::string manufacturer;    // board.manufacturer

    std::string app_name = "voxmate";
    std::string app_version;     // PROJECT_VER
    std::string compile_time;    // app_desc->date + "T" + time + "Z"
    std::string idf_version;     // app_desc->idf_ver
    std::string elf_sha256;      // 64 lowercase hex chars

    uint64_t flash_size = 0;
    uint64_t min_free_heap = 0;
    int chip_model_id = 0;
    int chip_cores = 0;
    int chip_revision = 0;
    uint32_t chip_features = 0;

    std::string ota_label;       // running OTA partition label
    std::vector<PartitionEntry> partitions;

    bool has_display = false;
    bool monochrome = true;
    int display_width = 0;
    int display_height = 0;

    std::string ssid;            // optional Wi-Fi telemetry
    int rssi = 0;
    int channel = 0;
    std::string ip;

    bool has_serial = false;     // enables activation v2
    std::string serial_number;
    bool glyph_push = false;     // display capability bit
};

std::string JsonEscape(const std::string& s);
inline std::string JStr(const std::string& s) { return "\"" + JsonEscape(s) + "\""; }

/** Same capability map as upstream Protocol::AddClientCapabilities. */
std::string BuildCapabilitiesJson(bool glyph_push);

/** Complete upstream v2 OTA query body (docs/ota.md §2.2), including
 *  "protocol": {"features": ...}. */
std::string BuildOtaRequestJson(const DeviceIdentity& id);

/** {} for activation v1; {algorithm, serial_number, challenge, hmac} for v2. */
std::string BuildActivationPayload(const std::string& serial,
                                    const std::string& challenge,
                                    const std::string& hmac_hex);

/** Device -> server hello frame payload (no session_id yet). */
std::string BuildHelloJson(int upstream_sample_rate, bool glyph_push);

/** JSON-RPC 2.0 result / error envelope for type:"mcp" frames. */
std::string BuildMcpResult(int64_t rpc_id, const std::string& result_json);
std::string BuildMcpError(int64_t rpc_id, int code, const std::string& message);

/** Parse a dot-separated semantic version; extra components count as newer. */
bool VersionNewer(const std::string& candidate, const std::string& current);

}  // namespace voxmate

#endif /* VOXMATE_OTA_PAYLOAD_H_ */
