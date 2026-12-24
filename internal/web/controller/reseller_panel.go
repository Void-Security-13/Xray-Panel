package controller

// The reseller portal runs the admin's own Clients and Groups pages. These
// routes answer the calls those pages make, with the same shapes, limited to
// the signed-in reseller's clients and allowed inbounds.

import (
	"net/http"
	"slices"
	"sort"
	"strings"
	"time"

	"github.com/mhsanaei/3x-ui/v3/internal/database"
	"github.com/mhsanaei/3x-ui/v3/internal/database/model"
	"github.com/mhsanaei/3x-ui/v3/internal/reseller"
	"github.com/mhsanaei/3x-ui/v3/internal/web/middleware"
	"github.com/mhsanaei/3x-ui/v3/internal/web/service"

	"github.com/gin-gonic/gin"
)

const maxBulk = 1000

type resellerPanel struct {
	*resellerClients
}

type panelHandler func(c *gin.Context, row *model.Reseller)

// Only a password session reaches these; an API token does not.
func (p resellerPanel) handle(h panelHandler) gin.HandlerFunc {
	return func(c *gin.Context) {
		c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, 2<<20)
		row := sessionReseller(c)
		if row == nil {
			c.AbortWithStatus(http.StatusUnauthorized)
			return
		}
		h(c, row)
	}
}

func mountResellerPanel(r *gin.RouterGroup, clients *resellerClients) {
	p := resellerPanel{clients}
	api := r.Group("/panel/api", middleware.CSRFMiddleware())

	api.GET("/nodes/list", p.handle(func(c *gin.Context, _ *model.Reseller) { jsonObj(c, []any{}, nil) }))
	api.GET("/inbounds/options", p.handle(p.options))
	api.POST("/setting/defaultSettings", p.handle(p.defaults))

	g := api.Group("/clients")
	g.GET("/list", p.handle(p.all))
	g.GET("/list/paged", p.handle(p.paged))
	g.GET("/get/:email", p.handle(p.get))
	g.GET("/subLinks/:subId", p.handle(p.subLinks))
	g.GET("/links/:email", p.handle(p.clientLinks))
	g.POST("/onlines", p.handle(p.onlines))
	g.POST("/add", p.handle(p.addClient))
	g.POST("/update/:email", p.handle(p.updateClient))
	g.POST("/del/:email", p.handle(p.delClient))
	g.POST("/:email/attach", p.handle(p.attachOne))
	g.POST("/:email/detach", p.handle(p.detachOne))
	g.POST("/bulkCreate", p.handle(p.bulkCreate))
	g.POST("/bulkDel", p.handle(p.bulkDel))
	g.POST("/bulkAdjust", p.handle(p.bulkAdjust))
	g.POST("/bulkAttach", p.handle(p.bulkAttach))
	g.POST("/bulkDetach", p.handle(p.bulkDetach))
	g.POST("/bulkResetTraffic", p.handle(p.bulkReset))
	g.POST("/resetTraffic/:email", p.handle(p.resetOne))
	g.POST("/resetAllTraffics", p.handle(p.resetAll))
	g.POST("/delDepleted", p.handle(p.delDepleted))

	g.GET("/groups", p.handle(p.groups))
	g.GET("/groups/:name/emails", p.handle(p.groupEmails))
	g.POST("/groups/create", p.handle(p.groupCreate))
	g.POST("/groups/rename", p.handle(p.groupRename))
	g.POST("/groups/delete", p.handle(p.groupDelete))
	g.POST("/groups/bulkAdd", p.handle(p.groupAdd))
	g.POST("/groups/bulkRemove", p.handle(p.groupRemove))
}

func fail(c *gin.Context, err error) {
	jsonMsg(c, I18nWeb(c, "somethingWentWrong"), err)
}

func inactive(c *gin.Context) error {
	return localized(c, "اعتبار یا حجم نمایندگی تمام شده است", "the reseller account is used up or expired")
}

