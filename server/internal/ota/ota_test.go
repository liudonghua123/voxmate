package ota

import (
	"encoding/json"
	"net/http"
	"strings"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/gin-gonic/gin"

	"github.com/voxmate/voxmate/server/internal/config"
	"github.com/voxmate/voxmate/server/internal/model"
	"github.com/voxmate/voxmate/server/internal/testutil"
)

func init() { gin.SetMode(gin.TestMode) }

func TestQueryActivationAndBind(t *testing.T) {
	db := testutil.DB(t)
	h := &Handler{Cfg: &config.Config{BaseURL: "http://localhost:8080", DeviceToken: "tok"}, DB: db}
	r := gin.New()
	r.POST("/xiaozhi/ota/", h.Query)

	body := `{"version":2,"mac_address":"02:11:22:33:44:55","application":{"version":"1.0.0"},"board":{"type":"voxmate-sim"}}`
	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = httptest.NewRequest(http.MethodPost, "/xiaozhi/ota/", strings.NewReader(body))
	c.Request.Header.Set("Device-Id", "02:11:22:33:44:55")
	c.Request.Header.Set("Client-Id", "client-ota-1")
	r.ServeHTTP(w, c.Request)
	if w.Code != http.StatusOK {
		t.Fatalf("ota query: %d %s", w.Code, w.Body.String())
	}
	var resp struct {
		Activation struct {
			Code string `json:"code"`
		} `json:"activation"`
		WebSocket struct {
			URL string `json:"url"`
		} `json:"websocket"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &resp); err != nil {
		t.Fatal(err)
	}
	if len(resp.Activation.Code) != 6 || resp.WebSocket.URL != "ws://localhost:8080/xiaozhi/v1/" {
		t.Fatalf("unexpected ota response: %+v", resp)
	}
	code := resp.Activation.Code

	// A different tenant cannot bind this code into its own organization.
	other := testutil.NewTenant(t, db, "other", "vxm_other_key")
	dev, err := h.BindByCode(other.ID, code)
	if err != nil || dev.TenantID != other.ID || !dev.Activated {
		t.Fatalf("bind by code: %+v err=%v", dev, err)
	}
	if _, err := h.BindByCode(1, code); err == nil {
		t.Fatal("activation code must be single-use")
	}

	// Expired codes are rejected.
	if err := db.Create(&model.ActivationCode{
		TenantID: other.ID, DeviceID: dev.ID, Code: "999999",
		ExpiresAt: time.Now().Add(-time.Minute),
	}).Error; err != nil {
		t.Fatal(err)
	}
	if _, err := h.BindByCode(other.ID, "999999"); err == nil {
		t.Fatal("expired code must be rejected")
	}
}

func TestVersionNewer(t *testing.T) {
	cases := []struct {
		a, b string
		want bool
	}{
		{"2.5.5", "2.5.4", true},
		{"2.5.4", "2.5.5", false},
		{"2.6.0", "2.5.9", true},
		{"1.0.0", "1.0.0", false},
		{"2.0", "2.0.1", false},
	}
	for _, tc := range cases {
		if got := versionNewer(tc.a, tc.b); got != tc.want {
			t.Errorf("versionNewer(%q,%q)=%v want %v", tc.a, tc.b, got, tc.want)
		}
	}
}
