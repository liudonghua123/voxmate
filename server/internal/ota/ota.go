// Package ota implements the device bootstrap / activation / firmware
// endpoint, wire-compatible with the XiaoZhi OTA HTTP API
// (POST /xiaozhi/ota/ and POST /xiaozhi/ota/activate), including the v2
// request layout and activation proof described in upstream docs/ota.md.
package ota

import (
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"net/http"
	"strconv"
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

// partitionEntry mirrors one entry of the upstream v2 "partition_table" array.
type partitionEntry struct {
	Label   string `json:"label"`
	Type    int    `json:"type"`
	Subtype int    `json:"subtype"`
	Address int64  `json:"address"`
	Size    int64  `json:"size"`
}

// otaRequest is the complete upstream version-2 query body. Unknown fields
// are ignored; older clients that only send a subset remain supported.
type otaRequest struct {
	Version       int    `json:"version"`
	Language      string `json:"language"`
	MacAddress    string `json:"mac_address"`
	UUID          string `json:"uuid"`
	FlashSize     int64  `json:"flash_size"`
	ChipModelName string `json:"chip_model_name"`
	Application   struct {
		Name        string `json:"name"`
		Version     string `json:"version"`
		CompileTime string `json:"compile_time"`
		IDFVersion  string `json:"idf_version"`
		ElfSHA256   string `json:"elf_sha256"`
	} `json:"application"`
	PartitionTable []partitionEntry `json:"partition_table"`
	Ota            struct {
		Label string `json:"label"`
	} `json:"ota"`
	Board struct {
		Type         string `json:"type"`
		Name         string `json:"name"`
		Manufacturer string `json:"manufacturer"`
	} `json:"board"`
	Protocol struct {
		Features map[string]bool `json:"features"`
	} `json:"protocol"`
}

// activationProof is the v2 activation body (upstream docs/ota.md §4).
type activationProof struct {
	Algorithm    string `json:"algorithm"`
	SerialNumber string `json:"serial_number"`
	Challenge    string `json:"challenge"`
	HMAC         string `json:"hmac"`
}

// Query handles POST /xiaozhi/ota/ — device bootstrap.
// The response deliberately omits "mqtt": upstream firmware selects MQTT
// whenever that object is present, so WebSocket requires it to be absent.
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
			Board:    boardOf(&req, c.GetHeader("User-Agent")),
			Firmware: firmwareOf(&req, c.GetHeader("User-Agent")),
		}
		h.DB.Create(&dev)
		newDevice = true
	}
	h.syncIdentity(&dev, &req, c)

	resp := gin.H{
		"websocket": gin.H{
			"url":   wsURL(h.Cfg.BaseURL),
			"token": h.Cfg.DeviceToken,
		},
		"server_time": gin.H{
			"timestamp":       time.Now().UnixMilli(),
			"timezone_offset": timezoneOffsetMinutes(),
		},
		"firmware": h.firmwareFor(&dev, &req),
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
	if ver, _ := strconv.Atoi(c.GetHeader("Activation-Version")); ver == 2 {
		if err := h.verifyV2Proof(c, &dev); err != nil {
			c.JSON(http.StatusBadRequest, gin.H{"message": err.Error()})
			return
		}
	}
	if !dev.Activated {
		c.JSON(http.StatusAccepted, gin.H{"message": "Device activation pending"})
		return
	}
	c.JSON(http.StatusOK, gin.H{"message": "Device activated", "device_id": dev.ID})
}