// mine lists the reseller's clients as the admin pages expect them.
func (p resellerPanel) mine(row *model.Reseller) ([]service.ClientWithAttachments, error) {
	owned, err := reseller.Clients(row.Id)
	if err != nil {
		return nil, err
	}
	ids := map[int]bool{}
	for _, client := range owned {
		ids[client.RecordId] = true
	}
	all, err := p.clientService.List()
	if err != nil {
		return nil, err
	}
	return slices.DeleteFunc(all, func(client service.ClientWithAttachments) bool { return !ids[client.Id] }), nil
}

// own returns the reseller's clients with these names, failing if any is not theirs.
func (p resellerPanel) own(row *model.Reseller, emails ...string) ([]reseller.Client, error) {
	owned, err := reseller.Clients(row.Id)
	if err != nil {
		return nil, err
	}
	byEmail := map[string]reseller.Client{}
	for _, client := range owned {
		byEmail[client.Email] = client
	}
	out := []reseller.Client{}
	for _, email := range emails {
		client, ok := byEmail[email]
		if !ok {
			return nil, reseller.ErrNotOwned
		}
		delete(byEmail, email)
		out = append(out, client)
	}
	return out, nil
}

func names(clients []service.ClientWithAttachments) []string {
	out := []string{}
	for _, client := range clients {
		out = append(out, client.Email)
	}
	return out
}

func (p resellerPanel) options(c *gin.Context, row *model.Reseller) {
	all, err := inboundOptions()
	account := reseller.AccountOf(row)
	jsonObj(c, slices.DeleteFunc(all, func(in service.InboundOption) bool { return !account.CanUse(in.Id) }), err)
}

// defaults passes on only what the client pages read.
func (p resellerPanel) defaults(c *gin.Context, _ *model.Reseller) {
	raw, err := p.settingService.GetDefaultSettings(resolveHost(c))
	if err != nil {
		fail(c, err)
		return
	}
	all, _ := raw.(map[string]any)
	out := map[string]any{}
	for _, key := range []string{"expireDiff", "trafficDiff", "pageSize", "datepicker", "subEnable", "subURI", "subJsonEnable", "subJsonURI", "subClashEnable", "subClashURI"} {
		out[key] = all[key]
	}
	jsonObj(c, out, nil)
}

func (p resellerPanel) all(c *gin.Context, row *model.Reseller) {
	mine, err := p.mine(row)
	jsonObj(c, mine, err)
}

func (p resellerPanel) paged(c *gin.Context, row *model.Reseller) {
	var params service.ClientPageParams
	if err := c.ShouldBindQuery(&params); err != nil {
		fail(c, err)
		return
	}
	mine, err := p.mine(row)
	if err != nil {
		fail(c, err)
		return
	}
	groups := []string{}
	for _, group := range summaries(row, mine) {
		groups = append(groups, group.Name)
	}
	jsonObj(c, p.clientService.PageClients(mine, groups, &p.inboundService, &p.settingService, params), nil)
}

func (p resellerPanel) get(c *gin.Context, row *model.Reseller) {
	email := c.Param("email")
	if _, err := p.own(row, email); err != nil {
		fail(c, err)
		return
	}
	(&ClientController{clientService: p.clientService, inboundService: p.inboundService}).get(c)
}

func (p resellerPanel) subLinks(c *gin.Context, row *model.Reseller) {
	owned, err := reseller.Clients(row.Id)
	subID := c.Param("subId")
	if err != nil || !slices.ContainsFunc(owned, func(client reseller.Client) bool { return client.SubID == subID }) {
		fail(c, reseller.ErrNotOwned)
		return
	}
	links, err := p.inboundService.GetSubLinks(resolveHost(c), subID)
	jsonObj(c, links, err)
}

func (p resellerPanel) clientLinks(c *gin.Context, row *model.Reseller) {
	email := c.Param("email")
	if _, err := p.own(row, email); err != nil {
		fail(c, err)
		return
	}
	links, err := p.inboundService.GetAllClientLinks(resolveHost(c), email)
	jsonObj(c, links, err)
}

