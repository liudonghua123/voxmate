#pragma once
#include "FreeRTOS.h"
typedef void *EventGroupHandle_t;
typedef uint32_t EventBits_t;
EventGroupHandle_t xEventGroupCreate(void);
EventBits_t xEventGroupWaitBits(EventGroupHandle_t group, EventBits_t bits,
                                int clear_on_exit, int wait_for_all, TickType_t timeout);
EventBits_t xEventGroupSetBits(EventGroupHandle_t group, EventBits_t bits);

