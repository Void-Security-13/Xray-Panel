package controller

import (
	"errors"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/mhsanaei/3x-ui/v3/internal/database"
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
		if err != nil {
			reply(c, nil, err)
			return
		}
		online := a.inboundService.GetOnlineClients()
		for i := range clients {
			clients[i].Online = slices.Contains(online, clients[i].Email)
			clients[i].InboundIds, err = a.clientService.GetInboundIdsForRecord(clients[i].RecordId)
			if err != nil {
				reply(c, nil, err)
				return
			}
		}
		reply(c, clients, nil)
	}
}

// expiryFor turns a day count into an expiry: a delayed one is negative and
// starts counting at the first connection, zero never expires.
func expiryFor(days int, delayed bool) int64 {
	switch {
	case days <= 0:
		return 0
	case delayed:
		return -int64(days) * 86_400_000
	default:
		return time.Now().AddDate(0, 0, days).UnixMilli()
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
		Delayed    bool   `json:"delayed"`
		Comment    string `json:"comment"`
		Inbounds   []int  `json:"inbounds"`
		Enable     *bool  `json:"enable"`
		clientFields
	}
	if err := c.ShouldBindJSON(&form); err != nil {
		reply(c, nil, err)
		return
	}
	if form.Days < 0 || form.Days > maxDays {
		reply(c, nil, localized(c, "عدد نامعتبر است", "invalid number"))
		return
	}
	client := model.Client{
		Email: form.Name, Enable: form.Enable == nil || *form.Enable,
		TotalGB: form.TotalBytes, ExpiryTime: expiryFor(form.Days, form.Delayed), Comment: form.Comment,
	}
	reply(c, nil, a.create(c, row, client, form.clientFields, form.Inbounds))
}

// create makes a client owned by the reseller, after checking everything the
// reseller chose.
func (a *resellerClients) create(c *gin.Context, row *model.Reseller, client model.Client, chosen clientFields, inbounds []int) error {
	account := reseller.AccountOf(row)
	switch {
	case !account.Active(time.Now()):
		return localized(c, "اعتبار یا حجم نمایندگی تمام شده است", "the reseller account is used up or expired")
	case !reseller.ValidName(client.Email):
		return localized(c, "نام کاربر: ۳ تا ۳۲ حرف انگلیسی، عدد، _ . -", "user name: 3-32 characters, letters, digits, _ . -")
	case client.TotalGB < 0 || len(client.Comment) > 500 || !chosen.valid(model.Client{}):
		return localized(c, "مقدار نامعتبر است", "invalid value")
	case !account.CanUse(inbounds...):
		return localized(c, "اینباند مجاز انتخاب کنید", "choose an allowed inbound")
	}
	enable := client.Enable
	client.Enable = true
	chosen.apply(&client)
	if client.SubID == "" {
		client.SubID = uuid.NewString()
	}
	payload := &service.ClientCreatePayload{Client: client, InboundIds: slices.Clone(inbounds)}

	reseller.Lock.Lock()
	defer reseller.Lock.Unlock()
	// Create would take over an existing client that has the same name and subId.
	var used int64
	if err := database.GetDB().Model(&model.ClientRecord{}).Where("email = ?", client.Email).Count(&used).Error; err != nil {
		return err
	}
	taken, err := chosen.taken(client.Email)
	if err != nil {
		return err
	}
	if used > 0 || taken {
		return localized(c, "این نام یا مشخصه قبلا استفاده شده است", "the name or a credential is already in use")
	}
	needRestart, err := a.clientService.Create(&a.inboundService, payload)
	// A partly applied create still leaves a client behind, which must be owned.
	owned, claimErr := reseller.Claim(row.Id, client.Email, payload.Client.SubID)
	// A new client is always created switched on.
	if err == nil && claimErr == nil && owned && !enable {
		record, recordErr := a.clientService.GetRecordByEmail(nil, client.Email)
		if err = recordErr; err == nil {
			off := record.ToClient()
			off.Enable = false
			var restart bool
			restart, err = a.clientService.UpdateByEmail(&a.inboundService, client.Email, *off)
			needRestart = needRestart || restart
		}
	}
	if needRestart || owned {
		a.changed(needRestart)
	}
	if err != nil || claimErr != nil {
		logger.Warning("reseller client add:", errors.Join(err, claimErr))
		return localized(c, "ساخته نشد؛ شاید این نام قبلا استفاده شده باشد", "not created; the name may already be in use")
	}
	return nil
}

// clientChange is an edit of one client; omitted fields keep their value.
type clientChange struct {
	TotalBytes *int64 `json:"totalBytes"`
	// Days restarts the expiry from now, 0 removes it.
	Days    *int `json:"days"`
	Delayed bool `json:"delayed"`
	// AddDays extends an existing expiry and leaves a client without one alone.
	AddDays  int     `json:"addDays"`
	Comment  *string `json:"comment"`
	Enable   *bool   `json:"enable"`
	Inbounds []int   `json:"inbounds"`
	Name     string  `json:"name"`
	clientFields
}

func (a *resellerClients) update(c *gin.Context) {
	row := a.signedIn(c)
	if row == nil {
		return
	}
	var form clientChange
	id, err := strconv.Atoi(c.Param("id"))
	if err == nil {
		err = c.ShouldBindJSON(&form)
	}
	if err != nil {
		reply(c, nil, err)
		return
	}
	reply(c, nil, a.change(c, row, id, form))
}

