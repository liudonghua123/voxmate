#include "ota_payload.h"
#include "voxmate_config.h"

#include <cstdio>
#include <cstring>
#include <sstream>

namespace voxmate {

std::string JsonEscape(const std::string& s) {
    std::string out;
    out.reserve(s.size() + 8);
    for (unsigned char c : s) {
        switch (c) {
            case '"':  out += "\\\""; break;
            case '\\': out += "\\\\"; break;
            case '\b': out += "\\b";  break;
            case '\f': out += "\\f";  break;
            case '\n': out += "\\n";  break;
            case '\r': out += "\\r";  break;
            case '\t': out += "\\t";  break;
            default:
                if (c < 0x20) {
                    char buf[7];
                    std::snprintf(buf, sizeof(buf), "\\u%04x", c);
                    out += buf;
                } else {
                    out += static_cast<char>(c);
                }
        }
    }
    return out;
}

std::string BuildCapabilitiesJson(bool glyph_push) {
    std::string out = "{\"mcp\":";
    out += VOXMATE_FEATURE_MCP ? "true" : "false";
    out += ",\"mcp_20260728\":";
    out += VOXMATE_FEATURE_MCP_20260728 ? "true" : "false";
    out += ",\"udp_probe\":";
    out += VOXMATE_FEATURE_UDP_PROBE ? "true" : "false";
    out += ",\"aec\":";
    out += VOXMATE_FEATURE_AEC ? "true" : "false";
    out += ",\"glyph_push\":";
    out += (glyph_push && VOXMATE_FEATURE_GLYPH_PUSH) ? "true" : "false";
    out += "}";
    return out;
}

std::string BuildOtaRequestJson(const DeviceIdentity& d) {
    std::string j = "{\"version\":2";
    j += ",\"language\":" + JStr(d.language.empty() ? CONFIG_LANGUAGE_CODE : d.language);
    j += ",\"flash_size\":" + std::to_string(d.flash_size);
    j += ",\"minimum_free_heap_size\":" + JStr(std::to_string(d.min_free_heap));
    j += ",\"mac_address\":" + JStr(d.mac);
    j += ",\"uuid\":" + JStr(d.uuid);
    j += ",\"chip_model_name\":" + JStr(d.chip_model);
    j += ",\"chip_info\":{\"model\":" + std::to_string(d.chip_model_id) +
         ",\"cores\":" + std::to_string(d.chip_cores) +
         ",\"revision\":" + std::to_string(d.chip_revision) +
         ",\"features\":" + std::to_string(d.chip_features) + "}";
    j += ",\"application\":{\"name\":" + JStr(d.app_name) +
         ",\"version\":" + JStr(d.app_version.empty() ? PROJECT_VER : d.app_version) +
         ",\"compile_time\":" + JStr(d.compile_time) +
         ",\"idf_version\":" + JStr(d.idf_version) +
         ",\"elf_sha256\":" + JStr(d.elf_sha256) + "}";

    j += ",\"partition_table\":[";
    bool first = true;
    for (const auto& p : d.partitions) {
        if (!first) j += ",";
        first = false;
        j += "{\"label\":" + JStr(p.label) +
             ",\"type\":" + std::to_string(p.type) +
             ",\"subtype\":" + std::to_string(p.subtype) +
             ",\"address\":" + std::to_string(p.address) +
             ",\"size\":" + std::to_string(p.size) + "}";
    }
    j += "]";
    j += ",\"ota\":{\"label\":" + JStr(d.ota_label) + "}";

    if (d.has_display) {
        j += ",\"display\":{\"monochrome\":" + std::string(d.monochrome ? "true" : "false") +
             ",\"width\":" + std::to_string(d.display_width) +
             ",\"height\":" + std::to_string(d.display_height) + "}";
    }
    j += ",\"board\":{\"type\":" + JStr(d.board_type) +
         ",\"name\":" + JStr(d.board_name) +
         ",\"manufacturer\":" + JStr(d.manufacturer);
    if (!d.ssid.empty()) {
        j += ",\"ssid\":" + JStr(d.ssid) +
             ",\"rssi\":" + std::to_string(d.rssi) +
             ",\"channel\":" + std::to_string(d.channel) +
             ",\"ip\":" + JStr(d.ip);
    }
    j += "}";
    j += ",\"protocol\":{\"features\":" + BuildCapabilitiesJson(d.glyph_push) + "}";
    j += "}";
    return j;
}

std::string BuildActivationPayload(const std::string& serial,
                                    const std::string& challenge,
                                    const std::string& hmac_hex) {
    if (serial.empty() || challenge.empty() || hmac_hex.empty()) {
        return "{}";
    }
    return "{\"algorithm\":\"hmac-sha256\",\"serial_number\":" + JStr(serial) +
           ",\"challenge\":" + JStr(challenge) +
           ",\"hmac\":" + JStr(hmac_hex) + "}";
}

std::string BuildHelloJson(int upstream_sample_rate, bool glyph_push) {
    std::string j = "{\"type\":\"hello\",\"version\":2,\"transport\":\"websocket\"";
    j += ",\"features\":" + BuildCapabilitiesJson(glyph_push);
    j += ",\"audio_params\":{\"format\":\"opus\",\"sample_rate\":" +
         std::to_string(upstream_sample_rate) + ",\"channels\":1,\"frame_duration\":60}";
    j += "}";
    return j;
}

std::string BuildMcpResult(int64_t rpc_id, const std::string& result_json) {
    return "{\"jsonrpc\":\"2.0\",\"id\":" + std::to_string(rpc_id) +
           ",\"result\":" + (result_json.empty() ? "{}" : result_json) + "}";
}

std::string BuildMcpError(int64_t rpc_id, int code, const std::string& message) {
    return "{\"jsonrpc\":\"2.0\",\"id\":" + std::to_string(rpc_id) +
           ",\"error\":{\"code\":" + std::to_string(code) +
           ",\"message\":" + JStr(message) + "}}";
}

static std::vector<int> ParseVersion(const std::string& v) {
    std::vector<int> parts;
    std::size_t pos = 0;
    while (pos < v.size() && parts.size() < 8) {
        if (v[pos] < '0' || v[pos] > '9') break;
        int n = 0;
        while (pos < v.size() && v[pos] >= '0' && v[pos] <= '9') {
            n = n * 10 + (v[pos] - '0');
            ++pos;
        }
        parts.push_back(n);
        if (pos < v.size() && v[pos] == '.') ++pos;
    }
    return parts;
}

bool VersionNewer(const std::string& candidate, const std::string& current) {
    auto a = ParseVersion(candidate);
    auto b = ParseVersion(current);
    if (a.empty()) return false;
    const std::size_t n = a.size() > b.size() ? a.size() : b.size();
    for (std::size_t i = 0; i < n; ++i) {
        int av = i < a.size() ? a[i] : 0;
        int bv = i < b.size() ? b[i] : 0;
        if (av != bv) return av > bv;
    }
    return false;
}

}  // namespace voxmate
