// Package model defines the GORM data model. Every business table carries
// TenantID so a single deployment can serve many isolated organizations.
package model

import (
	"time"
)

type Tenant struct {
	ID        uint      `gorm:"primaryKey" json:"id"`
	Name      string    `gorm:"size:128;not null" json:"name"`
	Slug      string    `gorm:"size:64;uniqueIndex;not null" json:"slug"`
	APIKey    string    `gorm:"size:64;uniqueIndex" json:"api_key"` // used by /mcp endpoint
	CreatedAt time.Time `json:"created_at"`
	UpdatedAt time.Time `json:"updated_at"`
}

type User struct {
	ID           uint      `gorm:"primaryKey" json:"id"`
	TenantID     uint      `gorm:"index;not null" json:"tenant_id"`
	Email        string    `gorm:"size:128;uniqueIndex;not null" json:"email"`
	PasswordHash string    `gorm:"size:256;not null" json:"-"`
	Role         string    `gorm:"size:32;default:owner" json:"role"` // owner / admin / viewer
	CreatedAt    time.Time `json:"created_at"`
}

// Agent is a voice assistant persona bound to a tenant: system prompt,
// chosen LLM/TTS/ASR providers and the set of MCP tools it may use.
type Agent struct {
	ID           uint      `gorm:"primaryKey" json:"id"`
	TenantID     uint      `gorm:"index;not null" json:"tenant_id"`
	Name         string    `gorm:"size:128;not null" json:"name"`
	Description  string    `gorm:"size:512" json:"description"`
	SystemPrompt string    `gorm:"type:text" json:"system_prompt"`
	LLMModel     string    `gorm:"size:128" json:"llm_model"`
	Voice        string    `gorm:"size:64" json:"voice"`
	Language     string    `gorm:"size:16;default:zh-CN" json:"language"`
	Memory       bool      `gorm:"default:true" json:"memory"`
	CreatedAt    time.Time `json:"created_at"`
	UpdatedAt    time.Time `json:"updated_at"`
}

// Device is one registered hardware client (ESP32, web client, ...).
type Device struct {
	ID          uint       `gorm:"primaryKey" json:"id"`
	TenantID    uint       `gorm:"index;not null" json:"tenant_id"`
	AgentID     *uint      `gorm:"index" json:"agent_id"`
	Agent       *Agent     `json:"agent,omitempty"`
	Name        string     `gorm:"size:128" json:"name"`
	MAC         string     `gorm:"size:32;index" json:"mac"`      // Device-Id header
	ClientID    string     `gorm:"size:64;uniqueIndex" json:"client_id"` // Client-Id header (uuid)
	Board       string     `gorm:"size:64" json:"board"`
	Firmware    string     `gorm:"size:32" json:"firmware"`
	Activated   bool       `gorm:"default:false" json:"activated"`
	LastSeenAt  *time.Time `json:"last_seen_at"`
	LastSession string     `gorm:"size:64" json:"last_session"`
	CreatedAt   time.Time  `json:"created_at"`
	UpdatedAt   time.Time  `json:"updated_at"`
}

// ActivationCode is the short code a device displays during binding.
type ActivationCode struct {
	ID        uint       `gorm:"primaryKey" json:"id"`
	TenantID  uint       `gorm:"index;not null" json:"tenant_id"`
	DeviceID  uint       `gorm:"index;not null" json:"device_id"`
	Code      string     `gorm:"size:16;uniqueIndex" json:"code"`
	Challenge string     `gorm:"size:64" json:"challenge"`
	Used      bool       `gorm:"default:false" json:"used"`
	ExpiresAt time.Time  `json:"expires_at"`
	CreatedAt time.Time  `json:"created_at"`
}

// MCPTool is a cloud-side tool exposed over MCP. Devices report their own
// tools at session start; cloud tools are defined here and proxied to HTTP
// endpoints or handled by builtin implementations.
type MCPTool struct {
	ID          uint      `gorm:"primaryKey" json:"id"`
	TenantID    uint      `gorm:"index;not null" json:"tenant_id"`
	Name        string    `gorm:"size:128;not null" json:"name"`
	Description string    `gorm:"size:512" json:"description"`
	InputSchema string    `gorm:"type:text" json:"input_schema"` // JSON schema string
	Kind        string    `gorm:"size:32;default:http" json:"kind"` // http / builtin
	Endpoint    string    `gorm:"size:512" json:"endpoint"`         // for kind=http
	Method      string    `gorm:"size:8;default:POST" json:"method"`
	Headers     string    `gorm:"type:text" json:"headers"` // JSON map
	Enabled     bool      `gorm:"default:true" json:"enabled"`
	CreatedAt   time.Time `json:"created_at"`
}

// PushMessage is a server-initiated message (voice notice / alert / custom /
// system command) that is delivered to online devices or queued for later.
type PushMessage struct {
	ID        uint      `gorm:"primaryKey" json:"id"`
	TenantID  uint      `gorm:"index;not null" json:"tenant_id"`
	DeviceID  *uint     `gorm:"index" json:"device_id"` // nil = broadcast to tenant
	Type      string    `gorm:"size:32" json:"type"`    // notify / alert / custom / system
	Payload   string    `gorm:"type:text" json:"payload"`
	Status    string    `gorm:"size:32;default:pending" json:"status"` // pending / delivered / failed
	CreatedAt time.Time `json:"created_at"`
	UpdatedAt time.Time `json:"updated_at"`
}

// Conversation stores per-device chat history for memory & auditing.
type Conversation struct {
	ID        uint      `gorm:"primaryKey" json:"id"`
	TenantID  uint      `gorm:"index;not null" json:"tenant_id"`
	DeviceID  uint      `gorm:"index;not null" json:"device_id"`
	SessionID string    `gorm:"size:64;index" json:"session_id"`
	Role      string    `gorm:"size:16" json:"role"` // user / assistant / tool
	Content   string    `gorm:"type:text" json:"content"`
	CreatedAt time.Time `json:"created_at"`
}

// Firmware tracks OTA binaries per board.
type Firmware struct {
	ID        uint      `gorm:"primaryKey" json:"id"`
	TenantID  uint      `gorm:"index;not null" json:"tenant_id"`
	Board     string    `gorm:"size:64;index" json:"board"`
	Version   string    `gorm:"size:32" json:"version"`
	URL       string    `gorm:"size:512" json:"url"`
	Force     bool      `gorm:"default:false" json:"force"`
	CreatedAt time.Time `json:"created_at"`
}
