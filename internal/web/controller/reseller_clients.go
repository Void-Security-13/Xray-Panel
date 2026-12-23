package controller

import (
	"errors"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/mhsanaei/3x-ui/v3/internal/database/model"
	"github.com/mhsanaei/3x-ui/v3/internal/logger"
	"github.com/mhsanaei/3x-ui/v3/internal/reseller"
	"github.com/mhsanaei/3x-ui/v3/internal/web/service"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
)

// localized answers in the panel language, Persian when none is chosen.
func localized(c *gin.Context, fa, en string) error {
	if lang, err := c.Cookie("lang"); err == nil && !strings.HasPrefix(lang, "fa") {
		return errors.New(en)
	}
	return errors.New(fa)
}

type resellerClients struct {
	clientService  service.ClientService
	inboundService service.InboundService
	settingService service.SettingService
	xrayService    service.XrayService
}

func (a *resellerClients) signedIn(c *gin.Context) *model.Reseller {
	row := currentReseller(c)
	if row == nil {
		c.AbortWithStatus(401)
	}
	return row
}

func (a *resellerClients) changed(needRestart bool) {
	if needRestart {
		a.xrayService.SetToNeedRestart()
	}
	notifyClientsChanged()
}

func (a *resellerClients) list(c *gin.Context) {
	if row := a.signedIn(c); row != nil {
		clients, err := reseller.Clients(row.Id)
		reply(c, clients, err)
	}
}

func (a *resellerClients) add(c *gin.Context) {
	row := a.signedIn(c)
	if row == nil {
		return
	}
	var form struct {
		Name       string `json:"name"`
		TotalBytes int64  `json:"totalBytes"`
		Days       int    `json:"days"`
		Inbounds   []int  `json:"inbounds"`
	}
	if err := c.ShouldBindJSON(&form); err != nil {
		reply(c, nil, err)
		return
	}
	account := reseller.AccountOf(row)
	switch {
	case !account.Active(time.Now()):
		reply(c, nil, localized(c, "اعتبار یا حجم نمایندگی تمام شده است", "the reseller account is used up or expired"))
		return
	case !reseller.ValidName(form.Name):
		reply(c, nil, localized(c, "نام کاربر: ۳ تا ۳۲ حرف انگلیسی، عدد، _ . -", "user name: 3-32 characters, letters, digits, _ . -"))
		return
	case form.TotalBytes < 0 || form.Days < 0 || form.Days > 3650:
		reply(c, nil, localized(c, "عدد نامعتبر است", "invalid number"))
		return
	case !account.CanUse(form.Inbounds...):
		reply(c, nil, localized(c, "اینباند مجاز انتخاب کنید", "choose an allowed inbound"))
		return
	}
	var expiry int64
	if form.Days > 0 {
		expiry = time.Now().AddDate(0, 0, form.Days).UnixMilli()
	}
	payload := &service.ClientCreatePayload{
		Client: model.Client{
			Email: form.Name, SubID: uuid.NewString(), Enable: true,
			TotalGB: form.TotalBytes, ExpiryTime: expiry,
		},
		InboundIds: slices.Clone(form.Inbounds),
	}

	reseller.Lock.Lock()
	defer reseller.Lock.Unlock()
	needRestart, err := a.clientService.Create(&a.inboundService, payload)
	// A partly applied create still leaves a client behind, which must be owned.
	owned, claimErr := reseller.Claim(row.Id, form.Name, payload.Client.SubID)
	if needRestart || owned {
		a.changed(needRestart)
	}
	if err != nil || claimErr != nil {
		logger.Warning("reseller client add:", errors.Join(err, claimErr))
		reply(c, nil, localized(c, "ساخته نشد؛ شاید این نام قبلا استفاده شده باشد", "not created; the name may already be in use"))
		return
	}
	reply(c, nil, nil)
}

