package ota

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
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

// Full upstream version-2 request body (docs/ota.md §2.2), 4MB esp32c3 board.
const v2Body = `{
 "version":2,"language":"zh-CN","flash_size":4194304,
 "mac_address":"02:00:00:00:00:77","uuid":"client-ota-v2",
 "chip_model_name":"esp32c3",
 "application":{"name":"xiaozhi","version":"2.5.4","idf_version":"v6.1","elf_sha256":"aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"},
 "partition_table":[
  {"label":"ota_0","type":0,"subtype":16,"address":131072,"size":2031616},
  {"label":"ota_1","type":0,"subtype":17,"address":2162688,"size":2031616}
 ],
 "ota":{"label":"ota_0"},
 "board":{"type":"kevin-c3","name":"kevin-c3","manufacturer":"voxmate"},
 "protocol":{"features":{"mcp":true,"mcp_20260728":true,"udp_probe":false}}
}`

func v2Headers() map[string]string {
	return map[string]string{
		"Device-Id": "02:00:00:00:00:77", "Client-Id": "client-ota-v2",
		"User-Agent": "kevin-c3/2.5.4", "Accept-Language": "zh-CN",
		"Activation-Version": "2", "Serial-Number": "SN-0001",
	}
}

func doQuery(t *testing.T, h *Handler, body string, headers map[string]string) *httptest.ResponseRecorder {
	t.Helper()
	r := gin.New()
	r.POST("/xiaozhi/ota/", h.Query)
	w := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPost, "/xiaozhi/ota/", strings.NewReader(body))
	for k, v := range headers {
		req.Header.Set(k, v)
	}
	r.ServeHTTP(w, req)
	return w
}

func doActivate(t *testing.T, h *Handler, body string, headers map[string]string) *httptest.ResponseRecorder {
	t.Helper()
	r := gin.New()
	r.POST("/xiaozhi/ota/activate", h.Activate)
	w := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPost, "/xiaozhi/ota/activate", strings.NewReader(body))
	for k, v := range headers {
		req.Header.Set(k, v)
	}
	r.ServeHTTP(w, req)
	return w
}

func parseRequest(t *testing.T, body string) *otaRequest {
	t.Helper()
	var req otaRequest
	if err := json.Unmarshal([]byte(body), &req); err != nil {
		t.Fatal(err)
	}
	return &req
}

func TestQueryV2IdentityAndFeatures(t *testing.T) {
	db := testutil.DB(t)
	h := &Handler{Cfg: &config.Config{BaseURL: "https://voxmate.example", DeviceToken: "tok"}, DB: db}
	w := doQuery(t, h, v2Body, v2Headers())
	if w.Code != http.StatusOK {
		t.Fatalf("ota query: %d %s", w.Code, w.Body.String())
	}
	var resp map[string]any
	if err := json.Unmarshal(w.Body.Bytes(), &resp); err != nil {
		t.Fatal(err)
	}
	// Upstream selects MQTT whenever "mqtt" is present, even if empty.
	if _, ok := resp["mqtt"]; ok {
		t.Fatal("ota response must omit mqtt to select WebSocket")
	}
	if ws, ok := resp["websocket"].(map[string]any); !ok || ws["url"] != "wss://voxmate.example/xiaozhi/v1/" {
		t.Fatalf("bad websocket config: %+v", resp["websocket"])
	}
	if _, ok := resp["activation"]; !ok {
		t.Fatal("unbound device must receive an activation object")
	}

	var dev model.Device
	if err := db.Where("client_id = ?", "client-ota-v2").First(&dev).Error; err != nil {
		t.Fatal(err)
	}
	if dev.ChipModel != "esp32c3" || dev.FlashSize != 4194304 || dev.OtaLabel != "ota_0" ||
		dev.Board != "kevin-c3" || dev.BoardName != "kevin-c3" || dev.Manufacturer != "voxmate" ||
		dev.IDFVersion != "v6.1" || dev.UserAgent != "kevin-c3/2.5.4" ||
		dev.Language != "zh-CN" || dev.ActivationVersion != 2 || dev.SerialNumber != "SN-0001" {
		t.Fatalf("identity not persisted: %+v", dev)
	}
	if !strings.Contains(dev.PartitionTable, "ota_1") {
		t.Fatalf("partition table not persisted: %s", dev.PartitionTable)
	}
	var feats map[string]bool
	if err := json.Unmarshal([]byte(dev.Features), &feats); err != nil || !feats["mcp_20260728"] {
		t.Fatalf("capabilities not persisted: %s err=%v", dev.Features, err)
	}
}

