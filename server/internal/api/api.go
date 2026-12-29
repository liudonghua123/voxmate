// Package api implements the tenant-scoped admin REST API used by the web
// console. All routes sit under /api/v1 and require a JWT.
package api

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"net/http"
	"strconv"
	"strings"

	"github.com/gin-gonic/gin"
	"golang.org/x/crypto/bcrypt"
	"gorm.io/gorm"

	"github.com/voxmate/voxmate/server/internal/auth"
	"github.com/voxmate/voxmate/server/internal/config"
	"github.com/voxmate/voxmate/server/internal/hub"
	"github.com/voxmate/voxmate/server/internal/mcpgw"
	"github.com/voxmate/voxmate/server/internal/model"
	"github.com/voxmate/voxmate/server/internal/ota"
	"github.com/voxmate/voxmate/server/internal/push"
	"github.com/voxmate/voxmate/server/internal/simulator"
)

type API struct {
	Cfg  *config.Config
	DB   *gorm.DB
	Hub  *hub.Hub
	GW   *mcpgw.Gateway
	Push *push.Service
	OTA  *ota.Handler
	Sim  *simulator.Manager
}

func (a *API) Routes(r *gin.Engine) {
	r.POST("/api/v1/auth/login", a.login)

	v1 := r.Group("/api/v1", auth.Middleware(a.Cfg.JWTSecret))
	{
		v1.GET("/me", a.me)
		v1.GET("/stats", a.stats)

		v1.GET("/tenants", a.listTenants)
		v1.POST("/tenants", a.createTenant)
		v1.POST("/tenants/:id/rotate-key", a.rotateAPIKey)

		v1.GET("/simulator", a.listSimulators)
		v1.POST("/simulator", a.createSimulator)
		v1.GET("/simulator/:id", a.getSimulator)
		v1.GET("/simulator/:id/events", a.streamSimulator)
		v1.POST("/simulator/:id/command", a.commandSimulator)
		v1.DELETE("/simulator/:id", a.deleteSimulator)

		agents := v1.Group("/agents")
		{
			agents.GET("", a.listAgents)
			agents.POST("", a.createAgent)
			agents.PUT("/:id", a.updateAgent)
			agents.DELETE("/:id", a.deleteAgent)
		}

		dev := v1.Group("/devices")
		{
			dev.GET("", a.listDevices)
			dev.PUT("/:id", a.updateDevice)
			dev.DELETE("/:id", a.deleteDevice)
			dev.POST("/bind", a.bindDevice)
			dev.GET("/:id/conversations", a.deviceConversations)
			dev.GET("/:id/ota-preview", a.deviceOTAPreview)
		}

		tools := v1.Group("/mcp/tools")
		{
			tools.GET("", a.listTools)
			tools.POST("", a.createTool)
			tools.PUT("/:id", a.updateTool)
			tools.DELETE("/:id", a.deleteTool)
			tools.POST("/:id/test", a.testTool)
		}

		v1.POST("/push", a.sendPush)
		v1.GET("/push", a.listPush)

		fw := v1.Group("/firmware")
		{
			fw.GET("", a.listFirmware)
			fw.POST("", a.createFirmware)
			fw.DELETE("/:id", a.deleteFirmware)
		}
	}
}

// ---------- auth ----------

func (a *API) login(c *gin.Context) {
	var in struct {
		Email    string `json:"email" binding:"required"`
		Password string `json:"password" binding:"required"`
	}
	if err := c.ShouldBindJSON(&in); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	var u model.User
	if err := a.DB.Where("email = ?", in.Email).First(&u).Error; err != nil {
		c.JSON(http.StatusUnauthorized, gin.H{"error": "invalid credentials"})
		return
	}
	if bcrypt.CompareHashAndPassword([]byte(u.PasswordHash), []byte(in.Password)) != nil {
		c.JSON(http.StatusUnauthorized, gin.H{"error": "invalid credentials"})
		return
	}
	token, err := auth.Issue(a.Cfg.JWTSecret, u.ID, u.TenantID, u.Role, a.Cfg.JWTExpireHour)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "token issue failed"})
		return
	}
	c.JSON(http.StatusOK, gin.H{"token": token, "user": u})
}

func (a *API) me(c *gin.Context) {
	var u model.User
	if err := a.DB.First(&u, auth.UserID(c)).Error; err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "user not found"})
		return
	}
	var t model.Tenant
	a.DB.First(&t, u.TenantID)
	c.JSON(http.StatusOK, gin.H{"user": u, "tenant": t})
}

