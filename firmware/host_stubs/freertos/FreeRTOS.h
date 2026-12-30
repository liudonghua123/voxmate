#pragma once
#include <stdint.h>
#define BIT0 (1 << 0)
#define pdFALSE 0
#define pdTRUE 1
typedef uint32_t TickType_t;
#define pdMS_TO_TICKS(ms) ((TickType_t)(ms))

