#pragma once
#include <stdint.h>
typedef struct {
    int model;
    int cores;
    int revision;
    uint32_t features;
} esp_chip_info_t;
void esp_chip_info(esp_chip_info_t *out_info);

