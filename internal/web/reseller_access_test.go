package web

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"

	"github.com/mhsanaei/3x-ui/v3/internal/database"
	"github.com/mhsanaei/3x-ui/v3/internal/database/model"
	"github.com/mhsanaei/3x-ui/v3/internal/logger"
	"github.com/mhsanaei/3x-ui/v3/internal/reseller"
	"github.com/mhsanaei/3x-ui/v3/internal/web/global"
	"github.com/mhsanaei/3x-ui/v3/internal/web/service"
	"github.com/mhsanaei/3x-ui/v3/internal/xray"

	"github.com/op/go-logging"
	"github.com/robfig/cron/v3"
)

// A signed-in reseller must reach nothing that belongs to the administrator.
func TestResellerSessionHasNoAdminAccess(t *testing.T) {
	// Refused requests are logged.
	logger.InitLogger(logging.ERROR)
	if err := database.InitDB(filepath.Join(t.TempDir(), "x-ui.db")); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = database.CloseDB() })
	previous := global.GetWebServer()
	server := NewServer()
	server.cron = cron.New(cron.WithSeconds())
	global.SetWebServer(server)
	t.Cleanup(func() { server.cancel(); global.SetWebServer(previous) })
	engine, err := server.initRouter()
	if err != nil {
		t.Fatalf("init router: %v", err)
	}
	inbound := &model.Inbound{Tag: "reseller-test", Enable: true, Port: 23456, Protocol: model.VLESS, Settings: `{"clients":[]}`, StreamSettings: `{"network":"tcp","security":"none"}`}
	if err := database.GetDB().Create(inbound).Error; err != nil {
		t.Fatalf("create inbound: %v", err)
	}
	row, err := reseller.Create(reseller.Input{
		Username: "seller1", Password: "correct-horse", Enable: true, AllowedInbounds: []int{inbound.Id},
	})
	if err != nil {
		t.Fatalf("create reseller: %v", err)
	}

	var cookies []*http.Cookie
	call := func(method, path, body, token string) *httptest.ResponseRecorder {
		req := httptest.NewRequest(method, path, strings.NewReader(body))
		req.Header.Set("X-Requested-With", "XMLHttpRequest")
		req.Header.Set("Content-Type", "application/json")
		if token != "" {
			req.Header.Set("X-CSRF-Token", token)
		}
		for _, c := range cookies {
			req.AddCookie(c)
		}
		rec := httptest.NewRecorder()
		engine.ServeHTTP(rec, req)
		if got := rec.Result().Cookies(); len(got) > 0 {
			cookies = got[len(got)-1:]
		}
		return rec
	}

	var csrf struct {
		Obj string `json:"obj"`
	}
	if err := json.Unmarshal(call(http.MethodGet, "/csrf-token", "", "").Body.Bytes(), &csrf); err != nil {
		t.Fatalf("csrf token: %v", err)
	}
	login := call(http.MethodPost, "/reseller/login", `{"username":"seller1","password":"correct-horse"}`, csrf.Obj)
	if !strings.Contains(login.Body.String(), `"success":true`) {
		t.Fatalf("login failed: %d %s", login.Code, login.Body.String())
	}
	if code := call(http.MethodGet, "/reseller/me", "", "").Code; code != http.StatusOK {
		t.Fatalf("me = %d, want 200", code)
	}
	for _, path := range []string{"/panel/api/inbounds/list", "/panel/api/server/status", "/reseller/admin/api/list"} {
		if code := call(http.MethodGet, path, "", "").Code; code != http.StatusUnauthorized {
			t.Errorf("%s = %d, want 401", path, code)
		}
	}

	// The session changed at login, so the token did too.
	if err := json.Unmarshal(call(http.MethodGet, "/csrf-token", "", "").Body.Bytes(), &csrf); err != nil {
		t.Fatalf("csrf token: %v", err)
	}
	body := fmt.Sprintf(`{"name":"bob","totalBytes":1000,"days":3,"inbounds":[%d]}`, inbound.Id)
	if got := call(http.MethodPost, "/reseller/clients/add", body, csrf.Obj).Body.String(); !strings.Contains(got, `"success":true`) {
		t.Fatalf("add client: %s", got)
	}
	owned, err := reseller.Clients(row.Id)
	if err != nil || len(owned) != 1 || owned[0].Email != "bob" || owned[0].TotalBytes != 1000 {
		t.Fatalf("owned = %+v, %v", owned, err)
	}
	other := `{"name":"eve","inbounds":[999999]}`
	if got := call(http.MethodPost, "/reseller/clients/add", other, csrf.Obj).Body.String(); !strings.Contains(got, `"success":false`) {
		t.Errorf("forbidden inbound accepted: %s", got)
	}
	if err := service.SetInboundMultiplier(inbound.Id, 200); err != nil {
		t.Fatalf("set multiplier: %v", err)
	}
	cfg, err := (&service.XrayService{}).GetXrayConfig()
	if err != nil {
		t.Fatalf("xray config: %v", err)
	}
	served := false
	for _, in := range cfg.InboundConfigs {
		served = served || in.Tag == inbound.Tag && strings.Contains(string(in.Settings), `"bob~vx200"`)
	}
	if !served {
		t.Errorf("generated config does not serve the alias")
	}
	if err := service.SetInboundMultiplier(inbound.Id, 100); err != nil {
		t.Fatalf("reset multiplier: %v", err)
	}
	if _, err := (&service.XrayService{}).GetXrayConfig(); err != nil {
		t.Fatalf("xray config: %v", err)
	}

	del := fmt.Sprintf("/reseller/clients/del/%d", owned[0].Id)
	if got := call(http.MethodPost, del, "", csrf.Obj).Body.String(); !strings.Contains(got, `"success":true`) {
		t.Fatalf("delete client: %s", got)
	}

	// An API token reaches the reseller's own routes and nothing else.
	var made struct {
		Obj string `json:"obj"`
	}
	if err := json.Unmarshal(call(http.MethodPost, "/reseller/token", "", csrf.Obj).Body.Bytes(), &made); err != nil || made.Obj == "" {
		t.Fatalf("new token: %q %v", made.Obj, err)
	}
	bearer := func(method, path, body string) *httptest.ResponseRecorder {
		req := httptest.NewRequest(method, path, strings.NewReader(body))
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("Authorization", "Bearer "+made.Obj)
		rec := httptest.NewRecorder()
		engine.ServeHTTP(rec, req)
		return rec
	}
	add := fmt.Sprintf(`{"name":"carol","totalBytes":500,"days":1,"inbounds":[%d]}`, inbound.Id)
	if got := bearer(http.MethodPost, "/reseller/clients/add", add).Body.String(); !strings.Contains(got, `"success":true`) {
		t.Fatalf("token add: %s", got)
	}
	mine, err := reseller.Clients(row.Id)
	if err != nil || len(mine) != 1 {
		t.Fatalf("owned = %+v, %v", mine, err)
	}
	update := fmt.Sprintf("/reseller/clients/update/%d", mine[0].Id)
	if got := bearer(http.MethodPost, update, `{"totalBytes":900,"enable":false}`).Body.String(); !strings.Contains(got, `"success":true`) {
		t.Fatalf("token update: %s", got)
	}
	changed, err := reseller.Clients(row.Id)
	if err != nil || len(changed) != 1 || changed[0].TotalBytes != 900 || changed[0].Enable || changed[0].ExpiryMs != mine[0].ExpiryMs {
		t.Fatalf("updated = %+v, %v", changed, err)
	}
	// Editing only the comment keeps the rest; a reset keeps what was used.
	edit := fmt.Sprintf(`{"comment":"note","inbounds":[%d]}`, inbound.Id)
	if got := bearer(http.MethodPost, update, edit).Body.String(); !strings.Contains(got, `"success":true`) {
		t.Fatalf("comment update: %s", got)
	}
	// Without a running core no stats row is made, so give the client one.
	usage := &xray.ClientTraffic{InboundId: inbound.Id, Email: "carol", Up: 40, Down: 60}
	if err := database.GetDB().Where("email = ?", "carol").Assign(usage).FirstOrCreate(&xray.ClientTraffic{}).Error; err != nil {
		t.Fatalf("usage: %v", err)
	}
	if got := bearer(http.MethodPost, fmt.Sprintf("/reseller/clients/reset/%d", mine[0].Id), "").Body.String(); !strings.Contains(got, `"success":true`) {
		t.Fatalf("reset: %s", got)
	}
	noted, err := reseller.Clients(row.Id)
	if err != nil || len(noted) != 1 || noted[0].Comment != "note" || noted[0].TotalBytes != 900 || noted[0].UsedBytes != 0 {
		t.Fatalf("noted = %+v, %v", noted, err)
	}
	var counted model.Reseller
	if err := database.GetDB().First(&counted, row.Id).Error; err != nil || counted.UsedBytes != 100 {
		t.Fatalf("reseller usage after reset = %d, %v", counted.UsedBytes, err)
	}
	// The fields of the client form, and what another client owns is refused.
	form := fmt.Sprintf(`{"name":"dave","expiryTime":-86400000,"reset":30,"group":"vip","subId":"dave-sub-0001","enable":false,"inbounds":[%d]}`, inbound.Id)
	if got := bearer(http.MethodPost, "/reseller/clients/add", form).Body.String(); !strings.Contains(got, `"success":true`) {
		t.Fatalf("form add: %s", got)
	}
	both, err := reseller.Clients(row.Id)
	if err != nil || len(both) != 2 {
		t.Fatalf("owned = %+v, %v", both, err)
	}
	dave := both[1]
	if dave.ExpiryMs != -86400000 || dave.Reset != 30 || dave.Group != "vip" || dave.SubID != "dave-sub-0001" || dave.Enable {
		t.Fatalf("form client = %+v", dave)
	}
	for _, stolen := range []string{
		fmt.Sprintf(`{"name":"carol","subId":%q,"inbounds":[%d]}`, both[0].SubID, inbound.Id),
		fmt.Sprintf(`{"name":"mallory","subId":"dave-sub-0001","inbounds":[%d]}`, inbound.Id),
		fmt.Sprintf(`{"name":"mallory","uuid":%q,"inbounds":[%d]}`, dave.UUID, inbound.Id),
	} {
		if got := bearer(http.MethodPost, "/reseller/clients/add", stolen).Body.String(); !strings.Contains(got, `"success":false`) {
			t.Errorf("used credential accepted: %s", got)
		}
	}
	rename := fmt.Sprintf("/reseller/clients/update/%d", dave.Id)
	if got := bearer(http.MethodPost, rename, `{"name":"david","group":""}`).Body.String(); !strings.Contains(got, `"success":true`) {
		t.Fatalf("rename: %s", got)
	}
	renamed, err := reseller.Owned(row.Id, dave.Id)
	if err != nil || renamed.Email != "david" || renamed.Group != "" || renamed.UUID != dave.UUID || renamed.Reset != 30 {
		t.Fatalf("renamed = %+v, %v", renamed, err)
	}

	// The portal runs the admin pages against a copy limited to own clients.
	stranger := &model.ClientRecord{Email: "stranger", SubID: "stranger-sub-0001", Group: "theirs", Enable: true}
	if err := database.GetDB().Create(stranger).Error; err != nil {
		t.Fatalf("stranger: %v", err)
	}
	portal := func(method, path, body string) string {
		return call(method, "/reseller/panel/api/"+path, body, csrf.Obj).Body.String()
	}
	for _, path := range []string{"clients/list", "clients/list/paged?page=1&pageSize=25", "clients/groups", "clients/groups/theirs/emails"} {
		got := portal(http.MethodGet, path, "")
		if !strings.Contains(got, `"success":true`) || strings.Contains(got, "stranger") || strings.Contains(got, "theirs") {
			t.Errorf("%s: %s", path, got)
		}
	}
	for _, path := range []string{"clients/get/stranger", "clients/links/stranger", "clients/subLinks/stranger-sub-0001"} {
		if got := portal(http.MethodGet, path, ""); !strings.Contains(got, `"success":false`) {
			t.Errorf("%s: %s", path, got)
		}
	}
	for path, body := range map[string]string{
		"clients/update/stranger":       `{"email":"stranger","enable":false}`,
		"clients/del/stranger":          ``,
		"clients/bulkDel":               `{"emails":["carol","stranger"]}`,
		"clients/bulkAdjust":            `{"emails":["stranger"],"addDays":1}`,
		"clients/resetTraffic/stranger": ``,
		"clients/groups/bulkAdd":        `{"emails":["stranger"],"group":"mine"}`,
		"clients/stranger/detach":       `{"inboundIds":[1]}`,
		"clients/bulkResetTraffic":      `{"emails":["stranger"]}`,
	} {
		if got := portal(http.MethodPost, path, body); !strings.Contains(got, `"success":false`) {
			t.Errorf("%s: %s", path, got)
		}
	}
	portal(http.MethodPost, "clients/groups/delete", `{"name":"theirs"}`)
	var kept model.ClientRecord
	if err := database.GetDB().Where("email = ?", "stranger").First(&kept).Error; err != nil || !kept.Enable || kept.Group != "theirs" {
		t.Fatalf("stranger changed: %+v, %v", kept, err)
	}
	for _, step := range [][2]string{
		{"clients/add", fmt.Sprintf(`{"client":{"email":"erin","totalGB":100,"enable":true,"limitIp":5},"inboundIds":[%d]}`, inbound.Id)},
		{"clients/update/erin", `{"email":"erin","totalGB":200,"enable":true,"comment":"portal"}`},
		{"clients/groups/create", `{"name":"empty"}`},
		{"clients/groups/bulkAdd", `{"emails":["erin"],"group":"mine"}`},
		{"clients/groups/rename", `{"oldName":"mine","newName":"ours"}`},
	} {
		if got := portal(http.MethodPost, step[0], step[1]); !strings.Contains(got, `"success":true`) {
			t.Fatalf("%s: %s", step[0], got)
		}
	}
	var erin model.ClientRecord
	if err := database.GetDB().Where("email = ?", "erin").First(&erin).Error; err != nil || erin.TotalGB != 200 || erin.LimitIP != 0 || erin.Group != "ours" {
		t.Fatalf("erin = %+v, %v", erin, err)
	}
	if got := portal(http.MethodGet, "clients/groups", ""); !strings.Contains(got, `"empty"`) || !strings.Contains(got, `"ours"`) {
		t.Errorf("groups: %s", got)
	}
	if got := portal(http.MethodPost, "clients/del/erin", ""); !strings.Contains(got, `"success":true`) {
		t.Fatalf("portal delete: %s", got)
	}
	if code := bearer(http.MethodGet, "/reseller/panel/api/clients/list", "").Code; code != http.StatusUnauthorized {
		t.Errorf("token reached the portal API: %d", code)
	}

	for _, path := range []string{"/panel/api/inbounds/list", "/reseller/admin/api/list"} {
		if code := bearer(http.MethodGet, path, "").Code; code == http.StatusOK {
			t.Errorf("token reached %s", path)
		}
	}
	if code := bearer(http.MethodPost, "/reseller/token", "").Code; code == http.StatusOK {
		t.Errorf("a token must not mint a token")
	}

	if err := reseller.Update(row.Id, reseller.Input{Username: "seller1", AllowedInbounds: []int{inbound.Id}}); err != nil {
		t.Fatalf("disable: %v", err)
	}
	if code := call(http.MethodGet, "/reseller/me", "", "").Code; code != http.StatusUnauthorized {
		t.Errorf("me after disable = %d, want 401", code)
	}
	if code := bearer(http.MethodGet, "/reseller/me", "").Code; code != http.StatusUnauthorized {
		t.Errorf("token after disable = %d, want 401", code)
	}
}
