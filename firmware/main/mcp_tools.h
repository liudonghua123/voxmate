#ifndef VOXMATE_MCP_TOOLS_H_
#define VOXMATE_MCP_TOOLS_H_

#include <cstdint>
#include <map>
#include <string>

namespace voxmate {

struct SelfState {
    bool led_on = false;
    std::string led_color = "#00ff88";
    int led_brightness = 80;
    int volume = 70;
    std::string display = "VoxMate ready";
    std::map<int, bool> gpio;
};

/** Device-side MCP tools (self.*), matching the VoxMate simulator's tool
 *  catalog so real hardware and virtual devices expose the same interface. */
class SelfTools {
public:
    /** JSON-RPC result for tools/list (also answers server/discover). */
    std::string ToolsListResult(int64_t rpc_id) const;

    /** JSON-RPC response for tools/call with params.name / params.arguments. */
    std::string HandleCall(int64_t rpc_id, const std::string& name,
                           const std::string& args_json);

    const SelfState& state() const { return st_; }

private:
    SelfState st_;
};

}  // namespace voxmate

#endif /* VOXMATE_MCP_TOOLS_H_ */
