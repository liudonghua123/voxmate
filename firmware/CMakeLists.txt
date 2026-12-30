# VoxMate ESP32 firmware — ESP-IDF >= 5.3 (configured against release/v6.1).
# Build with:
#   idf.py set-target esp32s3
#   idf.py build
cmake_minimum_required(VERSION 3.16)

include($ENV{IDF_PATH}/tools/cmake/project.cmake)
idf_build_set_property(MINIMAL_BUILD ON)

# Reported as application.version in the v2 OTA request and User-Agent.
set(PROJECT_VER "1.0.0")
project(voxmate)
