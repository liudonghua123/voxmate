#ifndef VOXMATE_BOARD_H_
#define VOXMATE_BOARD_H_

#include "ota_payload.h"

#include <string>

namespace voxmate {

/** Board abstraction: hardware identity collection, Wi-Fi and self.* actuators. */
class Board {
public:
    static Board& Instance();

    bool Init();
    bool WifiConnect(int timeout_ms = 30000);

    /** Collects all upstream v2 OTA identity fields from ESP-IDF. */
    DeviceIdentity Identity() const;
    std::string MacAddress() const;
    std::string ClientId() const { return client_id_; }

    void SetLed(bool on, const std::string& color, int brightness);
    void SetDisplayText(const std::string& text);
    bool GpioWrite(int pin, bool level);
    bool GpioRead(int pin, bool* level);
    void Reboot();

private:
    Board() = default;
    std::string client_id_;
    bool led_on_ = false;
    int led_brightness_ = 80;
    std::string display_text_ = "VoxMate ready";
};

}  // namespace voxmate

#endif /* VOXMATE_BOARD_H_ */
