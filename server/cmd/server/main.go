// VoxMate server — modern multi-tenant AI voice assistant backend for
// ESP32-class hardware. Wire-compatible with the XiaoZhi AI protocols.
package main

import (
	"fmt"
	"log"
	"os"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"

	"github.com/voxmate/voxmate/server/internal/api"
	"github.com/voxmate/voxmate/server/internal/config"
	"github.com/voxmate/voxmate/server/internal/device"
	"github.com/voxmate/voxmate/server/internal/hub"
	"github.com/voxmate/voxmate/server/internal/llm"
	"github.com/voxmate/voxmate/server/internal/mcpgw"
	"github.com/voxmate/voxmate/server/internal/model"
	"github.com/voxmate/voxmate/server/internal/ota"
	"github.com/voxmate/voxmate/server/internal/push"
	"github.com/voxmate/voxmate/server/internal/simulator"
	"github.com/voxmate/voxmate/server/internal/store"
)

func main() {
	cfg := config.Load()
	db := store.Open(cfg.DBPath)

	h := hub.New()
	gw := &mcpgw.Gateway{DB: db, Hub: h}
	pushSvc := &push.Service{DB: db, Hub: h}
	otaH := &ota.Handler{Cfg: cfg, DB: db}

	var asr llm.ASR
	if cfg.ASRURL != "" {
		asr = &llm.HTTPASR{URL: cfg.ASRURL, Key: cfg.ASRKey}
	}
	var tts llm.TTS
	if cfg.TTSURL != "" {
		tts = &llm.HTTPTTS{URL: cfg.TTSURL, Key: cfg.TTSKey}
	}
	devSrv := &device.Server{
		Cfg: cfg, DB: db, Hub: h, GW: gw,
		LLM: llm.NewOpenAIChat(cfg.LLMBaseURL, cfg.LLMAPIKey),
		ASR: asr,
		TTS: tts,
	}
	if cfg.LLMModel != "" {
		// default model is resolved per-agent; the provider falls back to
		// the model passed at call time.
	}

	r := gin.Default()
	r.Use(cors())

	// --- device-facing endpoints (XiaoZhi-compatible) ---
	r.POST("/xiaozhi/ota/", otaH.Query)
	r.POST("/xiaozhi/ota/activate", otaH.Activate)
	r.GET("/xiaozhi/v1/", devSrv.HandleWS)

	// --- outbound MCP endpoint for external agents ---
	r.POST("/mcp", gw.HTTPHandler(tenantFromAPIKey(db)))

	// --- virtual firmware simulator (console + CLI share the same emulation) ---
	simMgr := simulator.NewManager(db, otaH, cfg.BaseURL)
	defer simMgr.Close()

	// --- admin REST API ---
	a := &api.API{Cfg: cfg, DB: db, Hub: h, GW: gw, Push: pushSvc, OTA: otaH, Sim: simMgr}
	a.Routes(r)

	// --- static web console (production single-binary mode) ---
	webDir := os.Getenv("VOXMATE_WEB_DIR")
	if webDir == "" {
		webDir = "web"
	}
	if stat, err := os.Stat(webDir); err == nil && stat.IsDir() {
		r.Static("/assets", webDir+"/assets")
		r.NoRoute(func(c *gin.Context) {
			c.File(webDir + "/index.html")
		})
		log.Printf("serving web console from %s", webDir)
	}

	log.Printf("VoxMate listening on %s (OTA: POST /xiaozhi/ota/  WS: /xiaozhi/v1/  MCP: /mcp)", cfg.Addr)
	if err := r.Run(cfg.Addr); err != nil {
		log.Fatal(err)
	}
}

func tenantFromAPIKey(db *gorm.DB) func(string) (uint, error) {
	return func(key string) (uint, error) {
		if key == "" {
			return 0, fmt.Errorf("missing api key")
		}
		var t model.Tenant
		if err := db.Where("api_key = ?", key).First(&t).Error; err != nil {
			return 0, err
		}
		return t.ID, nil
	}
}

func cors() gin.HandlerFunc {
	return func(c *gin.Context) {
		c.Writer.Header().Set("Access-Control-Allow-Origin", "*")
		c.Writer.Header().Set("Access-Control-Allow-Headers", "Content-Type, Authorization, X-API-Key, Device-Id, Client-Id, Protocol-Version")
		c.Writer.Header().Set("Access-Control-Allow-Methods", "GET, POST, PUT, DELETE, OPTIONS")
		if c.Request.Method == "OPTIONS" {
			c.AbortWithStatus(204)
			return
		}
		c.Next()
	}
}