// verifyV2Proof validates and records the serial-number proof. VoxMate still
// requires an operator to bind the displayed 6-digit code in the console:
// a valid proof is never sufficient to self-activate a device. When
// VOXMATE_ACTIVATION_HMAC_KEY is set the proof is verified strictly against
// the deployment's provisioning key; otherwise the proof is format-checked
// and recorded (the upstream service defines its own provisioning policy).
func (h *Handler) verifyV2Proof(c *gin.Context, dev *model.Device) error {
	var p activationProof
	if err := c.ShouldBindJSON(&p); err != nil {
		return fmt.Errorf("invalid v2 activation body")
	}
	if p.Algorithm != "" && !strings.EqualFold(p.Algorithm, "hmac-sha256") {
		return fmt.Errorf("unsupported activation algorithm")
	}
	if len(p.HMAC) != 64 || !isLowerHex(p.HMAC) {
		return fmt.Errorf("invalid hmac proof")
	}
	if hdr := c.GetHeader("Serial-Number"); hdr != "" {
		if p.SerialNumber != "" && p.SerialNumber != hdr {
			return fmt.Errorf("serial number mismatch")
		}
		p.SerialNumber = hdr
	}
	if p.Challenge != "" {
		var ac model.ActivationCode
		// A bound device may still poll once before it notices 200, by which
		// time the code is already marked used — accept the challenge anyway.
		if err := h.DB.Where("device_id = ? AND challenge = ?", dev.ID, p.Challenge).
			First(&ac).Error; err != nil {
			return fmt.Errorf("unknown activation challenge")
		}
	}
	if key := h.Cfg.ActivationHMACKey; key != "" {
		if !hmac.Equal([]byte(proofHMAC(key, p.SerialNumber, p.Challenge)), []byte(p.HMAC)) {
			return fmt.Errorf("activation proof rejected")
		}
	}
	raw, _ := json.Marshal(p)
	updates := map[string]any{"activation_proof": string(raw), "activation_version": 2}
	if p.SerialNumber != "" {
		updates["serial_number"] = p.SerialNumber
	}
	if err := h.DB.Model(dev).Updates(updates).Error; err != nil {
		return err
	}
	dev.ActivationProof = string(raw)
	dev.ActivationVersion = 2
	if p.SerialNumber != "" {
		dev.SerialNumber = p.SerialNumber
	}
	return nil
}

// proofHMAC derives the expected 64-char lowercase hex proof:
// HMAC-SHA256(key = SHA256("<provisioning key>:<serial>"), msg = challenge).
func proofHMAC(key, serial, challenge string) string {
	derived := sha256.Sum256([]byte(key + ":" + serial))
	m := hmac.New(sha256.New, derived[:])
	_, _ = m.Write([]byte(challenge))
	return hex.EncodeToString(m.Sum(nil))
}

func isLowerHex(s string) bool {
	if len(s) == 0 {
		return false
	}
	for _, r := range s {
		if !((r >= '0' && r <= '9') || (r >= 'a' && r <= 'f')) {
			return false
		}
	}
	return true
}

