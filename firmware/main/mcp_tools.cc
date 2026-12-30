#include "mcp_tools.h"
#include "ota_payload.h"

#include <algorithm>
#include <cstdlib>

namespace voxmate {

namespace {

// Minimal field extractors for a flat JSON object (enough for self.* args).
bool FindBool(const std::string& json, const std::string& key, bool* out) {
    const std::string needle = "\"" + key + "\"";
    std::size_t p = json.find(needle);
    if (p == std::string::npos) return false;
    p = json.find(':', p + needle.size());
    if (p == std::string::npos) return false;
    ++p;
    while (p < json.size() && (json[p] == ' ' || json[p] == '\t')) ++p;
    if (json.compare(p, 4, "true") == 0) { *out = true; return true; }
    if (json.compare(p, 5, "false") == 0) { *out = false; return true; }
    return false;
}

bool FindInt(const std::string& json, const std::string& key, int* out) {
    const std::string needle = "\"" + key + "\"";
    std::size_t p = json.find(needle);
    if (p == std::string::npos) return false;
    p = json.find(':', p + needle.size());
    if (p == std::string::npos) return false;
    ++p;
    while (p < json.size() && (json[p] == ' ' || json[p] == '\t')) ++p;
    if (p >= json.size() || (json[p] != '-' && (json[p] < '0' || json[p] > '9'))) return false;
    char* end = nullptr;
    *out = static_cast<int>(std::strtol(json.c_str() + p, &end, 10));
    return end != json.c_str() + p;
}

bool FindString(const std::string& json, const std::string& key, std::string* out) {
    const std::string needle = "\"" + key + "\"";
    std::size_t p = json.find(needle);
    if (p == std::string::npos) return false;
    p = json.find(':', p + needle.size());
    if (p == std::string::npos) return false;
    ++p;
    while (p < json.size() && (json[p] == ' ' || json[p] == '\t')) ++p;
    if (p >= json.size() || json[p] != '"') return false;
    std::size_t start = ++p;
    while (p < json.size() && json[p] != '"') {
        if (json[p] == '\\' && p + 1 < json.size()) ++p;
        ++p;
    }
    if (p >= json.size()) return false;
    *out = json.substr(start, p - start);
    return true;
}

int Clamp(int v, int lo, int hi) { return std::max(lo, std::min(hi, v)); }

const char* kEmptySchema = "{\"type\":\"object\",\"properties\":{}}";

}  // namespace

std::string SelfTools::ToolsListResult(int64_t rpc_id) const {
    std::string r = "{\"tools\":[";
    r += "{\"name\":\"self.led.set_state\",\"description\":\"Control the RGB LED\",\"inputSchema\":{\"type\":\"object\",\"properties\":{\"on\":{\"type\":\"boolean\"},\"color\":{\"type\":\"string\"},\"brightness\":{\"type\":\"integer\"}}}},";
    r += "{\"name\":\"self.audio.set_volume\",\"description\":\"Set speaker volume (0-100)\",\"inputSchema\":{\"type\":\"object\",\"properties\":{\"volume\":{\"type\":\"integer\"}}}},";
    r += "{\"name\":\"self.audio.get_volume\",\"description\":\"Get speaker volume\",\"inputSchema\":" + std::string(kEmptySchema) + "},";
    r += "{\"name\":\"self.display.set_text\",\"description\":\"Show text on device display\",\"inputSchema\":{\"type\":\"object\",\"properties\":{\"text\":{\"type\":\"string\"}}}},";
    r += "{\"name\":\"self.gpio.write\",\"description\":\"Write a digital GPIO pin\",\"inputSchema\":{\"type\":\"object\",\"properties\":{\"pin\":{\"type\":\"integer\"},\"level\":{\"type\":\"boolean\"}}}},";
    r += "{\"name\":\"self.gpio.read\",\"description\":\"Read a digital GPIO pin\",\"inputSchema\":{\"type\":\"object\",\"properties\":{\"pin\":{\"type\":\"integer\"}}}},";
    r += "{\"name\":\"self.get_status\",\"description\":\"Read hardware status\",\"inputSchema\":" + std::string(kEmptySchema) + "},";
    r += "{\"name\":\"self.reboot\",\"description\":\"Reboot the device\",\"inputSchema\":" + std::string(kEmptySchema) + "}";
    r += "]}";
    return BuildMcpResult(rpc_id, r);
}

std::string SelfTools::HandleCall(int64_t rpc_id, const std::string& name,
                                   const std::string& args_json) {
    if (name == "self.led.set_state") {
        bool on = false;
        int brightness = 0;
        std::string color;
        if (FindBool(args_json, "on", &on)) st_.led_on = on;
        if (FindString(args_json, "color", &color) && !color.empty()) st_.led_color = color;
        if (FindInt(args_json, "brightness", &brightness)) st_.led_brightness = Clamp(brightness, 0, 100);
        return BuildMcpResult(rpc_id, "{\"on\":" + std::string(st_.led_on ? "true" : "false") +
            ",\"color\":" + JStr(st_.led_color) + ",\"brightness\":" + std::to_string(st_.led_brightness) + "}");
    }
    if (name == "self.audio.set_volume") {
        int volume = 0;
        if (FindInt(args_json, "volume", &volume)) st_.volume = Clamp(volume, 0, 100);
        return BuildMcpResult(rpc_id, "{\"volume\":" + std::to_string(st_.volume) + "}");
    }
    if (name == "self.audio.get_volume") {
        return BuildMcpResult(rpc_id, "{\"volume\":" + std::to_string(st_.volume) + "}");
    }
    if (name == "self.display.set_text") {
        std::string text;
        if (FindString(args_json, "text", &text)) st_.display = text;
        return BuildMcpResult(rpc_id, "{\"text\":" + JStr(st_.display) + "}");
    }
    if (name == "self.gpio.write") {
        int pin = -1, level_i = 0;
        bool level = false;
        if (!FindInt(args_json, "pin", &pin) || pin < 0) {
            return BuildMcpError(rpc_id, -32602, "invalid gpio pin");
        }
        FindBool(args_json, "level", &level);
        FindInt(args_json, "level", &level_i);
        if (level_i != 0) level = true;
        st_.gpio[pin] = level;
        return BuildMcpResult(rpc_id, "{\"pin\":" + std::to_string(pin) +
            ",\"level\":" + (level ? "true" : "false") + "}");
    }
    if (name == "self.gpio.read") {
        int pin = -1;
        if (!FindInt(args_json, "pin", &pin) || pin < 0) {
            return BuildMcpError(rpc_id, -32602, "invalid gpio pin");
        }
        bool level = st_.gpio.count(pin) ? st_.gpio[pin] : false;
        return BuildMcpResult(rpc_id, "{\"pin\":" + std::to_string(pin) +
            ",\"level\":" + (level ? "true" : "false") + "}");
    }
    if (name == "self.get_status") {
        std::string r = "{\"led\":{\"on\":" + std::string(st_.led_on ? "true" : "false") +
            ",\"color\":" + JStr(st_.led_color) + ",\"brightness\":" + std::to_string(st_.led_brightness) +
            "},\"volume\":" + std::to_string(st_.volume) +
            ",\"display\":" + JStr(st_.display) + ",\"gpio\":{";
        bool first = true;
        for (const auto& kv : st_.gpio) {
            if (!first) r += ",";
            first = false;
            r += "\"" + std::to_string(kv.first) + "\":" + (kv.second ? "true" : "false");
        }
        r += "}}";
        return BuildMcpResult(rpc_id, r);
    }
    if (name == "self.reboot") {
        return BuildMcpResult(rpc_id, "{\"ok\":true}");
    }
    return BuildMcpError(rpc_id, -32601, "unknown tool: " + name);
}

}  // namespace voxmate
