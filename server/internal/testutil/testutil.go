// Package testutil provides shared fixtures for VoxMate regression tests.
package testutil

import (
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"

	"github.com/gorilla/websocket"
	"gorm.io/gorm"

	"github.com/voxmate/voxmate/server/internal/model"
	"github.com/voxmate/voxmate/server/internal/store"
)

// DB opens an isolated SQLite database seeded with the default tenant.
func DB(t *testing.T) *gorm.DB {
	t.Helper()
	db := store.Open(filepath.Join(t.TempDir(), "voxmate-test.db"))
	t.Cleanup(func() {
		if sqlDB, err := db.DB(); err == nil {
			_ = sqlDB.Close()
		}
	})
	return db
}

// NewTenant creates an additional isolated tenant with a known API key.
func NewTenant(t *testing.T, db *gorm.DB, slug, key string) model.Tenant {
	t.Helper()
	tn := model.Tenant{Name: slug, Slug: slug, APIKey: key}
	if err := db.Create(&tn).Error; err != nil {
		t.Fatalf("create tenant %s: %v", slug, err)
	}
	return tn
}

// NewDevice creates a device owned by tenantID.
func NewDevice(t *testing.T, db *gorm.DB, tenantID uint, mac string) model.Device {
	t.Helper()
	d := model.Device{
		TenantID: tenantID, Name: "test-" + mac, MAC: mac,
		ClientID: "client-" + mac, Activated: true,
	}
	if err := db.Create(&d).Error; err != nil {
		t.Fatalf("create device: %v", err)
	}
	return d
}

var upgrader = websocket.Upgrader{}

// ConnPair returns one end of a live WebSocket pair (the other end is kept
// alive by an httptest server until cleanup).
func ConnPair(t *testing.T) *websocket.Conn {
	t.Helper()
	client, _ := ConnPairWithServer(t)
	return client
}

// ConnPairWithServer returns both ends of a live WebSocket pair. The client
// end is what the Hub writes to; the server end stays idle so tests can
// verify inbound frames without a background reader consuming them.
func ConnPairWithServer(t *testing.T) (client, server *websocket.Conn) {
	t.Helper()
	upgraded := make(chan *websocket.Conn, 1)
	done := make(chan struct{})
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		c, err := upgrader.Upgrade(w, r, nil)
		if err != nil {
			return
		}
		upgraded <- c
		<-done
		_ = c.Close()
	}))
	t.Cleanup(func() {
		close(done)
		srv.Close()
	})
	url := "ws" + strings.TrimPrefix(srv.URL, "http")
	client, _, err := websocket.DefaultDialer.Dial(url, nil)
	if err != nil {
		t.Fatalf("dial websocket: %v", err)
	}
	t.Cleanup(func() { _ = client.Close() })
	server = <-upgraded
	return client, server
}
