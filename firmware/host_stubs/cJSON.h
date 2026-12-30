#pragma once
#include <stddef.h>
typedef struct cJSON {
    struct cJSON *next;
    struct cJSON *child;
    int type;
    char *valuestring;
    double valuedouble;
    int valueint;
    char *string;
} cJSON;
#define cJSON_IsObject(x) ((x) != NULL && (x)->type == 6)
#define cJSON_IsString(x) ((x) != NULL && (x)->type == 4 && (x)->valuestring != NULL)
#define cJSON_IsNumber(x) ((x) != NULL && (x)->type == 8)
cJSON *cJSON_Parse(const char *value);
void cJSON_Delete(cJSON *item);
char *cJSON_PrintUnformatted(const cJSON *item);
void cJSON_free(void *object);
cJSON *cJSON_GetObjectItemCaseSensitive(const cJSON *object, const char *string);

