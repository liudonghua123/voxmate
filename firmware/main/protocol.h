#ifndef VOXMATE_PROTOCOL_H_
#define VOXMATE_PROTOCOL_H_

#include <esp_event.h>
#include <esp_websocket_client.h>

#include <functional>
#include <string>

namespace voxmate {

/** XiaoZhi / VoxMate WebSocket v1 transport: hello, text control frames,
 *  server push and device MCP JSON-RPC. */
class Protocol {
public:
    Protocol();
    ~Protocol();

    bool Connect(const std::string& url, const std::string& token);
    void Disconnect();
    bool IsConnected() const;
    bool SendText(const std::string& text);
    bool SendHello(int sample_rate, bool glyph_push);
    /** Pumps incoming events for timeout_ms; returns false on fatal error. */
    bool Pump(int timeout_ms);

    const std::string& SessionId() const { return session_id_; }
    void OnText(std::function<void(const std::string& type)> cb) { on_text_ = std::move(cb); }

private:
    static void WsEventHandler(void* arg, esp_event_base_t base,
                               int32_t event_id, void* data);
    void HandleText(const std::string& text);
    void HandleMcp(const std::string& payload);

    esp_websocket_client_handle_t client_ = nullptr;
    bool connected_ = false;
    bool hello_done_ = false;
    bool fatal_ = false;
    std::string session_id_;
    std::function<void(const std::string& type)> on_text_;
};

}  // namespace voxmate

#endif /* VOXMATE_PROTOCOL_H_ */