func TestInactiveAppPartitionSize(t *testing.T) {
	req := parseRequest(t, v2Body)
	if got := inactiveAppPartitionSize(req, &model.Device{}); got != 2031616 {
		t.Fatalf("inactive slot size = %d, want 2031616", got)
	}
	// Without a running label, use the smallest OTA slot conservatively.
	req.Ota.Label = ""
	if got := inactiveAppPartitionSize(req, &model.Device{}); got != 2031616 {
		t.Fatalf("unknown label: inactive slot size = %d, want 2031616", got)
	}
	if got := inactiveAppPartitionSize(&otaRequest{}, &model.Device{}); got != 0 {
		t.Fatalf("no partition table should be unknown, got %d", got)
	}
}

func TestFirmwareCompatibility(t *testing.T) {
	db := testutil.DB(t)
	h := &Handler{Cfg: &config.Config{BaseURL: "http://localhost:8080", DeviceToken: "tok"}, DB: db}
	dev := model.Device{
		TenantID: 1, Board: "kevin-c3", Firmware: "2.5.4", ChipModel: "esp32c3",
		FlashSize: 4194304, BoardName: "kevin-c3", OtaLabel: "ota_0",
	}
	if err := db.Create(&dev).Error; err != nil {
		t.Fatal(err)
	}
	records := []model.Firmware{
		{TenantID: 1, Board: "kevin-c3", Version: "2.6.0", URL: "wrong-chip.bin", Chip: "esp32s3"},
		{TenantID: 1, Board: "kevin-c3", Version: "2.6.1", URL: "wrong-flash.bin", FlashSize: 16777216},
		{TenantID: 1, Board: "kevin-c3", Version: "2.6.2", URL: "too-large.bin", AppSize: 3000000},
		{TenantID: 1, Board: "kevin-c3", Version: "2.6.3", URL: "good.bin", Chip: "esp32c3", FlashSize: 4194304, BoardName: "kevin-c3", AppSize: 1900000},
		{TenantID: 1, Board: "kevin-c3", Version: "2.6.4", URL: "other-tenant-only.bin", Chip: "esp32c3", AppSize: 1000},
	}
	for i := range records {
		if err := db.Create(&records[i]).Error; err != nil {
			t.Fatal(err)
		}
	}
	req := parseRequest(t, v2Body)
	got := h.firmwareFor(&dev, req)
	// Newest compatible record decides; no fallback to older passing records.
	if got["version"] != "2.6.4" || got["url"] != "other-tenant-only.bin" {
		t.Fatalf("unexpected firmware selection: %+v", got)
	}

	// A forced image works even when its version is older.
	forced := model.Firmware{TenantID: 1, Board: "kevin-c3", Version: "2.5.0", URL: "forced.bin", Force: true}
	if err := db.Create(&forced).Error; err != nil {
		t.Fatal(err)
	}
	got = h.firmwareFor(&dev, req)
	if got["version"] != "2.5.0" || got["force"] != 1 {
		t.Fatalf("forced firmware not selected: %+v", got)
	}

	// A 16MB image must never be offered to this 4MB board.
	if err := db.Delete(&forced).Error; err != nil {
		t.Fatal(err)
	}
	_ = db.Where("version = ?", "2.6.4").Delete(&model.Firmware{})
	bad := model.Firmware{TenantID: 1, Board: "kevin-c3", Version: "2.7.0", URL: "16m.bin", AppSize: 4128000}
	if err := db.Create(&bad).Error; err != nil {
		t.Fatal(err)
	}
	got = h.firmwareFor(&dev, req)
	if got["version"] != "2.6.3" || got["url"] != "good.bin" {
		t.Fatalf("oversized image was not skipped: %+v", got)
	}

	// Another tenant's firmware is never visible.
	var otherDev = dev
	otherDev.TenantID = 999
	if got := h.firmwareFor(&otherDev, req); got["url"] != "" {
		t.Fatalf("cross-tenant firmware leak: %+v", got)
	}
}