func (a *resellerClients) change(c *gin.Context, row *model.Reseller, id int, form clientChange) error {
	if (form.TotalBytes != nil && *form.TotalBytes < 0) || (form.Days != nil && (*form.Days < 0 || *form.Days > maxDays)) ||
		form.AddDays < -maxDays || form.AddDays > maxDays || (form.Comment != nil && len(*form.Comment) > 500) {
		return localized(c, "عدد نامعتبر است", "invalid number")
	}
	account := reseller.AccountOf(row)
	if len(form.Inbounds) > 0 && !account.CanUse(form.Inbounds...) {
		return localized(c, "اینباند مجاز انتخاب کنید", "choose an allowed inbound")
	}

	reseller.Lock.Lock()
	defer reseller.Lock.Unlock()
	client, err := reseller.Owned(row.Id, id)
	if err != nil {
		return err
	}
	record, err := a.clientService.GetRecordByEmail(nil, client.Email)
	if err != nil {
		return err
	}
	updated := record.ToClient()
	if form.Enable != nil && *form.Enable && !updated.Enable && !account.Active(time.Now()) {
		return localized(c, "اعتبار یا حجم نمایندگی تمام شده است", "the reseller account is used up or expired")
	}
	if !form.valid(*updated) || (form.Name != "" && form.Name != client.Email && !reseller.ValidName(form.Name)) {
		return localized(c, "مقدار نامعتبر است", "invalid value")
	}
	// Only new values are compared, so an older shared one does not block edits.
	chosen := form.clientFields
	for _, field := range []struct {
		value   *string
		current string
	}{{&chosen.SubID, updated.SubID}, {&chosen.UUID, updated.ID}, {&chosen.Password, updated.Password}, {&chosen.Auth, updated.Auth}} {
		if *field.value == field.current {
			*field.value = ""
		}
	}
	taken, err := chosen.taken(client.Email)
	if err != nil {
		return err
	}
	if taken {
		return localized(c, "این مشخصه قبلا استفاده شده است", "the credential is already in use")
	}
	if form.Name != "" && form.Name != client.Email {
		// Count what was used before the counter moves to the new name.
		if err := reseller.Settle(); err != nil {
			return err
		}
		updated.Email = form.Name
	}
	if form.TotalBytes != nil {
		updated.TotalGB = *form.TotalBytes
	}
	if form.Comment != nil {
		updated.Comment = *form.Comment
	}
	if form.Enable != nil {
		updated.Enable = *form.Enable
	}
	switch {
	case form.ExpiryTime != nil:
	case form.Days != nil:
		updated.ExpiryTime = expiryFor(*form.Days, form.Delayed)
	case updated.ExpiryTime > 0:
		updated.ExpiryTime += int64(form.AddDays) * 86_400_000
	case updated.ExpiryTime < 0:
		updated.ExpiryTime = min(updated.ExpiryTime-int64(form.AddDays)*86_400_000, -86_400_000)
	}
	form.apply(updated)
	needRestart, err := a.clientService.UpdateByEmail(&a.inboundService, client.Email, *updated)
	if err == nil {
		client.Email = updated.Email
	}
	// The update itself never empties a group.
	if err == nil && form.Group != nil && *form.Group == "" {
		err = database.GetDB().Model(&model.ClientRecord{}).Where("id = ?", client.RecordId).Update("group_name", "").Error
	}
	if err == nil && len(form.Inbounds) > 0 {
		var restart bool
		restart, err = a.moveClient(client, form.Inbounds, account)
		needRestart = needRestart || restart
	}
	a.changed(needRestart)
	return err
}

// moveClient attaches and detaches to match wanted. Inbounds the reseller is not
// allowed to use were put there by the admin and are left alone.
func (a *resellerClients) moveClient(client *reseller.Client, wanted []int, account reseller.Account) (bool, error) {
	current, err := a.clientService.GetInboundIdsForRecord(client.RecordId)
	if err != nil {
		return false, err
	}
	var attach, detach []int
	for _, id := range wanted {
		if !slices.Contains(current, id) {
			attach = append(attach, id)
		}
	}
	for _, id := range current {
		if !slices.Contains(wanted, id) && account.CanUse(id) {
			detach = append(detach, id)
		}
	}
	needRestart := false
	// Attach first, so the client is never left without an inbound.
	if len(attach) > 0 {
		if needRestart, err = a.clientService.AttachByEmail(&a.inboundService, client.Email, attach); err != nil {
			return needRestart, err
		}
	}
	if len(detach) > 0 {
		restart, err := a.clientService.DetachByEmailMany(&a.inboundService, client.Email, detach)
		return needRestart || restart, err
	}
	return needRestart, nil
}

func (a *resellerClients) reset(c *gin.Context) {
	row := a.signedIn(c)
	if row == nil {
		return
	}
	id, err := strconv.Atoi(c.Param("id"))
	if err != nil {
		reply(c, nil, err)
		return
	}
	// A reset switches the client back on.
	if !reseller.AccountOf(row).Active(time.Now()) {
		reply(c, nil, localized(c, "اعتبار یا حجم نمایندگی تمام شده است", "the reseller account is used up or expired"))
		return
	}
	reseller.Lock.Lock()
	defer reseller.Lock.Unlock()
	// The reseller's usage keeps what the client used before the reset.
	if err := reseller.Settle(); err != nil {
		reply(c, nil, err)
		return
	}
	client, err := reseller.Owned(row.Id, id)
	if err != nil {
		reply(c, nil, err)
		return
	}
	needRestart, err := a.clientService.ResetTrafficByEmail(&a.inboundService, client.Email)
	a.changed(needRestart)
	if err == nil {
		err = reseller.Rewind(client.Id)
	}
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