func (p resellerPanel) onlines(c *gin.Context, row *model.Reseller) {
	mine, err := p.mine(row)
	own := names(mine)
	online := p.inboundService.GetOnlineClients()
	jsonObj(c, slices.DeleteFunc(own, func(email string) bool { return !slices.Contains(online, email) }), err)
}

// formFields takes from the admin form what a reseller may choose; the IP
// limit, Telegram ID and reverse tag stay with the admin.
func formFields(client *model.Client) clientFields {
	return clientFields{
		ExpiryTime: &client.ExpiryTime, Reset: &client.Reset, Group: &client.Group, Flow: &client.Flow,
		SubID: client.SubID, UUID: client.ID, Password: client.Password, Auth: client.Auth, Security: client.Security,
	}
}

func (p resellerPanel) createOne(c *gin.Context, row *model.Reseller, payload service.ClientCreatePayload) error {
	form := payload.Client
	client := model.Client{Email: form.Email, Enable: form.Enable, TotalGB: form.TotalGB, ExpiryTime: form.ExpiryTime, Comment: form.Comment}
	return p.create(c, row, client, formFields(&form), payload.InboundIds)
}

func (p resellerPanel) addClient(c *gin.Context, row *model.Reseller) {
	var payload service.ClientCreatePayload
	err := c.ShouldBindJSON(&payload)
	if err == nil {
		err = p.createOne(c, row, payload)
	}
	if err != nil {
		fail(c, err)
		return
	}
	jsonMsg(c, I18nWeb(c, "pages.inbounds.toasts.inboundClientAddSuccess"), nil)
}

func (p resellerPanel) updateClient(c *gin.Context, row *model.Reseller) {
	var form model.Client
	if err := c.ShouldBindJSON(&form); err != nil {
		fail(c, err)
		return
	}
	owned, err := p.own(row, c.Param("email"))
	if err == nil {
		err = p.change(c, row, owned[0].Id, clientChange{
			Name: form.Email, TotalBytes: &form.TotalGB, Comment: &form.Comment, Enable: &form.Enable,
			clientFields: formFields(&form),
		})
	}
	if err != nil {
		fail(c, err)
		return
	}
	jsonMsg(c, I18nWeb(c, "pages.inbounds.toasts.inboundClientUpdateSuccess"), nil)
}

// remove deletes owned clients, counting what they used first.
func (p resellerPanel) remove(row *model.Reseller, emails []string) (service.BulkDeleteResult, error) {
	result := service.BulkDeleteResult{}
	reseller.Lock.Lock()
	defer reseller.Lock.Unlock()
	if err := reseller.Settle(); err != nil {
		return result, err
	}
	owned, err := p.own(row, emails...)
	if err != nil {
		return result, err
	}
	for _, client := range owned {
		needRestart, err := p.clientService.DeleteByEmail(&p.inboundService, client.Email, false)
		p.changed(needRestart)
		if err == nil {
			err = reseller.Drop(client.Id)
		}
		if err != nil {
			return result, err
		}
		result.Deleted++
	}
	return result, nil
}

func (p resellerPanel) delClient(c *gin.Context, row *model.Reseller) {
	if _, err := p.remove(row, []string{c.Param("email")}); err != nil {
		fail(c, err)
		return
	}
	jsonMsg(c, I18nWeb(c, "pages.inbounds.toasts.inboundClientDeleteSuccess"), nil)
}

type emailsBody struct {
	Emails     []string `json:"emails"`
	InboundIds []int    `json:"inboundIds"`
	AddDays    int      `json:"addDays"`
	AddBytes   int64    `json:"addBytes"`
	Group      string   `json:"group"`
}

