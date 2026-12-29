// Package push delivers server-initiated messages to devices.
// Types: notify (voice notification), alert, custom, system (reboot/upgrade).
package push

import (
	"encoding/json"
	"fmt"

	"gorm.io/gorm"

	"github.com/voxmate/voxmate/server/internal/hub"
	"github.com/voxmate/voxmate/server/internal/model"
	"github.com/voxmate/voxmate/server/internal/protocol"
)

type Service struct {
	DB  *gorm.DB
	Hub *hub.Hub
}

// Send persists and delivers a push message. deviceID=0 broadcasts to all
// online devices of the tenant.
func (s *Service) Send(tenantID uint, deviceID uint, msgType, payload string) (*model.PushMessage, error) {
	if deviceID != 0 {
		// Ownership check lives here (not in callers) so every entry point —
		// REST API, MCP builtin tools — is covered against cross-tenant pushes.
		var dev model.Device
		if err := s.DB.Where("id = ? AND tenant_id = ?", deviceID, tenantID).First(&dev).Error; err != nil {
			return nil, fmt.Errorf("device %d not found in your tenant", deviceID)
		}
	}
	// Validate the type before persisting, otherwise rejected pushes would
	// still leave phantom "pending" rows in history.
	switch msgType {
	case "alert", "system", "custom", "notify":
	default:
		return nil, fmt.Errorf("unknown push type %q", msgType)
	}
	pm := model.PushMessage{
		TenantID: tenantID, Type: msgType, Payload: payload, Status: "pending",
	}
	if deviceID != 0 {
		pm.DeviceID = &deviceID
	}
	if err := s.DB.Create(&pm).Error; err != nil {
		return nil, err
	}

	var msg any
	sid := ""
	if deviceID != 0 {
		if sess := s.Hub.ByDevice(deviceID); sess != nil {
			sid = sess.ID
		}
	}
	switch msgType {
	case "alert":
		var p struct {
			Status  string `json:"status"`
			Message string `json:"message"`
			Emotion string `json:"emotion"`
		}
		_ = json.Unmarshal([]byte(payload), &p)
		msg = protocol.Alert{Type: "alert", SessionID: sid, Status: p.Status, Message: p.Message, Emotion: p.Emotion}
	case "system":
		var p struct {
			Command string `json:"command"`
		}
		_ = json.Unmarshal([]byte(payload), &p)
		msg = protocol.System{Type: "system", SessionID: sid, Command: p.Command}
	case "custom":
		var p map[string]any
		_ = json.Unmarshal([]byte(payload), &p)
		msg = protocol.Custom{Type: "custom", SessionID: sid, Payload: p}
	case "notify":
		var p struct {
			Text string `json:"text"`
		}
		_ = json.Unmarshal([]byte(payload), &p)
		msg = protocol.Notify{Type: "notify", SessionID: sid, State: "sentence_start", Text: p.Text}
	default:
		return nil, fmt.Errorf("unknown push type %q", msgType)
	}

	delivered := false
	if deviceID != 0 {
		delivered = s.Hub.SendJSON(deviceID, msg) == nil
	} else {
		delivered = s.Hub.BroadcastJSON(tenantID, msg) > 0
	}
	if delivered {
		s.DB.Model(&pm).Update("status", "delivered")
		pm.Status = "delivered"
	}
	return &pm, nil
}
