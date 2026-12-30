#pragma once
#include <stdint.h>
#include <time.h>
typedef long suseconds_t;
struct timeval { time_t tv_sec; suseconds_t tv_usec; };
int settimeofday(const struct timeval *tv, const void *tz);
int setenv(const char *name, const char *value, int overwrite);