// selection reads a bulk request and checks every name in it is the reseller's.
func (p resellerPanel) selection(c *gin.Context, row *model.Reseller) (emailsBody, []reseller.Client, bool) {
	var body emailsBody
	err := c.ShouldBindJSON(&body)
	var owned []reseller.Client
	if err == nil {
		owned, err = p.own(row, body.Emails...)
	}
	if err != nil {
		fail(c, err)
		return body, nil, false
	}
	body.Emails = body.Emails[:0]
	for _, client := range owned {
		body.Emails = append(body.Emails, client.Email)
	}
	return body, owned, true
}

func (p resellerPanel) bulkDel(c *gin.Context, row *model.Reseller) {
	if body, _, ok := p.selection(c, row); ok {
		result, err := p.remove(row, body.Emails)
		jsonObj(c, result, err)
	}
}

func (p resellerPanel) delDepleted(c *gin.Context, row *model.Reseller) {
	mine, err := p.mine(row)
	if err != nil {
		fail(c, err)
		return
	}
	depleted := []string{}
	now := time.Now().UnixMilli()
	for _, client := range mine {
		used := int64(0)
		if client.Traffic != nil {
			used = client.Traffic.Up + client.Traffic.Down
		}
		// A renewing client comes back on its own.
		if client.Reset == 0 && ((client.TotalGB > 0 && used >= client.TotalGB) || (client.ExpiryTime > 0 && client.ExpiryTime <= now)) {
			depleted = append(depleted, client.Email)
		}
	}
	result, err := p.remove(row, depleted)
	jsonObj(c, gin.H{"deleted": result.Deleted}, err)
}

func (p resellerPanel) bulkCreate(c *gin.Context, row *model.Reseller) {
	var payloads []service.ClientCreatePayload
	if err := c.ShouldBindJSON(&payloads); err != nil || len(payloads) > maxBulk {
		fail(c, localized(c, "درخواست نامعتبر است", "invalid request"))
		return
	}
	result := service.BulkCreateResult{}
	for _, payload := range payloads {
		if err := p.createOne(c, row, payload); err != nil {
			result.Skipped = append(result.Skipped, service.BulkCreateReport{Email: payload.Client.Email, Reason: err.Error()})
			continue
		}
		result.Created++
	}
	jsonObj(c, result, nil)
}

func (p resellerPanel) bulkAdjust(c *gin.Context, row *model.Reseller) {
	body, _, ok := p.selection(c, row)
	if !ok {
		return
	}
	switch {
	case !reseller.AccountOf(row).Active(time.Now()):
		fail(c, inactive(c))
		return
	case body.AddDays < -maxDays || body.AddDays > maxDays:
		fail(c, localized(c, "عدد نامعتبر است", "invalid number"))
		return
	}
	reseller.Lock.Lock()
	defer reseller.Lock.Unlock()
	result, needRestart, err := p.clientService.BulkAdjust(&p.inboundService, body.Emails, body.AddDays, body.AddBytes)
	p.changed(needRestart)
	jsonObj(c, result, err)
}

func (p resellerPanel) allowed(c *gin.Context, row *model.Reseller, inbounds []int) bool {
	if reseller.AccountOf(row).CanUse(inbounds...) {
		return true
	}
	fail(c, localized(c, "اینباند مجاز انتخاب کنید", "choose an allowed inbound"))
	return false
}

func (p resellerPanel) bulkAttach(c *gin.Context, row *model.Reseller) {
	body, _, ok := p.selection(c, row)
	if !ok || !p.allowed(c, row, body.InboundIds) {
		return
	}
	reseller.Lock.Lock()
	defer reseller.Lock.Unlock()
	result, needRestart, err := p.clientService.BulkAttach(&p.inboundService, body.Emails, body.InboundIds)
	p.changed(needRestart)
	jsonObj(c, result, err)
}

func (p resellerPanel) bulkDetach(c *gin.Context, row *model.Reseller) {
	body, _, ok := p.selection(c, row)
	if !ok || !p.allowed(c, row, body.InboundIds) {
		return
	}
	reseller.Lock.Lock()
	defer reseller.Lock.Unlock()
	result, needRestart, err := p.clientService.BulkDetach(&p.inboundService, body.Emails, body.InboundIds)
	p.changed(needRestart)
	jsonObj(c, result, err)
}

