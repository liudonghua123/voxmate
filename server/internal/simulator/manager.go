package simulator

import (
	"context"
	"fmt"
	"sync"
	"time"

	"github.com/google/uuid"
	"gorm.io/gorm"

	"github.com/voxmate/voxmate/server/internal/ota"
)

// Manager owns in-process virtual firmware instances for the web console.
type Manager struct {
	mu        sync.RWMutex
	devs      map[string]*entry
	db        *gorm.DB
	ota       *ota.Handler
	serverURL string
}

type entry struct {
	tenantID uint
	dev      *Device
	subs     map[chan Event]struct{}
}

// NewManager creates a console-backed firmware simulator manager.
func NewManager(db *gorm.DB, otaH *ota.Handler, serverURL string) *Manager {
	return &Manager{
		devs: map[string]*entry{}, db: db, ota: otaH, serverURL: serverURL,
	}
}

// Create spawns a new virtual firmware instance owned by tenantID.
func (m *Manager) Create(tenantID uint, label, board, firmware string) (*Device, error) {
	if m.ota == nil {
		return nil, fmt.Errorf("simulator unavailable")
	}
	m.mu.Lock()
	cfg := Config{
		ID:        uuid.NewString(),
		ServerURL: m.serverURL,
		Label:     label,
		Board:     board,
		Firmware:  firmware,
		// Bind the emulated hardware into the caller's tenant through the
		// exact same activation code path a real ESP32 uses.
		BindCode: func(code string) error {
			_, err := m.ota.BindByCode(tenantID, code)
			return err
		},
	}
	d := New(cfg)
	e := &entry{tenantID: tenantID, dev: d, subs: map[chan Event]struct{}{}}
	d.cfg.OnEvent = func(ev Event) {
		m.mu.RLock()
		defer m.mu.RUnlock()
		en := m.devs[d.cfg.ID]
		if en == nil {
			return
		}
		for ch := range en.subs {
			select {
			case ch <- ev:
			default: // slow subscriber: drop rather than block firmware
			}
		}
	}
	m.devs[d.cfg.ID] = e
	m.mu.Unlock()
	d.Start()
	return d, nil
}

// Get returns a device if it belongs to tenantID.
func (m *Manager) Get(tenantID uint, id string) (*Device, bool) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	e, ok := m.devs[id]
	if !ok || e.tenantID != tenantID {
		return nil, false
	}
	return e.dev, true
}

// List returns all virtual devices of a tenant.
func (m *Manager) List(tenantID uint) []State {
	m.mu.RLock()
	defer m.mu.RUnlock()
	out := make([]State, 0, len(m.devs))
	for _, e := range m.devs {
		if e.tenantID == tenantID {
			out = append(out, e.dev.Snapshot())
		}
	}
	return out
}

// Remove stops and deletes a virtual device.
func (m *Manager) Remove(tenantID uint, id string) bool {
	m.mu.Lock()
	e, ok := m.devs[id]
	if !ok || e.tenantID != tenantID {
		m.mu.Unlock()
		return false
	}
	delete(m.devs, id)
	for ch := range e.subs {
		close(ch)
	}
	m.mu.Unlock()
	e.dev.Stop()
	return true
}

// Subscribe returns a live event channel for one virtual device.
func (m *Manager) Subscribe(tenantID uint, id string) (<-chan Event, func(), error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	e, ok := m.devs[id]
	if !ok || e.tenantID != tenantID {
		return nil, nil, fmt.Errorf("virtual device not found")
	}
	ch := make(chan Event, 64)
	e.subs[ch] = struct{}{}
	unsub := func() {
		m.mu.Lock()
		defer m.mu.Unlock()
		if en := m.devs[id]; en != nil {
			if _, ok := en.subs[ch]; ok {
				delete(en.subs, ch)
				close(ch)
			}
		}
	}
	return ch, unsub, nil
}

// Close stops all virtual devices (used on graceful shutdown).
func (m *Manager) Close() {
	m.mu.Lock()
	devs := m.devs
	m.devs = map[string]*entry{}
	for _, e := range devs {
		for ch := range e.subs {
			close(ch)
		}
	}
	m.mu.Unlock()
	for _, e := range devs {
		e.dev.Stop()
	}
}

// Command dispatches an operator action to a virtual device.
func (m *Manager) Command(tenantID uint, id, command, text string) error {
	d, ok := m.Get(tenantID, id)
	if !ok {
		return fmt.Errorf("virtual device not found")
	}
	switch command {
	case "say":
		return d.Say(text)
	case "wake":
		if text == "" {
			text = "小智小智"
		}
		return d.WakeWord(text)
	case "abort":
		return d.Abort("console")
	case "reboot":
		d.Reboot()
	case "stop":
		d.Stop()
	case "start":
		d.Start()
	default:
		return fmt.Errorf("unknown command %q", command)
	}
	return nil
}

// WaitOnline blocks until the device reaches the online phase or timeout.
func (m *Manager) WaitOnline(tenantID uint, id string, timeout time.Duration) (State, error) {
	deadline := time.Now().Add(timeout)
	for time.Now().Before(deadline) {
		d, ok := m.Get(tenantID, id)
		if !ok {
			return State{}, fmt.Errorf("virtual device not found")
		}
		st := d.Snapshot()
		if st.Phase == "online" {
			return st, nil
		}
		time.Sleep(100 * time.Millisecond)
	}
	return State{}, context.DeadlineExceeded
}