func (a *API) stats(c *gin.Context) {
	tid := auth.TenantID(c)
	var devices, agents, tools, pushes int64
	a.DB.Model(&model.Device{}).Where("tenant_id = ?", tid).Count(&devices)
	a.DB.Model(&model.Agent{}).Where("tenant_id = ?", tid).Count(&agents)
	a.DB.Model(&model.MCPTool{}).Where("tenant_id = ?", tid).Count(&tools)
	a.DB.Model(&model.PushMessage{}).Where("tenant_id = ?", tid).Count(&pushes)
	c.JSON(http.StatusOK, gin.H{
		"devices": devices, "agents": agents, "tools": tools,
		"pushes": pushes, "online": a.Hub.OnlineCount(tid),
	})
}

// ---------- tenants ----------

// listTenants is scoped to the caller's own tenant: a multi-tenant console
// must never leak other tenants' rows (or their MCP API keys).
func (a *API) listTenants(c *gin.Context) {
	var ts []model.Tenant
	a.DB.Where("id = ?", auth.TenantID(c)).Find(&ts)
	c.JSON(http.StatusOK, ts)
}

func (a *API) createTenant(c *gin.Context) {
	var in struct {
		Name     string `json:"name" binding:"required"`
		Slug     string `json:"slug" binding:"required"`
		Email    string `json:"owner_email" binding:"required"`
		Password string `json:"owner_password"`
	}
	if err := c.ShouldBindJSON(&in); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	if in.Password != "" && len(in.Password) < 8 {
		c.JSON(http.StatusBadRequest, gin.H{"error": "owner_password must be at least 8 characters"})
		return
	}
	password := in.Password
	generated := false
	if password == "" {
		password = randHex(8)
		generated = true
	}
	hash, err := bcrypt.GenerateFromPassword([]byte(password), bcrypt.DefaultCost)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "password hashing failed"})
		return
	}
	t := model.Tenant{Name: in.Name, Slug: in.Slug, APIKey: "vxm_" + randHex(16)}
	err = a.DB.Transaction(func(tx *gorm.DB) error {
		if err := tx.Create(&t).Error; err != nil {
			return err
		}
		return tx.Create(&model.User{
			TenantID: t.ID, Email: in.Email, PasswordHash: string(hash), Role: "owner",
		}).Error
	})
	if err != nil {
		c.JSON(http.StatusConflict, gin.H{"error": err.Error()})
		return
	}
	resp := gin.H{"tenant": t}
	if generated {
		// Returned exactly once; only the hash is stored.
		resp["owner_password"] = password
	}
	c.JSON(http.StatusCreated, resp)
}

// rotateAPIKey rotates the caller's own tenant key only.
func (a *API) rotateAPIKey(c *gin.Context) {
	id, _ := strconv.Atoi(c.Param("id"))
	if uint(id) != auth.TenantID(c) {
		c.JSON(http.StatusForbidden, gin.H{"error": "can only rotate your own tenant key"})
		return
	}
	key := "vxm_" + randHex(16)
	if err := a.DB.Model(&model.Tenant{}).Where("id = ?", id).Update("api_key", key).Error; err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}
	c.JSON(http.StatusOK, gin.H{"api_key": key})
}

// ---------- agents ----------

func (a *API) listAgents(c *gin.Context) {
	var items []model.Agent
	a.DB.Where("tenant_id = ?", auth.TenantID(c)).Find(&items)
	c.JSON(http.StatusOK, items)
}

func (a *API) createAgent(c *gin.Context) {
	var ag model.Agent
	if err := c.ShouldBindJSON(&ag); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	if strings.TrimSpace(ag.Name) == "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "name required"})
		return
	}
	ag.ID = 0
	ag.TenantID = auth.TenantID(c)
	if err := a.DB.Create(&ag).Error; err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}
	c.JSON(http.StatusCreated, ag)
}

func (a *API) updateAgent(c *gin.Context) {
	var in model.Agent
	if err := c.ShouldBindJSON(&in); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	if strings.TrimSpace(in.Name) == "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "name required"})
		return
	}
	tid := auth.TenantID(c)
	res := a.DB.Model(&model.Agent{}).Where("id = ? AND tenant_id = ?", c.Param("id"), tid).
		Updates(map[string]any{
			"name": in.Name, "description": in.Description,
			"system_prompt": in.SystemPrompt, "llm_model": in.LLMModel,
			"voice": in.Voice, "language": in.Language, "memory": in.Memory,
		})
	if res.Error != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": res.Error.Error()})
		return
	}
	if res.RowsAffected == 0 {
		c.JSON(http.StatusNotFound, gin.H{"error": "agent not found"})
		return
	}
	c.JSON(http.StatusOK, gin.H{"ok": true})
}

