#ifndef VOXMATE_OTA_H_
#define VOXMATE_OTA_H_

#include <cstdint>
#include <string>

namespace voxmate {

struct OtaResponse {
    bool has_activation = false;
    std::string activation_code;
    std::string activation_message;
    std::string activation_challenge;

    bool has_websocket = false;
    std::string ws_url;
    std::string ws_token;

    bool has_firmware = false;
    std::string firmware_version;
    std::string firmware_url;
    bool force = false;

    bool has_server_time = false;
    int64_t server_time_ms = 0;
    int timezone_offset = 0;
};

/** VoxMate OTA v2 client: bootstrap, activation polling and OTA flashing. */
class Ota {
public:
    bool CheckVersion(OtaResponse* out);
    /** Polls POST /xiaozhi/ota/activate until HTTP 200 (console binding). */
    bool Activate(const OtaResponse& resp, int max_attempts = 10);
    /** Downloads a binary and writes it to the inactive OTA slot, then reboots. */
    bool StartUpgrade(const std::string& url);
    void MarkCurrentVersionValid();
    std::string CurrentVersion() const;
    std::string CheckVersionUrl() const;
    bool IsNewVersion(const std::string& candidate) const;

private:
    bool HttpPostJson(const std::string& url,
                      const std::string& body,
                      const std::string& activation_version,
                      const std::string& serial,
                      int* status_code,
                      std::string* response);
    std::string ActivationProof(const std::string& challenge,
                                const std::string& serial) const;
};

}  // namespace voxmate

#endif /* VOXMATE_OTA_H_ */