func (a *resellerClients) update(c *gin.Context) {
	row := a.signedIn(c)
	if row == nil {
		return
	}
	var form struct {
		TotalBytes int64 `json:"totalBytes"`
		// Days restarts the expiry from now; omitted keeps it, 0 removes it.
		Days   *int `json:"days"`
		Enable bool `json:"enable"`
	}
	id, err := strconv.Atoi(c.Param("id"))
	if err == nil {
		err = c.ShouldBindJSON(&form)
	}
	if err != nil {
		reply(c, nil, err)
		return
	}
	if form.TotalBytes < 0 || (form.Days != nil && (*form.Days < 0 || *form.Days > 3650)) {
		reply(c, nil, localized(c, "عدد نامعتبر است", "invalid number"))
		return
	}
	account := reseller.AccountOf(row)
	if form.Enable && !account.Active(time.Now()) {
		reply(c, nil, localized(c, "اعتبار یا حجم نمایندگی تمام شده است", "the reseller account is used up or expired"))
		return
	}

	reseller.Lock.Lock()
	defer reseller.Lock.Unlock()
	client, err := reseller.Owned(row.Id, id)
	if err != nil {
		reply(c, nil, err)
		return
	}
	record, err := a.clientService.GetRecordByEmail(nil, client.Email)
	if err != nil {
		reply(c, nil, err)
		return
	}
	updated := record.ToClient()
	updated.TotalGB, updated.Enable = form.TotalBytes, form.Enable
	if form.Days != nil {
		updated.ExpiryTime = 0
		if *form.Days > 0 {
			updated.ExpiryTime = time.Now().AddDate(0, 0, *form.Days).UnixMilli()
		}
	}
	needRestart, err := a.clientService.UpdateByEmail(&a.inboundService, client.Email, *updated)
	a.changed(needRestart)
	reply(c, nil, err)
}

func (a *resellerClients) del(c *gin.Context) {
	row := a.signedIn(c)
	if row == nil {
		return
	}
	id, err := strconv.Atoi(c.Param("id"))
	if err != nil {
		reply(c, nil, err)
		return
	}
	reseller.Lock.Lock()
	defer reseller.Lock.Unlock()
	// Count what was used before the counter disappears with the client.
	if err := reseller.Settle(); err != nil {
		reply(c, nil, err)
		return
	}
	client, err := reseller.Owned(row.Id, id)
	if err != nil {
		reply(c, nil, err)
		return
	}
	needRestart, err := a.clientService.DeleteByEmail(&a.inboundService, client.Email, false)
	a.changed(needRestart)
	if err == nil {
		err = reseller.Drop(client.Id)
	}
	reply(c, nil, err)
}

func (a *resellerClients) links(c *gin.Context) {
	row := a.signedIn(c)
	if row == nil {
		return
	}
	id, err := strconv.Atoi(c.Param("id"))
	if err != nil {
		reply(c, nil, err)
		return
	}
	client, err := reseller.Owned(row.Id, id)
	if err != nil {
		reply(c, nil, err)
		return
	}
	host := resolveHost(c)
	subscription := ""
	if raw, err := a.settingService.GetDefaultSettings(host); err == nil && client.SubID != "" {
		settings, _ := raw.(map[string]any)
		enabled, _ := settings["subEnable"].(bool)
		if uri, _ := settings["subURI"].(string); enabled && uri != "" {
			subscription = uri + client.SubID
		}
	}
	links, err := a.inboundService.GetAllClientLinks(host, client.Email)
	reply(c, gin.H{"subscription": subscription, "links": links}, err)
}

func (a *resellerClients) deleteReseller(c *gin.Context) {
	id, err := strconv.Atoi(c.Param("id"))
	if err != nil {
		reply(c, nil, err)
		return
	}
	reseller.Lock.Lock()
	defer reseller.Lock.Unlock()
	clients, err := reseller.Clients(id)
	if err != nil {
		reply(c, nil, err)
		return
	}
	for _, client := range clients {
		if !client.Enable {
			continue
		}
		_, needRestart, err := a.clientService.SetClientEnableByEmail(&a.inboundService, client.Email, false)
		a.changed(needRestart)
		if err != nil {
			reply(c, nil, err)
			return
		}
	}
	reply(c, nil, reseller.Delete(id))
}

// The core must restart to rename the users of a changed inbound.
func (a *resellerClients) setMultiplier(c *gin.Context) {
	var form struct {
		InboundId int `json:"inboundId"`
		Percent   int `json:"percent"`
	}
	err := c.ShouldBindJSON(&form)
	if err == nil {
		err = service.SetInboundMultiplier(form.InboundId, form.Percent)
	}
	if err == nil {
		err = a.xrayService.RestartXray(true)
	}
	reply(c, nil, err)
}
