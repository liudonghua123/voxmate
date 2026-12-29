// Package ota implements the device bootstrap / activation / firmware
// endpoint, wire-compatible with the XiaoZhi OTA HTTP API
// (POST /xiaozhi/ota/ and POST /xiaozhi/ota/activate).
package ota

import (
	"crypto/rand"
	"fmt"
	"net/http"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"gorm.io/gorm"

	"github.com/voxmate/voxmate/server/internal/config"
	"github.com/voxmate/voxmate/server/internal/model"
)

type Handler struct {
	Cfg *config.Config
	DB  *gorm.DB
}

type otaRequest struct {
	Version     int    `json:"version"`
	Language    string `json:"language"`
	MacAddress  string `json:"mac_address"`
	UUID        string `json:"uuid"`
	Application struct {
		Name    string `json:"name"`
		Version string `json:"version"`
	} `json:"application"`
	Board struct {
		Type string `json:"type"`
		Name string `json:"name"`
	} `json:"board"`
}

// Query handles POST /xiaozhi/ota/ — device bootstrap.
func (h *Handler) Query(c *gin.Context) {
	mac := c.GetHeader("Device-Id")
	clientID := c.GetHeader("Client-Id")
	if mac == "" || clientID == "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "missing Device-Id/Client-Id headers"})
		return
	}
	var req otaRequest
	_ = c.ShouldBindJSON(&req)

	var dev model.Device
	newDevice := false
	if err := h.DB.Where("client_id = ?", clientID).First(&dev).Error; err != nil {
		// Auto-register the hardware into the default tenant (id 1) and mark
		// it pending activation. An operator can later move it between
		// tenants in the console.
		dev = model.Device{
			TenantID: 1, Name: "新设备 " + shortTail(mac), MAC: mac, ClientID: clientID,
			Board: req.Board.Type, Firmware: req.Application.Version,
		}
		h.DB.Create(&dev)
		newDevice = true
	}
	if dev.MAC != mac {
		h.DB.Model(&dev).Update("mac", mac)
	}
	if req.Application.Version != "" && dev.Firmware != req.Application.Version {
		h.DB.Model(&dev).Update("firmware", req.Application.Version)
	}

	resp := gin.H{
		"websocket": gin.H{
			"url":   wsURL(h.Cfg.BaseURL),
			"token": h.Cfg.DeviceToken,
		},
		"server_time": gin.H{
			"timestamp":       time.Now().UnixMilli(),
			"timezone_offset": timezoneOffsetMinutes(),
		},
		"firmware": h.firmwareFor(&dev),
	}

	if !dev.Activated || newDevice {
		code := h.ensureActivationCode(&dev)
		resp["activation"] = gin.H{
			"code":      code.Code,
			"message":   "voxmate console\n" + code.Code,
			"challenge": code.Challenge,
		}
	}
	c.JSON(http.StatusOK, resp)
}

// Activate handles POST /xiaozhi/ota/activate — device polls until bound.
func (h *Handler) Activate(c *gin.Context) {
	clientID := c.GetHeader("Client-Id")
	var dev model.Device
	if err := h.DB.Where("client_id = ?", clientID).First(&dev).Error; err != nil {
		c.JSON(http.StatusNotFound, gin.H{"message": "unknown device"})
		return
	}
	if !dev.Activated {
		c.JSON(http.StatusAccepted, gin.H{"message": "Device activation pending"})
		return
	}
	c.JSON(http.StatusOK, gin.H{"message": "Device activated", "device_id": dev.ID})
}

// BindByCode is used by the console: enter the code shown on the device,
// attach it to the current tenant and mark it activated.
func (h *Handler) BindByCode(tenantID uint, code string) (*model.Device, error) {
	var dev model.Device
	err := h.DB.Transaction(func(tx *gorm.DB) error {
		var ac model.ActivationCode
		if err := tx.Where("code = ? AND used = false", code).First(&ac).Error; err != nil {
			return fmt.Errorf("invalid or used code")
		}
		if time.Now().After(ac.ExpiresAt) {
			return fmt.Errorf("code expired")
		}
		// Atomic claim: only one caller can flip used=false -> true.
		res := tx.Model(&model.ActivationCode{}).Where("id = ? AND used = false", ac.ID).Update("used", true)
		if res.Error != nil {
			return res.Error
		}
		if res.RowsAffected == 0 {
			return fmt.Errorf("invalid or used code")
		}
		if err := tx.First(&dev, ac.DeviceID).Error; err != nil {
			return err
		}
		return tx.Model(&dev).Updates(map[string]any{"activated": true, "tenant_id": tenantID}).Error
	})
	if err != nil {
		return nil, err
	}
	dev.Activated = true
	dev.TenantID = tenantID
	return &dev, nil
}

func (h *Handler) ensureActivationCode(dev *model.Device) *model.ActivationCode {
	var ac model.ActivationCode
	if err := h.DB.Where("device_id = ? AND used = false", dev.ID).First(&ac).Error; err == nil {
		if time.Now().Before(ac.ExpiresAt) {
			return &ac
		}
	}
	// 6-digit codes have a unique index: retry on the rare collision.
	for i := 0; i < 8; i++ {
		ac = model.ActivationCode{
			TenantID: dev.TenantID, DeviceID: dev.ID,
			Code: randomDigits(6), Challenge: uuid.NewString(),
			ExpiresAt: time.Now().Add(30 * time.Minute),
		}
		if h.DB.Create(&ac).Error == nil {
			return &ac
		}
	}
	return &ac
}

func (h *Handler) firmwareFor(dev *model.Device) gin.H {
	var fw model.Firmware
	board := dev.Board
	if board == "" {
		board = "default"
	}
	if err := h.DB.Where("tenant_id = ? AND board = ?", dev.TenantID, board).
		Order("id desc").First(&fw).Error; err == nil {
		if fw.Force || versionNewer(fw.Version, dev.Firmware) {
			return gin.H{"version": fw.Version, "url": fw.URL}
		}
	}
	return gin.H{"version": dev.Firmware, "url": ""}
}

// shortTail returns the last two bytes of a MAC for a friendly device name.
func shortTail(mac string) string {
	parts := strings.Split(mac, ":")
	if len(parts) >= 2 {
		return strings.ToUpper(parts[len(parts)-2] + parts[len(parts)-1])
	}
	return mac
}

func wsURL(base string) string {
	base = strings.TrimSuffix(base, "/")
	base = strings.Replace(base, "http://", "ws://", 1)
	base = strings.Replace(base, "https://", "wss://", 1)
	return base + "/xiaozhi/v1/"
}

func timezoneOffsetMinutes() int {
	_, offset := time.Now().Zone()
	return offset / 60
}

func randomDigits(n int) string {
	b := make([]byte, n)
	_, _ = rand.Read(b)
	var sb strings.Builder
	for _, v := range b {
		sb.WriteByte('0' + v%10)
	}
	return sb.String()
}

// versionNewer compares dot-separated integer versions ("2.5.5" > "2.5.4").
func versionNewer(a, b string) bool {
	pa := strings.Split(a, ".")
	pb := strings.Split(b, ".")
	n := len(pa)
	if len(pb) > n {
		n = len(pb)
	}
	for i := 0; i < n; i++ {
		var x, y int
		if i < len(pa) {
			fmt.Sscanf(pa[i], "%d", &x)
		}
		if i < len(pb) {
			fmt.Sscanf(pb[i], "%d", &y)
		}
		if x != y {
			return x > y
		}
	}
	return false
}
