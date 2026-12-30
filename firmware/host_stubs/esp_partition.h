#pragma once
#include <stddef.h>
#include <stdint.h>
#define ESP_PARTITION_TYPE_ANY 0xff
#define ESP_PARTITION_SUBTYPE_ANY 0xff
typedef struct {
    char label[17];
    int type;
    int subtype;
    uint32_t address;
    size_t size;
} esp_partition_t;
typedef struct esp_partition_iterator_opaque_t *esp_partition_iterator_t;
esp_partition_iterator_t esp_partition_find(int type, int subtype, const char *label);
const esp_partition_t *esp_partition_get(esp_partition_iterator_t it);
esp_partition_iterator_t esp_partition_next(esp_partition_iterator_t it);