// one runs an attach or detach for a single owned client.
func (p resellerPanel) one(c *gin.Context, row *model.Reseller, run func(*service.InboundService, string, []int) (bool, error)) {
	var body emailsBody
	if err := c.ShouldBindJSON(&body); err != nil {
		fail(c, err)
		return
	}
	email := c.Param("email")
	if _, err := p.own(row, email); err != nil {
		fail(c, err)
		return
	}
	if !p.allowed(c, row, body.InboundIds) {
		return
	}
	reseller.Lock.Lock()
	defer reseller.Lock.Unlock()
	needRestart, err := run(&p.inboundService, email, body.InboundIds)
	p.changed(needRestart)
	jsonObj(c, nil, err)
}

func (p resellerPanel) attachOne(c *gin.Context, row *model.Reseller) {
	p.one(c, row, p.clientService.AttachByEmail)
}

func (p resellerPanel) detachOne(c *gin.Context, row *model.Reseller) {
	p.one(c, row, p.clientService.DetachByEmailMany)
}

// resetTraffic zeroes owned clients; the reseller's usage keeps what they used.
func (p resellerPanel) resetTraffic(c *gin.Context, row *model.Reseller, emails []string) (int, error) {
	// A reset switches the client back on.
	if !reseller.AccountOf(row).Active(time.Now()) {
		return 0, inactive(c)
	}
	reseller.Lock.Lock()
	defer reseller.Lock.Unlock()
	if err := reseller.Settle(); err != nil {
		return 0, err
	}
	owned, err := p.own(row, emails...)
	if err != nil {
		return 0, err
	}
	for i, client := range owned {
		needRestart, err := p.clientService.ResetTrafficByEmail(&p.inboundService, client.Email)
		p.changed(needRestart)
		if err == nil {
			err = reseller.Rewind(client.Id)
		}
		if err != nil {
			return i, err
		}
	}
	return len(owned), nil
}

func (p resellerPanel) resetOne(c *gin.Context, row *model.Reseller) {
	if _, err := p.resetTraffic(c, row, []string{c.Param("email")}); err != nil {
		fail(c, err)
		return
	}
	jsonMsg(c, I18nWeb(c, "pages.inbounds.toasts.resetInboundClientTrafficSuccess"), nil)
}

func (p resellerPanel) bulkReset(c *gin.Context, row *model.Reseller) {
	if body, _, ok := p.selection(c, row); ok {
		affected, err := p.resetTraffic(c, row, body.Emails)
		jsonObj(c, gin.H{"affected": affected}, err)
	}
}

func (p resellerPanel) resetAll(c *gin.Context, row *model.Reseller) {
	mine, err := p.mine(row)
	if err == nil {
		_, err = p.resetTraffic(c, row, names(mine))
	}
	if err != nil {
		fail(c, err)
		return
	}
	jsonMsg(c, I18nWeb(c, "pages.inbounds.toasts.resetAllClientTrafficSuccess"), nil)
}

// summaries describes the reseller's groups, counting only their clients.
func summaries(row *model.Reseller, mine []service.ClientWithAttachments) []service.GroupSummary {
	byName := map[string]*service.GroupSummary{}
	group := func(name string) *service.GroupSummary {
		if byName[name] == nil {
			byName[name] = &service.GroupSummary{Name: name}
		}
		return byName[name]
	}
	for _, name := range row.Groups {
		group(name)
	}
	for _, client := range mine {
		if client.Group == "" {
			continue
		}
		g := group(client.Group)
		g.ClientCount++
		if client.Traffic != nil {
			g.Up += client.Traffic.Up
			g.Down += client.Traffic.Down
			g.TrafficUsed += client.Traffic.Up + client.Traffic.Down
		}
	}
	out := []service.GroupSummary{}
	for _, g := range byName {
		out = append(out, *g)
	}
	sort.Slice(out, func(i, j int) bool { return strings.ToLower(out[i].Name) < strings.ToLower(out[j].Name) })
	return out
}