func (a *API) deleteAgent(c *gin.Context) {
	res := a.DB.Where("id = ? AND tenant_id = ?", c.Param("id"), auth.TenantID(c)).Delete(&model.Agent{})
	if res.Error != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": res.Error.Error()})
		return
	}
	if res.RowsAffected == 0 {
		c.JSON(http.StatusNotFound, gin.H{"error": "agent not found"})
		return
	}
	c.JSON(http.StatusOK, gin.H{"ok": true})
}

// ---------- devices ----------

func (a *API) listDevices(c *gin.Context) {
	tid := auth.TenantID(c)
	var items []model.Device
	a.DB.Preload("Agent").Where("tenant_id = ?", tid).Find(&items)
	type devOut struct {
		model.Device
		Online bool `json:"online"`
	}
	out := make([]devOut, 0, len(items))
	for _, d := range items {
		out = append(out, devOut{d, a.Hub.ByDevice(d.ID) != nil})
	}
	c.JSON(http.StatusOK, out)
}

func (a *API) updateDevice(c *gin.Context) {
	var in struct {
		Name    string `json:"name"`
		AgentID *uint  `json:"agent_id"`
	}
	if err := c.ShouldBindJSON(&in); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	if in.Name == "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "name required"})
		return
	}
	if in.AgentID != nil {
		// Prevent attaching another tenant's agent (would leak its prompt).
		var ag model.Agent
		if err := a.DB.Where("id = ? AND tenant_id = ?", *in.AgentID, auth.TenantID(c)).First(&ag).Error; err != nil {
			c.JSON(http.StatusBadRequest, gin.H{"error": "agent not found in your tenant"})
			return
		}
	}
	id, err := strconv.ParseUint(c.Param("id"), 10, 64)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid device id"})
		return
	}
	res := a.DB.Model(&model.Device{}).
		Where("id = ? AND tenant_id = ?", id, auth.TenantID(c)).
		Updates(map[string]any{"name": in.Name, "agent_id": in.AgentID})
	if res.Error != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": res.Error.Error()})
		return
	}
	if res.RowsAffected == 0 {
		c.JSON(http.StatusNotFound, gin.H{"error": "device not found"})
		return
	}
	c.JSON(http.StatusOK, gin.H{"ok": true})
}

func (a *API) deleteDevice(c *gin.Context) {
	res := a.DB.Where("id = ? AND tenant_id = ?", c.Param("id"), auth.TenantID(c)).Delete(&model.Device{})
	if res.Error != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": res.Error.Error()})
		return
	}
	if res.RowsAffected == 0 {
		c.JSON(http.StatusNotFound, gin.H{"error": "device not found"})
		return
	}
	if id, err := strconv.ParseUint(c.Param("id"), 10, 64); err == nil {
		a.Hub.DisconnectDevice(uint(id))
	}
	c.JSON(http.StatusOK, gin.H{"ok": true})
}

// deviceOTAPreview reports what the next OTA query would return for this
// device, using the v2 identity stored at its last check-in. Tenant-scoped.
func (a *API) deviceOTAPreview(c *gin.Context) {
	var dev model.Device
	if err := a.DB.Where("id = ? AND tenant_id = ?", c.Param("id"), auth.TenantID(c)).
		First(&dev).Error; err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "device not found"})
		return
	}
	c.JSON(http.StatusOK, a.OTA.PreviewFor(&dev))
}

// bindDevice activates a pending device by the 6-digit code it displays.
func (a *API) bindDevice(c *gin.Context) {
	var in struct {
		Code string `json:"code" binding:"required"`
	}
	if err := c.ShouldBindJSON(&in); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	dev, err := a.OTA.BindByCode(auth.TenantID(c), in.Code)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	c.JSON(http.StatusOK, dev)
}

func (a *API) deviceConversations(c *gin.Context) {
	var msgs []model.Conversation
	a.DB.Where("device_id = ? AND tenant_id = ?", c.Param("id"), auth.TenantID(c)).
		Order("id desc").Limit(100).Find(&msgs)
	c.JSON(http.StatusOK, msgs)
}

// ---------- MCP tools ----------

func (a *API) listTools(c *gin.Context) {
	tid := auth.TenantID(c)
	var cloud []model.MCPTool
	a.DB.Where("tenant_id = ?", tid).Find(&cloud)
	type devTools struct {
		DeviceID uint       `json:"device_id"`
		Name     string     `json:"name"`
		MAC      string     `json:"mac"`
		Tools    []hub.Tool `json:"tools"`
	}
	var devs []devTools
	for _, s := range a.Hub.ByTenant(tid) {
		var d model.Device
		if a.DB.First(&d, s.DeviceID).Error == nil {
			devs = append(devs, devTools{DeviceID: d.ID, Name: d.Name, MAC: s.MAC, Tools: s.DeviceToolsSnapshot()})
		}
	}
	c.JSON(http.StatusOK, gin.H{"cloud": cloud, "devices": devs})
}

