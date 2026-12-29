package hub

import (
	"encoding/json"
	"testing"
	"time"

	"github.com/voxmate/voxmate/server/internal/testutil"
)

func newSession(t *testing.T, id string, deviceID, tenantID uint) *Session {
	t.Helper()
	return &Session{
		ID: id, DeviceID: deviceID, TenantID: tenantID, MAC: "02:00:00:00:00:01",
		Conn: testutil.ConnPair(t), Connected: time.Now(), LastActive: time.Now(),
	}
}

func TestSessionRPCLifecycle(t *testing.T) {
	s := newSession(t, "s1", 1, 1)
	id := s.NextRPCID()
	ch := s.RegisterRPC(id)
	if id == s.NextRPCID() {
		t.Fatal("RPC ids must be unique")
	}
	raw := json.RawMessage(`{"jsonrpc":"2.0","id":` + jsonNumber(id) + `,"result":{"ok":true}}`)
	s.ResolveRPC(raw)
	select {
	case got := <-ch:
		if string(got) != string(raw) {
			t.Fatalf("unexpected response: %s", got)
		}
	case <-time.After(time.Second):
		t.Fatal("ResolveRPC did not deliver response")
	}
	s.UnregisterRPC(id) // already consumed: must not panic
	ch2 := s.RegisterRPC("pending")
	s.UnregisterRPC("pending")
	select {
	case _, ok := <-ch2:
		if ok {
			t.Fatal("UnregisterRPC must close the waiting channel")
		}
	case <-time.After(time.Second):
		t.Fatal("UnregisterRPC left caller blocked")
	}
}

func TestFailPendingAndDisconnect(t *testing.T) {
	h := New()
	s := newSession(t, "s2", 2, 1)
	h.Add(s)
	ch := s.RegisterRPC("inflight")
	h.DisconnectDevice(2)
	select {
	case _, ok := <-ch:
		if ok {
			t.Fatal("DisconnectDevice must close pending RPC channels")
		}
	case <-time.After(time.Second):
		t.Fatal("DisconnectDevice did not unblock pending RPC")
	}
	if h.ByDevice(2) != nil {
		t.Fatal("device still online after DisconnectDevice")
	}

	s3 := newSession(t, "s3", 3, 1)
	h.Add(s3)
	ch3 := s3.RegisterRPC("inflight3")
	h.Remove(s3)
	select {
	case _, ok := <-ch3:
		if ok {
			t.Fatal("Remove must close pending RPC channels")
		}
	case <-time.After(time.Second):
		t.Fatal("Remove did not unblock pending RPC")
	}
}

func TestAddReplacesOldSession(t *testing.T) {
	h := New()
	old := newSession(t, "old", 4, 1)
	h.Add(old)
	ch := old.RegisterRPC("old-rpc")
	fresh := newSession(t, "new", 4, 1)
	h.Add(fresh)
	select {
	case _, ok := <-ch:
		if ok {
			t.Fatal("replaced session must close pending RPCs")
		}
	case <-time.After(time.Second):
		t.Fatal("replaced session left caller blocked")
	}
	if h.ByDevice(4) != fresh {
		t.Fatal("new session not active")
	}
	if h.OnlineCount(1) != 1 {
		t.Fatalf("expected 1 online session, got %d", h.OnlineCount(1))
	}
}

func TestDeviceToolsAndTenantScoping(t *testing.T) {
	h := New()
	s1 := newSession(t, "s1", 1, 1)
	s2 := newSession(t, "s2", 2, 2)
	h.Add(s1)
	h.Add(s2)
	s1.SetDeviceTools([]Tool{{Name: "self.get_status"}})
	s1.SetListening(true)
	s1.Touch()
	if got := s1.DeviceToolsSnapshot(); len(got) != 1 || got[0].Name != "self.get_status" {
		t.Fatalf("unexpected tools: %+v", got)
	}
	if !s1.Listening {
		t.Fatal("SetListening did not apply")
	}
	if len(h.ByTenant(1)) != 1 || len(h.ByTenant(2)) != 1 || h.OnlineCount(3) != 0 {
		t.Fatal("tenant scoping broken")
	}
}

func jsonNumber(id any) string {
	b, _ := json.Marshal(id)
	return string(b)
}
