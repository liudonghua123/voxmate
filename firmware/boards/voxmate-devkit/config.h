#ifndef _VOXMATE_BOARD_CONFIG_H_
#define _VOXMATE_BOARD_CONFIG_H_

/* VoxMate DevKit (ESP32-S3) — pin map and hardware constants.
 * Mirrors upstream main/boards/<board>/config.h conventions. */

#define AUDIO_INPUT_SAMPLE_RATE   16000
#define AUDIO_OUTPUT_SAMPLE_RATE  24000

#define AUDIO_I2S_GPIO_MCLK       GPIO_NUM_3
#define AUDIO_I2S_GPIO_WS         GPIO_NUM_9
#define AUDIO_I2S_GPIO_BCLK       GPIO_NUM_46
#define AUDIO_I2S_GPIO_DIN        GPIO_NUM_14
#define AUDIO_I2S_GPIO_DOUT       GPIO_NUM_10

#define AUDIO_CODEC_I2C_SDA_PIN   GPIO_NUM_41
#define AUDIO_CODEC_I2C_SCL_PIN   GPIO_NUM_42

#define BOOT_BUTTON_GPIO          GPIO_NUM_0
#define BUILTIN_LED_GPIO          GPIO_NUM_48

#define DISPLAY_WIDTH             128
#define DISPLAY_HEIGHT            64
#define DISPLAY_MONOCHROME        true

#endif /* _VOXMATE_BOARD_CONFIG_H_ */
