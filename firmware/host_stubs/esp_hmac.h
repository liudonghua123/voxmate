#pragma once
#include <stddef.h>
#include <stdint.h>
#include "esp_err.h"
typedef int hmac_key_id_t;
#define HMAC_KEY0 0
esp_err_t esp_hmac_calculate(hmac_key_id_t key_id, const uint8_t *message,
                             size_t message_len, uint8_t *hmac);