// syncIdentity persists the hardware identity reported by the v2 OTA request
// and the identity headers. Omitted fields keep their previous value, mirroring
// the firmware's own NVS behaviour for omitted configuration properties.
func (h *Handler) syncIdentity(dev *model.Device, req *otaRequest, c *gin.Context) {
	ua := c.GetHeader("User-Agent")
	lang := req.Language
	if lang == "" {
		lang = c.GetHeader("Accept-Language")
	}
	ver, _ := strconv.Atoi(c.GetHeader("Activation-Version"))
	updates := map[string]any{}
	set := func(field string, value any, ok bool) {
		if ok {
			updates[field] = value
		}
	}
	set("mac", c.GetHeader("Device-Id"), c.GetHeader("Device-Id") != "" && dev.MAC != c.GetHeader("Device-Id"))
	set("board", boardOf(req, ua), boardOf(req, ua) != "" && dev.Board != boardOf(req, ua))
	set("firmware", firmwareOf(req, ua), firmwareOf(req, ua) != "" && dev.Firmware != firmwareOf(req, ua))
	set("chip_model", req.ChipModelName, req.ChipModelName != "" && dev.ChipModel != req.ChipModelName)
	set("flash_size", req.FlashSize, req.FlashSize > 0 && dev.FlashSize != req.FlashSize)
	set("ota_label", req.Ota.Label, req.Ota.Label != "" && dev.OtaLabel != req.Ota.Label)
	set("board_name", req.Board.Name, req.Board.Name != "" && dev.BoardName != req.Board.Name)
	set("manufacturer", req.Board.Manufacturer, req.Board.Manufacturer != "" && dev.Manufacturer != req.Board.Manufacturer)
	set("elf_sha256", req.Application.ElfSHA256, req.Application.ElfSHA256 != "" && dev.ElfSHA256 != req.Application.ElfSHA256)
	set("idf_version", req.Application.IDFVersion, req.Application.IDFVersion != "" && dev.IDFVersion != req.Application.IDFVersion)
	set("user_agent", ua, ua != "" && dev.UserAgent != ua)
	set("language", lang, lang != "" && dev.Language != lang)
	set("activation_version", ver, ver > 0 && dev.ActivationVersion != ver)
	set("serial_number", c.GetHeader("Serial-Number"), c.GetHeader("Serial-Number") != "" && dev.SerialNumber != c.GetHeader("Serial-Number"))
	if len(req.Protocol.Features) > 0 {
		b, _ := json.Marshal(req.Protocol.Features)
		if string(b) != "null" && dev.Features != string(b) {
			set("features", string(b), true)
		}
	}
	if len(req.PartitionTable) > 0 {
		b, _ := json.Marshal(req.PartitionTable)
		set("partition_table", string(b), dev.PartitionTable != string(b))
	}
	if len(updates) == 0 {
		return
	}
	_ = h.DB.Model(dev).Updates(updates).Error
	// Keep the in-memory copy in sync for firmwareFor in the same request.
	if v, ok := updates["mac"].(string); ok {
		dev.MAC = v
	}
	if v, ok := updates["board"].(string); ok {
		dev.Board = v
	}
	if v, ok := updates["firmware"].(string); ok {
		dev.Firmware = v
	}
	if v, ok := updates["chip_model"].(string); ok {
		dev.ChipModel = v
	}
	if v, ok := updates["flash_size"].(int64); ok {
		dev.FlashSize = v
	}
	if v, ok := updates["ota_label"].(string); ok {
		dev.OtaLabel = v
	}
	if v, ok := updates["board_name"].(string); ok {
		dev.BoardName = v
	}
	if v, ok := updates["partition_table"].(string); ok {
		dev.PartitionTable = v
	}
	if v, ok := updates["features"].(string); ok {
		dev.Features = v
	}
	if v, ok := updates["language"].(string); ok {
		dev.Language = v
	}
}

// boardOf prefers the body board.type, falling back to the User-Agent
// "BOARD_NAME/version" form as upstream firmware allows.
func boardOf(req *otaRequest, ua string) string {
	if req != nil && req.Board.Type != "" {
		return req.Board.Type
	}
	if i := strings.Index(ua, "/"); i > 0 {
		return ua[:i]
	}
	return ""
}

