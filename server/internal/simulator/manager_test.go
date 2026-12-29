package simulator

import (
	"testing"

	"github.com/voxmate/voxmate/server/internal/config"
	"github.com/voxmate/voxmate/server/internal/ota"
	"github.com/voxmate/voxmate/server/internal/testutil"
)

func TestManagerTenantIsolationAndMissingID(t *testing.T) {
	db := testutil.DB(t)
	otaH := &ota.Handler{Cfg: &config.Config{BaseURL: "http://127.0.0.1:1"}, DB: db}
	m := NewManager(db, otaH, "http://127.0.0.1:1")
	defer m.Close()

	// Unknown ids must not panic.
	if d, ok := m.Get(1, "does-not-exist"); ok || d != nil {
		t.Fatal("unknown id must return nil,false")
	}
	if err := m.Command(1, "does-not-exist", "say", "hello"); err == nil {
		t.Fatal("command on unknown id must fail")
	}

	d, err := m.Create(1, "虚拟设备 A", "voxmate-sim", "1.0.0-sim")
	if err != nil {
		t.Fatalf("create: %v", err)
	}
	if got, ok := m.Get(1, d.cfg.ID); !ok || got != d {
		t.Fatal("owner cannot get its own virtual device")
	}
	if got, ok := m.Get(2, d.cfg.ID); ok || got != nil {
		t.Fatal("other tenant must not see virtual device")
	}
	if len(m.List(1)) != 1 || len(m.List(2)) != 0 {
		t.Fatal("List tenant isolation broken")
	}
	if m.Remove(2, d.cfg.ID) {
		t.Fatal("other tenant must not remove virtual device")
	}
	if err := m.Command(1, d.cfg.ID, "bogus", ""); err == nil {
		t.Fatal("unknown command must fail")
	}
	// The fake OTA endpoint is unreachable, so mic commands must fail cleanly
	// instead of panicking while the device is offline.
	if err := m.Command(1, d.cfg.ID, "say", "你好"); err == nil {
		t.Fatal("say on offline virtual device must fail cleanly")
	}
	if err := m.Command(1, d.cfg.ID, "reboot", ""); err != nil {
		t.Fatalf("reboot command: %v", err)
	}
	if !m.Remove(1, d.cfg.ID) {
		t.Fatal("owner cannot remove virtual device")
	}
	if len(m.List(1)) != 0 {
		t.Fatal("device still listed after Remove")
	}
}

func TestDeviceStateAndToolExecution(t *testing.T) {
	d := New(Config{Label: "sim", Board: "voxmate-sim"})
	if d.Snapshot().LED.Color != "#84cc16" {
		t.Fatal("unexpected default LED color")
	}
	res, err := d.execTool("self.led.set_state", map[string]any{
		"on": true, "color": "#ff5500", "brightness": float64(85),
	})
	if err != nil {
		t.Fatal(err)
	}
	led := d.Snapshot().LED
	if !led.On || led.Color != "#ff5500" || led.Brightness != 85 {
		t.Fatalf("LED state not applied: %+v / %+v", led, res)
	}
	if _, err := d.execTool("self.audio.set_volume", map[string]any{"volume": float64(150)}); err != nil {
		t.Fatal(err)
	}
	if got := d.Snapshot().Volume; got != 100 {
		t.Fatalf("volume must be clamped to 100, got %d", got)
	}
	if _, err := d.execTool("self.gpio.write", map[string]any{"pin": float64(12), "level": true}); err != nil {
		t.Fatal(err)
	}
	got, err := d.execTool("self.gpio.read", map[string]any{"pin": float64(12)})
	if err != nil || got.(map[string]any)["level"] != true {
		t.Fatalf("GPIO state not persisted: %+v err=%v", got, err)
	}
	if _, err := d.execTool("self.unknown_tool", nil); err == nil {
		t.Fatal("unknown tool must fail")
	}
	if len(d.toolDescriptors()) != 8 {
		t.Fatalf("expected 8 device tools, got %d", len(d.toolDescriptors()))
	}
	d.emit("system", "boot", nil)
	d.emit("system", "ready", nil)
	if evs := d.Events(10); len(evs) != 2 || evs[1].Message != "ready" {
		t.Fatalf("unexpected event ring: %+v", evs)
	}
}
