// Package config loads VoxMate server configuration from env / file.
package config

import (
	"os"
	"strconv"
)

type Config struct {
	Addr          string // listen address, e.g. :8080
	DBPath        string // sqlite file path
	JWTSecret     string
	JWTExpireHour int
	BaseURL       string // public base url, used in OTA responses
	DeviceToken   string // shared device access token (Bearer) for ws handshake
	DataDir       string

	// ActivationHMACKey enables strict verification of the upstream v2
	// serial-number activation proof. Empty = record the proof but accept it
	// (no provisioning policy configured).
	ActivationHMACKey string

	// LLM provider (OpenAI-compatible chat completions)
	LLMBaseURL string
	LLMAPIKey  string
	LLMModel   string

	// ASR / TTS providers (HTTP, pluggable)
	ASRURL string
	ASRKey string
	TTSURL string
	TTSKey string
}

func getenv(k, def string) string {
	if v := os.Getenv(k); v != "" {
		return v
	}
	return def
}

func getint(k string, def int) int {
	if v := os.Getenv(k); v != "" {
		if n, err := strconv.Atoi(v); err == nil {
			return n
		}
	}
	return def
}

func Load() *Config {
	return &Config{
		Addr:          getenv("VOXMATE_ADDR", ":8080"),
		DBPath:        getenv("VOXMATE_DB", "voxmate.db"),
		JWTSecret:     getenv("VOXMATE_JWT_SECRET", "voxmate-dev-secret-change-me"),
		JWTExpireHour: getint("VOXMATE_JWT_EXPIRE_HOUR", 72),
		BaseURL:       getenv("VOXMATE_BASE_URL", "http://localhost:8080"),
		DeviceToken:   getenv("VOXMATE_DEVICE_TOKEN", "dev-device-token"),
		DataDir:       getenv("VOXMATE_DATA_DIR", "data"),

		ActivationHMACKey: getenv("VOXMATE_ACTIVATION_HMAC_KEY", ""),

		LLMBaseURL: getenv("VOXMATE_LLM_BASE_URL", "https://api.openai.com/v1"),
		LLMAPIKey:  getenv("VOXMATE_LLM_API_KEY", ""),
		LLMModel:   getenv("VOXMATE_LLM_MODEL", "gpt-4o-mini"),

		ASRURL: getenv("VOXMATE_ASR_URL", ""),
		ASRKey: getenv("VOXMATE_ASR_KEY", ""),
		TTSURL: getenv("VOXMATE_TTS_URL", ""),
		TTSKey: getenv("VOXMATE_TTS_KEY", ""),
	}
}