func firmwareOf(req *otaRequest, ua string) string {
	if req != nil && req.Application.Version != "" {
		return req.Application.Version
	}
	if i := strings.Index(ua, "/"); i >= 0 && i+1 < len(ua) {
		return ua[i+1:]
	}
	return ""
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

// firmwareFor picks the newest compatible firmware record for this device.
// Upstream docs/ota.md §5 requires matching board, chip, flash size and the
// inactive OTA partition size; a 16MB image must never be offered to a 4MB
// board. Only the newest compatible record decides — no fallback to older
// builds that happen to pass the filters.
// Preview describes the firmware decision a device would get on its next OTA
// query, derived entirely from the identity persisted by its last request.
// It lets the console answer "which devices will this release actually reach?"
// without waking the hardware.
type Preview struct {
	Board                 string `json:"board"`
	CurrentVersion        string `json:"current_version"`
	Firmware              gin.H  `json:"firmware"`
	WillUpgrade           bool   `json:"will_upgrade"`
	InactivePartitionSize int64  `json:"inactive_partition_size"`
	CompatibleCount       int    `json:"compatible_count"`
	TotalCount            int    `json:"total_count"`
}

// PreviewFor evaluates firmware candidates for a device using its stored v2
// identity instead of a live OTA request.
func (h *Handler) PreviewFor(dev *model.Device) Preview {
	board := dev.Board
	if board == "" {
		board = "default"
	}
	var candidates []model.Firmware
	if err := h.DB.Where("tenant_id = ? AND board = ?", dev.TenantID, board).
		Order("id desc").Find(&candidates).Error; err != nil {
		candidates = nil
	}
	inactive := inactiveAppPartitionSize(nil, dev)
	compatible := 0
	for _, fw := range candidates {
		if firmwareCompatible(fw, dev, nil, inactive) {
			compatible++
		}
	}
	fw := h.firmwareFor(dev, nil)
	upgrade := false
	if u, ok := fw["url"].(string); ok && u != "" {
		upgrade = true
	}
	return Preview{
		Board: board, CurrentVersion: dev.Firmware, Firmware: fw,
		WillUpgrade: upgrade, InactivePartitionSize: inactive,
		CompatibleCount: compatible, TotalCount: len(candidates),
	}
}

func (h *Handler) firmwareFor(dev *model.Device, req *otaRequest) gin.H {
	board := dev.Board
	if board == "" {
		board = "default"
	}
	var candidates []model.Firmware
	if err := h.DB.Where("tenant_id = ? AND board = ?", dev.TenantID, board).
		Order("id desc").Find(&candidates).Error; err != nil {
		return gin.H{"version": dev.Firmware, "url": ""}
	}
	inactive := inactiveAppPartitionSize(req, dev)
	for _, fw := range candidates {
		if !firmwareCompatible(fw, dev, req, inactive) {
			continue
		}
		if fw.URL != "" && (fw.Force || versionNewer(fw.Version, dev.Firmware)) {
			out := gin.H{"version": fw.Version, "url": fw.URL}
			if fw.Force {
				out["force"] = 1
			}
			return out
		}
		break
	}
	return gin.H{"version": dev.Firmware, "url": ""}
}

func firmwareCompatible(fw model.Firmware, dev *model.Device, req *otaRequest, inactive int64) bool {
	chip := dev.ChipModel
	if req != nil && req.ChipModelName != "" {
		chip = req.ChipModelName
	}
	if fw.Chip != "" && (chip == "" || !strings.EqualFold(fw.Chip, chip)) {
		return false
	}
	flash := dev.FlashSize
	if req != nil && req.FlashSize > 0 {
		flash = req.FlashSize
	}
	if fw.FlashSize != 0 && fw.FlashSize != flash {
		return false
	}
	name := dev.BoardName
	if req != nil && req.Board.Name != "" {
		name = req.Board.Name
	}
	if fw.BoardName != "" && (name == "" || !strings.EqualFold(fw.BoardName, name)) {
		return false
	}
	// Only enforce the binary size when the device reported its partition
	// table; otherwise an older client could never be upgraded at all.
	if fw.AppSize > 0 && inactive > 0 && fw.AppSize > inactive {
		return false
	}
	return true
}

// inactiveAppPartitionSize returns the size of the OTA slot the device would
// flash into, derived from the v2 partition_table array (type=0 app,
// subtype=16/17 ota_0/ota_1). Zero means "unknown".
func inactiveAppPartitionSize(req *otaRequest, dev *model.Device) int64 {
	var entries []partitionEntry
	if req != nil {
		entries = req.PartitionTable
	}
	if len(entries) == 0 && dev != nil && dev.PartitionTable != "" {
		_ = json.Unmarshal([]byte(dev.PartitionTable), &entries)
	}
	label := ""
	if req != nil {
		label = req.Ota.Label
	}
	if label == "" && dev != nil {
		label = dev.OtaLabel
	}
	var smallest, inactive int64
	for _, e := range entries {
		if e.Type != 0 || (e.Subtype != 16 && e.Subtype != 17) || e.Size <= 0 {
			continue
		}
		if smallest == 0 || e.Size < smallest {
			smallest = e.Size
		}
		if e.Label != label && (inactive == 0 || e.Size < inactive) {
			inactive = e.Size
		}
	}
	if inactive == 0 {
		return smallest
	}
	return inactive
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