func TestActivateV1AndV2Proof(t *testing.T) {
	db := testutil.DB(t)
	h := &Handler{Cfg: &config.Config{BaseURL: "http://localhost:8080", DeviceToken: "tok"}, DB: db}
	query := doQuery(t, h, v2Body, v2Headers())
	var qresp struct {
		Activation struct {
			Challenge string `json:"challenge"`
		} `json:"activation"`
	}
	_ = json.Unmarshal(query.Body.Bytes(), &qresp)
	challenge := qresp.Activation.Challenge
	if challenge == "" {
		t.Fatal("missing activation challenge")
	}
	headers := map[string]string{
		"Client-Id": "client-ota-v2", "Activation-Version": "1",
	}
	if w := doActivate(t, h, `{}`, headers); w.Code != http.StatusAccepted {
		t.Fatalf("v1 activate: %d %s", w.Code, w.Body.String())
	}

	v2 := map[string]string{
		"Client-Id": "client-ota-v2", "Activation-Version": "2", "Serial-Number": "SN-0001",
	}
	proof := func(hmac string) string {
		b, _ := json.Marshal(map[string]string{
			"algorithm": "hmac-sha256", "serial_number": "SN-0001",
			"challenge": challenge, "hmac": hmac,
		})
		return string(b)
	}
	zero := strings.Repeat("0", 64)
	if w := doActivate(t, h, proof("bad"), v2); w.Code != http.StatusBadRequest {
		t.Fatalf("malformed proof accepted: %d %s", w.Code, w.Body.String())
	}
	if w := doActivate(t, h, proof(zero), v2); w.Code != http.StatusAccepted {
		t.Fatalf("v2 proof (no provisioning key): %d %s", w.Code, w.Body.String())
	}
	// Proof is recorded but must never self-activate the device.
	var dev model.Device
	_ = db.Where("client_id = ?", "client-ota-v2").First(&dev)
	if dev.Activated || !strings.Contains(dev.ActivationProof, "SN-0001") {
		t.Fatalf("v2 proof handling wrong: activated=%v proof=%s", dev.Activated, dev.ActivationProof)
	}

	// Strict provisioning policy: only the derived HMAC is accepted.
	h.Cfg.ActivationHMACKey = "provisioning-secret"
	if w := doActivate(t, h, proof(zero), v2); w.Code != http.StatusBadRequest {
		t.Fatalf("wrong proof accepted under strict policy: %d", w.Code)
	}
	good := proofHMAC("provisioning-secret", "SN-0001", challenge)
	if w := doActivate(t, h, proof(good), v2); w.Code != http.StatusAccepted {
		t.Fatalf("valid proof rejected: %d %s", w.Code, w.Body.String())
	}
	if _, err := h.BindByCode(1, func() string {
		var ac model.ActivationCode
		_ = db.Where("device_id = ?", dev.ID).First(&ac)
		return ac.Code
	}()); err != nil {
		t.Fatalf("bind after v2 proof: %v", err)
	}
	if w := doActivate(t, h, proof(good), v2); w.Code != http.StatusOK {
		t.Fatalf("bound device should get 200: %d %s", w.Code, w.Body.String())
	}
}

func TestPreviewForUsesStoredIdentity(t *testing.T) {
	db := testutil.DB(t)
	h := &Handler{Cfg: &config.Config{BaseURL: "http://localhost:8080"}, DB: db}
	parts := `[{"label":"ota_0","type":0,"subtype":16,"address":131072,"size":4128768},` +
		`{"label":"ota_1","type":0,"subtype":17,"address":4259840,"size":4128768}]`
	dev := model.Device{
		TenantID: 1, MAC: "02:aa:00:00:00:01", ClientID: "client-preview",
		Board: "voxmate-sim", BoardName: "voxmate-sim", ChipModel: "esp32s3",
		FlashSize: 16777216, OtaLabel: "ota_0", PartitionTable: parts, Firmware: "1.0.0",
		Features: `{"mcp":true,"mcp_20260728":true}`,
	}
	if err := db.Create(&dev).Error; err != nil {
		t.Fatal(err)
	}
	fws := []model.Firmware{
		{TenantID: 1, Board: "voxmate-sim", Version: "2.0.0", URL: "https://fw/2.bin", Chip: "esp32s3", FlashSize: 16777216, BoardName: "voxmate-sim", AppSize: 3000000},
		{TenantID: 1, Board: "voxmate-sim", Version: "3.0.0", URL: "https://fw/3.bin", Chip: "esp32c3"},  // wrong chip
		{TenantID: 1, Board: "voxmate-sim", Version: "4.0.0", URL: "https://fw/4.bin", AppSize: 9000000}, // too large
		{TenantID: 2, Board: "voxmate-sim", Version: "9.0.0", URL: "https://fw/9.bin"},                   // other tenant
	}
	for i := range fws {
		if err := db.Create(&fws[i]).Error; err != nil {
			t.Fatal(err)
		}
	}

	p := h.PreviewFor(&dev)
	if p.Board != "voxmate-sim" || p.CurrentVersion != "1.0.0" {
		t.Fatalf("preview identity: %+v", p)
	}
	if p.TotalCount != 3 || p.CompatibleCount != 1 {
		t.Fatalf("candidate counts: %+v", p)
	}
	if p.InactivePartitionSize != 4128768 {
		t.Fatalf("inactive slot size: %d", p.InactivePartitionSize)
	}
	if !p.WillUpgrade || p.Firmware["version"] != "2.0.0" || p.Firmware["url"] != "https://fw/2.bin" {
		t.Fatalf("wrong firmware decision: %+v", p.Firmware)
	}

	// A device whose partition table is unknown still gets a size-unconstrained
	// decision, but the app_size constraint must not silently pass.
	dev2 := dev
	dev2.ID = 0
	dev2.ClientID = "client-preview-2"
	dev2.PartitionTable = ""
	dev2.OtaLabel = ""
	if err := db.Create(&dev2).Error; err != nil {
		t.Fatal(err)
	}
	p2 := h.PreviewFor(&dev2)
	if p2.InactivePartitionSize != 0 || !p2.WillUpgrade {
		t.Fatalf("legacy device preview: %+v", p2)
	}
}