func (a *API) createTool(c *gin.Context) {
	var t model.MCPTool
	if err := c.ShouldBindJSON(&t); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	if strings.TrimSpace(t.Name) == "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "name required"})
		return
	}
	t.ID = 0
	t.TenantID = auth.TenantID(c)
	if err := a.DB.Create(&t).Error; err != nil {
		c.JSON(http.StatusConflict, gin.H{"error": err.Error()})
		return
	}
	c.JSON(http.StatusCreated, t)
}

func (a *API) updateTool(c *gin.Context) {
	var in model.MCPTool
	if err := c.ShouldBindJSON(&in); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	res := a.DB.Model(&model.MCPTool{}).
		Where("id = ? AND tenant_id = ?", c.Param("id"), auth.TenantID(c)).
		Updates(map[string]any{
			"name": in.Name, "description": in.Description,
			"input_schema": in.InputSchema, "kind": in.Kind,
			"endpoint": in.Endpoint, "method": in.Method,
			"headers": in.Headers, "enabled": in.Enabled,
		})
	if res.Error != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": res.Error.Error()})
		return
	}
	if res.RowsAffected == 0 {
		c.JSON(http.StatusNotFound, gin.H{"error": "tool not found"})
		return
	}
	c.JSON(http.StatusOK, gin.H{"ok": true})
}

func (a *API) deleteTool(c *gin.Context) {
	res := a.DB.Where("id = ? AND tenant_id = ?", c.Param("id"), auth.TenantID(c)).Delete(&model.MCPTool{})
	if res.Error != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": res.Error.Error()})
		return
	}
	if res.RowsAffected == 0 {
		c.JSON(http.StatusNotFound, gin.H{"error": "tool not found"})
		return
	}
	c.JSON(http.StatusOK, gin.H{"ok": true})
}

func (a *API) testTool(c *gin.Context) {
	var in struct {
		Arguments json.RawMessage `json:"arguments"`
	}
	_ = c.ShouldBindJSON(&in)
	var t model.MCPTool
	if err := a.DB.Where("id = ? AND tenant_id = ?", c.Param("id"), auth.TenantID(c)).First(&t).Error; err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "tool not found"})
		return
	}
	res, err := a.GW.CallCloudTool(c.Request.Context(), t.TenantID, t.Name, in.Arguments)
	if err != nil {
		c.JSON(http.StatusOK, gin.H{"error": err.Error()})
		return
	}
	c.JSON(http.StatusOK, gin.H{"result": res})
}

// ---------- push ----------

func (a *API) sendPush(c *gin.Context) {
	var in struct {
		DeviceID uint   `json:"device_id"`
		Type     string `json:"type" binding:"required"`
		Payload  string `json:"payload" binding:"required"`
	}
	if err := c.ShouldBindJSON(&in); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	if len(in.Payload) > 16*1024 {
		c.JSON(http.StatusBadRequest, gin.H{"error": "payload too large"})
		return
	}
	pm, err := a.Push.Send(auth.TenantID(c), in.DeviceID, in.Type, in.Payload)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	c.JSON(http.StatusCreated, pm)
}

func (a *API) listPush(c *gin.Context) {
	var items []model.PushMessage
	a.DB.Where("tenant_id = ?", auth.TenantID(c)).Order("id desc").Limit(100).Find(&items)
	c.JSON(http.StatusOK, items)
}

// ---------- firmware ----------

func (a *API) listFirmware(c *gin.Context) {
	var items []model.Firmware
	a.DB.Where("tenant_id = ?", auth.TenantID(c)).Find(&items)
	c.JSON(http.StatusOK, items)
}

func (a *API) createFirmware(c *gin.Context) {
	var f model.Firmware
	if err := c.ShouldBindJSON(&f); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	if strings.TrimSpace(f.Board) == "" || strings.TrimSpace(f.Version) == "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "board and version required"})
		return
	}
	f.ID = 0
	f.TenantID = auth.TenantID(c)
	if err := a.DB.Create(&f).Error; err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}
	c.JSON(http.StatusCreated, f)
}

func (a *API) deleteFirmware(c *gin.Context) {
	res := a.DB.Where("id = ? AND tenant_id = ?", c.Param("id"), auth.TenantID(c)).Delete(&model.Firmware{})
	if res.Error != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": res.Error.Error()})
		return
	}
	if res.RowsAffected == 0 {
		c.JSON(http.StatusNotFound, gin.H{"error": "firmware not found"})
		return
	}
	c.JSON(http.StatusOK, gin.H{"ok": true})
}

// ---------- helpers ----------

func randHex(n int) string {
	b := make([]byte, n)
	_, _ = rand.Read(b)
	return hex.EncodeToString(b)
}
