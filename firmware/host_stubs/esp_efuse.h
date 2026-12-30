#pragma once
#include <stddef.h>
#include "esp_err.h"
esp_err_t esp_efuse_read_field_blob(const void *field, void *dst, size_t dst_size_bits);

