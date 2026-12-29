package push

import (
	"encoding/json"
	"testing"
	"time"

	"github.com/voxmate/voxmate/server/internal/hub"
	"github.com/voxmate/voxmate/server/internal/model"
	"github.com/voxmate/voxmate/server/internal/testutil"
)

func TestSendSingleAndBroadcast(t *testing.T) {
	db := testutil.DB(t)
	h := hub.New()
	svc := &Service{DB: db, Hub: h}
	other := testutil.NewTenant(t, db, "other", "vxm_other_key")
	d1 := testutil.NewDevice(t, db, 1, "02:00:00:00:00:01")
	d2 := testutil.NewDevice(t, db, other.ID, "02:00:00:00:00:02")

	ws1, peer1 := testutil.ConnPairWithServer(t)
	ws2, peer2 := testutil.ConnPairWithServer(t)
	h.Add(&hub.Session{ID: "s1", DeviceID: d1.ID, TenantID: 1, MAC: d1.MAC, Conn: ws1})
	h.Add(&hub.Session{ID: "s2", DeviceID: d2.ID, TenantID: other.ID, MAC: d2.MAC, Conn: ws2})

	pm, err := svc.Send(1, d1.ID, "notify", `{"text":"你好"}`)
	if err != nil || pm.Status != "delivered" {
		t.Fatalf("single push: %+v err=%v", pm, err)
	}
	_ = peer1.SetReadDeadline(time.Now().Add(time.Second))
	_, data, err := peer1.ReadMessage()
	if err != nil {
		t.Fatalf("read notify: %v", err)
	}
	var got map[string]any
	_ = json.Unmarshal(data, &got)
	if got["type"] != "notify" || got["text"] != "你好" || got["state"] != "sentence_start" {
		t.Fatalf("unexpected notify frame: %s", data)
	}

	pm, err = svc.Send(1, 0, "alert", `{"status":"warning","message":"低电量"}`)
	if err != nil || pm.Status != "delivered" || pm.DeviceID != nil {
		t.Fatalf("broadcast push: %+v err=%v", pm, err)
	}
	_ = peer1.SetReadDeadline(time.Now().Add(time.Second))
	_, data, err = peer1.ReadMessage()
	if err != nil {
		t.Fatalf("read alert: %v", err)
	}
	_ = json.Unmarshal(data, &got)
	if got["type"] != "alert" || got["message"] != "低电量" || got["status"] != "warning" {
		t.Fatalf("unexpected alert frame: %s", data)
	}
	// Tenant 2 must receive nothing from tenant 1's broadcast.
	_ = peer2.SetReadDeadline(time.Now().Add(150 * time.Millisecond))
	if _, _, err := peer2.ReadMessage(); err == nil {
		t.Fatal("cross-tenant broadcast leaked")
	}
}

func TestSendValidationAndPending(t *testing.T) {
	db := testutil.DB(t)
	h := hub.New()
	svc := &Service{DB: db, Hub: h}
	other := testutil.NewTenant(t, db, "other2", "vxm_other2_key")
	d1 := testutil.NewDevice(t, db, 1, "02:00:00:00:00:11")
	d2 := testutil.NewDevice(t, db, other.ID, "02:00:00:00:00:12")

	if _, err := svc.Send(1, d2.ID, "notify", `{"text":"leak"}`); err == nil {
		t.Fatal("cross-tenant single push must be rejected")
	}
	if _, err := svc.Send(1, d1.ID, "bogus", `{}`); err == nil {
		t.Fatal("invalid push type must be rejected")
	}
	var count int64
	db.Model(&model.PushMessage{}).Count(&count)
	if count != 0 {
		t.Fatalf("rejected pushes must not create phantom rows, got %d", count)
	}
	pm, err := svc.Send(1, d1.ID, "custom", `{"k":"v"}`)
	if err != nil || pm.Status != "pending" {
		t.Fatalf("offline push should stay pending: %+v err=%v", pm, err)
	}
}