func (p resellerPanel) groups(c *gin.Context, row *model.Reseller) {
	mine, err := p.mine(row)
	jsonObj(c, summaries(row, mine), err)
}

func (p resellerPanel) membersOf(row *model.Reseller, name string) ([]string, error) {
	mine, err := p.mine(row)
	return names(slices.DeleteFunc(mine, func(client service.ClientWithAttachments) bool { return client.Group != name })), err
}

func (p resellerPanel) groupEmails(c *gin.Context, row *model.Reseller) {
	emails, err := p.membersOf(row, c.Param("name"))
	jsonObj(c, emails, err)
}

func saveGroups(row *model.Reseller, remove, add string) error {
	groups := slices.DeleteFunc(slices.Clone(row.Groups), func(name string) bool { return name == remove || name == add })
	if add != "" {
		groups = append(groups, add)
	}
	return database.GetDB().Model(&model.Reseller{Id: row.Id}).Select("Groups").Updates(&model.Reseller{Groups: groups}).Error
}

func validGroup(c *gin.Context, name string) bool {
	if name != "" && len(name) <= 64 {
		return true
	}
	fail(c, localized(c, "نام گروه نامعتبر است", "invalid group name"))
	return false
}

func (p resellerPanel) groupCreate(c *gin.Context, row *model.Reseller) {
	var body groupCreateBody
	if err := c.ShouldBindJSON(&body); err != nil {
		fail(c, err)
		return
	}
	name := strings.TrimSpace(body.Name)
	if !validGroup(c, name) {
		return
	}
	if len(row.Groups) >= maxBulk {
		fail(c, localized(c, "تعداد گروه‌ها زیاد است", "too many groups"))
		return
	}
	jsonObj(c, gin.H{"name": name}, saveGroups(row, "", name))
}

// regroup moves the reseller's members of one group to another; "" removes them.
func (p resellerPanel) regroup(c *gin.Context, row *model.Reseller, from, to string) {
	emails, err := p.membersOf(row, from)
	affected := 0
	if err == nil {
		affected, err = p.clientService.AddToGroup(emails, to)
	}
	if err == nil {
		err = saveGroups(row, from, to)
	}
	p.changed(affected > 0)
	jsonObj(c, gin.H{"affected": affected}, err)
}

func (p resellerPanel) groupRename(c *gin.Context, row *model.Reseller) {
	var body groupRenameBody
	if err := c.ShouldBindJSON(&body); err != nil {
		fail(c, err)
		return
	}
	from, to := strings.TrimSpace(body.OldName), strings.TrimSpace(body.NewName)
	if validGroup(c, from) && validGroup(c, to) {
		p.regroup(c, row, from, to)
	}
}

func (p resellerPanel) groupDelete(c *gin.Context, row *model.Reseller) {
	var body groupDeleteBody
	if err := c.ShouldBindJSON(&body); err != nil {
		fail(c, err)
		return
	}
	if name := strings.TrimSpace(body.Name); validGroup(c, name) {
		p.regroup(c, row, name, "")
	}
}

func (p resellerPanel) setGroup(c *gin.Context, emails []string, group string) {
	affected, err := p.clientService.AddToGroup(emails, group)
	p.changed(affected > 0)
	jsonObj(c, gin.H{"affected": affected}, err)
}

func (p resellerPanel) groupAdd(c *gin.Context, row *model.Reseller) {
	if body, _, ok := p.selection(c, row); ok {
		if group := strings.TrimSpace(body.Group); validGroup(c, group) {
			p.setGroup(c, body.Emails, group)
		}
	}
}

func (p resellerPanel) groupRemove(c *gin.Context, row *model.Reseller) {
	if body, _, ok := p.selection(c, row); ok {
		p.setGroup(c, body.Emails, "")
	}
}
