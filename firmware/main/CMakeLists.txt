if(CONFIG_BOARD_VOXMATE_MINI)
    set(VOXMATE_BOARD_DIR "../boards/voxmate-mini")
else()
    set(VOXMATE_BOARD_DIR "../boards/voxmate-devkit")
endif()

idf_component_register(
    SRCS
        "main.cc"
        "ota_payload.cc"
        "mcp_tools.cc"
        "settings.cc"
        "board.cc"
        "ota.cc"
        "protocol.cc"
    INCLUDE_DIRS
        "."
        "${VOXMATE_BOARD_DIR}"
    REQUIRES
        esp_http_client
        esp_websocket_client
        esp_ota_ops
        esp_partition
        esp_app_format
        esp_chip_info
        esp_mac
        esp_flash
        esp_system
        nvs_flash
        json
        driver
        esp_hw_support
)
