#ifndef VOXMATE_SETTINGS_H_
#define VOXMATE_SETTINGS_H_

#include <string>

namespace voxmate {

/** NVS-backed persistent settings (namespace "voxmate").
 *  The client UUID is generated once and survives reboots and OTA updates. */
class Settings {
public:
    static bool Init();

    static bool GetString(const std::string& key, std::string* out);
    static bool SetString(const std::string& key, const std::string& value);

    static std::string ClientId();
    static std::string OtaUrl(const std::string& fallback);
    static std::string WsUrl();
    static std::string WsToken();
    static void SaveWs(const std::string& url, const std::string& token);
};

}  // namespace voxmate

#endif /* VOXMATE_SETTINGS_H_ */
