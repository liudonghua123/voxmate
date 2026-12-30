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
        app_update
        esp_partition
        esp_app_format
        esp_system
        esp_hw_support
        spi_flash
        esp_event
        esp_netif
        esp_wifi
        nvs_flash
        cjson
        esp_driver_gpio
        freertos
        log
)
