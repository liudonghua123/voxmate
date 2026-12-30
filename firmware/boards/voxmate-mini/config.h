#ifndef _VOXMATE_BOARD_CONFIG_H_
#define _VOXMATE_BOARD_CONFIG_H_

/* VoxMate Mini (ESP32-C3, 4MB) — minimal pin map. */

#define AUDIO_INPUT_SAMPLE_RATE   16000
#define AUDIO_OUTPUT_SAMPLE_RATE  24000

#define AUDIO_I2S_GPIO_WS         GPIO_NUM_8
#define AUDIO_I2S_GPIO_BCLK       GPIO_NUM_7
#define AUDIO_I2S_GPIO_DIN        GPIO_NUM_4
#define AUDIO_I2S_GPIO_DOUT       GPIO_NUM_6

#define BOOT_BUTTON_GPIO          GPIO_NUM_9
#define BUILTIN_LED_GPIO          GPIO_NUM_3

#define DISPLAY_WIDTH             64
#define DISPLAY_HEIGHT            32
#define DISPLAY_MONOCHROME        true

#endif /* _VOXMATE_BOARD_CONFIG_H_ */
