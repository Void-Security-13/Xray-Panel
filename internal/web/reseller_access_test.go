package web

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/mhsanaei/3x-ui/v3/internal/database"
	"github.com/mhsanaei/3x-ui/v3/internal/database/model"
	"github.com/mhsanaei/3x-ui/v3/internal/reseller"
)

// A signed-in reseller must reach nothing that belongs to the administrator.
func TestResellerSessionHasNoAdminAccess(t *testing.T) {
	engine := newTestEngine(t)
	inbound := &model.Inbound{Tag: "reseller-test", Port: 23456, Protocol: model.VLESS}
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

	if err := reseller.Update(row.Id, reseller.Input{Username: "seller1", AllowedInbounds: []int{inbound.Id}}); err != nil {
		t.Fatalf("disable: %v", err)
	}
	if code := call(http.MethodGet, "/reseller/me", "", "").Code; code != http.StatusUnauthorized {
		t.Errorf("me after disable = %d, want 401", code)
	}
}
